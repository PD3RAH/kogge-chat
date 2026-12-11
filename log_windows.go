// KOGGE Chat - chatmode voor de korte golf
// Copyright (c) 2026 Richard A. Hendriksen, PD3RAH
// Vrije software onder de MIT-licentie; zie het bestand LICENSE.

//go:build windows

package main

import (
	"os"
	"syscall"
)

const stdFout = ^uintptr(11) // STD_ERROR_HANDLE is -12, als zonder teken

var setStdHandle = syscall.NewLazyDLL("kernel32.dll").NewProc("SetStdHandle")

// vangFoutenOp stuurt het foutkanaal naar het logboek.
//
// Een Windows-programma zonder console heeft geen foutkanaal: wat de
// Go-omgeving daar bij een onverwachte fout naartoe schrijft - de hele
// uitleg met regelnummers - verdwijnt dan in het niets, en het programma is
// weg zonder een spoor. Door het foutkanaal naar kogge.log te laten wijzen
// staat zo'n fout gewoon in het logboek, en is achteraf te zien wat er
// gebeurde.
func vangFoutenOp(lf *os.File) {
	if lf == nil {
		return
	}
	setStdHandle.Call(stdFout, uintptr(lf.Fd()))
	os.Stderr = lf
}
