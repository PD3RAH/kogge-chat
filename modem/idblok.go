// KOGGE Chat - chatmode voor de korte golf
// Copyright (c) 2026 Richard A. Hendriksen, PD3RAH
// Vrije software onder de MIT-licentie; zie het bestand LICENSE.

package modem

import (
	"math/big"
	"strings"
)

// Het identificatieblok: roepnaam en locator, zo klein verpakt dat het in een
// extra sterk beschermd blok past.
//
// Waarom niet gewoon tekst? Een CQ hoort leesbaar te zijn zodra de kop
// leesbaar is. De kop heeft codesnelheid 112/512; een datablok op het
// langzaamste gewone niveau zit op 128/512 en vraagt daardoor ruim een halve
// dB meer. Dat is precies het verschil tussen "station gezien" en "station
// gezien én verstaan", en op de band is dat het verschil tussen wel en geen
// verbinding.
//
// Met niveau ChatIDLevel (96/512) is het blok juist sterker beschermd dan de
// kop. Daar passen 80 bits in, en in die 80 bits gaan vijftien tekens door ze
// als één getal in grondtal 38 te schrijven: 38^15 is ruim kleiner dan 2^80.
// Als platte tekst zouden er tien passen.
const (
	// ChatIDLevel: het codeniveau waarop identificatieblokken gaan.
	ChatIDLevel = 5
	idAlfabet   = "ABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789/ "
	idMaxTekens = 15
	// Grondtal 39: de 38 tekens krijgen de cijfers 1 tot en met 38, en 0
	// betekent "hier houdt de tekst op". 39^15 past nog ruim in 80 bits.
	idGrondtal = 39
)

var idIndex = func() map[byte]int {
	m := make(map[byte]int, len(idAlfabet))
	for i := 0; i < len(idAlfabet); i++ {
		m[idAlfabet[i]] = i
	}
	return m
}()

// idKort maakt van roepnaam en locator een reeks die in idMaxTekens past.
// Is het te lang, dan gaat eerst de verfijning van de locator eraf (zes
// tekens worden vier), daarna de locator zelf, en pas als laatste de staart
// van de roepnaam: zonder roepnaam heeft de hele uitzending geen zin.
// IDTekst geeft precies wat een CQ als identificatie uitzendt: roepnaam en
// locator, ingekort zoals het idblok dat doet. Voor op het scherm.
func IDTekst(call, grid string) string { return idKort(call, grid) }

func idKort(call, grid string) string {
	call = strings.ToUpper(strings.TrimSpace(call))
	grid = strings.ToUpper(strings.TrimSpace(grid))
	s := strings.TrimSpace(call + " " + grid)
	if len(s) <= idMaxTekens {
		return s
	}
	if len(grid) > 4 {
		grid = grid[:4]
		s = strings.TrimSpace(call + " " + grid)
	}
	if len(s) <= idMaxTekens {
		return s
	}
	// Past het nog steeds niet, dan gaat de locator er helemaal af: zonder
	// locator is een CQ bruikbaar, zonder roepnaam niet.
	if len(call) <= idMaxTekens {
		return call
	}
	return call[:idMaxTekens]
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// PackID schrijft roepnaam en locator in nbits bits.
func PackID(call, grid string, nbits int) []uint8 {
	s := idKort(call, grid)
	n := big.NewInt(0)
	g := big.NewInt(idGrondtal)
	// achterstevoren, zodat de lengte vanzelf uit de nullen volgt
	for i := len(s) - 1; i >= 0; i-- {
		c, ok := idIndex[s[i]]
		if !ok {
			c = idIndex[' ']
		}
		n.Mul(n, g)
		n.Add(n, big.NewInt(int64(c+1))) // +1: zo telt een slottekst van spaties niet mee
	}
	bits := make([]uint8, nbits)
	for i := 0; i < nbits; i++ {
		bits[i] = uint8(n.Bit(i))
	}
	return bits
}

// UnpackID leest er roepnaam en locator weer uit.
func UnpackID(bits []uint8) (call, grid string) {
	n := new(big.Int)
	for i := len(bits) - 1; i >= 0; i-- {
		n.Lsh(n, 1)
		if bits[i] != 0 {
			n.Or(n, big.NewInt(1))
		}
	}
	g := big.NewInt(idGrondtal)
	rest, mod := new(big.Int), new(big.Int)
	var sb strings.Builder
	for n.Sign() > 0 && sb.Len() < idMaxTekens {
		rest.QuoRem(n, g, mod)
		c := int(mod.Int64()) - 1
		if c < 0 || c >= len(idAlfabet) {
			return "", ""
		}
		sb.WriteByte(idAlfabet[c])
		n.Set(rest)
	}
	f := strings.Fields(sb.String())
	if len(f) == 0 {
		return "", ""
	}
	call = f[0]
	if len(f) > 1 {
		grid = netteLocator(f[1])
	}
	return call, grid
}

// netteLocator zet een locator in de gebruikelijke schrijfwijze: JO22ns.
func netteLocator(s string) string {
	if len(s) >= 6 {
		return s[:4] + strings.ToLower(s[4:6])
	}
	return s
}
