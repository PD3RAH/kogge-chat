// KOGGE Chat - chatmode voor de korte golf
// Copyright (c) 2026 Richard A. Hendriksen, PD3RAH
// Vrije software onder de MIT-licentie; zie het bestand LICENSE.

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"kogge/modem"
)

// Verbinden op 40 m, tijdens het contact naar 20 m, dan loggen: in het
// logboek hoort 40 m (QSO met DD7HZ, 23-12-2026).
func TestLogboekHoudtBandVanBegin(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("USERPROFILE", os.Getenv("HOME"))
	n := &nepCATSet{}
	e := engineMetNepSet(t, n)
	e.mu.Lock()
	e.cfg.Band, e.cfg.MyCall = "40m", "PA3TEST"
	e.mu.Unlock()
	c := NewChatEngine(e)
	c.mu.Lock()
	c.onEvent(modem.ChatEvent{Kind: "connect", Call: "PE1DEMO", Grid: "JO62", SNR: -8})
	c.mu.Unlock()
	e.mu.Lock()
	e.cfg.Band = "20m"
	e.mu.Unlock()
	c.LogNow()
	tot := time.Now().Add(3 * time.Second)
	for time.Now().Before(tot) {
		e.mu.Lock()
		n := len(e.qsoLog)
		e.mu.Unlock()
		if n > 0 {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if len(e.qsoLog) != 1 || e.qsoLog[0].Band != "40m" {
		t.Fatalf("logboek: %+v", e.qsoLog)
	}
	adi, err := os.ReadFile(filepath.Join(docDir(), "koggechat_log.adi"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(adi), "<BAND:3>40m") || !strings.Contains(string(adi), "<PROGRAMID:10>KOGGE Chat") {
		t.Fatalf("ADIF:\n%s", adi)
	}
}
