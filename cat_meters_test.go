// KOGGE Chat - chatmode voor de korte golf
// Copyright (c) 2026 Richard A. Hendriksen, PD3RAH
// Vrije software onder de MIT-licentie; zie het bestand LICENSE.

package main

import (
	"math"
	"testing"
)

// De stroommeter heeft per model een eigen schaal. Met de tabel van de
// IC-7300 op een IC-9700 leest de stroom er fors naast.
func TestStroommeterPerModel(t *testing.T) {
	gevallen := []struct {
		naam string
		addr byte
		rauw float64
		amp  float64
		max  float64
	}{
		{"IC-7300 bij 10 A", civIC7300, 97, 10, 25},
		{"IC-7300 bij 15 A", civIC7300, 146, 15, 25},
		{"IC-7300 vol", civIC7300, 241, 25, 25},
		{"IC-9700 bij 10 A", civIC9700, 121, 10, 20},
		{"IC-9700 vol", civIC9700, 241, 20, 20},
	}
	for _, g := range gevallen {
		r := &icomRig{addr: g.addr}
		ijk, max := r.idIjk()
		got := interp(g.rauw, ijk)
		if math.Abs(got-g.amp) > 0.05 {
			t.Errorf("%s: %.1f A, verwacht %.1f", g.naam, got, g.amp)
		}
		if max != g.max {
			t.Errorf("%s: bovenkant %.0f, verwacht %.0f", g.naam, max, g.max)
		}
	}

	// en het verschil zichtbaar maken: dezelfde rauwe waarde, twee modellen
	r73 := &icomRig{addr: civIC7300}
	r97 := &icomRig{addr: civIC9700}
	i73, _ := r73.idIjk()
	i97, _ := r97.idIjk()
	a, b := interp(121, i73), interp(121, i97)
	if math.Abs(a-b) < 1 {
		t.Errorf("de twee tabellen geven hetzelfde (%.1f / %.1f); dan klopt er iets niet", a, b)
	}
	t.Logf("rauwe waarde 121 is %.1f A op een 7300 en %.1f A op een 9700", a, b)
}
