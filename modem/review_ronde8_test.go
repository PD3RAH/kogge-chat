// KOGGE Chat - chatmode voor de korte golf
// Copyright (c) 2026 Richard A. Hendriksen, PD3RAH
// Vrije software onder de MIT-licentie; zie het bestand LICENSE.

package modem

import "testing"

// Het tegenstation leest steeds de kop, maar nooit een datablok. Zonder
// voortgang moet de verbinding een keer ophouden.
func TestGeenVoortgangHoudtOp(t *testing.T) {
	l, nu := wachtProef(t)
	l.state, l.peer, l.peerHash = StConnected, "PE1DEMO", CallHash16("PE1DEMO")
	l.resetTransfer()
	l.waiting = false
	if err := l.SendText("Dit bericht komt niet aan"); err != nil {
		t.Fatal(err)
	}
	l.arm(nu)
	n := 0
	for i := 0; i < 200 && l.state == StConnected; i++ {
		if l.Tick(nu, false) != nil {
			n++
		}
		nu += 10
		h := ChatHdr{Type: TypeAck, From: l.peerHash, To: l.myHash, Sess: l.sess}
		if l.round != nil {
			h.AckID = l.round.id
		}
		l.OnBurst(&ChatBurst{Hdr: h.Bits()}, nu)
		nu += 2
	}
	t.Logf("%d keer hetzelfde blok gezonden", n)
	if l.state == StConnected {
		t.Fatal("blijft eindeloos hetzelfde blok herhalen")
	}
}

// De klok van de pc gaat tien minuten terug: de roepnaam moet toch op tijd mee.
func TestRoepnaamNaKlokTerug(t *testing.T) {
	l, nu := wachtProef(t)
	l.state, l.laatsteID = StConnected, nu
	nu -= 600
	for s := 0.0; s <= 330; s += 30 {
		if _, desc, _ := l.metIdentificatie(nu+s, []int{0}, "ACK"); desc != "ACK" {
			return
		}
	}
	t.Fatal("330 s zonder volledige roepnaam na het terugzetten van de klok")
}
