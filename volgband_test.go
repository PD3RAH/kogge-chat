package main

import "testing"

// Draai je de set van 20 naar 40 m, dan springt de bandknop mee - maar pas
// na twee uitvragen op dezelfde band, en zonder de set opnieuw af te stemmen.
func TestBandVolgtSet(t *testing.T) {
	e := &Engine{cfg: defaultConfig(), hub: NewHub(), rig: &RigCtl{rig: nepSet{}}}
	e.cfg.Band, e.cfg.AutoProfile = "20m", false
	e.rig.FreqHz, e.rig.OK = 7_074_000, true
	e.volgBand()
	if e.cfg.Band != "20m" {
		t.Fatalf("na één uitvraag al gesprongen naar %s", e.cfg.Band)
	}
	e.volgBand()
	if e.cfg.Band != "40m" {
		t.Fatalf("band is %s, verwacht 40m", e.cfg.Band)
	}
	e.cfg.VolgBand = false
	e.rig.FreqHz = 14_074_000
	e.volgBand()
	e.volgBand()
	if e.cfg.Band != "40m" {
		t.Fatalf("met volgen uit toch gesprongen naar %s", e.cfg.Band)
	}
	if bandBij(5_000_000) != "" || bandBij(144_180_000) != "2m" {
		t.Error("bandBij klopt niet")
	}
}
