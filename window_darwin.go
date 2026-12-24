// KOGGE Chat - chatmode voor de korte golf
// Copyright (c) 2026 Richard A. Hendriksen, PD3RAH
// Vrije software onder de MIT-licentie; zie het bestand LICENSE.

//go:build darwin

package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
)

// openWindow opent KOGGE Chat als eigen venster in Chrome of Edge als die er
// zijn (zoals op Windows), anders in de standaardbrowser (Safari).
func openWindow(url string) bool {
	home, _ := os.UserHomeDir()
	prof := filepath.Join(home, "Library", "Application Support", "KOGGEChat", "venster")
	for _, app := range []string{"Google Chrome", "Microsoft Edge", "Chromium", "Brave Browser"} {
		pad := "/Applications/" + app + ".app"
		if _, err := os.Stat(pad); err != nil {
			continue
		}
		cmd := exec.Command("open", "-na", pad, "--args", "--app="+url, "--user-data-dir="+prof,
			"--window-size=1560,960", "--no-first-run", "--no-default-browser-check", "--disable-features=Translate")
		if err := cmd.Run(); err == nil {
			return false
		}
	}
	if err := exec.Command("open", url).Run(); err != nil {
		fmt.Println("Open in browser:", url)
	}
	return false
}

func fatal(msg string) {
	fmt.Fprintln(os.Stderr, msg)
	// zonder terminal ziet niemand stderr: toon het ook als venstertje
	exec.Command("osascript", "-e", "display alert "+strconv.Quote("KOGGE Chat")+" message "+strconv.Quote(msg)+" as critical").Run()
	os.Exit(1)
}
