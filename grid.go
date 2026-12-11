// KOGGE Chat - chatmode voor de korte golf
// Copyright (c) 2026 Richard A. Hendriksen, PD3RAH
// Vrije software onder de MIT-licentie; zie het bestand LICENSE.

package main

import (
	"math"
	"strings"
)

// gridToLatLon geeft het midden van een 4- of 6-tekens locator.
func gridToLatLon(g string) (lat, lon float64, ok bool) {
	g = strings.ToUpper(strings.TrimSpace(g))
	if len(g) < 4 || g[0] < 'A' || g[0] > 'R' || g[1] < 'A' || g[1] > 'R' || g[2] < '0' || g[2] > '9' || g[3] < '0' || g[3] > '9' {
		return 0, 0, false
	}
	lon = float64(g[0]-'A')*20 - 180 + float64(g[2]-'0')*2
	lat = float64(g[1]-'A')*10 - 90 + float64(g[3]-'0')
	if len(g) >= 6 && g[4] >= 'A' && g[4] <= 'X' && g[5] >= 'A' && g[5] <= 'X' {
		lon += float64(g[4]-'A')*(2.0/24) + 1.0/24
		lat += float64(g[5]-'A')*(1.0/24) + 0.5/24
	} else {
		lon += 1
		lat += 0.5
	}
	return lat, lon, true
}

// distBearing: afstand (km) en koers (graden) van locator a naar b.
func distBearing(a, b string) (km, deg float64, ok bool) {
	la1, lo1, ok1 := gridToLatLon(a)
	la2, lo2, ok2 := gridToLatLon(b)
	if !ok1 || !ok2 {
		return 0, 0, false
	}
	r := math.Pi / 180
	φ1, φ2 := la1*r, la2*r
	dλ := (lo2 - lo1) * r
	c := math.Sin(φ1)*math.Sin(φ2) + math.Cos(φ1)*math.Cos(φ2)*math.Cos(dλ)
	km = 6371 * math.Acos(math.Max(-1, math.Min(1, c)))
	y := math.Sin(dλ) * math.Cos(φ2)
	x := math.Cos(φ1)*math.Sin(φ2) - math.Sin(φ1)*math.Cos(φ2)*math.Cos(dλ)
	deg = math.Mod(math.Atan2(y, x)/r+360, 360)
	return km, deg, true
}
