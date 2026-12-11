// KOGGE Chat - de installer starten (Windows)
// Copyright (c) 2026 Richard A. Hendriksen, PD3RAH
// Vrije software onder de MIT-licentie; zie het bestand LICENSE.

package main

import (
	"fmt"
	"syscall"
	"unsafe"
)

// startInstaller opent de installer zoals een dubbelklik dat doet
// (ShellExecute), zodat Windows om beheerderstoestemming kan vragen.
func startInstaller(pad string) error {
	shell32 := syscall.NewLazyDLL("shell32.dll")
	proc := shell32.NewProc("ShellExecuteW")
	werk, _ := syscall.UTF16PtrFromString("open")
	bestand, err := syscall.UTF16PtrFromString(pad)
	if err != nil {
		return err
	}
	r, _, _ := proc.Call(0, uintptr(unsafe.Pointer(werk)), uintptr(unsafe.Pointer(bestand)), 0, 0, 1)
	if r <= 32 {
		return fmt.Errorf("de installer kon niet starten (code %d)", r)
	}
	return nil
}
