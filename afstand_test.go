// KOGGE Chat - chatmode voor de korte golf
// Copyright (c) 2026 Richard A. Hendriksen, PD3RAH
// Vrije software onder de MIT-licentie; zie het bestand LICENSE.

package main

import (
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const testHost = "192.168.1.20:47450"

// nieuweSessie meldt een apparaat aan zonder het inlogscherm.
func (a *Afstand) nieuweSessie(naam string) (string, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.nieuweSessieLocked(naam)
}

func afstandProef(t *testing.T) (*Engine, *Afstand, http.Handler) {
	t.Helper()
	d := t.TempDir()
	t.Setenv("HOME", d)
	t.Setenv("XDG_CONFIG_HOME", d)
	t.Setenv("APPDATA", d)
	cfg := *defaultConfig()
	cfg.DemoMode = true
	cfg.MyCall, cfg.MyGrid = "PA3TEST", "JO22"
	cfg.EQSLPass, cfg.QRZKey = "geheim-eqsl", "geheim-qrz"
	e := NewEngine(&cfg, NewHub())
	if _, err := startServer(e, e.hub, 0); err != nil {
		t.Fatal(err)
	}
	a := e.afstand
	a.mu.Lock()
	a.extraHosts = []string{"192.168.1.20"}
	ww, err := maakWachtwoord("proef-wachtwoord")
	if err != nil {
		t.Fatal(err)
	}
	a.zetWachtwoordLocked(ww)
	a.mu.Unlock()
	return e, a, a.handler()
}

func verzoek(h http.Handler, methode, pad, body, cookie string, kop map[string]string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(methode, "https://"+testHost+pad, strings.NewReader(body))
	r.Host = testHost
	r.RemoteAddr = "192.168.1.30:50000" // een apparaat in het thuisnetwerk
	if cookie != "" {
		r.AddCookie(&http.Cookie{Name: afstandCookie, Value: cookie})
	}
	if methode == http.MethodPost {
		r.Header.Set("Origin", "https://"+testHost)
	}
	for k, v := range kop {
		r.Header.Set(k, v)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func inlog(t *testing.T, h http.Handler, ww string) (*httptest.ResponseRecorder, string) {
	t.Helper()
	f := url.Values{"wachtwoord": {ww}, "naam": {"Proeftelefoon"}}.Encode()
	w := verzoek(h, http.MethodPost, "/inloggen", f, "", map[string]string{"Content-Type": "application/x-www-form-urlencoded"})
	for _, c := range w.Result().Cookies() {
		if c.Name == afstandCookie && c.Value != "" {
			if !c.Secure || !c.HttpOnly || c.SameSite != http.SameSiteStrictMode {
				t.Errorf("cookie niet streng genoeg: %+v", c)
			}
			return w, c.Value
		}
	}
	return w, ""
}

func TestAfstandZonderInloggenNiets(t *testing.T) {
	_, _, h := afstandProef(t)
	if w := verzoek(h, http.MethodGet, "/api/state", "", "", nil); w.Code != http.StatusUnauthorized {
		t.Fatalf("api zonder sessie: %d", w.Code)
	}
	if w := verzoek(h, http.MethodGet, "/", "", "", nil); w.Code != http.StatusSeeOther {
		t.Fatalf("pagina zonder sessie: %d", w.Code)
	}
	if w := verzoek(h, http.MethodGet, "/events", "", "", nil); w.Code != http.StatusUnauthorized {
		t.Fatalf("events zonder sessie: %d", w.Code)
	}
	if w := verzoek(h, http.MethodGet, "/api/state", "", "verzonnen", nil); w.Code != http.StatusUnauthorized {
		t.Fatalf("verzonnen cookie: %d", w.Code)
	}
}

func TestAfstandInloggen(t *testing.T) {
	_, a, h := afstandProef(t)
	if _, c := inlog(t, h, "fout-wachtwoord"); c != "" {
		t.Fatal("fout wachtwoord gaf toch een sessie")
	}
	w, c := inlog(t, h, "proef-wachtwoord")
	if c == "" {
		t.Fatalf("goed wachtwoord gaf geen sessie (%d)", w.Code)
	}
	if w := verzoek(h, http.MethodGet, "/api/state", "", c, nil); w.Code != 200 {
		t.Fatalf("state met sessie: %d", w.Code)
	}
	// het cookie staat niet leesbaar in het bestand
	b, _ := os.ReadFile(filepath.Join(appDir(), "afstand.json"))
	if strings.Contains(string(b), c) || strings.Contains(string(b), "proef-wachtwoord") {
		t.Fatal("cookie of wachtwoord leesbaar in afstand.json")
	}
	// afmelden op het eigen scherm werkt meteen
	st := a.Stand()
	if len(st.Apparaten) != 1 || st.Apparaten[0].Naam != "Proeftelefoon" || st.Apparaten[0].Hash != "" {
		t.Fatalf("apparatenlijst: %+v", st.Apparaten)
	}
	a.afmelden(st.Apparaten[0].ID)
	if w := verzoek(h, http.MethodGet, "/api/state", "", c, nil); w.Code != http.StatusUnauthorized {
		t.Fatalf("na afmelden nog toegang: %d", w.Code)
	}
}

func TestAfstandRadenAfgeremd(t *testing.T) {
	_, _, h := afstandProef(t)
	for i := 0; i < 5; i++ {
		inlog(t, h, "fout")
	}
	// ook het goede wachtwoord moet nu even wachten
	if _, c := inlog(t, h, "proef-wachtwoord"); c != "" {
		t.Fatal("na vijf fouten toch meteen binnen")
	}
}

func TestAfstandAlleenToegestaneOpdrachten(t *testing.T) {
	_, _, h := afstandProef(t)
	_, c := inlog(t, h, "proef-wachtwoord")
	json := map[string]string{"Content-Type": "application/json"}
	for _, cmd := range []string{"updateNu", "bijwerken", "meldTest", "demo", "iets"} {
		if w := verzoek(h, http.MethodPost, "/api/cmd", `{"cmd":"`+cmd+`"}`, c, json); w.Code != http.StatusForbidden {
			t.Errorf("%s op afstand: %d, wil 403", cmd, w.Code)
		}
	}
	if w := verzoek(h, http.MethodPost, "/api/cmd", `{"cmd":"halt"}`, c, json); w.Code != 200 {
		t.Errorf("halt op afstand: %d", w.Code)
	}
	for _, p := range []string{"/api/config", "/api/poort", "/api/testcat", "/api/afstand", "/api/log", "/api/proef"} {
		if w := verzoek(h, http.MethodPost, p, `{}`, c, json); w.Code != http.StatusForbidden {
			t.Errorf("POST %s op afstand: %d, wil 403", p, w.Code)
		}
	}
	if w := verzoek(h, http.MethodGet, "/api/devices", "", c, nil); w.Code != http.StatusForbidden {
		t.Errorf("GET /api/devices op afstand: %d", w.Code)
	}
	if w := verzoek(h, http.MethodGet, "/api/afstand", "", c, nil); w.Code != http.StatusForbidden {
		t.Errorf("GET /api/afstand op afstand: %d", w.Code)
	}
}

func TestAfstandConfigZonderGeheimen(t *testing.T) {
	_, _, h := afstandProef(t)
	_, c := inlog(t, h, "proef-wachtwoord")
	w := verzoek(h, http.MethodGet, "/api/config", "", c, nil)
	if strings.Contains(w.Body.String(), "geheim-") {
		t.Fatal("wachtwoorden of sleutels gingen naar het apparaat op afstand")
	}
	if !strings.Contains(w.Body.String(), "PA3TEST") {
		t.Fatal("de gewone instellingen ontbreken")
	}
	var wie map[string]any
	_ = json.Unmarshal(verzoek(h, http.MethodGet, "/api/wie", "", c, nil).Body.Bytes(), &wie)
	if wie["afstand"] != true {
		t.Fatalf("wie: %v", wie)
	}
}

func TestAfstandVreemdeHerkomst(t *testing.T) {
	_, _, h := afstandProef(t)
	_, c := inlog(t, h, "proef-wachtwoord")
	k := map[string]string{"Origin": "https://evil.example", "Content-Type": "application/json"}
	if w := verzoek(h, http.MethodPost, "/api/cmd", `{"cmd":"chatCQ"}`, c, k); w.Code != http.StatusForbidden {
		t.Fatalf("opdracht van vreemde site: %d", w.Code)
	}
	k = map[string]string{"Sec-Fetch-Site": "cross-site"}
	if w := verzoek(h, http.MethodGet, "/api/state", "", c, k); w.Code != http.StatusForbidden {
		t.Fatalf("cross-site lezen: %d", w.Code)
	}
	// inloggen vanaf een vreemde site ook niet
	f := url.Values{"wachtwoord": {"proef-wachtwoord"}}.Encode()
	if w := verzoek(h, http.MethodPost, "/inloggen", f, "", map[string]string{"Origin": "https://evil.example", "Content-Type": "application/x-www-form-urlencoded"}); w.Code != http.StatusForbidden {
		t.Fatalf("inloggen vanaf vreemde site: %d", w.Code)
	}
}

func TestAfstandEigenSchermNietGeraakt(t *testing.T) {
	_, a, _ := afstandProef(t)
	// het eigen scherm mag /api/afstand wel, en ziet geen hashes
	r := httptest.NewRequest(http.MethodGet, "http://127.0.0.1/api/afstand", nil)
	w := httptest.NewRecorder()
	a.beheer(w, r)
	if w.Code != 200 || strings.Contains(w.Body.String(), a.b.Hash) {
		t.Fatalf("beheer: %d %s", w.Code, w.Body.String())
	}
}

func TestAfstandWachtwoordTeKort(t *testing.T) {
	if _, err := maakWachtwoord("kort"); err == nil {
		t.Fatal("een te kort wachtwoord werd geaccepteerd")
	}
}

func TestAfstandPBKDF2(t *testing.T) {
	// RFC 7914 / bekende testvector voor PBKDF2-HMAC-SHA256
	got := pbkdf2SHA256([]byte("passwd"), []byte("salt"), 1, 64)
	want := "55ac046e56e3089fec1691c22544b605f94185216dde0465e68b9d57c20dacbc49ca9cccf179b645991664b39d77ef317c71b845b1e30bd509112041d3a19783"
	if hexS(got) != want {
		t.Fatalf("pbkdf2 klopt niet: %s", hexS(got))
	}
}

func hexS(b []byte) string {
	const h = "0123456789abcdef"
	s := make([]byte, 0, len(b)*2)
	for _, c := range b {
		s = append(s, h[c>>4], h[c&15])
	}
	return string(s)
}

func TestAfstandStoptZendenBijVerbindingsverlies(t *testing.T) {
	e, a, _ := afstandProef(t)
	tok, _ := a.nieuweSessie("telefoon")
	_ = tok
	id := a.Stand().Apparaten[0].ID
	e.mu.Lock()
	e.tuning = true // doet alsof de set zendt
	e.mu.Unlock()
	a.zetEigenaar(id)
	a.mu.Lock()
	a.hartslag[id] = time.Now().Add(-afstandVerbrekenNa - time.Second)
	a.mu.Unlock()
	deadline := time.Now().Add(4 * time.Second)
	for time.Now().Before(deadline) {
		e.mu.Lock()
		tun := e.tuning
		e.mu.Unlock()
		if !tun {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatal("de uitzending liep door terwijl het apparaat op afstand weg was")
}

func TestAfstandAdresSoort(t *testing.T) {
	for _, g := range []struct{ ip, naam, wil string }{
		{"192.168.1.20", "Wi-Fi", "thuis"},
		{"10.0.0.5", "Ethernet", "thuis"},
		{"172.24.80.1", "vEthernet (WSL)", "virtueel"},
		{"192.168.56.1", "VirtualBox Host-Only Network", "virtueel"},
		{"100.101.102.103", "Tailscale", "vpn"},
		{"100.70.1.2", "Ethernet 3", "vpn"},
	} {
		if s := adresSoort(net.ParseIP(g.ip), g.naam); s != g.wil {
			t.Errorf("%s (%s): %s, wil %s", g.ip, g.naam, s, g.wil)
		}
	}
}

func TestAfstandOpruimen(t *testing.T) {
	_, a, _ := afstandProef(t)
	nu := time.Now()
	a.mu.Lock()
	a.b.Sessies = []*AfstandSessie{
		{ID: "a1", Naam: "Android-telefoon", Laatst: nu.Add(-3 * time.Hour)},
		{ID: "a2", Naam: "Android-telefoon", Laatst: nu.Add(-time.Hour)},
		{ID: "i1", Naam: "iPad", Laatst: nu.Add(-2 * time.Hour)},
		{ID: "o1", Naam: "Oude laptop", Laatst: nu.Add(-40 * 24 * time.Hour)},
	}
	a.mu.Unlock()
	if weg, _ := a.opruimen(); weg != 2 {
		t.Fatalf("%d weg, wil 2", weg)
	}
	ids := ""
	for _, s := range a.Stand().Apparaten {
		ids += s.ID + " "
	}
	if ids != "a2 i1 " {
		t.Fatalf("over: %q", ids)
	}
}
