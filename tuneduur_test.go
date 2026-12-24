// KOGGE Chat - chatmode voor de korte golf
// Copyright (c) 2026 Richard A. Hendriksen, PD3RAH
// Vrije software onder de MIT-licentie; zie het bestand LICENSE.

package main

import (
	"encoding/json"
	"kogge/modem"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// De ingestelde Tune-duur wordt gebruikt, en buiten de grenzen bijgesteld.
func TestTuneDuur(t *testing.T) {
	for in, wil := range map[int]int{0: 15, 1: 3, 5: 5, 30: 30, 500: 120} {
		if uit := clampTuneSec(in); uit != wil {
			t.Errorf("clampTuneSec(%d) = %d, wil %d", in, uit, wil)
		}
	}
	n := &nepCATSet{}
	e := engineMetNepSet(t, n)
	e.aout = &nepUit{}
	e.mu.Lock()
	e.cfg.TuneSec = 5
	e.mu.Unlock()
	e.Tune(true)
	e.mu.Lock()
	duur := e.txDuur
	e.mu.Unlock()
	if duur != 5*time.Second {
		t.Fatalf("Tune-duur %v, wil 5s", duur)
	}
	// uitzetten: de zender moet direct los, zonder nawerking
	time.Sleep(100 * time.Millisecond)
	t0 := time.Now()
	e.Tune(false)
	for e.zendBezig() && time.Since(t0) < 2*time.Second {
		time.Sleep(5 * time.Millisecond)
	}
	if e.zendBezig() || n.zendt() {
		t.Fatal("na Tune uit zendt de set nog")
	}
	if d := time.Since(t0); d > 500*time.Millisecond {
		t.Fatalf("Tune uit duurde %v", d)
	}
}

// Band en dial wisselen mag niet zolang er gezonden wordt (relais en tuner
// zouden onder vermogen schakelen); daarna weer wel.
func TestGeenBandwisselTijdensZenden(t *testing.T) {
	n := &nepCATSet{}
	e := engineMetNepSet(t, n)
	e.aout = &nepUit{}
	e.mu.Lock()
	e.cfg.TuneSec = 5
	band := e.cfg.Band
	e.mu.Unlock()
	e.Tune(true)
	time.Sleep(50 * time.Millisecond)
	if res := handleCmd(e, "band", 0, false, 0, 0, "20m", nil); res != errNietTijdensZenden {
		t.Fatalf("band tijdens Tune: %q", res)
	}
	if res := handleCmd(e, "dial", 0, false, 0, 14_090_000, "", nil); res != errNietTijdensZenden {
		t.Fatalf("dial tijdens Tune: %q", res)
	}
	e.mu.Lock()
	nu := e.cfg.Band
	e.mu.Unlock()
	if nu != band {
		t.Fatalf("band veranderde tijdens zenden: %s -> %s", band, nu)
	}
	n.mu.Lock()
	logKopie := append([]string(nil), n.log...)
	n.mu.Unlock()
	for _, x := range logKopie {
		if x == "freq" {
			t.Fatalf("frequentie naar de set gestuurd tijdens zenden: %v", logKopie)
		}
	}
	if vertaalMelding("en", errNietTijdensZenden) == errNietTijdensZenden {
		t.Fatal("melding niet vertaald")
	}
	e.Tune(false)
	for e.zendBezig() {
		time.Sleep(5 * time.Millisecond)
	}
	if res := handleCmd(e, "band", 0, false, 0, 0, "20m", nil); res != "" {
		t.Fatalf("band na het zenden geweigerd: %q", res)
	}
}

// De aftelling op het scherm: hele seconden, naar boven afgerond, nooit negatief.
func TestWachtNog(t *testing.T) {
	if wachtNog(false, time.Now().Add(10*time.Second)) != 0 {
		t.Fatal("aftelling zonder wachten")
	}
	if n := wachtNog(true, time.Now().Add(12500*time.Millisecond)); n != 13 {
		t.Fatalf("12,5 s gaf %d", n)
	}
	if wachtNog(true, time.Now().Add(-time.Second)) != 0 {
		t.Fatal("negatieve aftelling")
	}
}

// Stop TX tijdens een proefuitzending met herhalingen stopt de hele
// uitzending, niet alleen de lopende burst.
func TestStopStoptProefuitzending(t *testing.T) {
	n := &nepCATSet{}
	e := engineMetNepSet(t, n)
	e.chat = NewChatEngine(e)
	e.mu.Lock()
	c := *e.cfg
	e.mu.Unlock()
	e.chat.Configure(&c)
	if err := e.chat.Proefuitzending("PROEF PA3TEST", 2, 2, false); err != nil {
		t.Fatal(err)
	}
	if st, _ := e.chat.Toestand(); st != "uitzenden" {
		t.Fatalf("toestand na starten: %s", st)
	}
	e.Halt()
	if st, _ := e.chat.Toestand(); st != "vrij" {
		t.Fatalf("na Stop TX nog: %s", st)
	}
}

// Het kanaal wordt beluisterd waar we gaan zenden: bij een verbinding op de
// frequentie van het tegenstation, niet op de ingestelde chatfrequentie.
func TestKanaalOpTegenstationFrequentie(t *testing.T) {
	n := &nepCATSet{}
	e := engineMetNepSet(t, n)
	e.chat = NewChatEngine(e)
	e.mu.Lock()
	e.cfg.ChatFreq = 900
	c := *e.cfg
	for i := 0; i < senseNF*2; i++ {
		e.ring[i%ringLen] = 0.5*math.Sin(2*math.Pi*1725*float64(i)/float64(modem.FS)) + 0.001*math.Sin(float64(i)*7.1)
	}
	e.total = int64(senseNF * 2)
	e.mu.Unlock()
	e.chat.Configure(&c)
	prof := modem.ChatProfileByName("CHAT-W")
	if e.chat.senseChannel(prof) {
		t.Fatal("zonder verbinding: kanaal op 900 Hz bezet gemeld door een toon op 1725 Hz")
	}
	e.chat.mu.Lock()
	e.chat.link.Connect("PE1DEMO", "", 0)
	e.chat.link.PeerFreq = 1700
	e.chat.mu.Unlock()
	if !e.chat.senseChannel(prof) {
		t.Fatal("verbinding op 1700 Hz: sterke toon op 1725 Hz niet gezien")
	}
}

// Verbreken gaat uit op de frequentie van het gesprek, niet op de ingestelde.
func TestDiscOpGespreksfrequentie(t *testing.T) {
	e := engineMetNepSet(t, &nepCATSet{})
	e.chat = NewChatEngine(e)
	e.mu.Lock()
	e.cfg.ChatFreq = 900
	c := *e.cfg
	e.mu.Unlock()
	e.chat.Configure(&c)
	e.chat.mu.Lock()
	e.chat.link.Connect("PE1DEMO", "", 0)
	e.chat.link.PeerFreq = 1500
	e.chat.link.Disconnect(0)
	e.chat.mu.Unlock()
	var syms []int
	var f0 float64
	for now := 0.0; now < 5 && syms == nil; now += 0.1 {
		syms, f0 = e.chat.volgendeBurst(now, false)
	}
	if syms == nil {
		t.Fatal("geen DISC-burst")
	}
	if f0 != 1500 {
		t.Fatalf("DISC op %.0f Hz, wil 1500", f0)
	}
}

// Een afspraak die niet bewaard kon worden, wordt niet als gelukt gemeld.
func TestSkedsOpslaanFoutGemeld(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("HOME", tmp)
	t.Setenv("XDG_CONFIG_HOME", tmp)
	t.Setenv("APPDATA", tmp)
	// een map op de plek van het bestand: wegschrijven moet mislukken
	if err := os.MkdirAll(filepath.Join(appDir(), "skeds.json", "x"), 0o755); err != nil {
		t.Fatal(err)
	}
	e := engineMetNepSet(t, &nepCATSet{})
	url, err := startServer(e, e.hub, 0)
	if err != nil {
		t.Fatal(err)
	}
	res, err := http.Post(url+"api/skeds", "application/json", strings.NewReader(`{"skeds":[{"call":"PE1DEMO"}]}`))
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	var j map[string]any
	json.NewDecoder(res.Body).Decode(&j)
	if j["ok"] != false {
		t.Fatalf("mislukte opslag gemeld als %v", j)
	}
}

// Laat de set het loslaten niet bevestigen, dan meldt de zendbewaking geen
// "losgelaten" maar alarm, en probeert ze het snel opnieuw.
func TestZendbewakingMeldtNietLosgelatenBijFout(t *testing.T) {
	n := &nepCATSet{}
	e := engineMetNepSet(t, n)
	if err := e.rig.PTT(true); err != nil {
		t.Fatal(err)
	}
	n.mu.Lock()
	n.uitFaalt = true
	n.mu.Unlock()
	var meldingen []string
	ch := make(chan []byte, 64)
	e.hub.mu.Lock()
	e.hub.clients[ch] = &hubKlant{stop: make(chan struct{})}
	e.hub.mu.Unlock()
	t0 := time.Now()
	e.zendBewaking(t0)
	e.zendBewaking(t0.Add(7 * time.Minute))
	for len(ch) > 0 {
		meldingen = append(meldingen, string(<-ch))
	}
	alles := strings.Join(meldingen, "\n")
	if strings.Contains(alles, "is losgelaten") {
		t.Fatalf("meldde losgelaten terwijl de set nog zendt: %s", alles)
	}
	if !strings.Contains(alles, "bevestigt het loslaten niet") {
		t.Fatalf("geen alarm: %s", alles)
	}
	if e.zendSinds.IsZero() {
		t.Fatal("zendbewaking probeert het niet opnieuw")
	}
}
