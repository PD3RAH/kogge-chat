// KOGGE Chat - chatmode voor de korte golf
// Copyright (c) 2026 Richard A. Hendriksen, PD3RAH
// Vrije software onder de MIT-licentie; zie het bestand LICENSE.

//go:build windows

package main

import (
	"errors"
	"fmt"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

var (
	winmm               = syscall.NewLazyDLL("winmm.dll")
	pWaveInGetNumDevs   = winmm.NewProc("waveInGetNumDevs")
	pWaveInGetDevCapsW  = winmm.NewProc("waveInGetDevCapsW")
	pWaveInOpen         = winmm.NewProc("waveInOpen")
	pWaveInPrepare      = winmm.NewProc("waveInPrepareHeader")
	pWaveInUnprepare    = winmm.NewProc("waveInUnprepareHeader")
	pWaveInAddBuffer    = winmm.NewProc("waveInAddBuffer")
	pWaveInStart        = winmm.NewProc("waveInStart")
	pWaveInReset        = winmm.NewProc("waveInReset")
	pWaveInClose        = winmm.NewProc("waveInClose")
	pWaveOutGetNumDevs  = winmm.NewProc("waveOutGetNumDevs")
	pWaveOutGetDevCapsW = winmm.NewProc("waveOutGetDevCapsW")
	pWaveOutOpen        = winmm.NewProc("waveOutOpen")
	pWaveOutPrepare     = winmm.NewProc("waveOutPrepareHeader")
	pWaveOutUnprepare   = winmm.NewProc("waveOutUnprepareHeader")
	pWaveOutWrite       = winmm.NewProc("waveOutWrite")
	pWaveOutReset       = winmm.NewProc("waveOutReset")
	pWaveOutClose       = winmm.NewProc("waveOutClose")
	pVirtualAlloc       = kernel32.NewProc("VirtualAlloc")
	pVirtualFree        = kernel32.NewProc("VirtualFree")
)

const (
	audioRate   = 48000
	waveMapper  = 0xFFFFFFFF
	whdrDone    = 1
	inBufFrames = 4800 // 100 ms
	nInBufs     = 8
)

type waveFormatEx struct {
	FormatTag      uint16
	Channels       uint16
	SamplesPerSec  uint32
	AvgBytesPerSec uint32
	BlockAlign     uint16
	BitsPerSample  uint16
	CbSize         uint16
}

type waveHdr struct {
	Data          uintptr
	BufferLength  uint32
	BytesRecorded uint32
	User          uintptr
	Flags         uint32
	Loops         uint32
	Next          uintptr
	Reserved      uintptr
}

type waveCaps struct {
	Mid, Pid      uint16
	DriverVersion uint32
	Name          [32]uint16
	Formats       uint32
	Channels      uint16
	Reserved      uint16
	Support       uint32
}

func valloc(n int) uintptr {
	p, _, _ := pVirtualAlloc.Call(0, uintptr(n), 0x3000, 0x04) // MEM_COMMIT|RESERVE, RW
	return p
}

func vfree(p uintptr) { pVirtualFree.Call(p, 0, 0x8000) }

func ListAudio() (ins, outs []string) {
	n, _, _ := pWaveInGetNumDevs.Call()
	for i := uintptr(0); i < n; i++ {
		var c waveCaps
		pWaveInGetDevCapsW.Call(i, uintptr(unsafe.Pointer(&c)), 80)
		ins = append(ins, syscall.UTF16ToString(c.Name[:]))
	}
	n, _, _ = pWaveOutGetNumDevs.Call()
	for i := uintptr(0); i < n; i++ {
		var c waveCaps
		pWaveOutGetDevCapsW.Call(i, uintptr(unsafe.Pointer(&c)), 84)
		outs = append(outs, syscall.UTF16ToString(c.Name[:]))
	}
	return
}

// devID zoekt het apparaat op naam. Een lege naam betekent: de standaard-
// geluidskaart van Windows. Een naam die er niet (meer) is, geeft een fout
// in plaats van stilletjes de standaardkaart te nemen: dan zou de audio naar
// de luidsprekers gaan terwijl de set op zenden staat, of zou er van de
// verkeerde set geluisterd worden (23-12-2026).
func devID(name string, in bool) (uintptr, error) {
	if name == "" {
		return waveMapper, nil
	}
	ins, outs := ListAudio()
	l := outs
	if in {
		l = ins
	}
	for i, n := range l {
		if n == name {
			return uintptr(i), nil
		}
	}
	if in {
		return 0, fmt.Errorf("audio-ingang %q niet gevonden; is de set losgekoppeld of heeft Windows de naam veranderd? Kies hem opnieuw onder Instellingen → Audio", name)
	}
	return 0, fmt.Errorf("audio-uitgang %q niet gevonden; is de set losgekoppeld of heeft Windows de naam veranderd? Kies hem opnieuw onder Instellingen → Audio", name)
}

func format() waveFormatEx {
	return waveFormatEx{1, 1, audioRate, audioRate * 2, 2, 16, 0}
}

// ------------------------------------------------------------ opname

type winIn struct {
	mu   sync.Mutex
	h    uintptr
	hdrs []uintptr
	stop chan struct{}
	done chan struct{}
}

func newAudioIn() AudioIn { return &winIn{} }

func (a *winIn) Start(dev string, cb func([]float64, int)) error {
	a.Stop()
	f := format()
	id, err := devID(dev, true)
	if err != nil {
		return err
	}
	var h uintptr
	r, _, _ := pWaveInOpen.Call(uintptr(unsafe.Pointer(&h)), id, uintptr(unsafe.Pointer(&f)), 0, 0, 0)
	if r != 0 {
		return fmt.Errorf("audio-ingang openen mislukt (MMSYSERR %d)", r)
	}
	a.h = h
	hs := unsafe.Sizeof(waveHdr{})
	a.hdrs = nil
	for i := 0; i < nInBufs; i++ {
		hp := valloc(int(hs))
		dp := valloc(inBufFrames * 2)
		hdr := (*waveHdr)(unsafe.Pointer(hp))
		hdr.Data = dp
		hdr.BufferLength = inBufFrames * 2
		pWaveInPrepare.Call(h, hp, hs)
		pWaveInAddBuffer.Call(h, hp, hs)
		a.hdrs = append(a.hdrs, hp)
	}
	pWaveInStart.Call(h)
	a.stop = make(chan struct{})
	a.done = make(chan struct{})
	go func(stop, done chan struct{}) {
		defer close(done)
		idx := 0
		out := make([]float64, inBufFrames)
		for {
			select {
			case <-stop:
				return
			default:
			}
			hp := a.hdrs[idx]
			hdr := (*waveHdr)(unsafe.Pointer(hp))
			if hdr.Flags&whdrDone == 0 {
				time.Sleep(5 * time.Millisecond)
				continue
			}
			n := int(hdr.BytesRecorded / 2)
			src := unsafe.Slice((*int16)(unsafe.Pointer(hdr.Data)), inBufFrames)
			for i := 0; i < n; i++ {
				out[i] = float64(src[i]) / 32768
			}
			cb(out[:n], audioRate)
			hdr.Flags &^= whdrDone
			hdr.BytesRecorded = 0
			pWaveInAddBuffer.Call(h, hp, hs)
			idx = (idx + 1) % nInBufs
		}
	}(a.stop, a.done)
	return nil
}

func (a *winIn) Stop() {
	if a.stop == nil {
		return
	}
	close(a.stop)
	<-a.done
	pWaveInReset.Call(a.h)
	hs := unsafe.Sizeof(waveHdr{})
	for _, hp := range a.hdrs {
		pWaveInUnprepare.Call(a.h, hp, hs)
		hdr := (*waveHdr)(unsafe.Pointer(hp))
		vfree(hdr.Data)
		vfree(hp)
	}
	pWaveInClose.Call(a.h)
	a.stop, a.hdrs = nil, nil
}

// ------------------------------------------------------------ weergave

type winOut struct{}

func newAudioOut() AudioOut { return winOut{} }

// waveFormatQuery: waveOutOpen alleen laten nagaan of het formaat op dit
// apparaat kan, zonder het apparaat echt te openen.
const waveFormatQuery = 0x0001

// Check zegt vooraf of het apparaat bestaat en 48 kHz/16 bit mono aankan.
// Wordt gebruikt vóór de PTT aangaat.
func (winOut) Check(dev string) error {
	id, err := devID(dev, false)
	if err != nil {
		return err
	}
	f := format()
	r, _, _ := pWaveOutOpen.Call(0, id, uintptr(unsafe.Pointer(&f)), 0, 0, waveFormatQuery)
	if r != 0 {
		return fmt.Errorf("audio-uitgang %q kan niet openen (MMSYSERR %d)", dev, r)
	}
	return nil
}

func (winOut) Play(dev string, x []float64, stop <-chan struct{}) error {
	f := format()
	id, err := devID(dev, false)
	if err != nil {
		return err
	}
	var h uintptr
	r, _, _ := pWaveOutOpen.Call(uintptr(unsafe.Pointer(&h)), id, uintptr(unsafe.Pointer(&f)), 0, 0, 0)
	if r != 0 {
		return fmt.Errorf("audio-uitgang openen mislukt (MMSYSERR %d)", r)
	}
	defer pWaveOutClose.Call(h)
	hs := unsafe.Sizeof(waveHdr{})
	hp := valloc(int(hs))
	dp := valloc(2 * len(x))
	defer vfree(hp)
	defer vfree(dp)
	dst := unsafe.Slice((*int16)(unsafe.Pointer(dp)), len(x))
	for i, v := range x {
		if v > 1 {
			v = 1
		} else if v < -1 {
			v = -1
		}
		dst[i] = int16(v * 32767)
	}
	hdr := (*waveHdr)(unsafe.Pointer(hp))
	hdr.Data = dp
	hdr.BufferLength = uint32(2 * len(x))
	pWaveOutPrepare.Call(h, hp, hs)
	defer pWaveOutUnprepare.Call(h, hp, hs)
	if r, _, _ := pWaveOutWrite.Call(h, hp, hs); r != 0 {
		return errors.New("audio-uitgang schrijven mislukt")
	}
	for hdr.Flags&whdrDone == 0 {
		select {
		case <-stop:
			pWaveOutReset.Call(h)
			// Na een reset meldt de driver de buffer normaal binnen enkele
			// milliseconden klaar. Is het apparaat net weggevallen (USB eruit),
			// dan komt die melding soms nooit: niet eindeloos wachten, anders
			// keert Play niet terug. De zendbewaking laat de PTT dan los.
			tot := time.Now().Add(resetWacht)
			for hdr.Flags&whdrDone == 0 {
				if time.Now().After(tot) {
					return errors.New("audio-uitgang reageert niet meer na stoppen")
				}
				time.Sleep(2 * time.Millisecond)
			}
			return nil
		case <-time.After(10 * time.Millisecond):
		}
	}
	return nil
}

// resetWacht: zo lang wacht Play na een reset hoogstens op de driver.
const resetWacht = 2 * time.Second

func (winOut) Rate() int { return audioRate }
