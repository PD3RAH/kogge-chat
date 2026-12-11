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
	"time"
)

func makeBurst(p ChatProfile, h ChatHdr, level int, nblk int, rng *rand.Rand) ([]int, [][]uint8) {
	var blocks [][]uint8
	for i := 0; i < nblk; i++ {
		b := make([]uint8, ChatDataBits(level))
		for j := range b {
			b[j] = uint8(rng.Intn(2))
		}
		blocks = append(blocks, b)
	}
	h.NData, h.Level = nblk, level
	return BuildBurst(h.Bits(), level, blocks), blocks
}

func TestChatLoopback(t *testing.T) {
	rng := rand.New(rand.NewSource(7))
	for _, p := range ChatProfiles {
		h := ChatHdr{Type: TypeData, From: 12345, To: 54321, Seq: 3, AckMap: 0xBEEF, SNR: -7, Flags: FlagEnd}
		syms, blocks := makeBurst(p, h, 2, 3, rng)
		sig := ModulateChat(p, syms, 900, FS, 0.7)
		x := make([]float64, len(sig)+2*FS)
		copy(x[FS:], sig)
		cands := FindBursts(x, p, 400, 2400, 1.6, 4)
		if len(cands) == 0 {
			t.Fatalf("%s: geen preamble gevonden", p.Name)
		}
		var b *ChatBurst
		for _, c := range cands {
			if b = DecodeBurst(x, p, c); b != nil {
				break
			}
		}
		if b == nil {
			t.Fatalf("%s: kop niet gedecodeerd (%d kandidaten)", p.Name, len(cands))
		}
		g := ParseHdr(b.Hdr)
		if g.Type != h.Type || g.From != h.From || g.To != h.To || g.Seq != h.Seq || g.AckMap != h.AckMap || g.SNR != h.SNR || g.Flags != h.Flags {
			t.Fatalf("%s: kop fout %+v", p.Name, g)
		}
		for i, blk := range blocks {
			if !b.Got[i] {
				t.Fatalf("%s: blok %d niet ontvangen", p.Name, i)
			}
			for j := range blk {
				if b.Blocks[i][j] != blk[j] {
					t.Fatalf("%s: blok %d bit %d fout", p.Name, i, j)
				}
			}
		}
		fmt.Printf("%s: %d symbolen, %.2f s, burst met 3 blokken ok (SNR-schatting %.0f dB)\n",
			p.Name, len(syms), float64(len(syms))/p.Baud(), b.SNR)
	}
}

// Prestaties vs SNR: detectiekans, kopkans, blokkans, rekentijd.
func TestChatSNR(t *testing.T) {
	if os.Getenv("CHATSNR") == "" {
		t.Skip()
	}
	p := ChatProfileByName(os.Getenv("PROF"))
	level, n, nc := 2, 60, 6
	thr := 1.5
	fmt.Sscan(os.Getenv("LEVEL"), &level)
	fmt.Sscan(os.Getenv("N"), &n)
	fmt.Sscan(os.Getenv("NC"), &nc)
	fmt.Sscan(os.Getenv("THR"), &thr)
	bps := float64(ChatDataBits(level)) * p.Baud() / float64(chatDataSyms())
	fmt.Printf("%s niveau %d (%d bit/blok, %.0f bit/s bruto, drempel %.2f):\n", p.Name, level, ChatDataBits(level), bps, thr)
	for _, snr := range []float64{-18, -16, -14, -13, -12, -11, -10, -8, -6, -4} {
		rng := rand.New(rand.NewSource(int64(snr * 31)))
		det, hdr, blkOK, blkTot := 0, 0, 0, 0
		var elapsed time.Duration
		for i := 0; i < n; i++ {
			// Seq moet binnen het bevestigingsvenster vallen; daarbuiten wijst de
			// ontvanger de burst terecht af en meet je je eigen testfout.
			h := ChatHdr{Type: TypeData, From: uint32(rng.Intn(1 << 16)), To: 7, Seq: i % AckWindow}
			syms, blocks := makeBurst(p, h, level, 4, rng)
			f0 := 700 + rng.Float64()*600
			sig := ModulateChat(p, syms, f0, FS, 1)
			x := make([]float64, len(sig)+int(1.5*FS))
			st := int(0.3*FS) + rng.Intn(FS/2)
			copy(x[st:], sig)
			sigma := math.Sqrt(0.5 / (math.Pow(10, snr/10) * 2500 / 6000))
			for j := range x {
				x[j] += rng.NormFloat64() * sigma
			}
			t0 := time.Now()
			cands := FindBursts(x, p, 400, 2400, thr, nc)
			for _, c := range cands {
				if math.Abs(float64(c.Start-st)) < float64(p.NSPS) && math.Abs(c.Freq-f0) < 2*p.Baud() {
					det++
					break
				}
			}
			for _, c := range cands {
				b := DecodeBurst(x, p, c)
				if b == nil {
					continue
				}
				g := ParseHdr(b.Hdr)
				if g.From != h.From || g.Seq != h.Seq {
					continue
				}
				hdr++
				for i := range blocks {
					blkTot++
					if i < len(b.Got) && b.Got[i] {
						blkOK++
					}
				}
				break
			}
			elapsed += time.Since(t0)
		}
		fmt.Printf("  %+5.1f dB: preamble %3.0f%%  kop %3.0f%%  blokken %3.0f%%  (%.0f ms per burst)\n", snr,
			100*float64(det)/float64(n), 100*float64(hdr)/float64(n),
			100*float64(blkOK)/math.Max(1, float64(blkTot)), float64(elapsed.Milliseconds())/float64(n))
	}
}
