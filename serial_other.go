// KOGGE Chat - chatmode voor de korte golf
// Copyright (c) 2026 Richard A. Hendriksen, PD3RAH
// Vrije software onder de MIT-licentie; zie het bestand LICENSE.

//go:build !windows && !linux && !darwin

package main

import "errors"

func OpenSerial(name string, baud, stopBits int) (Port, error) {
	return nil, errors.New("seriële poorten alleen ondersteund op Windows in deze build")
}

func ListPorts() []string { return nil }
