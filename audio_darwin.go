// KOGGE Chat - chatmode voor de korte golf
// Copyright (c) 2026 Richard A. Hendriksen, PD3RAH
// Vrije software onder de MIT-licentie; zie het bestand LICENSE.

//go:build darwin

package main

// Geluid op macOS via Audio Queue Services (AudioToolbox) en de
// apparatenlijst van CoreAudio. Geen C-code: de functies worden met purego
// rechtstreeks uit de systeembibliotheken aangeroepen, zodat het programma
// zonder Xcode te bouwen is en één bestand blijft.
//
// Beide kanten werken met 48 kHz mono float32; de Audio Queue zet dat zelf
// om naar wat het apparaat wil (bijvoorbeeld de 16-bits stereo USB-codec van
// een IC-7300 of IC-9700).

import (
	"errors"
	"fmt"
	"sort"
	"sync"
	"time"
	"unsafe"

	"github.com/ebitengine/purego"
)

const (
	audioRate = 48000 // zelfde snelheid als de Windows-kant
	macChunk  = 4800  // 100 ms per buffer
	macBufs   = 3
)

const (
	kAudioFormatLinearPCM         = 0x6C70636D // 'lpcm'
	kAudioFormatFlagIsFloat       = 1 << 0
	kAudioFormatFlagIsPacked      = 1 << 3
	kAudioObjectSystemObject      = 1
	kAudioHardwarePropertyDevices = 0x64657623 // 'dev#'
	kAudioObjectPropertyName      = 0x6C6E616D // 'lnam'
	kAudioDevicePropertyDeviceUID = 0x75696420 // 'uid '
	kAudioDevicePropertyStreams   = 0x73746D23 // 'stm#'
	kAudioScopeGlobal             = 0x676C6F62 // 'glob'
	kAudioScopeInput              = 0x696E7074 // 'inpt'
	kAudioScopeOutput             = 0x6F757470 // 'outp'
	kAudioQueueCurrentDevice      = 0x61716364 // 'aqcd'
	kCFStringEncodingUTF8         = 0x08000100
)

type asbd struct {
	SampleRate       float64
	FormatID         uint32
	FormatFlags      uint32
	BytesPerPacket   uint32
	FramesPerPacket  uint32
	BytesPerFrame    uint32
	ChannelsPerFrame uint32
	BitsPerChannel   uint32
	Reserved         uint32
}

type aqBuffer struct {
	Capacity    uint32
	Data        unsafe.Pointer
	ByteSize    uint32
	UserData    uintptr
	PacketCap   uint32
	PacketDescs uintptr
	PacketCount uint32
}

type propAdres struct {
	Selector, Scope, Element uint32
}

var (
	macOnce sync.Once
	macErr  error

	aqNewInput        func(f *asbd, cb uintptr, user uintptr, rl uintptr, mode uintptr, flags uint32, q *uintptr) int32
	aqNewOutput       func(f *asbd, cb uintptr, user uintptr, rl uintptr, mode uintptr, flags uint32, q *uintptr) int32
	aqAllocate        func(q uintptr, size uint32, b **aqBuffer) int32
	aqEnqueue         func(q uintptr, b *aqBuffer, n uint32, d uintptr) int32
	aqStart           func(q uintptr, t uintptr) int32
	aqStop            func(q uintptr, immediate bool) int32
	aqDispose         func(q uintptr, immediate bool) int32
	aqSetProperty     func(q uintptr, id uint32, data unsafe.Pointer, size uint32) int32
	aoGetSize         func(obj uint32, a *propAdres, qs uint32, q uintptr, size *uint32) int32
	aoGetData         func(obj uint32, a *propAdres, qs uint32, q uintptr, size *uint32, out unsafe.Pointer) int32
	cfStringCreate    func(alloc uintptr, s *byte, enc uint32) uintptr
	cfStringGet       func(s uintptr, buf *byte, size int, enc uint32) bool
	cfRelease         func(p uintptr)
	cbInPtr, cbUitPtr uintptr

	// queues → de opname of het afspelen waar ze bij horen; de terugroep-
	// functies krijgen alleen de queue mee
	macMu   sync.Mutex
	macIns  = map[uintptr]*macIn{}
	macUits = map[uintptr]*macSpeel{}
)

func macLaad() error {
	macOnce.Do(func() {
		tb, err := purego.Dlopen("/System/Library/Frameworks/AudioToolbox.framework/AudioToolbox", purego.RTLD_LAZY|purego.RTLD_GLOBAL)
		if err != nil {
			macErr = fmt.Errorf("AudioToolbox laden mislukt: %w", err)
			return
		}
		ca, err := purego.Dlopen("/System/Library/Frameworks/CoreAudio.framework/CoreAudio", purego.RTLD_LAZY|purego.RTLD_GLOBAL)
		if err != nil {
			macErr = fmt.Errorf("CoreAudio laden mislukt: %w", err)
			return
		}
		cf, err := purego.Dlopen("/System/Library/Frameworks/CoreFoundation.framework/CoreFoundation", purego.RTLD_LAZY|purego.RTLD_GLOBAL)
		if err != nil {
			macErr = fmt.Errorf("CoreFoundation laden mislukt: %w", err)
			return
		}
		purego.RegisterLibFunc(&aqNewInput, tb, "AudioQueueNewInput")
		purego.RegisterLibFunc(&aqNewOutput, tb, "AudioQueueNewOutput")
		purego.RegisterLibFunc(&aqAllocate, tb, "AudioQueueAllocateBuffer")
		purego.RegisterLibFunc(&aqEnqueue, tb, "AudioQueueEnqueueBuffer")
		purego.RegisterLibFunc(&aqStart, tb, "AudioQueueStart")
		purego.RegisterLibFunc(&aqStop, tb, "AudioQueueStop")
		purego.RegisterLibFunc(&aqDispose, tb, "AudioQueueDispose")
		purego.RegisterLibFunc(&aqSetProperty, tb, "AudioQueueSetProperty")
		purego.RegisterLibFunc(&aoGetSize, ca, "AudioObjectGetPropertyDataSize")
		purego.RegisterLibFunc(&aoGetData, ca, "AudioObjectGetPropertyData")
		purego.RegisterLibFunc(&cfStringCreate, cf, "CFStringCreateWithCString")
		purego.RegisterLibFunc(&cfStringGet, cf, "CFStringGetCString")
		purego.RegisterLibFunc(&cfRelease, cf, "CFRelease")
		// één keer aanmaken: purego heeft een vast aantal plaatsen voor
		// terugroepfuncties, en er komen veel uitzendingen
		cbInPtr = purego.NewCallback(macInTerug)
		cbUitPtr = purego.NewCallback(macUitTerug)
	})
	return macErr
}

func formaat() asbd {
	return asbd{
		SampleRate:       audioRate,
		FormatID:         kAudioFormatLinearPCM,
		FormatFlags:      kAudioFormatFlagIsFloat | kAudioFormatFlagIsPacked,
		BytesPerPacket:   4,
		FramesPerPacket:  1,
		BytesPerFrame:    4,
		ChannelsPerFrame: 1,
		BitsPerChannel:   32,
	}
}

// osCode maakt van een OSStatus iets leesbaars; "" betekent: gelukt.
func osCode(st int32) string {
	if st == 0 {
		return ""
	}
	// veel OSStatus-codes zijn vier letters
	u := uint32(st)
	b := []byte{byte(u >> 24), byte(u >> 16), byte(u >> 8), byte(u)}
	leesbaar := true
	for _, c := range b {
		if c < 32 || c > 126 {
			leesbaar = false
		}
	}
	if leesbaar {
		return "'" + string(b) + "'"
	}
	return fmt.Sprint(st)
}

// ------------------------------------------------------------ apparaten

type macApparaat struct {
	naam, uid string
	in, uit   bool
}

func cfNaarString(s uintptr) string {
	if s == 0 {
		return ""
	}
	buf := make([]byte, 512)
	if !cfStringGet(s, &buf[0], len(buf), kCFStringEncodingUTF8) {
		return ""
	}
	for i, c := range buf {
		if c == 0 {
			return string(buf[:i])
		}
	}
	return string(buf)
}

func eigenschapString(dev uint32, sel uint32) string {
	a := propAdres{sel, kAudioScopeGlobal, 0}
	var s uintptr
	size := uint32(unsafe.Sizeof(s))
	if aoGetData(dev, &a, 0, 0, &size, unsafe.Pointer(&s)) != 0 || s == 0 {
		return ""
	}
	defer cfRelease(s)
	return cfNaarString(s)
}

func heeftStromen(dev uint32, scope uint32) bool {
	a := propAdres{kAudioDevicePropertyStreams, scope, 0}
	var size uint32
	if aoGetSize(dev, &a, 0, 0, &size) != 0 {
		return false
	}
	return size > 0
}

func macApparaten() []macApparaat {
	if macLaad() != nil {
		return nil
	}
	a := propAdres{kAudioHardwarePropertyDevices, kAudioScopeGlobal, 0}
	var size uint32
	if aoGetSize(kAudioObjectSystemObject, &a, 0, 0, &size) != 0 || size == 0 {
		return nil
	}
	ids := make([]uint32, size/4)
	if aoGetData(kAudioObjectSystemObject, &a, 0, 0, &size, unsafe.Pointer(&ids[0])) != 0 {
		return nil
	}
	var uit []macApparaat
	for _, id := range ids[:size/4] {
		n := eigenschapString(id, kAudioObjectPropertyName)
		u := eigenschapString(id, kAudioDevicePropertyDeviceUID)
		if n == "" || u == "" {
			continue
		}
		uit = append(uit, macApparaat{n, u, heeftStromen(id, kAudioScopeInput), heeftStromen(id, kAudioScopeOutput)})
	}
	sort.Slice(uit, func(i, j int) bool { return uit[i].naam < uit[j].naam })
	return uit
}

func ListAudio() (ins, outs []string) {
	for _, a := range macApparaten() {
		if a.in {
			ins = append(ins, a.naam)
		}
		if a.uit {
			outs = append(outs, a.naam)
		}
	}
	return
}

// zoekUID: lege naam = standaardapparaat (geen UID nodig).
func zoekUID(dev string, invoer bool) (string, error) {
	if dev == "" {
		return "", nil
	}
	for _, a := range macApparaten() {
		if a.naam == dev && ((invoer && a.in) || (!invoer && a.uit)) {
			return a.uid, nil
		}
	}
	if invoer {
		return "", fmt.Errorf("audio-ingang %q niet gevonden; is de set losgekoppeld? Kies hem opnieuw onder Instellingen → Audio", dev)
	}
	return "", fmt.Errorf("audio-uitgang %q niet gevonden; is de set losgekoppeld? Kies hem opnieuw onder Instellingen → Audio", dev)
}

func kiesApparaat(q uintptr, uid string) error {
	if uid == "" {
		return nil
	}
	b := append([]byte(uid), 0)
	s := cfStringCreate(0, &b[0], kCFStringEncodingUTF8)
	if s == 0 {
		return errors.New("apparaatnaam omzetten mislukt")
	}
	defer cfRelease(s)
	if c := osCode(aqSetProperty(q, kAudioQueueCurrentDevice, unsafe.Pointer(&s), uint32(unsafe.Sizeof(s)))); c != "" {
		return fmt.Errorf("geluidsapparaat kiezen mislukt (fout %s)", c)
	}
	return nil
}

// ------------------------------------------------------------ ingang

type macIn struct {
	mu    sync.Mutex
	q     uintptr
	loopt bool
	data  chan []float64
	done  chan struct{}
}

func macInTerug(user, q uintptr, b *aqBuffer, ts uintptr, n uint32, d uintptr) {
	macMu.Lock()
	a := macIns[q]
	macMu.Unlock()
	if a == nil || b == nil {
		return
	}
	m := int(b.ByteSize / 4)
	if m > 0 {
		x := make([]float64, m)
		src := unsafe.Slice((*float32)(b.Data), m)
		for i, v := range src {
			x[i] = float64(v)
		}
		select {
		case a.data <- x:
		default: // verwerking loopt achter: liever een gat dan de geluidsdraad laten wachten
		}
	}
	a.mu.Lock()
	loopt := a.loopt
	a.mu.Unlock()
	if loopt {
		aqEnqueue(q, b, 0, 0)
	}
}

func (a *macIn) Start(dev string, cb func([]float64, int)) error {
	a.Stop()
	if err := macLaad(); err != nil {
		return err
	}
	uid, err := zoekUID(dev, true)
	if err != nil {
		return err
	}
	f := formaat()
	var q uintptr
	if c := osCode(aqNewInput(&f, cbInPtr, 0, 0, 0, 0, &q)); c != "" {
		return fmt.Errorf("audio-ingang openen mislukt (fout %s)", c)
	}
	if err := kiesApparaat(q, uid); err != nil {
		aqDispose(q, true)
		return err
	}
	data, done := make(chan []float64, 32), make(chan struct{})
	a.mu.Lock()
	a.q, a.loopt, a.data, a.done = q, true, data, done
	a.mu.Unlock()
	macMu.Lock()
	macIns[q] = a
	macMu.Unlock()
	for i := 0; i < macBufs; i++ {
		var b *aqBuffer
		if c := osCode(aqAllocate(q, macChunk*4, &b)); c != "" {
			a.Stop()
			return fmt.Errorf("audiobuffer maken mislukt (fout %s)", c)
		}
		aqEnqueue(q, b, 0, 0)
	}
	go func() {
		defer close(done)
		for x := range data {
			cb(x, audioRate)
		}
	}()
	if c := osCode(aqStart(q, 0)); c != "" {
		a.Stop()
		return fmt.Errorf("audio-ingang starten mislukt (fout %s); heeft KOGGE Chat toegang tot de microfoon? Zie Systeeminstellingen → Privacy en beveiliging → Microfoon", c)
	}
	return nil
}

func (a *macIn) Stop() {
	a.mu.Lock()
	q, data, done := a.q, a.data, a.done
	a.q, a.loopt, a.data, a.done = 0, false, nil, nil
	a.mu.Unlock()
	if q != 0 {
		aqStop(q, true)
		aqDispose(q, true) // wacht tot de terugroepfunctie klaar is
		macMu.Lock()
		delete(macIns, q)
		macMu.Unlock()
	}
	if data != nil {
		close(data)
	}
	if done != nil {
		<-done
	}
}

// ------------------------------------------------------------ uitgang

type macOut struct{}

type macSpeel struct {
	mu        sync.Mutex
	x         []float64
	pos       int
	uitstaand int
	klaar     chan struct{}
	gesloten  bool
}

// vul zet het volgende stuk in de buffer; false als er niets meer is.
func (s *macSpeel) vul(b *aqBuffer) bool {
	if s.pos >= len(s.x) {
		return false
	}
	m := len(s.x) - s.pos
	if m > macChunk {
		m = macChunk
	}
	dst := unsafe.Slice((*float32)(b.Data), m)
	for i := range dst {
		v := s.x[s.pos+i]
		if v > 1 {
			v = 1
		} else if v < -1 {
			v = -1
		}
		dst[i] = float32(v)
	}
	b.ByteSize = uint32(m * 4)
	s.pos += m
	return true
}

func macUitTerug(user, q uintptr, b *aqBuffer) {
	macMu.Lock()
	s := macUits[q]
	macMu.Unlock()
	if s == nil || b == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.gesloten && s.vul(b) {
		aqEnqueue(q, b, 0, 0)
		return
	}
	s.uitstaand--
	if s.uitstaand <= 0 && !s.gesloten {
		s.gesloten = true
		close(s.klaar)
	}
}

func (macOut) Rate() int { return audioRate }

func (macOut) Check(dev string) error {
	if err := macLaad(); err != nil {
		return err
	}
	_, err := zoekUID(dev, false)
	return err
}

// Play speelt de monsters af en wacht tot ze de deur uit zijn; een stopsein
// breekt het afspelen meteen af.
func (macOut) Play(dev string, x []float64, stop <-chan struct{}) error {
	if len(x) == 0 {
		return nil
	}
	if err := macLaad(); err != nil {
		return err
	}
	uid, err := zoekUID(dev, false)
	if err != nil {
		return err
	}
	f := formaat()
	var q uintptr
	if c := osCode(aqNewOutput(&f, cbUitPtr, 0, 0, 0, 0, &q)); c != "" {
		return fmt.Errorf("audio-uitgang openen mislukt (fout %s)", c)
	}
	defer aqDispose(q, true)
	if err := kiesApparaat(q, uid); err != nil {
		return err
	}
	s := &macSpeel{x: x, klaar: make(chan struct{})}
	macMu.Lock()
	macUits[q] = s
	macMu.Unlock()
	defer func() {
		macMu.Lock()
		delete(macUits, q)
		macMu.Unlock()
	}()
	s.mu.Lock()
	for i := 0; i < macBufs; i++ {
		var b *aqBuffer
		if c := osCode(aqAllocate(q, macChunk*4, &b)); c != "" {
			s.mu.Unlock()
			return fmt.Errorf("audiobuffer maken mislukt (fout %s)", c)
		}
		if !s.vul(b) {
			break
		}
		if c := osCode(aqEnqueue(q, b, 0, 0)); c != "" {
			s.mu.Unlock()
			return fmt.Errorf("audio doorgeven mislukt (fout %s)", c)
		}
		s.uitstaand++
	}
	s.mu.Unlock()
	if c := osCode(aqStart(q, 0)); c != "" {
		return fmt.Errorf("audio-uitgang starten mislukt (fout %s)", c)
	}
	// ruim boven de echte duur: hangt de uitgang, dan geen eindeloze PTT
	maxDuur := time.Duration(len(x))*time.Second/audioRate + 5*time.Second
	select {
	case <-s.klaar:
		// de laatste buffer is afgegeven; het apparaat heeft nog een paar
		// milliseconden nodig voordat het echt stil is
		time.Sleep(60 * time.Millisecond)
		aqStop(q, false)
		return nil
	case <-stop:
	case <-time.After(maxDuur):
		aqStop(q, true)
		return errors.New("audio-uitgang reageert niet meer")
	}
	s.mu.Lock()
	s.gesloten = true
	s.mu.Unlock()
	aqStop(q, true)
	return nil
}

func newAudioIn() AudioIn   { return &macIn{} }
func newAudioOut() AudioOut { return macOut{} }
