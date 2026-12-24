// KOGGE Chat - chatmode voor de korte golf
// Copyright (c) 2026 Richard A. Hendriksen, PD3RAH
// Vrije software onder de MIT-licentie; zie het bestand LICENSE.

package main

import "testing"

// De oude standaardzin van F6 wordt de nieuwe met %S%; een eigen zin blijft.
func TestF6OudeStandaardWordtNieuw(t *testing.T) {
	uit := macrosOpruimen([]MacroDef{{F: "F6", K: "Rig", Txt: f6Oud}})
	if uit[5].Txt != "Mijn set is een %S%." {
		t.Fatalf("F6 werd %q", uit[5].Txt)
	}
	eigen := "FT-710 met een dipool"
	uit = macrosOpruimen([]MacroDef{{F: "F6", K: "Rig", Txt: eigen}})
	if uit[5].Txt != eigen {
		t.Fatalf("eigen F6-zin veranderd in %q", uit[5].Txt)
	}
}
