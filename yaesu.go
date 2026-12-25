// KOGGE Chat - chatmode voor de korte golf
// Copyright (c) 2026 Richard A. Hendriksen, PD3RAH
// Vrije software onder de MIT-licentie; zie het bestand LICENSE.

package main

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// ------------------------------------------------------------ Yaesu, nieuwe sets
//
// FT-991(A), FT-891, FT-710, FTDX10, FTDX101 en familie: tekstopdrachten met
// een puntkomma, net als Kenwood, maar met eigen modusletters en een eigen
// metercommando (RM). Het aantal cijfers van FA verschilt per model; dat komt
// uit de instellingen (YaesuDigits, standaard 9).
type yaesuRig struct {
	p       Port
	cijfers int // 8 of 9 voor FA
	maxWatt int // grootste vermogen van deze set, voor PC in watt
}

func (r *yaesuRig) stuur(cmd string) error {
	_, err := r.p.Write([]byte(cmd))
	return err
}

func (r *yaesuRig) vraag(cmd, pre string) (string, error) {
	r.p.Flush()
	if err := r.stuur(cmd); err != nil {
		return "", err
	}
	dl := time.Now().Add(600 * time.Millisecond)
	for time.Now().Before(dl) {
		b, err := readUntil(r.p, ';', time.Until(dl))
		if err != nil {
			return "", err
		}
		s := strings.TrimSuffix(strings.TrimSpace(string(b)), ";")
		if i := strings.LastIndex(s, pre); i >= 0 {
			return s[i+len(pre):], nil
		}
		if s == "?" {
			return "", errors.New("set kent deze opdracht niet")
		}
	}
	return "", errors.New("time-out: geen antwoord van transceiver")
}

func (r *yaesuRig) cijfersOf() int {
	if r.cijfers == 8 {
		return 8
	}
	return 9
}

func (r *yaesuRig) SetFreq(hz int64) error {
	return r.stuur(fmt.Sprintf("FA%0*d;", r.cijfersOf(), hz))
}

func (r *yaesuRig) GetFreq() (int64, error) {
	s, err := r.vraag("FA;", "FA")
	if err != nil {
		return 0, err
	}
	n := r.cijfersOf()
	if len(s) < n {
		return 0, fmt.Errorf("onverwacht antwoord %q", s)
	}
	return strconv.ParseInt(s[:n], 10, 64)
}

// SetMode kiest DATA-USB of gewoon USB. De letters zijn Yaesu-eigen:
// 2 = USB, C = DATA-USB.
func (r *yaesuRig) SetMode(data bool) error {
	md := "02"
	if data {
		md = "0C"
	}
	return r.stuur("MD" + md + ";")
}

func (r *yaesuRig) PTT(on bool) error {
	if on {
		return r.stuur("TX1;")
	}
	return r.stuur("TX0;")
}

// meter leest een van de meters van RM. De waarde komt als drie cijfers,
// 000-255, over de volle schaal van de meter.
func (r *yaesuRig) meter(nr string) (float64, error) {
	s, err := r.vraag("RM"+nr+";", "RM"+nr)
	if err != nil {
		return 0, err
	}
	if len(s) < 3 {
		return 0, fmt.Errorf("onverwachte meterwaarde %q", s)
	}
	return strconv.ParseFloat(s[:3], 64)
}

// KanALC: deze sets hebben een echte ALC-meter via CAT.
func (r *yaesuRig) KanALC() bool { return true }

func (r *yaesuRig) Meters() (Meters, error) { return r.MeterSet(false) }

func (r *yaesuRig) MeterSet(tx bool) (Meters, error) {
	var m Meters
	if !tx {
		v, err := r.meter("1") // S-meter, 0-255 over S0..S9+60
		if err != nil {
			return m, err
		}
		m.S, m.Over = yaesuS(v)
		m.OK = true
		return m, nil
	}
	// Tijdens zenden alleen wat de regeling en de ogen nodig hebben. Elke
	// vraag kost tijd op de lijn, en de burst duurt maar even.
	if v, err := r.meter("5"); err == nil { // PO
		m.PO, m.OK = v/255*100, true
	}
	if v, err := r.meter("4"); err == nil { // ALC
		m.ALC, m.ALCOK, m.OK = v/255*100, true, true
	}
	if v, err := r.meter("7"); err == nil { // IDD in ampère, volle schaal 25 A
		m.Id, m.IdMax, m.OK = v/255*25, 25, true
	}
	if !m.OK {
		return m, errors.New("geen meterstanden van de set")
	}
	return m, nil
}

// yaesuS zet de rauwe S-meter (0-255) om. Op de schaal van Yaesu ligt S9 op
// ongeveer de helft; daarboven loopt hij door tot +60 dB.
func yaesuS(raw float64) (s, over float64) {
	if raw <= 128 {
		return raw / 128 * 9, 0
	}
	return 9, (raw - 128) / 127 * 60
}

func (r *yaesuRig) Close() error { return r.p.Close() }

// ------------------------------------------------------------ Yaesu, oudere sets
//
// FT-817, FT-857 en FT-897 praten binair: vijf bytes heen, een of vijf terug.
// De laatste byte is de opdracht, de vier ervoor zijn de gegevens.
type yaesuBinRig struct {
	p Port
}

func (r *yaesuBinRig) doe(p1, p2, p3, p4, cmd byte, terug int) ([]byte, error) {
	r.p.Flush()
	if _, err := r.p.Write([]byte{p1, p2, p3, p4, cmd}); err != nil {
		return nil, err
	}
	if terug == 0 {
		return nil, nil
	}
	out := make([]byte, 0, terug)
	buf := make([]byte, terug)
	dl := time.Now().Add(600 * time.Millisecond)
	for len(out) < terug && time.Now().Before(dl) {
		n, err := r.p.Read(buf)
		if err != nil {
			return nil, err
		}
		if n == 0 {
			time.Sleep(5 * time.Millisecond)
			continue
		}
		out = append(out, buf[:n]...)
	}
	if len(out) < terug {
		return nil, errors.New("time-out: geen antwoord van transceiver")
	}
	return out[:terug], nil
}

func (r *yaesuBinRig) SetFreq(hz int64) error {
	// frequentie in stappen van 10 Hz, als BCD: 14,083.00 kHz -> 01 40 83 00
	v := hz / 10
	var b [4]byte
	for i := 3; i >= 0; i-- {
		b[i] = byte(((v/10)%10)<<4 | v%10)
		v /= 100
	}
	_, err := r.doe(b[0], b[1], b[2], b[3], 0x01, 1)
	return err
}

func (r *yaesuBinRig) GetFreq() (int64, error) {
	a, err := r.doe(0, 0, 0, 0, 0x03, 5)
	if err != nil {
		return 0, err
	}
	var v int64
	for i := 0; i < 4; i++ {
		v = v*100 + int64(a[i]>>4)*10 + int64(a[i]&0x0F)
	}
	return v * 10, nil
}

// SetMode: 0x01 is USB, 0x0A is DIG. Niet 0x0C: dat is PKT, de FM-packetmode;
// daarin gaat de audio als FM de lucht in in plaats van als SSB (review
// 25-12-2026). DIG volgt het menu "DIG MODE" van de set; dat moet op USER-U
// staan (FT-817/857/897).
func (r *yaesuBinRig) SetMode(data bool) error {
	md := byte(0x01)
	if data {
		md = 0x0A
	}
	_, err := r.doe(md, 0, 0, 0, 0x07, 1)
	return err
}

func (r *yaesuBinRig) PTT(on bool) error {
	cmd := byte(0x88) // uit
	if on {
		cmd = 0x08
	}
	_, err := r.doe(0, 0, 0, 0, cmd, 1)
	return err
}

// KanALC: deze sets geven geen ALC via CAT.
func (r *yaesuBinRig) KanALC() bool { return false }

func (r *yaesuBinRig) Meters() (Meters, error) { return r.MeterSet(false) }

func (r *yaesuBinRig) MeterSet(tx bool) (Meters, error) {
	var m Meters
	if !tx {
		a, err := r.doe(0, 0, 0, 0, 0xE7, 1) // ontvangststatus
		if err != nil {
			return m, err
		}
		s := float64(a[0] & 0x0F) // 0-9 = S0-S9, daarboven +10..+60 dB
		if s <= 9 {
			m.S = s
		} else {
			m.S, m.Over = 9, (s-9)*10
		}
		m.OK = true
		return m, nil
	}
	a, err := r.doe(0, 0, 0, 0, 0xF7, 1) // zendstatus
	if err != nil {
		return m, err
	}
	m.PO = float64(a[0]&0x0F) / 15 * 100
	if a[0]&0x40 != 0 {
		m.SWR = 3.0 // de set meldt alleen "SWR te hoog"
	}
	m.OK = true
	return m, nil
}

func (r *yaesuBinRig) Close() error { return r.p.Close() }
