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
// srv.Shutdown in a.Stop de volle 2 s wacht.
func hangendeAfstandsserver(t *testing.T, a *Afstand) {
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
}

// Afsluiten tijdens het zenden: de PTT moet meteen los, niet pas nadat de
// afstandsserver (tot 2 s) op open verbindingen heeft gewacht. En wat in die
// tijd nog aangaat, gaat vóór het sluiten van de CAT-poort ook weer uit
// (review 25-12-2026, ronde 5).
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
	hangendeAfstandsserver(t, a)

	klaar := make(chan struct{})
	begin := time.Now()
	go func() {
		defer close(klaar)
		e.Afsluiten()
	}()
	for n.zendt() && time.Since(begin) < 5*time.Second {
		time.Sleep(5 * time.Millisecond)
	}
	if d := time.Since(begin); d > 500*time.Millisecond {
		t.Errorf("de PTT ging pas na %v los; verwacht < 500 ms", d)
	}

	// een opdracht die nog net binnenkwam terwijl de server stopt
	select {
	case <-klaar:
		t.Log("afsluiten was al klaar; tweede deel overgeslagen")
	default:
		if err := e.rig.PTT(true); err != nil {
			t.Fatal(err)
		}
	}
	select {
	case <-klaar:
	case <-time.After(10 * time.Second):
		t.Fatal("Afsluiten kwam niet terug")
	}
	if n.zendt() {
		t.Error("de set zendt nog na Afsluiten")
	}
}
