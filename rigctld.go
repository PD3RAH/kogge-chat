// KOGGE Chat - chatmode voor de korte golf
// Copyright (c) 2026 Richard A. Hendriksen, PD3RAH
// Vrije software onder de MIT-licentie; zie het bestand LICENSE.

package main

// Hamlib via rigctld.
//
// Rechtstreeks CI-V praten kan alleen met Icom. Voor alle andere merken is er
// Hamlib: dat kent een paar honderd transceivers en draait als los
// programmaatje, rigctld, dat op een netwerkpoort een eenvoudig tekstprotocol
// spreekt. Eén aansluiting hier ontsluit dus de hele lijst, zonder dat er voor
// elk merk een eigen protocol ingebouwd hoeft te worden.
//
// Het protocol: je stuurt een commando met een regeleinde, je krijgt bij een
// uitleescommando de waarde als regel terug, en bij een zetcommando de regel
// "RPRT 0" (of RPRT met een foutcode). Meer is het niet.
//
// Wat dit NIET doet is rigctld zelf starten. Draait het niet, dan krijg je een
// nette melding. Veel amateurs hebben het al draaien via hun logprogramma.

import (
	"bufio"
	"fmt"
	"math"
	"net"
	"strconv"
	"strings"
	"sync"
	"time"
)

type rigctldRig struct {
	mu    sync.Mutex
	conn  net.Conn
	rw    *bufio.ReadWriter
	adres string
	// sommige sets kennen een datamode, andere niet; na één weigering
	// wordt er niet meer om gevraagd
	geenData bool
}

const rigctldWacht = 2 * time.Second

func openRigctld(host string, poort int) (*rigctldRig, error) {
	if host == "" {
		host = "127.0.0.1"
	}
	if poort == 0 {
		poort = 4532
	}
	adres := net.JoinHostPort(host, strconv.Itoa(poort))
	conn, err := net.DialTimeout("tcp", adres, 3*time.Second)
	if err != nil {
		return nil, fmt.Errorf("geen verbinding met rigctld op %s: %v", adres, err)
	}
	r := &rigctldRig{conn: conn, adres: adres,
		rw: bufio.NewReadWriter(bufio.NewReader(conn), bufio.NewWriter(conn))}
	// meteen controleren of er ook echt een set aan hangt
	if _, err := r.GetFreq(); err != nil {
		conn.Close()
		return nil, fmt.Errorf("rigctld op %s antwoordt, maar de set niet: %v", adres, err)
	}
	return r, nil
}

// vraag stuurt een commando en leest de antwoordregels tot en met RPRT.
// Levert de regels vóór RPRT op, plus de foutcode uit RPRT.
func (r *rigctldRig) vraag(cmd string) ([]string, int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.conn == nil {
		return nil, 0, fmt.Errorf("verbinding met rigctld is gesloten")
	}
	r.conn.SetDeadline(time.Now().Add(rigctldWacht))
	if _, err := r.rw.WriteString(cmd + "\n"); err != nil {
		return nil, 0, err
	}
	if err := r.rw.Flush(); err != nil {
		return nil, 0, err
	}
	var regels []string
	for {
		regel, err := r.rw.ReadString('\n')
		if err != nil {
			return nil, 0, fmt.Errorf("geen antwoord van rigctld: %v", err)
		}
		regel = strings.TrimRight(regel, "\r\n")
		if strings.HasPrefix(regel, "RPRT ") {
			code, _ := strconv.Atoi(strings.TrimSpace(regel[5:]))
			return regels, code, nil
		}
		regels = append(regels, regel)
		if len(regels) > 32 { // zo lang is geen enkel antwoord
			return regels, 0, nil
		}
	}
}

// waarde vraagt één getal op.
func (r *rigctldRig) waarde(cmd string) (float64, error) {
	regels, code, err := r.vraag(cmd)
	if err != nil {
		return 0, err
	}
	if code != 0 {
		return 0, fmt.Errorf("rigctld meldt fout %d op %q", code, cmd)
	}
	if len(regels) == 0 {
		return 0, fmt.Errorf("leeg antwoord op %q", cmd)
	}
	v, err := strconv.ParseFloat(strings.TrimSpace(regels[0]), 64)
	if err != nil {
		return 0, fmt.Errorf("onbegrijpelijk antwoord %q op %q", regels[0], cmd)
	}
	return v, nil
}

// zet stuurt een zetcommando en controleert alleen de foutcode.
func (r *rigctldRig) zet(cmd string) error {
	_, code, err := r.vraag(cmd)
	if err != nil {
		return err
	}
	if code != 0 {
		return fmt.Errorf("rigctld meldt fout %d op %q", code, cmd)
	}
	return nil
}

func (r *rigctldRig) GetFreq() (int64, error) {
	v, err := r.waarde("f")
	if err != nil {
		return 0, err
	}
	return int64(v), nil
}

func (r *rigctldRig) SetFreq(hz int64) error {
	return r.zet(fmt.Sprintf("F %d", hz))
}

// SetMode zet de set in USB, of in de datamode als de set die kent. Kent hij
// die niet, dan blijft het bij USB; dat werkt ook, alleen loopt het geluid dan
// via de microfooningang-instellingen van de set.
func (r *rigctldRig) SetMode(data bool) error {
	if data && !r.geenData {
		if err := r.zet("M PKTUSB 0"); err == nil {
			return nil
		}
		r.geenData = true // niet elke burst opnieuw proberen
	}
	return r.zet("M USB 0")
}

func (r *rigctldRig) PTT(on bool) error {
	n := 0
	if on {
		n = 1
	}
	return r.zet(fmt.Sprintf("T %d", n))
}

func (r *rigctldRig) Meters() (Meters, error) { return r.MeterSet(false) }

// MeterSet leest de meters die deze set via Hamlib aanbiedt. Welke dat zijn
// verschilt per model: een Icom geeft alles, een eenvoudige set misschien
// alleen de S-meter. Wat ontbreekt wordt stil overgeslagen in plaats van als
// fout gemeld, anders zou één ontbrekende meter de hele uitlezing blokkeren.
func (r *rigctldRig) MeterSet(tx bool) (Meters, error) {
	var m Meters
	if !tx {
		// STRENGTH geeft dB ten opzichte van S9
		if v, err := r.waarde("l STRENGTH"); err == nil {
			s := 9 + v/6
			if s < 0 {
				s = 0
			}
			if s > 9 {
				m.S, m.Over = 9, v
			} else {
				m.S, m.Over = s, 0
			}
			m.OK = true
		}
		return m, nil
	}
	if v, err := r.waarde("l RFPOWER_METER"); err == nil {
		m.PO, m.OK = v*100, true // 0..1
	}
	if v, err := r.waarde("l SWR"); err == nil {
		m.SWR, m.OK = v, true
	}
	if v, err := r.waarde("l ALC"); err == nil {
		m.ALC, m.OK = v*100, true // 0..1
	}
	if v, err := r.waarde("l ID_METER"); err == nil {
		m.Id, m.OK = v, true
	}
	if v, err := r.waarde("l VD_METER"); err == nil {
		m.Vd, m.OK = v, true
	}
	if m.Id > 0 {
		m.IdMax = math.Max(25, math.Ceil(m.Id/5)*5)
	}
	return m, nil
}

func (r *rigctldRig) Close() error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.conn == nil {
		return nil
	}
	c := r.conn
	r.conn = nil
	return c.Close()
}
