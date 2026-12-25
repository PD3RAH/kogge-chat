// KOGGE Chat - chatmode voor de korte golf
// Copyright (c) 2026 Richard A. Hendriksen, PD3RAH
// Vrije software onder de MIT-licentie; zie het bestand LICENSE.

package main

import (
	"errors"
	"fmt"
	"log"
	"math"
	"math/rand"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"kogge/modem"
)

type AudioIn interface {
	Start(dev string, cb func(samples []float64, rate int)) error
	Stop()
}

type AudioOut interface {
	Play(dev string, x []float64, stop <-chan struct{}) error
	Rate() int
}

// uitgangControle: een audio-uitgang die vooraf kan zeggen of het apparaat
// er is en open kan, zonder iets af te spelen.
type uitgangControle interface {
	Check(dev string) error
}

// uitgangOpener: een audio-uitgang die het apparaat eerst echt kan openen en
// de monsters klaarzetten, en pas daarna afspelen. Dan gaat de PTT alleen aan
// als het apparaat werkelijk open is (review B1, 24-12-2026).
type uitgangOpener interface {
	Open(dev string, x []float64) (speler, error)
}

// errAudioVast: de audio-uitgang meldt een uitzending niet als klaar.
var errAudioVast = errors.New("audio-uitgang reageert niet meer; de uitzending is afgebroken")

// speler is een geopende uitgang met klaargezette audio.
type speler interface {
	Speel(stop <-chan struct{}) error
	Sluit()
}

// controleerUitgang vraagt de uitgang, als die dat kan, of het gekozen
// apparaat bruikbaar is. Wordt gebruikt vóór de PTT aangaat.
func controleerUitgang(aout AudioOut, dev string) error {
	if c, ok := aout.(uitgangControle); ok {
		return c.Check(dev)
	}
	return nil
}

// ------------------------------------------------------------ demo-modus
// SimRadio simuleert de band in demo-modus: ruis met daarin een tegenstation
// dat KOGGE-CHAT spreekt, zodat je het programma zonder transceiver kunt
// uitproberen.
type SimRadio struct {
	taal    atomic.Value // taal van de bediening: de demo antwoordt in dezelfde taal
	chat    *chatSimPeer
	chatBuf []simAudio
	mu      sync.Mutex
	myCall  string
	rng     *rand.Rand
}

func NewSimRadio() *SimRadio {
	return &SimRadio{rng: rand.New(rand.NewSource(time.Now().UnixNano()))}
}

type simIn struct {
	sim      *SimRadio
	stop     chan struct{}
	chatProf *modem.ChatProfile
	chatFreq float64
	busyFn   func() bool
}

func (a *simIn) myBusy() bool {
	if a.busyFn == nil {
		return false
	}
	return a.busyFn()
}

func (a *simIn) Start(dev string, cb func([]float64, int)) error {
	a.Stop()
	a.stop = make(chan struct{})
	go func(stop chan struct{}) {
		chunk := modem.FS / 10
		var chatQ []simAudio
		var samplePos int64
		rng := rand.New(rand.NewSource(7))
		tick := time.NewTicker(100 * time.Millisecond)
		defer tick.Stop()
		for {
			select {
			case <-stop:
				return
			case <-tick.C:
				if a.chatProf == nil {
					continue
				}
				{
					// doorlopende ruis met daarin de bursts van het gesimuleerde station;
					// alles op samplebasis zodat het signaal niet verspringt
					out := make([]float64, chunk)
					for i := range out {
						out[i] = rng.NormFloat64() * 0.012
					}
					if q := a.sim.chatTick(*a.chatProf, a.chatFreq, a.myBusy()); q != nil {
						for _, x := range q {
							x.at = samplePos + modem.FS/4
							chatQ = append(chatQ, x)
						}
					}
					var keep []simAudio
					for _, q := range chatQ {
						st := q.at - samplePos // begin t.o.v. deze chunk
						if st >= int64(chunk) {
							keep = append(keep, q)
							continue
						}
						from := 0
						if st > 0 {
							from = int(st)
						}
						n := 0
						for i := from; i < chunk && q.pos+n < len(q.data); i++ {
							out[i] += q.data[q.pos+n] * 0.05
							n++
						}
						q.pos += n
						q.at = samplePos + int64(chunk)
						if q.pos < len(q.data) {
							keep = append(keep, q)
						}
					}
					chatQ = keep
					samplePos += int64(chunk)
					cb(out, modem.FS)
					continue
				}
			}
		}
	}(a.stop)
	return nil
}

func (a *simIn) Stop() {
	if a.stop != nil {
		close(a.stop)
		a.stop = nil
	}
}

type simOut struct{}

func (simOut) Play(dev string, x []float64, stop <-chan struct{}) error {
	select {
	case <-stop:
	case <-time.After(time.Duration(float64(len(x)) / 48000 * float64(time.Second))):
	}
	return nil
}
func (simOut) Rate() int { return 48000 }

// ------------------------------------------------------------ chat in demo-modus
//
// In demo-modus draait er een volledig gesimuleerd tegenstation met een eigen
// KOGGE-CHAT-verbindingslaag. Het roept af en toe CQ, neemt verbindingen aan,
// en beantwoordt tekstberichten (alleen tekst). Zo is de chatmodus
// zonder transceiver en zonder tegenstation uit te proberen.

type chatSimPeer struct {
	link    *modem.ChatLink
	prof    modem.ChatProfile
	pending []simAudio
	nextCQ  float64
	freq    float64
	lastMsg string
	replied int
}

// simFreq kiest één vaste frequentie voor het gesimuleerde station, ver genoeg
// van de onze om het verschil te zien, maar binnen de doorlaatband.
func (p *chatSimPeer) simFreq(prof modem.ChatProfile, mine float64) float64 {
	if p.freq == 0 {
		f := mine + 620
		if f > chatScanHi {
			f = mine - 620
		}
		if f < chatScanLo {
			f = chatScanLo + 100
		}
		p.freq = f
	}
	return p.freq
}

type simAudio struct {
	at   int64 // sample-index (in de stroom van simIn) waarop de audio begint
	data []float64
	pos  int
}

func (s *SimRadio) ensureChat(prof modem.ChatProfile, myCall string) *chatSimPeer {
	if s.chat != nil && s.chat.prof.Name == prof.Name {
		return s.chat
	}
	cfg := modem.DefaultChatConfig()
	cfg.MyCall, cfg.MyGrid, cfg.Profile = "PA3TEST", "JO21", prof
	cfg.Beacon, cfg.BeaconEv = true, simCQElke
	cfg.Tune()
	p := &chatSimPeer{prof: prof, nextCQ: nowSec() + simEersteCQ}
	p.link = modem.NewChatLink(cfg)
	p.link.Events = func(e modem.ChatEvent) {
		if e.Kind == "message" && e.Message != nil && e.Message.Kind == modem.MsgText {
			p.lastMsg = e.Message.Text
		}
	}
	s.chat = p
	return p
}

func nowSec() float64 { return float64(time.Now().UnixNano()) / 1e9 }

// InjectChat laat het gesimuleerde station een uitgezonden burst ontvangen.
func (s *SimRadio) InjectChat(syms []int, f0 float64, prof modem.ChatProfile) {
	s.mu.Lock()
	p := s.ensureChat(prof, "")
	s.mu.Unlock()
	go func() {
		// het signaal "onderweg": decodeer het zoals een echte ontvanger
		sig := modem.ModulateChat(prof, syms, f0, modem.FS, 1)
		x := make([]float64, int(0.5*modem.FS)+len(sig)+int(0.5*modem.FS))
		copy(x[int(0.5*modem.FS):], sig)
		sigma := math.Sqrt(0.5 / (math.Pow(10, -3.0/10) * 2500 / 6000))
		rng := rand.New(rand.NewSource(time.Now().UnixNano()))
		for i := range x {
			x[i] += rng.NormFloat64() * sigma
		}
		dur := modem.BurstDuur(prof, syms)
		time.Sleep(time.Duration(dur * float64(time.Second)))
		// een uitzending kan twee bursts bevatten (identificatie + data):
		// elke gedecodeerde burst één keer doorgeven (review 25-12-2026)
		cands := modem.FindBursts(x, prof, f0-200, f0+prof.Bandwidth()+200, 1.4, 8)
		var gehad []int
		for _, c := range cands {
			dubbel := false
			for _, g := range gehad {
				if d := c.Start - g; d > -int(2*modem.FS/prof.Baud()) && d < int(2*modem.FS/prof.Baud()) {
					dubbel = true
				}
			}
			if dubbel {
				continue
			}
			if b := modem.DecodeBurst(x, prof, c); b != nil {
				gehad = append(gehad, c.Start)
				s.mu.Lock()
				p.link.OnBurst(b, nowSec())
				s.mu.Unlock()
			}
		}
	}()
}

// simAntwoorden: wat het demostation terugschrijft (antenne, eerste, verder).
var simAntwoorden = map[string][3]string{
	"nl": {"Hier een delta loop voor 20 meter, op tien meter hoogte.",
		"Hallo! Je bericht komt hier prima binnen met de nieuwe modus.",
		"Begrepen, bedankt. Leuk dat dit zo werkt op de korte golf!"},
	"en": {"Here a delta loop for 20 metres, ten metres up.",
		"Hello! Your message comes through fine here with the new mode.",
		"Copied, thanks. Nice to see this working on HF!"},
	"de": {"Hier eine Delta-Loop für 20 Meter, in zehn Metern Höhe.",
		"Hallo! Deine Nachricht kommt hier gut an mit der neuen Betriebsart.",
		"Verstanden, danke. Schön, dass das auf Kurzwelle so klappt!"},
}

// SetTaal zet de taal waarin het demostation antwoordt.
func (s *SimRadio) SetTaal(t string) { s.taal.Store(t) }

// chatTick laat het gesimuleerde station zenden en levert de audio aan.
func (s *SimRadio) chatTick(prof modem.ChatProfile, f0 float64, myBusy bool) []simAudio {
	s.mu.Lock()
	defer s.mu.Unlock()
	p := s.ensureChat(prof, "")
	now := nowSec()
	// het simulatiestation reageert op berichten
	if p.lastMsg != "" {
		msg := p.lastMsg
		p.lastMsg = ""
		p.replied++
		taal, _ := s.taal.Load().(string)
		antw := simAntwoorden["nl"]
		if a, ok := simAntwoorden[taal]; ok {
			antw = a
		}
		var reply string
		switch {
		case strings.Contains(strings.ToLower(msg), "antenn"):
			reply = antw[0]
		case p.replied == 1:
			reply = antw[1]
		default:
			reply = antw[2]
		}
		p.link.SendText(reply)
		p.link.Kick(now)
	}
	if p.nextCQ > 0 && now >= p.nextCQ && p.link.State() == modem.StIdle {
		p.nextCQ = now + simCQElke
		p.link.ArmBeacon(now - 1)
	}
	syms := p.link.Tick(now, myBusy)
	if syms == nil {
		if chatDebug && int(now)%5 == 0 {
			log.Printf("sim: stil (state=%d nextCQ in %.0fs busy=%v)", p.link.State(), p.nextCQ-now, myBusy)
		}
		return nil
	}
	// Het gesimuleerde station zit op een eigen plek in de band, niet op jouw
	// frequentie: zo zie en merk je dat het programma zelf afstemt.
	sf := p.simFreq(prof, f0)
	if chatDebug {
		log.Printf("sim: zendt %d symbolen (%.1f s) op %.0f Hz", len(syms), float64(len(syms))/prof.Baud(), sf)
	}
	sig := modem.ModulateChat(prof, syms, sf, modem.FS, 0.7)
	return []simAudio{{at: 0, data: sig}}
}

// Het demostation PA3TEST roept snel na het aanzetten van de demo CQ, en
// daarna eens per minuut; vroeger pas na 150 s opnieuw, en wie de eerste
// miste moest lang wachten (19-12-2026).
const (
	simEersteCQ = 3  // s na het aanzetten van de demo
	simCQElke   = 60 // s tussen twee CQ's
)

// Opnieuw laat het demostation van voren af aan beginnen, met een CQ binnen
// enkele seconden. Aangeroepen telkens als de demo wordt aangezet.
func (s *SimRadio) Opnieuw() {
	s.mu.Lock()
	s.chat = nil
	s.mu.Unlock()
}

// zachtInUit laat een toon in 10 ms op- en afbouwen (verhoogde cosinus).
// Een toon die abrupt begint of stopt geeft kliks: spatten over de hele
// SSB-doorlaat in plaats van één smalle lijn (review 24-12-2026).
func zachtInUit(x []float64, rate int) {
	n := rate / 100
	if n > len(x)/2 {
		n = len(x) / 2
	}
	for i := 0; i < n; i++ {
		g := 0.5 - 0.5*math.Cos(math.Pi*float64(i)/float64(n))
		x[i] *= g
		x[len(x)-1-i] *= g
	}
}

// uniekeNamen maakt dubbele apparaatnamen onderscheidbaar: de tweede
// "USB Audio CODEC" heet "USB Audio CODEC (2)". Windows kapt namen af op 31
// tekens, zodat twee sets dezelfde naam kunnen krijgen; dan koos het
// programma altijd de eerste, en kon de audio naar de andere set gaan dan
// waar de PTT naartoe ging (review 24-12-2026). De volgorde blijft gelijk,
// dus de plaats in de lijst blijft het apparaatnummer.
func uniekeNamen(l []string) []string {
	tel := map[string]int{}
	for _, n := range l {
		tel[n]++
	}
	gezien := map[string]int{}
	uit := make([]string, len(l))
	for i, n := range l {
		gezien[n]++
		if tel[n] > 1 && gezien[n] > 1 {
			uit[i] = fmt.Sprintf("%s (%d)", n, gezien[n])
		} else {
			uit[i] = n
		}
	}
	return uit
}
