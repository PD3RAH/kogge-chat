// KOGGE Chat - chatmode voor de korte golf
// Copyright (c) 2026 Richard A. Hendriksen, PD3RAH
// Vrije software onder de MIT-licentie; zie het bestand LICENSE.

package modem

import "testing"

// verbondenMetRonde: PA3TEST is verbonden met PE1DEMO in sessie 2 en heeft
// één blok uitstaan in ronde 0.
func verbondenMetRonde() *ChatLink {
	l := NewChatLink(ChatConfig{MyCall: "PA3TEST", MyGrid: "JO22"})
	l.peer, l.peerHash = "PE1DEMO", CallHash16("PE1DEMO")
	l.state = StConnected
	l.sess = 2
	l.outData = []byte{1}
	l.round = &outRound{blocks: [][]byte{{1}}, acked: []bool{false}, id: 0}
	return l
}

func ackVan(l *ChatLink, sess int) *ChatBurst {
	h := ChatHdr{Type: TypeAck, From: l.peerHash, To: l.myHash, Sess: sess, AckID: 0, AckMap: 1}
	return &ChatBurst{Hdr: h.Bits()}
}

// Een ACK uit een eerdere sessie (zelfde ronde-ID) mag het huidige bericht
// niet als afgeleverd markeren (review 23-12-2026).
func TestOudeSessieACKTeltNiet(t *testing.T) {
	l := verbondenMetRonde()
	l.OnBurst(ackVan(l, 1), 10)
	if l.outData == nil || l.round == nil || l.round.acked[0] {
		t.Fatal("ACK uit sessie 1 bevestigde een blok in sessie 2")
	}
	// tegenproef: dezelfde ACK in de juiste sessie telt wel
	l.OnBurst(ackVan(l, 2), 11)
	if l.outData != nil {
		t.Fatal("ACK uit de juiste sessie werd niet aanvaard")
	}
}

// Een DISC uit een eerdere sessie mag de verbinding niet verbreken.
func TestOudeSessieDISCVerbreektNiet(t *testing.T) {
	l := verbondenMetRonde()
	h := ChatHdr{Type: TypeDisc, From: l.peerHash, To: l.myHash, Sess: 1}
	l.OnBurst(&ChatBurst{Hdr: h.Bits()}, 10)
	if l.state != StConnected {
		t.Fatal("DISC uit een oude sessie verbrak de verbinding")
	}
}

// Het station waarmee we verbonden zijn, staat in "Gehoord" zodra er een
// burst van hem binnenkomt, ook als we nooit een CQ van hem hoorden.
func TestVerbondenStationInGehoord(t *testing.T) {
	l := verbondenMetRonde()
	l.peerGrid = "JO62"
	b := ackVan(l, 2)
	b.Freq, b.SNR = 994, -9
	l.OnBurst(b, 42)
	h, ok := l.Heard[l.peerHash]
	if !ok || h.Call != "PE1DEMO" || h.At != 42 || h.Freq != 994 {
		t.Fatalf("niet (goed) in Gehoord: %+v %v", h, ok)
	}
}

// Beschadigde of te korte gecomprimeerde tekst is geen geldig bericht.
func TestDecompressieWijstBeschadigdAf(t *testing.T) {
	if _, ok := DecompressTextOK(nil, 10); ok {
		t.Fatal("lege invoer voor 10 tekens telde als geldig")
	}
	c := CompressText("Hallo, de verbinding is prima. 73")
	if tx, ok := DecompressTextOK(c, len("Hallo, de verbinding is prima. 73")); !ok || tx != "Hallo, de verbinding is prima. 73" {
		t.Fatalf("goede invoer afgewezen: %q %v", tx, ok)
	}
	if _, ok := DecompressTextOK(c[:len(c)/2], len("Hallo, de verbinding is prima. 73")); ok {
		t.Fatal("afgekapte invoer telde als geldig")
	}
}

// Notch op lege of te korte invoer keert gewoon terug (hing eerst eindeloos).
func TestNotchLegeInvoer(t *testing.T) {
	if Notch(nil, 250, 2500) != nil || Notch(make([]float64, 100), 250, 2500) != nil {
		t.Fatal("verwacht nil")
	}
	if smooth235(0) || smooth235(-4) {
		t.Fatal("0 en negatief zijn niet glad")
	}
}
