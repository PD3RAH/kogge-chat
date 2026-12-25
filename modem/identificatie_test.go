package modem

import (
	"math"
	"strings"
	"testing"
)

// Identificatie tijdens en na een verbinding (review 25-12-2026): de volledige
// roepnaam gaat mee als de vorige te lang geleden is, en altijd na een DISC.

func verbondenPaar(t *testing.T) (a, b *ChatLink, ta, tb *[]string) {
	t.Helper()
	mk := func(call string, log *[]string) *ChatLink {
		cfg := DefaultChatConfig()
		cfg.MyCall, cfg.MyGrid = call, "JO22"
		cfg.Tune()
		l := NewChatLink(cfg)
		l.Events = func(e ChatEvent) {
			if e.Kind == "tx" {
				*log = append(*log, e.Text)
			}
		}
		return l
	}
	var la, lb []string
	a, b = mk("PA3TEST", &la), mk("PE1DEMO", &lb)
	a.state, b.state = StConnected, StConnected
	a.peer, a.peerHash, b.peer, b.peerHash = "PE1DEMO", b.myHash, "PA3TEST", a.myHash
	a.sess, b.sess = 5, 5
	return a, b, &la, &lb
}

func telScheidingen(syms []int) int {
	n := 0
	for _, s := range syms {
		if s == BurstScheiding {
			n++
		}
	}
	return n
}

func TestIdentificatieTijdensVerbinding(t *testing.T) {
	a, _, la, _ := verbondenPaar(t)
	a.laatsteID = 0
	// kort na de verbinding: geen extra identificatie
	a.SendText("73")
	a.Kick(10)
	if syms := a.Tick(10, false); syms == nil || telScheidingen(syms) != 0 {
		t.Fatalf("binnen het interval toch een identificatie: %v", *la)
	}
	// ruim vier en een halve minuut later: identificatie vooraf
	a.waiting, a.txArmed = false, false
	a.SendText("nog een regel")
	a.Kick(300)
	syms := a.Tick(300, false)
	if syms == nil || telScheidingen(syms) != 1 || !strings.HasPrefix((*la)[len(*la)-1], "ID + ") {
		t.Fatalf("geen identificatie na 300 s: %v", *la)
	}
	if a.laatsteID != 300 {
		t.Fatalf("laatsteID niet bijgewerkt: %.0f", a.laatsteID)
	}
}

func TestIdentificatieNaDisc(t *testing.T) {
	a, _, la, _ := verbondenPaar(t)
	a.laatsteID = 100
	a.Disconnect(110)
	syms := a.Tick(111, false)
	if syms == nil || telScheidingen(syms) != 1 || (*la)[len(*la)-1] != "DISC + ID" {
		t.Fatalf("DISC zonder identificatie erna: %v", *la)
	}
}

// Een uitzending met twee bursts: beide worden gevonden en gedecodeerd, de
// eerste is de CQ met de volledige roepnaam.
func TestTweeBurstsInEenUitzending(t *testing.T) {
	a, _, _, _ := verbondenPaar(t)
	a.Disconnect(0)
	syms := a.Tick(1, false)
	sig := ModulateChat(ChatWide, syms, 1000, FS, 0.7)
	verwacht := BurstDuur(ChatWide, syms) * FS
	if math.Abs(float64(len(sig))-verwacht) > 2*FS/ChatWide.Baud() {
		t.Fatalf("lengte %d monsters, verwacht ongeveer %.0f", len(sig), verwacht)
	}
	x := append(append(make([]float64, FS/2), sig...), make([]float64, FS/2)...)
	soorten := map[int]bool{}
	for _, c := range FindBursts(x, ChatWide, 500, 2000, 1.4, 8) {
		if b := DecodeBurst(x, ChatWide, c); b != nil {
			h := ParseAnyHdr(b.Hdr)
			soorten[h.Type] = true
			if h.Type == TypeCQ {
				if call, _ := parseIDBlock(b.Blocks[0]); call != "PA3TEST" {
					t.Fatalf("identificatie bevat %q", call)
				}
			}
		}
	}
	if !soorten[TypeDisc] || !soorten[TypeCQ] {
		t.Fatalf("niet beide bursts gedecodeerd: %v", soorten)
	}
}

func abs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

// Een identificatie die niet is uitgezonden (Stop, fout) telt niet: de
// volgende uitzending neemt hem opnieuw mee.
func TestIdentificatieNietUitgezondenTeltNiet(t *testing.T) {
	a, _, la, _ := verbondenPaar(t)
	a.laatsteID = 0
	a.SendText("eerste")
	a.Kick(300)
	if syms := a.Tick(300, false); telScheidingen(syms) != 1 {
		t.Fatalf("geen identificatie: %v", *la)
	}
	a.IDNietUitgezonden() // bijvoorbeeld Stop gedrukt
	if a.laatsteID != 0 {
		t.Fatalf("laatsteID niet hersteld: %.0f", a.laatsteID)
	}
	a.waiting, a.txArmed = false, false
	a.Kick(320)
	if syms := a.Tick(320, false); telScheidingen(syms) != 1 {
		t.Fatalf("na een niet-uitgezonden identificatie geen nieuwe: %v", *la)
	}
	a.IDUitgezonden()
	if a.laatsteID != 320 {
		t.Fatalf("laatsteID %.0f, verwacht 320", a.laatsteID)
	}
}

// Een testuitzending eindigt met een identificatie.
func TestTestuitzendingEindigtMetIdentificatie(t *testing.T) {
	cfg := DefaultChatConfig()
	cfg.MyCall, cfg.MyGrid = "PA3TEST", "JO22"
	cfg.Tune()
	l := NewChatLink(cfg)
	var tx []string
	l.Events = func(e ChatEvent) {
		if e.Kind == "tx" {
			tx = append(tx, e.Text)
		}
	}
	if err := l.StuurUitzending(PakProef("test 1 2 3"), "tekst", 0, 1, -1, true, 0); err != nil {
		t.Fatal(err)
	}
	now := 0.0
	for i := 0; i < 50 && l.State() != StIdle; i++ {
		now += 30
		l.Tick(now, false)
	}
	if len(tx) == 0 || tx[len(tx)-1] != "CQ" {
		t.Fatalf("testuitzending eindigt niet met een identificatie: %v", tx)
	}
}
