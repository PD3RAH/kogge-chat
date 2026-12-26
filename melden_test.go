// KOGGE Chat - chatmode voor de korte golf
// Copyright (c) 2026 Richard A. Hendriksen, PD3RAH
// Vrije software onder de MIT-licentie; zie het bestand LICENSE.

package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Melden staat standaard aan. Een test mag nooit naar de echte kaartserver
// sturen, dus die krijgt een adres waar niets luistert.
func TestMain(m *testing.M) {
	standaardMeldURL = "http://127.0.0.1:9/spot/spot.php"
	os.Exit(m.Run())
}

// Melden staat aan bij een nieuwe installatie; wie het uitzette, houdt het uit.
func TestMeldenStandaardAan(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	if !loadConfig().Melden {
		t.Error("nieuwe installatie: melden hoort aan te staan")
	}
	for _, aan := range []bool{false, true} {
		b, _ := json.Marshal(map[string]any{"myCall": "PA3TEST", "melden": aan})
		if err := os.WriteFile(filepath.Join(appDir(), "config.json"), b, 0o600); err != nil {
			t.Fatal(err)
		}
		if c := loadConfig(); c.Melden != aan {
			t.Errorf("opgeslagen keuze %v werd %v", aan, c.Melden)
		}
	}
}

// De proefmelding zet melden aan in de instellingen. Bleef het vinkje op het
// scherm leeg, dan zette Opslaan daarna het melden weer uit (26-12-2026).
func TestProefmeldingZetVinkjeAan(t *testing.T) {
	b, err := uiFS.ReadFile("ui/app.js")
	if err != nil {
		t.Fatal(err)
	}
	_, knop, ok := strings.Cut(string(b), `$("#btnMeldTest").onclick`)
	if !ok {
		t.Fatal("knop voor de proefmelding niet gevonden")
	}
	knop, _, _ = strings.Cut(knop, "\n};")
	if !strings.Contains(knop, "melden: true") || !strings.Contains(knop, `$("#cfgMelden").checked = true`) {
		t.Error("de proefmelding zet melden aan zonder dat het vinkje meegaat")
	}
}

// Bij de eerste start is de keuze te zien, voordat er een roepnaam is en er
// dus iets gemeld kan worden.
func TestMeldkeuzeInInstelronde(t *testing.T) {
	html, err := uiFS.ReadFile("ui/index.html")
	if err != nil {
		t.Fatal(err)
	}
	js, err := uiFS.ReadFile("ui/app.js")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(html), `id="wzMelden"`) {
		t.Error("de instelronde toont de keuze voor melden niet")
	}
	for _, s := range []string{`$("#wzMelden").checked = !!c.melden`, `c.melden = $("#wzMelden").checked`} {
		if !strings.Contains(string(js), s) {
			t.Errorf("ontbreekt in app.js: %s", s)
		}
	}
}
