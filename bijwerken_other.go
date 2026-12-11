//go:build !windows

// KOGGE Chat - de installer starten (niet-Windows)
// Copyright (c) 2026 Richard A. Hendriksen, PD3RAH
// Vrije software onder de MIT-licentie; zie het bestand LICENSE.

package main

import "errors"

func startInstaller(pad string) error {
	return errors.New("bijwerken met de installer kan alleen op Windows; het bestand staat in " + pad)
}
