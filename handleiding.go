// KOGGE Chat - chatmode voor de korte golf
// Copyright (c) 2026 Richard A. Hendriksen, PD3RAH
// Vrije software onder de MIT-licentie; zie het bestand LICENSE.

package main

import (
	"embed"
	"fmt"
	"html"
	"io/fs"
	"mime"
	"net"
	"net/http"
	"regexp"
	"strings"
)

// De handleiding als nette pagina. De tekst komt uit res/manual (dezelfde
// bestanden die de installer meelevert) en gaat mee in het programma, zodat
// de pagina altijd bij de versie hoort die draait.
//
//go:embed res/manual/MANUAL-*.md
var handleidingFS embed.FS

// handleidingInhoud: de talen waarin de handleiding er is, met het opschrift
// boven de inhoudsopgave.
var handleidingInhoud = map[string]string{
	"nl": "Inhoud", "en": "Contents", "de": "Inhalt", "fr": "Sommaire", "es": "Contenido",
}

// handleidingTaal kiest de gevraagde taal, anders de ingestelde taal van het
// programma, anders Nederlands.
func handleidingTaal(gevraagd, ingesteld string) string {
	for _, t := range []string{gevraagd, ingesteld} {
		t = strings.ToLower(strings.TrimSpace(t))
		if _, ok := handleidingInhoud[t]; ok {
			return t
		}
	}
	return "nl"
}

// handleidingPad is het adres van de pagina binnen de eigen webserver.
func handleidingPad(taal string) string { return "/handleiding?taal=" + taal }

// handleidingPagina maakt de volledige pagina. Met blijfOpen houdt de pagina
// een verbinding met de server vast, zodat die weet dat hij nog nodig is. Dat
// mag alleen als de handleiding zonder het programma draait: anders zou een
// openstaande handleiding ook KOGGE Chat zelf (en dus de zender) openhouden.
func handleidingPagina(taal, thema string, blijfOpen bool) (string, error) {
	b, err := handleidingFS.ReadFile("res/manual/MANUAL-" + taal + ".md")
	if err != nil {
		return "", err
	}
	inhoud, titel, koppen := markdownNaarHTML(string(b))
	klasse := "dag light"
	switch thema {
	case "nacht", "rood", "groen", "paars", "zwart": // ook de namen van voor 3.3
		klasse = "nacht"
	}
	var s strings.Builder
	fmt.Fprintf(&s, `<!DOCTYPE html>
<html lang="%s">
<head>
<meta charset="utf-8">
<title>%s</title>
<meta name="viewport" content="width=device-width, initial-scale=1">
<link rel="icon" href="logo.svg">
<link rel="stylesheet" href="style.css">
<link rel="stylesheet" href="handleiding.css">
</head>
<body class="handleiding %s">
<nav><b>%s</b>
`, taal, html.EscapeString(titel), klasse, handleidingInhoud[taal])
	for i, k := range koppen {
		fmt.Fprintf(&s, "<a href=\"#h%d\">%s</a>\n", i+1, k)
	}
	s.WriteString("</nav>\n<article>\n" + inhoud + "</article>\n")
	if blijfOpen {
		s.WriteString("<script>new EventSource(\"/events\");</script>\n")
	}
	s.WriteString("</body>\n</html>\n")
	return s.String(), nil
}

// handleidingHandler toont de pagina; instelling geeft de taal en het thema
// van dit moment.
func handleidingHandler(instelling func() (taal, thema string), blijfOpen bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		taal, thema := instelling()
		p, err := handleidingPagina(handleidingTaal(r.URL.Query().Get("taal"), taal), thema, blijfOpen)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-cache")
		fmt.Fprint(w, p)
	}
}

// startHandleidingServer is de kleine server voor de snelkoppeling in het
// Startmenu als KOGGE Chat zelf niet draait: alleen de handleiding, zonder
// set, audio of bediening. Hij neemt een vrije poort en niet de vaste, zodat
// KOGGE Chat intussen gewoon gestart kan worden.
func startHandleidingServer(cfg *Config, hub *Hub) (string, error) {
	_ = mime.AddExtensionType(".woff2", "font/woff2")
	sub, err := fs.Sub(uiFS, "ui")
	if err != nil {
		return "", err
	}
	bestanden := http.FileServer(http.FS(sub))
	mux := http.NewServeMux()
	for _, pad := range []string{"/style.css", "/handleiding.css", "/logo.svg", "/fonts/"} {
		mux.Handle(pad, bestanden)
	}
	mux.HandleFunc("/events", hub.serve)
	mux.HandleFunc("/handleiding", handleidingHandler(func() (string, string) { return cfg.Taal, cfg.Thema }, true))
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return "", err
	}
	poort := ln.Addr().(*net.TCPAddr).Port
	go http.Serve(ln, lokaalAlleen(poort, mux))
	return fmt.Sprintf("http://127.0.0.1:%d", poort), nil
}

// --- van markdown naar HTML -------------------------------------------------
// Alleen wat de handleidingen gebruiken: koppen, alinea's, lijsten, tabellen,
// codeblokken, vet, cursief, code en links. Alle tekst wordt eerst onschadelijk
// gemaakt; er kan dus geen HTML uit de handleiding in de pagina komen.

var (
	mdStukje = regexp.MustCompile("`([^`]+)`" + `|\*\*(.+?)\*\*|\*([^*]+)\*|\[([^\]]+)\]\(([^)\s]+)\)|(https?://[^\s)<>]+)`)
	mdLijst  = regexp.MustCompile(`^(?:(\d+)\.|[-*]) +(.*)$`)
	mdStreep = regexp.MustCompile(`^\|[-:| ]+\|$`)
	mdTaal   = regexp.MustCompile(`^MANUAL-([a-z]{2})\.md$`)
)

func mdInline(t string) string {
	var s strings.Builder
	op := 0
	for _, m := range mdStukje.FindAllStringSubmatchIndex(t, -1) {
		s.WriteString(html.EscapeString(t[op:m[0]]))
		op = m[1]
		deel := func(i int) string { return t[m[2*i]:m[2*i+1]] }
		switch {
		case m[2] >= 0:
			s.WriteString("<code>" + html.EscapeString(deel(1)) + "</code>")
		case m[4] >= 0:
			s.WriteString("<strong>" + mdInline(deel(2)) + "</strong>")
		case m[6] >= 0:
			s.WriteString("<em>" + mdInline(deel(3)) + "</em>")
		case m[8] >= 0:
			s.WriteString(mdLink(deel(5), mdInline(deel(4))))
		default:
			s.WriteString(mdLink(deel(6), html.EscapeString(deel(6))))
		}
	}
	s.WriteString(html.EscapeString(t[op:]))
	return s.String()
}

// mdLink: een link naar een andere handleiding blijft in dezelfde pagina, een
// webadres opent apart. Iets anders wordt gewone tekst.
func mdLink(doel, tekst string) string {
	if m := mdTaal.FindStringSubmatch(doel); m != nil {
		return `<a href="` + handleidingPad(m[1]) + `">` + tekst + `</a>`
	}
	if strings.HasPrefix(doel, "https://") || strings.HasPrefix(doel, "http://") {
		return `<a href="` + html.EscapeString(doel) + `" target="_blank" rel="noopener">` + tekst + `</a>`
	}
	return tekst
}

func mdCellen(regel, soort string) string {
	var s strings.Builder
	s.WriteString("<tr>")
	for _, c := range strings.Split(strings.Trim(regel, "|"), "|") {
		s.WriteString("<" + soort + ">" + mdInline(strings.TrimSpace(c)) + "</" + soort + ">")
	}
	s.WriteString("</tr>\n")
	return s.String()
}

// markdownNaarHTML geeft de HTML, de titel (platte tekst) en de hoofdstukken
// (HTML) voor de inhoudsopgave; hoofdstuk n heeft het anker "hn".
func markdownNaarHTML(md string) (uit, titel string, koppen []string) {
	// git zet op Windows regeleinden om naar CRLF
	regels := strings.Split(strings.ReplaceAll(md, "\r\n", "\n"), "\n")
	var s strings.Builder
	mdBlokken(&s, regels, &titel, &koppen)
	return s.String(), titel, koppen
}

func mdBlokken(s *strings.Builder, regels []string, titel *string, koppen *[]string) {
	begintBlok := func(r string) bool {
		return r == "" || strings.HasPrefix(r, "#") || strings.HasPrefix(r, "|") ||
			strings.HasPrefix(r, "```") || mdLijst.MatchString(r)
	}
	for i := 0; i < len(regels); {
		r := strings.TrimRight(regels[i], " ")
		switch {
		case r == "":
			i++
		case strings.HasPrefix(r, "```"):
			var code []string
			for i++; i < len(regels) && !strings.HasPrefix(regels[i], "```"); i++ {
				code = append(code, regels[i])
			}
			i++
			s.WriteString("<pre><code>" + html.EscapeString(strings.Join(code, "\n")) + "</code></pre>\n")
		case strings.HasPrefix(r, "# "):
			*titel = strings.TrimSpace(r[2:])
			s.WriteString("<h1>" + mdInline(*titel) + "</h1>\n")
			i++
		case strings.HasPrefix(r, "## "):
			k := mdInline(strings.TrimSpace(r[3:]))
			*koppen = append(*koppen, k)
			fmt.Fprintf(s, "<h2 id=\"h%d\">%s</h2>\n", len(*koppen), k)
			i++
		case strings.HasPrefix(r, "### "):
			s.WriteString("<h3>" + mdInline(strings.TrimSpace(r[4:])) + "</h3>\n")
			i++
		case strings.HasPrefix(r, "|"):
			s.WriteString("<table>\n")
			if i+1 < len(regels) && mdStreep.MatchString(strings.TrimSpace(regels[i+1])) {
				s.WriteString("<thead>" + mdCellen(r, "th") + "</thead>\n")
				i += 2
			}
			s.WriteString("<tbody>\n")
			for ; i < len(regels) && strings.HasPrefix(regels[i], "|"); i++ {
				s.WriteString(mdCellen(strings.TrimSpace(regels[i]), "td"))
			}
			s.WriteString("</tbody></table>\n")
		case mdLijst.MatchString(r):
			soort := "ul"
			if mdLijst.FindStringSubmatch(r)[1] != "" {
				soort = "ol"
			}
			s.WriteString("<" + soort + ">\n")
			for i < len(regels) {
				m := mdLijst.FindStringSubmatch(regels[i])
				if m == nil || (m[1] != "") != (soort == "ol") {
					break
				}
				// alles wat inspringt hoort bij dit punt, ook een codeblok
				inspring := len(regels[i]) - len(m[2])
				punt := []string{m[2]}
				for i++; i < len(regels) && strings.HasPrefix(regels[i], " "); i++ {
					vrij := len(regels[i]) - len(strings.TrimLeft(regels[i], " "))
					punt = append(punt, regels[i][min(vrij, inspring):])
				}
				s.WriteString("<li>")
				mdBlokken(s, punt, titel, koppen)
				s.WriteString("</li>\n")
			}
			s.WriteString("</" + soort + ">\n")
		default:
			alinea := []string{strings.TrimSpace(r)}
			for i++; i < len(regels) && !begintBlok(strings.TrimRight(regels[i], " ")); i++ {
				alinea = append(alinea, strings.TrimSpace(regels[i]))
			}
			s.WriteString("<p>" + mdInline(strings.Join(alinea, " ")) + "</p>\n")
		}
	}
}
