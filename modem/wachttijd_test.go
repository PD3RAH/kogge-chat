// KOGGE Chat - chatmode voor de korte golf
// Copyright (c) 2026 Richard A. Hendriksen, PD3RAH
// Vrije software onder de MIT-licentie; zie het bestand LICENSE.

package modem

import "testing"

func wachtProef(t *testing.T) (*ChatLink, float64) {
	t.Helper()
	cfg := DefaultChatConfig()
	cfg.MyCall, cfg.MyGrid, cfg.Profile = "PA3TEST", "JO22", ChatNarrow
	cfg.Tune()
	l := NewChatLink(cfg)
	l.Connect("PE1DEMO", "", 0)
	syms := l.Tick(0, false)
	if syms == nil {
		t.Fatal("geen oproep")
	}
	return l, BurstDuur(cfg.Profile, syms)
}

// Een kanaal dat bezet blijft, mag het wachten op antwoord niet eindeloos
// verlengen: dan kwam er nooit een herhaling (26-12-2026).
func TestBezetKanaalVerlengtWachtenBegrensd(t *testing.T) {
	l, duur := wachtProef(t)
	grens := duur + l.Cfg.Timeout + 151
	now := 0.0
	for ; now < 600 && !l.Pending(now); now += 0.1 {
		if l.Tick(now, true) != nil {
			t.Fatal("gezonden op een bezet kanaal")
		}
	}
	if now > grens {
		t.Fatalf("herhaling pas na %.0f s klaargezet, wil uiterlijk %.0f s", now, grens)
	}
	if now < duur+150 {
		t.Fatalf("herhaling al na %.0f s; een lange burst van een ander moet kunnen aflopen", now)
	}
	// de herhaling gaat pas uit als het kanaal vrij is
	for i := 0; i < 50; i++ {
		now += 0.1
		if l.Tick(now, true) != nil {
			t.Fatal("herhaling gezonden op een bezet kanaal")
		}
	}
	if l.Tick(now+1, false) == nil {
		t.Fatal("kanaal vrij, maar geen herhaling")
	}
}

// Op een vrij kanaal telt de wachttijd vanaf het einde van de eigen
// uitzending, zodat het langste antwoord eerst af kan zijn.
func TestWachttijdNaEigenUitzending(t *testing.T) {
	l, duur := wachtProef(t)
	for now := 0.1; now < 200; now += 0.1 {
		if l.Tick(now, false) != nil {
			if now < duur+l.Cfg.Timeout-0.2 || now > duur+l.Cfg.Timeout+1 {
				t.Fatalf("herhaling na %.1f s, wil %.1f s", now, duur+l.Cfg.Timeout)
			}
			return
		}
	}
	t.Fatal("geen herhaling")
}
