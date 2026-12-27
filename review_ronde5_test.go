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

// zendendeProef: een afstandsingang en een testset die staat te zenden.
func zendendeProef(t *testing.T) (*Engine, *Afstand, *nepCATSet) {
	t.Helper()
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
	return e, a, n
}

func wijzigWachtwoord(a *Afstand) {
	a.beheer(httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, "/api/afstand",
		bytes.NewBufferString(`{"wachtwoord":"nieuw-wachtwoord"}`)))
}

// Een wachtwoordwijziging riep a.Start() aan met opdrachtMu en e.pttMu vast.
// (Opgelost: beheer geeft beide sloten nu vrij vóór de herstart.)
// a.Start() -> a.Stop() -> srv.Shutdown(ctx) wacht tot 2 s op een actieve
// verbinding van de afstandsserver. Zolang die twee sloten vaststaan, kan
// Engine.Halt() (en daarmee PTT loslaten en het zendrecht intrekken) niet
// tussendoor, ook niet als de zender op dat moment aan staat.
//
// Het bewijs is de volgorde, niet een tijd: Halt is klaar terwijl Shutdown nog
// wacht. Met de sloten vast kan dat nooit. Staat de pc net zo lang stil dat
// Shutdown al voorbij is, dan zegt die poging niets en volgt een nieuwe.
func TestWachtwoordWijzigingBlokkeertHaltTijdensShutdown(t *testing.T) {
	e, a, n := zendendeProef(t)
	a.mu.Lock()
	a.b.Aan = false // na a.Stop() hoeft geen nieuwe server te starten
	a.mu.Unlock()
	for poging := 0; poging < 3; poging++ {
		if err := e.rig.PTT(true); err != nil {
			t.Fatal(err)
		}
		// Een open verbinding op de afstandsserver laat Shutdown 2 s wachten.
		stopt := hangendeAfstandsserver(t, a)
		beheerKlaar := make(chan struct{})
		go func() {
			defer close(beheerKlaar)
			wijzigWachtwoord(a)
		}()
		wachtOp(t, stopt, "Shutdown in beheer")
		e.Halt()
		if n.zendt() {
			t.Fatal("PTT bleef aan nadat Halt klaar was")
		}
		tijdens := false
		select {
		case <-beheerKlaar:
		default:
			tijdens = true
		}
		wachtOp(t, beheerKlaar, "beheer")
		if tijdens {
			return
		}
	}
	t.Error("Halt was nooit klaar vóór het einde van de herstart: srv.Shutdown in beheer houdt hem op")
}

// Het omrekenen van een nieuw wachtwoord kost tientallen milliseconden; dan
// mogen de sloten die Halt nodig heeft niet vaststaan (review 26-12-2026).
func TestWachtwoordOmrekenenZonderSloten(t *testing.T) {
	e, a, n := zendendeProef(t)
	echt := wachtwoordHash
	defer func() { wachtwoordHash = echt }()
	gerekend, vrij := false, false
	wachtwoordHash = func(ww, zout []byte, iter, lengte int) []byte {
		gerekend = true
		// een ander kan het slot even hebben, dus een paar keer proberen
		for begin := time.Now(); !vrij && time.Since(begin) < 2*time.Second; time.Sleep(time.Millisecond) {
			if e.pttMu.TryLock() {
				e.pttMu.Unlock()
				vrij = true
			}
		}
		if vrij {
			e.Halt()
		}
		return echt(ww, zout, iter, lengte)
	}
	wijzigWachtwoord(a)
	if !gerekend {
		t.Fatal("het wachtwoord werd niet omgerekend")
	}
	if !vrij || n.zendt() {
		t.Error("tijdens het omrekenen van het wachtwoord kon Halt de PTT niet loslaten")
	}
	if goed, _ := a.wachtwoordKlopt("nieuw-wachtwoord"); !goed {
		t.Error("het nieuwe wachtwoord werkt niet")
	}
}

// Een nieuw wachtwoord meldt alle apparaten af; wat een van hen nog uitzendt,
// stopt meteen, net als bij afmelden (review 26-12-2026).
func TestNieuwWachtwoordStoptUitzendingVanApparaat(t *testing.T) {
	_, a, n := zendendeProef(t)
	a.mu.Lock()
	id := a.b.Sessies[0].ID
	a.mu.Unlock()
	if !a.zetEigenaar(id) {
		t.Fatal("het apparaat kreeg geen zendrecht")
	}
	wijzigWachtwoord(a)
	if n.zendt() {
		t.Error("de uitzending van het afgemelde apparaat liep door")
	}
	if door := a.eigenaarNu(); door != "" {
		t.Errorf("het zendrecht ging niet terug naar de shack: %q", door)
	}
}
