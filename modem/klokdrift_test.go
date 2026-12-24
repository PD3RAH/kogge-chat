package modem

import (
	"math"
	"os"
	"testing"
)

// Klokafwijking over de langste burst (24 blokken). Meting voor de review
// van 24-12-2026 (Copilot: geen klokvolging binnen een burst). Draait alleen
// met KLOKDRIFT=1, want het kost een paar minuten.
func TestKlokdriftLangeBurst(t *testing.T) {
	if os.Getenv("KLOKDRIFT") == "" {
		t.Skip("alleen met KLOKDRIFT=1")
	}
	const nb = 24
	for _, prof := range ChatProfiles {
		for _, ppm := range []float64{0, 50, -50, 100, -100, 200, -200} {
			h := ChatHdr{Type: TypeData, From: CallHash16("PA3TEST"), To: CallHash16("PE1DEMO"),
				Sess: 1, NData: nb, Level: 0, RoundN: nb, Flags: FlagEnd}
			blokken := make([][]uint8, nb)
			for k := range blokken {
				blokken[k] = make([]uint8, ChatDataBits(0))
				for j := range blokken[k] {
					blokken[k][j] = uint8(((j*19 + j/5 + k*31) >> 2) & 1)
				}
			}
			sig := ModulateChat(prof, BuildBurst(h.Bits(), 0, blokken), 1000, 48000, 0.6)
			stap := 1 + ppm/1e6
			x := make([]float64, 96000+int(float64(len(sig))/stap))
			for i := 0; i < len(x)-96000; i++ {
				pos := float64(i) * stap
				j := int(pos)
				if j+1 >= len(sig) {
					break
				}
				x[48000+i] = sig[j] + (pos-float64(j))*(sig[j+1]-sig[j])
			}
			d := NewDecimator(4)
			rx := d.Process(x)
			goed := 0
			for _, c := range FindBursts(rx, prof, 250, 2500, 1.4, 8) {
				b := DecodeBurst(rx, prof, c)
				if b == nil {
					continue
				}
				n := 0
				for _, ok := range b.Got {
					if ok {
						n++
					}
				}
				if n > goed {
					goed = n
				}
			}
			dur := float64(len(sig)) / 48000
			t.Logf("%s %4.0f ppm: %2d/%d blokken (burst %.0f s, verschuiving %.1f ms)",
				prof.Name, ppm, goed, nb, dur, math.Abs(ppm)*dur/1000)
		}
	}
}
