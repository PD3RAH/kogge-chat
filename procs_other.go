// KOGGE Chat - chatmode voor de korte golf
// Copyright (c) 2026 Richard A. Hendriksen, PD3RAH
// Vrije software onder de MIT-licentie; zie het bestand LICENSE.

//go:build !windows

package main

// Buiten Windows deelt het stuurprogramma een seriële poort niet op dezelfde
// manier uit, en programma's afsluiten hoort daar bij het systeem zelf.
// Daarom doet dit hier niets.

type ProcInfo struct {
	PID    int    `json:"pid"`
	Naam   string `json:"naam"`
	Titel  string `json:"titel"`
	Bekend bool   `json:"bekend"`
	Zelf   bool   `json:"zelf"`
}

func Processen() []ProcInfo { return nil }

func SluitProces(pid int, forceren bool) error {
	return errVriendelijk("programma's afsluiten kan alleen op Windows")
}

func ProcesDraait(pid int) bool { return false }

func procsMogelijk() bool { return false }
