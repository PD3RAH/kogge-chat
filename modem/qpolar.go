// KOGGE Chat - chatmode voor de korte golf
// Copyright (c) 2026 Richard A. Hendriksen, PD3RAH
// Vrije software onder de MIT-licentie; zie het bestand LICENSE.

package modem

import (
	"math"
	"sort"
)

// Generieke polar-codec met symboolniveau-lijstdecodering (CA-SCL).
//
// Net als bij de KOGGE-berichtmodi worden de onderste polarisatietrappen binnen één
// FSK-symbool afgehandeld en de bovenste als XOR-convolutie op kansvectoren van Q = 2^GB
// waarden (via Walsh-Hadamard). Zo vervalt het BICM-verlies van bitgewijs decoderen.
// Anders dan de vaste codec van de berichtmodi (N=256, 16-FSK) is deze parametrisch:
// elke N = 2^LogN, groepsgrootte GB ∈ {1,2,4} en elke K. Gebruikt door KOGGE-CHAT.

// QCode beschrijft één polar-blokformaat.
type QCode struct {
	LogN    int // N = 1<<LogN codebits
	GB      int // codebits per groep = bits per symbool
	Q       int // 1<<GB
	NG      int // aantal groepen (= aantal symbolen) = N/GB
	Depth   int // log2(NG)
	K       int // informatiebits (inclusief CRC)
	Info    []int
	IsInfo  []bool
	Allowed []bool
}

// NewQCode bouwt een codeformaat. rank = betrouwbaarheidsvolgorde (beste eerst);
// nil betekent natuurlijke volgorde (alleen bruikbaar om de rangorde zelf te ontwerpen).
func NewQCode(logN, gb, k int, rank []int) *QCode {
	if gb != 1 && gb != 2 && gb != 4 {
		panic("GB moet 1, 2 of 4 zijn")
	}
	n := 1 << logN
	c := &QCode{LogN: logN, GB: gb, Q: 1 << gb, NG: n / gb, K: k}
	for 1<<c.Depth < c.NG {
		c.Depth++
	}
	if 1<<c.Depth != c.NG {
		panic("NG moet een macht van 2 zijn")
	}
	c.Allowed = make([]bool, n)
	c.IsInfo = make([]bool, n)
	for i := range c.Allowed {
		c.Allowed[i] = true
	}
	if rank == nil {
		rank = make([]int, n)
		for i := range rank {
			rank[i] = n - 1 - i
		}
	}
	for _, j := range rank {
		if j < 0 || j >= n || !c.Allowed[j] || c.IsInfo[j] {
			continue
		}
		c.IsInfo[j] = true
		c.Info = append(c.Info, j)
		if len(c.Info) == k {
			break
		}
	}
	sort.Ints(c.Info)
	return c
}

// Encode: K infobits -> N codebits.
func (c *QCode) Encode(info []uint8) []uint8 {
	u := make([]uint8, 1<<c.LogN)
	for i, p := range c.Info {
		u[p] = info[i]
	}
	polarTransform(u)
	return u
}

// Symbols: codewoord -> symboolwaarden (0..Q-1), één per groep.
func (c *QCode) Symbols(x []uint8) []int {
	out := make([]int, c.NG)
	for g := 0; g < c.NG; g++ {
		v := 0
		for b := 0; b < c.GB; b++ {
			v |= int(x[c.GB*g+b]) << b
		}
		out[g] = v
	}
	return out
}

// ---------------------------------------------------------------- hulpfuncties

func fwhtN(a []float64) {
	n := len(a)
	for h := 1; h < n; h *= 2 {
		for i := 0; i < n; i += 2 * h {
			for j := i; j < i+h; j++ {
				x, y := a[j], a[j+h]
				a[j], a[j+h] = x+y, x-y
			}
		}
	}
}

func normN(a []float64) {
	s := 0.0
	for _, v := range a {
		s += v
	}
	if s <= 0 || math.IsNaN(s) || math.IsInf(s, 0) {
		for i := range a {
			a[i] = 1 / float64(len(a))
		}
		return
	}
	for i := range a {
		a[i] /= s
	}
}

// xorConvN: dst(v) = Σ_w a(v^w)·b(w), genormaliseerd. ta/tb zijn werkbuffers.
func xorConvN(dst, a, b, ta, tb []float64) {
	copy(ta, a)
	copy(tb, b)
	fwhtN(ta)
	fwhtN(tb)
	for i := range dst {
		dst[i] = ta[i] * tb[i]
	}
	fwhtN(dst)
	for i := range dst {
		if dst[i] < 0 {
			dst[i] = 0
		}
	}
	normN(dst)
}

// gTab[gb][u] = u·F^⊗gb binnen één groep van gb bits.
var gTab [5][]int

func init() {
	for gb := 1; gb <= 4; gb++ {
		t := make([]int, 1<<gb)
		for u := range t {
			y := u
			for h := 1; h < gb; h *= 2 {
				mask := 0
				for i := 0; i < gb; i++ {
					if i&h == 0 {
						mask |= 1 << i
					}
				}
				y ^= (y >> h) & mask
			}
			t[u] = y
		}
		gTab[gb] = t
	}
}

// ---------------------------------------------------------------- SCL-decoder

type qnPath struct {
	alpha []float64
	beta  []uint8
	betaL []uint8
	u     []uint8
	pm    float64
	mark  bool
}

type qnCand struct {
	p   *qnPath
	bit uint8
	pm  float64
}

type qnDecoder struct {
	c                 *QCode
	L                 int
	aoff, boff        []int
	alphaLen, betaLen int
	paths, spare      []*qnPath
	free              []*qnPath
	cands             []qnCand
	known             []int8
	genie             []uint8
	gOut              []float64
	ta, tb            []float64
}

func (c *QCode) newDecoder(L int) *qnDecoder {
	d := &qnDecoder{c: c, L: L, ta: make([]float64, c.Q), tb: make([]float64, c.Q)}
	d.aoff = make([]int, c.Depth+1)
	d.boff = make([]int, c.Depth+1)
	ao, bo := 0, 0
	for k := 0; k <= c.Depth; k++ {
		d.aoff[k], d.boff[k] = ao, bo
		ao += (c.NG >> k) * c.Q
		bo += (c.NG >> k) * c.GB
	}
	d.alphaLen, d.betaLen = ao, bo
	d.known = make([]int8, 1<<c.LogN)
	d.cands = make([]qnCand, 0, 2*L)
	return d
}

func (d *qnDecoder) getPath() *qnPath {
	if n := len(d.free); n > 0 {
		p := d.free[n-1]
		d.free = d.free[:n-1]
		p.pm, p.mark = 0, false
		return p
	}
	return &qnPath{
		alpha: make([]float64, d.alphaLen),
		beta:  make([]uint8, d.betaLen),
		betaL: make([]uint8, d.betaLen),
		u:     make([]uint8, 1<<d.c.LogN),
	}
}

func (d *qnDecoder) putPath(p *qnPath) { d.free = append(d.free, p) }

func (d *qnDecoder) clone(p *qnPath) *qnPath {
	q := d.getPath()
	q.pm, q.mark = p.pm, false
	copy(q.alpha, p.alpha)
	copy(q.beta, p.beta)
	copy(q.betaL, p.betaL)
	copy(q.u, p.u)
	return q
}

// node verwerkt de deelboom op diepte dep; gAbs = absolute groepsindex van het eerste blad.
// Elke laag gebruikt zijn buffer vanaf index 0: bij diepte-eerst doorlopen is er per laag
// altijd maar één deelboom tegelijk actief.
func (d *qnDecoder) node(dep, gAbs int) {
	c := d.c
	n := c.NG >> dep
	if n == 1 {
		d.leaf(dep, gAbs)
		return
	}
	h := n / 2
	Q, GB := c.Q, c.GB
	ao, aoc := d.aoff[dep], d.aoff[dep+1]
	bo, boc := d.boff[dep], d.boff[dep+1]
	for _, p := range d.paths {
		for i := 0; i < h; i++ {
			a := p.alpha[ao+i*Q : ao+i*Q+Q]
			b := p.alpha[ao+(i+h)*Q : ao+(i+h)*Q+Q]
			xorConvN(p.alpha[aoc+i*Q:aoc+i*Q+Q], a, b, d.ta, d.tb)
		}
	}
	d.node(dep+1, gAbs)
	for _, p := range d.paths {
		for i := 0; i < h; i++ {
			bl := 0
			for b := 0; b < GB; b++ {
				v := p.beta[boc+i*GB+b]
				bl |= int(v) << b
				p.betaL[bo+i*GB+b] = v
			}
			a := p.alpha[ao+i*Q : ao+i*Q+Q]
			b2 := p.alpha[ao+(i+h)*Q : ao+(i+h)*Q+Q]
			dst := p.alpha[aoc+i*Q : aoc+i*Q+Q]
			for w := 0; w < Q; w++ {
				dst[w] = a[w^bl] * b2[w]
			}
			normN(dst)
		}
	}
	d.node(dep+1, gAbs+h)
	for _, p := range d.paths {
		for i := 0; i < h; i++ {
			for b := 0; b < GB; b++ {
				l := p.betaL[bo+i*GB+b]
				r := p.beta[boc+i*GB+b]
				p.beta[bo+i*GB+b] = l ^ r
				p.beta[bo+(i+h)*GB+b] = r
			}
		}
	}
}

// leaf decodeert de GB bits van één groep (één FSK-symbool).
func (d *qnDecoder) leaf(dep, gAbs int) {
	c := d.c
	ao := d.aoff[dep]
	bo := d.boff[dep]
	base := gAbs * c.GB
	tab := gTab[c.GB]
	for t := 0; t < c.GB; t++ {
		i := base + t
		cond := func(p *qnPath, bit int) float64 {
			pv := p.alpha[ao : ao+c.Q]
			fixed := 0
			for k := 0; k < t; k++ {
				fixed |= int(p.u[base+k]) << k
			}
			fixed |= bit << t
			s := 0.0
			for r := 0; r < 1<<(c.GB-1-t); r++ {
				s += pv[tab[fixed|r<<(t+1)]]
			}
			return s
		}
		if d.genie != nil {
			p := d.paths[0]
			p0, p1 := cond(p, 0), cond(p, 1)
			tot := p0 + p1
			if tot <= 0 {
				p0, p1, tot = .5, .5, 1
			}
			if d.genie[i] == 0 {
				d.gOut[i] = p1 / tot
			} else {
				d.gOut[i] = p0 / tot
			}
			p.u[i] = d.genie[i]
			continue
		}
		if k := d.known[i]; k >= 0 {
			for _, p := range d.paths {
				p0, p1 := cond(p, 0), cond(p, 1)
				pr := p0
				if k == 1 {
					pr = p1
				}
				p.pm += -math.Log(math.Max(pr/(p0+p1+1e-300), 1e-300))
				p.u[i] = uint8(k)
			}
			continue
		}
		cs := d.cands[:0]
		for _, p := range d.paths {
			p0, p1 := cond(p, 0), cond(p, 1)
			tot := p0 + p1 + 1e-300
			cs = append(cs,
				qnCand{p, 0, p.pm - math.Log(math.Max(p0/tot, 1e-300))},
				qnCand{p, 1, p.pm - math.Log(math.Max(p1/tot, 1e-300))})
		}
		for a := 1; a < len(cs); a++ {
			v := cs[a]
			b := a - 1
			for b >= 0 && cs[b].pm > v.pm {
				cs[b+1] = cs[b]
				b--
			}
			cs[b+1] = v
		}
		d.cands = cs
		if len(cs) > d.L {
			cs = cs[:d.L]
		}
		old := d.paths
		np := d.spare[:0]
		for _, cd := range cs {
			q := cd.p
			if q.mark {
				q = d.clone(cd.p)
			}
			cd.p.mark = true
			q.pm = cd.pm
			q.u[i] = cd.bit
			np = append(np, q)
		}
		for _, p := range old {
			if !p.mark {
				d.putPath(p)
			}
		}
		for _, p := range np {
			p.mark = false
		}
		d.spare = old
		d.paths = np
	}
	for _, p := range d.paths {
		uu := 0
		for k := 0; k < c.GB; k++ {
			uu |= int(p.u[base+k]) << k
		}
		y := tab[uu]
		for k := 0; k < c.GB; k++ {
			p.beta[bo+k] = uint8(y >> k & 1)
		}
	}
}

// DecodeList: symboolkansen (NG vectoren van Q) -> lijst infowoorden, beste eerst.
// known: per infobit -1 (onbekend) of 0/1 (a-priori bekend); nil = alles onbekend.
func (c *QCode) DecodeList(probs [][]float64, L int, known []int8) [][]uint8 {
	d := c.newDecoder(L)
	for i := range d.known {
		d.known[i] = 0
	}
	for j, p := range c.Info {
		d.known[p] = -1
		if known != nil && known[j] >= 0 {
			d.known[p] = known[j]
		}
	}
	root := d.getPath()
	for g := 0; g < c.NG; g++ {
		copy(root.alpha[g*c.Q:(g+1)*c.Q], probs[g])
	}
	d.paths = []*qnPath{root}
	d.node(0, 0)
	sort.Slice(d.paths, func(a, b int) bool { return d.paths[a].pm < d.paths[b].pm })
	out := make([][]uint8, len(d.paths))
	for k, p := range d.paths {
		info := make([]uint8, c.K)
		for j, pos := range c.Info {
			info[j] = p.u[pos]
		}
		out[k] = info
	}
	return out
}

// Genie: foutkans per bitkanaal bij bekende u (voor het ontwerpen van de rangorde).
func (c *QCode) Genie(probs [][]float64, u []uint8) []float64 {
	d := c.newDecoder(1)
	d.genie = u
	d.gOut = make([]float64, 1<<c.LogN)
	root := d.getPath()
	for g := 0; g < c.NG; g++ {
		copy(root.alpha[g*c.Q:(g+1)*c.Q], probs[g])
	}
	d.paths = []*qnPath{root}
	d.node(0, 0)
	return d.gOut
}
