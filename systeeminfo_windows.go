// KOGGE Chat - chatmode voor de korte golf
// Copyright (c) 2026 Richard A. Hendriksen, PD3RAH
// Vrije software onder de MIT-licentie; zie het bestand LICENSE.

package main

// Wat voor computer en welke Windows, om in het feedbackformulier voor te
// stellen. Alleen de standaardbibliotheek: RtlGetVersion uit ntdll (die liegt
// niet over de versie, zoals GetVersionEx doet), de processornaam uit het
// register en het geheugen via GlobalMemoryStatusEx.

import (
	"fmt"
	"syscall"
	"unsafe"
)

var (
	ntdll                 = syscall.NewLazyDLL("ntdll.dll")
	pRtlGetVersion        = ntdll.NewProc("RtlGetVersion")
	advapi32si            = syscall.NewLazyDLL("advapi32.dll")
	pRegGetValueW         = advapi32si.NewProc("RegGetValueW")
	kernel32si            = syscall.NewLazyDLL("kernel32.dll")
	pGlobalMemoryStatusEx = kernel32si.NewProc("GlobalMemoryStatusEx")
)

type osVersionInfoEx struct {
	Size, Major, Minor, Build, Platform uint32
	CSD                                 [128]uint16
	SPMajor, SPMinor, Suite             uint16
	Product, Reserved                   byte
}

type memStatusEx struct {
	Length, Load                                     uint32
	TotalPhys, AvailPhys, TotalPage, AvailPage       uint64
	TotalVirtual, AvailVirtual, AvailExtendedVirtual uint64
}

func regString(key, value string) string {
	k, _ := syscall.UTF16PtrFromString(key)
	v, _ := syscall.UTF16PtrFromString(value)
	buf := make([]uint16, 256)
	n := uint32(len(buf) * 2)
	const hklm = 0x80000002
	const rrfString = 0x00000002
	r, _, _ := pRegGetValueW.Call(hklm, uintptr(unsafe.Pointer(k)), uintptr(unsafe.Pointer(v)),
		rrfString, 0, uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&n)))
	if r != 0 {
		return ""
	}
	return syscall.UTF16ToString(buf)
}

func besturingssysteem() string {
	var vi osVersionInfoEx
	vi.Size = uint32(unsafe.Sizeof(vi))
	pRtlGetVersion.Call(uintptr(unsafe.Pointer(&vi)))
	naam := "Windows"
	switch {
	case vi.Major == 10 && vi.Build >= 22000:
		naam = "Windows 11"
	case vi.Major == 10:
		naam = "Windows 10"
	case vi.Major == 6 && vi.Minor == 3:
		naam = "Windows 8.1"
	}
	disp := regString(`SOFTWARE\Microsoft\Windows NT\CurrentVersion`, "DisplayVersion")
	s := naam
	if disp != "" {
		s += " " + disp
	}
	return fmt.Sprintf("%s (build %d)", s, vi.Build)
}

func computerInfo() string {
	cpu := regString(`HARDWARE\DESCRIPTION\System\CentralProcessor\0`, "ProcessorNameString")
	var m memStatusEx
	m.Length = uint32(unsafe.Sizeof(m))
	ram := ""
	if r, _, _ := pGlobalMemoryStatusEx.Call(uintptr(unsafe.Pointer(&m))); r != 0 {
		ram = fmt.Sprintf("%d GB RAM", (m.TotalPhys+(1<<29))>>30)
	}
	switch {
	case cpu != "" && ram != "":
		return cpu + ", " + ram
	case cpu != "":
		return cpu
	}
	return ram
}
