// KOGGE Chat - chatmode voor de korte golf
// Copyright (c) 2026 Richard A. Hendriksen, PD3RAH
// Vrije software onder de MIT-licentie; zie het bestand LICENSE.

package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestLokaalAlleen(t *testing.T) {
	geraakt := false
	h := lokaalAlleen(47325, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { geraakt = true }))
	type geval struct {
		naam, methode, pad, host string
		kop                      map[string]string
		mag                      bool
	}
	eigen := "http://127.0.0.1:47325"
	gevallen := []geval{
		{"eigen scherm, POST", "POST", "/api/cmd", "127.0.0.1:47325", map[string]string{"Origin": eigen, "Sec-Fetch-Site": "same-origin"}, true},
		{"eigen scherm via localhost", "POST", "/api/cmd", "localhost:47325", map[string]string{"Origin": "http://localhost:47325"}, true},
		{"eigen scherm, GET status", "GET", "/api/chatstatus", "127.0.0.1:47325", map[string]string{"Referer": eigen + "/", "Sec-Fetch-Site": "same-origin"}, true},
		{"programma op deze pc (geen browserkoppen)", "POST", "/api/cmd", "127.0.0.1:47325", nil, true},
		{"adres intypen", "GET", "/", "127.0.0.1:47325", map[string]string{"Sec-Fetch-Site": "none"}, true},
		{"link vanaf een website naar het scherm", "GET", "/", "127.0.0.1:47325", map[string]string{"Sec-Fetch-Site": "cross-site"}, true},
		{"vreemde site, POST text/plain", "POST", "/api/cmd", "127.0.0.1:47325", map[string]string{"Origin": "https://kwaad.example", "Content-Type": "text/plain"}, false},
		{"vreemde site, Origin null", "POST", "/api/cmd", "127.0.0.1:47325", map[string]string{"Origin": "null"}, false},
		{"vreemde site zonder Origin, wel Sec-Fetch-Site", "POST", "/api/config", "127.0.0.1:47325", map[string]string{"Sec-Fetch-Site": "cross-site"}, false},
		{"vreemde site via Referer", "POST", "/api/log", "127.0.0.1:47325", map[string]string{"Referer": "https://kwaad.example/x"}, false},
		{"vreemde site, GET api (img-tag)", "GET", "/api/config", "127.0.0.1:47325", map[string]string{"Sec-Fetch-Site": "cross-site"}, false},
		{"andere poort op dezelfde pc", "POST", "/api/cmd", "127.0.0.1:47325", map[string]string{"Origin": "http://127.0.0.1:8080", "Sec-Fetch-Site": "same-site"}, false},
		{"lijkt op ons adres", "POST", "/api/cmd", "127.0.0.1:47325", map[string]string{"Origin": "http://127.0.0.1:47325.kwaad.example"}, false},
		{"DNS-rebinding (vreemde Host)", "GET", "/api/config", "kwaad.example:47325", nil, false},
		{"DNS-rebinding, scherm", "GET", "/", "kwaad.example:47325", nil, false},
	}
	for _, g := range gevallen {
		geraakt = false
		r := httptest.NewRequest(g.methode, g.pad, strings.NewReader(`{"cmd":"tune","on":true}`))
		r.Host = g.host
		for k, v := range g.kop {
			r.Header.Set(k, v)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if g.mag && (!geraakt || w.Code != 200) {
			t.Errorf("%s: geweigerd (%d), moet door", g.naam, w.Code)
		}
		if !g.mag && (geraakt || w.Code != http.StatusForbidden) {
			t.Errorf("%s: doorgelaten (%d), moet geweigerd", g.naam, w.Code)
		}
	}
}
