// KOGGE Chat - chatmode voor de korte golf
// Copyright (c) 2026 Richard A. Hendriksen, PD3RAH
// Vrije software onder de MIT-licentie; zie het bestand LICENSE.

package main

import (
	"math"
	"math/rand"
	"slices"
	"testing"

	"kogge/modem"
)

// nieuweZending legt een stopkanaal vast zoals Tune en transmitGen dat doen.
func nieuweZending(e *Engine) chan struct{} {
	stop := make(chan struct{})
	e.mu.Lock()
	e.txStop = stop
	e.mu.Unlock()
	return stop
}

// Demo aanzetten terwijl er na de Stop net een nieuwe uitzending begon: de
// poort ging dicht met de PTT nog aan, en dan is de set niet meer los te
// krijgen (review 26-12-2026).
func TestDemoAanLaatPTTLosVoorSluiten(t *testing.T) {
	n := &nepCATSet{}
	e := engineMetNepSet(t, n)
	stop := nieuweZending(e)
	if aan, err := e.zetPTTAan(stop); !aan || err != nil {
		t.Fatalf("PTT aan: %v %v", aan, err)
	}
	e.mu.Lock()
	e.cfg.DemoMode = true
	e.mu.Unlock()
	e.applyConfig()
	defer e.ain.Stop()
	if n.zendt() {
		t.Error("de CAT-poort is dicht terwijl de set nog zendt")
	}
	uit, dicht := slices.Index(n.log, "ptt-uit"), slices.Index(n.log, "close")
	if uit < 0 || dicht < uit {
		t.Errorf("volgorde: %v; wil ptt-uit vóór close", n.log)
	}
	select {
	case <-stop:
	default:
		t.Error("de uitzending loopt door op de echte audio-uitgang")
	}
}

// Bevestigt de set het loslaten niet, dan blijft de poort ook bij de demo
// open: het is de enige weg om hem nog op ontvangst te krijgen. En in de demo
// gaat de PTT van de echte set nooit aan.
func TestDemoMetHaperendeSet(t *testing.T) {
	n := &nepCATSet{}
	e := engineMetNepSet(t, n)
	if aan, err := e.zetPTTAan(nieuweZending(e)); !aan || err != nil {
		t.Fatalf("PTT aan: %v %v", aan, err)
	}
	n.mu.Lock()
	n.uitFaalt = true
	n.mu.Unlock()
	e.mu.Lock()
	e.cfg.DemoMode = true
	e.mu.Unlock()
	e.applyConfig()
	defer e.ain.Stop()
	if n.dicht {
		t.Fatal("de poort is gesloten terwijl de set het loslaten niet bevestigde")
	}
	n.mu.Lock()
	n.uitFaalt = false
	n.mu.Unlock()
	e.Halt()
	if n.zendt() {
		t.Fatal("een tweede Stop laat de set niet los")
	}
	if aan, err := e.zetPTTAan(nieuweZending(e)); !aan || err != nil {
		t.Errorf("zenden in de demo: %v %v", aan, err)
	}
	if n.zendt() {
		t.Error("de demo zet de echte set op zenden")
	}
}

// Poort vrijmaken terwijl er steeds nieuwe uitzendingen beginnen: nooit een
// gesloten poort met de PTT aan. Op de oude code ging dit eens per paar duizend
// rondes mis; TestSluitVeilig hieronder toont het zonder toeval.
func TestPoortVrijNooitMetPTTAan(t *testing.T) {
	for i := 0; i < 500; i++ {
		n := &nepCATSet{}
		e := engineMetNepSet(t, n)
		klaar, weg := make(chan struct{}), make(chan struct{})
		go func() {
			defer close(weg)
			for {
				select {
				case <-klaar:
					return
				default:
					e.zetPTTAan(nieuweZending(e))
				}
			}
		}()
		ok, _ := e.maakPoortVrij()
		close(klaar)
		<-weg
		if ok && n.zendt() {
			t.Fatalf("ronde %d: poort dicht met de PTT aan", i)
		}
	}
}

// SluitVeilig laat eerst los en sluit niet als dat mislukt.
func TestSluitVeilig(t *testing.T) {
	for _, faalt := range []bool{false, true} {
		n := &nepCATSet{}
		e := engineMetNepSet(t, n)
		if err := e.rig.PTT(true); err != nil {
			t.Fatal(err)
		}
		n.uitFaalt = faalt
		err := e.rig.SluitVeilig()
		if (err != nil) != faalt || n.dicht == faalt || n.zendt() != faalt {
			t.Errorf("loslaten faalt=%v: fout %v, dicht %v, zendt %v", faalt, err, n.dicht, n.zendt())
		}
	}
}

// Een zwakke burst waarvan de kop in deze ronde gelezen wordt, houdt ook in
// deze ronde het zenden al tegen, niet pas in de volgende.
func TestNetGelezenKopHoudtZendenTegen(t *testing.T) {
	prof := modem.ChatNarrow
	e, c := kanaalProef(t, prof, 1002)
	e.mu.Lock()
	e.aout = simOut{} // geen echte audio, ook niet als de test faalt
	e.mu.Unlock()
	h := modem.ChatHdr{Type: modem.TypeData, From: modem.CallHash16("PD0DEMO"), To: modem.CallHash16("DL0DEMO"), Sess: 1, NData: 6, RoundN: 6}
	blokken := make([][]uint8, 6)
	for i := range blokken {
		blokken[i] = make([]uint8, modem.ChatDataBits(0))
	}
	sig := modem.ModulateChat(prof, modem.BuildBurst(h.Bits(), 0, blokken), 1002, modem.FS, 0.05)
	pw := 0.0
	for _, v := range sig {
		pw += v * v
	}
	sigma := math.Sqrt(pw / float64(len(sig)) * 6000 / 2500 * math.Pow(10, 1.3)) // -13 dB
	r := rand.New(rand.NewSource(5))
	kop := int64(float64(modem.ChatKopKlaarSymbolen())/prof.Baud()*modem.FS) + modem.FS/4
	e.mu.Lock()
	for i := range e.ring {
		e.ring[i] = r.NormFloat64() * sigma
		if i >= modem.FS && i-modem.FS < len(sig) {
			e.ring[i] += sig[i-modem.FS]
		}
	}
	e.total = modem.FS + kop + 100
	e.mu.Unlock()
	if c.senseChannel(prof) {
		t.Fatal("proef deugt niet: het signaal is sterk genoeg voor de gewone meting")
	}
	c.pend = []*pendingBurst{{start: modem.FS, headAt: modem.FS + kop, endAt: -1, freq: 1002}}
	c.lastSearch = c.lastSearch.AddDate(3000, 0, 0) // niet zoeken: de burst is al gevonden
	c.mu.Lock()
	c.link.Connect("PE1DEMO", "", c.now()-60)
	c.mu.Unlock()
	c.Poll()
	defer e.Halt()
	if len(c.pend) != 1 || c.pend[0].endAt < 0 {
		t.Fatal("proef deugt niet: de kop is niet gelezen")
	}
	if e.zendBezig() {
		t.Error("er wordt gezonden terwijl de kop van een lopende burst net gelezen is")
	}
}
