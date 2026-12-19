// KOGGE Chat - chatmode voor de korte golf
// Copyright (c) 2026 Richard A. Hendriksen, PD3RAH
// Vrije software onder de MIT-licentie; zie het bestand LICENSE.

package main

import (
	"fmt"
	"net/http"
	"strings"
)

// lokaalAlleen laat alleen verzoeken door die van het eigen scherm komen.
//
// De webserver luistert op 127.0.0.1, maar dat alleen is niet genoeg: elke
// website die in de browser openstaat, kan "blind" een verzoek naar
// 127.0.0.1:47325 sturen (de zender aanzetten, instellingen veranderen).
// Daarom:
//   - Host moet ons eigen adres zijn. Dat houdt DNS-rebinding tegen, waarbij
//     een vreemde naam naar 127.0.0.1 wijst en de pagina antwoorden kan lezen.
//   - Voor /api/ en voor alles wat geen GET is: een meegestuurde Origin of
//     Referer moet ons eigen adres zijn, en de browser mag het verzoek niet
//     als cross-site of same-site markeren (Sec-Fetch-Site).
//
// Verzoeken zonder Origin, Referer en Sec-Fetch-Site komen niet uit een
// webpagina maar van een programma op deze pc zelf; die laten we door.
func lokaalAlleen(poort int, next http.Handler) http.Handler {
	hosts := map[string]bool{
		fmt.Sprintf("127.0.0.1:%d", poort): true,
		fmt.Sprintf("localhost:%d", poort): true,
		fmt.Sprintf("[::1]:%d", poort):     true,
	}
	eigen := func(adres string) bool {
		for h := range hosts {
			if adres == "http://"+h || strings.HasPrefix(adres, "http://"+h+"/") {
				return true
			}
		}
		return false
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !hosts[strings.ToLower(r.Host)] {
			http.Error(w, "verboden", http.StatusForbidden)
			return
		}
		lezen := r.Method == http.MethodGet || r.Method == http.MethodHead
		if strings.HasPrefix(r.URL.Path, "/api/") || !lezen {
			if o := r.Header.Get("Origin"); o != "" && !eigen(o) {
				http.Error(w, "verboden", http.StatusForbidden)
				return
			}
			if ref := r.Header.Get("Referer"); ref != "" && !eigen(ref) {
				http.Error(w, "verboden", http.StatusForbidden)
				return
			}
			switch r.Header.Get("Sec-Fetch-Site") {
			case "cross-site", "same-site":
				http.Error(w, "verboden", http.StatusForbidden)
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}
