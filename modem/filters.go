// KOGGE Chat - chatmode voor de korte golf
// Copyright (c) 2026 Richard A. Hendriksen, PD3RAH
// Vrije software onder de MIT-licentie; zie het bestand LICENSE.

package modem

import (
	"math"
	"sort"
)

// Ontvangstfilters die vóór het decoderen op de hele periode werken.

// FilterStats meldt wat de filters gedaan hebben.
type FilterStats struct {
	BlankedPct float64   `json:"blankedPct"` // % weggedrukte samples (stoorpulsen)
	Notched    []float64 `json:"notched"`    // frequenties (Hz) van onderdrukte draaggolven
}

// Blank drukt stoorpulsen weg (statische ontladingen, schrikdraad, schakelpulsen).
// Drempel = k × robuuste ruisschatting (mediaan); pulsen worden met een marge op nul gezet.
func Blank(x []float64, k float64) float64 {
	n := len(x)
	if n < 1000 {
		return 0
	}
	// robuuste schaal uit een steekproef
	smp := make([]float64, 0, n/16+1)
	for i := 0; i < n; i += 16 {
		smp = append(smp, math.Abs(x[i]))
	}
	sort.Float64s(smp)
	sigma := smp[len(smp)/2] / 0.6745
	if sigma <= 0 {
		return 0
	}
	thr := k * sigma
	const guard = 12 // samples vóór en na (1 ms)
	mark := make([]bool, n)
	cnt := 0
	last := -1 << 30
	for i, v := range x {
		if v > thr || v < -thr {
			a := i - guard
			if a < last {
				a = last
			}
			if a < 0 {
				a = 0
			}
			b := i + guard + 1
			if b > n {
				b = n
			}
			for j := a; j < b; j++ {
				if !mark[j] {
					mark[j] = true
					cnt++
				}
			}
			last = b
		}
	}
	frac := float64(cnt) / float64(n)
	if cnt == 0 || frac > 0.30 { // geen pulsen, of geen pulsvormige storing: niets doen
		return 0
	}
	for i, m := range mark {
		if m {
			x[i] = 0
		}
	}
	return 100 * frac
}

// Notch zoekt smalle, constante draaggolven in het spectrum van de hele periode en verwijdert ze.
// Een draaggolf is een piek die ver boven zijn directe omgeving uitsteekt; KOGGE-signalen zelf
// worden herkend aan hun kamstructuur en niet geraakt.
func Notch(x []float64, fmin, fmax float64) []float64 {
	n := len(x)
	if n < 8192 {
		return nil // te kort; en bij 0 zou de zoeklus hieronder nooit stoppen
	}
	// lengte met alleen factoren 2, 3, 5 (anders is de FFT traag)
	m := n
	for !smooth235(m) {
		m--
	}
	if m < 8192 {
		return nil
	}
	f := NewFFT(m)
	in := make([]complex128, m)
	X := make([]complex128, m)
	for i := 0; i < m; i++ {
		in[i] = complex(x[i], 0)
	}
	f.Transform(X, in)
	df := float64(FS) / float64(m)
	b0, b1 := int(fmin/df), int(fmax/df)
	if b1 > m/2-200 {
		b1 = m/2 - 200
	}
	if b0 < 200 {
		b0 = 200
	}
	pw := make([]float64, m/2)
	for i := range pw {
		pw[i] = real(X[i])*real(X[i]) + imag(X[i])*imag(X[i])
	}
	const W, gap, ratio, halfw = 90, 4, 40.0, 3
	var lines []int
	weak := map[int]bool{}
	win := make([]float64, 0, 2*W)
	for i := b0; i < b1; i++ {
		if pw[i] < pw[i-1] || pw[i] < pw[i+1] {
			continue
		}
		win = win[:0]
		for j := i - W; j <= i+W; j++ {
			if j < i-gap || j > i+gap {
				win = append(win, pw[j])
			}
		}
		sort.Float64s(win)
		med := win[len(win)/2]
		if pw[i] > ratio*med {
			lines = append(lines, i)
		}
		if pw[i] > 10*med {
			weak[i] = true
		}
	}
	// Sterke KOGGE-signalen hebben zelf smalle lijnen: alle bursts van één toon zijn onderling
	// in fase (toonafstand = baudrate), dus elke toon geeft een piek. Die vormen een kam met
	// tussenruimte = baudrate; lijnen met minstens drie (ook zwakkere) kamgenoten zijn signaal, geen storing.
	isLine := weak
	var carriers []int
	for _, i := range lines {
		partners := 0
		for _, pr := range ChatProfiles {
			sp := pr.Baud() / df
			for n := 1; n < ChatM; n++ {
				for _, sg := range []float64{-1, 1} {
					c := i + int(math.Round(sg*float64(n)*sp))
					if isLine[c] || isLine[c-1] || isLine[c+1] || isLine[c-2] || isLine[c+2] {
						partners++
					}
				}
			}
		}
		if partners < 3 {
			carriers = append(carriers, i)
		}
	}
	lines = carriers
	if len(lines) == 0 || len(lines) > 40 {
		return nil
	}
	var freqs []float64
	for _, i := range lines {
		for j := i - halfw; j <= i+halfw; j++ {
			X[j] = 0
			X[m-j] = 0
		}
		freqs = append(freqs, math.Round(float64(i)*df*10)/10)
	}
	// inverse FFT via geconjugeerde
	for i := range X {
		X[i] = complex(real(X[i]), -imag(X[i]))
	}
	f.Transform(in, X)
	for i := 0; i < m; i++ {
		x[i] = real(in[i]) / float64(m)
	}
	return freqs
}

func smooth235(n int) bool {
	if n < 1 {
		return false // 0 is door alles deelbaar: de lus zou nooit stoppen
	}
	for _, p := range []int{2, 3, 5} {
		for n%p == 0 {
			n /= p
		}
	}
	return n == 1
}
