// KOGGE Chat - chatmode voor de korte golf
// Copyright (c) 2026 Richard A. Hendriksen, PD3RAH
// Vrije software onder de MIT-licentie; zie het bestand LICENSE.

package main

import "testing"

// lijnPoort onthoudt de stand van RTS en DTR, zoals een USB-seriële adapter.
type lijnPoort struct{ rts, dtr, dicht bool }

func (p *lijnPoort) Read([]byte) (int, error)    { return 0, nil }
func (p *lijnPoort) Write(b []byte) (int, error) { return len(b), nil }
func (p *lijnPoort) SetRTS(v bool) error         { p.rts = v; return nil }
func (p *lijnPoort) SetDTR(v bool) error         { p.dtr = v; return nil }
func (p *lijnPoort) Flush()                      {}
func (p *lijnPoort) Close() error                { p.dicht = true; return nil }

// Wordt de poort gesloten terwijl de PTT-lijn hoog staat (instellingen
// opgeslagen of programma afgesloten tijdens zenden), dan moet de lijn eerst
// laag: niet elke driver doet dat zelf.
func TestPTTLijnLaagBijSluiten(t *testing.T) {
	for _, m := range []string{"rts", "dtr"} {
		p := &lijnPoort{}
		rc := &RigCtl{pttPort: p}
		rc.cfg.PTTMethod = m
		if err := rc.PTT(true); err != nil {
			t.Fatal(err)
		}
		if !p.rts && !p.dtr {
			t.Fatalf("%s: PTT aan zette de lijn niet hoog", m)
		}
		rc.Close()
		if p.rts || p.dtr {
			t.Fatalf("%s: lijn staat na sluiten nog hoog", m)
		}
		if !p.dicht {
			t.Fatalf("%s: poort niet gesloten", m)
		}
		if rc.Transmitting() {
			t.Fatalf("%s: zendvlag staat na sluiten nog aan", m)
		}
	}
}
