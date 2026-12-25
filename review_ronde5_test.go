// KOGGE Chat - reviewronde 5 (25-12-2026): bevestigingstest voor het vasthouden
// van opdrachtMu en e.pttMu tijdens de wachtwoordwijziging in beheer.

package main

import (
	"bytes"
	"net"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"
)

// Een wachtwoordwijziging riep a.Start() aan met opdrachtMu en e.pttMu vast.
// (Opgelost: beheer geeft beide sloten nu vrij vóór de herstart.)
// a.Start() -> a.Stop() -> srv.Shutdown(ctx) wacht tot 2 s op een actieve
// verbinding van de afstandsserver. Zolang die twee sloten vaststaan, kan
// Engine.Halt() (en daarmee PTT loslaten en het zendrecht intrekken) niet
// tussendoor, ook niet als de zender op dat moment aan staat.
func TestWachtwoordWijzigingBlokkeertHaltTijdensShutdown(t *testing.T) {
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

	// Een open verbinding op de afstandsserver die Shutdown laat wachten.
	actief := make(chan struct{})
	var eenKeer sync.Once
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		eenKeer.Do(func() { close(actief) })
		<-r.Context().Done()
	})}
	go srv.Serve(ln)
	t.Cleanup(func() { srv.Close() })
	go func() {
		resp, err := http.Get("http://" + ln.Addr().String() + "/events")
		if err == nil {
			resp.Body.Close()
		}
	}()
	<-actief

	a.mu.Lock()
	a.srv = srv
	a.b.Aan = false // na a.Stop() hoeft geen nieuwe server te starten
	a.mu.Unlock()

	req := httptest.NewRequest(http.MethodPost, "/api/afstand",
		bytes.NewBufferString(`{"wachtwoord":"nieuw-wachtwoord"}`))
	w := httptest.NewRecorder()
	beheerKlaar := make(chan struct{})
	go func() {
		defer close(beheerKlaar)
		a.beheer(w, req)
	}()

	// Geef beheer de kans om opdrachtMu en e.pttMu te nemen en in Shutdown te komen.
	time.Sleep(100 * time.Millisecond)
	if e.pttMu.TryLock() {
		e.pttMu.Unlock()
		t.Log("pttMu was op dit moment vrij")
	} else {
		t.Log("beheer houdt pttMu vast")
	}
	type meting struct {
		duur      time.Duration
		pttAanNog bool
	}
	haltKlaar := make(chan meting, 1)
	begin := time.Now()
	go func() {
		start := time.Now()
		e.Halt()
		haltKlaar <- meting{time.Since(start), n.zendt()}
	}()
	<-beheerKlaar
	m := <-haltKlaar
	t.Logf("Halt duurde %v na het begin van de wachtwoordwijziging (totaal %v), PTT nog aan: %v",
		m.duur, time.Since(begin), m.pttAanNog)
	if m.duur > 500*time.Millisecond {
		t.Errorf("Halt (en daarmee PTT loslaten / intrekken van zendrecht) werd %v geblokkeerd "+
			"door srv.Shutdown in beheer; verwacht < 500 ms", m.duur)
	}
	if m.pttAanNog {
		t.Error("PTT bleef aan nadat Halt klaar was")
	}
}
