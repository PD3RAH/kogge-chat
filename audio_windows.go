// KOGGE Chat - chatmode voor de korte golf
// Copyright (c) 2026 Richard A. Hendriksen, PD3RAH
// Vrije software onder de MIT-licentie; zie het bestand LICENSE.

//go:build windows

package main

import (
	"errors"
	"fmt"
	"log"
	"sync"
	"sync/atomic"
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

// ptrVan maakt van een adres dat Windows gaf (VirtualAlloc; buiten de
// Go-heap, verschuift nooit) een pointer, zonder dat go vet erover valt.
func ptrVan(u uintptr) unsafe.Pointer { return *(*unsafe.Pointer)(unsafe.Pointer(&u)) }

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
	return uniekeNamen(ins), uniekeNamen(outs)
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
		if hp == 0 || dp == 0 {
			vfree(hp)
			vfree(dp)
			a.sluitNaFout()
			return errors.New("audio-ingang: geen geheugen voor de buffers")
		}
		hdr := (*waveHdr)(ptrVan(hp))
		hdr.Data = dp
		hdr.BufferLength = inBufFrames * 2
		a.hdrs = append(a.hdrs, hp)
		if r, _, _ := pWaveInPrepare.Call(h, hp, hs); r != 0 {
			a.sluitNaFout()
			return fmt.Errorf("audio-ingang openen mislukt (MMSYSERR %d)", r)
		}
		if r, _, _ := pWaveInAddBuffer.Call(h, hp, hs); r != 0 {
			a.sluitNaFout()
			return fmt.Errorf("audio-ingang openen mislukt (MMSYSERR %d)", r)
		}
	}
	if r, _, _ := pWaveInStart.Call(h); r != 0 {
		a.sluitNaFout()
		return fmt.Errorf("audio-ingang openen mislukt (MMSYSERR %d)", r)
	}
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
			hdr := (*waveHdr)(ptrVan(hp))
			if !hdrKlaar(hdr) {
				time.Sleep(5 * time.Millisecond)
				continue
			}
			n := int(hdr.BytesRecorded / 2)
			src := unsafe.Slice((*int16)(ptrVan(hdr.Data)), inBufFrames)
			for i := 0; i < n; i++ {
				out[i] = float64(src[i]) / 32768
			}
			cb(out[:n], audioRate)
			atomic.StoreUint32(&hdr.Flags, atomic.LoadUint32(&hdr.Flags)&^whdrDone)
			hdr.BytesRecorded = 0
			if r, _, _ := pWaveInAddBuffer.Call(h, hp, hs); r != 0 {
				// De buffer komt niet terug bij de driver: verder lezen zou
				// hier eeuwig wachten. Stoppen; "geen audio" wordt dan na
				// een paar seconden gemeld (review 23-12-2026).
				log.Printf("audio-ingang: buffer teruggeven mislukt (MMSYSERR %d)", r)
				return
			}
			idx = (idx + 1) % nInBufs
		}
	}(a.stop, a.done)
	return nil
}

// hdrKlaar leest de klaar-vlag die de driver vanuit zijn eigen thread zet.
func hdrKlaar(hdr *waveHdr) bool {
	return atomic.LoadUint32(&hdr.Flags)&whdrDone != 0
}

// sluitNaFout ruimt een half geopende ingang op.
// ruimOp geeft de opnamebuffers terug en sluit de ingang. Een buffer wordt
// alleen vrijgegeven als de driver hem echt heeft teruggegeven
// (waveInUnprepareHeader slaagt); anders blijft hij staan - liever een klein
// lek dan geheugen vrijgeven waar de driver nog in schrijft, juist bij een
// USB-storing (review 24-12-2026).
func (a *winIn) ruimOp() {
	if r, _, _ := pWaveInReset.Call(a.h); r != 0 {
		log.Printf("audio-ingang: reset mislukt (MMSYSERR %d)", r)
	}
	hs := unsafe.Sizeof(waveHdr{})
	vast := 0
	for _, hp := range a.hdrs {
		if hp == 0 {
			continue
		}
		if r, _, _ := pWaveInUnprepare.Call(a.h, hp, hs); r != 0 {
			vast++
			continue
		}
		hdr := (*waveHdr)(ptrVan(hp))
		vfree(hdr.Data)
		vfree(hp)
	}
	if vast > 0 {
		log.Printf("audio-ingang: %d buffer(s) nog bij de driver; niet vrijgegeven", vast)
	}
	if r, _, _ := pWaveInClose.Call(a.h); r != 0 {
		log.Printf("audio-ingang: sluiten mislukt (MMSYSERR %d)", r)
	}
	a.hdrs = nil
}

// sluitNaFout ruimt een half geopende ingang op.
func (a *winIn) sluitNaFout() { a.ruimOp() }

func (a *winIn) Stop() {
	// het veld mu ook echt gebruiken, anders kan twee keer stoppen tegelijk
	// het kanaal dubbel sluiten (gevonden bij het bijwerken van de Monitor)
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.stop == nil {
		return
	}
	close(a.stop)
	<-a.done
	a.ruimOp()
	a.stop = nil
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

// winSpeler is een geopende uitgang met de monsters al klaargezet. Zo is
// het apparaat echt open (niet alleen het formaat gecontroleerd) vóórdat de
// PTT aangaat (review B1, 24-12-2026).
type winSpeler struct {
	h, hp, dp uintptr
	hdr       *waveHdr
	duur      time.Duration
	// vrijgeven: de driver heeft de buffer terug. Reageert de driver niet
	// meer (USB eruit midden in een uitzending), dan liever een lek dan
	// geheugen vrijgeven waar de driver nog in schrijft.
	vrijgeven bool
}

func (winOut) Open(dev string, x []float64) (speler, error) {
	f := format()
	id, err := devID(dev, false)
	if err != nil {
		return nil, err
	}
	var h uintptr
	r, _, _ := pWaveOutOpen.Call(uintptr(unsafe.Pointer(&h)), id, uintptr(unsafe.Pointer(&f)), 0, 0, 0)
	if r != 0 {
		return nil, fmt.Errorf("audio-uitgang openen mislukt (MMSYSERR %d)", r)
	}
	hs := unsafe.Sizeof(waveHdr{})
	hp := valloc(int(hs))
	dp := valloc(2 * len(x))
	if hp == 0 || dp == 0 {
		vfree(hp)
		vfree(dp)
		pWaveOutClose.Call(h)
		return nil, errors.New("audio-uitgang: geen geheugen voor de buffer")
	}
	dst := unsafe.Slice((*int16)(ptrVan(dp)), len(x))
	for i, v := range x {
		if v > 1 {
			v = 1
		} else if v < -1 {
			v = -1
		}
		dst[i] = int16(v * 32767)
	}
	hdr := (*waveHdr)(ptrVan(hp))
	hdr.Data = dp
	hdr.BufferLength = uint32(2 * len(x))
	sp := &winSpeler{h: h, hp: hp, dp: dp, hdr: hdr, vrijgeven: true,
		duur: time.Duration(len(x)) * time.Second / audioRate}
	if r, _, _ := pWaveOutPrepare.Call(h, hp, hs); r != 0 {
		pWaveOutClose.Call(h)
		vfree(hp)
		vfree(dp)
		return nil, fmt.Errorf("audio-uitgang openen mislukt (MMSYSERR %d)", r)
	}
	return sp, nil
}

// Speel speelt af en wacht tot de buffer klaar is, een stopsein komt, of de
// driver ruim over tijd is. Die bovengrens houdt een vastgelopen driver niet
// langer dan nodig met de zender aan; eerder wachtte dit tot de zendbewaking
// na zes minuten ingreep (review 24-12-2026).
func (s *winSpeler) Speel(stop <-chan struct{}) error {
	if r, _, _ := pWaveOutWrite.Call(s.h, s.hp, unsafe.Sizeof(waveHdr{})); r != 0 {
		return errors.New("audio-uitgang schrijven mislukt")
	}
	uiterst := time.Now().Add(s.duur + speelMarge)
	for !hdrKlaar(s.hdr) {
		select {
		case <-stop:
			return s.stopNu(nil)
		case <-time.After(10 * time.Millisecond):
		}
		if time.Now().After(uiterst) {
			return s.stopNu(errAudioVast)
		}
	}
	return nil
}

// stopNu breekt het afspelen af. Na een reset meldt de driver de buffer
// normaal binnen enkele milliseconden klaar; komt die melding niet (USB
// eruit), dan niet eindeloos wachten.
func (s *winSpeler) stopNu(fout error) error {
	pWaveOutReset.Call(s.h)
	tot := time.Now().Add(resetWacht)
	for !hdrKlaar(s.hdr) {
		if time.Now().After(tot) {
			s.vrijgeven = false
			// dezelfde herkenbare fout: ook dan sluit de chatlaag de
			// verbinding in plaats van te blijven herhalen (review 25-12)
			return errAudioVast
		}
		time.Sleep(2 * time.Millisecond)
	}
	return fout
}

// Sluit geeft de buffer terug en sluit het apparaat. Het geheugen gaat
// alleen vrij als waveOutUnprepareHeader slaagt; anders heeft de driver de
// buffer nog (review 24-12-2026).
func (s *winSpeler) Sluit() {
	if !s.vrijgeven {
		log.Printf("audio-uitgang: buffer nog bij de driver; niet vrijgegeven")
		return
	}
	hs := unsafe.Sizeof(waveHdr{})
	if r, _, _ := pWaveOutUnprepare.Call(s.h, s.hp, hs); r != 0 {
		pWaveOutReset.Call(s.h)
		if r, _, _ = pWaveOutUnprepare.Call(s.h, s.hp, hs); r != 0 {
			log.Printf("audio-uitgang: buffer teruggeven mislukt (MMSYSERR %d); niet vrijgegeven", r)
			pWaveOutClose.Call(s.h)
			return
		}
	}
	if r, _, _ := pWaveOutClose.Call(s.h); r != 0 {
		log.Printf("audio-uitgang: sluiten mislukt (MMSYSERR %d)", r)
	}
	vfree(s.hp)
	vfree(s.dp)
}

func (o winOut) Play(dev string, x []float64, stop <-chan struct{}) error {
	sp, err := o.Open(dev, x)
	if err != nil {
		return err
	}
	defer sp.Sluit()
	return sp.Speel(stop)
}

// speelMarge: zoveel langer dan de lengte van de audio mag het afspelen
// duren voordat het als vastgelopen geldt.
const speelMarge = 3 * time.Second

// resetWacht: zo lang wacht Play na een reset hoogstens op de driver.
const resetWacht = 2 * time.Second

func (winOut) Rate() int { return audioRate }
