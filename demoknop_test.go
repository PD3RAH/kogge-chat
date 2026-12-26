// KOGGE Chat - chatmode voor de korte golf
// Copyright (c) 2026 Richard A. Hendriksen, PD3RAH
// Vrije software onder de MIT-licentie; zie het bestand LICENSE.

package main

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// De Demo-knop stuurde alle instellingen terug uit een kopie van het scherm.
// Was die verouderd, bijvoorbeeld na de meldtest, dan ging het vinkje voor het
// melden vanzelf weer uit (26-12-2026).
func TestDemoKnopLaatInstellingenStaan(t *testing.T) {
	e, _, _ := afstandProef(t)
	e.mu.Lock()
	e.cfg.DemoMode = true
	e.cfg.RigProtocol, e.cfg.Port, e.cfg.PTTMethod = "none", "", "vox" // nooit een echte set openen
	e.cfg.Melden, e.cfg.MeldURL, e.cfg.TuneSec = true, "http://127.0.0.1:9/x", 45
	e.mu.Unlock()
	mux := e.afstand.muxNu()
	for _, aan := range []string{"false", "true"} {
		w := verzoek(mux, http.MethodPost, "/api/cmd", `{"cmd":"demo","on":`+aan+`}`, "", nil)
		if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"ok":true`) {
			t.Fatalf("demo %s: %d %s", aan, w.Code, w.Body.String())
		}
		e.mu.Lock()
		c := *e.cfg
		e.mu.Unlock()
		if c.DemoMode != (aan == "true") {
			t.Errorf("demo staat op %v, wil %s", c.DemoMode, aan)
		}
		if !c.Melden || c.TuneSec != 45 {
			t.Errorf("na demo %s: melden=%v tuneSec=%d; de rest hoort te blijven staan", aan, c.Melden, c.TuneSec)
		}
		b, err := os.ReadFile(filepath.Join(appDir(), "config.json"))
		if err != nil || !strings.Contains(string(b), `"melden": true`) {
			t.Errorf("na demo %s staat melden niet meer aan in het bestand (%v)", aan, err)
		}
	}

	// en het scherm gebruikt die opdracht, zonder de instellingen mee te sturen
	b, err := uiFS.ReadFile("ui/app.js")
	if err != nil {
		t.Fatal(err)
	}
	_, knop, ok := strings.Cut(string(b), `$("#btnDemo").onclick`)
	if !ok {
		t.Fatal("Demo-knop niet gevonden")
	}
	knop, _, _ = strings.Cut(knop, "\n};")
	if !strings.Contains(knop, `api("demo"`) || strings.Contains(string(b), "JSON.stringify(hdrCfg)") {
		t.Error("de Demo-knop stuurt nog alle instellingen terug")
	}
}
