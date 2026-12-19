// KOGGE Chat - chatmode voor de korte golf
// Copyright (c) 2026 Richard A. Hendriksen, PD3RAH
// Vrije software onder de MIT-licentie; zie het bestand LICENSE.

package main

import (
	"math/rand"
	"testing"
)

// Het vinkje "Stoorpulsblanker" moet echt iets doen: aan drukt een harde puls
// weg, uit laat het venster onaangeroerd.
func TestBlankerVolgtInstelling(t *testing.T) {
	maak := func() []float64 {
		rng := rand.New(rand.NewSource(1))
		x := make([]float64, 12000)
		for i := range x {
			x[i] = rng.NormFloat64() * 0.1
		}
		for i := 6000; i < 6048; i++ {
			x[i] = 30 // statische ontlading
		}
		return x
	}
	for _, aan := range []bool{true, false} {
		cfg := *defaultConfig()
		cfg.Blanker = aan
		e := NewEngine(&cfg, NewHub())
		x := maak()
		e.blank(x)
		piek := 0.0
		for _, v := range x[6000:6048] {
			if v > piek {
				piek = v
			}
		}
		if aan && piek > 1 {
			t.Errorf("blanker aan: puls staat er nog (piek %.1f)", piek)
		}
		if !aan && piek != 30 {
			t.Errorf("blanker uit: venster is toch veranderd (piek %.1f)", piek)
		}
	}
}
