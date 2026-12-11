// KOGGE Chat - chatmode voor de korte golf
// Copyright (c) 2026 Richard A. Hendriksen, PD3RAH
// Vrije software onder de MIT-licentie; zie het bestand LICENSE.

package main

// Maakt een WAV met een compleet KOGGE Chat-QSO, met de echte zendcode van
// het programma. Dient om de monitor te testen.

import (
	"fmt"
	"math"
	"math/rand"
	"os"

	"kogge/modem"
)

func callOf(l, a *modem.ChatLink) string {
	if l == a {
		return "PD3RAH"
	}
	return "PA3TEST"
}

func main() {
	prof := modem.ChatWide
	if n := os.Getenv("PROF"); n != "" {
		prof = modem.ChatProfileByName(n)
	}
	mk := func(call, grid string) *modem.ChatLink {
		c := modem.DefaultChatConfig()
		c.MyCall, c.MyGrid, c.Profile = call, grid, prof
		c.Tune()
		return modem.NewChatLink(c)
	}
	A, B := mk("PD3RAH", "JO22"), mk("PA3TEST", "JO21")
	rng := rand.New(rand.NewSource(5))

	var out []float64
	at := func(sec float64) int { return int(sec * modem.FS) }
	place := func(sig []float64, start float64) {
		need := at(start) + len(sig)
		for len(out) < need {
			out = append(out, 0)
		}
		for i, v := range sig {
			out[at(start)+i] += v
		}
	}
	deliver := func(syms []int, to *modem.ChatLink, when float64) {
		sig := modem.ModulateChat(prof, syms, 1500, modem.FS, 1)
		x := make([]float64, modem.FS/2+len(sig)+modem.FS/2)
		copy(x[modem.FS/2:], sig)
		for _, c := range modem.FindBursts(x, prof, 250, 2500-prof.Bandwidth(), 1.4, 3) {
			if b := modem.DecodeBurst(x, prof, c); b != nil {
				to.OnBurst(b, when)
				return
			}
		}
	}

	now, sent, photo := 0.0, false, false
	txEnd := map[*modem.ChatLink]float64{}
	A.Connect("PA3TEST", "JO21", now)
	A.Kick(now)
	for step := 0; step < 4000 && now < 150; step++ {
		now += 0.25
		// om beurten aan bod, anders komt de een nooit aan zenden toe
		pairs := []struct {
			f, t *modem.ChatLink
			freq float64
		}{{A, B, 1150}, {B, A, 1750}}
		if step%2 == 1 {
			pairs[0], pairs[1] = pairs[1], pairs[0]
		}
		for _, p := range pairs {
			// kanaal bezet zolang de ánder nog in de lucht is
			syms := p.f.Tick(now, now < txEnd[p.t])
			if syms == nil {
				continue
			}
			dur := float64(len(syms)) / prof.Baud()
			place(modem.ModulateChat(prof, syms, p.freq, modem.FS, 0.3), now)
			// de klok loopt mee met de uitzending, anders denkt het station dat
			// het al klaar is en gaat het meteen opnieuw zenden
			if os.Getenv("DBG") != "" {
				fmt.Printf("  t=%6.1f %s zendt %d sym (%.1f s) op %.0f Hz\n", now, callOf(p.f, A), len(syms), dur, p.freq)
			}
			now += dur
			deliver(syms, p.t, now)
			txEnd[p.f] = now
			break
		}
		if !sent && A.State() == modem.StConnected && !A.Sending() {
			A.SendText("Proef via de online SDR, komt dit leesbaar over? 73 de PD3RAH")
			A.Kick(now)
			sent = true
		}
		if sent && !photo && A.State() == modem.StConnected && !A.Sending() && now > 40 {
			A.SendText("Hier 20 watt in een delta loop, de antenne staat op het dak. Hoe is het weer bij jou?")
			A.Kick(now)
			photo = true
		}
	}
	snr := 0.0
	fmt.Sscanf(os.Getenv("SNR"), "%f", &snr)
	nf := 0.3 / math.Sqrt2 * math.Pow(10, -snr/20) * math.Sqrt((modem.FS/2.0)/2500.0)
	for i := range out {
		out[i] += rng.NormFloat64() * nf
	}
	if err := modem.WriteWav(os.Args[1], out, modem.FS); err != nil {
		panic(err)
	}
	fmt.Printf("%s: %.1f s, tekst=%v foto=%v\n", os.Args[1], float64(len(out))/modem.FS, sent, photo)
}
