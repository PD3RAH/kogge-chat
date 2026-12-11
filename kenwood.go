// KOGGE Chat - chatmode voor de korte golf
// Copyright (c) 2026 Richard A. Hendriksen, PD3RAH
// Vrije software onder de MIT-licentie; zie het bestand LICENSE.

package main

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// Kenwood-CAT: regels tekst, afgesloten met een puntkomma. Elecraft en
// FlexRadio (TS-2000-emulatie) spreken dezelfde taal, met hier en daar een
// eigen modusnummer; daarvoor is het veld dataMD.
//
// Wat deze sets niet allemaal geven, is een ALC-meter. Dat verschilt per
// model en per firmware, en een verkeerd gelezen meter is erger dan geen
// meter. Geeft het protocol hem niet, dan zegt KanALC dat eerlijk en blijft
// de automatische niveauregeling uit.
type kenwoodRig struct {
	p       Port
	dataMD  string // modusnummer voor data (Elecraft "6"); leeg = gewoon USB
	alc     bool   // levert deze set een bruikbare ALC-meter?
	maxWatt int    // grootste vermogen van deze set, voor PC in watt
}

// stuur zet een opdracht weg waar geen antwoord op komt.
func (r *kenwoodRig) stuur(cmd string) error {
	_, err := r.p.Write([]byte(cmd))
	return err
}

// vraag stuurt een opdracht en wacht op het antwoord dat met pre begint.
// Sets die in AI-stand staan sturen ongevraagd van alles; die regels slaan
// we over in plaats van ze voor het antwoord aan te zien.
func (r *kenwoodRig) vraag(cmd, pre string) (string, error) {
	r.p.Flush()
	if err := r.stuur(cmd); err != nil {
		return "", err
	}
	dl := time.Now().Add(600 * time.Millisecond)
	for time.Now().Before(dl) {
		b, err := readUntil(r.p, ';', time.Until(dl))
		if err != nil {
			return "", err
		}
		s := strings.TrimSpace(string(b))
		s = strings.TrimSuffix(s, ";")
		if i := strings.LastIndex(s, pre); i >= 0 {
			return s[i+len(pre):], nil
		}
		if s == "?" {
			return "", errors.New("set kent deze opdracht niet")
		}
	}
	return "", errors.New("time-out: geen antwoord van transceiver")
}

func (r *kenwoodRig) SetFreq(hz int64) error {
	return r.stuur(fmt.Sprintf("FA%011d;", hz))
}

func (r *kenwoodRig) GetFreq() (int64, error) {
	s, err := r.vraag("FA;", "FA")
	if err != nil {
		return 0, err
	}
	if len(s) < 11 {
		return 0, fmt.Errorf("onverwacht antwoord %q", s)
	}
	return strconv.ParseInt(s[:11], 10, 64) // voorloopnullen mogen
}

func (r *kenwoodRig) SetMode(data bool) error {
	md := "2" // USB
	if data && r.dataMD != "" {
		md = r.dataMD
	}
	return r.stuur("MD" + md + ";")
}

func (r *kenwoodRig) PTT(on bool) error {
	if on {
		return r.stuur("TX;")
	}
	return r.stuur("RX;")
}

// KanALC meldt of deze set een ALC-meter via CAT aanbiedt.
func (r *kenwoodRig) KanALC() bool { return r.alc }

// smeter zet de rauwe stand van SM0 om in S-eenheden. De schaal loopt bij de
// meeste Kenwoods van 0 tot 30, waarbij 15 ongeveer S9 is; daarboven telt het
// door in stappen van ruwweg 4 dB.
func kenwoodS(raw float64) (s, over float64) {
	if raw <= 15 {
		return raw / 15 * 9, 0
	}
	return 9, (raw - 15) * 4
}

func (r *kenwoodRig) Meters() (Meters, error) { return r.MeterSet(false) }

func (r *kenwoodRig) MeterSet(tx bool) (Meters, error) {
	var m Meters
	if !tx {
		s, err := r.vraag("SM0;", "SM0")
		if err != nil {
			return m, err
		}
		v, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
		if err != nil {
			return m, fmt.Errorf("onverwachte S-meter %q", s)
		}
		m.S, m.Over = kenwoodS(v)
		m.OK = true
		return m, nil
	}
	// Tijdens zenden heeft lang niet elke Kenwood meters via CAT. Wel heeft
	// elke set de algemene statusregel IF; die vragen we op, zodat de
	// verbinding aantoonbaar leeft en het CAT-lampje groen blijft. Meterstanden
	// blijven leeg - liever niets dan een verkeerd getal.
	if _, err := r.vraag("IF;", "IF"); err != nil {
		return m, err
	}
	m.OK = true
	return m, nil
}

func (r *kenwoodRig) Close() error { return r.p.Close() }
