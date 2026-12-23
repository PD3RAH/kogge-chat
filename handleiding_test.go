// KOGGE Chat - chatmode voor de korte golf
// Copyright (c) 2026 Richard A. Hendriksen, PD3RAH
// Vrije software onder de MIT-licentie; zie het bestand LICENSE.

package main

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"strings"
	"testing"
)

// Elke handleiding moet volledig omgezet zijn: geen achtergebleven markdown,
// alle hoofdstukken in de inhoudsopgave en elke taal bereikbaar.
func TestHandleidingAlleTalen(t *testing.T) {
	code := regexp.MustCompile(`(?s)<code>.*?</code>`)
	tag := regexp.MustCompile(`<[^>]*>`)
	for taal := range handleidingInhoud {
		p, err := handleidingPagina(taal, "dag", false)
		if err != nil {
			t.Fatalf("%s: %v", taal, err)
		}
		tekst := tag.ReplaceAllString(code.ReplaceAllString(p, ""), "")
		for _, rest := range []string{"**", "*", "`", "](", "## ", "|", "\r"} {
			if strings.Contains(tekst, rest) {
				t.Errorf("%s: markdown %q staat nog in de pagina", taal, rest)
			}
		}
		if n := strings.Count(p, `<h2 id="h`); n != 13 || strings.Count(p, `<a href="#h`) != n {
			t.Errorf("%s: %d hoofdstukken, wil 13, elk in de inhoudsopgave", taal, n)
		}
		if !strings.Contains(p, `<html lang="`+taal+`">`) {
			t.Errorf("%s: lang ontbreekt", taal)
		}
		for ander := range handleidingInhoud {
			if ander != taal && !strings.Contains(p, `href="`+handleidingPad(ander)+`"`) {
				t.Errorf("%s: geen link naar %s", taal, ander)
			}
		}
		// docs/manual staat op GitHub en hoort dezelfde tekst te hebben
		a, _ := os.ReadFile("res/manual/MANUAL-" + taal + ".md")
		b, _ := os.ReadFile("docs/manual/MANUAL-" + taal + ".md")
		if len(a) == 0 || string(a) != string(b) {
			t.Errorf("%s: res/manual en docs/manual verschillen", taal)
		}
	}
}

func TestMarkdownNaarHTML(t *testing.T) {
	for md, wil := range map[string]string{
		"# A & B":                           "<h1>A &amp; B</h1>\n",
		"een\r\ntwee\r\n\r\ndrie":           "<p>een twee</p>\n<p>drie</p>\n",
		"**vet *en* `a*b`**":                "<p><strong>vet <em>en</em> <code>a*b</code></strong></p>\n",
		"<script>x</script>":                "<p>&lt;script&gt;x&lt;/script&gt;</p>\n",
		"[x](javascript:alert)":             "<p>x</p>\n",
		"[Deutsch](MANUAL-de.md)":           `<p><a href="/handleiding?taal=de">Deutsch</a></p>` + "\n",
		"| a | b |\n|---|---|\n| 1 | 2 |":   "<table>\n<thead><tr><th>a</th><th>b</th></tr>\n</thead>\n<tbody>\n<tr><td>1</td><td>2</td></tr>\n</tbody></table>\n",
		"1. een\n   nog\n2. twee":           "<ol>\n<li><p>een nog</p>\n</li>\n<li><p>twee</p>\n</li>\n</ol>\n",
		"- a:\n  ```\n  b  <c>\n  ```\n  d": "<ul>\n<li><p>a:</p>\n<pre><code>b  &lt;c&gt;</code></pre>\n<p>d</p>\n</li>\n</ul>\n",
	} {
		if uit, _, _ := markdownNaarHTML(md); uit != wil {
			t.Errorf("%q\n kreeg %q\n wil   %q", md, uit, wil)
		}
	}
}

func TestHandleidingTaalkeuze(t *testing.T) {
	h := handleidingHandler(func() (string, string) { return "de", "nacht" }, false)
	for vraag, lang := range map[string]string{
		"": "de", "?taal=en": "en", "?taal=NL": "nl", "?taal=../../x": "de", "?taal=%3Cscript%3E": "de",
	} {
		w := httptest.NewRecorder()
		h(w, httptest.NewRequest("GET", "/handleiding"+vraag, nil))
		if w.Code != 200 || !strings.Contains(w.Body.String(), `<html lang="`+lang+`">`) {
			t.Errorf("%q: status %d, taal %s verwacht", vraag, w.Code, lang)
		}
		if !strings.Contains(w.Body.String(), `class="handleiding nacht"`) {
			t.Errorf("%q: nachtstand niet overgenomen", vraag)
		}
		// een open handleiding mag KOGGE Chat (en de zender) niet openhouden
		if strings.Contains(w.Body.String(), "EventSource") {
			t.Errorf("%q: pagina telt mee als programmavenster", vraag)
		}
	}
	if g := handleidingTaal("xx", ""); g != "nl" {
		t.Errorf("onbekende taal geeft %s", g)
	}
}

// De losse server van de Startmenu-snelkoppeling biedt alleen de handleiding,
// niet de bediening, en laat geen vreemde pagina's toe.
func TestHandleidingLosseServer(t *testing.T) {
	url, err := startHandleidingServer(&Config{Taal: "nl", Thema: "dag"}, NewHub())
	if err != nil {
		t.Fatal(err)
	}
	for pad, code := range map[string]int{
		"/handleiding?taal=fr": 200, "/handleiding.css": 200, "/style.css": 200, "/logo.svg": 200,
		"/fonts/instrument-sans.woff2": 200,
		"/":                            404, "/api/ping": 404, "/api/cmd": 404, "/api/config": 404,
	} {
		r, err := http.Get(url + pad)
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(r.Body)
		r.Body.Close()
		if r.StatusCode != code {
			t.Errorf("%s: status %d, wil %d", pad, r.StatusCode, code)
		}
		if strings.HasPrefix(pad, "/handleiding?") && !strings.Contains(string(b), "EventSource") {
			t.Error("de losse pagina houdt de server niet open")
		}
	}
	req, _ := http.NewRequest("GET", url+"/handleiding", nil)
	req.Host = "vreemd.example"
	r, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	r.Body.Close()
	if r.StatusCode != http.StatusForbidden {
		t.Errorf("vreemde Host: status %d, wil 403", r.StatusCode)
	}
}

// De snelkoppeling in het Startmenu geeft een taal mee die het programma kent.
func TestInstallerHandleiding(t *testing.T) {
	b, err := os.ReadFile("installer.nsi")
	if err != nil {
		t.Fatal(err)
	}
	talen := regexp.MustCompile(`LangString TxtHandleidingTaal \S+ +"(\w+)"`).FindAllStringSubmatch(string(b), -1)
	if len(talen) != len(handleidingInhoud) {
		t.Errorf("%d talen in de installer, wil %d", len(talen), len(handleidingInhoud))
	}
	for _, m := range talen {
		if handleidingTaal(m[1], "") != m[1] {
			t.Errorf("taal %s kent het programma niet", m[1])
		}
	}
	if strings.Contains(string(b), "notepad") {
		t.Error("de installer opent de handleiding nog in Kladblok")
	}
}
