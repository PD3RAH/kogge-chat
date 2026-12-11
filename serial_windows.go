// KOGGE Chat - chatmode voor de korte golf
// Copyright (c) 2026 Richard A. Hendriksen, PD3RAH
// Vrije software onder de MIT-licentie; zie het bestand LICENSE.

//go:build windows

package main

import (
	"fmt"
	"syscall"
	"unsafe"
)

var (
	kernel32            = syscall.NewLazyDLL("kernel32.dll")
	procGetCommState    = kernel32.NewProc("GetCommState")
	procSetCommState    = kernel32.NewProc("SetCommState")
	procSetCommTimeouts = kernel32.NewProc("SetCommTimeouts")
	procEscapeCommFunc  = kernel32.NewProc("EscapeCommFunction")
	procPurgeComm       = kernel32.NewProc("PurgeComm")
	procQueryDosDeviceW = kernel32.NewProc("QueryDosDeviceW")
)

type dcb struct {
	DCBlength  uint32
	BaudRate   uint32
	Flags      uint32
	wReserved  uint16
	XonLim     uint16
	XoffLim    uint16
	ByteSize   byte
	Parity     byte
	StopBits   byte
	XonChar    byte
	XoffChar   byte
	ErrorChar  byte
	EofChar    byte
	EvtChar    byte
	wReserved1 uint16
}

type commTimeouts struct {
	ReadIntervalTimeout         uint32
	ReadTotalTimeoutMultiplier  uint32
	ReadTotalTimeoutConstant    uint32
	WriteTotalTimeoutMultiplier uint32
	WriteTotalTimeoutConstant   uint32
}

type winPort struct {
	h syscall.Handle
}

func OpenSerial(name string, baud, stopBits int) (Port, error) {
	path, _ := syscall.UTF16PtrFromString(`\\.\` + name)
	h, err := syscall.CreateFile(path, syscall.GENERIC_READ|syscall.GENERIC_WRITE, 0, nil,
		syscall.OPEN_EXISTING, syscall.FILE_ATTRIBUTE_NORMAL, 0)
	if err != nil {
		return nil, fmt.Errorf("%s openen mislukt: %v (in gebruik door ander programma?)", name, err)
	}
	var d dcb
	d.DCBlength = uint32(unsafe.Sizeof(d))
	procGetCommState.Call(uintptr(h), uintptr(unsafe.Pointer(&d)))
	d.BaudRate = uint32(baud)
	d.Flags = 1 // fBinary; DTR/RTS-besturing uit, geen handshake
	d.ByteSize = 8
	d.Parity = 0
	if stopBits == 2 {
		d.StopBits = 2
	} else {
		d.StopBits = 0
	}
	if r, _, e := procSetCommState.Call(uintptr(h), uintptr(unsafe.Pointer(&d))); r == 0 {
		syscall.CloseHandle(h)
		return nil, fmt.Errorf("%s instellen mislukt: %v", name, e)
	}
	to := commTimeouts{0xFFFFFFFF, 0xFFFFFFFF, 50, 0, 1000}
	procSetCommTimeouts.Call(uintptr(h), uintptr(unsafe.Pointer(&to)))
	p := &winPort{h: h}
	p.SetRTS(false)
	p.SetDTR(false)
	p.Flush()
	return p, nil
}

func (p *winPort) Read(b []byte) (int, error) {
	var n uint32
	err := syscall.ReadFile(p.h, b, &n, nil)
	return int(n), err
}

func (p *winPort) Write(b []byte) (int, error) {
	var n uint32
	err := syscall.WriteFile(p.h, b, &n, nil)
	return int(n), err
}

func (p *winPort) esc(f uintptr) error {
	if r, _, e := procEscapeCommFunc.Call(uintptr(p.h), f); r == 0 {
		return e
	}
	return nil
}

func (p *winPort) SetRTS(on bool) error {
	if on {
		return p.esc(3)
	}
	return p.esc(4)
}

func (p *winPort) SetDTR(on bool) error {
	if on {
		return p.esc(5)
	}
	return p.esc(6)
}

func (p *winPort) Flush()       { procPurgeComm.Call(uintptr(p.h), 0x0008) } // PURGE_RXCLEAR
func (p *winPort) Close() error { return syscall.CloseHandle(p.h) }

func ListPorts() []string {
	var out []string
	buf := make([]uint16, 512)
	for i := 1; i <= 64; i++ {
		name, _ := syscall.UTF16PtrFromString(fmt.Sprintf("COM%d", i))
		r, _, _ := procQueryDosDeviceW.Call(uintptr(unsafe.Pointer(name)), uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
		if r != 0 {
			out = append(out, fmt.Sprintf("COM%d", i))
		}
	}
	return out
}
