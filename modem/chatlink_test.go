// KOGGE Chat - chatmode voor de korte golf
// Copyright (c) 2026 Richard A. Hendriksen, PD3RAH
// Vrije software onder de MIT-licentie; zie het bestand LICENSE.

package modem

import (
	"fmt"
	"math"
	"math/rand"
	"os"
	"testing"
)

// simChan maakt audio van een burst met ruis op het gegeven SNR (2500 Hz).
// wattersonChat: twee Rayleigh-paden met gegeven vertraging (ms) en spreiding (Hz).
func wattersonChat(prof ChatProfile, syms []int, f0 float64, delayMs, spread float64, rng *rand.Rand) []float64 {
	nsps := prof.NSPS
	n := len(syms) * nsps
	ph := make([]float64, n)
	baud := prof.Baud()
	phase := 0.0
	L := float64(nsps) * TransFrac
	for i := 0; i < n; i++ {
		k := i / nsps
		f := f0 + float64(syms[k])*baud
		pos := float64(i - k*nsps)
		if pos < L/2 && k > 0 {
			u := (pos + L/2) / L
			fp := f0 + float64(syms[k-1])*baud
			f = fp + (f-fp)*rcStep(u)
		} else if pos >= float64(nsps)-L/2 && k < len(syms)-1 {
			u := (pos - (float64(nsps) - L/2)) / L
			fn := f0 + float64(syms[k+1])*baud
			f = f + (fn-f)*rcStep(u)
		}
		phase += 2 * math.Pi * f / FS
		ph[i] = phase
	}
	d := int(delayMs * 1e-3 * FS)
	out := make([]float64, n+d)
	const NP = 24
	for path := 0; path < 2; path++ {
		var fr, th [NP]float64
		for i := 0; i < NP; i++ {
			fr[i] = rng.NormFloat64() * spread / 2
			th[i] = rng.Float64() * 2 * math.Pi
		}
		off := path * d
		sc := 1 / math.Sqrt(2*NP)
		for i, p := range ph {
			t := float64(i) / FS
			var gr, gi float64
			for k := 0; k < NP; k++ {
				a := 2*math.Pi*fr[k]*t + th[k]
				gr += math.Cos(a)
				gi += math.Sin(a)
			}
			out[off+i] += sc * (gr*math.Sin(p) + gi*math.Cos(p))
		}
	}
	return out
}

func simChan(prof ChatProfile, syms []int, f0, snr float64, rng *rand.Rand, fade bool) ([]float64, int) {
	sig := ModulateChat(prof, syms, f0, FS, 1)
	if os.Getenv("WATT") != "" {
		var dm, sp float64
		fmt.Sscanf(os.Getenv("WATT"), "%f:%f", &dm, &sp)
		sig = wattersonChat(prof, syms, f0, dm, sp, rng)
		fade = false
	}
	lead := int(0.6 * FS)
	x := make([]float64, lead+len(sig)+int(0.6*FS))
	if fade {
		// trage amplitudevariatie (QSB): depth dB diep, 0,1 Hz
		depth := 6.0
		fmt.Sscan(os.Getenv("DEPTH"), &depth)
		lo := math.Pow(10, -depth/20)
		ph := rng.Float64() * 6.28
		for i := range sig {
			g := (1+lo)/2 + (1-lo)/2*math.Sin(2*math.Pi*0.1*float64(i)/FS+ph)
			x[lead+i] = sig[i] * g
		}
	} else {
		copy(x[lead:], sig)
	}
	sigma := math.Sqrt(0.5 / (math.Pow(10, snr/10) * 2500 / 6000))
	for i := range x {
		x[i] += rng.NormFloat64() * sigma
	}
	return x, lead
}

type simSt struct {
	name      string
	link      *ChatLink
	busyUntil float64
	freq      float64
	events    []ChatEvent
	msgs      []*ChatMessage
}

type simPkt struct {
	at    float64
	audio []float64
	from  int
	sent  float64 // tijd waarop de burst begon
	end   float64
}

func TestChatConversation(t *testing.T) {
	if os.Getenv("CONV") == "" {
		t.Skip()
	}
	snr := -6.0
	fmt.Sscan(os.Getenv("SNR"), &snr)
	fade := os.Getenv("FADE") != ""
	prof := ChatProfileByName(os.Getenv("PROF"))
	if os.Getenv("LANGEKOP") != "" {
		oud := ChatKortKop
		ChatKortKop = false
		defer func() { ChatKortKop = oud }()
	}
	rng := rand.New(rand.NewSource(11))
	if v := os.Getenv("IDINT"); v != "" {
		oud := IDInterval
		fmt.Sscan(v, &IDInterval)
		defer func() { IDInterval = oud }()
	}

	mk := func(call, grid string) *simSt {
		cfg := DefaultChatConfig()
		cfg.MyCall, cfg.MyGrid, cfg.Profile = call, grid, prof
		cfg.Tune()
		s := &simSt{name: call, link: NewChatLink(cfg), freq: 1000}
		s.link.Events = func(e ChatEvent) {
			s.events = append(s.events, e)
			if e.Kind == "message" {
				s.msgs = append(s.msgs, e.Message)
			}
		}
		return s
	}
	a := mk("PD3RAH", "JO22")
	b := mk("QA1ABC", "JO21")
	sts := []*simSt{a, b}

	var pkts []simPkt
	tnow := 0.0
	step := 0.1
	a.link.Connect("QA1ABC", "", tnow)

	textSent := false
	derdeSent := false
	replySent := false
	logLine := func(who, s string) {
		if os.Getenv("VERBOSE") != "" {
			fmt.Printf("%6.1fs %-8s %s\n", tnow, who, s)
		}
	}
	for _, s := range sts {
		st := s
		old := st.link.Events
		st.link.Events = func(e ChatEvent) {
			old(e)
			if e.Kind != "progress" {
				txt := e.Text
				if e.Message != nil {
					if e.Message.Kind == MsgText {
						txt = "BERICHT: " + e.Message.Text
					} else {
						txt = fmt.Sprintf("FOTO %dx%d%s", e.Message.ImgSize.W, e.Message.ImgSize.H,
							map[bool]string{true: " (deels)"}[e.Message.Partial])
					}
				}
				logLine(st.name, e.Kind+" "+txt)
			}
		}
	}

	maxT := 900.0
	for tnow < maxT {
		// kanaal bezet? (carrier sense: hoort de ander zenden)
		chanBusy := false
		for _, s := range sts {
			if tnow < s.busyUntil {
				chanBusy = true
			}
		}
		for i, s := range sts {
			if tnow < s.busyUntil {
				continue
			}
			busy := chanBusy
			if syms := s.link.Tick(tnow, busy); syms != nil {
				dur := BurstDuur(prof, syms)
				audio, lead := simChan(prof, syms, s.freq, snr, rng, fade)
				_ = lead
				other := 1 - i
				pkts = append(pkts, simPkt{at: tnow + dur + 0.15, audio: audio, from: i,
					sent: tnow, end: tnow + dur})
				s.busyUntil = tnow + dur
				_ = other
			}
		}
		// aangekomen bursts verwerken
		rest := pkts[:0]
		for _, p := range pkts {
			if p.at > tnow {
				rest = append(rest, p)
				continue
			}
			rx := sts[1-p.from]
			// als de ontvanger zelf zond tijdens de burst: gemist
			if rx.busyUntil > p.sent {
				continue
			}
			// één uitzending kan twee bursts bevatten (identificatie + data):
			// elke gedecodeerde burst één keer doorgeven
			cands := FindBursts(p.audio, prof, 500, 2000, 1.4, 8)
			var gehad []int
			for _, c := range cands {
				dubbel := false
				for _, g := range gehad {
					if abs(c.Start-g) < int(2*FS/prof.Baud()) {
						dubbel = true
					}
				}
				if dubbel {
					continue
				}
				if bu := DecodeBurst(p.audio, prof, c); bu != nil {
					gehad = append(gehad, c.Start)
					rx.link.OnBurst(bu, tnow)
				}
			}
		}
		pkts = rest

		// scenario
		if a.link.State() == StConnected && !textSent {
			textSent = true
			a.link.SendText("Hallo Jan, hoor je mij goed? Ik probeer de nieuwe chatmodus uit.")
			a.link.Kick(tnow)
			logLine(a.name, ">> tekst klaargezet")
		}
		if len(b.msgs) == 1 && !replySent {
			replySent = true
			b.link.SendText("Ja prima leesbaar hier, goed signaal. Wat voor set gebruik je?")
			b.link.Kick(tnow)
			logLine(b.name, ">> antwoord klaargezet")
		}
		if len(a.msgs) == 1 && !derdeSent {
			derdeSent = true
			a.link.SendText("Prima, hier 20 watt in een delta loop. Hoe is het weer bij jou?")
			a.link.Kick(tnow)
			logLine(a.name, ">> derde regel klaargezet")
		}
		if derdeSent && len(b.msgs) >= 2 && !b.link.Sending() && !a.link.Sending() {
			break
		}
		tnow += step
	}
	fmt.Printf("\n%s op %.0f dB (fading=%v): klaar na %.0f s\n", prof.Name, snr, fade, tnow)
	for _, s := range sts {
		fmt.Printf("  %s ontving %d berichten:\n", s.name, len(s.msgs))
		for _, m := range s.msgs {
			if m.Kind == MsgText {
				fmt.Printf("    tekst: %q\n", m.Text)
			} else {
				fmt.Printf("    foto %dx%d, onvolledig=%v\n", m.ImgSize.W, m.ImgSize.H, m.Partial)
			}
		}
	}
	if len(b.msgs) < 2 || len(a.msgs) < 1 {
		t.Fatalf("gesprek niet voltooid")
	}
	if b.msgs[0].Text != "Hallo Jan, hoor je mij goed? Ik probeer de nieuwe chatmodus uit." {
		t.Fatalf("tekst fout: %q", b.msgs[0].Text)
	}
	if b.msgs[1].Text != "Prima, hier 20 watt in een delta loop. Hoe is het weer bij jou?" {
		t.Fatalf("derde regel fout: %q", b.msgs[1].Text)
	}
}
