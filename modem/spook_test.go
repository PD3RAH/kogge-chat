// KOGGE Monitor - meeluisteren met KOGGE Chat
// Copyright (c) 2026 Richard A. Hendriksen, PD3RAH
// Vrije software onder de MIT-licentie; zie het bestand LICENSE.

package modem

import "testing"

// Een kort kopblok van een onbekende verbinding zonder één goed datablok is
// een spook (ruis door de CRC); met een goed blok, of van een bekende
// verbinding, is het een echte burst.
func TestKortKopSpook(t *testing.T) {
	kort := ChatHdr{Kort: true, Type: TypeData, Merk: 20, NData: 1, RoundN: 12, Level: 3}
	burst := func(goed bool) *ChatBurst {
		return &ChatBurst{Hdr: kort.KortBits(), Blocks: [][]uint8{make([]uint8, 8)}, Got: []bool{goed}, Freq: 1568, SNR: -16.7}
	}
	prof := ChatProfileByName("CHAT-N")

	m := NewMonitor()
	if r := m.OnBurst(burst(false), prof); !r.Spook {
		t.Fatal("onbekend merk zonder goede blokken werd niet als spook gezien")
	}
	if r := m.OnBurst(burst(true), prof); r.Spook {
		t.Fatal("onbekend merk met een goed blok werd weggegooid")
	}

	// bekende verbinding: het merk hoort bij een paar dat de monitor kent
	m2 := NewMonitor()
	van, aan := CallHash16("PA3TEST"), CallHash16("PE1DEMO")
	sess := 0
	for s := 0; s < 64; s++ {
		if Merk(van, aan, s) == 20 {
			sess = s
			break
		}
	}
	if Merk(van, aan, sess) != 20 {
		t.Skip("geen sessienummer gevonden dat merk 20 geeft")
	}
	m2.merken[20] = [2]uint32{van, aan}
	if r := m2.OnBurst(burst(false), prof); r.Spook {
		t.Fatal("burst van een bekende verbinding werd als spook weggegooid")
	}
}
