// KOGGE Chat - chatmode voor de korte golf
// Copyright (c) 2026 Richard A. Hendriksen, PD3RAH
// Vrije software onder de MIT-licentie; zie het bestand LICENSE.

package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestVergelijkVersie(t *testing.T) {
	gevallen := []struct {
		a, b string
		uit  int
	}{
		{"3.2.0", "3.1.6", 1},
		{"3.1.6", "3.2.0", -1},
		{"3.1.6", "3.1.6", 0},
		{"3.10.0", "3.9.9", 1},     // tien is meer dan negen, niet minder
		{"3.2", "3.2.0", 0},        // ontbrekend stuk telt als nul
		{"3.2.1", "3.2", 1},        //
		{"3.2.0 bèta", "3.2.0", 0}, // de fase telt niet mee
		{"", "3.1.6", -1},          // onzin levert nooit een melding op
		{"onzin", "3.1.6", -1},
	}
	for _, g := range gevallen {
		if uit := VergelijkVersie(g.a, g.b); uit != g.uit {
			t.Errorf("VergelijkVersie(%q, %q) = %d, verwacht %d", g.a, g.b, uit, g.uit)
		}
	}
}

// Een nepserver met een versiebestand erop: komt de melding eruit, en blijft
// hij weg als de versie niet nieuwer is?
func TestUpdaterKijkt(t *testing.T) {
	var body string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(body))
	}))
	defer srv.Close()

	cfg := &Config{UpdateKijken: true, UpdateURL: srv.URL}
	u := NewUpdater(func() *Config { return cfg }, func(f func(*Config)) { f(cfg) })

	body = `{"chat":{"versie":"9.9.9","fase":"bèta","pagina":"https://koggemode.org/chat.html",
	         "bestand":"https://koggemode.org/downloads/x.exe","nieuw":{"nl":"van alles"}}}`
	nieuwer, err := u.Kijk(context.Background())
	if err != nil || !nieuwer {
		t.Fatalf("nieuwere versie niet gezien: nieuwer=%v err=%v", nieuwer, err)
	}
	st := u.Stand()
	if st["versie"] != "9.9.9" || st["weg"] != false {
		t.Errorf("stand klopt niet: %v", st)
	}

	// wegklikken: dezelfde versie meldt zich niet opnieuw
	u.Wegklikken()
	if cfg.UpdateGezien != "9.9.9" {
		t.Errorf("weggeklikte versie niet bewaard: %q", cfg.UpdateGezien)
	}
	if st := u.Stand(); st["weg"] != true {
		t.Errorf("weggeklikt maar nog steeds in beeld: %v", st)
	}

	// een oudere versie op de server levert nooit een melding op
	body = `{"chat":{"versie":"0.0.1"}}`
	if nieuwer, _ := u.Kijk(context.Background()); nieuwer {
		t.Error("oudere versie werd als nieuwer gezien")
	}

	// en onzin ook niet
	body = `dit is geen json`
	if nieuwer, err := u.Kijk(context.Background()); nieuwer || err == nil {
		t.Error("onleesbaar versiebestand had een fout moeten geven")
	}
	if st := u.Stand(); st["fout"] == nil {
		t.Error("de fout komt niet op het scherm")
	}
}
