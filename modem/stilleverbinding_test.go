// KOGGE Chat - chatmode voor de korte golf
// Copyright (c) 2026 Richard A. Hendriksen, PD3RAH
// Vrije software onder de MIT-licentie; zie het bestand LICENSE.

package modem

import (
	"math/rand"
	"testing"
)

// Twee verbonden stations zonder berichten zenden na het opzetten niets meer
// (19-12-2026: ze stuurden elkaar elke 2,4 s een bevestiging, eindeloos).
func TestStilleVerbindingZendtNiet(t *testing.T) {
	prof := ChatProfileByName("CHAT-W")
	rng := rand.New(rand.NewSource(3))
	mk := func(call string) *simSt {
		cfg := DefaultChatConfig()
		cfg.MyCall, cfg.MyGrid, cfg.Profile = call, "JO22", prof
		cfg.Tune()
		return &simSt{name: call, link: NewChatLink(cfg), freq: 1000}
	}
	a, b := mk("PA3TEST"), mk("PE1DEMO")
	sts := []*simSt{a, b}
	var pkts []simPkt
	tnow := 0.0
	a.link.Connect("PE1DEMO", "", tnow)
	per := map[string]int{}
	for tnow < 300 {
		busy := false
		for _, s := range sts {
			if tnow < s.busyUntil {
				busy = true
			}
		}
		for i, s := range sts {
			if tnow < s.busyUntil {
				continue
			}
			if syms := s.link.Tick(tnow, busy); syms != nil {
				dur := float64(len(syms)) / prof.Baud()
				audio, _ := simChan(prof, syms, s.freq, 0, rng, false)
				pkts = append(pkts, simPkt{at: tnow + dur + 0.15, audio: audio, from: i, sent: tnow, end: tnow + dur})
				s.busyUntil = tnow + dur
				per[s.name]++
				_ = 0
			}
		}
		rest := pkts[:0]
		for _, p := range pkts {
			if p.at > tnow {
				rest = append(rest, p)
				continue
			}
			rx := sts[1-p.from]
			if rx.busyUntil > p.sent {
				continue
			}
			for _, c := range FindBursts(p.audio, prof, 500, 2000, 1.4, 4) {
				if bu := DecodeBurst(p.audio, prof, c); bu != nil {
					rx.link.OnBurst(bu, tnow)
					break
				}
			}
		}
		pkts = rest
		tnow += 0.1
	}
	t.Logf("bursts in 300 s zonder berichten: %v", per)
	if a.link.State() != StConnected || b.link.State() != StConnected {
		t.Fatalf("verbinding niet meer open: %d %d", a.link.State(), b.link.State())
	}
	if per["PA3TEST"]+per["PE1DEMO"] > 4 {
		t.Fatalf("te veel bursts zonder berichten: %v", per)
	}
}
