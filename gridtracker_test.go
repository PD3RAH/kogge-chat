package main

import (
	"testing"
	"time"
)

// Stuurt één van elk bericht naar een luisteraar, zodat de opbouw van de
// pakketten met een echte ontvanger na te kijken is.
func TestGridTrackerPakketten(t *testing.T) {
	g := NewGridTracker()
	g.Zet(true, "127.0.0.1", 12238, "KOGGE")
	if !g.Aan() {
		t.Fatal("verbinding niet open: " + g.Fout())
	}
	defer g.Sluit()
	g.StuurHartbit()
	g.StuurStatus(14083000, "KOGGE CHAT-N", "G0ABC", "PD3RAH", "JO22ns", "IO91wm", 1000, 1000, true, true, "CQ PD3RAH JO22")
	g.StuurDecode(time.Date(2026, 11, 27, 14, 35, 7, 0, time.UTC), -14, 0.2, 1420, "CQ G0ABC IO91")
	g.StuurGelogd(time.Date(2026, 11, 27, 14, 30, 0, 0, time.UTC), time.Date(2026, 11, 27, 14, 35, 0, 0, time.UTC),
		"G0ABC", "IO91wm", 14083711, "KOGGE CHAT-N", "-12", "-14", "PD3RAH", "JO22ns")
	time.Sleep(300 * time.Millisecond)
}
