// KOGGE Monitor - meeluisteren met KOGGE Chat
// Copyright (c) 2026 Richard A. Hendriksen, PD3RAH
// Vrije software onder de MIT-licentie; zie het bestand LICENSE.

package modem

import "testing"

// Na verbreken en opnieuw verbinden met hetzelfde station is ronde 0 van het
// nieuwe gesprek nieuw, geen herhaling van ronde 0 uit het vorige.
func TestMonitorNieuweSessie(t *testing.T) {
	van, aan := CallHash16("PA3TEST"), CallHash16("PE1DEMO")
	m := NewMonitor()
	m.st[van] = &monState{blocks: map[int][]byte{}, started: true, roundID: 0, klaarID: 0}
	conn := ChatHdr{Type: TypeConn, From: van, To: aan, Sess: 1, NData: 1, Level: ChatIDLevel}
	m.OnBurst(&ChatBurst{Hdr: conn.Bits(), Blocks: [][]uint8{make([]uint8, 8)}, Got: []bool{false}}, ChatProfileByName("CHAT-W"))
	if s := m.st[van]; s != nil && s.klaarID == 0 {
		t.Fatal("stand van de vorige sessie staat er na CONN nog")
	}
}
