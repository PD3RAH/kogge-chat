// KOGGE Chat - chatmode voor de korte golf
// Copyright (c) 2026 Richard A. Hendriksen, PD3RAH
// Vrije software onder de MIT-licentie; zie het bestand LICENSE.

//go:build linux

package main

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"syscall"
	"unsafe"
)

// Seriële poorten op Linux, rechtstreeks via termios. Geen C-code en geen
// bibliotheek van buiten: het programma blijft één bestand dat je neerzet en
// start.
//
// De poort gaat open zonder te blokkeren en met VMIN=0/VTIME=0, zodat Read
// meteen terugkomt als er niets is. Dat is precies wat de rest van het
// programma verwacht: (0, nil) betekent "nog niets binnen".
type linPort struct {
	mu sync.Mutex
	fd int
}

// Niet elke ioctl-code zit in het pakket syscall; deze twee zijn op Linux
// vast en gelden voor alle architecturen die we bouwen.
const (
	tcflsh    = 0x540B // TCFLSH
	tcioflush = 2      // in- en uitgaande buffer leegmaken
)

func ioctl(fd int, req uintptr, arg uintptr) error {
	_, _, e := syscall.Syscall(syscall.SYS_IOCTL, uintptr(fd), req, arg)
	if e != 0 {
		return e
	}
	return nil
}

// snelheidsvlag zet een baudrate om in de vlag die termios wil zien.
func snelheidsvlag(baud int) (uint32, error) {
	switch baud {
	case 1200:
		return syscall.B1200, nil
	case 2400:
		return syscall.B2400, nil
	case 4800:
		return syscall.B4800, nil
	case 9600:
		return syscall.B9600, nil
	case 19200:
		return syscall.B19200, nil
	case 38400:
		return syscall.B38400, nil
	case 57600:
		return syscall.B57600, nil
	case 115200:
		return syscall.B115200, nil
	case 230400:
		return syscall.B230400, nil
	}
	return 0, fmt.Errorf("baudrate %d wordt niet ondersteund", baud)
}

// OpenSerial opent een poort. De naam mag een pad zijn (/dev/ttyUSB0) of een
// Windows-naam (COM3); dat laatste komt voor in instellingenbestanden die van
// een Windows-machine komen, en dan vertalen we COM3 naar /dev/ttyUSB2.
func OpenSerial(naam string, baud, stopBits int) (Port, error) {
	pad := devicePad(naam)
	fd, err := syscall.Open(pad, syscall.O_RDWR|syscall.O_NOCTTY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, fmt.Errorf("poort %s openen mislukt: %w", pad, err)
	}
	snelheid, err := snelheidsvlag(baud)
	if err != nil {
		syscall.Close(fd)
		return nil, err
	}
	var t syscall.Termios
	if err := ioctl(fd, syscall.TCGETS, uintptr(unsafe.Pointer(&t))); err != nil {
		syscall.Close(fd)
		return nil, fmt.Errorf("poortinstellingen lezen mislukt: %w", err)
	}
	// rauwe stand: geen bewerking van de bytes, geen echo, geen regelafhandeling
	t.Iflag = syscall.IGNPAR
	t.Oflag = 0
	t.Lflag = 0
	t.Cflag = snelheid | syscall.CS8 | syscall.CREAD | syscall.CLOCAL
	if stopBits == 2 {
		t.Cflag |= syscall.CSTOPB
	}
	t.Cc[syscall.VMIN] = 0
	t.Cc[syscall.VTIME] = 0
	if err := ioctl(fd, syscall.TCSETS, uintptr(unsafe.Pointer(&t))); err != nil {
		syscall.Close(fd)
		return nil, fmt.Errorf("poort instellen mislukt: %w", err)
	}
	return &linPort{fd: fd}, nil
}

func (p *linPort) Read(b []byte) (int, error) {
	p.mu.Lock()
	fd := p.fd
	p.mu.Unlock()
	if fd < 0 {
		return 0, os.ErrClosed
	}
	n, err := syscall.Read(fd, b)
	if err == syscall.EAGAIN || err == syscall.EWOULDBLOCK {
		return 0, nil // nog niets binnen, geen fout
	}
	if n < 0 {
		n = 0
	}
	return n, err
}

func (p *linPort) Write(b []byte) (int, error) {
	p.mu.Lock()
	fd := p.fd
	p.mu.Unlock()
	if fd < 0 {
		return 0, os.ErrClosed
	}
	gedaan := 0
	for gedaan < len(b) {
		n, err := syscall.Write(fd, b[gedaan:])
		if err == syscall.EAGAIN || err == syscall.EWOULDBLOCK {
			continue // uitgaande buffer even vol
		}
		if err != nil {
			return gedaan, err
		}
		gedaan += n
	}
	return gedaan, nil
}

// lijn zet RTS of DTR aan of uit; daarmee kan de PTT ook zonder CAT.
func (p *linPort) lijn(bit int, aan bool) error {
	p.mu.Lock()
	fd := p.fd
	p.mu.Unlock()
	if fd < 0 {
		return os.ErrClosed
	}
	req := uintptr(syscall.TIOCMBIC) // uit
	if aan {
		req = syscall.TIOCMBIS
	}
	v := bit
	return ioctl(fd, req, uintptr(unsafe.Pointer(&v)))
}

func (p *linPort) SetRTS(aan bool) error { return p.lijn(syscall.TIOCM_RTS, aan) }
func (p *linPort) SetDTR(aan bool) error { return p.lijn(syscall.TIOCM_DTR, aan) }

func (p *linPort) Flush() {
	p.mu.Lock()
	fd := p.fd
	p.mu.Unlock()
	if fd >= 0 {
		ioctl(fd, tcflsh, tcioflush)
	}
}

func (p *linPort) Close() error {
	p.mu.Lock()
	fd := p.fd
	p.fd = -1
	p.mu.Unlock()
	if fd < 0 {
		return nil
	}
	return syscall.Close(fd)
}

// ListPorts zoekt de poorten op die er zijn. De vaste namen uit
// /dev/serial/by-id komen eerst: die blijven gelijk, ook als de volgorde van
// de USB-apparaten verandert.
func ListPorts() []string {
	var uit []string
	gezien := map[string]bool{}
	voegtoe := func(p string) {
		if doel, err := filepath.EvalSymlinks(p); err == nil {
			if gezien[doel] {
				return
			}
			gezien[doel] = true
		}
		uit = append(uit, p)
	}
	if m, _ := filepath.Glob("/dev/serial/by-id/*"); len(m) > 0 {
		sort.Strings(m)
		for _, p := range m {
			voegtoe(p)
		}
	}
	for _, patroon := range []string{"/dev/ttyUSB*", "/dev/ttyACM*", "/dev/ttyS[0-9]"} {
		m, _ := filepath.Glob(patroon)
		sort.Strings(m)
		for _, p := range m {
			voegtoe(p)
		}
	}
	return uit
}

// devicePad vertaalt een poortnaam naar een pad. COM-namen uit een
// Windows-instellingenbestand vallen terug op de zoveelste poort in de lijst,
// zodat hetzelfde bestand op beide systemen bruikbaar blijft.
func devicePad(naam string) string {
	if len(naam) > 0 && naam[0] == '/' {
		return naam
	}
	if len(naam) > 3 && (naam[:3] == "COM" || naam[:3] == "com") {
		var nr int
		fmt.Sscanf(naam[3:], "%d", &nr)
		poorten := ListPorts()
		if nr > 0 && nr <= len(poorten) {
			return poorten[nr-1]
		}
	}
	return naam
}
