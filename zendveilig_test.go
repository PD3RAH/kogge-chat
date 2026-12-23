// KOGGE Chat - chatmode voor de korte golf
// Copyright (c) 2026 Richard A. Hendriksen, PD3RAH
// Vrije software onder de MIT-licentie; zie het bestand LICENSE.

package main

import (
	"errors"
	"strings"
	"testing"
)

// controleUit is een audio-uitgang die vooraf kan weigeren, of bij het
// afspelen in paniek raakt.
type controleUit struct {
	checkFout error
	paniek    bool
	gespeeld  int
}

func (c *controleUit) Rate() int          { return 48000 }
func (c *controleUit) Check(string) error { return c.checkFout }
func (c *controleUit) Play(string, []float64, <-chan struct{}) error {
	c.gespeeld++
	if c.paniek {
		panic("kapotte driver")
	}
	return nil
}

func telLog(n *nepCATSet, naam string) int {
	n.mu.Lock()
	defer n.mu.Unlock()
	k := 0
	for _, l := range n.log {
		if l == naam {
			k++
		}
	}
	return k
}

func TestZendVeiligGeenPTTZonderAudio(t *testing.T) {
	rig := &nepCATSet{}
	e := engineMetNepSet(t, rig)
	uit := &controleUit{checkFout: errors.New("apparaat weg")}
	g, err := e.zendVeilig(uit, "USB Audio CODEC", make([]float64, 10), make(chan struct{}), 0)
	if g || err == nil || !strings.Contains(err.Error(), "apparaat weg") {
		t.Fatalf("gezonden=%v err=%v", g, err)
	}
	if telLog(rig, "ptt-aan") != 0 {
		t.Fatal("PTT ging aan terwijl de audio-uitgang er niet is")
	}
}

func TestZendVeiligGeenAudioBijPTTFout(t *testing.T) {
	rig := &nepCATSet{aanFaalt: true}
	e := engineMetNepSet(t, rig)
	uit := &controleUit{}
	g, err := e.zendVeilig(uit, "", make([]float64, 10), make(chan struct{}), 0)
	if g || err == nil {
		t.Fatalf("gezonden=%v err=%v", g, err)
	}
	if uit.gespeeld != 0 {
		t.Fatal("audio afgespeeld terwijl PTT-aan mislukte")
	}
	if telLog(rig, "ptt-uit") == 0 {
		t.Fatal("PTT niet losgelaten na mislukte PTT-aan (antwoord kan verloren zijn)")
	}
}

func TestZendVeiligLaatLosBijPaniek(t *testing.T) {
	rig := &nepCATSet{}
	e := engineMetNepSet(t, rig)
	uit := &controleUit{paniek: true}
	g, err := e.zendVeilig(uit, "", make([]float64, 10), make(chan struct{}), 0)
	if g || err == nil || !strings.Contains(err.Error(), "interne fout") {
		t.Fatalf("gezonden=%v err=%v", g, err)
	}
	if telLog(rig, "ptt-uit") == 0 {
		t.Fatal("PTT niet losgelaten na een panic tijdens het zenden")
	}
}
