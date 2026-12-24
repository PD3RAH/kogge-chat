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
	"errors"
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
	// afbreken: zegt of er een PTT-opdracht wacht (zie RigCtl.zetAfbreken)
	afbreken func() bool
}

func (r *rigctldRig) zetAfbreken(f func() bool) { r.afbreken = f }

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

// Het gewone rigctld-protocol kent twee soorten antwoorden:
//   - een opvraag (f, t, l ALC ...) geeft bij succes alleen de waarde, op één
//     regel en zonder RPRT; bij een fout alleen "RPRT -n";
//   - een zetopdracht (F, M, T ...) geeft altijd "RPRT n", 0 bij succes.
// Eerder werd bij elke opdracht doorgelezen tot RPRT; bij een echte rigctld
// liep elke opvraag dan in de time-out (review 23-12-2026).
//
// Na een time-out of een onbegrijpelijk antwoord is niet meer zeker welk
// antwoord bij welke vraag hoort. De verbinding wordt dan gesloten en bij de
// volgende opdracht opnieuw opgezet, zodat een laat antwoord nooit voor een
// volgende vraag (zoals PTT uit) wordt aangezien.

// HamlibFout: rigctld weigerde een opdracht met een geldige negatieve RPRT.
// Dat is een antwoord van de set (bijvoorbeeld "deze meter ken ik niet"),
// geen verbindingsfout.
type HamlibFout struct {
	Code     int
	Opdracht string
}

func (f *HamlibFout) Error() string {
	return fmt.Sprintf("rigctld meldt fout %d op %q", f.Code, f.Opdracht)
}

// leesRPRT haalt de foutcode uit een RPRT-regel; alles wat geen geldige
// RPRT-regel is, is een fout - nooit stilzwijgend succes.
func leesRPRT(regel string) (int, error) {
	if !strings.HasPrefix(regel, "RPRT ") {
		return 0, fmt.Errorf("onverwacht antwoord van rigctld: %q", regel)
	}
	code, err := strconv.Atoi(strings.TrimSpace(regel[5:]))
	if err != nil {
		return 0, fmt.Errorf("onverwacht antwoord van rigctld: %q", regel)
	}
	return code, nil
}

// regel stuurt cmd en leest één antwoordregel. Moet onder r.mu.
func (r *rigctldRig) regel(cmd string) (string, error) {
	if r.conn == nil {
		if r.adres == "" {
			return "", fmt.Errorf("verbinding met rigctld is gesloten")
		}
		conn, err := net.DialTimeout("tcp", r.adres, 3*time.Second)
		if err != nil {
			return "", fmt.Errorf("geen verbinding met rigctld op %s: %w", r.adres, err)
		}
		r.conn = conn
		r.rw = bufio.NewReadWriter(bufio.NewReader(conn), bufio.NewWriter(conn))
	}
	r.conn.SetDeadline(time.Now().Add(rigctldWacht))
	if _, err := r.rw.WriteString(cmd + "\n"); err != nil {
		r.verbreek()
		return "", err
	}
	if err := r.rw.Flush(); err != nil {
		r.verbreek()
		return "", err
	}
	regel, err := r.rw.ReadString('\n')
	if err != nil {
		r.verbreek()
		return "", fmt.Errorf("geen antwoord van rigctld: %w", err)
	}
	return strings.TrimRight(regel, "\r\n"), nil
}

// verbreek sluit de verbinding na een fout; de volgende opdracht zet hem
// opnieuw op. Moet onder r.mu.
func (r *rigctldRig) verbreek() {
	if r.conn != nil {
		r.conn.Close()
		r.conn, r.rw = nil, nil
	}
}

// waarde vraagt één getal op.
func (r *rigctldRig) waarde(cmd string) (float64, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	regel, err := r.regel(cmd)
	if err != nil {
		return 0, err
	}
	if strings.HasPrefix(regel, "RPRT ") {
		code, err := leesRPRT(regel)
		if err != nil {
			r.verbreek()
			return 0, err
		}
		return 0, &HamlibFout{Code: code, Opdracht: cmd}
	}
	v, err := strconv.ParseFloat(strings.TrimSpace(regel), 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		r.verbreek()
		return 0, fmt.Errorf("onbegrijpelijk antwoord %q op %q", regel, cmd)
	}
	return v, nil
}

// zet stuurt een zetopdracht; alleen een geldige "RPRT 0" telt als gelukt.
func (r *rigctldRig) zet(cmd string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	regel, err := r.regel(cmd)
	if err != nil {
		return err
	}
	code, err := leesRPRT(regel)
	if err != nil {
		r.verbreek()
		return err
	}
	if code != 0 {
		return &HamlibFout{Code: code, Opdracht: cmd}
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
	// Vijf vragen van elk tot 2 s: wacht er een PTT-opdracht, of antwoordt
	// rigctld niet meer, dan de rest overslaan (review 23-12-2026).
	gestopt := false
	meet := func(cmd string) (float64, error) {
		if gestopt || (r.afbreken != nil && r.afbreken()) {
			gestopt = true
			return 0, errMeterGestopt
		}
		v, err := r.waarde(cmd)
		var hf *HamlibFout
		if err != nil && !errors.As(err, &hf) {
			gestopt = true // geen of een onbegrijpelijk antwoord
		}
		return v, err
	}
	if v, err := meet("l RFPOWER_METER"); err == nil {
		m.PO, m.OK = v*100, true // 0..1
	}
	if v, err := meet("l SWR"); err == nil {
		m.SWR, m.OK = v, true
	}
	if v, err := meet("l ALC"); err == nil {
		m.ALC, m.ALCOK, m.OK = v*100, true, true // 0..1
	}
	if v, err := meet("l ID_METER"); err == nil {
		m.Id, m.OK = v, true
	}
	if v, err := meet("l VD_METER"); err == nil {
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
	r.adres = "" // na Close niet meer opnieuw verbinden
	if r.conn == nil {
		return nil
	}
	c := r.conn
	r.conn = nil
	return c.Close()
}
