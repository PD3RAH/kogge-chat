// KOGGE Chat - chatmode voor de korte golf
// Copyright (c) 2026 Richard A. Hendriksen, PD3RAH
// Vrije software onder de MIT-licentie; zie het bestand LICENSE.

//go:build !windows && !darwin

package main

import (
	"fmt"
	"os"
	"os/exec"
)

// openWindow probeert de browser van het bureaublad te openen. Lukt dat niet
// (een server zonder scherm, of een Chromebook-container zonder xdg-open),
// dan drukt het programma het adres af; dan open je het zelf.
func openWindow(url string) bool {
	for _, p := range []string{"xdg-open", "x-www-browser", "sensible-browser", "open"} {
		if _, err := exec.LookPath(p); err == nil {
			if err := exec.Command(p, url).Start(); err == nil {
				fmt.Println("KOGGE Chat draait op", url)
				return false
			}
		}
	}
	fmt.Println("Open in browser:", url)
	return false
}

func fatal(msg string) { fmt.Fprintln(os.Stderr, msg); os.Exit(1) }
