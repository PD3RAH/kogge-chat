// KOGGE Chat - chatmode voor de korte golf
// Copyright (c) 2026 Richard A. Hendriksen, PD3RAH
// Vrije software onder de MIT-licentie; zie het bestand LICENSE.

package modem

import (
	"math"
	"math/rand"
	"testing"
)

// proefplaatje maakt een herkenbaar beeld: een verloop met een blokpatroon,
// zodat je aan het resultaat ziet of de boel op zijn plaats staat.
func proefplaatje(w, h int) []byte {
	rgb := make([]byte, w*h*3)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			i := (y*w + x) * 3
			rgb[i] = byte(255 * x / w)
			rgb[i+1] = byte(255 * y / h)
			rgb[i+2] = byte(((x/8 + y/8) % 2) * 255)
		}
	}
	return rgb
}

// Een foto moet zonder tegenstation de lucht in kunnen, en een meeluisteraar
// moet hem uit de bursts kunnen opbouwen. Dat is de hele reden dat deze
// modus bestaat: controleren wat er bij een ontvanger ver weg overkomt.
func TestUitzendingBereiktMeeluisteraar(t *testing.T) {
	prof := ChatWide
	cfg := DefaultChatConfig()
	cfg.MyCall, cfg.MyGrid, cfg.Profile = "PD3RAH", "JO22ns", prof
	cfg.Tune()
	l := NewChatLink(cfg)

	size := ImgSizes[1]
	comp := CompressImage(proefplaatje(size.W, size.H), size.W, size.H, size, 600)
	if err := l.StuurUitzending(PakFoto(comp, 1), "foto", 1, 2, -1, true, 0); err != nil {
		t.Fatalf("uitzending starten: %v", err)
	}
	l.Kick(0)

	mon := NewMonitor()
	var klaar *ChatMessage
	nu := 0.0
	for i := 0; i < 400 && (klaar == nil || l.State() != StIdle); i++ {
		syms := l.Tick(nu, false)
		if syms == nil {
			nu += 0.1
			continue
		}
		// door de lucht: moduleren, ruis erop, en de ontvanger zoekt zelf
		sig := ModulateChat(prof, syms, 1000, FS, 1)
		x := make([]float64, len(sig)+FS)
		copy(x[FS/4:], sig)
		rng := rand.New(rand.NewSource(int64(i)))
		sigma := math.Sqrt(0.5 / (math.Pow(10, 6.0/10) * 2500 / 6000))
		for j := range x {
			x[j] += rng.NormFloat64() * sigma
		}
		for _, c := range FindBursts(x, prof, 500, 2000, 1.4, 4) {
			if b := DecodeBurst(x, prof, c); b != nil {
				if r := mon.OnBurst(b, prof); r.Msg != nil && !r.Msg.Partial && klaar == nil {
					klaar = r.Msg
				}
				break
			}
		}
		nu += float64(len(syms))/prof.Baud() + cfg.TurnGap
	}
	if klaar == nil {
		t.Fatal("de meeluisteraar kreeg de foto niet compleet")
	}
	if klaar.Kind != MsgImage {
		t.Fatalf("soort %d, verwacht een foto", klaar.Kind)
	}
	if klaar.FromCall != "PD3RAH" {
		t.Errorf("afzender %q", klaar.FromCall)
	}
	if len(klaar.Image) != size.W*size.H*3 {
		t.Errorf("beeld %d bytes, verwacht %d", len(klaar.Image), size.W*size.H*3)
	}
	// het beeld hoort op de verzendkant te lijken
	orig := DecompressImage(comp, size)
	var som float64
	for i := range orig {
		d := float64(orig[i]) - float64(klaar.Image[i])
		som += d * d
	}
	rms := math.Sqrt(som / float64(len(orig)))
	if rms > 1 {
		t.Errorf("ontvangen beeld wijkt af van het verzonden beeld (rms %.1f)", rms)
	}
	if l.State() != StIdle {
		t.Errorf("na afloop staat de verbinding in stand %d, verwacht rust", l.State())
	}
}

// Wat de meeluisteraar in de eerste ronde mist, moet hij er in de tweede bij
// kunnen rapen. Daarom gaat elke ronde met hetzelfde rondenummer de lucht in.
func TestUitzendingHerhaaltMetZelfdeRondenummer(t *testing.T) {
	cfg := DefaultChatConfig()
	cfg.MyCall, cfg.Profile = "PD3RAH", ChatWide
	cfg.Tune()
	l := NewChatLink(cfg)
	if err := l.StuurUitzending(PakProef("proef"), "tekst", 0, 2, -1, true, 0); err != nil {
		t.Fatal(err)
	}
	l.Kick(0)
	nummers := map[int]int{}
	nu := 0.0
	for i := 0; i < 60 && l.State() == StUitzending; i++ {
		syms := l.Tick(nu, false)
		nu += 0.5
		if syms == nil {
			continue
		}
		sig := ModulateChat(ChatWide, syms, 1000, FS, 1)
		x := make([]float64, len(sig)+FS/2)
		copy(x[FS/8:], sig)
		for _, c := range FindBursts(x, ChatWide, 500, 2000, 1.4, 3) {
			if b := DecodeBurst(x, ChatWide, c); b != nil {
				h := ParseHdr(b.Hdr)
				if h.Type == TypeData {
					nummers[h.RoundID]++
				}
				break
			}
		}
	}
	if len(nummers) != 1 {
		t.Fatalf("verwacht één rondenummer, kreeg %v", nummers)
	}
	for id, n := range nummers {
		if n < 2 {
			t.Errorf("ronde %d ging maar %d keer de lucht in", id, n)
		}
	}
}

// Een testuitzending mag zijn eigen niveau kiezen: hoger niveau betekent
// meer bytes per pakketje en dus minder zendtijd. Dit kijkt of de zender dat
// ook echt doet en of een meeluisteraar het nog steeds opbouwt.
func TestUitzendingOpNiveau(t *testing.T) {
	prof := ChatWide
	size := ImgSizes[0]
	comp := CompressImage(proefplaatje(size.W, size.H), size.W, size.H, size, 400)

	blokken := map[int]int{}
	for _, niveau := range []int{0, 2} {
		cfg := DefaultChatConfig()
		cfg.MyCall, cfg.MyGrid, cfg.Profile = "PD3RAH", "JO22ns", prof
		cfg.Tune()
		l := NewChatLink(cfg)
		if err := l.StuurUitzending(PakFoto(comp, 0), "foto", 0, 1, niveau, true, 0); err != nil {
			t.Fatalf("niveau %d: %v", niveau, err)
		}
		l.Kick(0)
		mon := NewMonitor()
		var klaar *ChatMessage
		n, nu := 0, 0.0
		for i := 0; i < 400 && (klaar == nil || l.State() != StIdle); i++ {
			syms := l.Tick(nu, false)
			if syms == nil {
				nu += 0.1
				continue
			}
			sig := ModulateChat(prof, syms, 1000, FS, 1)
			x := make([]float64, len(sig)+FS)
			copy(x[FS/4:], sig)
			for _, c := range FindBursts(x, prof, 500, 2000, 1.4, 4) {
				if b := DecodeBurst(x, prof, c); b != nil {
					r := mon.OnBurst(b, prof)
					if r.OK && r.TypeName == "DATA" {
						if r.Hdr.Level != niveau {
							t.Fatalf("burst op niveau %d, verwacht %d", r.Hdr.Level, niveau)
						}
						n += r.BlocksOK
					}
					if r.Msg != nil && !r.Msg.Partial && klaar == nil {
						klaar = r.Msg
					}
					break
				}
			}
			nu += float64(len(syms))/prof.Baud() + cfg.TurnGap
		}
		if klaar == nil {
			t.Fatalf("niveau %d: de meeluisteraar kreeg de foto niet compleet", niveau)
		}
		blokken[niveau] = n
	}
	if blokken[2] >= blokken[0] {
		t.Errorf("niveau 2 kostte %d pakketjes, niveau 0 er %d: hoger niveau hoort korter te zijn",
			blokken[2], blokken[0])
	}
	t.Logf("niveau 0: %d pakketjes, niveau 2: %d pakketjes", blokken[0], blokken[2])
}
