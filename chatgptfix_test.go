// KOGGE Chat - chatmode voor de korte golf
// Copyright (c) 2026 Richard A. Hendriksen, PD3RAH
// Vrije software onder de MIT-licentie; zie het bestand LICENSE.

package main

import (
	"bufio"
	"errors"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
	"unicode/utf8"
)

// nepCATSet is een CAT-set die bijhoudt wat er gevraagd wordt, en merkt het op
// als twee transacties tegelijk over de lijn gaan.
type nepCATSet struct {
	bezig      atomic.Int32
	overlap    atomic.Bool
	mu         sync.Mutex
	ptt        bool
	log        []string
	uitFaalt   bool
	aanFaalt   bool
	dicht      bool
	vertraging time.Duration
}

func (n *nepCATSet) transactie(naam string, f func() error) error {
	if n.bezig.Add(1) > 1 {
		n.overlap.Store(true)
	}
	defer n.bezig.Add(-1)
	if n.vertraging > 0 {
		time.Sleep(n.vertraging)
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	n.log = append(n.log, naam)
	if f != nil {
		return f()
	}
	return nil
}

func (n *nepCATSet) SetFreq(int64) error { return n.transactie("freq", nil) }
func (n *nepCATSet) GetFreq() (int64, error) {
	return 14_100_000, n.transactie("getfreq", nil)
}
func (n *nepCATSet) SetMode(bool) error { return n.transactie("mode", nil) }
func (n *nepCATSet) PTT(on bool) error {
	naam := "ptt-uit"
	if on {
		naam = "ptt-aan"
	}
	return n.transactie(naam, func() error {
		if !on && n.uitFaalt {
			return errors.New("geen antwoord van de set")
		}
		if on && n.aanFaalt {
			return errors.New("geen antwoord van de set")
		}
		n.ptt = on
		return nil
	})
}
func (n *nepCATSet) Meters() (Meters, error)       { return Meters{}, n.transactie("meters", nil) }
func (n *nepCATSet) MeterSet(bool) (Meters, error) { return Meters{}, n.transactie("meters", nil) }
func (n *nepCATSet) Close() error {
	return n.transactie("close", func() error { n.dicht = true; return nil })
}

func (n *nepCATSet) zendt() bool { n.mu.Lock(); defer n.mu.Unlock(); return n.ptt }

func engineMetNepSet(t *testing.T, n *nepCATSet) *Engine {
	t.Helper()
	cfg := *defaultConfig()
	e := NewEngine(&cfg, NewHub())
	e.rig.rig = n
	e.rig.cfg.PTTMethod = "cat"
	return e
}

// Stop vlak na de start: de zender mag daarna niet alsnog aangaan. Het
// zendgedeelte doet hier bewust geen PTT-uit achteraf, zodat een PTT-aan na
// de Stop als blijvend zenden zichtbaar wordt.
func TestStopWintVanPTTAan(t *testing.T) {
	for i := 0; i < 300; i++ {
		n := &nepCATSet{}
		e := engineMetNepSet(t, n)
		stop := make(chan struct{})
		e.mu.Lock()
		e.txStop = stop
		e.mu.Unlock()
		klaar := make(chan struct{})
		go func() {
			defer close(klaar)
			e.zetPTTAan(stop)
		}()
		e.Halt()
		<-klaar
		if n.zendt() {
			t.Fatalf("ronde %d: na Stop staat de zender aan (%v)", i, n.log)
		}
	}
}

// Met een gesloten stop wordt er helemaal niets naar de set gestuurd.
func TestGeenPTTNaStop(t *testing.T) {
	n := &nepCATSet{}
	e := engineMetNepSet(t, n)
	stop := make(chan struct{})
	close(stop)
	if aan, _ := e.zetPTTAan(stop); aan {
		t.Fatal("zetPTTAan gaf true na Stop")
	}
	if len(n.log) != 0 {
		t.Fatalf("toch verkeer naar de set: %v", n.log)
	}
}

// De poort loslaten tijdens zenden: eerst PTT uit, dan pas sluiten.
func TestPoortLosNaPTTUit(t *testing.T) {
	n := &nepCATSet{}
	e := engineMetNepSet(t, n)
	if err := e.rig.PTT(true); err != nil {
		t.Fatal(err)
	}
	if ok, msg := e.laatPoortLos(); !ok {
		t.Fatalf("loslaten mislukt: %s", msg)
	}
	if n.ptt {
		t.Fatal("zender staat na loslaten nog aan")
	}
	if !n.dicht {
		t.Fatal("poort niet gesloten")
	}
	uit, dicht := -1, -1
	for i, s := range n.log {
		if s == "ptt-uit" && uit < 0 {
			uit = i
		}
		if s == "close" {
			dicht = i
		}
	}
	if uit < 0 || dicht < uit {
		t.Fatalf("verkeerde volgorde: %v", n.log)
	}
}

// Bevestigt de set PTT-uit niet, dan blijft de poort open.
func TestPoortBlijftOpenAlsPTTUitFaalt(t *testing.T) {
	n := &nepCATSet{}
	e := engineMetNepSet(t, n)
	if err := e.rig.PTT(true); err != nil {
		t.Fatal(err)
	}
	n.uitFaalt = true
	ok, msg := e.laatPoortLos()
	if ok || msg == "" {
		t.Fatal("loslaten meldde succes terwijl de set nog zendt")
	}
	if n.dicht {
		t.Fatal("poort gesloten terwijl de set nog zendt")
	}
	// gaat het daarna wel, dan kan het alsnog
	n.uitFaalt = false
	if ok, _ := e.laatPoortLos(); !ok || !n.dicht {
		t.Fatal("tweede poging liet de poort niet los")
	}
}

// Bandwissel, uitvraag, PTT en sluiten mogen nooit tegelijk over de lijn.
func TestCATVerkeerNooitTegelijk(t *testing.T) {
	n := &nepCATSet{vertraging: 200 * time.Microsecond}
	rc := &RigCtl{rig: n}
	rc.cfg.PTTMethod = "cat"
	rc.cfg.SetMode = true
	var wg sync.WaitGroup
	for g := 0; g < 4; g++ {
		wg.Add(1)
		go func(g int) {
			defer wg.Done()
			for i := 0; i < 60; i++ {
				switch g {
				case 0:
					rc.SetFreq(14_100_000 + int64(i))
				case 1:
					rc.Poll()
				case 2:
					rc.PTT(i%2 == 0)
				case 3:
					rc.RFVermogen()
				}
			}
		}(g)
	}
	wg.Wait()
	rc.Close()
	if n.overlap.Load() {
		t.Fatal("twee CAT-transacties liepen tegelijk over de lijn")
	}
}

// Opslaan vervangt het bestand in één keer en laat niets achter.
func TestSchrijfVeilig(t *testing.T) {
	d := t.TempDir()
	pad := filepath.Join(d, "config.json")
	if err := os.WriteFile(pad, []byte("oud"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := schrijfVeilig(pad, []byte("nieuw")); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(pad); string(b) != "nieuw" {
		t.Fatalf("inhoud %q", b)
	}
	if m, _ := filepath.Glob(filepath.Join(d, "*.tmp")); len(m) != 0 {
		t.Fatalf("tijdelijke bestanden blijven staan: %v", m)
	}
	// lukt schrijven niet, dan komt er een fout terug
	if err := schrijfVeilig(filepath.Join(d, "bestaat-niet", "config.json"), []byte("x")); err == nil {
		t.Fatal("geen fout bij een map die niet bestaat")
	}
	// en het oude bestand is dan onaangetast
	if b, _ := os.ReadFile(pad); string(b) != "nieuw" {
		t.Fatalf("bestaand bestand veranderd: %q", b)
	}
}

// Mislukt het openen van een aparte PTT-poort, dan moet de al geopende
// CAT-verbinding weer dicht (hier via rigctld over TCP, zodat het zonder
// COM-poort te testen is).
func TestOpenRuimtOpBijFoutePTTPoort(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	dicht := make(chan struct{})
	go func() {
		c, err := ln.Accept()
		if err != nil {
			return
		}
		// genoeg rigctld om de openingsvraag (frequentie) te beantwoorden
		r := bufio.NewReader(c)
		for {
			if _, err := r.ReadString('\n'); err != nil {
				close(dicht)
				return
			}
			c.Write([]byte("14100000\nRPRT 0\n"))
		}
	}()
	var c Config
	c.RigSource = "rigctld"
	c.RigctldHost = "127.0.0.1"
	c.RigctldPort = ln.Addr().(*net.TCPAddr).Port
	c.PTTMethod = "rts"
	c.PTTPort = filepath.Join(t.TempDir(), "bestaat-niet")
	rc := &RigCtl{}
	if err := rc.Open(c); err == nil {
		t.Fatal("Open slaagde met een PTT-poort die niet bestaat")
	}
	select {
	case <-dicht:
	case <-time.After(2 * time.Second):
		t.Fatal("de CAT-verbinding bleef open na de mislukte PTT-poort")
	}
	if rc.HasCAT() {
		t.Fatal("RigCtl houdt de verbinding nog vast")
	}
}

func postbusVoorTest(t *testing.T) *Postbus {
	t.Helper()
	return &Postbus{pad: filepath.Join(t.TempDir(), "postbus.json"), stop: make(chan struct{})}
}

// Een bericht dat al op de verbinding staat, kan niet meer weg.
func TestPostbusWegTijdensVersturen(t *testing.T) {
	p := postbusVoorTest(t)
	it, err := p.Zet("QA1ABC", "hallo")
	if err != nil {
		t.Fatal(err)
	}
	p.mu.Lock()
	it.Status, p.bezig, p.gezet = "bezig", it, true
	p.mu.Unlock()
	if err := p.Weg(it.ID); !errors.Is(err, errPostOnderweg) {
		t.Fatalf("Weg tijdens versturen gaf %v", err)
	}
	if len(p.Lijst()) != 1 {
		t.Fatal("bericht verdween terwijl het onderweg is")
	}
	// nog niet op de verbinding (verbinding wordt opgezet): mag wel weg
	p.mu.Lock()
	p.gezet = false
	p.mu.Unlock()
	if err := p.Weg(it.ID); err != nil {
		t.Fatal(err)
	}
	if len(p.Lijst()) != 0 || p.bezig != nil {
		t.Fatal("bericht niet weg of postbus nog bezig")
	}
}

// De postbus wordt in één keer weggeschreven en is na herladen gelijk.
func TestPostbusBewaart(t *testing.T) {
	p := postbusVoorTest(t)
	if _, err := p.Zet("QA1ABC", "eerste"); err != nil {
		t.Fatal(err)
	}
	if _, err := p.Zet("QA0XYZ", "tweede"); err != nil {
		t.Fatal(err)
	}
	q := &Postbus{pad: p.pad}
	q.laad()
	if len(q.items) != 2 {
		t.Fatalf("na herladen %d berichten", len(q.items))
	}
	if m, _ := filepath.Glob(filepath.Join(filepath.Dir(p.pad), "*.tmp")); len(m) != 0 {
		t.Fatalf("tijdelijke bestanden blijven staan: %v", m)
	}
}

// De postbus kort een bericht af op tekens, nooit midden in een teken.
func TestPostbusKortAfOpTekens(t *testing.T) {
	p := postbusVoorTest(t)
	lang := strings.Repeat("é", 400)
	it, err := p.Zet("QA1ABC", lang)
	if err != nil {
		t.Fatal(err)
	}
	if !utf8.ValidString(it.Tekst) || utf8.RuneCountInString(it.Tekst) != 300 {
		t.Fatalf("afgekort tot %d tekens, geldig=%v", utf8.RuneCountInString(it.Tekst), utf8.ValidString(it.Tekst))
	}
}
