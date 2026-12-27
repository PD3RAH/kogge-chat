// KOGGE Chat - chatmode voor de korte golf
// Copyright (c) 2026 Richard A. Hendriksen, PD3RAH
// Vrije software onder de MIT-licentie; zie het bestand LICENSE.

package main

import (
	"encoding/hex"
	"errors"
	"math"
	"math/rand"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"kogge/modem"
)

// weigerLijn is een stuurlijn die niet meer laag wil.
type weigerLijn struct {
	nepLijn
	dicht atomic.Bool
}

func (n *weigerLijn) SetRTS(on bool) error {
	if !on {
		return errors.New("lijn weigert")
	}
	return n.nepLijn.SetRTS(on)
}
func (n *weigerLijn) Close() error { n.dicht.Store(true); return nil }

// Wil de RTS-lijn niet laag, dan blijft de poort open en de zendvlag staan.
func TestRTSPoortBlijftOpenAlsLoslatenMislukt(t *testing.T) {
	for naam, sluit := range map[string]func(*RigCtl) error{
		"Open":        func(rc *RigCtl) error { return rc.Open(Config{RigProtocol: "none", PTTMethod: "none"}) },
		"SluitVeilig": (*RigCtl).SluitVeilig,
	} {
		l := &weigerLijn{}
		rc := &RigCtl{pttPort: l}
		rc.cfg.PTTMethod = "rts"
		if err := rc.PTT(true); err != nil {
			t.Fatal(err)
		}
		if err := sluit(rc); err == nil || l.dicht.Load() || !rc.Transmitting() {
			t.Errorf("%s: fout %v, poort dicht %v, zendvlag %v", naam, err, l.dicht.Load(), rc.Transmitting())
		}
	}
}

// overnameProef: apparaat een zet werk klaar, apparaat twee neemt het zendrecht
// over, en daarna wordt een afgemeld.
func overnameProef(t *testing.T, werk func(*Engine, string)) *ChatEngine {
	t.Helper()
	e, a, _, _ := review36Proef(t)
	e.rig.rig, e.rig.cfg.PTTMethod = &nepCATSet{}, "cat"
	review36Chat(e)
	een, twee := a.Stand().Apparaten[0].ID, ""
	if _, err := a.nieuweSessie("tweede"); err != nil {
		t.Fatal(err)
	}
	for _, s := range a.Stand().Apparaten {
		if s.ID != een {
			twee = s.ID
		}
	}
	a.zetEigenaar(een)
	werk(e, een)
	a.zetEigenaar(twee)
	if err := a.afmelden(een); err != nil {
		t.Fatal(err)
	}
	return e.chat
}

// geenBericht: alles wat nog uitgaat mag alleen een afmelding zijn.
func geenBericht(t *testing.T, c *ChatEngine) {
	t.Helper()
	nu := c.now()
	for i := 1; i < 600; i++ {
		if s, _ := c.volgendeBurst(nu+float64(i), false); s != nil {
			if st, _ := c.Toestand(); st != "vrij" {
				t.Fatalf("na %d s gaat er nog iets van het afgemelde apparaat uit (%s)", i, st)
			}
		}
	}
}

func TestWerkVanAfgemeldApparaatVervalt(t *testing.T) {
	bericht := func(e *Engine) {
		verbindVoorProef(t, e.chat)
		if err := e.chat.SendText("van het eerste apparaat"); err != nil {
			t.Fatal(err)
		}
	}
	t.Run("klaarstaand bericht", func(t *testing.T) {
		geenBericht(t, overnameProef(t, func(e *Engine, _ string) { bericht(e) }))
	})
	t.Run("bericht dat al werd uitgezonden", func(t *testing.T) {
		geenBericht(t, overnameProef(t, func(e *Engine, id string) {
			bericht(e)
			if s, _ := e.chat.volgendeBurst(e.chat.now()+30, false); s == nil {
				t.Fatal("geen burst")
			}
			e.mu.Lock()
			e.txStop, e.txDoor = make(chan struct{}), id
			e.mu.Unlock()
		}))
	})
	t.Run("wachtende CQ", func(t *testing.T) {
		c := overnameProef(t, func(e *Engine, _ string) {
			if err := e.chat.Beacon(); err != nil {
				t.Fatal(err)
			}
		})
		if s, _ := c.volgendeBurst(c.now()+1, false); s != nil {
			t.Fatal("de CQ van het afgemelde apparaat gaat nog uit")
		}
	})
	t.Run("verbinding zonder bericht blijft", func(t *testing.T) {
		c := overnameProef(t, func(e *Engine, _ string) {
			verbindVoorProef(t, e.chat)
		})
		if st, _ := c.Toestand(); st != "verbonden" {
			t.Fatalf("de overgenomen verbinding is weg (%s)", st)
		}
	})
}

// Wordt het wachtwoord gewijzigd terwijl een inlog nog rekent, dan geeft het oude
// geen toegang meer.
func TestInlogOverleeftWachtwoordwijzigingNiet(t *testing.T) {
	_, a, h := afstandProef(t)
	t.Cleanup(a.Stop)
	nieuw, err := maakWachtwoord("nieuw-wachtwoord")
	if err != nil {
		t.Fatal(err)
	}
	// extra rekenwerk, zodat de wijziging er zeker tussen past
	zout, iter := []byte("0123456789abcdef"), 20*afstandIteraties
	a.mu.Lock()
	a.zetWachtwoordLocked(nieuwWachtwoord{hex.EncodeToString(zout),
		hex.EncodeToString(pbkdf2SHA256([]byte("oud-wachtwoord"), zout, iter, 32)), iter})
	a.mu.Unlock()
	klaar := make(chan struct{})
	go func() {
		defer close(klaar)
		verzoek(h, http.MethodPost, "/inloggen", url.Values{"wachtwoord": {"oud-wachtwoord"}}.Encode(), "",
			map[string]string{"Content-Type": "application/x-www-form-urlencoded"})
	}()
	time.Sleep(60 * time.Millisecond)
	select {
	case <-klaar:
		t.Fatal("de inlog was al klaar; proef ongeldig")
	default:
	}
	a.mu.Lock()
	a.zetWachtwoordLocked(nieuw)
	a.mu.Unlock()
	<-klaar
	if n := len(a.Stand().Apparaten); n != 0 {
		t.Fatalf("%d apparaat aangemeld met het oude wachtwoord", n)
	}
}

func vulKanaal(e *Engine, x []float64) {
	e.mu.Lock()
	defer e.mu.Unlock()
	copy(e.ring, x)
	e.total = int64(len(x))
}

func ruis(x []float64) []float64 {
	r := rand.New(rand.NewSource(1))
	for i := range x {
		x[i] += 0.003 * r.NormFloat64()
	}
	return x
}

// Na Stop TX begint de wachttijd op een vrij kanaal opnieuw.
func TestWachttijdBegintOpnieuwNaStop(t *testing.T) {
	for _, nieuw := range []string{"later", "meteen"} {
		e, c := kanaalProef(t, modem.ChatWide, 1000)
		x := make([]float64, modem.FS)
		for i := range x {
			x[i] = 0.3 * math.Sin(2*math.Pi*1100*float64(i)/modem.FS)
		}
		vulKanaal(e, ruis(x))
		_ = c.Beacon()
		c.Poll()
		if c.busySince.IsZero() {
			t.Fatal("het kanaal is niet bezet; proef ongeldig")
		}
		c.busySince = time.Now().Add(-maxBusyWait - time.Second)
		e.Halt()
		if nieuw == "later" {
			c.Poll()
		}
		_ = c.Beacon()
		c.Poll()
		c.mu.Lock()
		wacht := c.link.Pending(c.now())
		c.mu.Unlock()
		if !wacht {
			t.Errorf("%s: de nieuwe CQ is meteen geschrapt", nieuw)
		}
	}
	// zonder Stop blijft de grens gelden
	e, c := kanaalProef(t, modem.ChatWide, 1000)
	x := make([]float64, modem.FS)
	for i := range x {
		x[i] = 0.3 * math.Sin(2*math.Pi*1100*float64(i)/modem.FS)
	}
	vulKanaal(e, ruis(x))
	c.Connect("PE1DEMO", "JO21")
	c.Poll()
	c.busySince = time.Now().Add(-maxBusyWait - time.Second)
	for i := 0; i < 12; i++ { // de volgende poging komt na 0,3 s
		c.Poll()
		time.Sleep(50 * time.Millisecond)
	}
	if st, _ := c.Toestand(); st != "vrij" {
		t.Errorf("een oproep op een bezet kanaal vervalt niet meer (%s)", st)
	}
}

// oproepAudio: PE1DEMO roept PA3TEST op.
func oproepAudio() []float64 {
	lc := modem.DefaultChatConfig()
	lc.MyCall, lc.MyGrid, lc.Profile, lc.FixLevel = "PE1DEMO", "JO21", modem.ChatWide, -1
	lc.Tune()
	l := modem.NewChatLink(lc)
	l.Events = func(modem.ChatEvent) {}
	l.Connect("PA3TEST", "JO22", 0)
	x := make([]float64, modem.FS)
	x = append(x, modem.ModulateChat(modem.ChatWide, l.Tick(1, false), 1000, modem.FS, 0.3)...)
	return ruis(append(x, make([]float64, 2*modem.FS)...))
}

// Een oproep die al verwerkt is, komt na Opslaan niet nog eens binnen; een die
// nog niet bekeken was, wel. Demo-audio telt buiten de demo niet mee.
func TestOudeOproepNietOpnieuwNaOpslaan(t *testing.T) {
	zoek := func(c *ChatEngine) string {
		for i := 0; i < 4; i++ {
			c.lastSearch = time.Time{}
			c.search(c.prof)
			c.processPending(c.prof)
		}
		st, _ := c.Toestand()
		return st
	}
	zet := func(e *Engine, c *ChatEngine, mode string, demo bool) {
		e.mu.Lock()
		e.cfg.Mode, e.cfg.DemoMode = mode, demo
		k := *e.cfg
		e.mu.Unlock()
		c.Configure(&k)
	}
	x := oproepAudio()
	e, c := kanaalProef(t, modem.ChatWide, 1000)
	vulKanaal(e, x)
	if s := zoek(c); s != "verbonden" {
		t.Fatal("de oproep is niet gehoord; proef ongeldig: ", s)
	}
	zet(e, c, "CHAT-W", false)
	if s := zoek(c); s != "vrij" {
		t.Error("na Opslaan is de oude oproep opnieuw verwerkt")
	}
	zet(e, c, "CHAT-N", false)
	zoek(c)
	zet(e, c, "CHAT-W", false)
	if s := zoek(c); s != "vrij" {
		t.Error("na heen en weer van mode is de oude oproep opnieuw verwerkt")
	}

	e, c = kanaalProef(t, modem.ChatNarrow, 1000)
	vulKanaal(e, x)
	zoek(c)
	zet(e, c, "CHAT-W", false)
	if s := zoek(c); s != "verbonden" {
		t.Error("een nog niet bekeken oproep in de nieuwe mode wordt gemist")
	}

	e, c = kanaalProef(t, modem.ChatWide, 1000)
	zet(e, c, "CHAT-W", true)
	vulKanaal(e, x)
	zet(e, c, "CHAT-W", false)
	if s := zoek(c); s != "vrij" {
		t.Error("een oproep uit de demo wordt met de echte set beantwoord")
	}
}

// meetSet voert na uit zodra de meterstand binnen is.
type meetSet struct {
	nepCATSet
	na func()
}

func (n *meetSet) MeterSet(bool) (Meters, error) { n.na(); return Meters{OK: true}, nil }

// Een peiling geeft de lijn pas vrij als de uitslag verwerkt is. Anders kan de
// poort ertussen losgaan, en zet de peiling de status daarna weer op verbonden.
func TestPeilingZetStatusNietTerug(t *testing.T) {
	rc := &RigCtl{}
	rc.rig = &meetSet{na: rc.mu.Lock} // het verwerken van de uitslag moet wachten
	klaar := make(chan struct{})
	go func() { defer close(klaar); rc.Poll() }()
	time.Sleep(150 * time.Millisecond)
	vrij := rc.io.TryLock()
	if vrij {
		rc.io.Unlock()
	}
	rc.mu.Unlock()
	<-klaar
	if vrij {
		t.Fatal("de lijn is vrij terwijl de uitslag nog verwerkt moet worden")
	}
}

// Wie uitlogt is afgemeld, ook als de pc dat niet kan opslaan.
func TestUitloggenGeldtOokZonderOpslaan(t *testing.T) {
	_, a, h, tok := review36Proef(t)
	a.mu.Lock()
	a.pad = filepath.Join(t.TempDir(), "bestaat", "niet", "afstand.json")
	a.mu.Unlock()
	verzoek(h, http.MethodPost, "/afmelden", "", tok, nil)
	if n := len(a.Stand().Apparaten); n != 0 {
		t.Fatal("het apparaat staat na uitloggen nog aangemeld")
	}
}

// Een beschadigd instellingenbestand wordt bewaard en gemeld.
func TestBeschadigdeInstellingenBewaard(t *testing.T) {
	d := t.TempDir()
	for _, v := range []string{"HOME", "XDG_CONFIG_HOME", "APPDATA"} {
		t.Setenv(v, d)
	}
	kapot := `{"myCall":"PA3TEST","myGr`
	if err := os.WriteFile(filepath.Join(appDir(), "config.json"), []byte(kapot), 0o600); err != nil {
		t.Fatal(err)
	}
	loadConfig()
	b, err := os.ReadFile(filepath.Join(appDir(), "config-beschadigd.json"))
	if err != nil || string(b) != kapot {
		t.Fatalf("het beschadigde bestand is niet bewaard: %v", err)
	}
}
