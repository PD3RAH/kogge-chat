// KOGGE Chat - chatmode voor de korte golf
// Copyright (c) 2026 Richard A. Hendriksen, PD3RAH
// Vrije software onder de MIT-licentie; zie het bestand LICENSE.

package main

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"log"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"runtime/debug"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"kogge/modem"
)

const (
	// 160 s: het protocol staat bursts tot ruim 146 s toe (CHAT-N, 24 blokken)
	// en de ontvanger leest een hele burst na de kop opnieuw vanaf het begin.
	// Met 40 s viel zo'n lange burst stilletjes weg (review 24-12-2026).
	// Kost ongeveer 15 MB.
	ringLen = modem.FS * 160
	wfN     = 4096
	wfHop   = 1024
	wfBins  = 1024 // 0..3000 Hz
)

// actief chatprofiel, lock-vrij leesbaar
var activeProf atomic.Value

func curProfile() modem.ChatProfile {
	if p, ok := activeProf.Load().(modem.ChatProfile); ok {
		return p
	}
	return modem.ChatWide
}

type LoggedQSO struct {
	UTC     string `json:"utc"`
	Call    string `json:"call"`
	Grid    string `json:"grid"`
	Sent    string `json:"sent"`
	Rcvd    string `json:"rcvd"`
	Band    string `json:"band"`
	FreqMHz string `json:"freq"`
}

type Engine struct {
	afsluitenEens sync.Once // Afsluiten maar één keer
	// sluitAf: het programma gaat dicht; de PTT mag nooit meer aan. Gezet
	// vóór de eerste Halt en gelezen onder pttMu: een PTT-aan die de vlag nog
	// net niet zag, wordt door die Halt weer losgelaten.
	sluitAf       atomic.Bool
	volgKandidaat string          // band waar de set op lijkt te staan, nog niet bevestigd
	volgTel       int             // hoe vaak achter elkaar de set daar stond
	bandNiet      map[string]bool // banden waarop de set de frequentie weigerde
	alc           alcRegeling     // automatische ALC-regeling
	alcInfo       string          // wat die regeling als laatste deed, voor op het scherm
	taalKopie     atomic.Value    // taal van de bediening, slotvrij te lezen
	melder        *Melder         // meldt zenden en gehoorde stations aan de kaartserver
	gt            *GridTracker    // dezelfde UDP-berichten als WSJT-X, voor GridTracker
	baken         *Bakenronde     // om de zoveel minuten een baken, voor op de kaart
	post          *Postbus        // berichten voor stations die nu niet in de lucht zijn
	upd           *Updater        // kijkt af en toe of er een nieuwere versie klaarstaat
	mu            sync.Mutex
	// pttMu zorgt dat Stop en PTT-aan elkaar niet kunnen inhalen: wie de
	// zender aanzet, kijkt onder dit slot eerst of er al op Stop is gedrukt,
	// en Halt laat de PTT pas los als hij dit slot heeft. Nooit vasthouden
	// samen met mu.
	pttMu sync.Mutex
	// zendLoopt staat aan zolang er een zendgoroutine (Tune, chatburst,
	// auto-ALC) bezig is, ook nadat Halt hem heeft laten stoppen. Alleen die
	// goroutine zet hem weer uit. Zo kan er nooit een tweede uitzending
	// starten terwijl de vorige nog afspeelt of de PTT nog moet loslaten.
	zendLoopt bool
	demoWas   bool // stond de demo aan bij de vorige applyConfig?
	cfg       *Config
	hub       *Hub
	rig       *RigCtl

	ain  AudioIn
	aout AudioOut
	sim  *SimRadio

	ring       []float64
	total      int64
	anchorIdx  int64
	anchorTime time.Time
	decim      *modem.Decimator
	decimRate  int
	level      float64
	audioErr   string
	// overstuurdGemeld: wanneer voor het laatst "ingang overstuurd" gemeld is
	overstuurdGemeld time.Time

	// voor de melding "geen audio": wanneer kwam er voor het laatst geluid
	// binnen, sinds wanneer is het stil, en sinds wanneer loopt de ingang
	laatsteAudio time.Time
	stilSinds    time.Time
	audioStart   time.Time

	wfFFT  *modem.FFT
	wfWin  []float64
	wfFill int

	transmitting bool
	tuning       bool
	afstand      *Afstand // bediening op afstand (3.6)
	txStop       chan struct{}
	// txDoor: wie het zendrecht had toen de uitzending van txStop werd
	// aangevraagd ("" = de shack); zie Afstand.magZendenVoor
	txDoor string
	// haltGen telt elke Halt (onder mu). Een burst die vóór een Halt is
	// vrijgegeven, mag daarna niet alsnog uitgaan (review 25-12-2026).
	haltGen uint64
	// begin en lengte van de lopende uitzending, voor de voortgangsbalk
	txBegin time.Time
	txDuur  time.Duration
	// zendSinds: sinds wanneer de zender onafgebroken aan staat; alleen
	// gebruikt door de planner (zendBewaking), daarom zonder slot
	zendSinds time.Time

	chat   *ChatEngine
	qsoLog []LoggedQSO
	notice string
}

func NewEngine(cfg *Config, hub *Hub) *Engine {
	e := &Engine{
		cfg: cfg, hub: hub, rig: &RigCtl{}, melder: NewMelder(), gt: NewGridTracker(),
		ring: make([]float64, ringLen), wfFFT: modem.NewFFT(wfN), wfWin: make([]float64, wfN),
	}
	// De updatekijker leest de instellingen onder hetzelfde slot als de rest
	// en schrijft ze via dezelfde weg terug.
	e.upd = NewUpdater(
		func() *Config {
			e.mu.Lock()
			defer e.mu.Unlock()
			c := *e.cfg
			return &c
		},
		func(f func(*Config)) {
			e.mu.Lock()
			f(e.cfg)
			c := *e.cfg
			e.mu.Unlock()
			e.bewaar(&c)
		})
	for i := range e.wfWin {
		e.wfWin[i] = 0.5 - 0.5*math.Cos(2*math.Pi*float64(i)/wfN)
	}
	return e
}

func (e *Engine) Start() {
	e.herstelTxNiveau()
	e.applyConfig()
	go e.scheduler()
	go e.bewakingsLus()
	go func() {
		defer e.vangPanic("updatecontrole")
		e.upd.Lus(context.Background())
	}()
}

// bewakingsLus draait de zendbewaking in een eigen goroutine. Eerder zat
// die in de planner, die ook het zware zoekwerk van de decoder doet: liep
// het decoderen vast, dan keek niemand meer of de zender te lang aan stond
// (review 24-12-2026).
func (e *Engine) bewakingsLus() {
	defer e.vangPanic("zendbewaking")
	t := time.NewTicker(250 * time.Millisecond)
	defer t.Stop()
	for now := range t.C {
		e.zendBewaking(now)
	}
}

// vangPanic hoort met defer bovenaan elke goroutine die kan draaien terwijl
// er gezonden wordt. Een panic stopt het hele programma; bij CAT-PTT blijft
// de set dan zenden, want niemand laat hem nog los. Daarom eerst de PTT los
// (hoogstens een paar seconden proberen), dan pas de panic laten doorgaan
// (review 24-12-2026).
func (e *Engine) vangPanic(waar string) {
	p := recover()
	if p == nil {
		return
	}
	log.Printf("panic in %s: %v\n%s", waar, p, debug.Stack())
	klaar := make(chan struct{})
	go func() {
		defer close(klaar)
		defer func() { recover() }()
		if err := e.rig.PTTUit(); err != nil {
			log.Printf("na panic: PTT uit niet bevestigd: %v", err)
		}
	}()
	select {
	case <-klaar:
	case <-time.After(3 * time.Second):
		log.Printf("na panic: PTT uit duurde te lang")
	}
	panic(p)
}

// herconfigMu: één herconfiguratie tegelijk. Twee snel na elkaar opgeslagen
// instellingen konden anders door elkaar lopen, met twee opnames tegelijk of
// een oude CAT-verbinding die na de nieuwe klaar was (review 23-12-2026).
// rigOpenMu en rigGen doen hetzelfde voor het openen van de set, dat in de
// achtergrond loopt: alleen de nieuwste instelling mag de set openen.
var (
	herconfigMu sync.Mutex
	rigOpenMu   sync.Mutex
	rigGen      atomic.Int64
)

// applyConfig (her)opent audio en CAT na wijzigen instellingen.
func (e *Engine) applyConfig() {
	herconfigMu.Lock()
	defer herconfigMu.Unlock()
	e.mu.Lock()
	_ = e.cfg.normalise()
	e.zetTaalKopie(e.cfg.Taal)
	if e.melder != nil {
		e.melder.Zet(e.cfg.Melden && !e.cfg.DemoMode, e.cfg.MeldURL, e.cfg.MeldSleutel) // in de demo gaat er niets naar de kaart
	}
	if e.gt != nil {
		e.gt.Zet(e.cfg.GTAan, e.cfg.GTHost, e.cfg.GTPoort, e.cfg.GTMode)
	}
	if e.baken == nil {
		e.baken = NewBakenronde(e)
	}
	if e.post == nil {
		e.post = NewPostbus(e)
	}
	e.baken.Zet(e.cfg.BakenAan, e.cfg.BakenMin, e.cfg.BakenBanden)
	c := *e.cfg
	if e.chat == nil {
		e.chat = NewChatEngine(e)
	}
	activeProf.Store(modem.ChatProfileByName(c.Mode))
	// De oude ingang pas stoppen NA het loslaten van e.mu: Stop wacht op de
	// leesgoroutine, en die kan net in onAudio op e.mu staan te wachten.
	// Onder het slot zou dat het hele programma laten vastlopen.
	oudeIn := e.ain
	if c.DemoMode {
		if e.sim == nil {
			e.sim = NewSimRadio()
		}
		// demo net aangezet: het demostation begint opnieuw, met meteen een CQ
		if !e.demoWas {
			e.sim.Opnieuw()
		}
		e.sim.SetTaal(c.Taal)
		si := &simIn{sim: e.sim, busyFn: func() bool {
			e.mu.Lock()
			defer e.mu.Unlock()
			return e.transmitting
		}}
		pr := modem.ChatProfileByName(c.Mode)
		si.chatProf, si.chatFreq = &pr, c.ChatFreq
		e.ain, e.aout = si, simOut{}
	} else {
		e.ain, e.aout = newAudioIn(), newAudioOut()
	}
	e.decim, e.decimRate = nil, 0
	e.demoWas = c.DemoMode
	nieuweIn := e.ain
	e.mu.Unlock()
	if c.DemoMode {
		// Na de Stop van de aanroeper kan er nog een uitzending begonnen
		// zijn, met de echte audio-uitgang en de PTT van de set. Die hier
		// stoppen; vanaf nu zendt alles in de demo (review 26-12-2026).
		e.Halt()
	}
	if oudeIn != nil {
		oudeIn.Stop()
	}
	if err := nieuweIn.Start(c.AudioIn, e.onAudioBewaakt); err != nil {
		e.setNotice("Audio: " + err.Error())
		e.mu.Lock()
		e.audioErr = err.Error()
		e.mu.Unlock()
	} else {
		e.mu.Lock()
		e.audioErr = ""
		e.audioStart, e.laatsteAudio, e.stilSinds = time.Now(), time.Time{}, time.Time{}
		e.mu.Unlock()
	}
	if e.chat != nil {
		e.chat.Configure(&c)
	}
	if c.DemoMode {
		// een nog lopende opening uit een eerdere instelling mag de set
		// niet alsnog openen
		rigGen.Add(1)
		rigOpenMu.Lock()
		err := e.rig.SluitVeilig()
		rigOpenMu.Unlock()
		if err != nil {
			// poort open laten: de zendbewaking blijft proberen los te laten
			e.setNotice("Transceiver: " + err.Error())
			return
		}
		e.rig.mu.Lock()
		e.rig.Status, e.rig.OK, e.rig.lastOK, e.rig.FreqHz = "demo-modus", true, time.Now(), c.dialHz()
		e.rig.mu.Unlock()
		return
	}
	gen := rigGen.Add(1)
	go func() {
		defer e.vangPanic("set openen")
		rigOpenMu.Lock()
		defer rigOpenMu.Unlock()
		if rigGen.Load() != gen {
			return // er is intussen een nieuwere instelling; die opent de set
		}
		if err := e.rig.Open(c); err != nil {
			tip := ""
			switch poortFout(err) {
			case "bezet":
				tip = " - " + e.vert("een ander programma houdt de poort vast; Instellingen > Radio > Poort vrijmaken")
			case "weg":
				tip = " - " + e.vert("bestaat die poort nog? Staat de set aan en is de USB-kabel erin?")
			}
			e.setNotice("Transceiver: " + err.Error() + tip)
			return
		}
		if e.rig.HasCAT() {
			e.zetFreq(c.dialHz())
		}
	}()
}

// setNotice zet een melding op het scherm. Het logboek houdt het Nederlands
// aan - dat is de taal van de broncode en van de foutmeldingen die ik
// terugkrijg - en de gebruiker krijgt zijn eigen taal te zien.
func (e *Engine) setNotice(s string) {
	log.Println(s)
	e.hub.Broadcast("notice", map[string]string{"text": vertaalMelding(e.taalNu(), s)})
}

// ------------------------------------------------------------ audio in

// onAudioBewaakt: onAudio vanuit de opnamegoroutine, met de PTT-vangrail.
func (e *Engine) onAudioBewaakt(x []float64, rate int) {
	defer e.vangPanic("audio-ingang")
	e.onAudio(x, rate)
}

func (e *Engine) onAudio(x []float64, rate int) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if rate%modem.FS != 0 {
		// De decimator deelt door een geheel getal. Bij bijvoorbeeld 44,1 kHz
		// zou de hele frequentieschaal ruim 20 % verschuiven en wordt er
		// niets meer gedecodeerd; dan liever een duidelijke fout (review
		// 24-12-2026). Op Windows is het altijd 48 kHz.
		e.audioErr = fmt.Sprintf("samplefrequentie %d Hz wordt niet ondersteund; stel de geluidskaart in op 48 kHz", rate)
		return
	}
	// Oversturing op de ruwe monsters beoordelen, vóór filter en
	// decimatie: na het filter kan een afgekapte top onder de grens zakken
	// (review 25-12-2026: 0,9 na decimatie bij een geclipte sinus).
	ruwPiek := 0.0
	for _, v := range x {
		if a := math.Abs(v); a > ruwPiek {
			ruwPiek = a
		}
	}
	if rate != modem.FS {
		if e.decim == nil || e.decimRate != rate {
			d := rate / modem.FS
			if d < 1 {
				d = 1
			}
			e.decim, e.decimRate = modem.NewDecimator(d), rate
		}
		x = e.decim.Process(x)
	}
	ss, piek := 0.0, ruwPiek
	for _, v := range x {
		e.ring[e.total%ringLen] = v
		e.total++
		ss += v * v
	}
	// Een overstuurde ingang (USB-niveau van de set te hoog) geeft vervorming
	// en spookbeelden in waterval en decoder, zonder dat je het merkt. Eén
	// keer per minuut melden (review 24-12-2026).
	if piek >= 0.99 && !e.transmitting && !e.tuning && time.Since(e.overstuurdGemeld) > time.Minute {
		e.overstuurdGemeld = time.Now()
		go e.setNotice("De audio-ingang is overstuurd. Zet het USB-audioniveau van de set (of het opnameniveau in Windows) lager.")
	}
	if len(x) > 0 {
		rms := math.Sqrt(ss / float64(len(x)))
		e.level = 20 * math.Log10(rms+1e-9)
		e.laatsteAudio = time.Now()
		if e.level < audioStilDB && !e.transmitting && !e.tuning {
			if e.stilSinds.IsZero() {
				e.stilSinds = e.laatsteAudio
			}
		} else {
			e.stilSinds = time.Time{}
		}
	}
	e.anchorIdx, e.anchorTime = e.total, time.Now()
	e.wfFill += len(x)
	for e.wfFill >= wfHop {
		e.wfFill -= wfHop
		e.waterfallLine(e.total - int64(e.wfFill))
	}
}

// audioStilDB: onder dit niveau (dBFS) telt de ingang als stil. Een set die
// aanstaat geeft altijd ruis, ruim boven -70 dBFS; alleen een geluidskaart
// zonder signaal (set uit, verkeerde ingang, kabel los) komt hieronder.
const audioStilDB = -85.0

// geenAudio zegt of er een tijd lang geen bruikbare audio binnenkomt:
// "fout" (de ingang start niet), "geen" (de ingang levert niets), "stil"
// (alleen stilte) of "". Tijdens
// het zenden, in de demo en vlak na het starten wordt er niets gemeld.
func (e *Engine) geenAudio(nu time.Time) string {
	if e.cfg.DemoMode || e.transmitting || e.tuning {
		return ""
	}
	if e.audioErr != "" {
		return "fout"
	}
	if e.audioStart.IsZero() {
		return ""
	}
	if nu.Sub(e.audioStart) < 8*time.Second {
		return ""
	}
	if e.laatsteAudio.IsZero() || nu.Sub(e.laatsteAudio) > 5*time.Second {
		return "geen"
	}
	if !e.stilSinds.IsZero() && nu.Sub(e.stilSinds) > 10*time.Second {
		return "stil"
	}
	return ""
}

// wfVloer is de ondergrens van de watervalschaal (dB, absolute FFT-schaal).
// De waterval schaalt elke regel op zijn eigen mediaan; zonder ondergrens
// worden bij stilte - set uit, of ontvanger gedempt tijdens zenden - brom en
// tikjes van de geluidskaart opgeblazen tot felle strepen. -50 dB ligt ruim
// onder de ruis die een set bij normale audio-instelling geeft (rond -40 tot
// -20 dB per bin), maar boven de stilte van een geluidskaart (-60 en lager).
const wfVloer = -50.0

func (e *Engine) waterfallLine(end int64) {
	if end < wfN {
		return
	}
	// Tijdens het zenden hoort de ontvanger niets bruikbaars (de set dempt
	// zijn audio). We sturen dan geen meting maar een TX-regel; de UI tekent
	// een rustige donkere regel met een markering op de zendfrequentie.
	if e.transmitting || e.tuning {
		e.hub.Broadcast("wf", map[string]string{"tx": "1"})
		return
	}
	in := make([]complex128, wfN)
	out := make([]complex128, wfN)
	for i := 0; i < wfN; i++ {
		in[i] = complex(e.ring[(end-wfN+int64(i))%ringLen]*e.wfWin[i], 0)
	}
	e.wfFFT.Transform(out, in)
	db := make([]float64, wfBins)
	for i := 0; i < wfBins; i++ {
		c := out[i]
		db[i] = 10 * math.Log10(real(c)*real(c)+imag(c)*imag(c)+1e-12)
	}
	s := append([]float64{}, db[70:950]...)
	sort.Float64s(s)
	med := s[len(s)/2]
	if med < wfVloer {
		med = wfVloer
	}
	b := make([]byte, wfBins)
	for i, v := range db {
		u := (v - med + 8) * 7
		if u < 0 {
			u = 0
		} else if u > 255 {
			u = 255
		}
		b[i] = byte(u)
	}
	e.hub.Broadcast("wf", map[string]string{"b": base64.StdEncoding.EncodeToString(b)})
}

// windowAbs geeft n samples vanaf absolute sample-index from.
func (e *Engine) windowAbs(from int64, n int) []float64 {
	e.mu.Lock()
	defer e.mu.Unlock()
	if n <= 0 || n > ringLen {
		return nil
	}
	// Een begin dat al overschreven is: niet stilletjes nullen teruggeven,
	// dan zou de decoder op een half verdwenen burst rekenen.
	if from < e.total-ringLen {
		return nil
	}
	out := make([]float64, n)
	for i := 0; i < n; i++ {
		j := from + int64(i)
		if j < 0 || j >= e.total || j < e.total-ringLen {
			continue
		}
		out[i] = e.ring[j%ringLen]
	}
	return out
}

// window geeft n samples vanaf wandkloktijd t0 (nil als niet beschikbaar).
func (e *Engine) window(t0 time.Time, n int) []float64 {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.anchorTime.IsZero() {
		return nil
	}
	i0 := e.anchorIdx - int64(math.Round(e.anchorTime.Sub(t0).Seconds()*modem.FS))
	out := make([]float64, n)
	for i := 0; i < n; i++ {
		j := i0 + int64(i)
		if j < 0 || j >= e.total || j < e.total-ringLen {
			continue
		}
		out[i] = e.ring[j%ringLen]
	}
	return out
}

// ------------------------------------------------------------ planner

func (e *Engine) scheduler() {
	defer e.vangPanic("planner")
	t := time.NewTicker(20 * time.Millisecond)
	lastState, lastPoll, lastChat := time.Time{}, time.Time{}, time.Time{}
	lastGT := time.Time{}
	for now := range t.C {
		if now.Sub(lastChat) > 100*time.Millisecond {
			lastChat = now
			if e.chat != nil {
				e.chat.Poll()
			}
		}
		// tijdens zenden vaker uitvragen: anders is een burst voorbij
		// voordat de ALC-meter ook maar twee keer gelezen is
		pollElke := 1500 * time.Millisecond
		if e.rig.Transmitting() {
			pollElke = 250 * time.Millisecond
		}
		if now.Sub(lastPoll) > pollElke {
			lastPoll = now
			e.mu.Lock()
			demo := e.cfg.DemoMode
			e.mu.Unlock()
			if !demo {
				go func() {
					defer e.vangPanic("CAT-uitvraag")
					e.rig.Poll()
					e.volgBand()
				}()
			}
		}
		if now.Sub(lastState) > 250*time.Millisecond {
			lastState = now
			e.hub.Broadcast("state", e.State())
		}
		// GridTracker krijgt elke twee seconden de stand van zaken
		if e.gt != nil && e.gt.Aan() && now.Sub(lastGT) > 2*time.Second {
			lastGT = now
			e.meldStatusGT()
		}
	}
}

// standaardWatchdog: maximale aaneengesloten zendtijd als de instelling leeg
// is. De langste burst die het protocol kent (CHAT-N, 24 blokken) duurt 146 s;
// zes minuten laat daar ruim marge omheen.
const standaardWatchdog = 6 * time.Minute

// zendBewaking is de laatste verdedigingslinie tegen een zender die blijft
// hangen: staat de zender langer dan de ingestelde tijd onafgebroken aan -
// omdat een audioapparaat vastloopt, een driver niet terugmeldt of door een
// fout in de software - dan wordt hij losgelaten. Halt sluit de lopende
// uitzending af en laat de PTT los, ook als het afspelen zelf niet terugkomt.
//
// Beperking: dit werkt alleen zolang de software de set nog kan bereiken. Is
// de CAT-kabel eruit of de USB-verbinding weg terwijl de set zendt, dan kan
// geen enkel programma hem nog loslaten; dan beschermt alleen de
// zendtijdbegrenzing (TOT) in de set zelf.
func (e *Engine) zendBewaking(now time.Time) {
	e.mu.Lock()
	aan := e.transmitting || e.tuning
	limiet := time.Duration(e.cfg.Watchdog) * time.Minute
	e.mu.Unlock()
	if !aan {
		aan = e.rig.Transmitting()
	}
	if limiet <= 0 {
		limiet = standaardWatchdog
	}
	if !aan {
		e.zendSinds = time.Time{}
		return
	}
	if e.zendSinds.IsZero() {
		e.zendSinds = now
		return
	}
	if now.Sub(e.zendSinds) < limiet {
		return
	}
	log.Printf("zendbewaking: zender stond %s aan, wordt losgelaten", now.Sub(e.zendSinds).Round(time.Second))
	e.zendSinds = time.Time{}
	e.Halt()
	if e.rig.Transmitting() {
		// De set bevestigde het loslaten niet: dan niet "losgelaten" melden,
		// maar alarm, en over 15 s opnieuw proberen (19-12-2026).
		e.zendSinds = now.Add(-limiet + 15*time.Second)
		e.setNotice(fmt.Sprintf("Zendbewaking: de zender stond langer dan %d minuten aan, maar de set bevestigt het loslaten niet. Zet hem meteen met de hand op ontvangst.", int(limiet/time.Minute)))
		return
	}
	e.setNotice(fmt.Sprintf("Zendbewaking: de zender stond langer dan %d minuten aan en is losgelaten. Controleer de audio-uitgang en de verbinding met de set.", int(limiet/time.Minute)))
}

var callRe = regexp.MustCompile(`^[A-Z0-9/]{3,11}$`)

// ------------------------------------------------------------ zenden

// pttUit laat de zender los. Bevestigt de set dat niet, dan een duidelijke
// melding: de zender kan dan nog aan staan.
func (e *Engine) pttUit() error {
	if err := e.rig.PTTUit(); err != nil {
		log.Printf("PTT uit niet bevestigd: %v", err)
		e.setNotice("LET OP: de set heeft het loslaten van de PTT niet bevestigd. Kijk meteen of hij nog zendt en zet hem zo nodig met de hand op ontvangst. (" + err.Error() + ")")
		return err
	}
	return nil
}

// Afsluiten is de ene route naar buiten: venster dicht, Ctrl+C, update.
// Eerst alles stoppen en de PTT loslaten, dan nagaan of de set dat
// bevestigt, en pas daarna de CAT-poort sluiten. Een gesloten poort kan geen
// tweede poging meer doen (review 24-12-2026). Lukt bevestigen echt niet,
// dan wordt de poort toch gesloten - bij RTS/DTR-PTT valt de lijn dan af -
// en staat het in het logboek.
func (e *Engine) Afsluiten() {
	e.afsluitenEens.Do(func() {
		// vanaf hier gaat de PTT niet meer aan, ook niet voor een aanvraag
		// die al op pttMu staat te wachten (review 25-12-2026, ronde 5)
		e.sluitAf.Store(true)
		// eerst de PTT los: het stoppen van de afstandsserver wacht tot 2 s op
		// open verbindingen (review 25-12-2026, ronde 5)
		e.Halt()
		if e.afstand != nil {
			e.afstand.Sluit()
			// en nog eens: ruimt een opdracht op die intussen binnenkwam
			e.Halt()
		}
		var err error
		for poging := 0; poging < 3; poging++ {
			e.pttMu.Lock()
			err = e.rig.PTTUit()
			e.pttMu.Unlock()
			if err == nil {
				break
			}
			log.Printf("afsluiten: PTT uit niet bevestigd (poging %d): %v", poging+1, err)
			time.Sleep(500 * time.Millisecond)
		}
		if err != nil {
			log.Printf("afsluiten: de set bevestigde het loslaten van de PTT niet; controleer of hij nog zendt")
		}
		e.rig.Close()
	})
}

func (e *Engine) Halt() {
	// Een proefuitzending met herhalingen eerst als geheel stoppen, en dan
	// pas de lopende burst: anders geeft de planner na Stop alsnog de
	// volgende herhaling vrij (19-12-2026). Niet onder e.mu (volgorde c.mu -> e.mu).
	e.mu.Lock()
	ch := e.chat
	e.mu.Unlock()
	if ch != nil {
		ch.StopUitzending()
	}
	e.mu.Lock()
	e.tuning = false
	e.haltGen++
	if e.txStop != nil {
		close(e.txStop)
		e.txStop = nil
	}
	e.mu.Unlock()
	e.pttMu.Lock()
	e.pttUit()
	e.pttMu.Unlock()
}

// zetPTTAan zet de zender aan, tenzij er intussen op Stop is gedrukt (stop
// gesloten). Geeft false terug als er niet gezonden moet worden. Samen met
// Halt onder pttMu, zodat een Stop vlak na de start de zender nooit alsnog
// aanzet nadat Halt hem heeft losgelaten.
func (e *Engine) zetPTTAan(stop <-chan struct{}) (bool, error) {
	e.pttMu.Lock()
	defer e.pttMu.Unlock()
	select {
	case <-stop:
		return false, nil
	default:
	}
	if e.sluitAf.Load() {
		return false, nil
	}
	// Zendrecht op afstand, onder pttMu: het intrekken van zendrecht neemt
	// pttMu ook, dus tussen deze controle en PTT-aan kan het niet vervallen
	// (review 25-12-2026, ronde 4).
	if a := e.afstand; a != nil {
		e.mu.Lock()
		door, eigen := e.txDoor, e.txStop != nil && (<-chan struct{})(e.txStop) == stop
		e.mu.Unlock()
		if !eigen {
			door = a.eigenaarNu()
		}
		if !a.magZendenVoor(door) {
			return false, nil
		}
	}
	// in de demo gaat de PTT van een echte set nooit aan
	e.mu.Lock()
	demo := e.cfg.DemoMode
	e.mu.Unlock()
	if demo {
		return true, nil
	}
	return true, e.rig.PTT(true)
}

// zendDoor: wie nu het zendrecht heeft ("" = de shack, of geen afstand).
// Niet aanroepen met e.mu vast.
func (e *Engine) zendDoor() string {
	if a := e.afstand; a != nil {
		return a.eigenaarNu()
	}
	return ""
}

// zendVeilig speelt x af met de zender aan, in een vaste, veilige volgorde:
//  1. de opruimactie (PTT los, ook na een panic) staat klaar vóórdat er
//     iets gebeurt dat de zender kan inschakelen - ook PTT-aan zelf kan in
//     paniek raken nadat het commando de set al bereikte (review 24-12-2026);
//  2. eerst de audio-uitgang echt openen en de audio klaarzetten; lukt dat
//     niet, dan gaat de zender niet aan;
//  3. dan de PTT aan; lukt dat niet, dan geen audio;
//  4. afspelen, eventueel gevolgd door een korte staart;
//  5. de PTT gaat altijd weer uit, en een niet bevestigd loslaten komt als
//     fout bij de aanroeper.
//
// voltooid betekent: afspelen en staart helemaal klaar én PTT-uit bevestigd.
// Dat zegt niets over ontvangst aan de andere kant; daar is ARQ voor.
// Stoppen geeft context.Canceled: een gewone annulering, geen storing.
func (e *Engine) zendVeilig(aout AudioOut, dev string, x []float64, stop <-chan struct{}, staart time.Duration) (voltooid bool, err error) {
	pttMogelijkAan := false
	gestopt := func() bool {
		select {
		case <-stop:
			return true
		default:
			return false
		}
	}
	defer func() {
		if p := recover(); p != nil {
			log.Printf("panic tijdens zenden: %v\n%s", p, debug.Stack())
			err = errors.Join(err, fmt.Errorf("interne fout tijdens zenden: %v", p))
			voltooid = false
		}
		if !pttMogelijkAan {
			return
		}
		// het slot moet ook bij een panic tijdens het loslaten vrijkomen
		uitErr := func() (uitErr error) {
			defer func() {
				if p := recover(); p != nil {
					uitErr = fmt.Errorf("interne fout bij PTT uit: %v", p)
				}
			}()
			e.pttMu.Lock()
			defer e.pttMu.Unlock()
			return e.pttUit()
		}()
		if uitErr != nil {
			voltooid = false
			err = errors.Join(err, fmt.Errorf("PTT uit niet bevestigd: %w", uitErr))
		}
	}()

	if gestopt() {
		return false, context.Canceled
	}
	// Het apparaat echt openen en de audio klaarzetten vóór de PTT; kan
	// de uitgang dat niet, dan in elk geval nagaan of hij er is.
	speel := func() error { return aout.Play(dev, x, stop) }
	if op, ok := aout.(uitgangOpener); ok {
		sp, oErr := op.Open(dev, x)
		if oErr != nil {
			return false, audioFout(oErr)
		}
		// draait vóór het loslaten van de PTT (omgekeerde volgorde)
		defer sp.Sluit()
		speel = func() error { return sp.Speel(stop) }
	} else if cErr := controleerUitgang(aout, dev); cErr != nil {
		return false, audioFout(cErr)
	}
	if gestopt() {
		return false, context.Canceled
	}
	pttMogelijkAan = true
	aan, pttErr := e.zetPTTAan(stop)
	if !aan {
		return false, context.Canceled
	}
	if pttErr != nil {
		return false, fmt.Errorf("PTT aan niet gelukt: %w", pttErr)
	}
	// Voorlooptijd: de set (en een eventuele eindtrap) krijgt even om echt
	// op zenden te staan voordat de eerste toon komt. Een CAT-bevestiging
	// zegt alleen dat de opdracht aankwam (review 25-12-2026).
	select {
	case <-stop:
		return false, context.Canceled
	case <-time.After(pttVoorloop):
	}
	if gestopt() {
		return false, context.Canceled
	}
	if sErr := speel(); sErr != nil {
		return false, audioFout(sErr)
	}
	// de audio-uitgangen geven nil terug als er gestopt is
	if gestopt() {
		return false, context.Canceled
	}
	if staart > 0 {
		t := time.NewTimer(staart)
		defer t.Stop()
		select {
		case <-stop:
			return false, context.Canceled
		case <-t.C:
		}
	}
	return true, nil
}

// meldZendfout laat een zendfout zien, maar geen gewone annulering (Stop).
func (e *Engine) meldZendfout(err error) {
	if err != nil && !errors.Is(err, context.Canceled) {
		e.setNotice(err.Error())
	}
}

func (e *Engine) Tune(on bool) {
	if !on {
		e.Halt()
		return
	}
	door := e.zendDoor()
	e.mu.Lock()
	if e.transmitting || e.tuning || e.zendLoopt {
		e.mu.Unlock()
		return
	}
	e.tuning, e.zendLoopt = true, true
	duur := clampTuneSec(e.cfg.TuneSec)
	e.txBegin, e.txDuur = time.Now(), time.Duration(duur)*time.Second
	stop := make(chan struct{})
	e.txStop, e.txDoor = stop, door
	aout, dev, f, lvl := e.aout, e.cfg.AudioOut, e.cfg.TxFreq+60, e.cfg.TxLevel
	e.mu.Unlock()
	go func() {
		defer e.vangPanic("tune")
		r := aout.Rate()
		x := make([]float64, duur*r)
		for i := range x {
			x[i] = lvl * math.Sin(2*math.Pi*f*float64(i)/float64(r))
		}
		zachtInUit(x, r)
		_, err := e.zendVeilig(aout, dev, x, stop, 0)
		e.meldZendfout(err)
		e.mu.Lock()
		e.tuning, e.zendLoopt = false, false
		if e.txStop == stop {
			e.txStop = nil
		}
		e.mu.Unlock()
	}()
}

// zendBezig: loopt er een uitzending (of ruimt die nog op)? Dan mag er geen
// nieuwe beginnen.
func (e *Engine) zendBezig() bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.transmitting || e.tuning || e.zendLoopt
}

func adifField(k, v string) string {
	return fmt.Sprintf("<%s:%d>%s ", k, len(v), v)
}

// ------------------------------------------------------------ logboek

// LogChat schrijft een chatcontact weg in het ADIF-logboek.
//
// band en hz zijn die van het begin van het contact; leeg of 0 betekent: de
// huidige stand nemen.
func (e *Engine) LogChat(call, grid string, sent, rcvd int, start time.Time, band string, hz int64) {
	call = strings.ToUpper(strings.TrimSpace(call))
	if call == "" {
		return
	}
	e.mu.Lock()
	if band == "" || hz <= 0 {
		band, hz = e.cfg.Band, e.cfg.dialHz()
	}
	prof := e.cfg.Mode
	my, myGrid := strings.ToUpper(e.cfg.MyCall), strings.ToUpper(e.cfg.MyGrid)
	e.mu.Unlock()
	mhz := fmt.Sprintf("%.6f", float64(hz)/1e6)
	q := LoggedQSO{UTC: start.UTC().Format("2006-01-02 15:04"), Call: call, Grid: grid,
		Sent: fmt.Sprintf("%+d", sent), Rcvd: fmt.Sprintf("%+d", rcvd), Band: band, FreqMHz: mhz}

	var b strings.Builder
	b.WriteString(adifField("CALL", call))
	if grid != "" {
		b.WriteString(adifField("GRIDSQUARE", grid))
	}
	b.WriteString(adifField("QSO_DATE", start.UTC().Format("20060102")))
	b.WriteString(adifField("TIME_ON", start.UTC().Format("150405")))
	b.WriteString(adifField("TIME_OFF", time.Now().UTC().Format("150405")))
	b.WriteString(adifField("BAND", band))
	b.WriteString(adifField("FREQ", mhz))
	b.WriteString(adifField("MODE", "MFSK"))
	b.WriteString(adifField("SUBMODE", "KOGGECHAT"))
	b.WriteString(adifField("COMMENT", prof))
	b.WriteString(adifField("RST_SENT", q.Sent))
	b.WriteString(adifField("RST_RCVD", q.Rcvd))
	b.WriteString(adifField("STATION_CALLSIGN", my))
	if myGrid != "" {
		b.WriteString(adifField("MY_GRIDSQUARE", myGrid))
	}
	b.WriteString("<EOR>\n")

	// Eén schrijver tegelijk: twee contacten die vlak na elkaar gelogd worden,
	// mogen niet allebei de kop schrijven of door elkaar heen schrijven. En
	// mislukt het schrijven, dan geen "gelogd" maar een duidelijke melding
	// (review 23-12-2026).
	// Mislukt het schrijven, dan geen "gelogd": het contact blijft bewaard en
	// gaat bij het volgende contact mee het logboek in (review 24-12-2026).
	geschreven, err := e.logboekIn(adifRecord{q: q, rec: b.String()})
	if err != nil {
		log.Printf("ADIF-logboek: %v", err)
		e.setNotice("Het contact met " + call + " kon niet in het logboek worden geschreven: " + err.Error())
	}
	for _, g := range geschreven {
		e.mu.Lock()
		e.qsoLog = append(e.qsoLog, g)
		e.mu.Unlock()
		e.hub.Broadcast("logged", g)
	}

	rec := b.String()
	if e.gt != nil && e.gt.Aan() {
		e.gt.StuurGelogd(start, time.Now(), call, grid, hz, "KOGGE "+prof, q.Sent, q.Rcvd, my, myGrid)
	}
	go func() {
		defer e.vangPanic("QSO-upload")
		e.uploadQSO(rec)
	}()
}

// adifMu: het ADIF-bestand heeft één schrijver tegelijk.
var adifMu sync.Mutex

// adifKop: de kop van een nieuw logboek. PROGRAMID is 10 tekens lang.
const adifKop = "KOGGE Chat ADIF-logboek\n<ADIF_VER:5>3.1.4\n<PROGRAMID:10>KOGGE Chat\n<EOH>\n"

// adifRecord: een contact dat nog in het logboek moet.
type adifRecord struct {
	q   LoggedQSO
	rec string
}

// adifWacht: contacten waarvan het schrijven mislukte (onder adifMu).
var adifWacht []adifRecord

// logboekIn schrijft eerst wat er nog wacht en dan dit contact. Geeft de
// contacten terug die nu werkelijk in het bestand staan.
func (e *Engine) logboekIn(r adifRecord) ([]LoggedQSO, error) {
	adifMu.Lock()
	defer adifMu.Unlock()
	adifWacht = append(adifWacht, r)
	var gedaan []LoggedQSO
	for len(adifWacht) > 0 {
		if err := schrijfADIFLocked(adifWacht[0].rec); err != nil {
			return gedaan, err
		}
		gedaan = append(gedaan, adifWacht[0].q)
		adifWacht = adifWacht[1:]
	}
	return gedaan, nil
}

// schrijfADIF voegt een record toe aan het logboek en meldt elke fout.
func (e *Engine) schrijfADIF(rec string) error {
	adifMu.Lock()
	defer adifMu.Unlock()
	return schrijfADIFLocked(rec)
}

func schrijfADIFLocked(rec string) error {
	p := filepath.Join(docDir(), "koggechat_log.adi")
	f, err := os.OpenFile(p, os.O_APPEND|os.O_WRONLY|os.O_CREATE, 0o644)
	if err != nil {
		return err
	}
	if st, err := f.Stat(); err == nil && st.Size() == 0 {
		if _, err := f.WriteString(adifKop); err != nil {
			f.Close()
			return err
		}
	}
	if _, err := f.WriteString(rec); err != nil {
		f.Close()
		return err
	}
	if err := f.Sync(); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

// ------------------------------------------------------------ status

func (e *Engine) State() map[string]any {
	// De updatekijker leest de instellingen zelf onder e.mu, dus zijn stand
	// moet buiten het slot opgehaald worden - anders staat het programma
	// stil op zijn eigen grendel.
	updStand := e.upd.Stand()
	e.mu.Lock()
	defer e.mu.Unlock()
	now := time.Now()
	mt := e.rig.LastMeters()
	rigOK := e.rig.Live()
	e.rig.mu.Lock()
	rigStatus, freq := e.rig.Status, e.rig.FreqHz
	e.rig.mu.Unlock()
	if e.cfg.DemoMode {
		freq = e.cfg.dialHz()
	}
	return map[string]any{
		"utc":  now.UTC().Format("15:04:05"),
		"mode": e.cfg.Mode, "bw": curProfile().Bandwidth(),
		"transmitting": e.transmitting, "tuning": e.tuning,
		"txBegin": e.txBegin.UnixMilli(), "txDuur": e.txDuur.Milliseconds(),
		"txLevel": e.cfg.TxLevel, "autoALC": e.cfg.AutoALC, "alcInfo": e.alcInfo, "rigALC": e.rig.KanALC(),
		"rf":     e.rfStand(),
		"versie": Versie,
		"fase":   Fase,
		"update": updStand,
		"baken":  e.bakenStand(),
		"post":   e.postStand(),
		"melden": e.cfg.Melden, "band": e.cfg.Band, "dialHz": freq, "rigStatus": rigStatus, "rigOK": rigOK,
		"meters": mt,
		"level":  e.level, "audioErr": e.audioErr, "geenAudio": e.geenAudio(now), "demo": e.cfg.DemoMode, "myCall": e.cfg.MyCall, "myGrid": e.cfg.MyGrid,
		"rigModel": e.cfg.RigModel,
		"bandNiet": e.bandenNiet(),
	}
}

// meldStatusGT stuurt de stand van zaken naar GridTracker: waar we staan, of
// we zenden, en met wie we in gesprek zijn.
func (e *Engine) meldStatusGT() {
	e.mu.Lock()
	dial := e.cfg.dialHz()
	mode := e.cfg.Mode
	my, myGrid := strings.ToUpper(e.cfg.MyCall), strings.ToUpper(e.cfg.MyGrid)
	zendt := e.transmitting
	chatFreq := int(e.cfg.ChatFreq)
	chat := e.chat
	e.mu.Unlock()
	peer, peerGrid := "", ""
	if chat != nil {
		peer, peerGrid = chat.Peer()
	}
	e.gt.StuurStatus(dial, "KOGGE "+mode, peer, my, myGrid, peerGrid,
		chatFreq, chatFreq, zendt, true, "")
}

// ZetBand schakelt naar een band: dialfrequentie naar de set, en als de modus
// de band volgt ook het profiel erbij. Zowel de bandknoppen als de bakenronde
// lopen hierlangs, zodat ze niet uit elkaar kunnen lopen.
func (e *Engine) ZetBand(naam string) {
	e.mu.Lock()
	e.cfg.Band = naam
	hz := e.cfg.dialHz()
	demo := e.cfg.DemoMode
	wissel := ""
	if e.cfg.AutoProfile {
		if p := profielVoorBand(hz); p != e.cfg.Mode {
			e.cfg.Mode = p
			wissel = p
		}
	}
	e.mu.Unlock()
	if wissel != "" {
		e.Halt()
		e.applyConfig()
		switch wissel {
		case "CHAT-N":
			e.setNotice("Smal (CHAT-N) aangezet: op HF haalt dat ruim 4 dB meer uit hetzelfde vermogen.")
		case "CHAT-M":
			e.setNotice("Midden (CHAT-M) aangezet: 300 Hz, ruim 2 dB gevoeliger dan breed en bijna twee keer zo snel als smal.")
		default:
			e.setNotice("Breed (CHAT-W) aangezet: op VHF en hoger is snelheid meestal nuttiger dan gevoeligheid.")
		}
	}
	if !demo {
		go func() {
			defer e.vangPanic("afstemmen")
			e.zetFreq(hz)
		}()
	}
}

// zetFreq stuurt de set naar een frequentie. Weigert de set die (NG), dan zit
// de band er vrijwel zeker niet op: dan een begrijpelijke melding, en de knop
// van die band gaat grijs tot de set hem wel aanneemt.
func (e *Engine) zetFreq(hz int64) {
	// Vangrail: nooit afstemmen terwijl er gezonden wordt, langs welke weg
	// de opdracht ook komt. De bediening weigert het al eerder, met uitleg.
	if e.zendBezig() {
		log.Printf("afstemmen naar %d Hz overgeslagen: er wordt gezonden", hz)
		return
	}
	e.mu.Lock()
	band := e.cfg.Band
	e.mu.Unlock()
	err := e.rig.SetFreq(hz)
	e.mu.Lock()
	if e.bandNiet == nil {
		e.bandNiet = map[string]bool{}
	}
	var w weigering
	if errors.As(err, &w) {
		e.bandNiet[band] = true
	} else if err == nil {
		delete(e.bandNiet, band)
	}
	e.mu.Unlock()
	switch {
	case err == nil:
	case errors.As(err, &w):
		e.setNotice(fmt.Sprintf("De transceiver kan niet naar %s MHz: de %s-band zit waarschijnlijk niet op deze set. "+
			"Kies een andere band, of pas de frequentie aan onder Instellingen > Banden.", mhzTekst(hz), band))
	default:
		e.setNotice("CAT: " + err.Error())
	}
}

// mhzTekst: 144180000 wordt "144,180".
func mhzTekst(hz int64) string {
	return strings.Replace(fmt.Sprintf("%.3f", float64(hz)/1e6), ".", ",", 1)
}

// bandenNiet: de banden die de set geweigerd heeft, voor op het scherm.
func (e *Engine) bandenNiet() []string {
	l := []string{}
	for b := range e.bandNiet {
		l = append(l, b)
	}
	sort.Strings(l)
	return l
}

// bakenStand verpakt de stand van de bakenronde voor het scherm.
func (e *Engine) bakenStand() map[string]any {
	if e.baken == nil {
		return map[string]any{"aan": false}
	}
	aan, over, band, laatste, aantal := e.baken.Stand()
	return map[string]any{"aan": aan, "over": over, "band": band,
		"laatste": laatste, "aantal": aantal}
}

// postStand vertelt hoeveel er in de postbus ligt te wachten.
func (e *Engine) postStand() map[string]any {
	if e.post == nil {
		return map[string]any{"wacht": 0}
	}
	n, laatste := e.post.Wachtend()
	// de eerste paar wachtende berichten gaan mee naar het scherm, zodat het
	// paneel rechtsonder laat zien wat er klaarstaat zonder dat je het
	// postbusvenster hoeft te openen
	var kort []map[string]any
	for _, it := range e.post.Lijst() {
		if it.Status != "wacht" && it.Status != "bezig" {
			continue
		}
		kort = append(kort, map[string]any{"aan": it.Aan, "tekst": it.Tekst,
			"status": it.Status, "pogingen": it.Pogingen})
		if len(kort) >= 4 {
			break
		}
	}
	return map[string]any{"wacht": n, "laatste": laatste, "items": kort}
}

// bandRanden: de amateurbanden in IARU regio 1, ruim genomen. Daarmee herkent
// KOGGE Chat op welke band de set staat als je aan de knop draait.
var bandRanden = []struct {
	naam     string
	van, tot int64
}{
	{"160m", 1_810_000, 2_000_000}, {"80m", 3_500_000, 4_000_000}, {"60m", 5_250_000, 5_450_000},
	{"40m", 7_000_000, 7_300_000}, {"30m", 10_100_000, 10_150_000}, {"20m", 14_000_000, 14_350_000},
	{"17m", 18_068_000, 18_168_000}, {"15m", 21_000_000, 21_450_000}, {"12m", 24_890_000, 24_990_000},
	{"10m", 28_000_000, 29_700_000}, {"6m", 50_000_000, 54_000_000}, {"2m", 144_000_000, 148_000_000},
	{"70cm", 430_000_000, 440_000_000}, {"23cm", 1_240_000_000, 1_300_000_000},
}

// bandBij geeft de band waar een frequentie in valt, of "" daarbuiten.
func bandBij(hz int64) string {
	for _, b := range bandRanden {
		if hz >= b.van && hz <= b.tot {
			return b.naam
		}
	}
	return ""
}

// volgBand: draai je aan de knop van de set naar een andere band, dan springt
// de bandknop mee. De set wordt daarbij niet opnieuw afgestemd: jij hebt hem
// ergens neergezet, en daar blijft hij. Pas na twee uitvragen achter elkaar
// op dezelfde band, zodat het niet heen en weer springt terwijl je draait.
func (e *Engine) volgBand() {
	if e.rig.Transmitting() {
		return
	}
	e.rig.mu.Lock()
	hz, ok := e.rig.FreqHz, e.rig.OK
	e.rig.mu.Unlock()
	b := bandBij(hz)
	e.mu.Lock()
	if !ok || b == "" || b == e.cfg.Band || !e.cfg.VolgBand {
		e.volgKandidaat, e.volgTel = "", 0
		e.mu.Unlock()
		return
	}
	if b != e.volgKandidaat {
		e.volgKandidaat, e.volgTel = b, 1
		e.mu.Unlock()
		return
	}
	e.volgTel++
	if e.volgTel < 2 {
		e.mu.Unlock()
		return
	}
	// alleen overnemen als die band in de lijst staat
	bestaat := false
	for _, x := range e.cfg.Bands {
		if x.Name == b {
			bestaat = true
		}
	}
	if !bestaat {
		e.mu.Unlock()
		return
	}
	e.cfg.Band = b
	e.volgKandidaat, e.volgTel = "", 0
	delete(e.bandNiet, b)
	wissel := ""
	if e.cfg.AutoProfile {
		if p := profielVoorBand(hz); p != e.cfg.Mode {
			e.cfg.Mode, wissel = p, p
		}
	}
	c := *e.cfg
	e.mu.Unlock()
	e.bewaar(&c)
	if wissel != "" {
		e.Halt()
		e.applyConfig()
	}
	e.setNotice(fmt.Sprintf("De set staat op %s MHz: band %s gekozen.", mhzTekst(hz), b))
}

// rfStand: de vermogensknop van de set voor het scherm. kan = de set laat
// zich via CAT instellen; pct = stand in procenten; max = watt bij 100 %.
func (e *Engine) rfStand() map[string]any {
	if e.cfg.DemoMode {
		return map[string]any{"kan": false}
	}
	pct, ok := e.rig.Vermogen()
	return map[string]any{"kan": e.rig.KanVermogen() && ok, "pct": pct, "max": e.cfg.maxWattOp(e.cfg.dialHz())}
}

// laatPoortLos geeft de CAT-poort vrij voor een ander programma. Eerst gaat
// de zender uit: bij CAT-PTT kan dat alleen over deze poort, en sluiten we
// hem terwijl de set zendt, dan krijgt KOGGE Chat hem niet meer op ontvangst.
// Bevestigt de set het loslaten niet, dan blijft de poort open.
func (e *Engine) laatPoortLos() (bool, string) {
	if ok, msg := e.maakPoortVrij(); !ok {
		return false, msg
	}
	e.rig.mu.Lock()
	e.rig.Status, e.rig.OK = "CAT losgelaten - de poort is vrij voor een ander programma", false
	e.rig.mu.Unlock()
	e.mu.Lock()
	poort := e.cfg.Port
	e.mu.Unlock()
	e.setNotice("CAT losgelaten: " + nietsOf(poort, "de poort") + " is nu vrij voor een ander programma")
	return true, ""
}

// maakPoortVrij stopt het zenden en sluit daarna de CAT-poort. Bevestigt de
// set het loslaten van de PTT niet, dan blijft de poort open (false + melding):
// bij CAT-PTT is dat de enige weg om hem nog op ontvangst te krijgen. Gebruikt
// door "poort loslaten" en door de CAT-test in de instellingen.
func (e *Engine) maakPoortVrij() (bool, string) {
	e.Halt()
	if e.rig.Transmitting() || e.rig.SluitVeilig() != nil {
		return false, tr(huidigeTaal(), "De set heeft het loslaten van de PTT niet bevestigd. De poort blijft open, zodat KOGGE Chat hem nog op ontvangst kan zetten. Zet de set zo nodig met de hand op ontvangst en probeer het opnieuw.")
	}
	return true, ""
}

// herstelTxNiveau zet bij de start een onmogelijk laag zendniveau terug.
//
// Onder alcMinNiveau (5%) komt de regeling nooit; zo'n waarde kan alleen uit
// een oude versie stammen, waarin de regeling doorliep tot er niets meer
// overbleef als de set geen vermogen meldde. Alles daarboven is een echte
// stand: een set met een hoge USB MOD Level (zoals een IC-7300 op de
// fabrieksinstelling) heeft aan 6 tot 8% al genoeg. Die terugzetten naar 25%
// zou de set ruim drie keer te hard aansturen (19-12-2026).
func (e *Engine) herstelTxNiveau() {
	e.mu.Lock()
	if e.cfg.AutoALC && e.cfg.TxLevel > 0 && e.cfg.TxLevel < alcMinNiveau {
		oud := e.cfg.TxLevel
		e.cfg.TxLevel = alcGeenVermogenBodem
		c := *e.cfg
		e.mu.Unlock()
		e.bewaar(&c)
		e.setNotice(fmt.Sprintf("Het zendniveau stond op %.0f%%, te laag om nog iets uit te sturen; "+
			"teruggezet op %.0f%%. Kijk of de set nu wel vermogen meldt.",
			oud*100, alcGeenVermogenBodem*100))
		return
	}
	e.mu.Unlock()
}

// pttVoorloop: zo lang na PTT-aan begint de audio.
const pttVoorloop = 60 * time.Millisecond

// audioFout zet "audio-uitgang:" voor een fout, behalve als de fout zelf al
// met "audio-uitgang" begint (anders stond het er twee keer).
func audioFout(err error) error {
	if strings.HasPrefix(strings.ToLower(err.Error()), "audio-uitgang") {
		return err
	}
	return fmt.Errorf("audio-uitgang: %w", err)
}
