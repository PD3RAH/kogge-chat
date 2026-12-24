// KOGGE Chat - chatmode voor de korte golf
// Reviewtests (externe review 3.6, 24-12-2026), aangepast aan het zendrecht
// per apparaat met hartslag en overgenomen in de testset.

package main

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"
)

// Alle tests gebruiken alleen tijdelijke bestanden en gesimuleerde toestand.
// Engine.Start, audio, CAT en de echte TLS-afstandsingang worden niet gestart.
func review36Proef(t *testing.T) (*Engine, *Afstand, http.Handler, string) {
	t.Helper()
	e, a, h := afstandProef(t)
	tok, err := a.nieuweSessie("review-apparaat")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(a.Stop)
	return e, a, h, tok
}

func review36Chat(e *Engine) {
	e.chat = NewChatEngine(e)
	e.chat.Configure(e.cfg)
}

// review36Verlopen: het apparaat dat het zendrecht heeft, stuurt al langer
// dan de termijn geen hartslag meer.
func review36Verlopen(a *Afstand) {
	a.mu.Lock()
	if a.eigenaar != "" {
		a.hartslag[a.eigenaar] = time.Now().Add(-afstandVerbrekenNa - time.Second)
	}
	a.mu.Unlock()
	// De productielus tikt eenmaal per seconde; de verstreken termijn is
	// hierboven ingesteld zodat de test geen echte 15 seconden hoeft te wachten.
	time.Sleep(1300 * time.Millisecond)
}

func TestReview36PassiefSchermMagBewakingNietOnderdrukken(t *testing.T) {
	e, a, _, _ := review36Proef(t)
	e.mu.Lock()
	e.tuning = true
	e.mu.Unlock()
	// apparaat A zendt, apparaat B kijkt alleen mee en blijft bereikbaar
	idA := a.Stand().Apparaten[0].ID
	a.zetEigenaar(idA)
	_, _ = a.nieuweSessie("tablet")
	var idB string
	for _, s := range a.Stand().Apparaten {
		if s.Naam == "tablet" {
			idB = s.ID
		}
	}
	a.tekenVanLeven(idB)
	c := make(chan []byte, 1)
	a.hub.mu.Lock()
	a.hub.clients[c] = &hubKlant{afstand: true, sessie: idB, stop: make(chan struct{})}
	a.hub.mu.Unlock()
	t.Cleanup(func() { a.hub.mu.Lock(); delete(a.hub.clients, c); a.hub.mu.Unlock() })
	review36Verlopen(a)
	e.mu.Lock()
	loopt := e.tuning
	e.mu.Unlock()
	if loopt {
		t.Fatal("zendopdracht blijft actief door een ander passief scherm")
	}
}

func TestReview36IngetrokkenSessieMoetEventsStoppen(t *testing.T) {
	_, a, h, tok := review36Proef(t)
	srv := httptest.NewServer(h)
	defer srv.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	r, _ := http.NewRequestWithContext(ctx, http.MethodGet, srv.URL+"/events", nil)
	r.AddCookie(&http.Cookie{Name: afstandCookie, Value: tok})
	resp, err := srv.Client().Do(r)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	br := bufio.NewReader(resp.Body)
	if _, err := br.ReadString('\n'); err != nil {
		t.Fatal(err)
	}
	if _, err := br.ReadString('\n'); err != nil {
		t.Fatal(err)
	}
	a.afmelden("")
	a.hub.Broadcast("notice", map[string]string{"text": "bericht na intrekken"})
	for {
		line, err := br.ReadString('\n')
		if strings.Contains(line, "bericht na intrekken") {
			t.Fatal("ingetrokken sessie ontvangt nog steeds nieuwe events")
		}
		if err != nil {
			break
		}
	}
}

func TestReview36WachtendeCQMoetBijVerliesVervallen(t *testing.T) {
	e, a, h, tok := review36Proef(t)
	review36Chat(e)
	w := verzoek(h, http.MethodPost, "/api/cmd", `{"cmd":"chatCQ"}`, tok,
		map[string]string{"Content-Type": "application/json"})
	if w.Code != 200 {
		t.Fatalf("CQ: %d %s", w.Code, w.Body.String())
	}
	// De scheduler heeft wegens een bezet kanaal nog geen burst vrijgegeven.
	review36Verlopen(a)
	syms, _ := e.chat.volgendeBurst(e.chat.now()+10, false)
	if len(syms) != 0 {
		t.Fatal("CQ wordt na verlopen verbinding alsnog vrijgegeven voor zenden")
	}
}

func TestReview36PostbusMoetOnderAfstandBewakingVallen(t *testing.T) {
	e, _, h, tok := review36Proef(t)
	review36Chat(e)
	e.post = NewPostbus(e)
	t.Cleanup(e.post.Halt)
	// klaarzetten kan alleen in de shack: wat later vanzelf zendt, valt
	// buiten het zicht van het apparaat op afstand
	for _, pad := range []string{"/api/postbus", "/api/skeds"} {
		w := verzoek(h, http.MethodPost, pad, `{"actie":"zet","aan":"PE1DEMO","tekst":"reviewbericht"}`, tok,
			map[string]string{"Content-Type": "application/json"})
		if w.Code != http.StatusForbidden {
			t.Fatalf("%s op afstand: %d, wil 403", pad, w.Code)
		}
	}
	if w := verzoek(h, http.MethodGet, "/api/postbus", "", tok, nil); w.Code != 200 {
		t.Fatalf("postbus bekijken op afstand: %d", w.Code)
	}
}

type review36WachtBody struct {
	bron   io.Reader
	binnen chan struct{}
	door   chan struct{}
	eerste bool
}

func (b *review36WachtBody) Read(p []byte) (int, error) {
	if !b.eerste {
		b.eerste = true
		close(b.binnen)
		<-b.door
	}
	return b.bron.Read(p)
}
func (b *review36WachtBody) Close() error { return nil }

func TestReview36GelijktijdigeInlogMoetBegrensdZijn(t *testing.T) {
	_, a, h, _ := review36Proef(t)
	const aantal = 8
	bodies := make([]*review36WachtBody, aantal)
	klaar := make(chan struct{}, aantal)
	for i := range bodies {
		body := &review36WachtBody{bron: strings.NewReader(url.Values{"wachtwoord": {"onjuist"}}.Encode()), binnen: make(chan struct{}), door: make(chan struct{})}
		bodies[i] = body
		r := httptest.NewRequest(http.MethodPost, "https://"+testHost+"/inloggen", body)
		r.RemoteAddr = "192.168.1.9:1234"
		r.Header.Set("Origin", "https://"+testHost)
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		go func(r *http.Request) { h.ServeHTTP(httptest.NewRecorder(), r); klaar <- struct{}{} }(r)
	}
	bereikt := 0
	for _, body := range bodies {
		select {
		case <-body.binnen:
			bereikt++
		case <-time.After(100 * time.Millisecond):
		}
	}
	for _, body := range bodies {
		close(body.door)
	}
	for range bodies {
		select {
		case <-klaar:
		case <-time.After(3 * time.Second):
			t.Fatal("inlog voltooit niet")
		}
	}
	a.mu.Lock()
	fouten := 0
	if p := a.pogin["192.168.1.9"]; p != nil {
		fouten = p.fout
	}
	a.mu.Unlock()
	if bereikt > 1 || fouten > 1 {
		t.Fatalf("%d gelijktijdige controles vanaf hetzelfde IP doorlopen; limiet van vijf reserveert geen lopende pogingen", fouten)
	}
}

// Het thema is op afstand een keuze van de browser zelf (ui/app.js), zodat
// de telefoon het scherm in de shack niet omzet; de server weigert dus.
func TestReview36ThemaOpAfstandNietVoorDeShack(t *testing.T) {
	_, _, h, tok := review36Proef(t)
	w := verzoek(h, http.MethodPost, "/api/thema", `{"thema":"dag"}`, tok, map[string]string{"Content-Type": "application/json"})
	if w.Code != http.StatusForbidden {
		t.Fatalf("thema van de shack op afstand veranderd: HTTP %d", w.Code)
	}
}

func TestReview36TOTPBevestigingMagOpslagfoutNietNegeren(t *testing.T) {
	_, a, _, _ := review36Proef(t)
	g, err := nieuwTotpGeheim()
	if err != nil {
		t.Fatal(err)
	}
	geh, _ := totpGeheimUit(g)
	a.mu.Lock()
	a.totpWacht = g
	a.mu.Unlock()
	// De bestaande configuratie heeft nog geen TOTP. Alleen de volgende
	// schrijfactie faalt; bij een herstart zou de oude configuratie terugkomen.
	if err := os.Mkdir(a.pad+".tmp", 0700); err != nil {
		t.Fatal(err)
	}
	code := totpCode(geh, uint64(time.Now().Unix())/totpStap)
	r := httptest.NewRequest(http.MethodPost, "http://127.0.0.1/api/afstand", strings.NewReader(`{"totpBevestig":"`+code+`"}`))
	w := httptest.NewRecorder()
	a.beheer(w, r)
	ruw, err := os.ReadFile(a.pad)
	if err != nil {
		t.Fatal(err)
	}
	var bewaard afstandBestand
	if err := json.Unmarshal(ruw, &bewaard); err != nil {
		t.Fatal(err)
	}
	var antwoord struct {
		OK bool `json:"ok"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &antwoord); err != nil {
		t.Fatal(err)
	}
	if antwoord.OK && !bewaard.TOTPAan {
		t.Fatal("beheer meldt tweestapsinlog succesvol aangezet, maar na herstart blijft deze uit")
	}
}

func TestReview36VreemdeHostnaamGeweigerd(t *testing.T) {
	_, _, h, tok := review36Proef(t)
	r := httptest.NewRequest(http.MethodGet, "https://aanvaller.example/api/state", nil)
	r.Host = "aanvaller.example"
	r.RemoteAddr = "192.168.1.30:5000"
	r.AddCookie(&http.Cookie{Name: afstandCookie, Value: tok})
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != http.StatusMisdirectedRequest {
		t.Fatalf("vreemde hostnaam: %d", w.Code)
	}
	for _, ok := range []string{"localhost:47450", "127.0.0.1:47450", "shack.tail1234.ts.net"} {
		r := httptest.NewRequest(http.MethodGet, "https://"+ok+"/inloggen", nil)
		r.Host = ok
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code == http.StatusMisdirectedRequest {
			t.Errorf("%s geweigerd", ok)
		}
	}
}

func TestReview36SessieVerlooptVanzelf(t *testing.T) {
	_, a, h, tok := review36Proef(t)
	a.mu.Lock()
	for _, s := range a.b.Sessies {
		s.Laatst = time.Now().Add(-afstandSessieRust - time.Hour)
	}
	a.mu.Unlock()
	if w := verzoek(h, http.MethodGet, "/api/state", "", tok, nil); w.Code != http.StatusUnauthorized {
		t.Fatalf("een maand ongebruikte sessie werkt nog: %d", w.Code)
	}
}

func TestReview36VanBuitenAlleenMetTweestaps(t *testing.T) {
	_, _, h, _ := review36Proef(t)
	f := url.Values{"wachtwoord": {"proef-wachtwoord"}}.Encode()
	r := httptest.NewRequest(http.MethodPost, "https://"+testHost+"/inloggen", strings.NewReader(f))
	r.Host = testHost
	r.RemoteAddr = "203.0.113.50:4000" // van internet
	r.Header.Set("Origin", "https://"+testHost)
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	for _, c := range w.Result().Cookies() {
		if c.Name == afstandCookie && c.Value != "" {
			t.Fatal("van buiten ingelogd zonder tweestapsinlog")
		}
	}
}

func TestReview36LokaleOpdrachtNeemtZendrechtOver(t *testing.T) {
	_, a, _, _ := review36Proef(t)
	id := a.Stand().Apparaten[0].ID
	a.zetEigenaar(id)
	a.zetEigenaar("") // zendopdracht in de shack
	a.mu.Lock()
	a.hartslag[id] = time.Now().Add(-time.Hour)
	a.mu.Unlock()
	if !a.zendenToegestaan() {
		t.Fatal("een uitzending uit de shack wordt gestopt door een weggevallen apparaat op afstand")
	}
}
