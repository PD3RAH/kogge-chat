// KOGGE Chat - chatmode voor de korte golf
// Copyright (c) 2026 Richard A. Hendriksen, PD3RAH
// Vrije software onder de MIT-licentie; zie het bestand LICENSE.

package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// proefMap: hierin staan tijdens de tests de instellingen en het logboek.
var proefMap string

// TestMain schermt alle tests af van de pc waarop ze draaien. Vier tests
// bewaarden de standaardinstellingen in het echte config.json van wie ze
// draaide: roepnaam, set en vinkjes waren dan weg (26-12-2026). Ook mag een
// test nooit iets melden bij de echte kaartserver.
func TestMain(m *testing.M) {
	standaardMeldURL = "http://127.0.0.1:9/spot/spot.php"
	if os.Getenv("KOGGE_TEST_HANDLEIDING_POORT") != "" {
		os.Exit(m.Run()) // tweede proces van een test; die gaf al een eigen map mee
	}
	d, err := os.MkdirTemp("", "koggetest")
	if err != nil {
		fmt.Fprintln(os.Stderr, "geen proefmap, dus geen tests:", err)
		os.Exit(1)
	}
	proefMap = d
	for _, v := range []string{"APPDATA", "LOCALAPPDATA", "USERPROFILE", "HOME", "XDG_CONFIG_HOME"} {
		if err := os.Setenv(v, d); err != nil {
			fmt.Fprintln(os.Stderr, "afschermen mislukt, dus geen tests:", err)
			os.Exit(1)
		}
	}
	uit := m.Run()
	_ = os.RemoveAll(d)
	os.Exit(uit)
}

// Zonder eigen map in de test zelf komt alles in de proefmap terecht.
func TestEchteInstellingenAfgeschermd(t *testing.T) {
	for naam, pad := range map[string]string{"instellingen": appDir(), "logboek": docDir()} {
		if rel, err := filepath.Rel(proefMap, pad); proefMap == "" || err != nil || strings.HasPrefix(rel, "..") {
			t.Errorf("%s: %s ligt buiten de proefmap", naam, pad)
		}
	}
}
