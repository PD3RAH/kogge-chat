// KOGGE Chat - chatmode voor de korte golf
// Copyright (c) 2026 Richard A. Hendriksen, PD3RAH
// Vrije software onder de MIT-licentie; zie het bestand LICENSE.

package modem

// Gedeelde bouwstenen voor KOGGE Chat: bemonsteringsfrequentie, CRC,
// vormgeving van de toonovergangen en het ontwerp van het ingangsfilter.

import (
	"math"
	"math/cmplx"
	"sync"
)

var mixPool = sync.Pool{New: func() any { b := make([]complex128, 0, 190000); return &b }}

// FS is de interne bemonsteringsfrequentie (12 kHz).
const FS = 12000

// CRCPoly: generatorpolynoom van de 16-bits CRC.
const CRCPoly = 0x8BB7

// TransFrac: deel van het symbool waarover de zender de frequentie-overgang afvlakt.
var TransFrac = 0.25

func crcN(bits []uint8, poly, w int) []uint8 { return crcInit(bits, poly, w, 0) }

// crcInit berekent een CRC met een instelbare beginstand van het register.
//
// Met beginstand nul is de CRC van een bericht van louter nullen ook nul. De
// nulcodewoord is bij elke lineaire code geldig, dus ruis die de decoder naar
// dat codewoord trekt zou dan een "geldige" kop opleveren: een spookstation
// met roepnaamhash 0. Met een beginstand van allemaal enen kan dat niet meer.
func crcInit(bits []uint8, poly, w, init int) []uint8 {
	mask := (1 << w) - 1
	reg := init & mask
	feed := func(b int) {
		top := (reg >> (w - 1)) & 1
		reg = ((reg << 1) & mask) | b
		if top == 1 {
			reg ^= poly & mask
		}
	}
	for _, b := range bits {
		feed(int(b))
	}
	for i := 0; i < w; i++ {
		feed(0)
	}
	out := make([]uint8, w)
	putBits(out, uint64(reg), w)
	return out
}

func rcStep(u float64) float64 {
	if u <= 0 {
		return 0
	}
	if u >= 1 {
		return 1
	}
	return u - math.Sin(2*math.Pi*u)/(2*math.Pi)
}

func bessI0(x float64) float64 {
	s, t := 1.0, 1.0
	for k := 1; k < 40; k++ {
		t *= (x / 2) / float64(k)
		s += t * t
	}
	return s
}

func designFIR(pass, stop float64) []float64 {
	const att = 70.0
	dw := (stop - pass) / FS
	n := int(math.Ceil((att-7.95)/(14.36*dw))) | 1
	beta := 0.1102 * (att - 8.7)
	fc := (pass + stop) / 2 / FS
	h := make([]float64, n)
	sum := 0.0
	for i := 0; i < n; i++ {
		m := float64(i - n/2)
		v := 2 * fc
		if m != 0 {
			v = math.Sin(2*math.Pi*fc*m) / (math.Pi * m)
		}
		r := 2*float64(i)/float64(n-1) - 1
		h[i] = v * bessI0(beta*math.Sqrt(1-r*r)) / bessI0(beta)
		sum += h[i]
	}
	for i := range h {
		h[i] /= sum
	}
	return h
}

func baseband(x []float64, s0, nOut, dec int, fc float64, firLP []float64) []complex128 {
	firN := len(firLP)
	out := make([]complex128, nOut)
	w := 2 * math.Pi * fc / FS
	half := firN / 2
	j0 := s0 - half
	j1 := s0 + (nOut-1)*dec + half
	mixp := mixPool.Get().(*[]complex128)
	if cap(*mixp) < j1-j0+1 {
		*mixp = make([]complex128, j1-j0+1)
	}
	mix := (*mixp)[:j1-j0+1]
	for i := range mix {
		mix[i] = 0
	}
	defer mixPool.Put(mixp)
	rot := complex(math.Cos(-w), math.Sin(-w))
	ph := complex(math.Cos(-w*float64(j0)), math.Sin(-w*float64(j0)))
	for j := j0; j <= j1; j++ {
		if j >= 0 && j < len(x) {
			mix[j-j0] = complex(x[j], 0) * ph
		}
		ph *= rot
		if (j-j0)&1023 == 0 {
			ph /= complex(cmplx.Abs(ph), 0)
		}
	}
	for k := 0; k < nOut; k++ {
		c := k * dec
		var re, im float64
		for i := 0; i < firN; i++ {
			v := mix[c+i]
			re += real(v) * firLP[i]
			im += imag(v) * firLP[i]
		}
		out[k] = complex(re, im)
	}
	return out
}

func logI0(x float64) float64 {
	if x < 3.75 {
		t := (x / 3.75) * (x / 3.75)
		v := 1 + t*(3.5156229+t*(3.0899424+t*(1.2067492+t*(0.2659732+t*(0.0360768+t*0.0045813)))))
		return math.Log(v)
	}
	t := 3.75 / x
	p := 0.39894228 + t*(0.01328592+t*(0.00225319+t*(-0.00157565+t*(0.00916281+t*(-0.02057706+t*(0.02635537+t*(-0.01647633+t*0.00392377)))))))
	return x - 0.5*math.Log(x) + math.Log(p)
}

func polarTransform(x []uint8) {
	n := len(x)
	for h := 1; h < n; h *= 2 {
		for i := 0; i < n; i += 2 * h {
			for j := i; j < i+h; j++ {
				x[j] ^= x[j+h]
			}
		}
	}
}
