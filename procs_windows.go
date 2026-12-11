// KOGGE Chat - chatmode voor de korte golf
// Copyright (c) 2026 Richard A. Hendriksen, PD3RAH
// Vrije software onder de MIT-licentie; zie het bestand LICENSE.

package main

// Hulp bij een bezette COM-poort. Windows laat een poort maar door één
// programma tegelijk openen; wie hem vasthoudt is van buitenaf niet op te
// vragen zonder stuurprogramma's van derden. Wat wel kan: kijken welke
// bekende CAT-programma's draaien en die netjes afsluiten, zodat de poort
// vanzelf vrijkomt.

import (
	"sort"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

type ProcInfo struct {
	PID    int    `json:"pid"`
	Naam   string `json:"naam"`
	Titel  string `json:"titel"`  // venstertitel, als die er is
	Bekend bool   `json:"bekend"` // staat in de lijst met CAT-programma's
	Zelf   bool   `json:"zelf"`   // dit is KOGGE Chat zelf
}

// catProgramma's: namen van programma's die bekend staan om CAT over een
// seriële poort. Kleine letters, zonder .exe.
var catProgs = map[string]string{
	"wsjtx": "WSJT-X", "jt9": "WSJT-X (decoder)", "jtdx": "JTDX", "js8call": "JS8Call",
	"fldigi": "fldigi", "flrig": "flrig", "flamp": "FLAMP", "varac": "VarAC",
	"omnirig": "OmniRig", "commander": "DXLab Commander", "hrdlogbook": "Ham Radio Deluxe",
	"hrd": "Ham Radio Deluxe", "rigctld": "Hamlib rigctld", "rigctl": "Hamlib rigctl",
	"n1mm logger+": "N1MM Logger+", "log4om": "Log4OM", "mixw": "MixW", "winlink express": "Winlink",
	"rms express": "Winlink", "vara": "VARA", "vara fm": "VARA FM", "soundmodem": "soundmodem",
	"mmsstv": "MMSSTV", "mmtty": "MMTTY", "ft8cn": "FT8CN", "gridtracker": "GridTracker",
	"kogge": "KOGGE", "koggechat": "KOGGE Chat", "koggemonitor": "KOGGE Monitor",
	"elfsteden-log": "Elfsteden-log", "elfstedenlog": "Elfsteden-log", "pacc-log": "PACC-log",
	"cw station": "CW Station", "sstv station": "SSTV Station", "psk63 station": "PSK63 Station",
	"sdr station": "SDR Station", "rtty station": "RTTY Station",
}

// stukjes die ook op een CAT-programma wijzen, voor namen die hierboven niet
// precies staan (bv. "wsjtx-2.7.0.exe" of "KOGGE Chat 2.3.exe")
var catDelen = []string{"kogge", "wsjt", "jtdx", "fldigi", "flrig", "omnirig", "hamlib",
	"rigctl", "varac", " station", "-log", "winlink", "js8"}

var (
	user32                = syscall.NewLazyDLL("user32.dll")
	procSnapshot          = kernel32.NewProc("CreateToolhelp32Snapshot")
	procProcess32FirstW   = kernel32.NewProc("Process32FirstW")
	procProcess32NextW    = kernel32.NewProc("Process32NextW")
	procOpenProcess       = kernel32.NewProc("OpenProcess")
	procTerminateProcess  = kernel32.NewProc("TerminateProcess")
	procEnumWindows       = user32.NewProc("EnumWindows")
	procGetWindowThreadID = user32.NewProc("GetWindowThreadProcessId")
	procGetWindowTextW    = user32.NewProc("GetWindowTextW")
	procIsWindowVisible   = user32.NewProc("IsWindowVisible")
	procPostMessageW      = user32.NewProc("PostMessageW")
)

type processEntry32 struct {
	Size            uint32
	Usage           uint32
	ProcessID       uint32
	DefaultHeapID   uintptr
	ModuleID        uint32
	Threads         uint32
	ParentProcessID uint32
	PriClassBase    int32
	Flags           uint32
	ExeFile         [260]uint16
}

// Processen geeft de draaiende programma's die met CAT te maken kunnen
// hebben, met hun venstertitel erbij.
func Processen() []ProcInfo {
	const th32csSnapProcess = 0x00000002
	h, _, _ := procSnapshot.Call(th32csSnapProcess, 0)
	if h == uintptr(syscall.InvalidHandle) {
		return nil
	}
	defer syscall.CloseHandle(syscall.Handle(h))

	titels := vensterTitels()
	zelf := uint32(syscall.Getpid())
	var uit []ProcInfo
	var e processEntry32
	e.Size = uint32(unsafe.Sizeof(e))
	r, _, _ := procProcess32FirstW.Call(h, uintptr(unsafe.Pointer(&e)))
	for r != 0 {
		naam := syscall.UTF16ToString(e.ExeFile[:])
		kaal := strings.ToLower(strings.TrimSuffix(naam, ".exe"))
		mooi, bekend := catProgs[kaal]
		if !bekend {
			for _, d := range catDelen {
				if strings.Contains(kaal, d) {
					mooi, bekend = naam, true
					break
				}
			}
		}
		if bekend {
			uit = append(uit, ProcInfo{PID: int(e.ProcessID), Naam: mooi,
				Titel: titels[e.ProcessID], Bekend: true, Zelf: e.ProcessID == zelf})
		}
		r, _, _ = procProcess32NextW.Call(h, uintptr(unsafe.Pointer(&e)))
	}
	// KOGGE Chat zelf achteraan; die wil je zelden afsluiten
	sort.SliceStable(uit, func(i, j int) bool {
		if uit[i].Zelf != uit[j].Zelf {
			return uit[j].Zelf
		}
		return uit[i].Naam < uit[j].Naam
	})
	return uit
}

// vensterTitels koppelt proces-ID's aan de titel van hun zichtbare venster.
func vensterTitels() map[uint32]string {
	uit := map[uint32]string{}
	cb := syscall.NewCallback(func(hwnd syscall.Handle, lparam uintptr) uintptr {
		if v, _, _ := procIsWindowVisible.Call(uintptr(hwnd)); v == 0 {
			return 1
		}
		buf := make([]uint16, 256)
		n, _, _ := procGetWindowTextW.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&buf[0])), 256)
		if n == 0 {
			return 1
		}
		var pid uint32
		procGetWindowThreadID.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&pid)))
		if _, al := uit[pid]; !al {
			uit[pid] = syscall.UTF16ToString(buf[:n])
		}
		return 1
	})
	procEnumWindows.Call(cb, 0)
	return uit
}

// SluitProces vraagt een programma te stoppen: eerst netjes (WM_CLOSE naar
// zijn vensters), en pas als het na een paar seconden nog draait met harde
// hand. Zo krijgt het programma de kans zijn poort en instellingen netjes
// weg te schrijven.
func SluitProces(pid int, forceren bool) error {
	const wmClose = 0x0010
	gestuurd := false
	cb := syscall.NewCallback(func(hwnd syscall.Handle, lparam uintptr) uintptr {
		var p uint32
		procGetWindowThreadID.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&p)))
		if int(p) == pid {
			procPostMessageW.Call(uintptr(hwnd), wmClose, 0, 0)
			gestuurd = true
		}
		return 1
	})
	procEnumWindows.Call(cb, 0)

	for i := 0; i < 24 && gestuurd; i++ { // hooguit zes seconden geduld
		time.Sleep(250 * time.Millisecond)
		if !ProcesDraait(pid) {
			return nil
		}
	}
	if !ProcesDraait(pid) {
		return nil
	}
	if !forceren {
		if gestuurd {
			return errVriendelijk("het programma sluit niet uit zichzelf; forceren?")
		}
		return errVriendelijk("dit programma heeft geen venster om te sluiten; forceren?")
	}
	const processTerminate = 0x0001
	h, _, _ := procOpenProcess.Call(processTerminate, 0, uintptr(pid))
	if h == 0 {
		return errVriendelijk("afbreken mislukt; start KOGGE Chat als beheerder of sluit het programma zelf")
	}
	defer syscall.CloseHandle(syscall.Handle(h))
	if r, _, _ := procTerminateProcess.Call(h, 1); r == 0 {
		return errVriendelijk("afbreken mislukt")
	}
	time.Sleep(600 * time.Millisecond)
	return nil
}

// ProcesDraait zegt of een proces-ID nog bestaat.
func ProcesDraait(pid int) bool {
	for _, p := range Processen() {
		if p.PID == pid {
			return true
		}
	}
	// ook buiten de bekende lijst kijken: het proces kan van naam veranderen
	const processQueryLimited = 0x1000
	h, _, _ := procOpenProcess.Call(processQueryLimited, 0, uintptr(pid))
	if h == 0 {
		return false
	}
	defer syscall.CloseHandle(syscall.Handle(h))
	var code uint32
	if err := syscall.GetExitCodeProcess(syscall.Handle(h), &code); err == nil {
		return code == 259 // STILL_ACTIVE
	}
	return true
}

func procsMogelijk() bool { return true }
