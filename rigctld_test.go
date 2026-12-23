// KOGGE Chat - chatmode voor de korte golf
// Copyright (c) 2026 Richard A. Hendriksen, PD3RAH
// Vrije software onder de MIT-licentie; zie het bestand LICENSE.

package main

import (
	"bufio"
	"fmt"
	"net"
	"strings"
	"sync"
	"testing"
	"time"
)

// nepRigctld is een rigctld-nabootsing binnen de test. Hij antwoordt zoals
// een echte rigctld in het gewone protocol: een opvraag geeft alleen de
// waarde (geen RPRT 0), een zetopdracht geeft RPRT n.
// Eerder stuurde deze nep ook na een opvraag RPRT 0; daardoor slaagden de
// tests terwijl een echte rigctld steeds in de time-out liep (23-12-2026).
// zodat de aansluiting
// getoetst wordt zonder dat er Hamlib geinstalleerd hoeft te zijn.
type nepRigctld struct {
	ln       net.Listener
	mu       sync.Mutex
	freq     int64
	mode     string
	ptt      int
	geenData bool   // zoals een set zonder datamode
	geenALC  bool   // zoals een set die die meter niet aanbiedt
	raarPTT  string // als gezet: dit antwoord op T in plaats van RPRT 0
	stilBij  string // als gezet: op deze opdracht niet antwoorden
	gezien   []string
}

func startNepRigctld(t *testing.T) *nepRigctld {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	n := &nepRigctld{ln: ln, freq: 14083000, mode: "USB"}
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go n.bedien(c)
		}
	}()
	t.Cleanup(func() { ln.Close() })
	return n
}

func (n *nepRigctld) poort() int { return n.ln.Addr().(*net.TCPAddr).Port }

func (n *nepRigctld) bedien(c net.Conn) {
	defer c.Close()
	r := bufio.NewReader(c)
	for {
		regel, err := r.ReadString('\n')
		if err != nil {
			return
		}
		cmd := strings.TrimSpace(regel)
		if cmd == "" {
			continue
		}
		n.mu.Lock()
		n.gezien = append(n.gezien, cmd)
		uit := n.doe(cmd)
		stil := n.stilBij != "" && cmd == n.stilBij
		n.mu.Unlock()
		if stil {
			continue
		}
		if _, err := c.Write([]byte(uit)); err != nil {
			return
		}
	}
}

func (n *nepRigctld) doe(cmd string) string {
	d := strings.Fields(cmd)
	switch d[0] {
	case "f":
		return fmt.Sprintf("%d\n", n.freq)
	case "F":
		fmt.Sscanf(d[1], "%d", &n.freq)
		return "RPRT 0\n"
	case "M":
		if d[1] == "PKTUSB" && n.geenData {
			return "RPRT -11\n"
		}
		n.mode = d[1]
		return "RPRT 0\n"
	case "T":
		fmt.Sscanf(d[1], "%d", &n.ptt)
		if n.raarPTT != "" {
			return n.raarPTT
		}
		return "RPRT 0\n"
	case "t":
		return fmt.Sprintf("%d\n", n.ptt)
	case "l":
		tx := n.ptt == 1
		switch d[1] {
		case "STRENGTH":
			if tx {
				return "0\n"
			}
			return "-12\n" // 12 dB onder S9 = S7
		case "RFPOWER_METER":
			return "0.31\n"
		case "SWR":
			return "1.4\n"
		case "ALC":
			if n.geenALC {
				return "RPRT -11\n"
			}
			return "0.12\n"
		case "ID_METER":
			return "9.1\n"
		case "VD_METER":
			return "13.4\n"
		}
		return "RPRT -11\n"
	}
	return "RPRT -1\n"
}

func (n *nepRigctld) zag(cmd string) bool {
	n.mu.Lock()
	defer n.mu.Unlock()
	for _, c := range n.gezien {
		if c == cmd {
			return true
		}
	}
	return false
}

func TestRigctldLeestEnZet(t *testing.T) {
	n := startNepRigctld(t)
	r, err := openRigctld("127.0.0.1", n.poort())
	if err != nil {
		t.Fatalf("verbinden mislukt: %v", err)
	}
	defer r.Close()

	f, err := r.GetFreq()
	if err != nil || f != 14083000 {
		t.Fatalf("frequentie %d, fout %v", f, err)
	}
	if err := r.SetFreq(7051000); err != nil {
		t.Fatalf("frequentie zetten: %v", err)
	}
	if f, _ := r.GetFreq(); f != 7051000 {
		t.Errorf("na zetten staat hij op %d", f)
	}
	if err := r.PTT(true); err != nil {
		t.Fatalf("PTT aan: %v", err)
	}
	if !n.zag("T 1") {
		t.Error("de set heeft geen PTT-commando gezien")
	}
	if err := r.PTT(false); err != nil {
		t.Fatalf("PTT uit: %v", err)
	}
}

func TestRigctldMeters(t *testing.T) {
	n := startNepRigctld(t)
	r, err := openRigctld("127.0.0.1", n.poort())
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()

	m, err := r.MeterSet(false) // ontvangen: alleen de S-meter
	if err != nil {
		t.Fatal(err)
	}
	if !m.OK || m.S < 6.9 || m.S > 7.1 {
		t.Errorf("S-meter %.2f, verwacht S7 (12 dB onder S9); OK=%v", m.S, m.OK)
	}

	r.PTT(true)
	m, err = r.MeterSet(true)
	if err != nil {
		t.Fatal(err)
	}
	if m.PO < 30 || m.PO > 32 {
		t.Errorf("vermogen %.1f%%, verwacht 31", m.PO)
	}
	if m.SWR != 1.4 {
		t.Errorf("SWR %.2f, verwacht 1,40", m.SWR)
	}
	if m.ALC < 11 || m.ALC > 13 {
		t.Errorf("ALC %.1f%%, verwacht 12", m.ALC)
	}
	if m.Id != 9.1 || m.Vd != 13.4 {
		t.Errorf("Id %.1f A / Vd %.1f V, verwacht 9,1 en 13,4", m.Id, m.Vd)
	}
}

// Een set die een meter niet aanbiedt mag de rest niet blokkeren.
func TestRigctldOntbrekendeMeter(t *testing.T) {
	n := startNepRigctld(t)
	n.geenALC = true
	r, err := openRigctld("127.0.0.1", n.poort())
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	r.PTT(true)
	m, err := r.MeterSet(true)
	if err != nil {
		t.Fatalf("een ontbrekende meter maakte er een fout van: %v", err)
	}
	if m.ALC != 0 {
		t.Errorf("ALC zou 0 moeten zijn, is %.1f", m.ALC)
	}
	if m.PO < 30 || !m.OK {
		t.Errorf("de overige meters horen gewoon gelezen te zijn: PO %.1f OK %v", m.PO, m.OK)
	}
}

// Kent de set geen datamode, dan moet hij terugvallen op USB en daarna niet
// elke keer opnieuw om PKTUSB vragen.
func TestRigctldValtTerugOpUSB(t *testing.T) {
	n := startNepRigctld(t)
	n.geenData = true
	r, err := openRigctld("127.0.0.1", n.poort())
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	if err := r.SetMode(true); err != nil {
		t.Fatalf("mode zetten mislukte terwijl terugvallen moest lukken: %v", err)
	}
	n.mu.Lock()
	mode := n.mode
	n.gezien = nil
	n.mu.Unlock()
	if mode != "USB" {
		t.Errorf("set staat in %q, verwacht USB", mode)
	}
	if err := r.SetMode(true); err != nil {
		t.Fatal(err)
	}
	if n.zag("M PKTUSB 0") {
		t.Error("er wordt opnieuw om PKTUSB gevraagd terwijl de set dat al weigerde")
	}
}

// Draait er niets op die poort, dan hoort daar een begrijpelijke melding uit
// te komen en geen vastloper.
func TestRigctldGeenVerbinding(t *testing.T) {
	ln, _ := net.Listen("tcp", "127.0.0.1:0")
	poort := ln.Addr().(*net.TCPAddr).Port
	ln.Close() // poort is nu zeker vrij
	_, err := openRigctld("127.0.0.1", poort)
	if err == nil {
		t.Fatal("verbinden met een dode poort gaf geen fout")
	}
	if !strings.Contains(err.Error(), "rigctld") {
		t.Errorf("de melding noemt rigctld niet: %v", err)
	}
}

// Een PTT-bevestiging die geen geldige RPRT 0 is, mag nooit als gelukt
// tellen: dan denkt het programma dat de zender los is terwijl dat niet zeker
// is (review 23-12-2026).
func TestRigctldOngeldigeBevestigingIsFout(t *testing.T) {
	for _, raar := range []string{"RPRT abc\n", "OK\n", "1\n"} {
		n := startNepRigctld(t)
		r, err := openRigctld("127.0.0.1", n.poort())
		if err != nil {
			t.Fatal(err)
		}
		n.mu.Lock()
		n.raarPTT = raar
		n.mu.Unlock()
		if err := r.PTT(false); err == nil {
			t.Errorf("antwoord %q op PTT uit telde als gelukt", raar)
		}
		r.Close()
	}
}

// Na een time-out wordt de verbinding opnieuw opgezet, zodat een laat
// antwoord niet bij de volgende vraag terechtkomt.
func TestRigctldNaTimeoutSchoneVerbinding(t *testing.T) {
	n := startNepRigctld(t)
	r, err := openRigctld("127.0.0.1", n.poort())
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	n.mu.Lock()
	n.stilBij = "l SWR"
	n.mu.Unlock()
	if _, err := r.waarde("l SWR"); err == nil {
		t.Fatal("geen antwoord moet een fout geven")
	}
	n.mu.Lock()
	n.stilBij = ""
	n.mu.Unlock()
	f, err := r.GetFreq()
	if err != nil || f != 14083000 {
		t.Fatalf("na de time-out: frequentie %d, fout %v", f, err)
	}
}

// Een set die tijdens zenden niet antwoordt, houdt de lijn niet vijf
// time-outs lang bezet; en wacht er een PTT-opdracht, dan stopt de rij meteen.
func TestRigctldMeterRijStoptVoorPTT(t *testing.T) {
	n := startNepRigctld(t)
	r, err := openRigctld("127.0.0.1", n.poort())
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	n.mu.Lock()
	n.stilBij = "l RFPOWER_METER"
	n.mu.Unlock()
	begin := time.Now()
	r.MeterSet(true)
	if d := time.Since(begin); d > 3*time.Second {
		t.Fatalf("meterrij duurde %v; na de eerste time-out moet hij stoppen", d)
	}
	n.mu.Lock()
	n.stilBij = ""
	n.gezien = nil
	n.mu.Unlock()
	r.zetAfbreken(func() bool { return true })
	r.MeterSet(true)
	n.mu.Lock()
	defer n.mu.Unlock()
	for _, c := range n.gezien {
		if strings.HasPrefix(c, "l ") && c != "l STRENGTH" {
			t.Fatalf("meter %q gevraagd terwijl een PTT-opdracht wacht", c)
		}
	}
}
