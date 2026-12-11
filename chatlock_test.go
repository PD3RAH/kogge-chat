// KOGGE Chat - chatmode voor de korte golf
// Copyright (c) 2026 Richard A. Hendriksen, PD3RAH
// Vrije software onder de MIT-licentie; zie het bestand LICENSE.

package main

import (
	"testing"
	"time"
)

// De berichtenlijst voor het scherm moet een EIGEN slot hebben. Hij wordt
// gevuld vanuit SendText en SendPhoto, en die houden het slot van de
// chatmotor al vast. Zou bewaarMsg datzelfde slot pakken, dan loopt het
// programma meteen klem en hangt ook het ophalen van de berichten.
func TestBerichtenlijstHeeftEigenSlot(t *testing.T) {
	c := &ChatEngine{}
	klaar := make(chan struct{})
	go func() {
		defer close(klaar)
		c.mu.Lock() // zoals SendText dat doet
		defer c.mu.Unlock()
		c.bewaarMsg(map[string]any{"kind": "text", "text": "test"})
	}()
	select {
	case <-klaar:
	case <-time.After(3 * time.Second):
		t.Fatal("bewaarMsg loopt klem als het slot van de chatmotor al vastzit")
	}

	// en ophalen mag niet wachten op dat slot
	c.mu.Lock()
	gelezen := make(chan int, 1)
	go func() { gelezen <- len(c.Msgs()) }()
	select {
	case n := <-gelezen:
		c.mu.Unlock()
		if n != 1 {
			t.Errorf("%d berichten bewaard, verwacht 1", n)
		}
	case <-time.After(3 * time.Second):
		c.mu.Unlock()
		t.Fatal("Msgs() wacht op het slot van de chatmotor")
	}
}
