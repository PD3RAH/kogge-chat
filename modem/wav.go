// KOGGE Chat - chatmode voor de korte golf
// Copyright (c) 2026 Richard A. Hendriksen, PD3RAH
// Vrije software onder de MIT-licentie; zie het bestand LICENSE.

package modem

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
)

// WavInfo beschrijft wat er in het geopende bestand zat. Handig voor een
// nette melding aan de gebruiker: "48 kHz, stereo, 32-bit drijvende komma".
type WavInfo struct {
	Rate     int    // samplerate van het bestand
	Channels int    // aantal kanalen in het bestand
	Bits     int    // bits per sample
	Format   string // "PCM", "drijvende komma", "A-law" of "mu-law"
	Channel  int    // welk kanaal gebruikt is (0 = eerste)
	Samples  int    // aantal samples dat eruit kwam
	Short    bool   // bestand was afgekapt: minder data dan de kop beloofde
}

// Beschrijving geeft een zinnetje in gewoon Nederlands.
func (w WavInfo) Beschrijving() string {
	kan := fmt.Sprintf("%d kanalen", w.Channels)
	switch w.Channels {
	case 1:
		kan = "mono"
	case 2:
		kan = "stereo"
	}
	s := fmt.Sprintf("%g kHz, %s, %d-bit %s", float64(w.Rate)/1000, kan, w.Bits, w.Format)
	if w.Channels > 1 {
		s += fmt.Sprintf(" (kanaal %d gebruikt)", w.Channel+1)
	}
	if w.Short {
		s += " — bestand is afgekapt"
	}
	return s
}

// WAVE-formaatcodes.
const (
	wavPCM        = 1
	wavFloat      = 3
	wavALaw       = 6
	wavMuLaw      = 7
	wavExtensible = 0xFFFE
)

// ReadWav leest een WAV-bestand en geeft samples (−1…1) en de samplerate.
// Zie ReadWavInfo voor de details van wat er ondersteund wordt.
func ReadWav(path string) ([]float64, int, error) {
	x, inf, err := ReadWavInfo(path)
	if err != nil {
		return nil, 0, err
	}
	return x, inf.Rate, nil
}

// ReadWavInfo leest een WAV zoals opnameprogramma's die in de praktijk
// afleveren: PCM van 8, 16, 24 of 32 bits, drijvende komma van 32 of 64 bits,
// A-law en mu-law, elk aantal kanalen, RIFF én RF64, met onbekende brokken
// (LIST, bext, iXML) ertussen. Een opname die halverwege is afgebroken of
// waarvan de kop niet is bijgewerkt wordt gelezen tot het einde van het
// bestand in plaats van geweigerd.
//
// Bij meer dan één kanaal wordt het kanaal met het meeste signaal gekozen.
// Middelen zou fout zijn bij een I/Q-opname van een SDR en bij opnames waarin
// één kanaal stil is gebleven; het sterkste kanaal is in beide gevallen goed.
func ReadWavInfo(path string) ([]float64, WavInfo, error) {
	var inf WavInfo
	f, err := os.Open(path)
	if err != nil {
		return nil, inf, err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return nil, inf, err
	}
	fileSize := st.Size()

	var hdr [12]byte
	if _, err := io.ReadFull(f, hdr[:]); err != nil {
		return nil, inf, errors.New("bestand is te kort om een WAV te zijn")
	}
	magic := string(hdr[0:4])
	if (magic != "RIFF" && magic != "RF64") || string(hdr[8:12]) != "WAVE" {
		return nil, inf, fmt.Errorf("dit is geen WAV-bestand (het begint met %q); "+
			"sla de opname op als WAV, niet als MP3, FLAC of Opus", printable(hdr[0:4]))
	}

	var (
		tag, ch, bits int
		rate          int
		haveFmt       bool
		dataOff       int64
		dataLen       int64
	)
	pos := int64(12)
	for pos+8 <= fileSize {
		var ck [8]byte
		if _, err := io.ReadFull(f, ck[:]); err != nil {
			break
		}
		pos += 8
		id := string(ck[:4])
		sz := int64(binary.LittleEndian.Uint32(ck[4:]))
		rest := fileSize - pos

		switch id {
		case "fmt ":
			n := sz
			if n > rest {
				n = rest
			}
			if n < 16 {
				return nil, inf, errors.New("de WAV-kop is beschadigd")
			}
			b := make([]byte, n)
			if _, err := io.ReadFull(f, b); err != nil {
				return nil, inf, errors.New("de WAV-kop is beschadigd")
			}
			tag = int(binary.LittleEndian.Uint16(b[0:]))
			ch = int(binary.LittleEndian.Uint16(b[2:]))
			rate = int(binary.LittleEndian.Uint32(b[4:]))
			bits = int(binary.LittleEndian.Uint16(b[14:]))
			if tag == wavExtensible && len(b) >= 26 {
				// het echte formaat staat in de eerste twee bytes van de GUID
				tag = int(binary.LittleEndian.Uint16(b[24:]))
			}
			haveFmt = true
			pos += n
			if pad := sz - n + sz%2; pad > 0 {
				pos += skip(f, pad)
			}
		case "data":
			dataOff = pos
			dataLen = sz
			// Een opname die niet netjes is afgesloten heeft hier 0 of
			// 0xFFFFFFFF staan, en een afgekapt bestand belooft meer dan
			// erin zit. In beide gevallen lezen we gewoon tot het einde.
			if dataLen <= 0 || dataLen > rest {
				if dataLen > rest {
					inf.Short = true
				}
				dataLen = rest
			}
			pos += dataLen
			if _, err := f.Seek(dataOff+dataLen, io.SeekStart); err != nil {
				return nil, inf, err
			}
			if pad := sz - dataLen + sz%2; pad > 0 && sz <= rest {
				pos += skip(f, pad)
			}
		default:
			// ds64, LIST, bext, iXML, fact: overslaan
			if sz < 0 || sz > rest {
				pos = fileSize
				break
			}
			pos += skip(f, sz+sz%2)
		}
		if dataOff > 0 && haveFmt {
			break
		}
	}
	if !haveFmt {
		return nil, inf, errors.New("de WAV bevat geen formaatblok (fmt)")
	}
	if dataOff == 0 || dataLen <= 0 {
		return nil, inf, errors.New("de WAV bevat geen geluid")
	}
	if ch < 1 || ch > 64 {
		return nil, inf, fmt.Errorf("onwerkbaar aantal kanalen (%d)", ch)
	}
	if rate < 2000 || rate > 1_000_000 {
		return nil, inf, fmt.Errorf("onwerkbare samplerate (%d Hz)", rate)
	}

	// Hoe wordt één sample uitgelezen?
	var (
		bytesPer int
		conv     func(b []byte) float64
		fmtNaam  string
	)
	switch tag {
	case wavPCM:
		fmtNaam = "PCM"
		switch bits {
		case 8: // 8-bit WAV is zonder teken, middenwaarde 128
			bytesPer, conv = 1, func(b []byte) float64 { return (float64(b[0]) - 128) / 128 }
		case 16:
			bytesPer, conv = 2, func(b []byte) float64 {
				return float64(int16(binary.LittleEndian.Uint16(b))) / 32768
			}
		case 24:
			bytesPer, conv = 3, func(b []byte) float64 {
				v := int32(b[0])<<8 | int32(b[1])<<16 | int32(b[2])<<24 // tekenuitbreiding via <<24
				return float64(v>>8) / 8388608
			}
		case 32:
			bytesPer, conv = 4, func(b []byte) float64 {
				return float64(int32(binary.LittleEndian.Uint32(b))) / 2147483648
			}
		}
	case wavFloat:
		fmtNaam = "drijvende komma"
		switch bits {
		case 32:
			bytesPer, conv = 4, func(b []byte) float64 {
				return float64(math.Float32frombits(binary.LittleEndian.Uint32(b)))
			}
		case 64:
			bytesPer, conv = 8, func(b []byte) float64 {
				return math.Float64frombits(binary.LittleEndian.Uint64(b))
			}
		}
	case wavALaw:
		fmtNaam, bits = "A-law", 8
		bytesPer, conv = 1, func(b []byte) float64 { return aLaw(b[0]) }
	case wavMuLaw:
		fmtNaam, bits = "mu-law", 8
		bytesPer, conv = 1, func(b []byte) float64 { return muLaw(b[0]) }
	}
	if conv == nil {
		return nil, inf, fmt.Errorf("dit WAV-formaat kan ik niet lezen (code %d, %d bits); "+
			"sla de opname op als 16-bit PCM WAV", tag, bits)
	}

	frame := bytesPer * ch
	n := int(dataLen / int64(frame))
	if n < 1 {
		return nil, inf, errors.New("de WAV bevat geen geluid")
	}
	if _, err := f.Seek(dataOff, io.SeekStart); err != nil {
		return nil, inf, err
	}

	// Eén keer inlezen, meteen alle kanalen apart opbouwen. Bij veel kanalen
	// zou dat te veel geheugen kosten, dus dan eerst meten en daarna lezen.
	raw := make([]byte, dataLen)
	if _, err := io.ReadFull(f, raw); err != nil {
		return nil, inf, errors.New("het bestand kon niet helemaal gelezen worden")
	}
	best, bestRMS := 0, -1.0
	for c := 0; c < ch; c++ {
		sum := 0.0
		step := 1
		if n > 200000 { // meten op een steekproef is ruim genoeg
			step = n / 200000
		}
		cnt := 0
		for i := 0; i < n; i += step {
			v := conv(raw[i*frame+c*bytesPer:])
			sum += v * v
			cnt++
		}
		if cnt > 0 {
			r := math.Sqrt(sum / float64(cnt))
			if r > bestRMS {
				best, bestRMS = c, r
			}
		}
	}
	out := make([]float64, n)
	for i := 0; i < n; i++ {
		out[i] = conv(raw[i*frame+best*bytesPer:])
	}

	inf = WavInfo{Rate: rate, Channels: ch, Bits: bits, Format: fmtNaam,
		Channel: best, Samples: n, Short: inf.Short}
	return out, inf, nil
}

func skip(f *os.File, n int64) int64 {
	if n <= 0 {
		return 0
	}
	if _, err := f.Seek(n, io.SeekCurrent); err != nil {
		return 0
	}
	return n
}

func printable(b []byte) string {
	out := make([]byte, len(b))
	for i, c := range b {
		if c < 32 || c > 126 {
			c = '.'
		}
		out[i] = c
	}
	return string(out)
}

// mu-law en A-law: telefoniecodering (G.711) die sommige opnameprogramma's
// gebruiken. De omrekening volgt de standaardtabellen, inclusief de bias van
// 0x84 bij mu-law en het omgekeerde tekenbit bij A-law.
func muLaw(b byte) float64 {
	u := int(^b)
	v := ((u&0x0F)<<3 + 0x84) << uint((u&0x70)>>4)
	if u&0x80 != 0 {
		v = 0x84 - v
	} else {
		v -= 0x84
	}
	return float64(v) / 32768
}

func aLaw(b byte) float64 {
	a := int(b ^ 0x55)
	v := (a & 0x0F) << 4
	switch seg := (a & 0x70) >> 4; seg {
	case 0:
		v += 8
	case 1:
		v += 0x108
	default:
		v = (v + 0x108) << uint(seg-1)
	}
	if a&0x80 == 0 { // bij A-law betekent een gewist tekenbit negatief
		v = -v
	}
	return float64(v) / 32768
}

func WriteWav(path string, x []float64, rate int) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	n := len(x)
	b := make([]byte, 44+2*n)
	copy(b[0:], "RIFF")
	binary.LittleEndian.PutUint32(b[4:], uint32(36+2*n))
	copy(b[8:], "WAVEfmt ")
	binary.LittleEndian.PutUint32(b[16:], 16)
	binary.LittleEndian.PutUint16(b[20:], 1)
	binary.LittleEndian.PutUint16(b[22:], 1)
	binary.LittleEndian.PutUint32(b[24:], uint32(rate))
	binary.LittleEndian.PutUint32(b[28:], uint32(2*rate))
	binary.LittleEndian.PutUint16(b[32:], 2)
	binary.LittleEndian.PutUint16(b[34:], 16)
	copy(b[36:], "data")
	binary.LittleEndian.PutUint32(b[40:], uint32(2*n))
	for i, v := range x {
		v = math.Max(-1, math.Min(1, v))
		binary.LittleEndian.PutUint16(b[44+2*i:], uint16(int16(v*32000)))
	}
	_, err = f.Write(b)
	return err
}

// To12k zet audio om naar 12 kHz. Bij een veelvoud van 12 kHz (24k, 48k, 96k)
// gaat dat met de FIR-decimator; bij andere rates (44,1 kHz, 22,05 kHz) eerst
// laagdoorlaat op de bronsamplerate en daarna interpoleren, anders vouwt de
// ruis boven 6 kHz over de band heen en wordt het decoderen slechter.
func To12k(x []float64, rate int) []float64 {
	if rate == FS || len(x) == 0 {
		return x
	}
	if rate%FS == 0 {
		return NewDecimator(rate / FS).Process(x)
	}
	if rate > FS {
		x = lowpass(x, 0.45*float64(FS)/float64(rate))
	}
	r := float64(rate) / FS
	n := int(float64(len(x)) / r)
	out := make([]float64, n)
	for i := range out {
		p := float64(i) * r
		j := int(p)
		if j+1 >= len(x) {
			out = out[:i]
			break
		}
		fr := p - float64(j)
		out[i] = x[j]*(1-fr) + x[j+1]*fr
	}
	return out
}

// lowpass filtert met een Blackman-vensterde sinc; fc is genormaliseerd op de
// samplerate van x (0,5 = halve samplerate).
func lowpass(x []float64, fc float64) []float64 {
	const taps = 127
	h := make([]float64, taps)
	sum := 0.0
	for i := range h {
		m := float64(i - taps/2)
		s := 2 * fc
		if m != 0 {
			s = math.Sin(2*math.Pi*fc*m) / (math.Pi * m)
		}
		w := 0.42 - 0.5*math.Cos(2*math.Pi*float64(i)/float64(taps-1)) +
			0.08*math.Cos(4*math.Pi*float64(i)/float64(taps-1))
		h[i] = s * w
		sum += h[i]
	}
	for i := range h {
		h[i] /= sum
	}
	out := make([]float64, len(x))
	for i := range x {
		s := 0.0
		for k := 0; k < taps; k++ {
			j := i + k - taps/2
			if j >= 0 && j < len(x) {
				s += x[j] * h[k]
			}
		}
		out[i] = s
	}
	return out
}

// Decimator: stateful FIR-laagdoorlaat + decimatie (voor live audio).
type Decimator struct {
	d    int
	h    []float64
	hist []float64
	ph   int
}

func NewDecimator(d int) *Decimator {
	n := 32*d + 1
	h := make([]float64, n)
	fc := 0.45 / float64(d)
	sum := 0.0
	for i := 0; i < n; i++ {
		m := float64(i - n/2)
		s := 2 * fc
		if m != 0 {
			s = math.Sin(2*math.Pi*fc*m) / (math.Pi * m)
		}
		w := 0.42 - 0.5*math.Cos(2*math.Pi*float64(i)/float64(n-1)) + 0.08*math.Cos(4*math.Pi*float64(i)/float64(n-1))
		h[i] = s * w
		sum += h[i]
	}
	for i := range h {
		h[i] /= sum
	}
	return &Decimator{d: d, h: h, hist: make([]float64, n)}
}

func (dm *Decimator) Process(x []float64) []float64 {
	if dm.d == 1 {
		return append([]float64{}, x...)
	}
	n := len(dm.h)
	buf := append(dm.hist[len(dm.hist)-(n-1):], x...)
	var out []float64
	for i := dm.ph; i+n <= len(buf); i += dm.d {
		s := 0.0
		for k := 0; k < n; k++ {
			s += buf[i+k] * dm.h[k]
		}
		out = append(out, s)
	}
	// volgende fase
	consumed := len(buf) - (n - 1)
	dm.ph = ((dm.ph-consumed)%dm.d + dm.d) % dm.d
	dm.hist = append([]float64{}, buf[len(buf)-(n-1):]...)
	return out
}
