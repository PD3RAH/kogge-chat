// KOGGE Chat - chatmode voor de korte golf
// Copyright (c) 2026 Richard A. Hendriksen, PD3RAH
// Vrije software onder de MIT-licentie; zie het bestand LICENSE.

package modem

import "testing"

func TestIDBlokHeenEnTerug(t *testing.T) {
	bits := ChatDataBits(ChatIDLevel)
	if bits < 80 {
		t.Fatalf("niveau %d heeft maar %d bits, te weinig voor vijftien tekens", ChatIDLevel, bits)
	}
	gevallen := []struct{ call, grid, wilCall, wilGrid string }{
		{"PD3RAH", "JO22ns", "PD3RAH", "JO22ns"},
		{"pd3rah", "jo22NS", "PD3RAH", "JO22ns"},
		{"PA0AAA", "JO22", "PA0AAA", "JO22"},
		{"G0ABC/M", "IO91wm", "G0ABC/M", "IO91wm"},
		{"VK9XYZ/QRP", "RH10", "VK9XYZ/QRP", "RH10"},
		{"PD3RAH", "", "PD3RAH", ""},
	}
	for _, g := range gevallen {
		c, gr := UnpackID(PackID(g.call, g.grid, bits))
		if c != g.wilCall || gr != g.wilGrid {
			t.Errorf("%q %q -> %q %q, verwacht %q %q", g.call, g.grid, c, gr, g.wilCall, g.wilGrid)
		}
	}
}

// Te lang: de locator mag ingekort worden, de roepnaam moet heel blijven.
func TestIDBlokKortInBijTeLang(t *testing.T) {
	bits := ChatDataBits(ChatIDLevel)
	c, g := UnpackID(PackID("PA1000SNT/P", "JO22ns", bits))
	if c != "PA1000SNT/P" {
		t.Errorf("roepnaam ingekort: %q", c)
	}
	if g != "" {
		t.Errorf("locator %q; bij zo'n lange roepnaam hoort die te vervallen", g)
	}
	// net te lang met zes tekens locator: dan gaat de locator naar vier
	if c, g := UnpackID(PackID("PA1000SNT", "JO22ns", ChatDataBits(ChatIDLevel))); c != "PA1000SNT" || g != "JO22" {
		t.Errorf("PA1000SNT JO22ns -> %q %q, verwacht PA1000SNT JO22", c, g)
	}
}

// Ruis mag geen spookroepnaam opleveren die op een echte lijkt.
func TestIDBlokLeegBijNullen(t *testing.T) {
	if c, _ := UnpackID(make([]uint8, ChatDataBits(ChatIDLevel))); c != "" {
		t.Errorf("leeg blok gaf roepnaam %q", c)
	}
}
