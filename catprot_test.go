// KOGGE Chat - chatmode voor de korte golf
// Copyright (c) 2026 Richard A. Hendriksen, PD3RAH
// Vrije software onder de MIT-licentie; zie het bestand LICENSE.

package main

import (
	"math"
	"strings"
	"sync"
	"testing"
)

// nepPoort is een seriële poort die zelf antwoordt, zoals een transceiver dat
// doet: wat het programma schrijft gaat door antwoord(), en wat daaruit komt
// is te lezen.
type nepPoort struct {
	mu       sync.Mutex
	in       []byte // wat de set terugstuurt
	geschrev []byte // alles wat het programma stuurde
	antwoord func(cmd []byte) []byte
	dicht    bool
}

func (p *nepPoort) Write(b []byte) (int, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.geschrev = append(p.geschrev, b...)
	if p.antwoord != nil {
		p.in = append(p.in, p.antwoord(b)...)
	}
	return len(b), nil
}

func (p *nepPoort) Read(b []byte) (int, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if len(p.in) == 0 {
		return 0, nil
	}
	n := copy(b, p.in)
	p.in = p.in[n:]
	return n, nil
}

func (p *nepPoort) SetRTS(bool) error { return nil }
func (p *nepPoort) SetDTR(bool) error { return nil }
func (p *nepPoort) Flush()            {}
func (p *nepPoort) Close() error      { p.dicht = true; return nil }

func (p *nepPoort) gestuurd() string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return string(p.geschrev)
}

// ------------------------------------------------------------ Kenwood

func nepKenwood() *nepPoort {
	freq := "00014083000"
	p := &nepPoort{}
	p.antwoord = func(cmd []byte) []byte {
		s := string(cmd)
		switch {
		case s == "FA;":
			return []byte("FA" + freq + ";")
		case strings.HasPrefix(s, "FA") && len(s) == 14:
			freq = s[2:13]
			return nil
		case s == "SM0;":
			return []byte("SM00015;")
		case s == "IF;":
			return []byte("IF" + freq + "     +000000000030000080;")
		}
		return nil // op zetopdrachten antwoordt een Kenwood niet
	}
	return p
}

func TestKenwoodFrequentieEnMode(t *testing.T) {
	p := nepKenwood()
	r := &kenwoodRig{p: p, dataMD: "6"}
	f, err := r.GetFreq()
	if err != nil || f != 14083000 {
		t.Fatalf("GetFreq gaf %d, %v", f, err)
	}
	if err := r.SetFreq(14074000); err != nil {
		t.Fatalf("SetFreq: %v", err)
	}
	if f, _ = r.GetFreq(); f != 14074000 {
		t.Errorf("na SetFreq leest hij %d", f)
	}
	if err := r.SetMode(true); err != nil {
		t.Fatalf("SetMode: %v", err)
	}
	if !strings.Contains(p.gestuurd(), "MD6;") {
		t.Errorf("datamodus van Elecraft niet gestuurd: %q", p.gestuurd())
	}
	if err := r.PTT(true); err != nil || !strings.Contains(p.gestuurd(), "TX;") {
		t.Errorf("PTT aan niet gestuurd: %q (%v)", p.gestuurd(), err)
	}
	if err := r.PTT(false); err != nil || !strings.Contains(p.gestuurd(), "RX;") {
		t.Errorf("PTT uit niet gestuurd: %q (%v)", p.gestuurd(), err)
	}
}

func TestKenwoodSMeterEnZendstatus(t *testing.T) {
	r := &kenwoodRig{p: nepKenwood()}
	m, err := r.MeterSet(false)
	if err != nil || !m.OK {
		t.Fatalf("meters: %v %+v", err, m)
	}
	if math.Abs(m.S-9) > 0.1 {
		t.Errorf("S-meter %.1f, verwacht 9 bij rauw 15", m.S)
	}
	// tijdens zenden geen meterstanden, maar de lijn moet wel levend heten
	m, err = r.MeterSet(true)
	if err != nil || !m.OK {
		t.Fatalf("zendstatus: %v %+v", err, m)
	}
	if m.ALC != 0 || r.KanALC() {
		t.Errorf("Kenwood hoort geen ALC te melden: %+v", m)
	}
}

// Een set in AI-stand stuurt ongevraagd regels. Die mogen niet voor het
// antwoord worden aangezien.
func TestKenwoodNegeertOngevraagdeRegels(t *testing.T) {
	p := nepKenwood()
	basis := p.antwoord
	p.antwoord = func(cmd []byte) []byte {
		if string(cmd) == "FA;" {
			return append([]byte("FB00007074000;"), basis(cmd)...)
		}
		return basis(cmd)
	}
	r := &kenwoodRig{p: p}
	f, err := r.GetFreq()
	if err != nil || f != 14083000 {
		t.Fatalf("GetFreq met ruis gaf %d, %v", f, err)
	}
}

// ------------------------------------------------------------ Yaesu, nieuw

func nepYaesu() *nepPoort {
	freq := "014083000"
	p := &nepPoort{}
	p.antwoord = func(cmd []byte) []byte {
		s := string(cmd)
		switch {
		case s == "FA;":
			return []byte("FA" + freq + ";")
		case strings.HasPrefix(s, "FA") && len(s) == 12:
			freq = s[2:11]
			return nil
		case s == "RM1;":
			return []byte("RM1128;")
		case s == "RM4;":
			return []byte("RM4102;") // ALC 40%
		case s == "RM5;":
			return []byte("RM5255;") // vol vermogen
		case s == "RM7;":
			return []byte("RM7102;") // 10 A
		}
		return nil
	}
	return p
}

func TestYaesuFrequentieModeEnPTT(t *testing.T) {
	p := nepYaesu()
	r := &yaesuRig{p: p, cijfers: 9}
	f, err := r.GetFreq()
	if err != nil || f != 14083000 {
		t.Fatalf("GetFreq gaf %d, %v", f, err)
	}
	if err := r.SetFreq(14074000); err != nil {
		t.Fatalf("SetFreq: %v", err)
	}
	if f, _ = r.GetFreq(); f != 14074000 {
		t.Errorf("na SetFreq leest hij %d", f)
	}
	r.SetMode(true)
	r.PTT(true)
	r.PTT(false)
	g := p.gestuurd()
	for _, w := range []string{"MD0C;", "TX1;", "TX0;"} {
		if !strings.Contains(g, w) {
			t.Errorf("%s ontbreekt in %q", w, g)
		}
	}
}

func TestYaesuMetersTijdensZenden(t *testing.T) {
	r := &yaesuRig{p: nepYaesu(), cijfers: 9}
	m, err := r.MeterSet(true)
	if err != nil || !m.OK {
		t.Fatalf("meters: %v %+v", err, m)
	}
	if math.Abs(m.ALC-40) > 1 {
		t.Errorf("ALC %.0f%%, verwacht 40%%", m.ALC)
	}
	if math.Abs(m.PO-100) > 1 {
		t.Errorf("vermogen %.0f%%, verwacht 100%%", m.PO)
	}
	if math.Abs(m.Id-10) > 0.2 {
		t.Errorf("stroom %.1f A, verwacht 10 A", m.Id)
	}
	if !r.KanALC() {
		t.Error("deze Yaesu heeft wel een ALC-meter")
	}
	// en in ontvangst de S-meter
	m, _ = r.MeterSet(false)
	if math.Abs(m.S-9) > 0.2 {
		t.Errorf("S-meter %.1f, verwacht 9 bij halve schaal", m.S)
	}
}

// ------------------------------------------------------------ Yaesu, oud (binair)

func nepYaesuOud() *nepPoort {
	p := &nepPoort{}
	freq := []byte{0x01, 0x40, 0x83, 0x00}
	p.antwoord = func(cmd []byte) []byte {
		if len(cmd) < 5 {
			return nil
		}
		switch cmd[4] {
		case 0x03:
			return append(append([]byte{}, freq...), 0x0C)
		case 0x01:
			copy(freq, cmd[:4])
			return []byte{0x00}
		case 0xE7:
			return []byte{0x09} // S9
		case 0xF7:
			return []byte{0x0F} // vol vermogen, geen SWR-alarm
		}
		return []byte{0x00}
	}
	return p
}

func TestYaesuBinairFrequentieEnMeters(t *testing.T) {
	p := nepYaesuOud()
	r := &yaesuBinRig{p: p}
	f, err := r.GetFreq()
	if err != nil || f != 14083000 {
		t.Fatalf("GetFreq gaf %d, %v", f, err)
	}
	if err := r.SetFreq(14074000); err != nil {
		t.Fatalf("SetFreq: %v", err)
	}
	if f, _ = r.GetFreq(); f != 14074000 {
		t.Errorf("na SetFreq leest hij %d", f)
	}
	m, err := r.MeterSet(false)
	if err != nil || math.Abs(m.S-9) > 0.01 {
		t.Errorf("S-meter %+v (%v)", m, err)
	}
	m, err = r.MeterSet(true)
	if err != nil || math.Abs(m.PO-100) > 0.01 {
		t.Errorf("vermogen %+v (%v)", m, err)
	}
	if r.KanALC() {
		t.Error("de FT-817/857/897 geeft geen ALC via CAT")
	}
}

// Elk model in de lijst moet een protocol hebben dat het programma kent.
func TestVoorinstellingenKloppen(t *testing.T) {
	kent := map[string]bool{"icom": true, "kenwood": true, "yaesu": true, "yaesu-legacy": true, "none": true}
	gezien := map[string]bool{}
	for _, p := range rigPresets {
		if !kent[p.Protocol] {
			t.Errorf("%s %s: onbekend protocol %q", p.Brand, p.Model, p.Protocol)
		}
		if gezien[p.Model] {
			t.Errorf("model %q staat twee keer in de lijst", p.Model)
		}
		gezien[p.Model] = true
		if p.Protocol == "icom" && p.Source != "rigctld" && p.CIV == 0 {
			t.Errorf("%s: Icom zonder CI-V-adres", p.Model)
		}
		if p.Note == "" {
			t.Errorf("%s: geen instelnotitie", p.Model)
		}
	}
	if presetVoor("IC-9700").CIV != 0xA2 {
		t.Error("IC-9700 hoort CI-V-adres A2 te hebben")
	}
	if presetVoor("bestaat niet").Model != "" {
		t.Error("onbekend model hoort een lege voorinstelling te geven")
	}
}

// Flex (SmartSDR CAT): data hoort DIGU te zijn (MD9), niet USB. Met USB zet
// een PGXL-eindtrap zich in klasse AAB.
func TestFlexDIGU(t *testing.T) {
	if p := presetVoor("FLEX-6000-serie (SmartSDR CAT)"); p.DataMD != "9" {
		t.Fatalf("Flex dataMD = %q, wil 9 (DIGU)", p.DataMD)
	}
}
