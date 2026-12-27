// KOGGE Chat - chatmode voor de korte golf
// Copyright (c) 2026 Richard A. Hendriksen, PD3RAH
// Vrije software onder de MIT-licentie; zie het bestand LICENSE.

package main

import (
	"os"
	"path/filepath"
	"testing"
)

// Lukt het schrijven niet, dan gaat er geen half bestand naar TQSL.
func TestADIFTijdelijkMeldtSchrijffout(t *testing.T) {
	p := filepath.Join(t.TempDir(), "vol.adi")
	if err := os.WriteFile(p, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(p) // alleen lezen: schrijven mislukt, zoals op een volle schijf
	if err != nil {
		t.Fatal(err)
	}
	if vulADIF(f, "<EOR>") == nil {
		t.Fatal("een mislukte schrijfopdracht wordt niet gemeld")
	}
}

// Elke nieuwe melding heeft een vertaling.
func TestMeldingenRonde9Vertaald(t *testing.T) {
	d := t.TempDir()
	for _, v := range []string{"HOME", "XDG_CONFIG_HOME", "APPDATA"} {
		t.Setenv(v, d)
	}
	if err := os.WriteFile(filepath.Join(appDir(), "config.json"), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	defer func(s string) { instellingenFout = s }(instellingenFout)
	instellingenFout = ""
	loadConfig()
	if instellingenFout == "" {
		t.Fatal("geen melding bij een beschadigd bestand")
	}
	for _, nl := range []string{instellingenFout, "Een uitzending die een afgemeld apparaat had klaargezet, is vervallen."} {
		for _, taal := range []string{"en", "de"} {
			if vertaalMelding(taal, nl) == nl {
				t.Errorf("%s: niet vertaald: %s", taal, nl)
			}
		}
	}
}
