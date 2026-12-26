// KOGGE Chat - chatmode voor de korte golf
// Copyright (c) 2026 Richard A. Hendriksen, PD3RAH
// Vrije software onder de MIT-licentie; zie het bestand LICENSE.

package main

import (
	"encoding/json"
	"net/http"
	"os"
	"strings"
	"testing"
)

// Onder Instellingen staat waar het logboek ligt. Daar stond kogge_log.adi,
// terwijl het programma koggechat_log.adi schrijft (26-12-2026).
func TestLogboekPadKlopt(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("USERPROFILE", tmp)
	t.Setenv("HOME", tmp)
	cfg := *defaultConfig()
	cfg.DemoMode, cfg.MyCall = true, "PA3TEST"
	e := NewEngine(&cfg, NewHub())
	url, err := startServer(e, e.hub, 0)
	if err != nil {
		t.Fatal(err)
	}
	adifMu.Lock()
	err = schrijfADIFLocked("<CALL:7>PE1DEMO<EOR>\n")
	adifMu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	r, err := http.Get(strings.TrimSuffix(url, "/") + "/api/devices")
	if err != nil {
		t.Fatal(err)
	}
	defer r.Body.Close()
	var d struct {
		LogPath string `json:"logPath"`
	}
	if err := json.NewDecoder(r.Body).Decode(&d); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(d.LogPath)
	if err != nil {
		t.Fatalf("het getoonde logboek bestaat niet: %v", err)
	}
	if !strings.Contains(string(b), "PE1DEMO") {
		t.Errorf("het contact staat niet in %s", d.LogPath)
	}
}
