package modem

import (
	"fmt"
	"math/rand"
	"testing"
)

// Werkt de poolcode bij lage codesnelheden? Zonder ruis moet elk codewoord
// er zonder kleerscheuren uitkomen.
func TestLageSnelheidZonderRuis(t *testing.T) {
	rng := rand.New(rand.NewSource(3))
	for _, k := range []int{64, 80, 96, 112, 128, 192} {
		c := NewQCode(9, 2, k, qRank512)
		info := make([]uint8, k)
		for i := range info {
			info[i] = uint8(rng.Intn(2))
		}
		syms := c.Symbols(c.Encode(info))
		// zekere kansen: het juiste symbool krijgt 1, de rest 0
		probs := make([][]float64, len(syms))
		for i, s := range syms {
			probs[i] = make([]float64, 4)
			for j := range probs[i] {
				probs[i][j] = 0.001
			}
			probs[i][s] = 0.997
		}
		lijst := c.DecodeList(probs, 8, nil)
		goed := 0
		for _, kand := range lijst {
			gelijk := true
			for i := range info {
				if kand[i] != info[i] {
					gelijk = false
					break
				}
			}
			if gelijk {
				goed++
			}
		}
		fmt.Printf("k=%3d (snelheid %.3f): %d kandidaten, juiste erbij: %v\n",
			k, float64(k)/512, len(lijst), goed > 0)
		if goed == 0 {
			t.Errorf("k=%d: zonder ruis komt het juiste codewoord er niet uit", k)
		}
	}
}
