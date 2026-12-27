// KOGGE Chat - chatmode voor de korte golf
// Copyright (c) 2026 Richard A. Hendriksen, PD3RAH
// Vrije software onder de MIT-licentie; zie het bestand LICENSE.

package main

import (
	"errors"
	"fmt"
	"log"
	"math"
	"os"
	"sort"
	"strings"
	"sync"
	"time"

	"kogge/modem"
)

// ChatEngine koppelt de KOGGE-CHAT verbindingslaag aan de audio van het programma.
// Anders dan de berichtmodi loopt CHAT niet op de UTC-klok: de ontvanger zoekt
// doorlopend naar preambles in de audiostroom en antwoordt zodra een burst compleet is.

type pendingBurst struct {
	start    int   // sample-index in de absolute telling
	headAt   int64 // wanneer de kop binnen is
	endAt    int64 // wanneer de hele burst binnen is (-1 = nog onbekend)
	freq     float64
	done     bool
	nData    int
	attempts int
}

// Sloten in de chatlaag, altijd in deze volgorde te pakken:
//
//	pollMu -> mu -> Engine.mu
//
// mu beschermt de verbinding (link) en alles wat de interface leest. De
// ARQ-toestandsmachine in link is zelf niet thread-safe: de planner (Tick,
// OnBurst) en de webinterface, de postbus en het baken (SendText, Connect,
// Beacon) komen er allemaal aan, dus elke aanroep op link gebeurt onder mu.
// pollMu beschermt de zoek- en wachttoestand van de planner. Die wordt alleen
// door Poll gebruikt en door Configure teruggezet; het zware DSP-werk (zoeken
// en decoderen) gebeurt onder pollMu maar buiten mu, zodat de interface
// daar nooit op hoeft te wachten.
type ChatEngine struct {
	mu   sync.Mutex
	eng  *Engine
	link *modem.ChatLink
	prof modem.ChatProfile

	kanaalVol bool      // onder mu: gelezen door Status
	waiting   bool      // onder mu: wacht op een vrij kanaal
	wachtTot  time.Time // tot wanneer hoogstens op een vrij kanaal gewacht wordt

	pollMu   sync.Mutex
	searched int64 // tot welk sample is al gezocht
	// tot waar er per mode al gezocht is, en vanaf waar de audio meetelt; zo
	// wordt een burst van vóór een Configure niet nog eens verwerkt
	doorzocht  map[string]int64
	vanaf      int64
	demo       bool // de audio komt van het demostation
	pend       []*pendingBurst
	begin      time.Time // nulpunt van now
	txUntil    time.Time
	busySince  time.Time // sinds wanneer staat er een uitzending te wachten
	lastSearch time.Time
	senseIn    []complex128 // werkbuffers voor senseChannel
	senseOut   []complex128
	senseAudio []float64
	senseVerm  []float64

	werkDoor     string // onder mu: apparaat dat het laatste zendwerk klaarzette
	wachtOpnieuw bool   // onder mu: nieuw zendwerk, de wachttijd begint opnieuw

	outSeq int              // volgnummer van eigen uitgaande berichten
	msgs   []map[string]any // berichten van het lopende gesprek, voor het scherm
	// msgMu beschermt alleen msgs. Met een EIGEN slot, want de berichten
	// worden weggeschreven vanuit plaatsen die c.mu al vasthouden (SendText,
	// SendPhoto) en vanuit plaatsen die dat niet doen (onEvent). Hetzelfde
	// slot nog eens pakken zou meteen klem lopen.
	msgMu sync.Mutex

	// gegevens van het lopende contact, voor het logboek
	qsoCall, qsoGrid string
	qsoStart         time.Time
	// band en dialfrequentie bij het begin van het contact: wie tijdens een
	// verbinding van band wisselt, logde anders de nieuwe band (23-12-2026)
	qsoBand   string
	qsoHz     int64
	qsoSent   int
	qsoLogged bool
}

// LogNow logt het lopende contact meteen, op verzoek van de gebruiker.
func (c *ChatEngine) LogNow() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.logQSO()
}

// logQSO schrijft het afgelopen contact één keer in het logboek.
func (c *ChatEngine) logQSO() {
	if c.qsoCall == "" || c.qsoLogged {
		return
	}
	c.qsoLogged = true
	rcvd := c.qsoSent
	if c.link != nil {
		rcvd = c.link.PeerSNR()
	}
	call, grid, sent, start, band, hz := c.qsoCall, c.qsoGrid, c.qsoSent, c.qsoStart, c.qsoBand, c.qsoHz
	go func() {
		defer c.eng.vangPanic("logboek")
		c.eng.LogChat(call, grid, sent, rcvd, start, band, hz)
	}()
	c.qsoCall = ""
}

func NewChatEngine(e *Engine) *ChatEngine {
	return &ChatEngine{eng: e, begin: time.Now()}
}

// Configure (her)start de chatlaag.
func (c *ChatEngine) Configure(cfg *Config) {
	// eerst de planner stilzetten, dan pas de verbinding vervangen: anders
	// werkt een lopende Poll nog met de oude verbinding en de oude
	// zoektoestand verder
	c.pollMu.Lock()
	defer c.pollMu.Unlock()
	c.mu.Lock()
	defer c.mu.Unlock()
	oud := c.prof
	c.prof = modem.ChatProfileByName(cfg.Mode)
	if c.prof.NSPS == 0 { // nooit met een leeg profiel verder
		c.prof = modem.ChatWide
	}
	c.zoekVerder(oud, cfg.DemoMode)
	lc := modem.DefaultChatConfig()
	lc.MyCall, lc.MyGrid = cfg.MyCall, cfg.MyGrid
	lc.Profile = c.prof
	lc.Beacon = cfg.ChatBeacon
	lc.FixLevel = -1
	if cfg.ChatLevel >= 0 {
		lc.FixLevel = cfg.ChatLevel
	}
	lc.Tune()
	c.link = modem.NewChatLink(lc)
	c.link.Events = c.onEvent
	c.werkDoor, c.wachtOpnieuw = "", true
	if cfg.ChatBeacon {
		c.link.ArmBeacon(c.now())
	}
}

// zoekVerder bepaalt vanaf waar er na een Configure gezocht wordt. Eerder begon
// het zoeken opnieuw in de laatste 30 s audio: een oproep die al beantwoord was,
// kwam na Opslaan nog eens binnen, en het programma antwoordde vanzelf weer
// (review 27-12-2026). Audio die in deze mode nog niet bekeken is, telt wel mee;
// die van vóór het aan- of uitzetten van de demo niet. Met pollMu en mu vast.
func (c *ChatEngine) zoekVerder(oud modem.ChatProfile, demo bool) {
	if demo != c.demo {
		c.eng.mu.Lock()
		c.vanaf = c.eng.total
		c.eng.mu.Unlock()
		c.demo, c.searched, c.pend, c.doorzocht = demo, c.vanaf, nil, nil
		return
	}
	if oud.Name == c.prof.Name {
		return // gewoon verder, ook met een burst die nog binnenkomt
	}
	if c.doorzocht == nil {
		c.doorzocht = map[string]int64{}
	}
	c.doorzocht[oud.Name] = c.searched
	c.searched = max(c.doorzocht[c.prof.Name], c.vanaf)
	c.pend = nil
}

// now is de tijd voor de verbinding, in seconden. Hij loopt gelijkmatig door
// als de klok van de pc verzet wordt; anders kwamen de roepnaam en de
// herhalingen minuten te laat (review 26-12-2026).
func (c *ChatEngine) now() float64 {
	if c.begin.IsZero() {
		return float64(time.Now().UnixNano()) / 1e9
	}
	return float64(c.begin.UnixNano())/1e9 + time.Since(c.begin).Seconds()
}

func (c *ChatEngine) onEvent(ev modem.ChatEvent) {
	switch ev.Kind {
	case "message":
		m := ev.Message
		out := map[string]any{"from": ev.Call, "snr": ev.SNR, "utc": time.Now().UTC().Format("15:04")}
		if m.Kind == modem.MsgText {
			out["kind"] = "text"
			out["text"] = m.Text
		} else {
			out["kind"] = "image"
			out["w"], out["h"] = m.ImgSize.W, m.ImgSize.H
			out["partial"] = m.Partial
			out["png"] = pngDataURL(m.Image, m.ImgSize.W, m.ImgSize.H)
		}
		c.bewaarMsg(out)
		c.eng.hub.Broadcast("chatmsg", out)
	case "cq":
		c.eng.hub.Broadcast("chatcq", map[string]any{"call": ev.Call, "grid": ev.Grid,
			"snr": ev.SNR, "utc": time.Now().UTC().Format("15:04")})
	case "connect":
		c.qsoCall, c.qsoGrid, c.qsoStart = ev.Call, ev.Grid, time.Now()
		c.qsoSent, c.qsoLogged = ev.SNR, false
		if c.eng != nil { // volgorde c.mu -> e.mu is toegestaan
			c.eng.mu.Lock()
			c.qsoBand, c.qsoHz = c.eng.cfg.Band, c.eng.cfg.dialHz()
			c.eng.mu.Unlock()
		}
		c.eng.hub.Broadcast("chatev", map[string]any{"kind": ev.Kind, "text": ev.Text,
			"call": ev.Call, "grid": ev.Grid, "snr": ev.SNR})
	case "disconnect":
		c.logQSO()
		c.eng.hub.Broadcast("chatev", map[string]any{"kind": ev.Kind, "text": ev.Text})
	default:
		m := map[string]any{"kind": ev.Kind, "text": ev.Text,
			"call": ev.Call, "pct": ev.Pct, "snr": ev.SNR}
		// "afgeleverd" komt van een tegenstation; een testuitzending heeft
		// niemand die het bevestigt, dus daar is "klaar" het eindpunt
		if strings.HasSuffix(ev.Text, " afgeleverd") || ev.Text == "testuitzending klaar" {
			m["done"] = c.outSeq
			c.markeerAfgeleverd(c.outSeq)
			// de postbus wacht hierop: nu pas weet hij dat het bericht er is
			if c.eng != nil && c.eng.post != nil && strings.HasSuffix(ev.Text, " afgeleverd") {
				seq := c.outSeq
				go func() {
					defer c.eng.vangPanic("postbus")
					c.eng.post.Afgeleverd(seq)
				}()
			}
		} else if ev.Kind == "progress" {
			m["id"] = c.outSeq
		}
		c.eng.hub.Broadcast("chatev", m)
	}
}

// bewaarMsg houdt de berichten van het lopende gesprek vast, zodat het
// venster na herladen of later openen niet leeg is terwijl het QSO loopt.
// Alleen het scherm wordt hiermee gevuld; het logboek staat hier los van.
func (c *ChatEngine) bewaarMsg(m map[string]any) {
	c.msgMu.Lock()
	c.msgs = append(c.msgs, m)
	if len(c.msgs) > 60 {
		c.msgs = c.msgs[len(c.msgs)-60:]
	}
	c.msgMu.Unlock()
}

func (c *ChatEngine) bewaarEnZend(m map[string]any) {
	c.bewaarMsg(m)
	c.eng.hub.Broadcast("chatmsg", m)
}

// markeerAfgeleverd onthoudt bij een bewaard eigen bericht dat het is
// afgeleverd (of, bij een proef, uitgezonden), zodat het venster na herladen
// of een taalwissel niet weer "verzenden…" toont.
func (c *ChatEngine) markeerAfgeleverd(id int) {
	c.msgMu.Lock()
	defer c.msgMu.Unlock()
	for i := len(c.msgs) - 1; i >= 0; i-- {
		m := c.msgs[i]
		if mine, _ := m["mine"].(bool); mine {
			if v, _ := m["id"].(int); v == id {
				kopie := make(map[string]any, len(m)+1)
				for k, w := range m {
					kopie[k] = w
				}
				kopie["klaar"] = true
				c.msgs[i] = kopie
				return
			}
		}
	}
}

// Msgs geeft wat er van het gesprek bewaard is.
func (c *ChatEngine) Msgs() []map[string]any {
	c.msgMu.Lock()
	defer c.msgMu.Unlock()
	return append([]map[string]any(nil), c.msgs...)
}

// Status voor de interface.
func (c *ChatEngine) Status() map[string]any {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.link == nil {
		return map[string]any{"state": "uit"}
	}
	st := map[int]string{modem.StIdle: "vrij", modem.StCalling: "verbinden", modem.StConnected: "verbonden",
		modem.StUitzending: "uitzenden"}
	blkOK, blkBad := c.link.Blocks()
	var heard []map[string]any
	now := c.now()
	// een kopie onder e.mu: /api/config kan de instellingen intussen
	// vervangen (volgorde c.mu -> e.mu is toegestaan)
	c.eng.mu.Lock()
	cfg := *c.eng.cfg
	c.eng.mu.Unlock()
	dial := cfg.dialHz()
	for _, h := range c.link.Heard {
		if now-h.At < 1800 {
			heard = append(heard, map[string]any{"call": h.Call, "grid": h.Grid, "snr": h.SNR, "freq": h.Freq,
				"ago": int(now - h.At)})
			// wie we horen, geven we door aan de kaartserver; de melder zelf
			// let erop dat hetzelfde station niet elke paar seconden opnieuw
			// gemeld wordt
			if now-h.At < 120 && cfg.MyCall != "" && !cfg.DemoMode {
				c.eng.melder.MeldGehoord(h.Call, h.Grid, dial+int64(h.Freq), c.prof.Name,
					float64(h.SNR), time.Now().Unix()-int64(now-h.At), cfg.MyCall, cfg.MyGrid)
			}
			// en hetzelfde naar GridTracker, in de vorm van een FT8-regel;
			// niet vaker dan eens per halve minuut per station
			if gt := c.eng.gt; gt != nil && gt.Aan() && !cfg.DemoMode && now-h.At < 120 &&
				gt.MagMelden(h.Call, 30*time.Second) {
				tekst := "CQ " + h.Call
				if len(h.Grid) >= 4 {
					tekst += " " + h.Grid[:4]
				}
				gt.StuurDecode(time.Now().Add(-time.Duration(now-h.At)*time.Second),
					h.SNR, 0, int(h.Freq), tekst)
			}
		}
	}
	return map[string]any{
		"state": st[c.link.State()], "peer": c.link.Peer(), "level": c.link.Level(),
		"peerSnr": c.link.PeerSNR(), "sending": c.link.Sending(), "heard": heard,
		"bw": c.prof.Bandwidth(), "profile": c.prof.Name, "busy": c.kanaalVol,
		"waiting":  c.waiting,
		"wachtNog": wachtNog(c.waiting, c.wachtTot),
		"freq":     cfg.ChatFreq, "txFreq": c.txFreq(),
		"snr": c.link.MySNR(), "peerGrid": c.link.PeerGrid(),
		"blocksOK": blkOK, "blocksBad": blkBad,
	}
}

// --------------------------------------------------------------- audio-lus

// Poll wordt elke ~100 ms aangeroepen vanuit de scheduler.
func (c *ChatEngine) Poll() {
	c.pollMu.Lock()
	defer c.pollMu.Unlock()
	c.mu.Lock()
	if c.link == nil {
		c.mu.Unlock()
		return
	}
	prof := c.prof
	c.mu.Unlock()

	now := c.now()
	// kanaalgevoel: is er signaal in onze band?
	busy := c.senseChannel(prof) || c.burstOnderweg(prof)
	c.mu.Lock()
	c.kanaalVol = busy
	c.mu.Unlock()
	c.mu.Lock()
	pending := c.link.Pending(now)
	// De wachttijd hoort bij wat er nu wacht. Is dat vervallen (Stop TX) of
	// vervangen, dan begint hij opnieuw; anders werd een nieuwe CQ meteen
	// geschrapt om de wachttijd van de vorige (review 27-12-2026).
	if c.wachtOpnieuw || !c.link.Klaargezet() {
		c.busySince = time.Time{}
	}
	c.wachtOpnieuw = false
	c.mu.Unlock()
	// Staat er een uitzending klaar en is het kanaal al maxBusyWait seconden
	// bezet, dan gaat hij er níet alsnog uit (eerder wel): lang bezet is geen
	// bewijs dat zenden kan. De wachtende uitzending wordt geschrapt, een
	// verbinding wordt hier gesloten, met een melding (review 25-12-2026).
	if busy && pending {
		if c.busySince.IsZero() {
			c.busySince = time.Now()
		}
		if time.Since(c.busySince) > maxBusyWait {
			c.busySince = time.Time{}
			c.mu.Lock()
			if c.link != nil {
				c.link.AnnuleerWachtend()
				c.link.Afbreken("kanaal te lang bezet, niet uitgezonden")
			}
			c.mu.Unlock()
			go c.eng.setNotice("Het kanaal was langer dan 2,5 minuut bezet; de wachtende uitzending is niet verstuurd. Is de band stil, kies dan in de set een breder filter (2,4 kHz of meer).")
			pending = false
		}
	} else if !busy {
		c.busySince = time.Time{}
	}
	c.mu.Lock()
	c.waiting = busy && pending
	if c.waiting {
		c.wachtTot = c.busySince.Add(maxBusyWait)
	}
	c.mu.Unlock()
	if time.Now().Before(c.txUntil) {
		busy = true
	}
	// Tune, auto-ALC of een burst die nog opruimt: de verbinding wacht, net
	// als bij een bezet kanaal, in plaats van eroverheen te zenden
	if c.eng.zendBezig() {
		busy = true
	}
	// zoeken naar bursts; dit is het zware werk en gebeurt buiten mu
	c.search(prof)
	c.processPending(prof)
	// is er net een kop gelezen van een burst die nog doorloopt, dan nu al
	// wachten en niet pas in de volgende ronde (review 26-12-2026)
	if c.burstOnderweg(prof) {
		busy = true
	}

	door := c.eng.zendDoor()
	c.eng.mu.Lock()
	gen := c.eng.haltGen
	c.eng.mu.Unlock()
	if syms, f0 := c.volgendeBurst(now, busy); syms != nil {
		c.transmitGen(syms, f0, gen, door)
	}
}

// maxBusyWait: zo lang wacht het programma hoogstens op een vrij kanaal.
// Langer dan de langste burst die het protocol kent (CHAT-N, 24 blokken:
// 146 s), zodat een station nooit dwars door het bericht van een ander gesprek
// heen zendt; een vaste draaggolf blokkeert het zenden hoogstens zo lang
// (19-12-2026; was 20 s).
const maxBusyWait = 150 * time.Second

// senseNF: lengte van de FFT voor het kanaalgevoel (ongeveer 170 ms bij 12 kHz).
const senseNF = 2048

// senseVenster is het Hann-venster voor het kanaalgevoel; vast, dus één keer
// uitgerekend in plaats van tien keer per seconde.
var senseVenster = func() []float64 {
	w := make([]float64, senseNF)
	for i := range w {
		w[i] = 0.5 - 0.5*math.Cos(2*math.Pi*float64(i)/senseNF)
	}
	return w
}()

// senseChannel meet of er energie in de chatband staat. Wordt alleen vanuit
// Poll aangeroepen (onder pollMu); de buffers zijn daarom van de chatlaag
// zelf en worden hergebruikt.
func (c *ChatEngine) senseChannel(prof modem.ChatProfile) bool {
	e := c.eng
	nf := senseNF
	if c.senseIn == nil {
		c.senseIn = make([]complex128, nf)
		c.senseOut = make([]complex128, nf)
		c.senseAudio = make([]float64, nf*senseBlokken)
		c.senseVerm = make([]float64, nf/2)
	}
	in, out := c.senseIn, c.senseOut
	// Luisteren waar we gaan zenden: bij een verbinding is dat de frequentie
	// van het tegenstation, niet de ingestelde (19-12-2026). Volgorde c.mu -> e.mu.
	c.mu.Lock()
	chatFreq := c.txFreq()
	c.mu.Unlock()
	e.mu.Lock()
	if e.total < int64(nf) {
		e.mu.Unlock()
		return false
	}
	// zoveel blokken als er audio is, de nieuwste eerst
	n := 0
	for ; n < senseBlokken; n++ {
		van := e.total - int64(nf) - int64(n*nf/2)
		if van < 0 || e.total-van > ringLen {
			break
		}
		for i := 0; i < nf; i++ {
			c.senseAudio[n*nf+i] = e.ring[(van+int64(i))%ringLen]
		}
	}
	e.mu.Unlock()
	verm := c.senseVerm
	for i := range verm {
		verm[i] = 0
	}
	for b := 0; b < n; b++ {
		for i := 0; i < nf; i++ {
			in[i] = complex(c.senseAudio[b*nf+i]*senseVenster[i], 0)
		}
		modem.FFTPlan(nf).Transform(out, in)
		for i := range verm {
			verm[i] += real(out[i])*real(out[i]) + imag(out[i])*imag(out[i])
		}
	}
	return kanaalNiveau(verm, chatFreq, prof.Bandwidth()) > senseDrempel
}

// senseBlokken: over zoveel half overlappende FFT-blokken wordt gemiddeld
// (samen ongeveer 0,8 s). Eén blok schommelt te veel om ruis van een zwak
// signaal te onderscheiden.
const senseBlokken = 8

// senseDrempel: verhouding tussen het vermogen in de eigen band en de ruis
// ernaast waarboven het kanaal als bezet geldt (listen-before-talk).
const senseDrempel = 1.8

// kanaalNiveau vergelijkt het gemiddelde vermogen per FFT-bin in onze band met
// de ruis binnen het filter van de set. verm is een vermogensspectrum van
// 0 Hz tot de halve bemonsteringsfrequentie.
//
// Eerder werd vergeleken met alles van 0 tot 6 kHz. Een set laat maar tot
// ongeveer 2,7 kHz door, dus de helft daarvan is leeg en gewone bandruis kwam
// al boven de drempel uit: het kanaal leek bijna altijd bezet en herhalingen
// bleven uit (26-12-2026). Nu telt de mediaan van stukjes van 100 Hz: een
// ander signaal in de band verandert die nauwelijks.
func kanaalNiveau(verm []float64, f0, breed float64) float64 {
	df := float64(modem.FS) / 2 / float64(len(verm))
	gem := func(lo, hi float64) float64 {
		a, b := max(int(lo/df), 1), min(int(hi/df), len(verm)-1)
		if b < a {
			return 0
		}
		som := 0.0
		for _, v := range verm[a : b+1] {
			som += v
		}
		return som / float64(b-a+1)
	}
	mediaan := func(x []float64) float64 {
		if len(x) == 0 {
			return 0
		}
		sort.Float64s(x)
		return x[len(x)/2]
	}
	lo, hi := f0-20, f0+breed+20
	// wat er overblijft waar geen enkele set nog iets doorlaat
	var leeg []float64
	for f := 4000.0; f < 5500; f += 100 {
		leeg = append(leeg, gem(f, f+100))
	}
	vloer := 4 * mediaan(leeg)
	var alle, open []float64
	for f := 300.0; f < 2700; f += 100 {
		if f+100 > lo-20 && f < hi+20 {
			continue // onze eigen band
		}
		g := gem(f, f+100)
		alle = append(alle, g)
		if g > vloer {
			open = append(open, g) // dit stukje valt binnen het filter
		}
	}
	if len(open) < 4 {
		open = alle
	}
	// stukjes met een ander signaal erin (ruim 6 dB boven het rustigste
	// kwart) zijn geen ruis en tellen niet mee
	sort.Float64s(open)
	for len(open) > 4 && open[len(open)-1] > 4*open[len(open)/4] {
		open = open[:len(open)-1]
	}
	// uitlopers van een heel sterk signaal verderop (60 dB lager) tellen niet
	sterkst := 0.0
	for _, g := range alle {
		sterkst = max(sterkst, g)
	}
	return gem(lo, hi) / (mediaan(open) + 1e-6*sterkst + 1e-30)
}

// burstOnderweg: er komt een KOGGE-burst binnen die nog niet af is, op de
// frequentie waar we gaan zenden. De kop zegt hoe lang hij duurt, dus dit werkt
// ook bij signalen die te zwak zijn voor senseChannel. Is hij binnen maar nog niet
// gedecodeerd, dan telt hij ook: eerst lezen, dan pas zenden. Alleen vanuit
// Poll (onder pollMu).
func (c *ChatEngine) burstOnderweg(prof modem.ChatProfile) bool {
	c.mu.Lock()
	f0 := c.txFreq()
	c.mu.Unlock()
	for _, p := range c.pend {
		if !p.done && p.endAt >= 0 && math.Abs(p.freq-f0) < prof.Bandwidth()+20 {
			return true
		}
	}
	return false
}

// search zoekt nieuwe preambles in de audio die nog niet onderzocht is.
func (c *ChatEngine) search(prof modem.ChatProfile) {
	if time.Since(c.lastSearch) < 700*time.Millisecond {
		return
	}
	c.lastSearch = time.Now()
	e := c.eng
	hdrSym := modem.ChatKopKlaarSymbolen()
	// om een preamble te vinden is alleen de preamble zelf nodig; het venster mag
	// dus kort zijn, maar we mogen niet voorbij het nog onvolledige deel markeren
	preLen := int64(float64(len(modem.ChatPreamble)+2) / prof.Baud() * modem.FS)
	minNeed := preLen
	e.mu.Lock()
	total := e.total
	e.mu.Unlock()
	if total < minNeed {
		return
	}
	// venster: vanaf waar we gebleven waren, met overlap van één preamble-lengte
	winLen := int64(30 * modem.FS)
	from := c.searched
	if total-from > winLen {
		from = total - winLen
	}
	if total-from < minNeed {
		return
	}
	x := e.windowAbs(from, int(total-from))
	if x == nil {
		return
	}
	e.blank(x)
	// Over de hele doorlaatband zoeken: je hoeft niet op de ander af te stemmen,
	// het programma vindt elk station tussen 250 Hz en 2500 Hz.
	// De kandidaatfrequentie is die van toon 0, dus de bovengrens laat ruimte
	// voor de volle bandbreedte.
	lo, hi := chatScanLo, chatScanHi
	cands := modem.FindBursts(x, prof, lo, hi, 1.4, 8)
	if chatDebug {
		var mx float64
		for _, c := range cands {
			if c.Score > mx {
				mx = c.Score
			}
		}
		var pw float64
		for _, v := range x {
			pw += v * v
		}
		log.Printf("chat/search: %d samples, rms %.4f, %d kandidaten (beste %.2f), pend=%d",
			len(x), math.Sqrt(pw/float64(len(x))), len(cands), mx, len(c.pend))
	}
	for _, cd := range cands {
		abs := from + int64(cd.Start)
		dup := false
		for _, p := range c.pend {
			if absDiff(p.start, int(abs)) < prof.NSPS*2 && math.Abs(p.freq-cd.Freq) < prof.Baud() {
				dup = true
				break
			}
		}
		if dup {
			continue
		}
		c.pend = append(c.pend, &pendingBurst{
			start:  int(abs),
			headAt: abs + int64(float64(hdrSym)/prof.Baud()*modem.FS) + modem.FS/4,
			endAt:  -1,
			freq:   cd.Freq,
		})
	}
	// alles tot kort voor het einde is onderzocht
	c.searched = total - preLen
	if c.searched < 0 {
		c.searched = 0
	}
}

// txFreq geeft de frequentie waarop we nu zenden. Zodra er een tegenstation in
// beeld is, zenden we op diens frequentie: zo hoeft niemand af te stemmen en
// blijft het hele QSO op één plek in de band staan. Aanroepen met c.mu vast:
// de verbinding wordt hier gelezen.
func (c *ChatEngine) txFreq() float64 {
	if c.link != nil && c.link.State() != modem.StIdle && c.link.PeerFreq > 0 {
		f := c.link.PeerFreq
		if f >= chatScanLo && f <= chatScanHi-c.prof.Bandwidth() {
			return f
		}
	}
	c.eng.mu.Lock()
	f := c.eng.cfg.ChatFreq
	c.eng.mu.Unlock()
	return clampF(f, chatFreqMin, chatFreqMax(c.prof))
}

// chatFreqMin en chatFreqMax: binnen dit bereik moet de laagste toon liggen,
// zodat het hele signaal in het zoekgebied van de ontvanger valt
// (chatScanLo–chatScanHi), met 50 Hz marge. Eerder mocht 2400 Hz, waar een
// CHAT-W-signaal tot 2880 Hz loopt en niet gevonden wordt (review 25-12).
const chatFreqMin = 300.0

func chatFreqMax(p modem.ChatProfile) float64 {
	return chatScanHi - p.Bandwidth() - 50
}

// doorzochte audioband (Hz)
const (
	chatScanLo = 250.0
	chatScanHi = 2500.0
)

func absDiff(a, b int) int {
	if a > b {
		return a - b
	}
	return b - a
}

// processPending decodeert bursts zodra er genoeg audio is.
func (c *ChatEngine) processPending(prof modem.ChatProfile) {
	e := c.eng
	e.mu.Lock()
	total := e.total
	e.mu.Unlock()
	var keep []*pendingBurst
	for _, p := range c.pend {
		if p.done {
			continue
		}
		if total < p.headAt {
			keep = append(keep, p)
			continue
		}
		need := p.endAt
		if need < 0 {
			need = p.headAt
		}
		if total < need {
			keep = append(keep, p)
			continue
		}
		span := int(need-int64(p.start)) + prof.NSPS
		x := e.windowAbs(int64(p.start)-int64(prof.NSPS), span+2*prof.NSPS)
		if x == nil {
			continue
		}
		e.blank(x)
		cand := modem.ChatCand{Start: prof.NSPS, Freq: p.freq}
		b := modem.DecodeBurst(x, prof, cand)
		if chatDebug {
			log.Printf("chat/decode: start=%d span=%d -> %v", p.start, span, b != nil)
		}
		if b == nil {
			p.attempts++
			if p.attempts < 2 {
				p.headAt = total + modem.FS/2
				keep = append(keep, p)
			}
			continue
		}
		h := modem.ParseAnyHdr(b.Hdr)
		full := int64(float64(modem.BurstSymbols(h.NData))/prof.Baud()*modem.FS) + modem.FS/5
		if p.endAt < 0 && h.NData > 0 && total < int64(p.start)+full {
			p.endAt = int64(p.start) + full
			p.nData = h.NData
			keep = append(keep, p)
			continue
		}
		p.done = true
		c.mu.Lock()
		if c.link != nil {
			c.link.OnBurst(b, c.now())
		}
		c.mu.Unlock()
	}
	c.pend = keep
}

// transmit speelt een burst af.
func (c *ChatEngine) transmit(syms []int, f0 float64) {
	door := c.eng.zendDoor()
	c.eng.mu.Lock()
	gen := c.eng.haltGen
	c.eng.mu.Unlock()
	c.transmitGen(syms, f0, gen, door)
}

// idUitslag meldt de link of een identificatie in deze uitzending echt de
// lucht in is gegaan; zo niet, dan moet de volgende hem opnieuw meenemen.
func (c *ChatEngine) idUitslag(gelukt bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.link == nil {
		return
	}
	if gelukt {
		c.link.IDUitgezonden()
	} else {
		c.link.IDNietUitgezonden()
	}
}

// transmitGen: gen is de stand van haltGen vóórdat de burst werd vrijgegeven.
// Is er sindsdien een Halt geweest (Stop, zendrecht ingetrokken), dan gaat
// hij niet meer uit. De controle en het aanmaken van het stopkanaal gebeuren
// samen onder e.mu: een Halt daarna sluit dat kanaal (review 25-12-2026).
//
// door: wie het zendrecht had toen de burst werd vrijgegeven; de PTT gaat
// alleen aan als dat nog zo is (Afstand.magZendenVoor).
func (c *ChatEngine) transmitGen(syms []int, f0 float64, gen uint64, door string) {
	c.mu.Lock()
	prof := c.prof
	c.mu.Unlock()
	e := c.eng
	e.mu.Lock()
	// Loopt er al een uitzending (Tune, auto-ALC, of een vorige burst die
	// nog opruimt), dan niet daaroverheen zenden. Tick krijgt in dat geval
	// al "bezet" en zou hier niet moeten komen; dit is de vangrail.
	if e.transmitting || e.tuning || e.zendLoopt {
		e.mu.Unlock()
		log.Printf("chatburst overgeslagen: er loopt al een uitzending")
		c.idUitslag(false)
		return
	}
	if e.haltGen != gen {
		e.mu.Unlock()
		log.Printf("chatburst overgeslagen: na het vrijgeven gestopt")
		c.idUitslag(false)
		return
	}
	dev, lvl := e.cfg.AudioOut, e.cfg.TxLevel
	aout := e.aout
	demo := e.cfg.DemoMode
	stop := make(chan struct{})
	e.txStop, e.txDoor = stop, door
	e.transmitting, e.zendLoopt = true, true
	e.mu.Unlock()
	dur := time.Duration(modem.BurstDuur(prof, syms) * float64(time.Second))
	e.mu.Lock()
	e.txBegin, e.txDuur = time.Now(), dur
	e.mu.Unlock()
	c.txUntil = time.Now().Add(dur + 700*time.Millisecond)
	// doorgeven dat we in de lucht zijn, als de melder aanstaat
	e.mu.Lock()
	meldCall, meldGrid, dial := e.cfg.MyCall, e.cfg.MyGrid, e.cfg.dialHz()
	e.mu.Unlock()
	if !demo && meldCall != "" {
		e.melder.Meld(melding{Kind: "tx", Call: meldCall, Grid: meldGrid,
			Freq: dial + int64(f0), Mode: prof.Name})
	}
	go func() {
		defer e.vangPanic("chatburst")
		sig := modem.ModulateChat(prof, syms, f0, aout.Rate(), lvl)
		if demo {
			e.mu.Lock()
			sim := e.sim
			e.mu.Unlock()
			if sim != nil {
				sim.InjectChat(syms, f0, prof)
			}
			if err := aout.Play(dev, sig, stop); err != nil {
				e.setNotice("Audio-uitgang: " + err.Error())
			}
			c.idUitslag(true)
		} else {
			e.rig.StartALCMeting()
			voltooid, err := e.zendVeilig(aout, dev, sig, stop, 40*time.Millisecond)
			e.meldZendfout(err)
			c.idUitslag(voltooid)
			if errors.Is(err, errAudioVast) {
				// niet blijven herhalen op een uitgang die niets doet
				c.mu.Lock()
				if c.link != nil {
					c.link.Afbreken("audio-uitgang reageert niet, verbinding gesloten")
				}
				c.mu.Unlock()
			}
			if voltooid { // niet na een afgebroken burst
				// pas NA de burst bijregelen; tijdens zou een niveausprong
				// midden in het signaal geven
				e.regelALCNaBurst(dur)
			}
		}
		e.mu.Lock()
		e.transmitting, e.zendLoopt = false, false
		if e.txStop == stop {
			e.txStop = nil
		}
		e.mu.Unlock()
	}()
}

// --------------------------------------------------------------- bediening

func (c *ChatEngine) Connect(call, grid string) {
	door := c.eng.zendDoor()
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.link == nil {
		return
	}
	// op de frequentie van het opgeroepen station gaan zenden
	up := strings.ToUpper(strings.TrimSpace(call))
	c.link.PeerFreq = 0
	for _, h := range c.link.Heard {
		if strings.ToUpper(h.Call) == up && h.Freq > 0 {
			c.link.PeerFreq = h.Freq
			break
		}
	}
	c.link.Connect(call, grid, c.now())
	c.werkDoor, c.wachtOpnieuw = door, true
}

// StopUitzending breekt een lopende proefuitzending als geheel af (Stop TX), en
// laat een CQ vervallen die nog op een vrij kanaal wacht. Die ging anders na
// Stop alsnog uit (review 26-12-2026).
// Een gewone verbinding blijft staan; daarvoor is er Verbreken.
func (c *ChatEngine) StopUitzending() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.link != nil {
		c.link.StopUitzending()
		c.link.StopCQ(c.now())
	}
}

func (c *ChatEngine) Disconnect() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.link != nil {
		c.link.Disconnect(c.now())
	}
}

// WerkDoor: welk apparaat op afstand het laatste zendwerk klaarzette ("" = de
// shack).
func (c *ChatEngine) WerkDoor() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.werkDoor
}

// StopWerkVan laat vervallen wat dit apparaat klaarzette en nog moet uitgaan of
// herhaald kan worden: een CQ, een proefuitzending, een oproep of een bericht.
// Bij een oproep of bericht volgt een nette afmelding; halverwege een bericht
// verdergaan kan niet. Een verbinding waarop niets van dat apparaat meer loopt,
// blijft staan: die is van wie het overnam. Geeft true als er iets verviel.
func (c *ChatEngine) StopWerkVan(door string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.link == nil || door == "" || c.werkDoor != door {
		return false
	}
	c.werkDoor = ""
	switch st := c.link.State(); {
	case st == modem.StIdle:
		if !c.link.Klaargezet() {
			return false
		}
		c.link.StopCQ(c.now())
	case st == modem.StConnected && !c.link.Sending():
		return false
	default:
		c.link.Disconnect(c.now())
	}
	return true
}

func (c *ChatEngine) SendText(s string) error {
	_, err := c.SendTextSeq(s)
	return err
}

// WisGehoord maakt de lijst "Gehoord" leeg. Stations komen er weer in zodra
// ze opnieuw gehoord worden.
func (c *ChatEngine) WisGehoord() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.link == nil {
		return
	}
	for k := range c.link.Heard {
		delete(c.link.Heard, k)
	}
}

// SendTextSeq verstuurt een tekst en geeft het volgnummer terug waaronder
// hij straks als afgeleverd gemeld wordt. De postbus gebruikt dat, zodat een
// ander bericht dat intussen aankomt nooit voor het postbusbericht wordt
// aangezien (review 23-12-2026).
func (c *ChatEngine) SendTextSeq(s string) (int, error) {
	door := c.eng.zendDoor()
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.link == nil {
		return 0, errNoChat
	}
	if err := c.link.SendText(s); err != nil {
		return 0, err
	}
	c.werkDoor = door
	c.link.Kick(c.now())
	c.outSeq++
	c.bewaarEnZend(map[string]any{"mine": true, "id": c.outSeq,
		"kind": "text", "text": s, "utc": time.Now().UTC().Format("15:04")})
	return c.outSeq, nil
}

func (c *ChatEngine) Proefuitzending(tekst string, herhaal, niveau int, metID bool) error {
	door := c.eng.zendDoor()
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.link == nil {
		return errNoChat
	}
	data := modem.PakProef(tekst)
	if err := c.link.StuurUitzending(data, "tekst", 0, herhaal, niveau, metID, c.now()); err != nil {
		return err
	}
	c.werkDoor, c.wachtOpnieuw = door, true
	c.link.Kick(c.now())
	c.outSeq++
	c.bewaarEnZend(map[string]any{"mine": true, "id": c.outSeq, "kind": "text",
		"text": tekst, "test": true, "utc": time.Now().UTC().Format("15:04")})
	return nil
}

// ProefMaat zegt hoeveel bytes, pakketjes, uitzendingen en seconden een
// proefuitzending kost, zonder iets te verzenden.
func (c *ChatEngine) ProefMaat(tekst string, herhaal, niveau int, metID bool) (int, int, int, float64) {
	data := modem.PakProef(tekst)
	perBlok := modem.ChatDataBits(niveau) / 8
	blokken := 0
	if perBlok > 0 {
		blokken = (len(data) + perBlok - 1) / perBlok
	}
	c.mu.Lock()
	prof := c.prof
	c.mu.Unlock()
	bursts, sec := zendtijd(prof, blokken)
	if herhaal < 1 {
		herhaal = 1
	}
	sec *= float64(herhaal)
	bursts *= herhaal
	if metID {
		b, s := zendtijd(prof, 1)
		bursts += b
		sec += s
	}
	return len(data), blokken, bursts, sec
}

// AnnuleerWachtend: een klaargezette CQ vervalt (zie ChatLink.AnnuleerWachtend).
func (c *ChatEngine) AnnuleerWachtend() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.link != nil {
		c.link.AnnuleerWachtend()
	}
}

func (c *ChatEngine) Beacon() error {
	door := c.eng.zendDoor()
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.link == nil {
		return errNoChat
	}
	c.link.ArmBeacon(c.now() - 4)
	if c.link.State() == modem.StIdle {
		c.werkDoor, c.wachtOpnieuw = door, true
	}
	return nil
}

var errNoChat = fmt.Errorf("chatmodus staat niet aan")

var chatDebug = os.Getenv("KOGGE_CHATDEBUG") != ""

// Peer geeft het tegenstation en zijn locator, voor meldingen naar buiten.
func (c *ChatEngine) Peer() (string, string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.link == nil {
		return "", ""
	}
	return c.link.Peer(), c.link.PeerGrid()
}

// Bezet zegt of er een gesprek of uitzending loopt. De bakenronde gebruikt
// dat om er niet doorheen te zenden.
func (c *ChatEngine) Bezet() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.link == nil {
		return false
	}
	return c.link.State() != modem.StIdle || c.link.Sending()
}

// Toestand geeft in één keer de stand van de verbinding en met wie, voor
// onderdelen die zelf iets willen afhandelen (zoals de postbus).
func (c *ChatEngine) Toestand() (string, string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.link == nil {
		return "uit", ""
	}
	st := map[int]string{modem.StIdle: "vrij", modem.StCalling: "verbinden",
		modem.StConnected: "verbonden", modem.StUitzending: "uitzenden"}[c.link.State()]
	return st, c.link.Peer()
}

// GehoordNu geeft de roepnamen die binnen de gegeven tijd nog gehoord zijn.
func (c *ChatEngine) GehoordNu(binnen time.Duration) map[string]bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := map[string]bool{}
	if c.link == nil {
		return out
	}
	nu := c.now()
	for _, h := range c.link.Heard {
		if h.Call != "" && nu-h.At < binnen.Seconds() {
			out[strings.ToUpper(h.Call)] = true
		}
	}
	return out
}

// blankDrempel: een sample telt als stoorpuls boven 4,5 maal de robuuste
// ruisschatting. Dezelfde waarde als in het grote KOGGE-programma. Gemeten met
// twintig stoorpulsen in een burst: CHAT-W vond zonder blanker 1 van de 25
// bursts terug, met blanker 25 van de 25; in ruis zonder pulsen, met fading,
// frequentieafwijking of een buurstation veranderde er niets.
const blankDrempel = 4.5

// blank drukt stoorpulsen weg in een zoek- of decodeervenster, als de
// gebruiker de blanker aan heeft staan. Het venster is een kopie uit de
// ringbuffer, dus de waterval en de opname zien het origineel.
func (e *Engine) blank(x []float64) {
	e.mu.Lock()
	aan := e.cfg.Blanker
	e.mu.Unlock()
	if aan {
		modem.Blank(x, blankDrempel)
	}
}

// wachtNog: hoeveel hele seconden de uitzending nog hoogstens op een vrij
// kanaal wacht (voor de aftelling op het scherm). 0 als er niet gewacht wordt.
func wachtNog(wacht bool, tot time.Time) int {
	if !wacht {
		return 0
	}
	d := time.Until(tot)
	if d <= 0 {
		return 0
	}
	return int((d + time.Second - 1) / time.Second)
}

// volgendeBurst vraagt de verbinding om de volgende burst en geeft ook de
// toonfrequentie waarop die uit moet. Die frequentie wordt vóór Tick
// vastgelegd: een DISC wist de verbinding (en daarmee de frequentie van het
// tegenstation) al bij het maken van de burst, en moet toch op de frequentie
// van het gesprek de lucht in, anders hoort het tegenstation hem niet
// (19-12-2026).
func (c *ChatEngine) volgendeBurst(now float64, busy bool) ([]int, float64) {
	// Bediening op afstand (3.6): zendt KOGGE Chat in opdracht van een
	// apparaat op afstand dat niet meer bereikbaar is, dan gaat er niets meer
	// de lucht in, ook geen opdracht die eerder is klaargezet.
	if a := c.eng.afstand; a != nil && !a.zendenToegestaan() {
		return nil, 0
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	f0 := c.txFreq()
	return c.link.Tick(now, busy), f0
}
