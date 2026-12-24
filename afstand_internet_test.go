// KOGGE Chat - chatmode voor de korte golf
// Copyright (c) 2026 Richard A. Hendriksen, PD3RAH
// Vrije software onder de MIT-licentie; zie het bestand LICENSE.

package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

// RFC 6238, bijlage B (SHA1, geheim "12345678901234567890"), laatste 6 cijfers.
func TestTOTPRFC6238(t *testing.T) {
	g := []byte("12345678901234567890")
	for _, v := range []struct {
		tijd int64
		wil  string
	}{{59, "287082"}, {1111111109, "081804"}, {1111111111, "050471"}, {1234567890, "005924"}, {2000000000, "279037"}} {
		if c := totpCode(g, uint64(v.tijd)/30); c != v.wil {
			t.Errorf("tijd %d: %s, wil %s", v.tijd, c, v.wil)
		}
	}
}

func TestTOTPGeenHergebruik(t *testing.T) {
	g := []byte("12345678901234567890")
	nu := time.Unix(1111111109, 0)
	code := totpCode(g, uint64(nu.Unix())/30)
	c, ok := totpKlopt(g, code, nu, 0)
	if !ok {
		t.Fatal("geldige code afgewezen")
	}
	if _, ok := totpKlopt(g, code, nu, c); ok {
		t.Fatal("dezelfde code werd twee keer geaccepteerd")
	}
	if _, ok := totpKlopt(g, "000000", nu, 0); ok && code != "000000" {
		t.Fatal("verkeerde code geaccepteerd")
	}
}

// zet tweestapsinlog aan via het beheer, zoals de gebruiker dat doet
func totpAanzetten(t *testing.T, a *Afstand) []byte {
	t.Helper()
	post := func(body string) map[string]any {
		r := httptest.NewRequest(http.MethodPost, "http://127.0.0.1/api/afstand", strings.NewReader(body))
		w := httptest.NewRecorder()
		a.beheer(w, r)
		var m map[string]any
		_ = json.Unmarshal(w.Body.Bytes(), &m)
		return m
	}
	m := post(`{"totpStart":true}`)
	geheim, _ := m["geheim"].(string)
	if geheim == "" || !strings.HasPrefix(m["uri"].(string), "otpauth://totp/KOGGE%20Chat:PA3TEST?") {
		t.Fatalf("start: %v", m)
	}
	if m := post(`{"totpBevestig":"000000"}`); m["ok"] == true {
		// kans 1 op een miljoen; dan gewoon doorgaan
		t.Log("toevalstreffer")
	}
	g, _ := totpGeheimUit(geheim)
	m = post(`{"totpBevestig":"` + totpCode(g, uint64(time.Now().Unix())/30) + `"}`)
	if m["ok"] != true || !a.totpNodig() {
		t.Fatalf("bevestigen: %v", m)
	}
	return g
}

func TestAfstandTweestapsInloggen(t *testing.T) {
	_, a, h := afstandProef(t)
	g := totpAanzetten(t, a)
	// alleen het wachtwoord is nu niet genoeg
	if _, c := inlog(t, h, "proef-wachtwoord"); c != "" {
		t.Fatal("ingelogd zonder code")
	}
	f := url.Values{"wachtwoord": {"proef-wachtwoord"}, "code": {totpCode(g, uint64(time.Now().Unix())/30)}}.Encode()
	// de bevestigingscode is al gebruikt; neem de volgende stap als die nog
	// niet gebruikt is, anders wachten heeft geen zin in een test: zet de
	// laatst gebruikte teller terug
	a.mu.Lock()
	a.b.TOTPLaatst = 0
	a.mu.Unlock()
	w := verzoek(h, http.MethodPost, "/inloggen", f, "", map[string]string{"Content-Type": "application/x-www-form-urlencoded"})
	ok := false
	for _, c := range w.Result().Cookies() {
		ok = ok || (c.Name == afstandCookie && c.Value != "")
	}
	if !ok {
		t.Fatalf("met goede code niet ingelogd: %d %s", w.Code, w.Body.String())
	}
	// dezelfde code nog een keer: geweigerd
	w = verzoek(h, http.MethodPost, "/inloggen", f, "", map[string]string{"Content-Type": "application/x-www-form-urlencoded"})
	for _, c := range w.Result().Cookies() {
		if c.Name == afstandCookie && c.Value != "" {
			t.Fatal("dezelfde code werkte twee keer")
		}
	}
	// de inlogpagina vraagt om de code
	if b := verzoek(h, http.MethodGet, "/inloggen", "", "", nil).Body.String(); !strings.Contains(b, `name="code"`) {
		t.Fatal("geen codeveld op de inlogpagina")
	}
}

func TestAfstandDomeinAlleenMetTweestaps(t *testing.T) {
	_, a, _ := afstandProef(t)
	post := func(body string) map[string]any {
		r := httptest.NewRequest(http.MethodPost, "http://127.0.0.1/api/afstand", strings.NewReader(body))
		w := httptest.NewRecorder()
		a.beheer(w, r)
		var m map[string]any
		_ = json.Unmarshal(w.Body.Bytes(), &m)
		return m
	}
	if m := post(`{"domein":"proef.duckdns.org"}`); m["ok"] == true {
		t.Fatal("domeinnaam geaccepteerd zonder tweestapsinlog")
	}
	totpAanzetten(t, a)
	if m := post(`{"domein":"https://Proef.DuckDNS.org/"}`); m["ok"] != true {
		t.Fatalf("domeinnaam met tweestapsinlog geweigerd: %v", m)
	}
	if a.Stand().Domein != "proef.duckdns.org" {
		t.Fatalf("domein: %q", a.Stand().Domein)
	}
	if m := post(`{"totpUit":true}`); m["ok"] == true {
		t.Fatal("tweestapsinlog uit terwijl er een domeinnaam staat")
	}
	for _, d := range []string{"192.168.1.1", "geen spaties.nl", "a", "-x.nl"} {
		if geldigDomein(d) {
			t.Errorf("%q als domein geaccepteerd", d)
		}
	}
}

func TestAfstandGrensVoorIedereenVanBuiten(t *testing.T) {
	_, a, _ := afstandProef(t)
	for i := 0; i < 20; i++ {
		a.poging("203.0.113."+string(rune('0'+i%10))+string(rune('0'+i/10)), false)
	}
	if ok, _ := a.magProberen("198.51.100.7"); ok {
		t.Fatal("na 20 fouten van buiten mocht een nieuw buitenadres het nog proberen")
	}
	if ok, _ := a.magProberen("192.168.1.30"); !ok {
		t.Fatal("het eigen netwerk werd ook buitengesloten")
	}
}

func TestKlantIPAchterTunnel(t *testing.T) {
	r := httptest.NewRequest(http.MethodGet, "/", nil)
	r.RemoteAddr = "127.0.0.1:5555"
	r.Header.Set("CF-Connecting-IP", "198.51.100.9")
	if ip := klantIPVan(r); ip != "198.51.100.9" {
		t.Fatalf("via tunnel: %s", ip)
	}
	r.RemoteAddr = "203.0.113.5:5555" // rechtstreeks van internet: kop negeren
	if ip := klantIPVan(r); ip != "203.0.113.5" {
		t.Fatalf("vervalste kop gevolgd: %s", ip)
	}
}
