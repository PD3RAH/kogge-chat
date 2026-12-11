// KOGGE Chat - chatmode voor de korte golf
// Copyright (c) 2026 Richard A. Hendriksen, PD3RAH
// Vrije software onder de MIT-licentie; zie het bestand LICENSE.

package modem

import (
	"math"
	"math/rand"
	"testing"
)

// bouwCQ maakt een CQ-burst zoals het programma hem uitzendt.
func bouwCQ(nr int) []int {
	h := ChatHdr{Type: TypeCQ, From: uint32(1000 + nr), NData: 1, Level: ChatIDLevel}
	return BuildBurst(h.Bits(), ChatIDLevel, [][]uint8{PackID("PD3RAH", "JO22ns", ChatDataBits(ChatIDLevel))})
}

// zendEnLees moduleert een burst, zet er ruis op en eventueel een dip, en
// probeert hem te decoderen. Terug komt of de kop gelezen is en of het eerste
// datablok compleet was.
func zendEnLees(p ChatProfile, syms []int, snr float64, dipBegin, dipLengte int, zaad int64) (kop, blok bool) {
	rng := rand.New(rand.NewSource(zaad))
	sig := ModulateChat(p, syms, 800, FS, 1)
	for s := dipBegin; s < dipBegin+dipLengte; s++ {
		a, b := s*p.NSPS, (s+1)*p.NSPS
		if b > len(sig) {
			break
		}
		for i := a; i < b; i++ {
			sig[i] *= 0.1 // 20 dB omlaag
		}
	}
	x := make([]float64, len(sig)+FS)
	copy(x[FS/3:], sig)
	sigma := math.Sqrt(0.5 / (math.Pow(10, snr/10) * 2500 / 6000))
	for j := range x {
		x[j] += rng.NormFloat64() * sigma
	}
	for _, c := range FindBursts(x, p, 400, 2400, 1.5, 4) {
		if b := DecodeBurst(x, p, c); b != nil {
			return true, len(b.Got) > 0 && b.Got[0]
		}
	}
	return false, false
}

// Een gevlochten burst moet gewoon heen en terug gaan.
func TestVlechtHeenEnTerug(t *testing.T) {
	kop, blok := zendEnLees(ChatWide, bouwCQ(1), 10, 0, 0, 1)
	if !kop || !blok {
		t.Fatalf("gevlochten CQ kwam er niet uit: kop=%v blok=%v", kop, blok)
	}
}

// Een burst zonder datablokken (bevestiging, afsluiting) heeft niets om mee
// te vlechten en moet via de terugval alsnog gelezen worden.
func TestVlechtTerugvalZonderBlok(t *testing.T) {
	h := ChatHdr{Type: TypeAck, From: 1234, To: 99, NData: 0}
	kop, _ := zendEnLees(ChatWide, BuildBurst(h.Bits(), 0, nil), 10, 0, 0, 2)
	if !kop {
		t.Fatal("bevestigingsburst zonder datablok werd niet gelezen")
	}
}

// En de winst waar het om begonnen is: een dip die een derde van de burst
// wegneemt. Achter elkaar overleeft dat bijna geen enkele burst, gevlochten
// vrijwel allemaal.
func TestVlechtOverleeftDip(t *testing.T) {
	if testing.Short() {
		t.Skip("duurt te lang voor de korte ronde")
	}
	p := ChatWide
	lengte := len(bouwCQ(0)) - chatPreLen
	dip := lengte * 30 / 100
	tel := func(vlecht bool) int {
		oud := ChatVlecht
		ChatVlecht = vlecht
		defer func() { ChatVlecht = oud }()
		goed := 0
		for i := 0; i < 12; i++ {
			begin := chatPreLen + (lengte-dip)*i/12
			if _, blok := zendEnLees(p, bouwCQ(i), -6, begin, dip, int64(i+1)); blok {
				goed++
			}
		}
		return goed
	}
	achterElkaar, gevlochten := tel(false), tel(true)
	t.Logf("dip over 30%% van de burst: achter elkaar %d/12 compleet, gevlochten %d/12", achterElkaar, gevlochten)
	if gevlochten <= achterElkaar {
		t.Errorf("vlechten levert niets op: %d tegen %d", gevlochten, achterElkaar)
	}
	if gevlochten < 10 {
		t.Errorf("gevlochten haalde maar %d van de 12", gevlochten)
	}
}
