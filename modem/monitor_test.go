// KOGGE Chat - chatmode voor de korte golf
// Copyright (c) 2026 Richard A. Hendriksen, PD3RAH
// Vrije software onder de MIT-licentie; zie het bestand LICENSE.

package modem

import (
	"fmt"
	"math"
	"math/rand"
	"os"
	"testing"
)

// TestMonitorOverhearing bootst na wat er gebeurt als je met KOGGE Chat zendt
// en via een online SDR meeluistert: twee stations voeren een gesprek, de
// monitor vangt alles passief op en moet dezelfde tekst en foto eruit halen.
func TestMonitorOverhearing(t *testing.T) {
	if os.Getenv("MON") == "" {
		t.Skip("zet MON=1 om deze test te draaien")
	}
	prof := ChatWide
	if os.Getenv("PROF") == "CHAT-N" {
		prof = ChatNarrow
	}
	snrDB := -6.0
	fmt.Sscanf(os.Getenv("SNR"), "%f", &snrDB)
	f0 := 1500.0

	rng := rand.New(rand.NewSource(7))
	cfgA := ChatConfig{MyCall: "PD3RAH", MyGrid: "JO22", Profile: prof}
	cfgB := ChatConfig{MyCall: "PA3TEST", MyGrid: "JO21", Profile: prof}
	cfgA.Tune()
	cfgB.Tune()
	A := NewChatLink(cfgA)
	B := NewChatLink(cfgB)
	mon := NewMonitor()

	tekst := "Hallo Frank, dit is een proef via de online SDR. Komt dit leesbaar over?"
	rgb := make([]byte, 240*180*3)
	for y := 0; y < 180; y++ {
		for x := 0; x < 240; x++ {
			i := (y*240 + x) * 3
			rgb[i], rgb[i+1], rgb[i+2] = byte(x), byte(y), byte((x+y)/2)
		}
	}
	foto := CompressImage(rgb, 240, 180, ImgSizes[0], 400)

	amp := 0.25

	var gotTexts []string
	var gotImgs int
	var bursts, hdrOK int

	// de lucht: alles wat A of B uitzendt wordt door de ander én door de
	// monitor ontvangen, met ruis erbij
	air := func(syms []int, now float64, to *ChatLink) {
		sig := ModulateChat(prof, syms, f0, FS, amp)
		pad := FS / 2
		x := make([]float64, pad+len(sig)+pad)
		// signaalvermogen amp^2/2; ruisvermogen in 2500 Hz schalen naar de volle band
		nf := amp / math.Sqrt2 * math.Pow(10, -snrDB/20) * math.Sqrt((FS/2.0)/2500.0)
		for i := range x {
			x[i] = rng.NormFloat64() * nf
		}
		for i, v := range sig {
			x[pad+i] += v
		}
		for _, c := range FindBursts(x, prof, 250, 2500, 1.4, 4) {
			b := DecodeBurst(x, prof, c)
			if b == nil {
				continue
			}
			bursts++
			if b.Hdr != nil {
				hdrOK++
			}
			// het tegenstation
			to.OnBurst(b, now)
			// en de meeluisteraar
			r := mon.OnBurst(b, prof)
			if r.Msg != nil {
				if r.Msg.Kind == MsgText {
					gotTexts = append(gotTexts, r.Msg.Text)
				} else if !r.Msg.Partial {
					gotImgs++
				}
			}
			break
		}
	}

	now := 0.0
	A.Connect("PA3TEST", "JO21", now)
	A.Kick(now)
	for step := 0; step < 600; step++ {
		now += 0.5
		for _, pair := range []struct {
			from, to *ChatLink
		}{{A, B}, {B, A}} {
			if syms := pair.from.Tick(now, false); len(syms) > 0 {
				air(syms, now, pair.to)
			}
		}
		if A.State() == StConnected && len(gotTexts) == 0 && !A.Sending() {
			A.SendText(tekst)
			A.Kick(now)
		}
		if len(gotTexts) > 0 && gotImgs == 0 && A.State() == StConnected && !A.Sending() {
			A.SendImageData(foto, 0)
			A.Kick(now)
		}
		if gotImgs > 0 {
			break
		}
	}

	fmt.Printf("%s bij %.0f dB: %d bursts, %d koppen goed\n", prof.Name, snrDB, bursts, hdrOK)
	fmt.Printf("roepnamen opgevangen: ")
	for _, c := range mon.Calls() {
		fmt.Printf("%s ", c)
	}
	fmt.Println()
	if len(gotTexts) == 0 {
		t.Fatal("monitor heeft geen tekst kunnen samenstellen")
	}
	fmt.Printf("meegelezen tekst: %q\n", gotTexts[0])
	if gotTexts[0] != tekst {
		t.Fatalf("tekst wijkt af:\n  wil: %q\n  kreeg: %q", tekst, gotTexts[0])
	}
	if gotImgs == 0 {
		t.Fatal("monitor heeft de foto niet compleet gekregen")
	}
	fmt.Printf("foto compleet meegelezen (%d byte over de lucht)\n", len(foto))
	if !mon.Known(CallHash16("PD3RAH")) || !mon.Known(CallHash16("PA3TEST")) {
		t.Fatal("roepnamen niet herkend uit het identificatieblok")
	}
}
