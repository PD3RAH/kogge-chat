// KOGGE Chat - chatmode voor de korte golf
// Copyright (c) 2026 Richard A. Hendriksen, PD3RAH
// Vrije software onder de MIT-licentie; zie het bestand LICENSE.

package modem

import (
	"math/rand"
	"testing"
)

// TestSpookkoppen meet hoeveel willekeurige bitpatronen die door de CRC van
// het kopblok komen de aannemelijkheidstoets nog passeren. Dat is precies het
// soort kop dat als spookstation in de monitor verschijnt: de lijstdecoder
// probeert er acht per burst, en een monitor die een hele band afzoekt
// verwerpt er duizenden per kwartier, dus een paar procent is te veel.
func TestSpookkoppen(t *testing.T) {
	rng := rand.New(rand.NewSource(1))
	const n = 500000

	door := 0
	for i := 0; i < n; i++ {
		b := make([]uint8, ChatHdrBits)
		for j := range b {
			b[j] = uint8(rng.Intn(2))
		}
		if h := ParseHdr(b); hdrPlausible(h, b) {
			door++
		}
	}
	deel := 100 * float64(door) / n
	t.Logf("lang kopblok: %d van %d (%.4f%%)", door, n, deel)
	if deel > 0.01 {
		t.Errorf("te veel spookkoppen in het lange kopblok: %.4f%%", deel)
	}

	door = 0
	for i := 0; i < n; i++ {
		b := make([]uint8, ChatKortBits)
		for j := range b {
			b[j] = uint8(rng.Intn(2))
		}
		h := ParseKortHdr(b)
		if KortKan(h.Type) && hdrPlausible(h, b) {
			door++
		}
	}
	deel = 100 * float64(door) / n
	t.Logf("kort kopblok: %d van %d (%.4f%%)", door, n, deel)
	if deel > 2 {
		t.Errorf("te veel spookkoppen in het korte kopblok: %.4f%%", deel)
	}
}
