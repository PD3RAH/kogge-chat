//go:build !windows

// KOGGE Chat - chatmode voor de korte golf
// Copyright (c) 2026 Richard A. Hendriksen, PD3RAH
// Vrije software onder de MIT-licentie; zie het bestand LICENSE.

package main

import "runtime"

func besturingssysteem() string { return runtime.GOOS + " " + runtime.GOARCH }
func computerInfo() string      { return "" }
