// KOGGE Chat - chatmode voor de korte golf
// Copyright (c) 2026 Richard A. Hendriksen, PD3RAH
// Vrije software onder de MIT-licentie; zie het bestand LICENSE.

//go:build windows

package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"unsafe"
)

// openWindow opent de interface als app-venster in Microsoft Edge (of Chrome).
// Retourneert true als gewacht is tot het venster gesloten werd.
func openWindow(url string) bool {
	cands := []string{
		filepath.Join(os.Getenv("ProgramFiles(x86)"), `Microsoft\Edge\Application\msedge.exe`),
		filepath.Join(os.Getenv("ProgramFiles"), `Microsoft\Edge\Application\msedge.exe`),
		filepath.Join(os.Getenv("ProgramFiles"), `Google\Chrome\Application\chrome.exe`),
		filepath.Join(os.Getenv("ProgramFiles(x86)"), `Google\Chrome\Application\chrome.exe`),
		filepath.Join(os.Getenv("LOCALAPPDATA"), `Google\Chrome\Application\chrome.exe`),
	}
	prof := filepath.Join(os.Getenv("LOCALAPPDATA"), "KOGGEChat", "venster")
	for _, exe := range cands {
		if _, err := os.Stat(exe); err != nil {
			continue
		}
		cmd := exec.Command(exe, "--app="+url, "--user-data-dir="+prof, "--window-size=1560,960",
			"--no-first-run", "--no-default-browser-check", "--disable-features=Translate,msEdgeSidebar")
		if err := cmd.Start(); err != nil {
			continue
		}
		// De handleiding kan hetzelfde browserproces blijven gebruiken.
		// Laat wachtOpVenster bepalen wanneer de set moet stoppen.
		go cmd.Wait()
		return false
	}
	exec.Command("rundll32", "url.dll,FileProtocolHandler", url).Start()
	return false
}

func fatal(msg string) {
	u32 := syscall.NewLazyDLL("user32.dll")
	t, _ := syscall.UTF16PtrFromString(msg)
	c, _ := syscall.UTF16PtrFromString("KOGGE Chat")
	u32.NewProc("MessageBoxW").Call(0, uintptr(unsafe.Pointer(t)), uintptr(unsafe.Pointer(c)), 0x10)
	os.Exit(1)
}
