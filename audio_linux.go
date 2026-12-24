// KOGGE Chat - chatmode voor de korte golf
// Copyright (c) 2026 Richard A. Hendriksen, PD3RAH
// Vrije software onder de MIT-licentie; zie het bestand LICENSE.

//go:build linux

package main

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"strings"
	"sync"
	"time"
)

// foutTekst maakt van wat het hulpprogramma op zijn klaagkanaal zette een
// regel die op het scherm past.
func foutTekst(b *bytes.Buffer, err error) string {
	t := strings.TrimSpace(b.String())
	if i := strings.IndexByte(t, '\n'); i > 0 {
		t = t[:i]
	}
	if t == "" && err != nil {
		t = err.Error()
	}
	if t == "" {
		t = "het geluidsprogramma stopte meteen"
	}
	return t
}

// Geluid op Linux loopt via de hulpprogramma's van PulseAudio (parec en
// pacat), en anders via die van ALSA (arecord en aplay). Dat scheelt een
// bibliotheek met C-code: het programma blijft zo één bestand zonder
// afhankelijkheden, en beide stellen zitten op vrijwel elke Linux al.
//
// PipeWire doet zich voor als PulseAudio, dus daar werkt dezelfde weg.
const (
	linBits   = 2     // 16 bits per monster
	linChunk  = 4800  // 100 ms bij 48 kHz
	audioRate = 48000 // zelfde snelheid als de Windows-kant
)

// geluidsweg zegt welk stel hulpprogramma's beschikbaar is.
type geluidsweg int

const (
	wegGeen geluidsweg = iota
	wegPulse
	wegAlsa
)

func welkeWeg() geluidsweg {
	if _, err := exec.LookPath("parec"); err == nil {
		if _, err := exec.LookPath("pacat"); err == nil {
			return wegPulse
		}
	}
	if _, err := exec.LookPath("arecord"); err == nil {
		if _, err := exec.LookPath("aplay"); err == nil {
			return wegAlsa
		}
	}
	return wegGeen
}

// ListAudio geeft de namen van de ingangen en uitgangen. Bij PulseAudio zijn
// dat de bronnen en de uitgangen uit pactl; de monitor-bronnen staan er
// bewust bij, want daarmee kun je meeluisteren met wat er afgespeeld wordt.
func ListAudio() (ins, outs []string) {
	switch welkeWeg() {
	case wegPulse:
		return pactlNamen("sources"), pactlNamen("sinks")
	case wegAlsa:
		return alsaNamen("-l"), alsaNamen("-L")
	}
	return nil, nil
}

func pactlNamen(wat string) []string {
	out, err := exec.Command("pactl", "list", "short", wat).Output()
	if err != nil {
		return nil
	}
	var namen []string
	for _, r := range strings.Split(string(out), "\n") {
		v := strings.Fields(r)
		if len(v) >= 2 {
			namen = append(namen, v[1])
		}
	}
	return namen
}

func alsaNamen(vlag string) []string {
	cmd := "arecord"
	if vlag == "-L" {
		cmd = "aplay"
	}
	out, err := exec.Command(cmd, "-L").Output()
	if err != nil {
		return nil
	}
	var namen []string
	for _, r := range strings.Split(string(out), "\n") {
		if r == "" || strings.HasPrefix(r, " ") || strings.HasPrefix(r, "\t") {
			continue
		}
		namen = append(namen, strings.TrimSpace(r))
	}
	return namen
}

// opnameCmd bouwt de opdracht die geluid binnenhaalt als rauwe 16-bits
// monsters, mono, op audioRate.
func opnameCmd(dev string) (*exec.Cmd, error) {
	switch welkeWeg() {
	case wegPulse:
		a := []string{"--format=s16le", fmt.Sprintf("--rate=%d", audioRate), "--channels=1",
			"--latency-msec=100", "--raw"}
		if dev != "" {
			a = append(a, "--device="+dev)
		}
		return exec.Command("parec", a...), nil
	case wegAlsa:
		d := dev
		if d == "" {
			d = "default"
		}
		return exec.Command("arecord", "-D", d, "-f", "S16_LE", "-r", fmt.Sprint(audioRate),
			"-c", "1", "-t", "raw", "-q"), nil
	}
	return nil, errors.New("geen geluidsprogramma's gevonden; installeer pulseaudio-utils of alsa-utils")
}

func weergaveCmd(dev string) (*exec.Cmd, error) {
	switch welkeWeg() {
	case wegPulse:
		a := []string{"--format=s16le", fmt.Sprintf("--rate=%d", audioRate), "--channels=1", "--raw"}
		if dev != "" {
			a = append(a, "--device="+dev)
		}
		return exec.Command("pacat", a...), nil
	case wegAlsa:
		d := dev
		if d == "" {
			d = "default"
		}
		return exec.Command("aplay", "-D", d, "-f", "S16_LE", "-r", fmt.Sprint(audioRate),
			"-c", "1", "-t", "raw", "-q"), nil
	}
	return nil, errors.New("geen geluidsprogramma's gevonden; installeer pulseaudio-utils of alsa-utils")
}

// ------------------------------------------------------------ ingang

type linIn struct {
	mu   sync.Mutex
	cmd  *exec.Cmd
	stop chan struct{}
	done chan struct{}
	// wacht: het resultaat van de ene cmd.Wait() die bij Start begint.
	// Wait mag maar één eigenaar hebben; Stop wacht op dit kanaal in plaats
	// van zelf nog eens Wait aan te roepen (review 24-12-2026).
	wacht chan error
}

func (a *linIn) Start(dev string, cb func([]float64, int)) error {
	a.Stop()
	cmd, err := opnameCmd(dev)
	if err != nil {
		return err
	}
	pijp, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	var klacht bytes.Buffer
	cmd.Stderr = &klacht
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("audio-ingang openen mislukt: %w", err)
	}
	// Even kijken of het programma blijft leven. Stopt het meteen - verkeerde
	// apparaatnaam, geen toegang tot het geluidssysteem - dan is dat een fout
	// die de gebruiker moet zien, en geen stilte zonder uitleg. Blijft het
	// leven maar is er nog geen geluid, dan wachten we niet langer: een
	// monitorbron van PulseAudio doet er soms twee seconden over voordat de
	// eerste monsters komen, en zolang mag het openen niet duren.
	gestopt := make(chan error, 1)
	go func() { gestopt <- cmd.Wait() }()
	// het eerste blok wordt in een eigen draad gelezen; de lezer hieronder
	// pikt het daar op, zodat niemand tegelijk uit dezelfde pijp leest
	eerste := make([]byte, linChunk*linBits)
	gelezen := make(chan int, 1)
	go func() {
		n, _ := io.ReadFull(pijp, eerste)
		gelezen <- n
	}()
	select {
	case err := <-gestopt:
		return fmt.Errorf("audio-ingang openen mislukt: %s", foutTekst(&klacht, err))
	case n := <-gelezen:
		gelezen <- n // weer terugleggen voor de lezer
	case <-time.After(1500 * time.Millisecond):
	}

	stop, done := make(chan struct{}), make(chan struct{})
	a.mu.Lock()
	a.cmd, a.stop, a.done, a.wacht = cmd, stop, done, gestopt
	a.mu.Unlock()

	go func() {
		defer close(done)
		r := bufio.NewReaderSize(pijp, linChunk*linBits*2)
		buf := make([]byte, linChunk*linBits)
		x := make([]float64, linChunk)
		eersteOp := false
		for {
			select {
			case <-stop:
				return
			default:
			}
			var n int
			var err error
			if !eersteOp {
				// het blok dat het openen al gelezen heeft, hoort er ook bij
				select {
				case n = <-gelezen:
					copy(buf, eerste[:n])
				case <-stop:
					return
				}
				eersteOp = true
				if n == 0 {
					return
				}
			} else {
				n, err = io.ReadFull(r, buf)
			}
			if n > 0 {
				m := n / linBits
				for i := 0; i < m; i++ {
					x[i] = float64(int16(binary.LittleEndian.Uint16(buf[i*2:]))) / 32768
				}
				cb(x[:m], audioRate)
			}
			if err != nil {
				return
			}
		}
	}()
	return nil
}

func (a *linIn) Stop() {
	a.mu.Lock()
	cmd, stop, done, wacht := a.cmd, a.stop, a.done, a.wacht
	a.cmd, a.stop, a.done, a.wacht = nil, nil, nil, nil
	a.mu.Unlock()
	if stop != nil {
		close(stop)
	}
	if cmd != nil && cmd.Process != nil {
		cmd.Process.Kill()
		if wacht != nil {
			<-wacht
		}
	}
	if done != nil {
		<-done
	}
}

// ------------------------------------------------------------ uitgang

type linOut struct{}

func (linOut) Rate() int { return audioRate }

// Check: is er een weergaveprogramma, en staat het gekozen apparaat in de
// lijst? Een lege naam is het standaardapparaat.
func (linOut) Check(dev string) error {
	if _, err := weergaveCmd(dev); err != nil {
		return err
	}
	if dev == "" {
		return nil
	}
	_, outs := ListAudio()
	if len(outs) == 0 {
		return nil // lijst niet op te vragen: niet tegenhouden, Play meldt het wel
	}
	for _, n := range outs {
		if n == dev {
			return nil
		}
	}
	return fmt.Errorf("audio-uitgang %q niet gevonden; is de set losgekoppeld of heeft Windows de naam veranderd? Kies hem opnieuw onder Instellingen → Audio", dev)
}

// Play speelt de monsters af en wacht tot ze de deur uit zijn. Komt er een
// stopsein, dan breekt hij het afspelen meteen af; dat is wat er gebeurt als
// je midden in een uitzending op stoppen drukt.
func (linOut) Play(dev string, x []float64, stop <-chan struct{}) error {
	cmd, err := weergaveCmd(dev)
	if err != nil {
		return err
	}
	in, err := cmd.StdinPipe()
	if err != nil {
		return err
	}
	var klacht bytes.Buffer
	cmd.Stderr = &klacht
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("audio-uitgang openen mislukt: %w", err)
	}
	klaar := make(chan error, 1)
	go func() {
		w := bufio.NewWriterSize(in, linChunk*linBits)
		b := make([]byte, 2)
		for _, v := range x {
			if v > 1 {
				v = 1
			} else if v < -1 {
				v = -1
			}
			binary.LittleEndian.PutUint16(b, uint16(int16(v*32767)))
			if _, err := w.Write(b); err != nil {
				in.Close()
				cmd.Wait()
				klaar <- fmt.Errorf("audio-uitgang schrijven: %w", err)
				return
			}
		}
		// ook het laatste stuk en het sluiten kunnen mislukken; dat moet
		// zichtbaar worden, ook als het afspeelprogramma 0 teruggeeft
		if err := w.Flush(); err != nil {
			in.Close()
			cmd.Wait()
			klaar <- fmt.Errorf("audio-uitgang schrijven: %w", err)
			return
		}
		if err := in.Close(); err != nil {
			cmd.Wait()
			klaar <- fmt.Errorf("audio-uitgang sluiten: %w", err)
			return
		}
		if err := cmd.Wait(); err != nil {
			klaar <- fmt.Errorf("audio-uitgang: %s", foutTekst(&klacht, err))
			return
		}
		klaar <- nil
	}()
	select {
	case err := <-klaar:
		return err
	case <-stop:
		if cmd.Process != nil {
			cmd.Process.Kill()
		}
		<-klaar
		return nil
	}
}

func newAudioIn() AudioIn   { return &linIn{} }
func newAudioOut() AudioOut { return linOut{} }

// leesBinnen leest hoogstens één buffer vol, maar wacht niet langer dan de
// opgegeven tijd. Zo kan het openen van de ingang een fout teruggeven zonder
// dat het programma blijft hangen als er simpelweg nog geen geluid is.
func leesBinnen(r io.Reader, b []byte, wacht time.Duration) (int, error) {
	type uitslag struct {
		n   int
		err error
	}
	ch := make(chan uitslag, 1)
	go func() {
		n, err := r.Read(b)
		ch <- uitslag{n, err}
	}()
	select {
	case u := <-ch:
		return u.n, u.err
	case <-time.After(wacht):
		return 0, errors.New("geen geluid binnen de wachttijd")
	}
}
