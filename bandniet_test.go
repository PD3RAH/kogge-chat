package main

import "testing"

// nepSet weigert alles boven 60 MHz, zoals een HF-set zonder 2 m.
type nepSet struct{}

func (nepSet) SetFreq(hz int64) error {
	if hz > 60e6 {
		return weigering{cmd: "05 00 00 18 44 01"}
	}
	return nil
}
func (nepSet) GetFreq() (int64, error)       { return 0, nil }
func (nepSet) SetMode(bool) error            { return nil }
func (nepSet) PTT(bool) error                { return nil }
func (nepSet) Meters() (Meters, error)       { return Meters{}, nil }
func (nepSet) MeterSet(bool) (Meters, error) { return Meters{}, nil }
func (nepSet) Close() error                  { return nil }

func TestGeweigerdeBandWordtGrijs(t *testing.T) {
	e := &Engine{cfg: defaultConfig(), hub: NewHub(), rig: &RigCtl{rig: nepSet{}}}
	e.cfg.Band = "2m"
	e.zetFreq(144180000)
	if l := e.bandenNiet(); len(l) != 1 || l[0] != "2m" {
		t.Fatalf("2m had geweigerd moeten zijn, kreeg %v", l)
	}
	e.cfg.Band = "20m"
	e.zetFreq(14083000)
	if l := e.bandenNiet(); len(l) != 1 {
		t.Fatalf("20m werkt; alleen 2m hoort grijs, kreeg %v", l)
	}
	if mhzTekst(144180000) != "144,180" {
		t.Errorf("mhzTekst: %q", mhzTekst(144180000))
	}
}
