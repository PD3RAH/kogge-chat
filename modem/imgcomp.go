// KOGGE Chat - chatmode voor de korte golf
// Copyright (c) 2026 Richard A. Hendriksen, PD3RAH
// Vrije software onder de MIT-licentie; zie het bestand LICENSE.

package modem

// Beeldcompressie voor KOGGE-CHAT.
//
// Een foto gaat door een 5/3-wavelet en wordt daarna bitvlak voor bitvlak gecodeerd,
// van de grofste naar de fijnste detaillaag. Daardoor is het beeld progressief: zodra
// de eerste pakketjes binnen zijn verschijnt een wazige versie, die met elk volgend
// pakketje scherper wordt. Breekt de verbinding af, dan blijft wat ontvangen is bruikbaar.

// ChromaWeight bepaalt hoeveel bits de kleurkanalen krijgen ten opzichte van de helderheid.
var ChromaWeight = 1.2

// ReconOffset: positie binnen het onzekerheidsinterval bij reconstructie (0,5 = midden).
var ReconOffset = 0.5

const (
	ImgLevels   = 4 // wavelet-niveaus
	imgMaxPlane = 15
)

// ImgSize: beschikbare formaten (breedte x hoogte van het luminantiekanaal).
type ImgSize struct {
	W, H int
	Name string
}

var ImgSizes = []ImgSize{
	{96, 72, "klein"},
	{128, 96, "middel"},
	{160, 120, "groot"},
}

// ---------------------------------------------------------------- wavelet

// fwd53 doet één 5/3-liftingstap op een rij (in-place, resultaat: eerst laagpas, dan hoogpas).
func fwd53(x []int32, n int, tmp []int32) {
	if n < 2 {
		return
	}
	get := func(i int) int32 {
		if i < 0 {
			i = -i
		}
		if i >= n {
			i = 2*n - 2 - i
		}
		if i < 0 {
			i = 0
		}
		return x[i]
	}
	nh := n / 2
	nl := n - nh
	// hoogpas (oneven posities)
	for i := 0; i < nh; i++ {
		tmp[nl+i] = get(2*i+1) - (get(2*i)+get(2*i+2))/2
	}
	geth := func(i int) int32 {
		if i < 0 {
			i = 0
		}
		if i >= nh {
			i = nh - 1
		}
		return tmp[nl+i]
	}
	for i := 0; i < nl; i++ {
		tmp[i] = get(2*i) + (geth(i-1)+geth(i)+2)/4
	}
	copy(x[:n], tmp[:n])
}

func inv53(x []int32, n int, tmp []int32) {
	if n < 2 {
		return
	}
	nh := n / 2
	nl := n - nh
	geth := func(i int) int32 {
		if i < 0 {
			i = 0
		}
		if i >= nh {
			i = nh - 1
		}
		return x[nl+i]
	}
	for i := 0; i < nl; i++ {
		tmp[2*i] = x[i] - (geth(i-1)+geth(i)+2)/4
	}
	gete := func(i int) int32 {
		if i < 0 {
			i = 0
		}
		if i >= nl {
			i = nl - 1
		}
		return tmp[2*i]
	}
	for i := 0; i < nh; i++ {
		tmp[2*i+1] = x[nl+i] + (gete(i)+gete(i+1))/2
	}
	copy(x[:n], tmp[:n])
}

type plane struct {
	w, h int
	d    []int32
}

func newPlane(w, h int) *plane { return &plane{w, h, make([]int32, w*h)} }

func (p *plane) at(x, y int) int32     { return p.d[y*p.w+x] }
func (p *plane) set(x, y int, v int32) { p.d[y*p.w+x] = v }

func (p *plane) dwt(levels int) {
	w, h := p.w, p.h
	tmp := make([]int32, max(p.w, p.h))
	row := make([]int32, max(p.w, p.h))
	for l := 0; l < levels; l++ {
		if w < 2 || h < 2 {
			break
		}
		for y := 0; y < h; y++ {
			copy(row[:w], p.d[y*p.w:y*p.w+w])
			fwd53(row, w, tmp)
			copy(p.d[y*p.w:y*p.w+w], row[:w])
		}
		for x := 0; x < w; x++ {
			for y := 0; y < h; y++ {
				row[y] = p.d[y*p.w+x]
			}
			fwd53(row, h, tmp)
			for y := 0; y < h; y++ {
				p.d[y*p.w+x] = row[y]
			}
		}
		w = (w + 1) / 2
		h = (h + 1) / 2
	}
}

func (p *plane) idwt(levels int) {
	var ws, hs []int
	w, h := p.w, p.h
	for l := 0; l < levels; l++ {
		if w < 2 || h < 2 {
			break
		}
		ws = append(ws, w)
		hs = append(hs, h)
		w = (w + 1) / 2
		h = (h + 1) / 2
	}
	tmp := make([]int32, max(p.w, p.h))
	row := make([]int32, max(p.w, p.h))
	for l := len(ws) - 1; l >= 0; l-- {
		w, h := ws[l], hs[l]
		for x := 0; x < w; x++ {
			for y := 0; y < h; y++ {
				row[y] = p.d[y*p.w+x]
			}
			inv53(row, h, tmp)
			for y := 0; y < h; y++ {
				p.d[y*p.w+x] = row[y]
			}
		}
		for y := 0; y < h; y++ {
			copy(row[:w], p.d[y*p.w:y*p.w+w])
			inv53(row, w, tmp)
			copy(p.d[y*p.w:y*p.w+w], row[:w])
		}
	}
}

// ---------------------------------------------------------------- bitvlakcodering

// subband beschrijft een deelgebied van het getransformeerde beeld.
type subband struct {
	x0, y0, w, h int
	kind         int // 0=LL, 1=HL, 2=LH, 3=HH
	level        int
}

func subbands(w, h, levels int) []subband {
	var out []subband
	cw, ch := w, h
	var dims [][2]int
	for l := 0; l < levels; l++ {
		if cw < 2 || ch < 2 {
			break
		}
		dims = append(dims, [2]int{cw, ch})
		cw, ch = (cw+1)/2, (ch+1)/2
	}
	n := len(dims)
	out = append(out, subband{0, 0, cw, ch, 0, n})
	for l := n - 1; l >= 0; l-- {
		fw, fh := dims[l][0], dims[l][1]
		lw, lh := (fw+1)/2, (fh+1)/2
		out = append(out,
			subband{lw, 0, fw - lw, lh, 1, l + 1},
			subband{0, lh, lw, fh - lh, 2, l + 1},
			subband{lw, lh, fw - lw, fh - lh, 3, l + 1})
	}
	return out
}

// sbWeight: relatief gewicht van een subband in het eindbeeld (gemeten synthese-norm
// van de 5/3-wavelet). Door de coëfficiënten hiermee te schalen weegt een fout overal
// even zwaar, wat de beeldkwaliteit bij een krap bitbudget sterk verbetert.
func sbWeight(kind, level int) float64 {
	base := map[[2]int]float64{
		{0, 4}: 10.688, {1, 4}: 5.703, {2, 4}: 5.898, {3, 4}: 3.140,
		{1, 3}: 2.920, {2, 3}: 2.920, {3, 3}: 1.583,
		{1, 2}: 1.592, {2, 2}: 1.592, {3, 2}: 0.921,
		{1, 1}: 1.038, {2, 1}: 1.038, {3, 1}: 0.719,
	}
	if v, ok := base[[2]int{kind, level}]; ok {
		return v
	}
	f := 1.0
	for l := 4; l < level; l++ {
		f *= 2
	}
	switch kind {
	case 0:
		return 10.688 * f
	case 3:
		return 3.140 * f
	}
	return 5.80 * f
}

// sbScale geeft de gehele schaalfactor per subband.
func sbScale(kind, level int) int32 {
	k := int32(sbWeight(kind, level)*8 + 0.5)
	if k < 1 {
		k = 1
	}
	return k
}

// applyWeights schaalt de coëfficiënten (fwd=true) of maakt dat ongedaan.
func applyWeights(p *plane, chroma float64, fwd bool) {
	for _, sb := range subbands(p.w, p.h, ImgLevels) {
		k := float64(sbScale(sb.kind, sb.level)) * chroma
		for y := 0; y < sb.h; y++ {
			for x := 0; x < sb.w; x++ {
				v := float64(p.at(sb.x0+x, sb.y0+y))
				if fwd {
					v *= k
				} else {
					v /= k
				}
				if v >= 0 {
					p.set(sb.x0+x, sb.y0+y, int32(v+0.5))
				} else {
					p.set(sb.x0+x, sb.y0+y, int32(v-0.5))
				}
			}
		}
	}
}

type imgCtx struct {
	sig  []BitModel // significantie: (bandtype 4) x (buren 0..4) x (niveau 0..4)
	sign []BitModel
	ref  []BitModel
}

func newImgCtx() *imgCtx {
	c := &imgCtx{sig: make([]BitModel, 4*5*6), sign: make([]BitModel, 9), ref: make([]BitModel, 3)}
	for i := range c.sig {
		c.sig[i] = rcOne / 2
	}
	for i := range c.sign {
		c.sign[i] = rcOne / 2
	}
	for i := range c.ref {
		c.ref[i] = rcOne / 2
	}
	return c
}

type bandState struct {
	sb     subband
	sig    []bool  // al significant
	just   []bool  // in dit bitvlak significant geworden
	mag    []int32 // gedecodeerde magnitude (zonder reconstructie-offset)
	neg    []bool
	refCnt []uint8
	lastB  []int8
}

func newBandState(sb subband) *bandState {
	n := sb.w * sb.h
	return &bandState{sb: sb, sig: make([]bool, n), just: make([]bool, n), mag: make([]int32, n),
		neg: make([]bool, n), refCnt: make([]uint8, n), lastB: make([]int8, n)}
}

// nb telt significante buren.
func (b *bandState) nb(x, y int) int {
	n := 0
	for dy := -1; dy <= 1; dy++ {
		for dx := -1; dx <= 1; dx++ {
			if dx == 0 && dy == 0 {
				continue
			}
			nx, ny := x+dx, y+dy
			if nx < 0 || ny < 0 || nx >= b.sb.w || ny >= b.sb.h {
				continue
			}
			if b.sig[ny*b.sb.w+nx] {
				n++
			}
		}
	}
	if n > 4 {
		n = 4
	}
	return n
}

func (b *bandState) sigCtx(x, y int) int {
	lvl := b.sb.level
	if lvl > 5 {
		lvl = 5
	}
	return (b.sb.kind*5+b.nb(x, y))*6 + lvl
}

// EncodeImagePlanes codeert de kanalen tot hoogstens maxBytes bytes.
func encodePlanes(planes []*plane, maxBytes int) []byte {
	e := NewRangeEncoder()
	ctx := newImgCtx()
	type grp struct {
		p  *plane
		st []*bandState
	}
	var all []grp
	maxAbs := int32(0)
	for _, p := range planes {
		var st []*bandState
		for _, sb := range subbands(p.w, p.h, ImgLevels) {
			st = append(st, newBandState(sb))
		}
		all = append(all, grp{p, st})
		for _, v := range p.d {
			if v < 0 {
				v = -v
			}
			if v > maxAbs {
				maxAbs = v
			}
		}
	}
	top := 0
	for maxAbs>>uint(top+1) != 0 {
		top++
	}
	if top > imgMaxPlane {
		top = imgMaxPlane
	}
	for i := 3; i >= 0; i-- {
		e.EncodeBitDirect((top >> i) & 1)
	}
	for b := top; b >= 0; b-- {
		for _, g := range all {
			for _, st := range g.st {
				sb := st.sb
				for y := 0; y < sb.h; y++ {
					for x := 0; x < sb.w; x++ {
						i := y*sb.w + x
						if st.sig[i] {
							continue
						}
						v := g.p.at(sb.x0+x, sb.y0+y)
						a := v
						if a < 0 {
							a = -a
						}
						bit := int(a >> uint(b) & 1)
						e.EncodeBit(&ctx.sig[st.sigCtx(x, y)], bit)
						if bit == 1 {
							st.sig[i], st.just[i] = true, true
							sgn := 0
							if v < 0 {
								sgn = 1
							}
							e.EncodeBit(&ctx.sign[sb.kind*2+min(1, st.nb(x, y))], sgn)
						}
						if len(e.out) > maxBytes {
							return e.Finish()
						}
					}
				}
				for y := 0; y < sb.h; y++ {
					for x := 0; x < sb.w; x++ {
						i := y*sb.w + x
						if !st.sig[i] || st.just[i] {
							continue
						}
						v := g.p.at(sb.x0+x, sb.y0+y)
						a := v
						if a < 0 {
							a = -a
						}
						cc := int(st.refCnt[i])
						if cc > 2 {
							cc = 2
						}
						e.EncodeBit(&ctx.ref[cc], int(a>>uint(b)&1))
						if st.refCnt[i] < 255 {
							st.refCnt[i]++
						}
						if len(e.out) > maxBytes {
							return e.Finish()
						}
					}
				}
				for i := range st.just {
					st.just[i] = false
				}
			}
		}
	}
	return e.Finish()
}

func decodePlanes(data []byte, planes []*plane) {
	d := NewRangeDecoder(data)
	ctx := newImgCtx()
	type grp struct {
		p  *plane
		st []*bandState
	}
	var all []grp
	for _, p := range planes {
		var st []*bandState
		for _, sb := range subbands(p.w, p.h, ImgLevels) {
			st = append(st, newBandState(sb))
		}
		all = append(all, grp{p, st})
		for i := range p.d {
			p.d[i] = 0
		}
	}
	top := 0
	for i := 0; i < 4; i++ {
		top = top<<1 | d.DecodeBitDirect()
	}
	if top > imgMaxPlane {
		top = imgMaxPlane
	}
	stop := false
	for b := top; b >= 0 && !stop; b-- {
		for _, g := range all {
			if stop {
				break
			}
			for _, st := range g.st {
				if stop {
					break
				}
				sb := st.sb
				for y := 0; y < sb.h && !stop; y++ {
					for x := 0; x < sb.w; x++ {
						if d.Overrun() {
							stop = true
							break
						}
						i := y*sb.w + x
						if st.sig[i] {
							continue
						}
						if d.DecodeBit(&ctx.sig[st.sigCtx(x, y)]) == 1 {
							sgn := d.DecodeBit(&ctx.sign[sb.kind*2+min(1, st.nb(x, y))])
							st.sig[i], st.just[i] = true, true
							st.mag[i] = int32(1) << uint(b)
							st.neg[i] = sgn == 1
							st.lastB[i] = int8(b)
						}
					}
				}
				for y := 0; y < sb.h && !stop; y++ {
					for x := 0; x < sb.w; x++ {
						if d.Overrun() {
							stop = true
							break
						}
						i := y*sb.w + x
						if !st.sig[i] || st.just[i] {
							continue
						}
						cc := int(st.refCnt[i])
						if cc > 2 {
							cc = 2
						}
						bit := d.DecodeBit(&ctx.ref[cc])
						st.mag[i] |= int32(bit) << uint(b)
						st.lastB[i] = int8(b)
						if st.refCnt[i] < 255 {
							st.refCnt[i]++
						}
					}
				}
				for i := range st.just {
					st.just[i] = false
				}
			}
		}
	}
	// reconstructie: midden van het resterende onzekerheidsinterval
	for _, g := range all {
		for _, st := range g.st {
			sb := st.sb
			for y := 0; y < sb.h; y++ {
				for x := 0; x < sb.w; x++ {
					i := y*sb.w + x
					if !st.sig[i] {
						continue
					}
					v := st.mag[i]
					if st.lastB[i] > 0 {
						// midden van het onzekerheidsinterval, iets naar beneden
						// bijgesteld omdat kleine waarden vaker voorkomen
						v += int32(float64(int32(1)<<uint(st.lastB[i])) * ReconOffset)
					}
					if st.neg[i] {
						v = -v
					}
					g.p.set(sb.x0+x, sb.y0+y, v)
				}
			}
		}
	}
}

// ---------------------------------------------------------------- hoogste laag

// resizeRGB schaalt een RGB-beeld naar w2 x h2 door middeling van vlakken.
func resizeRGB(src []byte, w, h, w2, h2 int) []byte {
	dst := make([]byte, w2*h2*3)
	for y := 0; y < h2; y++ {
		y0, y1 := y*h/h2, (y+1)*h/h2
		if y1 <= y0 {
			y1 = y0 + 1
		}
		for x := 0; x < w2; x++ {
			x0, x1 := x*w/w2, (x+1)*w/w2
			if x1 <= x0 {
				x1 = x0 + 1
			}
			var r, g, b, n int
			for yy := y0; yy < y1 && yy < h; yy++ {
				for xx := x0; xx < x1 && xx < w; xx++ {
					i := (yy*w + xx) * 3
					r += int(src[i])
					g += int(src[i+1])
					b += int(src[i+2])
					n++
				}
			}
			if n == 0 {
				n = 1
			}
			o := (y*w2 + x) * 3
			dst[o] = byte(r / n)
			dst[o+1] = byte(g / n)
			dst[o+2] = byte(b / n)
		}
	}
	return dst
}

func clamp8(v int32) byte {
	if v < 0 {
		return 0
	}
	if v > 255 {
		return 255
	}
	return byte(v)
}

// CompressImage comprimeert een RGB-beeld tot hoogstens maxBytes bytes.
// Het resultaat is progressief: een afgekapte versie levert een wazigere foto.
func CompressImage(rgb []byte, w, h int, size ImgSize, maxBytes int) []byte {
	src := rgb
	if w != size.W || h != size.H {
		src = resizeRGB(rgb, w, h, size.W, size.H)
	}
	Y := newPlane(size.W, size.H)
	cw, ch := (size.W+1)/2, (size.H+1)/2
	Cb, Cr := newPlane(cw, ch), newPlane(cw, ch)
	cbSum := make([]int32, cw*ch)
	crSum := make([]int32, cw*ch)
	cnt := make([]int32, cw*ch)
	for y := 0; y < size.H; y++ {
		for x := 0; x < size.W; x++ {
			i := (y*size.W + x) * 3
			r, g, b := int32(src[i]), int32(src[i+1]), int32(src[i+2])
			yy := (306*r + 601*g + 117*b) >> 10
			Y.set(x, y, yy-128)
			ci := (y/2)*cw + x/2
			cbSum[ci] += (b - yy) * 564 >> 10
			crSum[ci] += (r - yy) * 713 >> 10
			cnt[ci]++
		}
	}
	for i := range cbSum {
		if cnt[i] == 0 {
			cnt[i] = 1
		}
		Cb.d[i] = cbSum[i] / cnt[i]
		Cr.d[i] = crSum[i] / cnt[i]
	}
	Y.dwt(ImgLevels)
	Cb.dwt(ImgLevels)
	Cr.dwt(ImgLevels)
	applyWeights(Y, 1, true)
	applyWeights(Cb, ChromaWeight, true)
	applyWeights(Cr, ChromaWeight, true)
	return encodePlanes([]*plane{Y, Cb, Cr}, maxBytes)
}

// DecompressImage reconstrueert een RGB-beeld uit (mogelijk onvolledige) data.
func DecompressImage(data []byte, size ImgSize) []byte {
	Y := newPlane(size.W, size.H)
	cw, ch := (size.W+1)/2, (size.H+1)/2
	Cb, Cr := newPlane(cw, ch), newPlane(cw, ch)
	decodePlanes(data, []*plane{Y, Cb, Cr})
	applyWeights(Y, 1, false)
	applyWeights(Cb, ChromaWeight, false)
	applyWeights(Cr, ChromaWeight, false)
	Y.idwt(ImgLevels)
	Cb.idwt(ImgLevels)
	Cr.idwt(ImgLevels)
	out := make([]byte, size.W*size.H*3)
	for y := 0; y < size.H; y++ {
		for x := 0; x < size.W; x++ {
			yy := Y.at(x, y) + 128
			ci := (y/2)*cw + x/2
			cb, cr := Cb.d[ci], Cr.d[ci]
			r := yy + (cr*1436)>>10
			b := yy + (cb*1815)>>10
			g := yy - (cr*732+cb*352)>>10
			o := (y*size.W + x) * 3
			out[o] = clamp8(r)
			out[o+1] = clamp8(g)
			out[o+2] = clamp8(b)
		}
	}
	return out
}
