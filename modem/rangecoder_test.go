// KOGGE Chat - chatmode voor de korte golf
// Copyright (c) 2026 Richard A. Hendriksen, PD3RAH
// Vrije software onder de MIT-licentie; zie het bestand LICENSE.

package modem

import (
	"fmt"
	"math"
	"math/rand"
	"testing"
)

func TestRangeCoder(t *testing.T) {
	rng := rand.New(rand.NewSource(5))
	for _, p0 := range []float64{0.5, 0.9, 0.99, 0.05} {
		n := 20000
		bits := make([]int, n)
		for i := range bits {
			if rng.Float64() < p0 {
				bits[i] = 0
			} else {
				bits[i] = 1
			}
		}
		e := NewRangeEncoder()
		m := NewBitModel()
		for _, b := range bits {
			e.EncodeBit(&m, b)
		}
		out := e.Finish()
		d := NewRangeDecoder(out)
		m2 := NewBitModel()
		for i, want := range bits {
			if got := d.DecodeBit(&m2); got != want {
				t.Fatalf("p0=%.2f bit %d: %d != %d", p0, i, got, want)
			}
		}
		h := -(p0*math.Log2(p0) + (1-p0)*math.Log2(1-p0))
		fmt.Printf("p0=%.2f: %d bits -> %d bytes (%.3f bit/bit, entropie %.3f)\n",
			p0, n, len(out), 8*float64(len(out))/float64(n), h)
	}
	// directe bits
	e := NewRangeEncoder()
	var want []int
	for i := 0; i < 500; i++ {
		b := rng.Intn(2)
		want = append(want, b)
		e.EncodeBitDirect(b)
	}
	d := NewRangeDecoder(e.Finish())
	for i, w := range want {
		if d.DecodeBitDirect() != w {
			t.Fatalf("direct bit %d", i)
		}
	}
}
