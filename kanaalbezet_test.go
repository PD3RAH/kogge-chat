// KOGGE Chat - chatmode voor de korte golf
// Copyright (c) 2026 Richard A. Hendriksen, PD3RAH
// Vrije software onder de MIT-licentie; zie het bestand LICENSE.

package main

import (
	"math"
	"math/cmplx"
	"math/rand"
	"strings"
	"testing"

	"kogge/modem"
)

// setRuis: bandruis zoals een set die in USB-D afgeeft: vlak tussen lo en hi,
// daarbuiten 1 dB per 120 Hz zwakker (gemeten aan een IC-7300, 26-12-2026).
func setRuis(n int, lo, hi float64, r *rand.Rand) []float64 {
	nf := 1
	for nf < n {
		nf *= 2
	}
	x, o := make([]complex128, nf), make([]complex128, nf)
	for i := range x {
		x[i] = complex(r.NormFloat64(), 0)
	}
	plan := modem.FFTPlan(nf)
	plan.Transform(o, x)
	for i := range o {
		f := float64(min(i, nf-i)) * modem.FS / float64(nf)
		weg := max(lo-f, f-hi, 0) / 120
		if f < 200 || f > 2900 {
			weg += 50 // buiten het filter van de set
		}
		o[i] = cmplx.Conj(o[i] * complex(math.Pow(10, -weg/20), 0))
	}
	plan.Transform(x, o)
	uit := make([]float64, n)
	for i := range uit {
		uit[i] = real(x[i]) / float64(nf) * 0.05
	}
	return uit
}

func kanaalProef(t *testing.T, prof modem.ChatProfile, freq float64) (*Engine, *ChatEngine) {
	t.Helper()
	e := engineMetNepSet(t, &nepCATSet{})
	e.chat = NewChatEngine(e)
	e.mu.Lock()
	e.cfg.ChatFreq, e.cfg.Mode, e.cfg.MyCall, e.cfg.MyGrid = freq, prof.Name, "PA3TEST", "JO22"
	c := *e.cfg
	e.mu.Unlock()
	e.chat.Configure(&c)
	return e, e.chat
}

// bezetDeel: welk deel van de tijd meldt de meting het kanaal bezet?
func bezetDeel(e *Engine, c *ChatEngine, prof modem.ChatProfile, x []float64) float64 {
	bezet, n := 0, 0
	for k := modem.FS; k <= len(x); k += modem.FS / 10 {
		e.mu.Lock()
		copy(e.ring, x[k-modem.FS:k])
		e.total = modem.FS
		e.mu.Unlock()
		n++
		if c.senseChannel(prof) {
			bezet++
		}
	}
	return float64(bezet) / float64(n)
}

// Gewone bandruis gaf bij de meeste sets "kanaal bezet", want er werd
// vergeleken met het lege stuk boven het filter (26-12-2026).
func TestRuisIsGeenBezetKanaal(t *testing.T) {
	r := rand.New(rand.NewSource(1))
	for _, filter := range [][2]float64{{800, 2100}, {300, 2700}, {300, 2400}} {
		x := setRuis(40*modem.FS, filter[0], filter[1], r)
		for _, prof := range []modem.ChatProfile{modem.ChatWide, modem.ChatProfileByName("CHAT-M"), modem.ChatNarrow} {
			for _, f := range []float64{500, 1002, 1600, 1950} {
				e, c := kanaalProef(t, prof, f)
				if d := bezetDeel(e, c, prof, x); d > 0.01 {
					t.Errorf("%s op %.0f Hz, filter %v: ruis geeft %.0f%% van de tijd bezet", prof.Name, f, filter, 100*d)
				}
			}
		}
	}
}

// Een echt signaal op onze frequentie moet het zenden blijven tegenhouden, ook
// als er elders in de band een veel sterker station zit.
func TestSignaalIsBezetKanaal(t *testing.T) {
	r := rand.New(rand.NewSource(2))
	for _, prof := range []modem.ChatProfile{modem.ChatWide, modem.ChatProfileByName("CHAT-M"), modem.ChatNarrow} {
		syms := make([]int, int(20*prof.Baud()))
		for i := range syms {
			syms[i] = r.Intn(4)
		}
		for _, buur := range []bool{false, true} {
			x := setRuis(18*modem.FS, 800, 2100, r)
			ruisV := 0.0
			for _, v := range x {
				ruisV += v * v
			}
			ruisV /= float64(len(x))
			// in de eigen band ongeveer even sterk als de ruis plus 3 dB
			amp := math.Sqrt(2 * 2 * ruisV * prof.Bandwidth() / 2000)
			sig := modem.ModulateChat(prof, syms, 1002, modem.FS, amp)
			ander := modem.ModulateChat(prof, syms, 1900, modem.FS, 20*amp)
			for i := range x {
				x[i] += sig[i]
				if buur {
					x[i] += ander[i]
				}
			}
			e, c := kanaalProef(t, prof, 1002)
			if d := bezetDeel(e, c, prof, x); d < 0.97 {
				t.Errorf("%s (sterke buur: %v): signaal geeft maar %.0f%% van de tijd bezet", prof.Name, buur, 100*d)
			}
		}
	}
}

// Een KOGGE-burst waarvan de kop al gelezen is, houdt het kanaal bezet tot hij
// af is, ook als hij te zwak is voor de meting. Alleen op onze frequentie.
func TestBurstOnderwegHoudtKanaalBezet(t *testing.T) {
	prof := modem.ChatNarrow
	e, c := kanaalProef(t, prof, 1000)
	e.mu.Lock()
	e.total = 100000
	e.mu.Unlock()
	for _, g := range []struct {
		p   pendingBurst
		wil bool
	}{
		{pendingBurst{freq: 1010, endAt: 200000}, true},
		{pendingBurst{freq: 1010, endAt: 90000}, true}, // binnen, maar nog niet gedecodeerd
		{pendingBurst{freq: 1010, endAt: 200000, done: true}, false},
		{pendingBurst{freq: 1010, endAt: -1}, false},
		{pendingBurst{freq: 1600, endAt: 200000}, false},
	} {
		c.pend = []*pendingBurst{&g.p}
		if b := c.burstOnderweg(prof); b != g.wil {
			t.Errorf("burst op %.0f Hz, einde %d: bezet=%v, wil %v", g.p.freq, g.p.endAt, b, g.wil)
		}
	}
}

// En dat alles samen: een oproep zonder antwoord wordt in gewone bandruis
// herhaald en daarna opgegeven. Eerder bleef "verbinden met ..." voorgoed staan.
func TestOproepZonderAntwoordHerhaaltEnStopt(t *testing.T) {
	prof := modem.ChatNarrow
	x := setRuis(120*modem.FS, 800, 2100, rand.New(rand.NewSource(3)))
	e, c := kanaalProef(t, prof, 1002)
	var gemeld []string
	c.mu.Lock()
	c.link.Events = func(ev modem.ChatEvent) { gemeld = append(gemeld, ev.Kind+" "+ev.Text) }
	c.link.Connect("PE1DEMO", "", 0)
	c.mu.Unlock()
	oproepen, klaar := 0, 0.0
	zendTot := 0.0
	for now := 1.0; now < 900; now += 0.1 {
		k := modem.FS + int(now*modem.FS)%(len(x)-modem.FS)
		e.mu.Lock()
		copy(e.ring, x[k-modem.FS:k])
		e.total = modem.FS
		e.mu.Unlock()
		syms, _ := c.volgendeBurst(now, c.senseChannel(prof) || now < zendTot)
		if syms != nil {
			oproepen++
			zendTot = now + modem.BurstDuur(prof, syms) + 0.7
		}
		if st, _ := c.Toestand(); st == "vrij" {
			klaar = now
			break
		}
	}
	if oproepen < 5 || klaar == 0 {
		t.Fatalf("%d oproepen, gestopt na %.0f s (0 = nooit); gemeld: %s", oproepen, klaar, strings.Join(gemeld, " / "))
	}
	t.Logf("%d oproepen, opgegeven na %.0f s", oproepen, klaar)
}
