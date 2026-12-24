// KOGGE Chat - chatmode voor de korte golf
// Copyright (c) 2026 Richard A. Hendriksen, PD3RAH
// Vrije software onder de MIT-licentie; zie het bestand LICENSE.

package main

// Bediening op afstand (3.6).
//
// Het scherm van KOGGE Chat is een webpagina die het programma zelf
// aanbiedt, gewoonlijk alleen op 127.0.0.1. Met "Bediening op afstand" komt
// er een tweede ingang bij, op het thuisnetwerk, zodat een andere pc, telefoon
// of tablet hetzelfde scherm kan gebruiken. Geluid gaat er niet overheen: de
// set, de geluidskaart en het modem blijven in de shack.
//
// Die tweede ingang:
//   - staat standaard uit;
//   - is versleuteld (HTTPS, met een eigen certificaat);
//   - vraagt een wachtwoord; een apparaat dat ingelogd is, krijgt een
//     cookie en blijft ingelogd tot je het in Instellingen afmeldt;
//   - remt het raden van wachtwoorden af;
//   - mag minder dan het eigen scherm: chatten, zenden, band en frequentie
//     wel, instellingen, COM-poorten, updates en logboek-uploads niet;
//   - stopt het zenden als het apparaat dat op afstand bedient de
//     verbinding verliest.
//
// Het wachtwoord zelf wordt nergens bewaard: alleen een PBKDF2-hash met zout,
// in een eigen bestand (afstand.json) naast de instellingen.

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"html"
	"kogge/internal/acme/autocert"
	"log"
	"math/big"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

const (
	afstandPoortStandaard = 47450
	afstandIteraties      = 210000
	afstandCookie         = "kogge_afstand"
	afstandMinWachtwoord  = 8
	// zo lang mag het apparaat dat op afstand zond onbereikbaar zijn
	// voordat KOGGE Chat de uitzending zelf stopt
	afstandVerbrekenNa = 15 * time.Second
)

// AfstandSessie is één ingelogd apparaat. Van het cookie bewaren we alleen
// de hash: wie het bestand leest, kan er niet mee inloggen.
type AfstandSessie struct {
	ID      string    `json:"id"`   // korte naam voor het scherm (eerste tekens van de hash)
	Hash    string    `json:"hash"` // sha256 van het cookie
	Naam    string    `json:"naam"`
	Gemaakt time.Time `json:"gemaakt"`
	Laatst  time.Time `json:"laatst"`
	IP      string    `json:"ip,omitempty"` // laatst gezien vanaf dit adres
}

type afstandBestand struct {
	Aan       bool             `json:"aan"`
	Poort     int              `json:"poort"`
	Zout      string           `json:"zout"`
	Hash      string           `json:"hash"`
	Iteraties int              `json:"iteraties"`
	Sessies   []*AfstandSessie `json:"sessies"`
	// via internet (router met port forwarding)
	Domein      string `json:"domein,omitempty"`
	LetsEncrypt bool   `json:"letsencrypt,omitempty"`
	// tweestapsinlog
	TOTPAan    bool   `json:"totpAan,omitempty"`
	TOTPGeheim string `json:"totpGeheim,omitempty"`
	TOTPLaatst uint64 `json:"totpLaatst,omitempty"`
}

type afstandPoging struct {
	fout    int
	tot     time.Time
	laatste time.Time
}

type Afstand struct {
	mu               sync.Mutex
	b                afstandBestand
	pad              string
	e                *Engine
	hub              *Hub
	mux              http.Handler
	srv              *http.Server
	fout             string // waarom de ingang niet draait (poort bezet e.d.)
	pogin            map[string]*afstandPoging
	laatsteBediening time.Time // laatste opdracht van een apparaat op afstand
	zondOpAfstand    bool      // de lopende of laatste uitzending kwam van afstand
	wegSinds         time.Time // sinds wanneer er geen apparaat op afstand meer verbonden is
	// via internet
	le         *autocert.Manager
	leFout     string
	leTot      time.Time
	totpWacht  string      // nieuw geheim dat nog bevestigd moet worden
	globaal    []time.Time // foute pogingen van buiten het eigen netwerk
	globaalTot time.Time   // tot wanneer inloggen van buiten dicht is
}

type afstandSleutel struct{}

// isAfstand: kwam dit verzoek binnen via de ingang voor bediening op afstand?
func isAfstand(r *http.Request) bool {
	v, _ := r.Context().Value(afstandSleutel{}).(bool)
	return v
}

func nieuwAfstand(e *Engine, hub *Hub, mux http.Handler) *Afstand {
	a := &Afstand{e: e, hub: hub, mux: mux, pad: filepath.Join(appDir(), "afstand.json"), pogin: map[string]*afstandPoging{}}
	if b, err := os.ReadFile(a.pad); err == nil {
		_ = json.Unmarshal(b, &a.b)
	}
	if a.b.Poort <= 0 || a.b.Poort > 65535 {
		a.b.Poort = afstandPoortStandaard
	}
	go a.bewaking()
	return a
}

func (a *Afstand) bewaarLocked() error {
	b, err := json.MarshalIndent(a.b, "", "  ")
	if err != nil {
		return err
	}
	tmp := a.pad + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, a.pad)
}

// --- wachtwoord ------------------------------------------------------------

// pbkdf2 met HMAC-SHA256 (RFC 8018). crypto/pbkdf2 zit pas in Go 1.24.
func pbkdf2SHA256(ww, zout []byte, iter, lengte int) []byte {
	prf := hmac.New(sha256.New, ww)
	var uit []byte
	for blok := uint32(1); len(uit) < lengte; blok++ {
		prf.Reset()
		prf.Write(zout)
		prf.Write([]byte{byte(blok >> 24), byte(blok >> 16), byte(blok >> 8), byte(blok)})
		u := prf.Sum(nil)
		t := append([]byte(nil), u...)
		for i := 1; i < iter; i++ {
			prf.Reset()
			prf.Write(u)
			u = prf.Sum(u[:0])
			for j := range t {
				t[j] ^= u[j]
			}
		}
		uit = append(uit, t...)
	}
	return uit[:lengte]
}

func (a *Afstand) zetWachtwoordLocked(ww string) error {
	if len([]rune(ww)) < afstandMinWachtwoord {
		return fmt.Errorf("het wachtwoord moet minstens %d tekens hebben", afstandMinWachtwoord)
	}
	zout := make([]byte, 16)
	if _, err := rand.Read(zout); err != nil {
		return err
	}
	a.b.Zout = hex.EncodeToString(zout)
	a.b.Iteraties = afstandIteraties
	a.b.Hash = hex.EncodeToString(pbkdf2SHA256([]byte(ww), zout, afstandIteraties, 32))
	// een nieuw wachtwoord meldt alle apparaten af
	a.b.Sessies = nil
	return nil
}

func (a *Afstand) wachtwoordKlopt(ww string) bool {
	a.mu.Lock()
	zoutHex, hashHex, iter := a.b.Zout, a.b.Hash, a.b.Iteraties
	a.mu.Unlock()
	zout, err1 := hex.DecodeString(zoutHex)
	want, err2 := hex.DecodeString(hashHex)
	if err1 != nil || err2 != nil || len(want) == 0 || iter <= 0 {
		return false
	}
	got := pbkdf2SHA256([]byte(ww), zout, iter, len(want))
	return subtle.ConstantTimeCompare(got, want) == 1
}

// --- sessies ---------------------------------------------------------------

func tokenHash(t string) string {
	h := sha256.Sum256([]byte(t))
	return hex.EncodeToString(h[:])
}

func (a *Afstand) nieuweSessie(naam string) (string, error) {
	r := make([]byte, 32)
	if _, err := rand.Read(r); err != nil {
		return "", err
	}
	tok := base64.RawURLEncoding.EncodeToString(r)
	h := tokenHash(tok)
	naam = strings.TrimSpace(naam)
	if len([]rune(naam)) > 40 {
		naam = string([]rune(naam)[:40])
	}
	nu := time.Now()
	a.mu.Lock()
	defer a.mu.Unlock()
	a.b.Sessies = append(a.b.Sessies, &AfstandSessie{ID: h[:8], Hash: h, Naam: naam, Gemaakt: nu, Laatst: nu})
	// niet eindeloos laten groeien
	if len(a.b.Sessies) > 20 {
		sort.Slice(a.b.Sessies, func(i, j int) bool { return a.b.Sessies[i].Laatst.After(a.b.Sessies[j].Laatst) })
		a.b.Sessies = a.b.Sessies[:20]
	}
	return tok, a.bewaarLocked()
}

func (a *Afstand) sessieVan(r *http.Request) *AfstandSessie {
	c, err := r.Cookie(afstandCookie)
	if err != nil || c.Value == "" {
		return nil
	}
	h := tokenHash(c.Value)
	a.mu.Lock()
	defer a.mu.Unlock()
	for _, s := range a.b.Sessies {
		if subtle.ConstantTimeCompare([]byte(s.Hash), []byte(h)) == 1 {
			ip := klantIPVan(r)
			if time.Since(s.Laatst) > time.Minute || s.IP != ip {
				s.Laatst = time.Now()
				s.IP = ip
				_ = a.bewaarLocked()
			}
			return s
		}
	}
	return nil
}

// opruimen: dubbele apparaten (zelfde naam) weg, alleen de laatst gebruikte
// blijft; en apparaten die een maand niet meer gebruikt zijn.
func (a *Afstand) opruimen() int {
	a.mu.Lock()
	defer a.mu.Unlock()
	sort.Slice(a.b.Sessies, func(i, j int) bool { return a.b.Sessies[i].Laatst.After(a.b.Sessies[j].Laatst) })
	gezien := map[string]bool{}
	var rest []*AfstandSessie
	for _, s := range a.b.Sessies {
		k := strings.ToLower(strings.TrimSpace(s.Naam))
		if gezien[k] || time.Since(s.Laatst) > 30*24*time.Hour {
			continue
		}
		gezien[k] = true
		rest = append(rest, s)
	}
	weg := len(a.b.Sessies) - len(rest)
	a.b.Sessies = rest
	_ = a.bewaarLocked()
	return weg
}

func (a *Afstand) afmelden(id string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	var rest []*AfstandSessie
	for _, s := range a.b.Sessies {
		if id != "" && s.ID != id {
			rest = append(rest, s)
		}
	}
	a.b.Sessies = rest
	_ = a.bewaarLocked()
}

// --- raden afremmen --------------------------------------------------------

func klantIP(r *http.Request) string {
	h, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return h
}

// magProberen: false als dit adres nog even moet wachten. Na vijf fouten
// een minuut, daarna steeds twee keer zo lang, tot een kwartier. Daarnaast:
// na 20 foute pogingen van buiten het eigen netwerk binnen 10 minuten gaat
// inloggen van buitenaf een kwartier helemaal dicht (tegen raden vanaf veel
// adressen tegelijk); het eigen netwerk kan dan gewoon inloggen.
func (a *Afstand) magProberen(ip string) (bool, time.Duration) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if !eigenNetwerk(ip) {
		if w := time.Until(a.globaalTot); w > 0 {
			return false, w
		}
	}
	p := a.pogin[ip]
	if p == nil {
		return true, 0
	}
	if w := time.Until(p.tot); w > 0 {
		return false, w
	}
	return true, 0
}

func (a *Afstand) poging(ip string, goed bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if goed {
		delete(a.pogin, ip)
		return
	}
	p := a.pogin[ip]
	if p == nil {
		p = &afstandPoging{}
		a.pogin[ip] = p
	}
	p.fout++
	p.laatste = time.Now()
	if !eigenNetwerk(ip) {
		nu := time.Now()
		var rest []time.Time
		for _, t := range a.globaal {
			if nu.Sub(t) < 10*time.Minute {
				rest = append(rest, t)
			}
		}
		a.globaal = append(rest, nu)
		if len(a.globaal) >= 20 {
			a.globaalTot = nu.Add(15 * time.Minute)
			a.globaal = nil
			log.Println("bediening op afstand: te veel foute pogingen van buitenaf; inloggen van buiten een kwartier dicht")
		}
	}
	if p.fout >= 5 {
		w := time.Minute << uint(min(p.fout-5, 4))
		if w > 15*time.Minute {
			w = 15 * time.Minute
		}
		p.tot = time.Now().Add(w)
	}
	// oude adressen opruimen
	if len(a.pogin) > 500 {
		for k, v := range a.pogin {
			if time.Since(v.laatste) > time.Hour {
				delete(a.pogin, k)
			}
		}
	}
}

// --- wat mag op afstand ----------------------------------------------------

// Opdrachten die een apparaat op afstand mag geven. Alles wat de set of het
// programma kan ontregelen zonder dat je er in de shack bij kunt (COM-poort,
// updates, programma's sluiten) blijft op het eigen scherm.
var afstandOpdrachten = map[string]bool{
	"halt": true, "tune": true, "alcInstellen": true, "autoALC": true,
	"rfPwr": true, "txLevel": true, "dial": true, "chatLogNow": true,
	"taal": true, "band": true, "mode": true, "nieuwsGezien": true,
	"updateWeg": true, "chatConnect": true, "chatDisconnect": true,
	"chatGehoordWis": true, "chatCQ": true, "chatSend": true, "chatFreq": true,
}

// opdrachten die (kunnen) zenden; die tellen voor de bewaking
var afstandZendOpdrachten = map[string]bool{
	"tune": true, "alcInstellen": true, "chatConnect": true, "chatCQ": true, "chatSend": true,
}

// alleen lezen, voor het scherm op afstand
var afstandLezen = map[string]bool{
	"/api/ping": true, "/api/state": true, "/api/recent": true, "/api/chatmsgs": true,
	"/api/actief": true, "/api/chatstatus": true, "/api/skeds": true, "/api/thema": true,
	"/api/config": true, "/api/postbus": true, "/api/wie": true, "/licentie": true,
}

// schrijven op afstand (naast /api/cmd)
var afstandSchrijven = map[string]bool{
	"/api/postbus": true, "/api/skeds": true,
}

func verboden(w http.ResponseWriter, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusForbidden)
	json.NewEncoder(w).Encode(map[string]any{"ok": false, "msg": vertaalMelding(huidigeTaal(), msg)})
}

// eigenHerkomst: Origin en Referer (als ze er zijn) moeten van dezelfde
// host komen als waar het verzoek naartoe ging, en de browser mag het
// verzoek niet als cross-site markeren.
func eigenHerkomst(r *http.Request) bool {
	eigen := func(u string) bool {
		return u == "https://"+r.Host || strings.HasPrefix(u, "https://"+r.Host+"/")
	}
	if o := r.Header.Get("Origin"); o != "" && !eigen(o) {
		return false
	}
	if ref := r.Header.Get("Referer"); ref != "" && !eigen(ref) {
		return false
	}
	switch r.Header.Get("Sec-Fetch-Site") {
	case "cross-site", "same-site":
		return false
	}
	return true
}

func (a *Afstand) handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Frame-Options", "DENY")
		h.Set("Content-Security-Policy", "frame-ancestors 'none'")
		h.Set("Referrer-Policy", "same-origin")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Cache-Control", "no-store")
		r = r.WithContext(context.WithValue(r.Context(), afstandSleutel{}, true))

		switch r.URL.Path {
		case "/inloggen":
			a.inloggen(w, r)
			return
		case "/afmelden":
			if r.Method == http.MethodPost && eigenHerkomst(r) {
				if s := a.sessieVan(r); s != nil {
					a.afmelden(s.ID)
				}
			}
			http.SetCookie(w, &http.Cookie{Name: afstandCookie, Value: "", Path: "/", MaxAge: -1, Secure: true, HttpOnly: true, SameSite: http.SameSiteStrictMode})
			http.Redirect(w, r, "/inloggen", http.StatusSeeOther)
			return
		case "/logo.svg", "/fonts/", "/favicon.ico":
			a.muxNu().ServeHTTP(w, r)
			return
		}
		if strings.HasPrefix(r.URL.Path, "/fonts/") {
			a.muxNu().ServeHTTP(w, r)
			return
		}
		s := a.sessieVan(r)
		if s == nil {
			if strings.HasPrefix(r.URL.Path, "/api/") || r.URL.Path == "/events" {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusUnauthorized)
				json.NewEncoder(w).Encode(map[string]any{"ok": false, "msg": "inloggen nodig"})
				return
			}
			http.Redirect(w, r, "/inloggen", http.StatusSeeOther)
			return
		}
		lezen := r.Method == http.MethodGet || r.Method == http.MethodHead
		if (strings.HasPrefix(r.URL.Path, "/api/") || !lezen) && !eigenHerkomst(r) {
			verboden(w, "verboden")
			return
		}
		switch {
		case r.URL.Path == "/events":
			a.hub.serveAls(w, r, true)
			return
		case r.URL.Path == "/api/wie":
			writeJSON(w, map[string]any{"afstand": true, "naam": s.Naam})
			return
		case r.URL.Path == "/api/config" && lezen:
			// zonder wachtwoorden en sleutels
			a.e.mu.Lock()
			c := *a.e.cfg
			a.e.mu.Unlock()
			c.EQSLPass, c.QRZKey, c.MeldSleutel = "", "", ""
			writeJSON(w, c)
			return
		case r.URL.Path == "/api/cmd" && r.Method == http.MethodPost:
			a.opdracht(w, r)
			return
		case strings.HasPrefix(r.URL.Path, "/api/"):
			if (lezen && afstandLezen[r.URL.Path]) || (!lezen && afstandSchrijven[r.URL.Path]) {
				a.muxNu().ServeHTTP(w, r)
				return
			}
			verboden(w, "Dit kan alleen op de pc waar KOGGE Chat draait, niet op afstand.")
			return
		case !lezen:
			verboden(w, "verboden")
			return
		}
		a.muxNu().ServeHTTP(w, r)
	})
}

// opdracht: /api/cmd op afstand. We lezen de opdracht, kijken of hij mag, en
// geven hem dan door aan de gewone afhandeling.
func (a *Afstand) opdracht(w http.ResponseWriter, r *http.Request) {
	body, err := ioReadAllMax(r, 1<<20)
	if err != nil {
		http.Error(w, "te groot", http.StatusRequestEntityTooLarge)
		return
	}
	var kop struct {
		Cmd string `json:"cmd"`
	}
	if json.Unmarshal(body, &kop) != nil {
		http.Error(w, "onleesbaar", 400)
		return
	}
	if !afstandOpdrachten[kop.Cmd] {
		verboden(w, "Dit kan alleen op de pc waar KOGGE Chat draait, niet op afstand.")
		return
	}
	a.mu.Lock()
	a.laatsteBediening = time.Now()
	if afstandZendOpdrachten[kop.Cmd] {
		a.zondOpAfstand = true
	}
	a.mu.Unlock()
	r.Body = ioNopCloser(body)
	a.muxNu().ServeHTTP(w, r)
}

// bewaking: zendt KOGGE Chat in opdracht van een apparaat op afstand, en is
// er al een kwart minuut geen apparaat op afstand meer verbonden, dan stopt
// het de uitzending. Op het eigen scherm in de shack zie je dan waarom.
func (a *Afstand) bewaking() {
	for {
		time.Sleep(time.Second)
		n := a.hub.afstandKlanten()
		a.mu.Lock()
		if n > 0 {
			a.wegSinds = time.Time{}
			a.mu.Unlock()
			continue
		}
		if a.wegSinds.IsZero() {
			a.wegSinds = time.Now()
		}
		stoppen := a.zondOpAfstand && time.Since(a.wegSinds) > afstandVerbrekenNa
		if stoppen {
			a.zondOpAfstand = false
		}
		a.mu.Unlock()
		if stoppen && a.e.bezigMetZenden() {
			log.Println("bediening op afstand: verbinding met het apparaat verloren; zenden gestopt")
			a.e.Halt()
			a.e.mu.Lock()
			ch := a.e.chat
			a.e.mu.Unlock()
			if ch != nil {
				if st, _ := ch.Toestand(); st == "verbonden" || st == "verbinden" {
					ch.Disconnect()
				}
			}
			a.e.setNotice("Zenden gestopt en verbinding verbroken: het apparaat op afstand was niet meer bereikbaar.")
		}
	}
}

// --- inlogpagina -----------------------------------------------------------

func (a *Afstand) inloggen(w http.ResponseWriter, r *http.Request) {
	melding := ""
	if r.Method == http.MethodPost {
		if !eigenHerkomst(r) {
			verboden(w, "verboden")
			return
		}
		ip := klantIPVan(r)
		if ok, wacht := a.magProberen(ip); !ok {
			melding = fmt.Sprintf(tekstAfstand("wacht"), int(wacht.Seconds())+1)
		} else {
			r.Body = http.MaxBytesReader(w, r.Body, 4096)
			_ = r.ParseForm()
			wwGoed := a.wachtwoordKlopt(r.PostForm.Get("wachtwoord"))
			codeGoed := !a.totpNodig() || (wwGoed && a.totpControle(r.PostForm.Get("code")))
			if wwGoed && codeGoed {
				a.poging(ip, true)
				naam := r.PostForm.Get("naam")
				if naam == "" {
					naam = apparaatNaam(r.UserAgent())
				}
				tok, err := a.nieuweSessie(naam)
				if err == nil {
					http.SetCookie(w, &http.Cookie{Name: afstandCookie, Value: tok, Path: "/", MaxAge: 400 * 24 * 3600,
						Secure: true, HttpOnly: true, SameSite: http.SameSiteStrictMode})
					log.Printf("bediening op afstand: %q ingelogd vanaf %s", naam, ip)
					if !eigenNetwerk(ip) {
						a.e.setNotice(fmt.Sprintf("Ingelogd op afstand via internet: %s (%s)", naam, ip))
					}
					http.Redirect(w, r, "/", http.StatusSeeOther)
					return
				}
				melding = err.Error()
			} else {
				// wat vertraging maakt raden ook trager
				time.Sleep(700 * time.Millisecond)
				a.poging(ip, false)
				log.Printf("bediening op afstand: fout wachtwoord of code vanaf %s", ip)
				melding = tekstAfstand("fout")
				if wwGoed && !codeGoed {
					melding = tekstAfstand("foutcode")
				}
			}
		}
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	fmt.Fprintf(w, inlogHTML, html.EscapeString(huidigeTaal()), tekstAfstand("titel"), tekstAfstand("uitleg"),
		tekstAfstand("wachtwoord"), tekstAfstand("naam"), html.EscapeString(apparaatNaam(r.UserAgent())),
		tekstAfstand("knop"), html.EscapeString(melding), codeVeld(a.totpNodig()))
}

// codeVeld: het veld voor de code uit de app, alleen als tweestapsinlog aan staat.
func codeVeld(nodig bool) string {
	if !nodig {
		return ""
	}
	return `<label for="cd">` + tekstAfstand("code") + `</label><input id="cd" name="code" inputmode="numeric" pattern="[0-9 ]{6,7}" maxlength="7" autocomplete="one-time-code" required>`
}

func tekstAfstand(k string) string {
	t := map[string][3]string{
		"titel":      {"KOGGE Chat op afstand", "KOGGE Chat remote", "KOGGE Chat aus der Ferne"},
		"uitleg":     {"Vul het wachtwoord in dat je in KOGGE Chat bij Instellingen › Op afstand hebt gekozen.", "Enter the password you chose in KOGGE Chat under Settings › Remote.", "Gib das Passwort ein, das du in KOGGE Chat unter Einstellungen › Fernbedienung gewählt hast."},
		"wachtwoord": {"Wachtwoord", "Password", "Passwort"},
		"naam":       {"Naam van dit apparaat", "Name of this device", "Name dieses Geräts"},
		"knop":       {"Inloggen", "Log in", "Anmelden"},
		"fout":       {"Dat wachtwoord klopt niet.", "That password is not correct.", "Das Passwort stimmt nicht."},
		"foutcode":   {"Die code klopt niet (of is al gebruikt). Neem de nieuwe code uit de app.", "That code is not correct (or already used). Take the new code from the app.", "Der Code stimmt nicht (oder wurde schon benutzt). Nimm den neuen Code aus der App."},
		"code":       {"Code uit de app (6 cijfers)", "Code from the app (6 digits)", "Code aus der App (6 Ziffern)"},
		"wacht":      {"Te vaak geprobeerd. Probeer het over %d seconden opnieuw.", "Too many attempts. Try again in %d seconds.", "Zu viele Versuche. Versuche es in %d Sekunden erneut."},
	}[k]
	switch huidigeTaal() {
	case "en":
		return t[1]
	case "de":
		return t[2]
	}
	return t[0]
}

// apparaatNaam: een leesbare naam uit de browserregel, als voorstel.
func apparaatNaam(ua string) string {
	l := strings.ToLower(ua)
	switch {
	case strings.Contains(l, "iphone"):
		return "iPhone"
	case strings.Contains(l, "ipad"):
		return "iPad"
	case strings.Contains(l, "android") && strings.Contains(l, "mobile"):
		return "Android-telefoon"
	case strings.Contains(l, "android"):
		return "Android-tablet"
	case strings.Contains(l, "mac os"):
		return "Mac"
	case strings.Contains(l, "windows"):
		return "Windows-pc"
	case strings.Contains(l, "linux"):
		return "Linux-pc"
	}
	return "Apparaat"
}

const inlogHTML = `<!doctype html><html lang="%s" translate="no" class="notranslate"><head><meta charset="utf-8"><meta name="google" content="notranslate">
<meta name="viewport" content="width=device-width,initial-scale=1">
<title>%[2]s</title>
<style>
body{font-family:system-ui,sans-serif;background:#0f1b2d;color:#e8eef7;margin:0;display:grid;place-items:center;min-height:100vh}
form{box-sizing:border-box;background:#182a44;padding:26px 24px;border-radius:14px;width:min(360px,90vw);box-shadow:0 8px 30px #0006}
h1{font-size:1.25em;margin:0 0 8px}p{color:#b9c6d8;font-size:.92em;line-height:1.45;margin:0 0 16px}
label{display:block;font-size:.88em;margin:12px 0 4px;color:#b9c6d8}
input{width:100%%;box-sizing:border-box;padding:11px 12px;border-radius:9px;border:1px solid #33496b;background:#0f1b2d;color:#fff;font-size:1em}
button{margin-top:18px;width:100%%;padding:12px;border:0;border-radius:9px;background:#f08a24;color:#111;font-weight:700;font-size:1em}
.fout{color:#ffb4a8;min-height:1.2em;margin-top:12px;font-size:.9em}
</style></head><body>
<form method="post" action="/inloggen" autocomplete="on">
<h1>%[2]s</h1><p>%[3]s</p>
<label for="ww">%[4]s</label><input id="ww" name="wachtwoord" type="password" autocomplete="current-password" required autofocus>
%[9]s
<label for="nm">%[5]s</label><input id="nm" name="naam" value="%[6]s" maxlength="40">
<button type="submit">%[7]s</button>
<div class="fout">%[8]s</div>
</form></body></html>`

// --- certificaat ------------------------------------------------------------

// certificaat: een eigen certificaat voor HTTPS, één keer gemaakt en daarna
// bewaard. De browser waarschuwt de eerste keer dat hij het niet kent; dat
// klopt, want het is van jouw eigen pc. De vingerafdruk staat in
// Instellingen, zodat je kunt nagaan dat het de goede is.
func (a *Afstand) certificaat() (tls.Certificate, string, error) {
	certPad := filepath.Join(appDir(), "afstand-cert.pem")
	sleutelPad := filepath.Join(appDir(), "afstand-sleutel.pem")
	if c, err := tls.LoadX509KeyPair(certPad, sleutelPad); err == nil {
		if x, err := x509.ParseCertificate(c.Certificate[0]); err == nil && time.Until(x.NotAfter) > 30*24*time.Hour {
			return c, vingerafdruk(c.Certificate[0]), nil
		}
	}
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return tls.Certificate{}, "", err
	}
	sn, _ := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 120))
	naam, _ := os.Hostname()
	tpl := &x509.Certificate{
		SerialNumber: sn,
		Subject:      pkix.Name{CommonName: "KOGGE Chat " + naam, Organization: []string{"KOGGE Chat"}},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(820 * 24 * time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		DNSNames:     []string{"localhost"},
		IPAddresses:  []net.IP{net.ParseIP("127.0.0.1")},
	}
	if naam != "" {
		tpl.DNSNames = append(tpl.DNSNames, naam)
	}
	for _, ip := range eigenAdressen() {
		tpl.IPAddresses = append(tpl.IPAddresses, net.ParseIP(ip))
	}
	der, err := x509.CreateCertificate(rand.Reader, tpl, tpl, &key.PublicKey, key)
	if err != nil {
		return tls.Certificate{}, "", err
	}
	kb, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		return tls.Certificate{}, "", err
	}
	_ = os.WriteFile(sleutelPad, pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: kb}), 0o600)
	_ = os.WriteFile(certPad, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), 0o644)
	c, err := tls.X509KeyPair(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: kb}))
	return c, vingerafdruk(der), err
}

func vingerafdruk(der []byte) string {
	h := sha256.Sum256(der)
	s := strings.ToUpper(hex.EncodeToString(h[:]))
	var d []string
	for i := 0; i < 16; i += 2 { // eerste 8 bytes is genoeg om te vergelijken
		d = append(d, s[i:i+2])
	}
	return strings.Join(d, ":")
}

// eigenAdressen: de IPv4-adressen waarop deze pc in het netwerk te vinden is
// (thuisnetwerk en Tailscale/CGNAT), zonder 127.0.0.1.
func eigenAdressen() []string {
	var uit []string
	ifs, _ := net.Interfaces()
	for _, i := range ifs {
		if i.Flags&net.FlagUp == 0 || i.Flags&net.FlagLoopback != 0 {
			continue
		}
		adrs, _ := i.Addrs()
		for _, ad := range adrs {
			n, ok := ad.(*net.IPNet)
			if !ok || n.IP.To4() == nil || n.IP.IsLinkLocalUnicast() {
				continue
			}
			uit = append(uit, n.IP.String())
		}
	}
	sort.Strings(uit)
	return uit
}

// AfstandAdres: één adres van deze pc, met wat erbij hoort om te kiezen.
type AfstandAdres struct {
	IP       string `json:"ip"`
	Naam     string `json:"naam"`     // naam van de netwerkaansluiting (Wi-Fi, Ethernet ...)
	Soort    string `json:"soort"`    // thuis, vpn, virtueel, anders
	Voorkeur bool   `json:"voorkeur"` // het adres waarlangs deze pc naar buiten gaat
}

// hoofdAdres: het adres waarlangs deze pc het internet op gaat. Er gaat
// niets de deur uit: een UDP-"verbinding" kiest alleen de route.
func hoofdAdres() string {
	c, err := net.Dial("udp", "192.0.2.1:9") // TEST-NET, nooit echt verstuurd
	if err != nil {
		return ""
	}
	defer c.Close()
	if a, ok := c.LocalAddr().(*net.UDPAddr); ok {
		return a.IP.String()
	}
	return ""
}

func adresSoort(ip net.IP, naam string) string {
	l := strings.ToLower(naam)
	for _, v := range []string{"vethernet", "virtualbox", "vmware", "wsl", "hyper-v", "docker", "vbox", "virbr", "veth", "br-"} {
		if strings.Contains(l, v) {
			return "virtueel"
		}
	}
	if strings.Contains(l, "tailscale") || strings.Contains(l, "wireguard") || strings.Contains(l, "zerotier") {
		return "vpn"
	}
	if ip4 := ip.To4(); ip4 != nil && ip4[0] == 100 && ip4[1]&0xC0 == 64 {
		return "vpn" // 100.64.0.0/10: Tailscale en dergelijke
	}
	if ip.IsPrivate() {
		return "thuis"
	}
	return "anders"
}

// adresLijst: alle adressen, het waarschijnlijk goede bovenaan, virtuele
// aansluitingen (WSL, VirtualBox ...) onderaan.
func adresLijst() []AfstandAdres {
	hoofd := hoofdAdres()
	var uit []AfstandAdres
	ifs, _ := net.Interfaces()
	for _, i := range ifs {
		if i.Flags&net.FlagUp == 0 || i.Flags&net.FlagLoopback != 0 {
			continue
		}
		adrs, _ := i.Addrs()
		for _, ad := range adrs {
			n, ok := ad.(*net.IPNet)
			if !ok || n.IP.To4() == nil || n.IP.IsLinkLocalUnicast() {
				continue
			}
			uit = append(uit, AfstandAdres{IP: n.IP.String(), Naam: i.Name, Soort: adresSoort(n.IP, i.Name), Voorkeur: n.IP.String() == hoofd})
		}
	}
	rang := func(a AfstandAdres) int {
		switch {
		case a.Voorkeur:
			return 0
		case a.Soort == "thuis":
			return 1
		case a.Soort == "vpn":
			return 2
		case a.Soort == "anders":
			return 3
		}
		return 4
	}
	sort.SliceStable(uit, func(i, j int) bool { return rang(uit[i]) < rang(uit[j]) })
	// geen voorkeur gevonden: het eerste thuisadres is de beste gok
	if len(uit) > 0 && !uit[0].Voorkeur && uit[0].Soort == "thuis" {
		uit[0].Voorkeur = true
	}
	return uit
}

// --- aan en uit ---------------------------------------------------------------

func (a *Afstand) Start() {
	a.mu.Lock()
	aan, poort, heeftWW := a.b.Aan, a.b.Poort, a.b.Hash != ""
	a.mu.Unlock()
	a.Stop()
	if !aan {
		return
	}
	if !heeftWW {
		a.zetFout("eerst een wachtwoord kiezen")
		return
	}
	cert, _, err := a.certificaat()
	if err != nil {
		a.zetFout("certificaat: " + err.Error())
		return
	}
	ln, err := net.Listen("tcp", fmt.Sprintf(":%d", poort))
	if err != nil {
		a.zetFout(fmt.Sprintf("poort %d is niet beschikbaar: %s", poort, err.Error()))
		log.Printf("bediening op afstand: %v", err)
		return
	}
	srv := &http.Server{
		Handler:           a.handler(),
		TLSConfig:         a.tlsInstellingen(cert),
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       120 * time.Second,
		ErrorLog:          log.New(stilLog{}, "", 0),
	}
	a.mu.Lock()
	a.srv, a.fout = srv, ""
	a.mu.Unlock()
	log.Printf("bediening op afstand aan op poort %d (%s)", poort, strings.Join(eigenAdressen(), ", "))
	go func() {
		if err := srv.ServeTLS(ln, "", ""); err != nil && !errors.Is(err, http.ErrServerClosed) {
			a.zetFout(err.Error())
		}
	}()
	a.vraagCertificaat()
}

// stilLog: TLS-handdrukfouten (browser die het certificaat nog niet kent)
// horen niet in het logboek.
type stilLog struct{}

func (stilLog) Write(p []byte) (int, error) { return len(p), nil }

func (a *Afstand) zetFout(s string) {
	a.mu.Lock()
	a.fout = s
	a.mu.Unlock()
}

func (a *Afstand) Stop() {
	a.mu.Lock()
	srv := a.srv
	a.srv = nil
	a.mu.Unlock()
	if srv != nil {
		ctx, stop := context.WithTimeout(context.Background(), 2*time.Second)
		_ = srv.Shutdown(ctx)
		stop()
		_ = srv.Close() // ook open /events-verbindingen
		log.Println("bediening op afstand uit")
	}
}

// --- beheer op het eigen scherm ---------------------------------------------

type afstandStand struct {
	Aan          bool             `json:"aan"`
	Draait       bool             `json:"draait"`
	Poort        int              `json:"poort"`
	Wachtwoord   bool             `json:"wachtwoord"`
	Adressen     []AfstandAdres   `json:"adressen"`
	Vingerafdruk string           `json:"vingerafdruk"`
	Fout         string           `json:"fout"`
	Verbonden    int              `json:"verbonden"`
	Apparaten    []*AfstandSessie `json:"apparaten"`
	// via internet
	Domein      string `json:"domein"`
	LetsEncrypt bool   `json:"letsencrypt"`
	LEFout      string `json:"leFout"`
	LETot       string `json:"leTot"` // datum tot wanneer het certificaat geldt
	TOTP        bool   `json:"totp"`
	Dicht       string `json:"dicht"` // inloggen van buiten tijdelijk dicht tot ...
}

func (a *Afstand) Stand() afstandStand {
	vinger := ""
	if c, err := tls.LoadX509KeyPair(filepath.Join(appDir(), "afstand-cert.pem"), filepath.Join(appDir(), "afstand-sleutel.pem")); err == nil {
		vinger = vingerafdruk(c.Certificate[0])
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	st := afstandStand{Aan: a.b.Aan, Draait: a.srv != nil, Poort: a.b.Poort, Wachtwoord: a.b.Hash != "",
		Adressen: adresLijst(), Vingerafdruk: vinger, Fout: vertaalMelding(huidigeTaal(), a.fout), Verbonden: a.hub.afstandKlanten(),
		Domein: a.b.Domein, LetsEncrypt: a.b.LetsEncrypt, LEFout: a.leFout, TOTP: a.b.TOTPAan}
	if !a.leTot.IsZero() {
		st.LETot = a.leTot.Format("2006-01-02")
	}
	if time.Now().Before(a.globaalTot) {
		st.Dicht = a.globaalTot.Format("15:04")
	}
	for _, s := range a.b.Sessies {
		k := *s
		k.Hash = ""
		st.Apparaten = append(st.Apparaten, &k)
	}
	sort.Slice(st.Apparaten, func(i, j int) bool { return st.Apparaten[i].Laatst.After(st.Apparaten[j].Laatst) })
	return st
}

// beheer: /api/afstand, alleen op het eigen scherm.
func (a *Afstand) beheer(w http.ResponseWriter, r *http.Request) {
	if isAfstand(r) {
		verboden(w, "Dit kan alleen op de pc waar KOGGE Chat draait, niet op afstand.")
		return
	}
	if r.Method == http.MethodPost {
		var req struct {
			Aan        *bool  `json:"aan"`
			Poort      int    `json:"poort"`
			Wachtwoord string `json:"wachtwoord"`
			Afmelden   string `json:"afmelden"` // id, of "alle"
			// via internet
			Domein      *string `json:"domein"`
			LetsEncrypt *bool   `json:"letsencrypt"`
			// tweestapsinlog
			TOTPStart    bool   `json:"totpStart"`
			TOTPBevestig string `json:"totpBevestig"`
			TOTPUit      bool   `json:"totpUit"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192)).Decode(&req); err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		if req.Afmelden != "" {
			if req.Afmelden == "alle" {
				a.afmelden("")
			} else if req.Afmelden == "dubbel" {
				a.opruimen()
			} else {
				a.afmelden(req.Afmelden)
			}
			writeJSON(w, map[string]any{"ok": true, "stand": a.Stand()})
			return
		}
		// tweestapsinlog: eerst een nieuw geheim tonen, pas na een goede code
		// uit de app wordt het actief
		if req.TOTPStart {
			g, err := nieuwTotpGeheim()
			if err != nil {
				writeJSON(w, map[string]any{"ok": false, "msg": err.Error()})
				return
			}
			a.mu.Lock()
			a.totpWacht = g
			a.mu.Unlock()
			writeJSON(w, map[string]any{"ok": true, "geheim": g, "uri": totpURI(g, a.e.roepnaam()), "stand": a.Stand()})
			return
		}
		if req.TOTPBevestig != "" {
			a.mu.Lock()
			g := a.totpWacht
			geh, err := totpGeheimUit(g)
			c, ok := uint64(0), false
			if g != "" && err == nil {
				c, ok = totpKlopt(geh, req.TOTPBevestig, time.Now(), 0)
			}
			if ok {
				a.b.TOTPGeheim, a.b.TOTPAan, a.b.TOTPLaatst, a.totpWacht = g, true, c, ""
				_ = a.bewaarLocked()
			}
			a.mu.Unlock()
			if !ok {
				writeJSON(w, map[string]any{"ok": false, "msg": "Die code klopt niet. Kijk of de klok van je telefoon goed staat en probeer de nieuwe code."})
				return
			}
			log.Println("bediening op afstand: tweestapsinlog aangezet")
			writeJSON(w, map[string]any{"ok": true, "stand": a.Stand()})
			return
		}
		if req.TOTPUit {
			a.mu.Lock()
			if a.b.Domein != "" {
				a.mu.Unlock()
				writeJSON(w, map[string]any{"ok": false, "msg": "Haal eerst de domeinnaam weg: via internet blijft tweestapsinlog verplicht."})
				return
			}
			a.b.TOTPAan, a.b.TOTPGeheim, a.b.TOTPLaatst = false, "", 0
			_ = a.bewaarLocked()
			a.mu.Unlock()
			writeJSON(w, map[string]any{"ok": true, "stand": a.Stand()})
			return
		}
		a.mu.Lock()
		if req.Domein != nil {
			d := strings.ToLower(strings.TrimSpace(*req.Domein))
			d = strings.TrimSuffix(strings.TrimPrefix(strings.TrimPrefix(d, "https://"), "http://"), "/")
			if d != "" && !geldigDomein(d) {
				a.mu.Unlock()
				writeJSON(w, map[string]any{"ok": false, "msg": "Dat is geen geldige domeinnaam (bijvoorbeeld naam.duckdns.org)."})
				return
			}
			if d != "" && !a.b.TOTPAan {
				a.mu.Unlock()
				writeJSON(w, map[string]any{"ok": false, "msg": "Zet eerst tweestapsinlog aan: via internet is dat verplicht."})
				return
			}
			if d != a.b.Domein {
				a.leFout, a.leTot = "", time.Time{}
			}
			a.b.Domein = d
		}
		if req.LetsEncrypt != nil {
			a.b.LetsEncrypt = *req.LetsEncrypt
		}
		if req.Wachtwoord != "" {
			if err := a.zetWachtwoordLocked(req.Wachtwoord); err != nil {
				a.mu.Unlock()
				writeJSON(w, map[string]any{"ok": false, "msg": err.Error()})
				return
			}
		}
		if req.Poort != 0 {
			if req.Poort < 1024 || req.Poort > 65535 {
				a.mu.Unlock()
				writeJSON(w, map[string]any{"ok": false, "msg": "kies een poort tussen 1024 en 65535"})
				return
			}
			a.b.Poort = req.Poort
		}
		if req.Aan != nil {
			if *req.Aan && a.b.Hash == "" {
				a.mu.Unlock()
				writeJSON(w, map[string]any{"ok": false, "msg": "eerst een wachtwoord kiezen"})
				return
			}
			a.b.Aan = *req.Aan
		}
		err := a.bewaarLocked()
		a.mu.Unlock()
		a.Start()
		if err != nil {
			writeJSON(w, map[string]any{"ok": false, "msg": "Instellingen konden niet worden opgeslagen: " + err.Error(), "stand": a.Stand()})
			return
		}
		writeJSON(w, map[string]any{"ok": true, "stand": a.Stand()})
		return
	}
	writeJSON(w, a.Stand())
}

func (a *Afstand) muxNu() http.Handler {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.mux
}
