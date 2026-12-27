// KOGGE Chat - chatmode voor de korte golf
// Copyright (c) 2026 Richard A. Hendriksen, PD3RAH
// Vrije software onder de MIT-licentie; zie het bestand LICENSE.

package modem

import (
	"strings"
	"testing"
)

// stilPaar zijn twee stations die elkaars echte signaal horen. hoort zegt of een
// uitzending op dat moment aankomt.
type stilPaar struct {
	a, b    *ChatLink
	now     float64
	vrijOp  float64 // tot dan is het kanaal bezet
	tx      []string
	txOp    []float64
	hoort   func() bool
	bericht int
}

func nieuwStilPaar(t *testing.T) *stilPaar {
	t.Helper()
	p := &stilPaar{hoort: func() bool { return true }}
	mk := func(naam, call string) *ChatLink {
		c := DefaultChatConfig()
		c.MyCall, c.MyGrid, c.Profile = call, "JO22", ChatWide
		c.Tune()
		l := NewChatLink(c)
		l.Events = func(e ChatEvent) {
			switch e.Kind {
			case "tx":
				p.tx, p.txOp = append(p.tx, naam+" "+e.Text), append(p.txOp, p.now)
			case "message":
				p.bericht++
			}
		}
		return l
	}
	p.a, p.b = mk("A", "PA3TEST"), mk("B", "PE1DEMO")
	p.a.Connect("PE1DEMO", "JO21", 0)
	p.loop(60)
	if p.a.state != StConnected || p.b.state != StConnected {
		t.Fatal("geen verbinding")
	}
	return p
}

// loop laat de tijd zoveel seconden lopen, in stappen van een halve.
func (p *stilPaar) loop(sec float64) {
	for eind := p.now + sec; p.now < eind; p.now += 0.5 {
		for _, k := range [][2]*ChatLink{{p.a, p.b}, {p.b, p.a}} {
			s := k[0].Tick(p.now, p.now < p.vrijOp)
			if s == nil {
				continue
			}
			p.vrijOp = p.now + BurstDuur(ChatWide, s)
			if !p.hoort() {
				continue
			}
			x := make([]float64, 4000)
			x = append(append(x, ModulateChat(ChatWide, s, 1000, FS, 0.3)...), make([]float64, 4000)...)
			for _, c := range FindBursts(x, ChatWide, 250, 2500, 1.4, 4) {
				if u := DecodeBurst(x, ChatWide, c); u != nil {
					k[1].OnBurst(u, p.vrijOp)
				}
			}
		}
	}
}

func (p *stilPaar) vragen() (n int, tijden []float64) {
	for i, s := range p.tx {
		if strings.HasSuffix(s, "PING") {
			n++
			tijden = append(tijden, p.txOp[i])
		}
	}
	return n, tijden
}

// Gaat de afmelding verloren, dan sluit het andere station de verbinding zelf.
func TestGemisteAfmeldingSluitVerbinding(t *testing.T) {
	p := nieuwStilPaar(t)
	p.hoort = func() bool { return false }
	p.a.Disconnect(p.now)
	begin := p.now
	p.loop(9 * 60)
	if n, _ := p.vragen(); n != 0 || p.b.state != StConnected {
		t.Fatalf("te vroeg: na 9 minuten al %d keer gevraagd, toestand %d", n, p.b.state)
	}
	p.hoort = func() bool { return true } // A hoort de vraag, maar is niet meer verbonden
	for p.b.state != StIdle && p.now < begin+3600 {
		p.loop(1)
	}
	n, op := p.vragen()
	if p.b.state != StIdle || n != stilVragen {
		t.Fatalf("na %.0f s toestand %d, %d keer gevraagd", p.now-begin, p.b.state, n)
	}
	t.Logf("gesloten na %.0f s", p.now-begin)
	if p.now-begin > 16*60 {
		t.Errorf("sluiten duurde %.0f s", p.now-begin)
	}
	for i := 1; i < len(op); i++ {
		if op[i]-op[i-1] < stilTussen {
			t.Errorf("vragen maar %.0f s uit elkaar", op[i]-op[i-1])
		}
	}
	if s := p.a.state; s != StIdle {
		t.Errorf("de vraag heeft A weer verbonden (%d)", s)
	}
}

// Zijn beide stations er nog, dan blijft een stille verbinding staan, met
// hoogstens één vraag en één antwoord per tien minuten.
func TestStilleVerbindingBlijftStaan(t *testing.T) {
	p := nieuwStilPaar(t)
	voor := len(p.tx)
	p.loop(3 * 3600)
	if p.a.state != StConnected || p.b.state != StConnected {
		t.Fatalf("de verbinding is weg (%d, %d)", p.a.state, p.b.state)
	}
	n, _ := p.vragen()
	if n < 10 || n > 18 || len(p.tx)-voor != 2*n {
		t.Errorf("%d vragen, %d uitzendingen in drie uur: %v", n, len(p.tx)-voor, p.tx[voor:])
	}
	// eerst twee vragen die niet aankomen, dan een die wel aankomt
	weg := 2
	p.hoort = func() bool { weg--; return weg < 0 }
	p.loop(15 * 60)
	if p.a.state != StConnected || p.b.state != StConnected {
		t.Error("twee gemiste vragen verbreken de verbinding al")
	}
	// en een bericht werkt daarna gewoon
	if err := p.a.SendText("daar ben ik weer"); err != nil {
		t.Fatal(err)
	}
	p.a.Kick(p.now)
	p.loop(30)
	if p.bericht != 1 {
		t.Errorf("%d berichten ontvangen", p.bericht)
	}
}

// Wie een bericht verstuurt terwijl er gevraagd wordt, hoeft niet te wachten.
func TestBerichtTijdensVraag(t *testing.T) {
	p := nieuwStilPaar(t)
	p.hoort = func() bool { return false }
	for n := 0; n == 0; n, _ = p.vragen() {
		p.loop(1)
	}
	vrager := p.a
	if p.b.vraagt {
		vrager = p.b
	}
	for !vrager.txArmed { // de vraag bleef onbeantwoord, de volgende staat klaar
		p.loop(1)
	}
	p.hoort = func() bool { return true }
	if err := vrager.SendText("toch nog iets"); err != nil {
		t.Fatal(err)
	}
	vrager.Kick(p.now)
	p.loop(15)
	if p.bericht != 1 || vrager.vraagt {
		t.Fatalf("na 15 s %d berichten ontvangen, vraagt nog %v", p.bericht, vrager.vraagt)
	}
}
