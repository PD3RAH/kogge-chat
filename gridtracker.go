// KOGGE Chat - chatmode voor de korte golf
// Copyright (c) 2026 Richard A. Hendriksen, PD3RAH
// Vrije software onder de MIT-licentie; zie het bestand LICENSE.

package main

// GridTracker, JTAlert en veel logprogramma's luisteren naar de UDP-berichten
// die WSJT-X uitstuurt. KOGGE Chat spreekt diezelfde taal, zodat alles wat
// het programma hoort ook op de kaart van GridTracker verschijnt.
//
// De opbouw staat in NetworkMessage.hpp van WSJT-X:
//   kop:  magisch getal 0xadbccbda, schemanummer, berichtsoort, id (utf8)
//   alles big endian; utf8 is een lengte van 4 bytes met de bytes erachter,
//   een lege tekst heeft lengte 0 en een "null"-tekst 0xffffffff.
//   QDateTime = Juliaanse dag (int64) + milliseconden sinds middernacht
//   (uint32) + tijdsoort (1 = UTC). QTime is alleen die milliseconden.

import (
	"bytes"
	"encoding/binary"
	"math"
	"net"
	"strings"
	"sync"
	"time"
)

const (
	gtMagie   = 0xadbccbda
	gtSchema  = 2
	gtHartbit = 0
	gtStatus  = 1
	gtDecode  = 2
	gtGelogd  = 5
	gtSluiten = 6
)

type GridTracker struct {
	mu     sync.Mutex
	aan    bool
	adres  string
	conn   *net.UDPConn
	id     string // onze naam in de berichten
	mode   string
	fout   string
	gezien map[string]time.Time // om niet elk station elke seconde opnieuw te melden
	stop   chan struct{}
}

func NewGridTracker() *GridTracker {
	return &GridTracker{id: "KOGGE Chat", mode: "KOGGE", gezien: map[string]time.Time{}}
}

// Zet (her)opent de verbinding. Een UDP-verbinding gaat altijd "open", ook
// als er niemand luistert; dat is precies hoe WSJT-X het ook doet.
func (g *GridTracker) Zet(aan bool, host string, poort int, mode string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if host == "" {
		host = "127.0.0.1"
	}
	if poort <= 0 {
		poort = 2237
	}
	if mode != "" {
		g.mode = mode
	}
	nieuw := net.JoinHostPort(host, itoa(poort))
	if g.aan == aan && g.adres == nieuw && (g.conn != nil) == aan {
		return
	}
	g.sluitLocked()
	g.aan, g.adres, g.fout = aan, nieuw, ""
	if !aan {
		return
	}
	ua, err := net.ResolveUDPAddr("udp", nieuw)
	if err != nil {
		g.fout = err.Error()
		return
	}
	c, err := net.DialUDP("udp", nil, ua)
	if err != nil {
		g.fout = err.Error()
		return
	}
	g.conn = c
	g.stop = make(chan struct{})
	go g.hartslag(g.stop)
}

func (g *GridTracker) sluitLocked() {
	if g.stop != nil {
		close(g.stop)
		g.stop = nil
	}
	if g.conn != nil {
		g.stuurLocked(g.bouw(gtSluiten))
		g.conn.Close()
		g.conn = nil
	}
}

func (g *GridTracker) Sluit() {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.sluitLocked()
	g.aan = false
}

func (g *GridTracker) Fout() string {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.fout
}

func (g *GridTracker) Aan() bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.aan && g.conn != nil
}

// hartslag houdt de luisteraar op de hoogte dat we er zijn; WSJT-X doet dat
// elke vijftien seconden.
func (g *GridTracker) hartslag(stop chan struct{}) {
	t := time.NewTicker(15 * time.Second)
	defer t.Stop()
	g.StuurHartbit()
	for {
		select {
		case <-stop:
			return
		case <-t.C:
			g.StuurHartbit()
		}
	}
}

func (g *GridTracker) StuurHartbit() {
	b := g.bouw(gtHartbit)
	putU32(b, 3) // hoogste schema dat we aankunnen
	putStr(b, Versie)
	putStr(b, "")
	g.stuur(b)
}

// StuurStatus vertelt waar we staan: frequentie, modus, of we zenden.
func (g *GridTracker) StuurStatus(dialHz int64, mode, dxCall, mijnCall, mijnGrid, dxGrid string,
	rxDF, txDF int, zendt, decodeert bool, bericht string) {
	b := g.bouw(gtStatus)
	putU64(b, uint64(dialHz))
	putStr(b, mode)
	putStr(b, dxCall)
	putStr(b, "")   // rapport
	putStr(b, mode) // zendmodus
	putBool(b, true)
	putBool(b, zendt)
	putBool(b, decodeert)
	putU32(b, uint32(rxDF))
	putU32(b, uint32(txDF))
	putStr(b, mijnCall)
	putStr(b, mijnGrid)
	putStr(b, dxGrid)
	putBool(b, false) // waakhond
	putStr(b, mode)   // submodus
	putBool(b, false) // snelle modus
	b.WriteByte(0)    // bijzondere bedrijfsvorm
	putU32(b, 0)      // frequentietolerantie
	putU32(b, 0)      // lengte van een ronde
	putStr(b, "KOGGE Chat")
	putStr(b, bericht)
	g.stuur(b)
}

// StuurDecode meldt een gehoord station. De tekst ziet eruit als een
// FT8-regel, want daar rekenen de luisteraars op: "CQ PD3RAH JO22" of
// "PD3RAH G0ABC IO91".
func (g *GridTracker) StuurDecode(utc time.Time, snr int, dt float64, hz int, tekst string) {
	g.mu.Lock()
	mode := g.mode
	g.mu.Unlock()
	b := g.bouw(gtDecode)
	putBool(b, true) // nieuw
	putU32(b, msSindsMiddernacht(utc))
	putI32(b, int32(snr))
	putF64(b, dt)
	putU32(b, uint32(hz))
	putStr(b, mode)
	putStr(b, strings.ToUpper(tekst))
	putBool(b, false) // lage zekerheid
	putBool(b, false) // niet uit de lucht
	g.stuur(b)
}

// StuurGelogd geeft een afgerond contact door; GridTracker kan dat
// doorzetten naar een logprogramma.
func (g *GridTracker) StuurGelogd(start, eind time.Time, dxCall, dxGrid string, txHz int64,
	mode, rptSent, rptRcvd, mijnCall, mijnGrid string) {
	b := g.bouw(gtGelogd)
	putTijd(b, eind)
	putStr(b, dxCall)
	putStr(b, dxGrid)
	putU64(b, uint64(txHz))
	putStr(b, mode)
	putStr(b, rptSent)
	putStr(b, rptRcvd)
	putStr(b, "")      // vermogen
	putStr(b, "KOGGE") // opmerking
	putStr(b, "")      // naam
	putTijd(b, start)
	putStr(b, mijnCall) // operator
	putStr(b, mijnCall)
	putStr(b, mijnGrid)
	putStr(b, "") // uitwisseling verzonden
	putStr(b, "") // uitwisseling ontvangen
	putStr(b, "") // voortplantingswijze
	g.stuur(b)
}

// MagMelden houdt bij of een station net al gemeld is, zodat een station dat
// elke paar seconden in de lijst staat niet elke keer opnieuw de deur uit
// gaat. Dertig seconden is ruim: GridTracker telt dan één baken per ronde.
func (g *GridTracker) MagMelden(call string, binnen time.Duration) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	nu := time.Now()
	if t, al := g.gezien[call]; al && nu.Sub(t) < binnen {
		return false
	}
	g.gezien[call] = nu
	if len(g.gezien) > 500 {
		for k, t := range g.gezien {
			if nu.Sub(t) > time.Hour {
				delete(g.gezien, k)
			}
		}
	}
	return true
}

// ---------------------------------------------------------------- bouwdoos

func (g *GridTracker) bouw(soort uint32) *bytes.Buffer {
	b := &bytes.Buffer{}
	putU32(b, gtMagie)
	putU32(b, gtSchema)
	putU32(b, soort)
	putStr(b, g.id)
	return b
}

func (g *GridTracker) stuur(b *bytes.Buffer) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.stuurLocked(b)
}

func (g *GridTracker) stuurLocked(b *bytes.Buffer) {
	if g.conn == nil {
		return
	}
	g.conn.SetWriteDeadline(time.Now().Add(2 * time.Second))
	if _, err := g.conn.Write(b.Bytes()); err != nil {
		g.fout = kortFout(err.Error())
	} else {
		g.fout = ""
	}
}

func putU32(b *bytes.Buffer, v uint32) { binary.Write(b, binary.BigEndian, v) }
func putI32(b *bytes.Buffer, v int32)  { binary.Write(b, binary.BigEndian, v) }
func putU64(b *bytes.Buffer, v uint64) { binary.Write(b, binary.BigEndian, v) }
func putF64(b *bytes.Buffer, v float64) {
	binary.Write(b, binary.BigEndian, math.Float64bits(v))
}
func putBool(b *bytes.Buffer, v bool) {
	if v {
		b.WriteByte(1)
		return
	}
	b.WriteByte(0)
}

func putStr(b *bytes.Buffer, s string) {
	if s == "" {
		putU32(b, 0xffffffff) // "null", zo doet WSJT-X het bij lege velden
		return
	}
	putU32(b, uint32(len(s)))
	b.WriteString(s)
}

func msSindsMiddernacht(t time.Time) uint32 {
	u := t.UTC()
	return uint32(u.Hour()*3600000 + u.Minute()*60000 + u.Second()*1000 + u.Nanosecond()/1e6)
}

// putTijd schrijft een QDateTime: Juliaanse dag, milliseconden en de
// tijdsoort (1 = UTC).
func putTijd(b *bytes.Buffer, t time.Time) {
	u := t.UTC()
	binary.Write(b, binary.BigEndian, juliaanseDag(u.Year(), int(u.Month()), u.Day()))
	putU32(b, msSindsMiddernacht(u))
	b.WriteByte(1)
}

// juliaanseDag rekent een kalenderdatum om naar het dagnummer dat Qt gebruikt.
func juliaanseDag(jaar, maand, dag int) int64 {
	a := int64((14 - maand) / 12)
	y := int64(jaar) + 4800 - a
	m := int64(maand) + 12*a - 3
	return int64(dag) + (153*m+2)/5 + 365*y + y/4 - y/100 + y/400 - 32045
}
