// KOGGE Chat - chatmode voor de korte golf
// Copyright (c) 2026 Richard A. Hendriksen, PD3RAH
// Vrije software onder de MIT-licentie; zie het bestand LICENSE.

package main

import (
	"path/filepath"
	"testing"
)

// Een ander bericht dat afgeleverd wordt terwijl het postbusbericht nog
// onderweg is, mag het postbusbericht niet als afgeleverd markeren.
func TestPostbusAlleenEigenBericht(t *testing.T) {
	it := &PostItem{Aan: "PE1DEMO", Tekst: "hallo"}
	p := &Postbus{pad: filepath.Join(t.TempDir(), "postbus.json"), items: []*PostItem{it}}
	p.bezig, p.gezet, p.seq = it, true, 5
	p.Afgeleverd(4)
	if it.Status == "afgeleverd" {
		t.Fatal("bericht 4 markeerde het postbusbericht (5) als afgeleverd")
	}
	p.Afgeleverd(5)
	if it.Status != "afgeleverd" {
		t.Fatalf("status %q na aflevering van het eigen bericht", it.Status)
	}
}
