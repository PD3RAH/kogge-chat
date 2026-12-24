// KOGGE Chat - reviewtest (externe review 24-12-2026), overgenomen in de testset.

package modem

import "testing"

func TestReviewHerhaaldeCONNBewaartBericht(t *testing.T) {
	l := verbondenMetRonde()
	// Een herhaald CONN voor dezelfde sessie moet nogmaals CONNACK opleveren,
	// zonder een al klaargezet uitgaand bericht te verwijderen.
	h := ChatHdr{Type: TypeConn, From: l.peerHash, To: l.myHash, Sess: l.sess,
		Level: ChatIDLevel, NData: 1}
	l.OnBurst(&ChatBurst{Hdr: h.Bits()}, 10)
	if l.outData == nil || l.round == nil {
		t.Fatal("herhaald CONN verwijderde het uitgaande bericht")
	}
}
