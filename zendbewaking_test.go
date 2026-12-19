// KOGGE Chat - chatmode voor de korte golf
// Copyright (c) 2026 Richard A. Hendriksen, PD3RAH
// Vrije software onder de MIT-licentie; zie het bestand LICENSE.

package main

import (
	"testing"
	"time"
)

// Een zender die blijft hangen - het afspelen komt niet terug, bijvoorbeeld
// omdat een USB-audioapparaat vastloopt - moet na de ingestelde tijd worden
// losgelaten, ook als de gebruiker niet ingrijpt.
func TestZendbewakingLaatLos(t *testing.T) {
	cfg := *defaultConfig()
	cfg.Watchdog = 6
	e := NewEngine(&cfg, NewHub())
	stop := make(chan struct{})
	e.mu.Lock()
	e.transmitting = true
	e.txStop = stop
	e.mu.Unlock()

	t0 := time.Now()
	e.zendBewaking(t0) // begint te tellen
	e.zendBewaking(t0.Add(5 * time.Minute))
	select {
	case <-stop:
		t.Fatal("na 5 minuten al losgelaten; de grens staat op 6")
	default:
	}
	e.zendBewaking(t0.Add(6*time.Minute + time.Second))
	select {
	case <-stop:
	default:
		t.Fatal("na ruim 6 minuten zenden is de uitzending niet afgebroken")
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.txStop != nil {
		t.Fatal("txStop staat na het loslaten nog")
	}
}

// De langste burst die het protocol kent mag de bewaking nooit afkappen.
func TestZendbewakingLangsteBurst(t *testing.T) {
	cfg := *defaultConfig()
	e := NewEngine(&cfg, NewHub())
	stop := make(chan struct{})
	e.mu.Lock()
	e.transmitting = true
	e.txStop = stop
	e.mu.Unlock()
	t0 := time.Now()
	e.zendBewaking(t0)
	e.zendBewaking(t0.Add(150 * time.Second)) // CHAT-N, 24 blokken: 146 s
	select {
	case <-stop:
		t.Fatal("een gewone lange burst werd afgebroken")
	default:
	}
	// na het zenden telt de bewaking opnieuw vanaf nul
	e.mu.Lock()
	e.transmitting = false
	e.mu.Unlock()
	e.zendBewaking(t0.Add(151 * time.Second))
	if !e.zendSinds.IsZero() {
		t.Fatal("de teller is na het zenden niet teruggezet")
	}
}

func TestZendbewakingMeldingVertaald(t *testing.T) {
	nl := "Zendbewaking: de zender stond langer dan 6 minuten aan en is losgelaten. Controleer de audio-uitgang en de verbinding met de set."
	if en := vertaalMelding("en", nl); en == nl || en == "" {
		t.Fatalf("niet vertaald: %q", en)
	}
}
