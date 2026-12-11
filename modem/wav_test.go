// KOGGE Chat - chatmode voor de korte golf
// Copyright (c) 2026 Richard A. Hendriksen, PD3RAH
// Vrije software onder de MIT-licentie; zie het bestand LICENSE.

package modem

import (
	"encoding/binary"
	"math"
	"os"
	"path/filepath"
	"testing"
)

// schrijfWav zet een toon weg in een opgegeven formaat, zoals
// opnameprogramma's dat doen, zodat de lezer op alle varianten getest wordt.
func schrijfWav(t *testing.T, naam string, tag, bits, ch, rate int, x []float64) string {
	t.Helper()
	bytesPer := bits / 8
	frame := bytesPer * ch
	data := make([]byte, len(x)*frame)
	for i, v := range x {
		for c := 0; c < ch; c++ {
			o := i*frame + c*bytesPer
			switch {
			case tag == wavFloat && bits == 32:
				binary.LittleEndian.PutUint32(data[o:], math.Float32bits(float32(v)))
			case tag == wavFloat && bits == 64:
				binary.LittleEndian.PutUint64(data[o:], math.Float64bits(v))
			case bits == 8:
				data[o] = byte(int(v*127) + 128)
			case bits == 16:
				binary.LittleEndian.PutUint16(data[o:], uint16(int16(v*32767)))
			case bits == 24:
				u := uint32(int32(v * 8388607))
				data[o], data[o+1], data[o+2] = byte(u), byte(u>>8), byte(u>>16)
			case bits == 32:
				binary.LittleEndian.PutUint32(data[o:], uint32(int32(v*2147483647)))
			}
		}
	}
	fmtSz := 16
	if tag == wavExtensible {
		fmtSz = 40
	}
	b := make([]byte, 0, 64+len(data))
	put32 := func(v int) { var t [4]byte; binary.LittleEndian.PutUint32(t[:], uint32(v)); b = append(b, t[:]...) }
	put16 := func(v int) { var t [2]byte; binary.LittleEndian.PutUint16(t[:], uint16(v)); b = append(b, t[:]...) }
	b = append(b, "RIFF"...)
	put32(4 + 8 + fmtSz + 8 + len(data))
	b = append(b, "WAVE"...)
	// een onbekend brok ertussen: dat komt in echte bestanden voortdurend voor
	b = append(b, "LIST"...)
	put32(4)
	b = append(b, "INFO"...)
	b = append(b, "fmt "...)
	put32(fmtSz)
	wtag := tag
	if tag == wavExtensible {
		wtag = wavExtensible
	}
	put16(wtag)
	put16(ch)
	put32(rate)
	put32(rate * frame)
	put16(frame)
	put16(bits)
	if tag == wavExtensible {
		put16(22)     // cbSize
		put16(bits)   // geldige bits
		put32(0)      // kanaalmasker
		put16(wavPCM) // echte formaat in de GUID
		put16(0)      // rest van de GUID
		b = append(b, make([]byte, 12)...)
	}
	b = append(b, "data"...)
	put32(len(data))
	b = append(b, data...)

	p := filepath.Join(t.TempDir(), naam)
	if err := os.WriteFile(p, b, 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func toon(n, rate int) []float64 {
	x := make([]float64, n)
	for i := range x {
		x[i] = 0.5 * math.Sin(2*math.Pi*1000*float64(i)/float64(rate))
	}
	return x
}

func TestReadWavFormaten(t *testing.T) {
	ref := toon(4800, 12000)
	gevallen := []struct {
		naam          string
		tag, bits, ch int
		tol           float64
	}{
		{"pcm8.wav", wavPCM, 8, 1, 0.02},
		{"pcm16.wav", wavPCM, 16, 1, 0.001},
		{"pcm24.wav", wavPCM, 24, 1, 0.001},
		{"pcm32.wav", wavPCM, 32, 1, 0.001},
		{"f32.wav", wavFloat, 32, 1, 0.001},
		{"f64.wav", wavFloat, 64, 1, 0.001},
		{"stereo16.wav", wavPCM, 16, 2, 0.001},
		{"ext16.wav", wavExtensible, 16, 1, 0.001},
		{"zes-kanaals.wav", wavPCM, 16, 6, 0.001},
	}
	for _, g := range gevallen {
		t.Run(g.naam, func(t *testing.T) {
			p := schrijfWav(t, g.naam, g.tag, g.bits, g.ch, 12000, ref)
			y, inf, err := ReadWavInfo(p)
			if err != nil {
				t.Fatalf("lezen mislukt: %v", err)
			}
			if inf.Rate != 12000 || inf.Channels != g.ch {
				t.Fatalf("kop verkeerd gelezen: %+v", inf)
			}
			if len(y) != len(ref) {
				t.Fatalf("aantal samples %d, verwacht %d", len(y), len(ref))
			}
			for i := range ref {
				if math.Abs(y[i]-ref[i]) > g.tol {
					t.Fatalf("sample %d is %.4f, verwacht %.4f", i, y[i], ref[i])
				}
			}
		})
	}
}

// Een opname die halverwege is afgebroken of waarvan de kop niet is
// bijgewerkt moet gelezen worden tot waar hij ophoudt, niet geweigerd.
func TestReadWavAfgekapt(t *testing.T) {
	ref := toon(4800, 12000)
	p := schrijfWav(t, "heel.wav", wavPCM, 16, 1, 12000, ref)
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	// helft weggooien
	kort := filepath.Join(t.TempDir(), "kort.wav")
	if err := os.WriteFile(kort, b[:len(b)/2], 0o644); err != nil {
		t.Fatal(err)
	}
	y, inf, err := ReadWavInfo(kort)
	if err != nil {
		t.Fatalf("afgekapt bestand geweigerd: %v", err)
	}
	if !inf.Short {
		t.Error("afkapping niet gemeld")
	}
	if len(y) < len(ref)/3 || len(y) > len(ref) {
		t.Errorf("onverwacht aantal samples: %d van %d", len(y), len(ref))
	}

	// datagrootte op nul, zoals een stream die niet netjes is afgesloten
	nul := append([]byte(nil), b...)
	i := len(nul) - len(ref)*2 - 4
	binary.LittleEndian.PutUint32(nul[i:], 0)
	pn := filepath.Join(t.TempDir(), "nul.wav")
	if err := os.WriteFile(pn, nul, 0o644); err != nil {
		t.Fatal(err)
	}
	y2, _, err := ReadWavInfo(pn)
	if err != nil {
		t.Fatalf("bestand met datagrootte 0 geweigerd: %v", err)
	}
	if len(y2) != len(ref) {
		t.Errorf("%d samples hersteld, verwacht %d", len(y2), len(ref))
	}
}

func TestReadWavGeenWav(t *testing.T) {
	p := filepath.Join(t.TempDir(), "nep.wav")
	os.WriteFile(p, []byte("ID3\x04kop van een mp3-bestand............"), 0o644)
	if _, _, err := ReadWavInfo(p); err == nil {
		t.Fatal("een mp3 werd als WAV geaccepteerd")
	}
}

// Bij meer kanalen moet het kanaal met het meeste signaal gekozen worden:
// middelen zou een I/Q-opname onbruikbaar maken en een stil kanaal meetellen.
func TestReadWavSterksteKanaal(t *testing.T) {
	n := 1200
	x := make([]byte, 0)
	_ = x
	ref := toon(n, 12000)
	// handmatig een stereobestand waarin links stil is
	data := make([]float64, n*2)
	for i := 0; i < n; i++ {
		data[2*i] = 0        // links stil
		data[2*i+1] = ref[i] // rechts het signaal
	}
	// schrijfWav zet hetzelfde in beide kanalen, dus hier zelf wegschrijven
	p := filepath.Join(t.TempDir(), "stil-links.wav")
	b := make([]byte, 44+4*n)
	copy(b, "RIFF")
	binary.LittleEndian.PutUint32(b[4:], uint32(36+4*n))
	copy(b[8:], "WAVEfmt ")
	binary.LittleEndian.PutUint32(b[16:], 16)
	binary.LittleEndian.PutUint16(b[20:], 1)
	binary.LittleEndian.PutUint16(b[22:], 2)
	binary.LittleEndian.PutUint32(b[24:], 12000)
	binary.LittleEndian.PutUint32(b[28:], 12000*4)
	binary.LittleEndian.PutUint16(b[32:], 4)
	binary.LittleEndian.PutUint16(b[34:], 16)
	copy(b[36:], "data")
	binary.LittleEndian.PutUint32(b[40:], uint32(4*n))
	for i, v := range data {
		binary.LittleEndian.PutUint16(b[44+2*i:], uint16(int16(v*32767)))
	}
	if err := os.WriteFile(p, b, 0o644); err != nil {
		t.Fatal(err)
	}
	y, inf, err := ReadWavInfo(p)
	if err != nil {
		t.Fatal(err)
	}
	if inf.Channel != 1 {
		t.Fatalf("kanaal %d gekozen, verwacht het rechter (1)", inf.Channel)
	}
	for i := range ref {
		if math.Abs(y[i]-ref[i]) > 0.001 {
			t.Fatalf("sample %d is %.4f, verwacht %.4f", i, y[i], ref[i])
		}
	}
}

// G.711: de tabellen moeten precies de standaardwaarden geven.
func TestG711(t *testing.T) {
	if v := muLaw(0xFF); math.Abs(v) > 1e-9 {
		t.Errorf("mu-law stilte geeft %v", v)
	}
	if v := muLaw(0x00); math.Abs(v-(-32124.0/32768)) > 1e-6 {
		t.Errorf("mu-law minimum geeft %v", v)
	}
	if v := muLaw(0x80); math.Abs(v-32124.0/32768) > 1e-6 {
		t.Errorf("mu-law maximum geeft %v", v)
	}
	if v := aLaw(0xD5); math.Abs(v-8.0/32768) > 1e-9 {
		t.Errorf("A-law nulwaarde geeft %v", v)
	}
	if v := aLaw(0xAA); math.Abs(v-32256.0/32768) > 1e-6 {
		t.Errorf("A-law maximum geeft %v", v)
	}
}

// Terugrekenen naar 12 kHz mag geen ruis van boven 6 kHz naar binnen vouwen.
func TestTo12kVouwtNiet(t *testing.T) {
	const rate = 44100
	n := rate * 2
	x := make([]float64, n)
	for i := range x {
		// toon van 8 kHz: die bestaat niet in een 12 kHz-band en moet
		// weggefilterd worden in plaats van op 4 kHz terug te komen
		x[i] = math.Sin(2 * math.Pi * 8000 * float64(i) / rate)
	}
	y := To12k(x, rate)
	var rms float64
	for _, v := range y[1000 : len(y)-1000] {
		rms += v * v
	}
	rms = math.Sqrt(rms / float64(len(y)-2000))
	if rms > 0.05 {
		t.Errorf("vouwproduct van %.3f: het laagdoorlaatfilter werkt niet", rms)
	}
}
