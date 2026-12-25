// KOGGE Chat - het zendvermogen van de set (RF PWR) op afstand
// Copyright (c) 2026 Richard A. Hendriksen, PD3RAH
// Vrije software onder de MIT-licentie; zie het bestand LICENSE.
//
// De schuif "Audio" regelt hoe hard het KOGGE-geluid de set in gaat. Dat is
// geen vermogensknop: bij SSB volgt het uitgangsvermogen het kwadraat van het
// audioniveau, en zodra de ALC ingrijpt verandert er nog maar weinig. Het
// echte vermogen stel je in met de RF PWR-knop van de set. Die lezen we hier
// uit en zetten we, in watt, voor alle sets die dat via CAT toestaan.
//
// Draai je zelf aan de knop, dan volgt het programma; het vecht er niet
// tegenin.
package main

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// rfZetter is wat een set moet kunnen om zijn vermogensknop op afstand te
// laten lezen en zetten. Procenten van het maximum, 0..100.
type rfZetter interface {
	RFVermogen() (float64, error)
	ZetRFVermogen(pct float64) error
}

// maxWattVan geeft het maximale vermogen van een bekend model, zodat de
// schuif in watt kan staan. Onbekend: 100 W, de meest voorkomende waarde.
func maxWattVan(model string) int {
	m := map[string]int{
		"IC-705": 10, "IC-7700": 200, "IC-7851": 200,
		"FT-817 / FT-817ND": 5, "TS-990S": 200,
		"KX2 / KX3": 10, "G90": 20, "X6100 / X6200": 10,
	}
	if w, ok := m[model]; ok {
		return w
	}
	return 100
}

// --- Icom: 14 0A, 0..255 ---------------------------------------------------

func (r *icomRig) ZetRFVermogen(pct float64) error {
	v := int(pct*255/100 + 0.5)
	if v < 0 {
		v = 0
	}
	if v > 255 {
		v = 255
	}
	// twee BCD-bytes: 0255 -> 02 55
	// een opdracht: alleen OK (FB) telt; het antwoord herhaalt de waarde niet
	return r.zet(0x14, 0x0A, byte(v/1000%10<<4|v/100%10), byte(v/10%10<<4|v%10))
}

// --- Kenwood / Elecraft / Flex en Yaesu: PCnnn; in watt ---------------------

func pcLees(s string) (float64, error) {
	s = strings.TrimSpace(s)
	if len(s) > 3 {
		s = s[len(s)-3:]
	}
	w, err := strconv.Atoi(s)
	if err != nil {
		return 0, fmt.Errorf("onbegrijpelijk vermogen %q", s)
	}
	return float64(w), nil
}

func (r *kenwoodRig) RFVermogen() (float64, error) {
	s, err := r.vraag("PC;", "PC")
	if err != nil {
		return 0, err
	}
	w, err := pcLees(s)
	return w * 100 / float64(r.maxW()), err
}

func (r *kenwoodRig) ZetRFVermogen(pct float64) error {
	return r.stuur(fmt.Sprintf("PC%03d;", pcWatt(pct, r.maxW())))
}

func (r *kenwoodRig) maxW() int {
	if r.maxWatt > 0 {
		return r.maxWatt
	}
	return 100
}

func (r *yaesuRig) RFVermogen() (float64, error) {
	s, err := r.vraag("PC;", "PC")
	if err != nil {
		return 0, err
	}
	w, err := pcLees(s)
	return w * 100 / float64(r.maxW()), err
}

func (r *yaesuRig) ZetRFVermogen(pct float64) error {
	return r.stuur(fmt.Sprintf("PC%03d;", pcWatt(pct, r.maxW())))
}

func (r *yaesuRig) maxW() int {
	if r.maxWatt > 0 {
		return r.maxWatt
	}
	return 100
}

// pcWatt rekent procenten om naar hele watts, minstens 5 W: lager accepteren
// de meeste Kenwood- en Yaesu-sets niet via PC.
func pcWatt(pct float64, max int) int {
	w := int(pct*float64(max)/100 + 0.5)
	if w < 5 && max > 20 {
		w = 5
	}
	if w < 1 {
		w = 1
	}
	if w > max {
		w = max
	}
	return w
}

// --- Hamlib: RFPOWER als fractie 0..1 ---------------------------------------

func (r *rigctldRig) RFVermogen() (float64, error) {
	v, err := r.waarde("l RFPOWER")
	return v * 100, err
}

func (r *rigctldRig) ZetRFVermogen(pct float64) error {
	return r.zet(fmt.Sprintf("L RFPOWER %.3f", pct/100))
}

// --- RigCtl ------------------------------------------------------------------

// KanVermogen meldt of deze set zijn vermogensknop op afstand laat bedienen.
func (rc *RigCtl) KanVermogen() bool {
	rc.mu.Lock()
	defer rc.mu.Unlock()
	if rc.rig == nil {
		return false
	}
	_, ok := rc.rig.(rfZetter)
	return ok && !rc.geenRF
}

// ZetVermogen zet de RF PWR-knop van de set, in procenten van het maximum.
func (rc *RigCtl) ZetVermogen(pct float64) error {
	rc.mu.Lock()
	rig, tx := rc.rig, rc.transmitting
	rc.mu.Unlock()
	z, ok := rig.(rfZetter)
	if rig == nil || !ok {
		return errors.New("deze set laat zijn vermogen niet via CAT instellen")
	}
	_ = tx // ook tijdens zenden mag het; de set past het direct toe
	rc.io.Lock()
	err := z.ZetRFVermogen(pct)
	var terug float64
	var lerr error
	if err == nil {
		terug, lerr = z.RFVermogen()
	}
	rc.io.Unlock()
	if err != nil {
		return err
	}
	rc.mu.Lock()
	if lerr == nil {
		rc.rfPct, rc.rfBekend = terug, true
	} else {
		rc.rfPct, rc.rfBekend = pct, true
	}
	rc.mu.Unlock()
	return nil
}

// leesVermogen vraagt de stand van de knop op; vanuit Poll, met io al vast.
func (rc *RigCtl) leesVermogenLocked(rig Rig) {
	z, ok := rig.(rfZetter)
	if !ok {
		return
	}
	v, err := z.RFVermogen()
	rc.mu.Lock()
	if err == nil {
		rc.rfPct, rc.rfBekend, rc.rfFout = v, true, 0
	} else {
		var w weigering
		rc.rfFout++
		// een set die het commando weigert, of drie keer niet antwoordt,
		// kan het kennelijk niet: dan de regelaar verbergen
		if errors.As(err, &w) || rc.rfFout >= 3 {
			rc.geenRF = true
		}
	}
	rc.mu.Unlock()
}

// Vermogen geeft de laatst gelezen stand van de knop (procenten) en of die
// bekend is.
func (rc *RigCtl) Vermogen() (float64, bool) {
	rc.mu.Lock()
	defer rc.mu.Unlock()
	return rc.rfPct, rc.rfBekend
}
