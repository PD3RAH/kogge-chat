package main

import "testing"

// CAT-PTT zonder CAT-verbinding: aanzetten mislukt, dus loslaten mag geen
// alarm geven (de zender is nooit aangegaan).
func TestPTTUitZonderVerbinding(t *testing.T) {
	rc := &RigCtl{}
	rc.cfg.PTTMethod = "cat"
	if err := rc.PTT(true); err == nil {
		t.Skip("PTT aan lukte zonder verbinding; test niet van toepassing")
	}
	if rc.Transmitting() {
		t.Fatal("na een mislukte PTT-aan mag de vlag niet aan staan")
	}
	if err := rc.PTTUit(); err != nil {
		t.Fatalf("onterecht alarm: %v", err)
	}
}

// Stond de zender wél aan en lukt loslaten niet, dan moet de fout terugkomen.
func TestPTTUitNaZenden(t *testing.T) {
	rc := &RigCtl{}
	rc.cfg.PTTMethod = "cat"
	rc.transmitting = true
	if err := rc.PTTUit(); err == nil {
		t.Fatal("verwachtte een fout: loslaten zonder verbinding na echt zenden")
	}
	if !rc.Transmitting() {
		t.Fatal("de vlag moet aan blijven als loslaten niet bevestigd is")
	}
}
