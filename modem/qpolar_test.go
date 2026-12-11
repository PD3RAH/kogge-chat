// KOGGE Chat - chatmode voor de korte golf
// Copyright (c) 2026 Richard A. Hendriksen, PD3RAH
// Vrije software onder de MIT-licentie; zie het bestand LICENSE.

package modem

import (
	"fmt"
	"math"
	"math/rand"
	"os"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// fskProbs: M-FSK kansvectoren uit een AWGN-kanaal met willekeurige fase.
func fskProbs(syms []int, Q int, esn0db float64, rng *rand.Rand) [][]float64 {
	A := math.Sqrt(math.Pow(10, esn0db/10))
	out := make([][]float64, len(syms))
	for i, s := range syms {
		th := rng.Float64() * 2 * math.Pi
		p := make([]float64, Q)
		mx := math.Inf(-1)
		lg := make([]float64, Q)
		for k := 0; k < Q; k++ {
			re := rng.NormFloat64() * math.Sqrt(0.5)
			im := rng.NormFloat64() * math.Sqrt(0.5)
			if k == s {
				re += A * math.Cos(th)
				im += A * math.Sin(th)
			}
			lg[k] = logI0(2 * A * math.Hypot(re, im))
			mx = math.Max(mx, lg[k])
		}
		for k := 0; k < Q; k++ {
			p[k] = math.Exp(lg[k] - mx)
		}
		normN(p)
		out[i] = p
	}
	return out
}

func TestQPolarExact(t *testing.T) {
	rng := rand.New(rand.NewSource(1))
	for _, cfg := range []struct{ logN, gb, k int }{{9, 2, 256}, {8, 2, 128}, {8, 4, 112}, {10, 2, 512}} {
		c := NewQCode(cfg.logN, cfg.gb, cfg.k, nil)
		info := make([]uint8, c.K)
		for i := range info {
			info[i] = uint8(rng.Intn(2))
		}
		syms := c.Symbols(c.Encode(info))
		probs := make([][]float64, c.NG)
		for i, s := range syms {
			p := make([]float64, c.Q)
			p[s] = 1
			probs[i] = p
		}
		got := c.DecodeList(probs, 4, nil)[0]
		for i := range info {
			if got[i] != info[i] {
				t.Fatalf("logN=%d gb=%d: bit %d fout", cfg.logN, cfg.gb, i)
			}
		}
	}
}

// Ontwerp de betrouwbaarheidsvolgorde met genie-SC.
func TestQDesign(t *testing.T) {
	v := os.Getenv("QDESIGN")
	if v == "" {
		t.Skip()
	}
	var logN, gb, nf int
	var snr float64
	fmt.Sscanf(v, "%d,%d,%f,%d", &logN, &gb, &snr, &nf)
	if nf == 0 {
		nf = 4000
	}
	c := NewQCode(logN, gb, 1, nil)
	rng := rand.New(rand.NewSource(99))
	n := 1 << logN
	errs := make([]float64, n)
	for f := 0; f < nf; f++ {
		u := make([]uint8, n)
		for i := range u {
			u[i] = uint8(rng.Intn(2))
		}
		x := append([]uint8(nil), u...)
		polarTransform(x)
		probs := fskProbs(c.Symbols(x), c.Q, snr, rng)
		g := c.Genie(probs, u)
		for i := 0; i < n; i++ {
			errs[i] += g[i]
		}
	}
	idx := make([]int, n)
	for i := range idx {
		idx[i] = i
	}
	sort.Slice(idx, func(a, b int) bool { return errs[idx[a]] < errs[idx[b]] })
	var sb []string
	for _, i := range idx {
		sb = append(sb, strconv.Itoa(i))
	}
	name := fmt.Sprintf("/tmp/qrank_%d_%d.txt", logN, gb)
	os.WriteFile(name, []byte(strings.Join(sb, ", ")), 0o644)
	fmt.Printf("logN=%d gb=%d snr=%.1f -> %s\n", logN, gb, snr, name)
}

// FER vs Es/N0 voor een gegeven code.
func TestQFER(t *testing.T) {
	v := os.Getenv("QFER")
	if v == "" {
		t.Skip()
	}
	var logN, gb, k, L int
	fmt.Sscanf(v, "%d,%d,%d,%d", &logN, &gb, &k, &L)
	if L == 0 {
		L = 8
	}
	rank := loadRank(logN, gb)
	c := NewQCode(logN, gb, k, rank)
	n := 200
	line := fmt.Sprintf("N=%d GB=%d K=%d r=%.2f L=%d:", 1<<logN, gb, k, float64(k)/float64(int(1)<<logN), L)
	for _, es := range []float64{-2, -1, 0, 1, 2, 3, 4, 5, 6} {
		rng := rand.New(rand.NewSource(int64(es * 77)))
		ok := 0
		for i := 0; i < n; i++ {
			info := make([]uint8, c.K)
			for j := range info {
				info[j] = uint8(rng.Intn(2))
			}
			crc := crcN(info[:c.K-16], CRCPoly, 16)
			copy(info[c.K-16:], crc)
			probs := fskProbs(c.Symbols(c.Encode(info)), c.Q, es, rng)
			for _, cand := range c.DecodeList(probs, L, nil) {
				g := crcN(cand[:c.K-16], CRCPoly, 16)
				good := true
				for j := 0; j < 16; j++ {
					if g[j] != cand[c.K-16+j] {
						good = false
						break
					}
				}
				if good {
					same := true
					for j := range info {
						if cand[j] != info[j] {
							same = false
							break
						}
					}
					if same {
						ok++
					}
					break
				}
			}
		}
		line += fmt.Sprintf(" %+.0f:%3.0f%%", es, 100*float64(ok)/float64(n))
	}
	fmt.Println(line)
}

func loadRank(logN, gb int) []int {
	b, err := os.ReadFile(fmt.Sprintf("/tmp/qrank_%d_%d.txt", logN, gb))
	if err != nil {
		return nil
	}
	var r []int
	for _, s := range strings.Split(string(b), ",") {
		v, err := strconv.Atoi(strings.TrimSpace(s))
		if err == nil {
			r = append(r, v)
		}
	}
	return r
}
