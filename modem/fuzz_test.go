// KOGGE Chat - chatmode voor de korte golf
// Copyright (c) 2026 Richard A. Hendriksen, PD3RAH
// Vrije software onder de MIT-licentie; zie het bestand LICENSE.

package modem

// Fuzztests voor alles wat ontvangen radiodata verwerkt. Ontvangen data is
// onbetrouwbaar: ruis die toevallig door de CRC komt, een kapotte zender of
// iemand die met opzet rommel uitzendt. Geen van deze paden mag in paniek
// raken, eindeloos doorlopen of onbegrensd geheugen vragen.
//
// Gewoon "go test" draait alleen de startgevallen hieronder. Echt fuzzen:
//
//	go test ./modem -run XXX -fuzz FuzzKopblok -fuzztime 60s

import (
	"math"
	"testing"
)

// bitsUit zet bytes om in een bitreeks van precies n bits (MSB eerst).
func bitsUit(b []byte, n int) []uint8 {
	out := make([]uint8, n)
	for i := 0; i < n && i/8 < len(b); i++ {
		out[i] = (b[i/8] >> (7 - i%8)) & 1
	}
	return out
}

// Een kopblok van willekeurige inhoud en lengte: ontleden en toetsen mag nooit
// vastlopen, en wat de toets doorlaat moet binnen de veldgrenzen liggen.
func FuzzKopblok(f *testing.F) {
	f.Add([]byte{0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0}, uint8(96))
	f.Add([]byte{0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff}, uint8(49))
	f.Add([]byte{0x61, 0x23, 0x45, 0x67, 0x89, 0xab, 0xcd}, uint8(30))
	f.Fuzz(func(t *testing.T, b []byte, n uint8) {
		bits := bitsUit(b, int(n))
		h := ParseAnyHdr(bits)
		if !hdrPlausible(h, bits) {
			return
		}
		if h.Type < 0 || h.Type > TypePing || h.Level < 0 || h.Level >= ChatNumLevels() ||
			h.NData < 0 || h.NData > ChatMaxData {
			t.Fatalf("toets liet een onmogelijke kop door: %+v", h)
		}
		if h.Kort && !KortKan(h.Type) {
			// ParseAnyHdr + hdrPlausible alleen; de typecontrole voor het korte
			// kopblok zit in DecodeBurst. Hier niets te toetsen.
			return
		}
	})
}

// Een bericht dat uit blokken is samengesteld: de eerste vier bytes zeggen
// welk soort het is en hoe lang, de rest is gecomprimeerde tekst of een foto.
// Alles mag kapot zijn; het uitpakken moet begrensd blijven.
func FuzzBerichtUitpakken(f *testing.F) {
	f.Add(packMessage(MsgText, "CQ CQ de PA3TEST JO22 pse k", nil, 0), true)
	f.Add(packMessage(MsgText, "", nil, 0), true)
	f.Add([]byte{0x00, 0x05, 0xff, 0xff, 1, 2, 3, 4, 5}, true) // tekst die 65535 tekens belooft
	f.Add([]byte{0x20, 0x10, 0x00, 0x10, 9, 9, 9}, false)      // foto, onvolledig
	f.Fuzz(func(t *testing.T, b []byte, compleet bool) {
		m := unpackMessage(b, compleet)
		if m == nil {
			return
		}
		// het lengteveld is 16 bits: meer tekst dan dat kan er niet uitkomen
		if len(m.Text) > 1<<16 {
			t.Fatalf("tekst van %d bytes uit %d bytes invoer", len(m.Text), len(b))
		}
	})
}

// De ARQ-toestandsmachine krijgt willekeurige bursts: losse koppen en blokken
// die door de CRC kwamen maar onzin bevatten, in willekeurige volgorde,
// dubbel of te laat. Daarna moet hij nog gewoon kunnen zenden.
func FuzzVerbinding(f *testing.F) {
	f.Add([]byte{3, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16, 17, 18, 19, 20, 21, 22, 23, 24, 25})
	f.Add([]byte{1, 0xff, 0xff, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0})
	f.Fuzz(func(t *testing.T, b []byte) {
		cfg := DefaultChatConfig()
		cfg.MyCall, cfg.MyGrid = "PA3TEST", "JO22"
		cfg.Tune()
		l := NewChatLink(cfg)
		l.Events = func(ChatEvent) {}
		now := 1000.0
		for len(b) >= 14 {
			stap := b[:14]
			b = b[14:]
			var hdr []uint8
			if stap[0]&1 == 1 {
				hdr = bitsUit(stap[1:], ChatKortBits)
			} else {
				hdr = bitsUit(stap[1:], ChatHdrBits)
			}
			h := ParseAnyHdr(hdr)
			if !hdrPlausible(h, hdr) {
				continue // zo'n kop haalt DecodeBurst er al uit
			}
			burst := &ChatBurst{Hdr: hdr, SNR: float64(int8(stap[13])) / 4, Freq: 1000}
			if h.NData > 0 && h.Level < ChatNumLevels() {
				burst.Blocks = make([][]uint8, h.NData)
				burst.Got = make([]bool, h.NData)
				for i := range burst.Blocks {
					if (stap[12]>>(i%8))&1 == 1 {
						burst.Blocks[i] = bitsUit(stap[2:], ChatDataBits(h.Level))
						burst.Got[i] = true
					}
				}
			}
			l.OnBurst(burst, now)
			now += float64(stap[11]%8) + 0.5
			l.Tick(now, stap[10]&1 == 1)
		}
		// na alle onzin moet een gewoon bericht nog klaar te zetten zijn
		_ = l.SendText("test")
		l.Tick(now+60, false)
	})
}

// Audio met NaN, oneindig, extreem luid of afgekapt: zoeken en decoderen
// moeten gewoon niets vinden in plaats van vast te lopen.
func FuzzAudio(f *testing.F) {
	f.Add([]byte{1, 2, 3}, uint16(4000), uint8(0))
	f.Add([]byte{0xff}, uint16(12000), uint8(1))
	f.Add([]byte{0x80, 0x7f}, uint16(30000), uint8(2))
	f.Fuzz(func(t *testing.T, b []byte, n uint16, soort uint8) {
		x := make([]float64, int(n))
		for i := range x {
			if len(b) > 0 {
				x[i] = float64(int8(b[i%len(b)])) / 16
			}
		}
		switch soort % 4 {
		case 1:
			for i := 0; i < len(x); i += 7 {
				x[i] = math.NaN()
			}
		case 2:
			for i := 0; i < len(x); i += 11 {
				x[i] = math.Inf(1 - 2*(i%2))
			}
		case 3:
			for i := range x {
				x[i] *= 1e12
			}
		}
		p := ChatProfiles[int(soort/4)%len(ChatProfiles)]
		for _, c := range FindBursts(x, p, 250, 2500, 1.4, 2) {
			DecodeBurst(x, p, c)
		}
		DecodeBurst(x, p, ChatCand{Start: int(n) / 3, Freq: 800})
	})
}
