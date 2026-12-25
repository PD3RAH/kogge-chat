// KOGGE Chat - chatmode voor de korte golf
// Copyright (c) 2026 Richard A. Hendriksen, PD3RAH
// Vrije software onder de MIT-licentie; zie het bestand LICENSE.

package modem

import (
	"math"
	"sync"
)

// FFT is een mixed-radix FFT (factoren 4,2,3,5 en algemeen) met vooraf berekende wortels.
type FFT struct {
	n       int
	tw      []complex128
	factors []int
	roots   map[int][]complex128 // p -> e^{-2πi k/p}
}

func NewFFT(n int) *FFT {
	f := &FFT{n: n, tw: make([]complex128, n), roots: map[int][]complex128{}}
	for k := 0; k < n; k++ {
		a := -2 * math.Pi * float64(k) / float64(n)
		f.tw[k] = complex(math.Cos(a), math.Sin(a))
	}
	m := n
	for _, p := range []int{4, 2, 3, 5} {
		for m%p == 0 {
			f.factors = append(f.factors, p)
			m /= p
		}
	}
	for p := 7; m > 1; p += 2 {
		for m%p == 0 {
			f.factors = append(f.factors, p)
			m /= p
		}
	}
	for _, p := range f.factors {
		if _, ok := f.roots[p]; !ok {
			r := make([]complex128, p)
			for k := 0; k < p; k++ {
				a := -2 * math.Pi * float64(k) / float64(p)
				r[k] = complex(math.Cos(a), math.Sin(a))
			}
			f.roots[p] = r
		}
	}
	return f
}

// fftPlannen bewaart per lengte één plan. Een plan is na NewFFT alleen nog
// leesbaar (Transform schrijft niets in f), dus meerdere goroutines - chat,
// monitor, kanaalgevoel - mogen hetzelfde plan tegelijk gebruiken. Dat scheelt
// bij elke zoekslag het opnieuw uitrekenen van n wortels.
var fftPlannen sync.Map // int -> *FFT

// FFTPlan geeft een gedeeld, alleen-lezen FFT-plan voor lengte n.
func FFTPlan(n int) *FFT {
	if f, ok := fftPlannen.Load(n); ok {
		return f.(*FFT)
	}
	f, _ := fftPlannen.LoadOrStore(n, NewFFT(n))
	return f.(*FFT)
}

// Transform berekent out = DFT(in). out en in mogen niet overlappen.
func (f *FFT) Transform(out, in []complex128) {
	f.rec(out, in, 0, f.n, 1, 0)
}

func (f *FFT) rec(out, in []complex128, off, n, stride, fi int) {
	if n == 1 {
		out[0] = in[off]
		return
	}
	p := f.factors[fi]
	m := n / p
	for q := 0; q < p; q++ {
		f.rec(out[q*m:(q+1)*m], in, off+q*stride, m, stride*p, fi+1)
	}
	tw := f.tw
	switch p {
	case 2:
		for k := 0; k < m; k++ {
			a := out[k]
			b := out[m+k] * tw[k*stride]
			out[k], out[m+k] = a+b, a-b
		}
	case 4:
		for k := 0; k < m; k++ {
			a0 := out[k]
			a1 := out[m+k] * tw[k*stride]
			a2 := out[2*m+k] * tw[2*k*stride]
			a3 := out[3*m+k] * tw[3*k*stride]
			t0, t1 := a0+a2, a0-a2
			t2, t3 := a1+a3, a1-a3
			t3 = complex(imag(t3), -real(t3)) // * -i
			out[k], out[m+k], out[2*m+k], out[3*m+k] = t0+t2, t1+t3, t0-t2, t1-t3
		}
	default:
		r := f.roots[p]
		var tbuf [8]complex128
		var ts []complex128
		if p > 8 {
			ts = make([]complex128, p)
		} else {
			ts = tbuf[:p]
		}
		for k := 0; k < m; k++ {
			for q := 0; q < p; q++ {
				ts[q] = out[q*m+k] * tw[q*k*stride]
			}
			for rr := 0; rr < p; rr++ {
				var s complex128
				idx := 0
				for q := 0; q < p; q++ {
					s += ts[q] * r[idx]
					idx += rr
					if idx >= p {
						idx -= p
					}
				}
				out[k+rr*m] = s
			}
		}
	}
}
