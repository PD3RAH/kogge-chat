// KOGGE Chat - chatmode voor de korte golf
// Copyright (c) 2026 Richard A. Hendriksen, PD3RAH
// Vrije software onder de MIT-licentie; zie het bestand LICENSE.

package main

import (
	"math"
	"testing"
	"time"
)

const lang = 10 * time.Second

func TestALCRegelingZaktNaarHetDoel(t *testing.T) {
	a := &alcRegeling{}
	niveau := 0.80
	// de set reageert: minder audio geeft minder ALC. Ruw model, maar het
	// gaat erom dat de regeling convergeert en niet gaat pendelen.
	alcVan := func(n float64) float64 {
		drempel := 0.35 // hieronder slaat de ALC niet uit
		if n <= drempel {
			return 0
		}
		return math.Min(130, (n-drempel)/drempel*120)
	}
	var laatsteUitleg string
	for ronde := 0; ronde < 25; ronde++ {
		piek := alcVan(niveau)
		nw, veranderd, uitleg := a.regel(niveau, piek, 40, 8, lang)
		if veranderd {
			laatsteUitleg = uitleg
		}
		niveau = nw
		if !veranderd && piek <= alcDoel && piek > 0 {
			t.Logf("rust na %d rondes op niveau %.0f%% met ALC %.0f%% (%s)",
				ronde, niveau*100, piek, laatsteUitleg)
			return
		}
	}
	t.Fatalf("niet tot rust gekomen; niveau %.2f, ALC %.0f%%", niveau, alcVan(niveau))
}

func TestALCRegelingRaaktGoedNiveauNietAan(t *testing.T) {
	a := &alcRegeling{}
	// alles tussen 35 % van het doel en het doel zelf is de rustband
	for _, piek := range []float64{alcDoel * 0.4, alcDoel * 0.7, alcDoel} {
		nw, veranderd, _ := a.regel(0.5, piek, 40, 8, lang)
		if veranderd || nw != 0.5 {
			t.Errorf("ALC %.0f%% zit goed, maar het niveau werd aangepast naar %.2f", piek, nw)
		}
	}
}

func TestALCRegelingNegeertKorteUitzending(t *testing.T) {
	a := &alcRegeling{}
	if _, veranderd, _ := a.regel(0.5, 120, 40, 8, 900*time.Millisecond); veranderd {
		t.Error("een uitzending van nog geen seconde mag niets veranderen")
	}
	if _, veranderd, _ := a.regel(0.5, 120, 40, 1, lang); veranderd {
		t.Error("één meting is te weinig om op te regelen")
	}
}

func TestALCRegelingGrotereStapAlsHetVerErnaastZit(t *testing.T) {
	a := &alcRegeling{}
	netTeHoog, verTeHoog := alcDoel*1.2, alcDoel*alcVeelTeHoog*2
	klein, _, _ := a.regel(0.5, netTeHoog, 40, 8, lang)
	a = &alcRegeling{}
	groot, _, _ := a.regel(0.5, verTeHoog, 40, 8, lang)
	if !(groot < klein) {
		t.Errorf("bij ALC %.0f%% moet de stap groter zijn dan bij %.0f%%: %.3f tegen %.3f",
			verTeHoog, netTeHoog, groot, klein)
	}
}

// Omhoog alleen als de ALC een paar keer achtereen helemaal stil bleef, en
// nooit voorbij vol niveau.
func TestALCRegelingGaatVoorzichtigOmhoog(t *testing.T) {
	a := &alcRegeling{}
	n, veranderd, _ := a.regel(0.3, 0, 40, 8, lang)
	if veranderd {
		t.Error("na één stille uitzending mag het niveau nog niet omhoog")
	}
	n, veranderd, _ = a.regel(n, 0, 40, 8, lang)
	if !veranderd || n <= 0.3 {
		t.Errorf("na twee stille uitzendingen hoort het niveau omhoog te gaan, kreeg %.3f", n)
	}
	a = &alcRegeling{}
	a.regel(1.0, 0, 40, 8, lang)
	if n, veranderd, _ := a.regel(1.0, 0, 40, 8, lang); veranderd || n > 1 {
		t.Errorf("op vol niveau mag er niets bij: %.3f", n)
	}
}

// Nooit onder de ondergrens, ook niet als de ALC vol blijft uitslaan.
func TestALCRegelingBlijftBovenDeOndergrens(t *testing.T) {
	a := &alcRegeling{}
	niveau := 1.0
	for i := 0; i < 50; i++ {
		niveau, _, _ = a.regel(niveau, 130, 40, 8, lang)
	}
	if niveau < alcMinNiveau-1e-9 {
		t.Errorf("niveau %.3f is onder de ondergrens %.3f gezakt", niveau, alcMinNiveau)
	}
}

// Dit is wat er in het echt misging: de meting lukte niet (de set meldde geen
// vermogen), de ALC las nul, en de regeling concludeerde dat er ruimte over
// was en zette het zendniveau OMHOOG - terwijl de ALC in werkelijkheid vol
// uitsloeg. Zonder vermogen telt een meting niet meer mee.
//
// Er zijn twee smaken, en die moeten uit elkaar gehouden worden:
//   - de set antwoordde nauwelijks: er is echt niets gemeten;
//   - de set antwoordde keurig, maar alles stond op nul: dat is QRP, en dan
//     is er niets kapot maar ook niets te regelen.
func TestALCRegelingGaatNietOmhoogZonderVermogen(t *testing.T) {
	for _, g := range []struct {
		naam     string
		metingen int
		wil      string
	}{
		{"weinig uitlezingen", 3, "nietgemeten"},
		{"keurige uitlezingen, alles nul (QRP)", 8, "qrp"},
	} {
		a := &alcRegeling{}
		niveau := 0.50
		for i := 0; i < 5; i++ {
			nw, veranderd, uitleg := a.regel(niveau, 0, 0, g.metingen, lang)
			if veranderd {
				t.Fatalf("%s: niveau ging van %.2f naar %.2f terwijl er niets te meten viel",
					g.naam, niveau, nw)
			}
			if uitleg != g.wil {
				t.Errorf("%s, ronde %d: uitleg %q, verwacht %q", g.naam, i, uitleg, g.wil)
			}
			niveau = nw
		}
		if niveau != 0.50 {
			t.Errorf("%s: niveau is %.2f, had 0,50 moeten blijven", g.naam, niveau)
		}
	}
}

// Met twee watt op een set van honderd staat de vermogensmeter rond de twee
// procent. Dat moet gewoon meetellen: het is laag, maar het is een meting.
func TestALCRegeltBijQRPMetMeterUitslag(t *testing.T) {
	a := &alcRegeling{}
	_, veranderd, uitleg := a.regel(1.0, 110, alcMinVermogen, 8, lang)
	if !veranderd || uitleg == "qrp" {
		t.Fatalf("bij een meetbare vermogensstand hoort de regeling gewoon te werken (%v, %q)",
			veranderd, uitleg)
	}
}

func TestGeenVermogenZaktNietTotNul(t *testing.T) {
	a := &alcRegeling{}
	n := 1.0
	for i := 0; i < 30; i++ {
		n, _, _ = a.regel(n, 110, 0, 6, 6*time.Second)
	}
	if n < alcGeenVermogenBodem-0.001 {
		t.Fatalf("zendniveau zakte naar %.2f terwijl de set geen vermogen meldt", n)
	}
	nieuw, veranderd, uitleg := a.regel(n, 110, 0, 6, 6*time.Second)
	if veranderd || nieuw != n {
		t.Fatalf("op de bodem hoort het niveau te blijven staan, werd %.2f", nieuw)
	}
	if uitleg != "welalcgeenvermogen" {
		t.Fatalf("uitleg %q, verwacht een melding over ALC zonder vermogen", uitleg)
	}
	// met gemeten vermogen regelt hij gewoon weer door
	if _, veranderd, _ := a.regel(n, 110, 40, 6, 6*time.Second); !veranderd {
		t.Fatal("met gemeten vermogen hoort een te hoge ALC het niveau wel omlaag te halen")
	}
}
