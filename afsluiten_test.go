// KOGGE Chat - chatmode voor de korte golf
// Copyright (c) 2026 Richard A. Hendriksen, PD3RAH
// Vrije software onder de MIT-licentie; zie het bestand LICENSE.

package main

import (
	"net"
	"net/http"
	"sync"
	"testing"
	"time"
)

// hangendeAfstandsserver geeft a een server met één open verbinding, zodat
// srv.Shutdown in a.Stop de volle 2 s wacht. Het teruggegeven kanaal gaat
// dicht zodra Shutdown echt loopt.
func hangendeAfstandsserver(t *testing.T, a *Afstand) <-chan struct{} {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	actief := make(chan struct{})
	var eenKeer sync.Once
	srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		eenKeer.Do(func() { close(actief) })
		<-r.Context().Done()
	})}
	stopt := make(chan struct{})
	var stoptEens sync.Once
	srv.RegisterOnShutdown(func() { stoptEens.Do(func() { close(stopt) }) })
	go srv.Serve(ln)
	t.Cleanup(func() { srv.Close() })
	go func() {
		if resp, err := http.Get("http://" + ln.Addr().String() + "/events"); err == nil {
			resp.Body.Close()
		}
	}()
	select {
	case <-actief:
	case <-time.After(5 * time.Second):
		t.Fatal("de proefverbinding kwam niet tot stand")
	}
	a.mu.Lock()
	a.srv = srv
	a.mu.Unlock()
	return stopt
}

func wachtOp(t *testing.T, k <-chan struct{}, wat string) {
	t.Helper()
	select {
	case <-k:
	case <-time.After(10 * time.Second):
		t.Fatalf("te lang gewacht op: %s", wat)
	}
}

// Afsluiten tijdens het zenden: de PTT moet meteen los, niet pas nadat de
// afstandsserver (tot 2 s) op open verbindingen heeft gewacht. En in die tijd
// mag er niets meer aangaan (review 25-12-2026, ronde 5).
func TestAfsluitenLaatPTTMeteenLos(t *testing.T) {
	e, a, _, _ := review36Proef(t)
	n := &nepCATSet{}
	e.rig.rig = n
	e.rig.cfg.PTTMethod = "cat"
	if err := e.rig.PTT(true); err != nil {
		t.Fatal(err)
	}
	if !n.zendt() {
		t.Fatal("testset staat niet te zenden")
	}
	stopt := hangendeAfstandsserver(t, a)

	klaar := make(chan struct{})
	go func() {
		defer close(klaar)
		e.Afsluiten()
	}()

	// zodra de server begint te stoppen, moet de PTT al los zijn; geen
	// tijdslimiet, want die zegt op een trage pc niets
	wachtOp(t, stopt, "het stoppen van de server")
	if n.zendt() {
		t.Error("de PTT was nog aan toen het wachten op de afstandsserver begon")
	}

	// een opdracht die nog net binnenkwam terwijl de server stopt
	if aan, _ := e.zetPTTAan(make(chan struct{})); aan {
		t.Error("tijdens het afsluiten ging de PTT nog aan")
	}
	wachtOp(t, klaar, "Afsluiten")
	if n.zendt() {
		t.Error("de set zendt nog na Afsluiten")
	}
}

// aanvraagSet start tijdens de eerste PTT-uit een nieuwe aanvraag, die dan op
// pttMu staat te wachten.
type aanvraagSet struct {
	nepCATSet
	eens     sync.Once
	aanvraag func()
}

func (n *aanvraagSet) PTT(on bool) error {
	if !on {
		n.eens.Do(n.aanvraag)
	}
	return n.nepCATSet.PTT(on)
}

// Een aanvraag die tijdens de laatste Halt binnenkomt, mag de PTT niet meer
// aanzetten: daarna gaat de CAT-poort dicht en kan niemand hem nog loslaten
// (review 25-12-2026, ronde 5).
func TestGeenPTTMeerTijdensAfsluiten(t *testing.T) {
	for i := 0; i < 20; i++ {
		e := engineMetNepSet(t, &nepCATSet{})
		e.afstand = nil // één Halt, dan de controle, dan Close
		uitslag := make(chan bool, 1)
		n := &aanvraagSet{aanvraag: func() {
			go func() {
				aan, _ := e.zetPTTAan(make(chan struct{}))
				uitslag <- aan
			}()
		}}
		n.vertraging = 3 * time.Millisecond // zoals een echte set: niet meteen klaar
		e.rig.rig = n
		e.Afsluiten()
		if <-uitslag {
			t.Fatal("de PTT-aanvraag tijdens het afsluiten werd niet geweigerd")
		}
		if n.zendt() {
			t.Fatal("de set zendt nog na het sluiten van de CAT-poort")
		}
	}
}

// Een herstart van de afstandsserver die al liep toen het afsluiten begon,
// mag daarna geen nieuwe server meer openen (review 25-12-2026, ronde 5).
func TestGeenNieuweAfstandsserverNaAfsluiten(t *testing.T) {
	e, a, _, _ := review36Proef(t)
	e.rig.rig = &nepCATSet{}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	poort := ln.Addr().(*net.TCPAddr).Port
	ln.Close()
	a.mu.Lock()
	a.b.Aan, a.b.Poort = true, poort
	a.mu.Unlock()
	stopt := hangendeAfstandsserver(t, a)
	klaar := make(chan struct{})
	go func() {
		defer close(klaar)
		a.Start()
	}()
	wachtOp(t, stopt, "de herstart")
	e.Afsluiten()
	wachtOp(t, klaar, "het einde van de herstart")
	a.Start() // ook een latere start doet niets meer
	a.mu.Lock()
	draait := a.srv != nil
	a.mu.Unlock()
	if draait {
		t.Error("na Afsluiten draait er weer een afstandsserver")
	}
}

// Is Sluit klaar, dan gaat de poort niet meer open, ook niet even, door een
// Start die nog bezig was (review 26-12-2026).
func TestPoortGaatNietMeerOpenNaSluit(t *testing.T) {
	_, a, _, _ := review36Proef(t)
	for i := 0; i < 5; i++ {
		ln, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		adres := ln.Addr().(*net.TCPAddr)
		ln.Close()
		a.mu.Lock()
		a.gesloten = false
		a.b.Aan, a.b.Poort = true, adres.Port
		a.mu.Unlock()
		klaar := make(chan struct{})
		go func() {
			defer close(klaar)
			a.Start()
		}()
		time.Sleep(time.Duration(i) * 200 * time.Microsecond)
		a.Sluit()
		// Start vasthouden waar hij a.mu nodig heeft, en kijken of de poort
		// intussen toch opengaat
		a.mu.Lock()
		open := false
		for begin := time.Now(); !open && time.Since(begin) < 100*time.Millisecond; {
			if c, err := net.DialTimeout("tcp", adres.String(), 20*time.Millisecond); err == nil {
				c.Close()
				open = true
			}
		}
		a.mu.Unlock()
		wachtOp(t, klaar, "Start")
		if open {
			t.Fatal("de poort ging na Sluit nog open")
		}
	}
}
