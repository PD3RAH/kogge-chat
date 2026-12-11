// KOGGE Chat - chatmode voor de korte golf
// Copyright (c) 2026 Richard A. Hendriksen, PD3RAH
// Vrije software onder de MIT-licentie; zie het bestand LICENSE.

package modem

import (
	"fmt"
	"testing"
)

var textSamples = []string{
	"Hallo Jan, hoor je mij goed?",
	"Bedankt voor het contact, 73!",
	"Mijn antenne is een delta loop voor 20 meter, gevoed met coax via een tuner.",
	"Hier is het vanavond helder weer, temperatuur rond de 8 graden. Hoe is het bij jou?",
	"Thanks for the QSO, your signal is 599 here with some QSB. 73 de PD3RAH",
	"CQ CQ de PD3RAH JO22 pse k",
	"Ik stuur zo een foto van de shack, even kijken of het pakketje aankomt.",
	"ok",
	"Zal ik overschakelen naar een hogere snelheid? De condities lijken nu prima te zijn.",
}

func TestTextCompress(t *testing.T) {
	totIn, totOut := 0, 0
	for _, s := range textSamples {
		c := CompressText(s)
		g := DecompressText(c, len(s))
		if g != s {
			t.Fatalf("mismatch:\n in: %q\nuit: %q", s, g)
		}
		totIn += len(s)
		totOut += len(c)
		fmt.Printf("%3d tekens -> %3d bytes (%.2f bit/teken)  %q\n", len(s), len(c), 8*float64(len(c))/float64(len(s)), s[:min(34, len(s))])
	}
	fmt.Printf("totaal: %d tekens -> %d bytes, gemiddeld %.2f bit/teken\n", totIn, totOut, 8*float64(totOut)/float64(totIn))
}
