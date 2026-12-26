// KOGGE Chat - chatmode voor de korte golf
// Copyright (c) 2026 Richard A. Hendriksen, PD3RAH
// Vrije software onder de MIT-licentie; zie het bestand LICENSE.

package main

import (
	"context"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"kogge/modem"
	"log"
	"mime"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
)

//go:embed ui
var uiFS embed.FS

// De licentietekst gaat mee in het programma: de MIT-licentie vraagt dat
// de vermelding in elke kopie meegaat.
//
//go:embed LICENSE
var licentieTekst string

type Hub struct {
	mu      sync.Mutex
	clients map[chan []byte]*hubKlant
	last    time.Time
}

// hubKlant: één open eventstream. Op afstand hoort hij bij een sessie, zodat
// afmelden of een nieuw wachtwoord ook een al geopende stream afsluit.
type hubKlant struct {
	afstand bool
	sessie  string
	stop    chan struct{}
}

func NewHub() *Hub { return &Hub{clients: map[chan []byte]*hubKlant{}, last: time.Now()} }

// verbreekSessies sluit de eventstreams van deze sessies (nil: alle streams
// op afstand).
func (h *Hub) verbreekSessies(ids map[string]bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, k := range h.clients {
		if k.afstand && (ids == nil || ids[k.sessie]) {
			select {
			case <-k.stop:
			default:
				close(k.stop)
			}
		}
	}
}

func (h *Hub) Broadcast(ev string, data any) {
	b, err := json.Marshal(data)
	if err != nil {
		return
	}
	msg := []byte(fmt.Sprintf("event: %s\ndata: %s\n\n", ev, b))
	h.mu.Lock()
	defer h.mu.Unlock()
	for c := range h.clients {
		select {
		case c <- msg:
		default:
		}
	}
}

// Clients telt alleen de vensters op deze pc: een telefoon op afstand houdt
// het programma niet in de lucht als het venster in de shack dichtgaat.
func (h *Hub) Clients() (int, time.Time) {
	h.mu.Lock()
	defer h.mu.Unlock()
	n := 0
	for _, k := range h.clients {
		if !k.afstand {
			n++
		}
	}
	return n, h.last
}

// afstandKlanten: hoeveel apparaten op afstand er nu verbonden zijn.
func (h *Hub) afstandKlanten() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	n := 0
	for _, k := range h.clients {
		if k.afstand {
			n++
		}
	}
	return n
}

func (h *Hub) serve(w http.ResponseWriter, r *http.Request) { h.serveAls(w, r, false, "") }

func (h *Hub) serveAls(w http.ResponseWriter, r *http.Request, afstand bool, sessie string) {
	fl, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "no flush", 500)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	c := make(chan []byte, 256)
	k := &hubKlant{afstand: afstand, sessie: sessie, stop: make(chan struct{})}
	h.mu.Lock()
	h.clients[c] = k
	h.mu.Unlock()
	defer func() {
		h.mu.Lock()
		delete(h.clients, c)
		if !afstand {
			h.last = time.Now()
		}
		h.mu.Unlock()
	}()
	fmt.Fprint(w, ": hallo\n\n")
	fl.Flush()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-k.stop:
			return
		case m := <-c:
			if _, err := w.Write(m); err != nil {
				return
			}
			fl.Flush()
		}
	}
}

func writeJSON(w http.ResponseWriter, v any) {
	// een melding of foutmelding voor het scherm in de taal van de gebruiker
	if m, ok := v.(map[string]any); ok {
		for _, k := range []string{"msg", "fout", "err"} {
			if t, ok := m[k].(string); ok && t != "" {
				m[k] = vertaalMelding(huidigeTaal(), t)
			}
		}
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(v)
}

func startServer(e *Engine, hub *Hub, port int) (string, error) {
	mux := http.NewServeMux()
	// Go kent .woff2 niet uit zichzelf, en op Windows hangt het af van het
	// register. Zonder juist type kan een browser het lettertype weigeren.
	_ = mime.AddExtensionType(".woff2", "font/woff2")
	sub, _ := fs.Sub(uiFS, "ui")
	mux.Handle("/", http.FileServer(http.FS(sub)))
	mux.HandleFunc("/events", hub.serve)
	// de volledige licentie, bereikbaar vanuit de voettekst
	// de berichten van het lopende gesprek, voor een venster dat later opent
	mux.HandleFunc("/api/chatmsgs", func(w http.ResponseWriter, r *http.Request) {
		if e.chat == nil {
			writeJSON(w, map[string]any{"msgs": []any{}})
			return
		}
		writeJSON(w, map[string]any{"msgs": e.chat.Msgs()})
	})
	mux.HandleFunc("/licentie", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		io.WriteString(w, licentieTekst)
	})
	// de handleiding als pagina, in de taal van de knop in de kopbalk
	mux.HandleFunc("/handleiding", handleidingHandler(func() (string, string) {
		e.mu.Lock()
		defer e.mu.Unlock()
		return e.cfg.Taal, e.cfg.Thema
	}, false))
	// skeds: afspraken met stations, bewaard in skeds.json naast config.json
	mux.HandleFunc("/api/skeds", func(w http.ResponseWriter, r *http.Request) {
		pad := filepath.Join(appDir(), "skeds.json")
		if r.Method == http.MethodPost {
			var d struct {
				Skeds []map[string]string `json:"skeds"`
			}
			if err := json.NewDecoder(io.LimitReader(r.Body, 64<<10)).Decode(&d); err != nil {
				http.Error(w, err.Error(), 400)
				return
			}
			if len(d.Skeds) > 50 {
				d.Skeds = d.Skeds[:50]
			}
			b, err := json.MarshalIndent(d, "", "  ")
			if err == nil {
				err = schrijfVeilig(pad, b)
			}
			if err != nil {
				// niet "gelukt" melden als de afspraak niet bewaard is
				log.Printf("skeds opslaan: %v", err)
				writeJSON(w, map[string]any{"ok": false, "msg": vertaalMelding(huidigeTaal(), "De afspraken konden niet worden opgeslagen: "+err.Error())})
				return
			}
			writeJSON(w, map[string]any{"ok": true})
			return
		}
		b, err := os.ReadFile(pad)
		if err != nil {
			writeJSON(w, map[string]any{"skeds": []any{}})
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write(b)
	})
	// Nu in de lucht: stations van de stationskaart
	mux.HandleFunc("/api/actief", func(w http.ResponseWriter, r *http.Request) {
		e.mu.Lock()
		aan, meld, eigen := e.cfg.ToonActief, e.cfg.MeldURL, e.cfg.MyCall
		e.mu.Unlock()
		if !aan {
			writeJSON(w, map[string]any{"uit": true})
			return
		}
		lijst, fout := haalActief(meld, eigen)
		writeJSON(w, map[string]any{"stations": lijst, "fout": fout, "minuten": actiefMinuten})
	})
	mux.HandleFunc("/api/ping", func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("KOGGECHAT")) })
	mux.HandleFunc("/api/state", func(w http.ResponseWriter, r *http.Request) { writeJSON(w, e.State()) })
	mux.HandleFunc("/api/recent", func(w http.ResponseWriter, r *http.Request) {
		e.mu.Lock()
		defer e.mu.Unlock()
		writeJSON(w, map[string]any{"log": e.qsoLog})
	})
	// /api/thema schrijft alleen het thema weg. Bewust los van /api/config:
	// dat stopt een lopende uitzending en zet set en audio opnieuw op, en dat
	// wil je niet bij een klik op de dag/nachtknop midden in een verbinding.
	mux.HandleFunc("/api/thema", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "alleen POST", http.StatusMethodNotAllowed)
			return
		}
		var v struct {
			Thema string `json:"thema"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 1024)).Decode(&v); err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		if v.Thema != "dag" && v.Thema != "nacht" {
			http.Error(w, "onbekend thema", 400)
			return
		}
		e.mu.Lock()
		e.cfg.Thema = v.Thema
		c := *e.cfg
		e.mu.Unlock()
		if err := e.bewaar(&c); err != nil {
			writeJSON(w, map[string]any{"ok": false, "msg": vertaalMelding(huidigeTaal(), "Instellingen konden niet worden opgeslagen: "+err.Error())})
			return
		}
		writeJSON(w, map[string]bool{"ok": true})
	})
	mux.HandleFunc("/api/config", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			var c Config
			if err := json.NewDecoder(r.Body).Decode(&c); err != nil {
				http.Error(w, err.Error(), 400)
				return
			}
			c.MyCall = strings.ToUpper(strings.TrimSpace(c.MyCall))
			c.MyGrid = strings.ToUpper(strings.TrimSpace(c.MyGrid))
			if len(c.MyGrid) > 4 {
				c.MyGrid = c.MyGrid[:4] + strings.ToLower(c.MyGrid[4:])
			}
			// de bandenlijst hoort er altijd te zijn; komt die niet mee,
			// dan houden we de bestaande (en anders de standaardlijst)
			if len(c.Bands) == 0 {
				e.mu.Lock()
				c.Bands = e.cfg.Bands
				e.mu.Unlock()
				if len(c.Bands) == 0 {
					c.Bands = defaultBands()
				}
			}
			e.Halt()
			e.mu.Lock()
			// een scherm dat de taal niet meestuurt, mag de gekozen taal niet wissen
			if c.Taal == "" {
				c.Taal = e.cfg.Taal
			}
			*e.cfg = c
			e.mu.Unlock()
			// geen e.bewaar: het scherm toont de fout zelf, anders staat hij er twee keer
			err := saveConfig(&c)
			e.applyConfig()
			if err != nil {
				writeJSON(w, map[string]any{"ok": false, "msg": vertaalMelding(huidigeTaal(), "Instellingen konden niet worden opgeslagen: "+err.Error())})
				return
			}
			writeJSON(w, map[string]bool{"ok": true})
			return
		}
		e.mu.Lock()
		c := *e.cfg
		e.mu.Unlock()
		writeJSON(w, c)
	})
	mux.HandleFunc("/api/devices", func(w http.ResponseWriter, r *http.Request) {
		ins, outs := ListAudio()
		writeJSON(w, map[string]any{"ins": ins, "outs": outs, "ports": ListPorts(), "rigs": rigPresets,
			"logPath": filepath.Join(docDir(), "kogge_log.adi")})
	})
	mux.HandleFunc("/api/testcat", func(w http.ResponseWriter, r *http.Request) {
		var c Config
		json.NewDecoder(r.Body).Decode(&c)
		rc := &RigCtl{}
		// meldingen in de taal van het scherm (letterlijk, op vorm, of als foutmelding)
		vt := func(nl string) string {
			if t := vertaalMelding(huidigeTaal(), nl); t != nl {
				return t
			}
			return vertaalFout(huidigeTaal(), nl, 0)
		}
		// De test opent de poort opnieuw, dus de lopende verbinding gaat
		// dicht; eerst de zender los (bij CAT-PTT kan dat alleen over die poort).
		if ok, msg := e.maakPoortVrij(); !ok {
			writeJSON(w, map[string]any{"ok": false, "msg": msg})
			return
		}
		defer e.applyConfig()
		if err := rc.Open(c); err != nil {
			writeJSON(w, map[string]any{"ok": false, "msg": vt(err.Error())})
			return
		}
		defer rc.Close()
		if !rc.HasCAT() {
			writeJSON(w, map[string]any{"ok": true, "msg": vt("Geen CAT gekozen; poort voor PTT is wel geopend.")})
			return
		}
		rc.Poll()
		if !rc.OK {
			writeJSON(w, map[string]any{"ok": false, "msg": vt(rc.Status)})
			return
		}
		writeJSON(w, map[string]any{"ok": true, "msg": vt(fmt.Sprintf("Verbonden! Dialfrequentie %.3f kHz", float64(rc.FreqHz)/1e3))})
	})
	// ---- postbus -----------------------------------------------------------
	mux.HandleFunc("/api/postbus", func(w http.ResponseWriter, r *http.Request) {
		if e.post == nil {
			writeJSON(w, map[string]any{"ok": false, "msg": "postbus is niet beschikbaar"})
			return
		}
		if r.Method == "GET" {
			n, laatste := e.post.Wachtend()
			writeJSON(w, map[string]any{"ok": true, "items": e.post.Lijst(),
				"wacht": n, "laatste": laatste})
			return
		}
		var req struct {
			Actie string `json:"actie"` // zet | weg
			Aan   string `json:"aan"`
			Tekst string `json:"tekst"`
			ID    int    `json:"id"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 1<<16)).Decode(&req); err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		switch req.Actie {
		case "weg":
			if err := e.post.Weg(req.ID); err != nil {
				writeJSON(w, map[string]any{"ok": false, "msg": tr(huidigeTaal(), err.Error()), "items": e.post.Lijst()})
				return
			}
			writeJSON(w, map[string]any{"ok": true, "items": e.post.Lijst()})
		default:
			if _, err := e.post.Zet(req.Aan, req.Tekst); err != nil {
				writeJSON(w, map[string]any{"ok": false, "msg": err.Error()})
				return
			}
			writeJSON(w, map[string]any{"ok": true, "items": e.post.Lijst()})
		}
	})

	// ---- proefuitzending ---------------------------------------------------
	// Een regel tekst zonder tegenstation, om met een online ontvanger ver weg
	// te horen of je doorkomt. Met kijken=true rekent hij alleen uit wat het
	// kost en zendt hij niets.
	mux.HandleFunc("/api/proef", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Tekst   string `json:"tekst"`
			Niveau  int    `json:"niveau"`
			Herhaal int    `json:"herhaal"`
			ID      bool   `json:"id"`
			Kijken  bool   `json:"kijken"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 1<<16)).Decode(&req); err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		if e.chat == nil {
			writeJSON(w, map[string]any{"ok": false, "msg": "chatmodus staat niet aan"})
			return
		}
		req.Tekst = kortGenoeg(strings.TrimSpace(req.Tekst), 120) // tekens, geen bytes
		if req.Herhaal < 1 {
			req.Herhaal = 1
		}
		if req.Herhaal > modem.MaxProefHerhaal {
			req.Herhaal = modem.MaxProefHerhaal
		}
		if req.Niveau < 0 || req.Niveau >= modem.ChatNumLevels() {
			req.Niveau = 0
		}
		if req.Kijken {
			if req.Tekst == "" {
				writeJSON(w, map[string]any{"ok": false, "msg": "nog geen tekst"})
				return
			}
			bytes, blokken, bursts, sec := e.chat.ProefMaat(req.Tekst, req.Herhaal, req.Niveau, req.ID)
			writeJSON(w, map[string]any{"ok": true, "bytes": bytes, "blokken": blokken,
				"bursts": bursts, "seconden": sec})
			return
		}
		if req.Tekst == "" {
			writeJSON(w, map[string]any{"ok": false, "msg": "nog geen tekst"})
			return
		}
		if err := e.chat.Proefuitzending(req.Tekst, req.Herhaal, req.Niveau, req.ID); err != nil {
			writeJSON(w, map[string]any{"ok": false, "msg": err.Error()})
			return
		}
		writeJSON(w, map[string]any{"ok": true})
	})

	// ---- logboek doorsturen -----------------------------------------------
	mux.HandleFunc("/api/log", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Actie string `json:"actie"` // upload | test | gtproef
			Waar  string `json:"waar"`  // eqsl | qrz | lotw
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		e.mu.Lock()
		c := *e.cfg
		e.mu.Unlock()
		switch req.Actie {
		case "test":
			var msg string
			var err error
			switch req.Waar {
			case "qrz":
				msg, err = TestQRZ(c.QRZKey)
			case "lotw":
				msg, err = TestTQSL(c.TQSLPad)
			case "eqsl":
				if strings.TrimSpace(c.EQSLCall) == "" || strings.TrimSpace(c.EQSLPass) == "" {
					err = errVriendelijk("eQSL: roepnaam en wachtwoord ontbreken")
				} else {
					msg = "eQSL: gegevens ingevuld; of ze kloppen blijkt bij het eerste contact"
				}
			default:
				err = errVriendelijk("onbekende bestemming")
			}
			if err != nil {
				writeJSON(w, map[string]any{"ok": false, "msg": err.Error()})
				return
			}
			writeJSON(w, map[string]any{"ok": true, "msg": msg})
		case "gtproef":
			if e.gt == nil || !e.gt.Aan() {
				writeJSON(w, map[string]any{"ok": false,
					"msg": "GridTracker staat uit of de verbinding lukt niet: " + e.gt.Fout()})
				return
			}
			e.gt.StuurHartbit()
			e.meldStatusGT()
			e.gt.StuurDecode(time.Now(), -12, 0.1, int(c.ChatFreq),
				"CQ "+strings.ToUpper(c.MyCall)+" "+strings.ToUpper(kort4(c.MyGrid)))
			if f := e.gt.Fout(); f != "" {
				writeJSON(w, map[string]any{"ok": false, "msg": "versturen mislukt: " + f})
				return
			}
			writeJSON(w, map[string]any{"ok": true,
				"msg": "proefbericht verstuurd naar " + c.GTHost + ":" + itoa(c.GTPoort)})
		default: // upload
			n, err := e.UploadLogboek(req.Waar)
			if err != nil {
				writeJSON(w, map[string]any{"ok": false, "msg": err.Error(), "aantal": n})
				return
			}
			if n < 0 {
				writeJSON(w, map[string]any{"ok": true, "msg": "TQSL heeft het logboek verwerkt"})
				return
			}
			writeJSON(w, map[string]any{"ok": true, "msg": itoa(n) + " contacten verstuurd"})
		}
	})

	// ---- op- en aanmerkingen -----------------------------------------------
	mux.HandleFunc("/api/systeeminfo", func(w http.ResponseWriter, r *http.Request) {
		e.mu.Lock()
		rig := e.cfg.RigModel
		e.mu.Unlock()
		writeJSON(w, map[string]any{"os": besturingssysteem(), "computer": computerInfo(), "transceiver": rig})
	})
	mux.HandleFunc("/api/enquete", func(w http.ResponseWriter, r *http.Request) {
		var req Enquete
		if err := json.NewDecoder(io.LimitReader(r.Body, maxBijlage+1<<16)).Decode(&req); err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		e.mu.Lock()
		url := enqueteURL(e.cfg.MeldURL)
		if req.Call == "" {
			req.Call = e.cfg.MyCall
		}
		e.mu.Unlock()
		if req.Systeem == "-" {
			req.Systeem = "-"
		} else {
			req.Systeem = besturingssysteem() + ", " + runtime.GOARCH
		}
		if err := StuurEnquete(url, req); err != nil {
			writeJSON(w, map[string]any{"ok": false, "msg": err.Error(), "url": url})
			return
		}
		writeJSON(w, map[string]any{"ok": true})
	})

	// ---- COM-poort: kijken of hij vrij is, en zo nodig vrijmaken ----------
	// Windows geeft een seriële poort maar aan één programma tegelijk. Wie
	// hem vasthoudt is niet rechtstreeks op te vragen; wel is te zien welke
	// bekende CAT-programma's draaien, en die kan het programma afsluiten.
	mux.HandleFunc("/api/poort", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Actie string `json:"actie"` // test | programmas | sluit | los | pak
			Poort string `json:"poort"`
			Baud  int    `json:"baud"`
			PID   int    `json:"pid"`
			Force bool   `json:"force"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		switch req.Actie {
		case "programmas":
			writeJSON(w, map[string]any{"ok": true, "kan": procsMogelijk(), "progs": Processen()})
		case "sluit":
			if err := SluitProces(req.PID, req.Force); err != nil {
				writeJSON(w, map[string]any{"ok": false, "msg": err.Error()})
				return
			}
			writeJSON(w, map[string]any{"ok": true})
		case "los":
			if ok, msg := e.laatPoortLos(); !ok {
				writeJSON(w, map[string]any{"ok": false, "msg": msg})
				return
			}
			writeJSON(w, map[string]any{"ok": true})
		case "pak":
			// opnieuw openen sluit eerst de huidige poort: zender eerst los
			if ok, msg := e.maakPoortVrij(); !ok {
				writeJSON(w, map[string]any{"ok": false, "msg": msg})
				return
			}
			e.mu.Lock()
			c := *e.cfg
			e.mu.Unlock()
			if err := e.rig.Open(c); err != nil {
				writeJSON(w, map[string]any{"ok": false, "msg": vertaalMelding(huidigeTaal(), err.Error()), "soort": poortFout(err)})
				return
			}
			writeJSON(w, map[string]any{"ok": true})
		default: // test
			e.mu.Lock()
			eigen := e.cfg.Port
			baud := e.cfg.Baud
			e.mu.Unlock()
			if req.Poort == "" {
				req.Poort = eigen
			}
			if req.Baud > 0 {
				baud = req.Baud
			}
			if req.Poort == "" {
				writeJSON(w, map[string]any{"ok": false, "soort": "geen", "msg": "geen poort gekozen"})
				return
			}
			if req.Poort == eigen && e.rig.HasCAT() {
				writeJSON(w, map[string]any{"ok": true, "soort": "zelf",
					"msg": req.Poort + " is in gebruik door KOGGE Chat zelf"})
				return
			}
			p, err := OpenSerial(req.Poort, baud, 1)
			if err != nil {
				writeJSON(w, map[string]any{"ok": false, "soort": poortFout(err), "msg": err.Error(),
					"progs": Processen(), "kan": procsMogelijk()})
				return
			}
			p.Close()
			writeJSON(w, map[string]any{"ok": true, "soort": "vrij", "msg": req.Poort + " is vrij"})
		}
	})
	mux.HandleFunc("/api/chatstatus", func(w http.ResponseWriter, r *http.Request) {
		if e.chat == nil {
			writeJSON(w, map[string]any{"state": "uit"})
			return
		}
		writeJSON(w, e.chat.Status())
	})
	mux.HandleFunc("/api/cmd", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Cmd  string          `json:"cmd"`
			F    float64         `json:"f"`
			On   bool            `json:"on"`
			N    int             `json:"n"`
			Hz   int64           `json:"hz"`
			Text string          `json:"text"`
			Ev   json.RawMessage `json:"ev"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		// een zendopdracht op het eigen scherm: de shack neemt de bediening over
		if e.afstand != nil && !isAfstand(r) && afstandZendOpdrachten[req.Cmd] {
			e.afstand.zetEigenaar("")
		}
		res := handleCmd(e, req.Cmd, req.F, req.On, req.N, req.Hz, req.Text, req.Ev)
		// meldingen in de taal van het scherm
		msg := vertaalMelding(huidigeTaal(), res)
		if msg == res && res != "" {
			msg = vertaalFout(huidigeTaal(), res, 0)
		}
		writeJSON(w, map[string]any{"ok": res == "", "msg": msg})
		hub.Broadcast("state", e.State())
	})
	// bediening op afstand: een tweede, beveiligde ingang op hetzelfde scherm
	if e.afstand == nil {
		e.afstand = nieuwAfstand(e, hub, mux)
	} else {
		e.afstand.mu.Lock()
		e.afstand.mux = mux
		e.afstand.mu.Unlock()
	}
	mux.HandleFunc("/api/afstand", e.afstand.beheer)
	mux.HandleFunc("/api/wie", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, map[string]any{"afstand": isAfstand(r)})
	})
	ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port))
	if err != nil {
		return "", err
	}
	e.afstand.Start()
	echtePoort := ln.Addr().(*net.TCPAddr).Port
	go http.Serve(ln, lokaalAlleen(echtePoort, mux))
	return fmt.Sprintf("http://127.0.0.1:%d/", echtePoort), nil
}

func handleCmd(e *Engine, cmd string, f float64, on bool, n int, hz int64, text string, evRaw json.RawMessage) string {
	save := func() {
		e.mu.Lock()
		c := *e.cfg
		e.mu.Unlock()
		e.bewaar(&c)
	}
	switch cmd {
	case "halt":
		e.Halt()
	case "tune":
		e.Tune(on)
	case "alcInstellen":
		e.StelALCIn()
	case "autoALC":
		e.mu.Lock()
		e.cfg.AutoALC = on
		cfg := *e.cfg
		e.mu.Unlock()
		e.bewaar(&cfg)
	case "rfPwr":
		// het vermogen van de set, in procenten van het maximum
		if err := e.rig.ZetVermogen(clampF(f, 0, 100)); err != nil {
			// niet kortFout: die is voor websites en knipt de tekst zo af dat
			// hij niet meer vertaald wordt
			return "Vermogen instellen mislukt: " + err.Error()
		}
	case "txLevel":
		e.mu.Lock()
		e.cfg.TxLevel = clampF(f, 0, 1)
		e.mu.Unlock()
		save()
	case "dial":
		// afstemmen met de knop of het kHz-vak: de dialfrequentie van de
		// huidige band verschuift mee en wordt bewaard.
		// Niet onder vermogen: dan schakelen relais en tuner terwijl de
		// eindtrap aanstaat.
		if e.zendBezig() {
			return errNietTijdensZenden
		}
		// ruim genoeg voor 23 cm, want de IC-9700 komt tot 1300 MHz
		if hz < 1_000_000 || hz > 1_400_000_000 {
			return "frequentie buiten bereik"
		}
		e.mu.Lock()
		for i := range e.cfg.Bands {
			if e.cfg.Bands[i].Name == e.cfg.Band {
				e.cfg.Bands[i].DialHz = hz
			}
		}
		demoD := e.cfg.DemoMode
		e.mu.Unlock()
		save()
		if !demoD {
			go func() {
				defer e.vangPanic("afstemmen")
				e.zetFreq(hz)
			}()
		} else {
			e.rig.mu.Lock()
			e.rig.FreqHz = hz
			e.rig.mu.Unlock()
		}
	case "chatLogNow":
		if e.chat != nil {
			e.chat.LogNow()
		}
	case "demo":
		// Alleen de demo aan of uit. Eerder stuurde het scherm hiervoor alle
		// instellingen terug, uit een kopie die verouderd kon zijn; zo ging
		// onder meer het vinkje voor het melden vanzelf uit (26-12-2026).
		e.Halt()
		e.mu.Lock()
		e.cfg.DemoMode = on
		c := *e.cfg
		e.mu.Unlock()
		e.bewaar(&c)
		e.applyConfig()
	case "taal":
		switch text {
		case "nl", "en", "de":
		default:
			return "onbekende taal"
		}
		e.mu.Lock()
		e.cfg.Taal = text
		c := *e.cfg
		e.mu.Unlock()
		e.zetTaalKopie(text)
		// het demostation antwoordt in de taal van de bediening, ook na een
		// wissel via de knop bovenin (die past de config niet opnieuw toe)
		e.mu.Lock()
		sim := e.sim
		e.mu.Unlock()
		if sim != nil {
			sim.SetTaal(text)
		}
		e.bewaar(&c)
	case "band":
		if e.zendBezig() {
			return errNietTijdensZenden
		}
		e.ZetBand(text)
		save()
	case "mode":
		e.Halt()
		name := modem.ChatProfileByName(text).Name
		e.mu.Lock()
		e.cfg.Mode = name
		e.mu.Unlock()
		save()
		e.applyConfig()
	case "meldTest":
		// Eén proefmelding, meteen versturen: zo weet je of het adres klopt
		// en of de server je aanneemt, zonder op het rondje te wachten.
		e.mu.Lock()
		call, grid, dial, hz := e.cfg.MyCall, e.cfg.MyGrid, e.cfg.dialHz(), e.cfg.ChatFreq
		mode := e.cfg.Mode
		e.mu.Unlock()
		if call == "" {
			return "vul eerst je roepnaam in"
		}
		e.melder.Meld(melding{Kind: "tx", Call: call, Grid: grid,
			Freq: dial + int64(hz), Mode: mode})
		n, err := e.melder.Stuur()
		if err != nil {
			return "melden mislukt: " + kortFout(err.Error())
		}
		if _, _, _, f := e.melder.Stand(); f != "" {
			return "melden mislukt: " + f
		}
		if n == 0 {
			return "er ging niets weg; staat het adres goed?"
		}
		return "OK:Gelukt, " + e.melder.Antwoord() + "."

	case "updateNu":
		// Meteen kijken, zonder op het dagelijkse rondje te wachten.
		nieuwer, err := e.upd.Kijk(context.Background())
		if err != nil {
			return "kijken lukte niet: " + kortFout(err.Error())
		}
		if !nieuwer {
			return "je hebt de nieuwste versie"
		}
		return ""

	case "nieuwsGezien":
		if e.upd != nil {
			e.upd.NieuwsGezien()
		}
	case "updateWeg":
		e.upd.Wegklikken()
		return ""

	case "bijwerken":
		// Ophalen gebeurt op de achtergrond; het venster volgt de voortgang
		// via de stand. Is het bestand goed, dan start de installer en sluit
		// het programma af, zodat de installer het kan vervangen.
		go func() {
			defer e.vangPanic("bijwerken")
			pad, err := e.upd.Bijwerken(context.Background())
			if err != nil {
				return
			}
			if err := startInstaller(pad); err != nil {
				e.upd.zetBijFout(err)
				return
			}
			e.setNotice("De installer is gestart; KOGGE Chat sluit nu af.")
			time.Sleep(2500 * time.Millisecond)
			e.Afsluiten()
			os.Exit(0)
		}()
		return ""

	case "chatConnect":
		if e.chat == nil {
			return "chatmodus staat niet aan"
		}
		p := strings.Fields(strings.ToUpper(text))
		if len(p) == 0 {
			return "geen roepnaam"
		}
		g := ""
		if len(p) > 1 {
			g = p[1]
		}
		e.chat.Connect(p[0], g)
	case "chatDisconnect":
		if e.chat != nil {
			e.chat.Disconnect()
		}
	case "chatGehoordWis":
		if e.chat != nil {
			e.chat.WisGehoord()
		}
	case "chatCQ":
		if e.chat == nil {
			return errNoChat.Error()
		}
		if err := e.chat.Beacon(); err != nil {
			return err.Error()
		}
		// laat zien wat er werkelijk de lucht in gaat (vraag van DK5CR)
		e.mu.Lock()
		call, grid := e.cfg.MyCall, e.cfg.MyGrid
		e.mu.Unlock()
		return "OK:CQ " + locatorNetjes(modem.IDTekst(call, grid))
	case "chatSend":
		if e.chat == nil {
			return "chatmodus staat niet aan"
		}
		if err := e.chat.SendText(strings.TrimSpace(text)); err != nil {
			return err.Error()
		}
	case "chatFreq":
		max := 2400.0
		if e.chat != nil {
			e.chat.mu.Lock()
			max = chatFreqMax(e.chat.prof)
			e.chat.mu.Unlock()
		}
		e.mu.Lock()
		e.cfg.ChatFreq = clampF(f, chatFreqMin, max)
		e.mu.Unlock()
		save()
	}
	return ""
}

func clampF(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// poortFout vertaalt een openfout naar een soort, zodat het scherm het juiste
// advies kan geven: bezet (een ander programma heeft hem), weg (de poort
// bestaat niet - staat de set wel aan?) of gewoon fout.
func poortFout(err error) string {
	t := strings.ToLower(err.Error())
	switch {
	case strings.Contains(t, "denied") || strings.Contains(t, "geweigerd") ||
		strings.Contains(t, "in gebruik") || strings.Contains(t, "busy") ||
		strings.Contains(t, "access is denied"):
		return "bezet"
	case strings.Contains(t, "cannot find") || strings.Contains(t, "not exist") ||
		strings.Contains(t, "no such file") || strings.Contains(t, "niet vinden"):
		return "weg"
	}
	return "fout"
}

func nietsOf(s, anders string) string {
	if strings.TrimSpace(s) == "" {
		return anders
	}
	return s
}

// errVriendelijk maakt een fout met een tekst die zo op het scherm kan.
func errVriendelijk(t string) error { return errors.New(t) }

// kort4 houdt de eerste vier tekens van een locator over.
func kort4(s string) string {
	if len(s) > 4 {
		return s[:4]
	}
	return s
}

// zendtijd rekent uit hoeveel bursts een aantal datablokken kost en hoe lang
// die bij elkaar duren, stilte tussen de bursts meegerekend. Zelfde rekenwerk
// als de zender zelf doet, zodat het scherm niet hoeft te gokken.
func zendtijd(prof modem.ChatProfile, blokken int) (int, float64) {
	cfg := modem.DefaultChatConfig()
	cfg.Profile = prof
	cfg.Tune()
	if blokken <= 0 {
		return 0, 0
	}
	bursts, sec := 0, 0.0
	over := blokken
	for over > 0 {
		n := cfg.MaxBurst
		if over < n {
			n = over
		}
		sec += prof.ChatBurstSeconds(n) + cfg.TurnGap
		over -= n
		bursts++
	}
	return bursts, sec
}

// errNietTijdensZenden: band of frequentie wisselen terwijl er gezonden wordt
// laat relais en tuner onder vermogen schakelen; dat kan de eindtrap kosten.
const errNietTijdensZenden = "Niet tijdens het zenden. Wacht tot de uitzending klaar is, of druk op Stop TX."

// locatorNetjes schrijft een Maidenhead-locator in de gangbare vorm: velden
// en vierkanten in hoofdletters, subvierkanten in kleine letters (JO22ns).
// Werkt op de laatste woord van een tekst als "PD3RAH JO22NS".
func locatorNetjes(t string) string {
	i := strings.LastIndex(t, " ")
	if i < 0 || len(t)-i-1 < 6 {
		return t
	}
	loc := t[i+1:]
	return t[:i+1] + strings.ToUpper(loc[:4]) + strings.ToLower(loc[4:])
}
