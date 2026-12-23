// KOGGE Chat - chatmode voor de korte golf
// Copyright (c) 2026 Richard A. Hendriksen, PD3RAH
// Vrije software onder de MIT-licentie; zie het bestand LICENSE.

package main

import "testing"

// metersZonderALC: een set die tijdens zenden wel vermogen meldt, maar de
// ALC-meter niet geeft.
type metersZonderALC struct{ nepCATSet }

func (m *metersZonderALC) MeterSet(bool) (Meters, error) {
	return Meters{PO: 31, OK: true}, nil
}

// Een ontbrekende ALC-meter mag niet als "ALC is nul" meetellen; anders
// draait de automatische regeling het zendniveau omhoog (review 23-12-2026).
func TestOntbrekendeALCTeltNietAlsMeting(t *testing.T) {
	n := &metersZonderALC{}
	e := engineMetNepSet(t, &n.nepCATSet)
	e.rig.rig = n
	e.rig.StartALCMeting()
	e.rig.SetTransmitting(true)
	for i := 0; i < 5; i++ {
		e.rig.Poll()
	}
	if _, _, metingen := e.rig.ALCPiek(); metingen != 0 {
		t.Fatalf("%d ALC-metingen geteld zonder ALC-meter", metingen)
	}
}
