package main

import (
	"os"
	"regexp"
	"strconv"
	"testing"
)

// TestALCDoelOnderWaarschuwing bewaakt dat het doel van de Auto-ALC onder de
// drempel blijft waarop het scherm waarschuwt dat de ALC uitslaat. Staat het
// doel erboven, dan meldt het programma een fout terwijl de regeling precies
// doet wat hij moet (zo was het tot 3.2.6: doel 25 %, waarschuwing bij 15 %).
func TestALCDoelOnderWaarschuwing(t *testing.T) {
	b, err := os.ReadFile("ui/app.js")
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile(`if \(alc > ([0-9.]+)\)`).FindSubmatch(b)
	if m == nil {
		t.Fatal("waarschuwingsdrempel voor de ALC niet gevonden in ui/app.js")
	}
	drempel, _ := strconv.ParseFloat(string(m[1]), 64)
	if alcDoel >= drempel {
		t.Fatalf("alcDoel %.0f %% ligt niet onder de waarschuwingsdrempel %.0f %%", alcDoel, drempel)
	}
	// en met wat ruimte: een enkele meting net boven het doel mag de
	// waarschuwing nog niet laten afgaan
	if alcDoel*1.3 > drempel {
		t.Fatalf("alcDoel %.0f %% zit te dicht onder de drempel %.0f %%", alcDoel, drempel)
	}
}
