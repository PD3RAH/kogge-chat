// KOGGE Chat - chatmode voor de korte golf
// Copyright (c) 2026 Richard A. Hendriksen, PD3RAH
// Vrije software onder de MIT-licentie; zie het bestand LICENSE.

package main

import (
	"fmt"
	"log"
	"math"
	"os"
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

type ChatEngine struct {
	mu   sync.Mutex
	eng  *Engine
	link *modem.ChatLink
	prof modem.ChatProfile

	searched   int64 // tot welk sample is al gezocht
	pend       []*pendingBurst
	txUntil    time.Time
	busyLevel  float64
	busySince  time.Time // sinds wanneer staat er een uitzending te wachten
	waiting    bool      // wacht op een vrij kanaal
	noiseLvl   float64
	lastSearch time.Time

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
	qsoSent          int
	qsoLogged        bool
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
	go c.eng.LogChat(c.qsoCall, c.qsoGrid, c.qsoSent, rcvd, c.qsoStart)
	c.qsoCall = ""
}

func NewChatEngine(e *Engine) *ChatEngine {
	return &ChatEngine{eng: e}
}

// Configure (her)start de chatlaag.
func (c *ChatEngine) Configure(cfg *Config) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.prof = modem.ChatProfileByName(cfg.Mode)
	if c.prof.NSPS == 0 { // nooit met een leeg profiel verder
		c.prof = modem.ChatWide
	}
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
	c.searched = 0
	c.pend = nil
	if cfg.ChatBeacon {
		c.link.ArmBeacon(c.now())
	}
}

func (c *ChatEngine) now() float64 { return float64(time.Now().UnixNano()) / 1e9 }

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
			// de postbus wacht hierop: nu pas weet hij dat het bericht er is
			if c.eng != nil && c.eng.post != nil && strings.HasSuffix(ev.Text, " afgeleverd") {
				go c.eng.post.Afgeleverd()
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
	cfg := c.eng.cfg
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
		"bw": c.prof.Bandwidth(), "profile": c.prof.Name, "busy": c.busyLevel > 2.0,
		"waiting": c.waiting,
		"freq":    c.eng.cfg.ChatFreq, "txFreq": c.txFreq(),
		"snr": c.link.MySNR(), "peerGrid": c.link.PeerGrid(),
		"blocksOK": blkOK, "blocksBad": blkBad,
	}
}

// --------------------------------------------------------------- audio-lus

// Poll wordt elke ~100 ms aangeroepen vanuit de scheduler.
func (c *ChatEngine) Poll() {
	c.mu.Lock()
	if c.link == nil {
		c.mu.Unlock()
		return
	}
	link := c.link
	prof := c.prof
	c.mu.Unlock()

	_ = prof
	now := c.now()
	// kanaalgevoel: is er signaal in onze band?
	busy := c.senseChannel()
	// Beleefd zijn mag, maar niet eindeloos: op een volle band kan er altijd
	// iets in je venster staan. Staat er een uitzending klaar en is het kanaal
	// al maxBusyWait seconden bezet, dan gaat hij er toch uit.
	if busy && link.Pending(now) {
		if c.busySince.IsZero() {
			c.busySince = time.Now()
		}
		if time.Since(c.busySince) > maxBusyWait {
			busy = false
		}
	} else if !busy {
		c.busySince = time.Time{}
	}
	c.waiting = busy && link.Pending(now)
	if time.Now().Before(c.txUntil) {
		busy = true
	}
	// zoeken naar bursts
	c.search()
	c.processPending()

	if syms := link.Tick(now, busy); syms != nil {
		c.transmit(syms)
	}
}

// maxBusyWait: zo lang wacht het programma hoogstens op een vrij kanaal.
const maxBusyWait = 20 * time.Second

// senseChannel meet of er energie in de chatband staat.
func (c *ChatEngine) senseChannel() bool {
	e := c.eng
	e.mu.Lock()
	defer e.mu.Unlock()
	// vermogen in de band vs. de rest van het spectrum, via een korte FFT
	const nf = 2048
	if e.total < nf {
		return false
	}
	buf := make([]float64, nf)
	for i := 0; i < nf; i++ {
		buf[i] = e.ring[(e.total-int64(nf)+int64(i))%ringLen]
	}
	f := modem.NewFFT(nf)
	in := make([]complex128, nf)
	out := make([]complex128, nf)
	for i := range buf {
		in[i] = complex(buf[i]*(0.5-0.5*math.Cos(2*math.Pi*float64(i)/nf)), 0)
	}
	f.Transform(out, in)
	df := float64(modem.FS) / nf
	lo := int((e.cfg.ChatFreq - 20) / df)
	hi := int((e.cfg.ChatFreq + c.prof.Bandwidth() + 20) / df)
	if lo < 1 {
		lo = 1
	}
	if hi > nf/2-1 {
		hi = nf/2 - 1
	}
	var inBand, total float64
	var nIn, nTot int
	for i := 1; i < nf/2; i++ {
		p := real(out[i])*real(out[i]) + imag(out[i])*imag(out[i])
		total += p
		nTot++
		if i >= lo && i <= hi {
			inBand += p
			nIn++
		}
	}
	if nIn == 0 || nTot == nIn {
		return false
	}
	outBand := (total - inBand) / float64(nTot-nIn)
	avg := inBand / float64(nIn)
	c.busyLevel = avg / (outBand + 1e-30)
	return c.busyLevel > 2.5
}

// search zoekt nieuwe preambles in de audio die nog niet onderzocht is.
func (c *ChatEngine) search() {
	if time.Since(c.lastSearch) < 700*time.Millisecond {
		return
	}
	c.lastSearch = time.Now()
	e := c.eng
	prof := c.prof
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
// blijft het hele QSO op één plek in de band staan.
func (c *ChatEngine) txFreq() float64 {
	if c.link != nil && c.link.State() != modem.StIdle && c.link.PeerFreq > 0 {
		f := c.link.PeerFreq
		if f >= chatScanLo && f <= chatScanHi-c.prof.Bandwidth() {
			return f
		}
	}
	return c.eng.cfg.ChatFreq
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
func (c *ChatEngine) processPending() {
	e := c.eng
	prof := c.prof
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
		link := c.link
		c.mu.Unlock()
		if link != nil {
			link.OnBurst(b, c.now())
		}
	}
	c.pend = keep
}

// transmit speelt een burst af.
func (c *ChatEngine) transmit(syms []int) {
	c.mu.Lock()
	prof := c.prof
	c.mu.Unlock()
	e := c.eng
	e.mu.Lock()
	dev, lvl := e.cfg.AudioOut, e.cfg.TxLevel
	f0 := c.txFreq()
	aout := e.aout
	demo := e.cfg.DemoMode
	stop := make(chan struct{})
	e.txStop = stop
	e.transmitting = true
	e.mu.Unlock()
	dur := time.Duration(float64(len(syms)) / prof.Baud() * float64(time.Second))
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
		sig := modem.ModulateChat(prof, syms, f0, aout.Rate(), lvl)
		if !demo {
			e.rig.StartALCMeting()
			if err := e.rig.PTT(true); err != nil {
				e.setNotice("PTT: " + err.Error())
			}
		}
		if demo {
			e.mu.Lock()
			sim := e.sim
			e.mu.Unlock()
			if sim != nil {
				sim.InjectChat(syms, f0, prof)
			}
		}
		if err := aout.Play(dev, sig, stop); err != nil {
			e.setNotice("Audio-uitgang: " + err.Error())
		}
		if !demo {
			time.Sleep(40 * time.Millisecond)
			e.pttUit()
			// pas NA de burst bijregelen; tijdens zou een niveausprong
			// midden in het signaal geven
			e.regelALCNaBurst(dur)
		}
		e.mu.Lock()
		e.transmitting = false
		e.txStop = nil
		e.mu.Unlock()
	}()
}

// --------------------------------------------------------------- bediening

func (c *ChatEngine) Connect(call, grid string) {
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
}

func (c *ChatEngine) Disconnect() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.link != nil {
		c.link.Disconnect(c.now())
	}
}

func (c *ChatEngine) SendText(s string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.link == nil {
		return errNoChat
	}
	if err := c.link.SendText(s); err != nil {
		return err
	}
	c.link.Kick(c.now())
	c.outSeq++
	c.bewaarEnZend(map[string]any{"mine": true, "id": c.outSeq,
		"kind": "text", "text": s, "utc": time.Now().UTC().Format("15:04")})
	return nil
}

func (c *ChatEngine) Proefuitzending(tekst string, herhaal, niveau int, metID bool) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.link == nil {
		return errNoChat
	}
	data := modem.PakProef(tekst)
	if err := c.link.StuurUitzending(data, "tekst", 0, herhaal, niveau, metID, c.now()); err != nil {
		return err
	}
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

func (c *ChatEngine) Beacon() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.link == nil {
		return errNoChat
	}
	c.link.ArmBeacon(c.now() - 4)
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
