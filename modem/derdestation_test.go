// KOGGE Chat - chatmode voor de korte golf
// Copyright (c) 2026 Richard A. Hendriksen, PD3RAH
// Vrije software onder de MIT-licentie; zie het bestand LICENSE.

package modem

import "testing"

// Een derde station dat verbinding vraagt tijdens een lopend gesprek, mag de
// frequentie van dat gesprek niet verzetten (19-12-2026).
func TestDerdeStationVerzetFrequentieNiet(t *testing.T) {
	cfg := DefaultChatConfig()
	cfg.MyCall, cfg.MyGrid = "PA3TEST", "JO22"
	l := NewChatLink(cfg)
	ik := CallHash16("PA3TEST")
	peer := CallHash16("PE1DEMO")
	ander := CallHash16("PD0DEMO")
	conn := func(van uint32, f float64) *ChatBurst {
		h := ChatHdr{Type: TypeConn, From: van, To: ik, Sess: 1, NData: 1, Level: ChatIDLevel}
		return &ChatBurst{Hdr: h.Bits(), Blocks: [][]uint8{make([]uint8, ChatDataBits(ChatIDLevel))}, Got: []bool{false}, Freq: f}
	}
	l.OnBurst(conn(peer, 1000), 0)
	if l.State() != StConnected || l.PeerFreq != 1000 {
		t.Fatalf("eerste verbinding: staat %d, freq %.0f", l.State(), l.PeerFreq)
	}
	l.OnBurst(conn(ander, 1800), 1)
	if l.PeerFreq != 1000 {
		t.Fatalf("frequentie verzet naar %.0f door een derde station", l.PeerFreq)
	}
	if l.peerHash != peer {
		t.Fatal("gesprekspartner gewisseld")
	}
}
