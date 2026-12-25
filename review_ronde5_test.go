// KOGGE Chat - reviewronde 5 (25-12-2026): bevestigingstest voor het vasthouden
// van opdrachtMu en e.pttMu tijdens de wachtwoordwijziging in beheer.

package main

import (
	"bytes"
	"net/http"
	"net/http/httptest"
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

	// Een open verbinding op de afstandsserver laat Shutdown 2 s wachten.
	stopt := hangendeAfstandsserver(t, a)
	a.mu.Lock()
	a.b.Aan = false // na a.Stop() hoeft geen nieuwe server te starten
	a.mu.Unlock()

	req := httptest.NewRequest(http.MethodPost, "/api/afstand",
		bytes.NewBufferString(`{"wachtwoord":"nieuw-wachtwoord"}`))
	beheerKlaar := make(chan struct{})
	go func() {
		defer close(beheerKlaar)
		a.beheer(httptest.NewRecorder(), req)
	}()

	// Pas meten als Shutdown echt loopt, niet na een vaste wachttijd: op een
	// trage pc zou Halt anders vóór of na de herstart vallen.
	wachtOp(t, stopt, "Shutdown in beheer")
	begin := time.Now()
	e.Halt()
	duur := time.Since(begin)
	select {
	case <-beheerKlaar:
		t.Error("Halt was pas klaar na de herstart van de server")
	default:
	}
	if n.zendt() {
		t.Error("PTT bleef aan nadat Halt klaar was")
	}
	if duur > 500*time.Millisecond {
		t.Errorf("Halt werd %v geblokkeerd door srv.Shutdown in beheer; verwacht < 500 ms", duur)
	}
	wachtOp(t, beheerKlaar, "beheer")
}
