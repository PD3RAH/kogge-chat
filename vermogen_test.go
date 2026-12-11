package main

import "testing"

func TestPCWatt(t *testing.T) {
	if w := pcWatt(20, 100); w != 20 {
		t.Errorf("20%% van 100 W = %d", w)
	}
	if w := pcWatt(1, 100); w != 5 {
		t.Errorf("onder de 5 W moet 5 W worden, kreeg %d", w)
	}
	if w := pcWatt(50, 10); w != 5 {
		t.Errorf("50%% van 10 W = %d", w)
	}
	if v, _ := pcLees("1050"); v != 50 {
		t.Errorf("PC met kopcijfer: %v", v)
	}
	if maxWattVan("IC-705") != 10 || maxWattVan("IC-7300") != 100 {
		t.Error("maxWattVan")
	}
	if (Config{RigModel: "IC-705", MaxW: 0}).maxWatt() != 10 || (Config{MaxW: 50}).maxWatt() != 50 {
		t.Error("maxWatt")
	}
}
