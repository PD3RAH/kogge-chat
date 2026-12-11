// KOGGE Chat - chatmode voor de korte golf
// Copyright (c) 2026 Richard A. Hendriksen, PD3RAH
// Vrije software onder de MIT-licentie; zie het bestand LICENSE.

package modem

// Binaire rekenkundige codeerder (range coder) met adaptieve kansmodellen.
// Gedeeld door de tekst- en beeldcompressie van KOGGE-CHAT.

const (
	rcTop   = 1 << 24
	rcBits  = 12 // kansresolutie
	rcOne   = 1 << rcBits
	rcAdapt = 5 // aanpassingssnelheid (1/32)
)

// BitModel is een adaptieve kans dat het volgende bit 0 is.
type BitModel uint16

func NewBitModel() BitModel { return rcOne / 2 }

type RangeEncoder struct {
	low       uint64
	rng       uint32
	cache     byte
	cacheSize int64
	out       []byte
}

func NewRangeEncoder() *RangeEncoder {
	return &RangeEncoder{rng: 0xFFFFFFFF, cacheSize: 1}
}

func (e *RangeEncoder) shiftLow() {
	if uint32(e.low) < 0xFF000000 || (e.low>>32) != 0 {
		temp := e.cache
		carry := byte(e.low >> 32)
		for {
			e.out = append(e.out, temp+carry)
			temp = 0xFF
			e.cacheSize--
			if e.cacheSize == 0 {
				break
			}
		}
		e.cache = byte(e.low >> 24)
	}
	e.cacheSize++
	e.low = uint64(uint32(e.low) << 8)
}

// EncodeBit codeert bit met model m (kans dat het bit 0 is).
func (e *RangeEncoder) EncodeBit(m *BitModel, bit int) {
	bound := (e.rng >> rcBits) * uint32(*m)
	if bit == 0 {
		e.rng = bound
		*m += (rcOne - *m) >> rcAdapt
	} else {
		e.low += uint64(bound)
		e.rng -= bound
		*m -= *m >> rcAdapt
	}
	for e.rng < rcTop {
		e.rng <<= 8
		e.shiftLow()
	}
}

// EncodeBitDirect codeert een bit zonder model (kans 1/2).
func (e *RangeEncoder) EncodeBitDirect(bit int) {
	e.rng >>= 1
	if bit != 0 {
		e.low += uint64(e.rng)
	}
	for e.rng < rcTop {
		e.rng <<= 8
		e.shiftLow()
	}
}

// Finish sluit de stroom af. Nullen aan het eind worden weggelaten: de decoder
// leest voorbij het einde vanzelf nullen, wat voor korte berichten bytes scheelt.
func (e *RangeEncoder) Finish() []byte {
	for i := 0; i < 5; i++ {
		e.shiftLow()
	}
	out := e.out
	for len(out) > 0 && out[len(out)-1] == 0 {
		out = out[:len(out)-1]
	}
	return out
}

// Len geeft de uitvoerlengte tot nu toe (zonder af te sluiten).
func (e *RangeEncoder) Len() int { return len(e.out) }

type RangeDecoder struct {
	rng  uint32
	code uint32
	in   []byte
	pos  int
}

func NewRangeDecoder(b []byte) *RangeDecoder {
	d := &RangeDecoder{rng: 0xFFFFFFFF, in: b}
	for i := 0; i < 5; i++ {
		d.code = d.code<<8 | uint32(d.next())
	}
	return d
}

func (d *RangeDecoder) next() byte {
	if d.pos < len(d.in) {
		b := d.in[d.pos]
		d.pos++
		return b
	}
	d.pos++
	return 0
}

// Overrun geeft aan dat er voorbij het einde van de data gelezen is.
func (d *RangeDecoder) Overrun() bool { return d.pos > len(d.in)+5 }

func (d *RangeDecoder) DecodeBit(m *BitModel) int {
	bound := (d.rng >> rcBits) * uint32(*m)
	var bit int
	if d.code < bound {
		d.rng = bound
		*m += (rcOne - *m) >> rcAdapt
		bit = 0
	} else {
		d.code -= bound
		d.rng -= bound
		*m -= *m >> rcAdapt
		bit = 1
	}
	for d.rng < rcTop {
		d.rng <<= 8
		d.code = d.code<<8 | uint32(d.next())
	}
	return bit
}

func (d *RangeDecoder) DecodeBitDirect() int {
	d.rng >>= 1
	var bit int
	if d.code >= d.rng {
		d.code -= d.rng
		bit = 1
	}
	for d.rng < rcTop {
		d.rng <<= 8
		d.code = d.code<<8 | uint32(d.next())
	}
	return bit
}

// ---------------------------------------------------------------- hulpmodellen

// BitTree codeert een waarde van n bits met een boom van modellen (betere statistiek
// dan losse bits).
type BitTree struct {
	n int
	m []BitModel
}

func NewBitTree(n int) *BitTree {
	t := &BitTree{n: n, m: make([]BitModel, 1<<n)}
	for i := range t.m {
		t.m[i] = rcOne / 2
	}
	return t
}

func (t *BitTree) Encode(e *RangeEncoder, v int) {
	idx := 1
	for i := t.n - 1; i >= 0; i-- {
		b := (v >> i) & 1
		e.EncodeBit(&t.m[idx], b)
		idx = idx<<1 | b
	}
}

func (t *BitTree) Decode(d *RangeDecoder) int {
	idx := 1
	for i := 0; i < t.n; i++ {
		idx = idx<<1 | d.DecodeBit(&t.m[idx])
	}
	return idx - (1 << t.n)
}
