// KOGGE Chat - chatmode voor de korte golf
// Copyright (c) 2026 Richard A. Hendriksen, PD3RAH
// Vrije software onder de MIT-licentie; zie het bestand LICENSE.

package modem

import (
	"math"
	"math/cmplx"
	"math/rand"
	"testing"
)

func TestFFT(t *testing.T) {
	for _, n := range []int{8, 12, 3000, 4320, 4096, 30} {
		f := NewFFT(n)
		in := make([]complex128, n)
		for i := range in {
			in[i] = complex(rand.NormFloat64(), rand.NormFloat64())
		}
		out := make([]complex128, n)
		f.Transform(out, in)
		for _, k := range []int{0, 1, n / 3, n - 1} {
			var s complex128
			for j := 0; j < n; j++ {
				a := -2 * math.Pi * float64(j*k) / float64(n)
				s += in[j] * complex(math.Cos(a), math.Sin(a))
			}
			if cmplx.Abs(s-out[k]) > 1e-6*float64(n) {
				t.Fatalf("n=%d k=%d: %v vs %v", n, k, s, out[k])
			}
		}
	}
}
