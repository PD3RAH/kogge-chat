// KOGGE Chat - chatmode voor de korte golf
// Copyright (c) 2026 Richard A. Hendriksen, PD3RAH
// Vrije software onder de MIT-licentie; zie het bestand LICENSE.

package modem

import (
	"math"
	"math/rand"
	"testing"
)

// ruisErbij legt witte ruis over het signaal, zo sterk dat de verhouding
// uitkomt op het gevraagde aantal dB ten opzichte van 2500 Hz ruisbandbreedte
// - de maat die WSJT-X ook gebruikt. De ruis beslaat de halve
// bemonsteringsfrequentie, dus het deel dat in 2500 Hz valt is 2500/(FS/2).
func ruisErbij(sig []float64, snrDB float64, rng *rand.Rand) []float64 {
	var som float64
	for _, v := range sig {
		som += v * v
	}
	ps := som / float64(len(sig))
	pn := ps / math.Pow(10, snrDB/10) * (float64(FS) / 2) / 2500
	sigma := math.Sqrt(pn)

	uit := make([]float64, len(sig)+2*FS)
	for i := range uit {
		uit[i] = rng.NormFloat64() * sigma
	}
	for i, v := range sig {
		uit[FS+i] += v
	}
	return uit
}

// TestGevoeligheid meet bij welke signaal-ruisverhouding een bericht van één
// datablok nog heelhuids aankomt. Draait alleen op verzoek:
//
//	go test ./modem/ -run TestGevoeligheid -v -timeout 3600s
func TestGevoeligheid(t *testing.T) {
	if testing.Short() {
		t.Skip("duurt minuten")
	}
	const pogingen = 40
	rng := rand.New(rand.NewSource(20261130))

	for _, p := range ChatProfiles {
		var vijftig, negentig float64 = math.NaN(), math.NaN()
		for snr := -4.0; snr >= -26.0; snr-- {
			goed := 0
			for i := 0; i < pogingen; i++ {
				h := ChatHdr{Type: TypeData, From: 0x2A17, To: 0x51C3, Seq: 0,
					RoundN: 1, RoundID: 1, NData: 1, Level: 0, SNR: -10, Flags: FlagEnd}
				blok := make([]uint8, ChatDataBits(0))
				for j := range blok {
					blok[j] = uint8(rng.Intn(2))
				}
				syms := BuildBurst(h.Bits(), 0, [][]byte{blok})
				sig := ModulateChat(p, syms, 1000, FS, 0.7)
				x := ruisErbij(sig, snr, rng)

				var b *ChatBurst
				for _, c := range FindBursts(x, p, 400, 2400, 1.6, 6) {
					if b = DecodeBurst(x, p, c); b != nil {
						break
					}
				}
				if b != nil && len(b.Got) > 0 && b.Got[0] {
					goed++
				}
			}
			deel := float64(goed) / pogingen
			t.Logf("%s  %5.1f dB  %3.0f%%", p.Name, snr, 100*deel)
			if deel >= 0.9 {
				negentig = snr
			}
			if deel >= 0.5 {
				vijftig = snr
			} else if !math.IsNaN(vijftig) {
				break // voorbij de klif, verder meten heeft geen zin
			}
		}
		t.Logf("%s: 90%% tot %.0f dB, 50%% tot %.0f dB", p.Name, negentig, vijftig)
	}
}
