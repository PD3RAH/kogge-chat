// KOGGE Chat - chatmode voor de korte golf
// Copyright (c) 2026 Richard A. Hendriksen, PD3RAH
// Vrije software onder de MIT-licentie; zie het bestand LICENSE.

package main

// Het logboek doorsturen naar de plekken waar de meeste amateurs hun
// contacten bevestigd willen zien.
//
//   eQSL.cc  neemt een ADIF-regel rechtstreeks aan over het net.
//   QRZ.com  heeft een logboek-API met een sleutel per logboek.
//   LoTW     neemt alleen ondertekende bestanden aan. Ondertekenen kan
//            alleen TQSL met jouw certificaat, dus daar roepen we TQSL
//            voor aan; iets anders zou het certificaat moeten kopiëren en
//            dat hoort niet.
//
// Mislukt er iets, dan komt dat als melding in beeld en blijft het contact
// gewoon in het eigen ADIF-logboek staan.

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"time"
)

// De adressen staan apart, zodat de tests ze naar een eigen server kunnen
// laten wijzen.
var (
	eqslURL = "https://www.eQSL.cc/qslcard/importADIF.cfm"
	qrzURL  = "https://logbook.qrz.com/api"
)

// StuurEQSL zet één contact op eQSL.cc. De inloggegevens gaan als
// ADIF-velden mee, zoals eQSL dat wil.
func StuurEQSL(call, pass, nick, adif string) error {
	if strings.TrimSpace(call) == "" || strings.TrimSpace(pass) == "" {
		return errVriendelijk("eQSL: roepnaam en wachtwoord ontbreken")
	}
	kop := adifField("EQSL_USER", strings.ToUpper(strings.TrimSpace(call))) +
		adifField("EQSL_PSWD", pass)
	if n := strings.TrimSpace(nick); n != "" {
		kop += adifField("APP_EQSL_QTH_NICKNAME", n)
	}
	gegevens := kop + adif
	adres := eqslURL + "?ADIFData=" + url.QueryEscape(gegevens)
	klant := &http.Client{Timeout: 30 * time.Second}
	resp, err := klant.Get(adres)
	if err != nil {
		return errVriendelijk("eQSL: " + kortFout(err.Error()))
	}
	defer resp.Body.Close()
	ruw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<16))
	t := strings.ToLower(stripHTML(string(ruw)))
	switch {
	case strings.Contains(t, "result: 1 out of 1"), strings.Contains(t, "1 out of 1 records added"):
		return nil
	case strings.Contains(t, "duplicate"):
		return nil // stond er al; dat is geen fout
	case strings.Contains(t, "no match on eqsl_user"):
		return errVriendelijk("eQSL: roepnaam, wachtwoord of QTH-nickname klopt niet")
	case strings.Contains(t, "error"):
		return errVriendelijk("eQSL: " + kortFout(eersteRegel(t)))
	case resp.StatusCode >= 300:
		return errVriendelijk("eQSL antwoordt " + resp.Status)
	}
	return nil
}

// StuurQRZ zet één contact in een QRZ.com-logboek. Daar hoort een sleutel
// bij die je per logboek op qrz.com ophaalt.
func StuurQRZ(key, adif string) error {
	if strings.TrimSpace(key) == "" {
		return errVriendelijk("QRZ: sleutel ontbreekt")
	}
	form := url.Values{"KEY": {strings.TrimSpace(key)}, "ACTION": {"INSERT"},
		"ADIF": {adif}, "OPTION": {"REPLACE"}}
	klant := &http.Client{Timeout: 30 * time.Second}
	resp, err := klant.PostForm(qrzURL, form)
	if err != nil {
		return errVriendelijk("QRZ: " + kortFout(err.Error()))
	}
	defer resp.Body.Close()
	ruw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<16))
	a, _ := url.ParseQuery(strings.TrimSpace(string(ruw)))
	switch strings.ToUpper(a.Get("RESULT")) {
	case "OK":
		return nil
	case "REPLACE":
		return nil // bestond al en is bijgewerkt
	case "FAIL", "AUTH":
		reden := a.Get("REASON")
		if reden == "" {
			reden = kortFout(string(ruw))
		}
		if strings.Contains(strings.ToLower(reden), "duplicate") {
			return nil
		}
		return errVriendelijk("QRZ: " + reden)
	}
	if resp.StatusCode >= 300 {
		return errVriendelijk("QRZ antwoordt " + resp.Status)
	}
	return errVriendelijk("QRZ: onbegrepen antwoord " + kortFout(string(ruw)))
}

// tqslPad zoekt TQSL op de gebruikelijke plekken als er niets is ingesteld.
func tqslPad(ingesteld string) string {
	if p := strings.TrimSpace(ingesteld); p != "" {
		return p
	}
	var kandidaten []string
	switch runtime.GOOS {
	case "windows":
		kandidaten = []string{
			`C:\Program Files (x86)\TrustedQSL\tqsl.exe`,
			`C:\Program Files\TrustedQSL\tqsl.exe`,
		}
	case "darwin":
		kandidaten = []string{"/Applications/TrustedQSL/tqsl.app/Contents/MacOS/tqsl"}
	default:
		kandidaten = []string{"/usr/bin/tqsl", "/usr/local/bin/tqsl"}
	}
	for _, k := range kandidaten {
		if st, err := os.Stat(k); err == nil && !st.IsDir() {
			return k
		}
	}
	if p, err := exec.LookPath("tqsl"); err == nil {
		return p
	}
	return ""
}

// StuurLoTW laat TQSL een ADIF-bestand ondertekenen en opsturen. Het bestand
// mag één contact bevatten of het hele logboek.
func StuurLoTW(pad, locatie, adifBestand string) error {
	prog := tqslPad(pad)
	if prog == "" {
		return errVriendelijk("LoTW: TQSL is niet gevonden; vul het pad naar tqsl.exe in")
	}
	args := []string{"-q", "-d", "-a", "compliant", "-u"}
	if l := strings.TrimSpace(locatie); l != "" {
		args = append(args, "-l", l)
	}
	args = append(args, adifBestand)
	ctx, stop := context.WithTimeout(context.Background(), 3*time.Minute)
	defer stop()
	cmd := exec.CommandContext(ctx, prog, args...)
	uit, err := cmd.CombinedOutput()
	t := strings.TrimSpace(string(uit))
	if ctx.Err() != nil {
		return errVriendelijk("LoTW: TQSL reageert niet; staat er een venster open dat op antwoord wacht?")
	}
	if err != nil {
		// TQSL geeft 1 bij "niets te doen" (alles al verstuurd) en 2 of
		// hoger bij echte fouten
		if strings.Contains(strings.ToLower(t), "no qsos") || strings.Contains(t, "already") {
			return nil
		}
		if t == "" {
			t = err.Error()
		}
		return errVriendelijk("LoTW: " + kortFout(t))
	}
	return nil
}

// adifTijdelijk schrijft een ADIF-stukje naar een los bestand, met kop, zodat
// TQSL het kan verwerken.
func adifTijdelijk(records string) (string, error) {
	f, err := os.CreateTemp("", "kogge-*.adi")
	if err != nil {
		return "", err
	}
	// een half bestand (volle schijf) niet aan TQSL aanbieden
	if err := vulADIF(f, records); err != nil {
		os.Remove(f.Name())
		return "", err
	}
	return f.Name(), nil
}

// vulADIF schrijft kop en contacten en sluit het bestand.
func vulADIF(f *os.File, records string) error {
	_, err := fmt.Fprint(f, "KOGGE Chat\n<ADIF_VER:5>3.1.4\n<PROGRAMID:10>KOGGE Chat\n<EOH>\n"+records)
	return errors.Join(err, f.Close())
}

// uploadQSO stuurt een vers contact naar alles wat aanstaat. Draait in een
// eigen goroutine; het logboek zelf is dan al weggeschreven.
func (e *Engine) uploadQSO(adif string) {
	e.mu.Lock()
	c := *e.cfg
	e.mu.Unlock()
	if c.EQSLAan {
		if err := StuurEQSL(c.EQSLCall, c.EQSLPass, c.EQSLNick, adif); err != nil {
			e.setNotice(err.Error())
		} else {
			e.setNotice("eQSL: contact verstuurd")
		}
	}
	if c.QRZAan {
		if err := StuurQRZ(c.QRZKey, adif); err != nil {
			e.setNotice(err.Error())
		} else {
			e.setNotice("QRZ: contact verstuurd")
		}
	}
	if c.LoTWAan {
		pad, err := adifTijdelijk(adif)
		if err != nil {
			e.setNotice("LoTW: " + err.Error())
			return
		}
		defer os.Remove(pad)
		if err := StuurLoTW(c.TQSLPad, c.TQSLLoc, pad); err != nil {
			e.setNotice(err.Error())
		} else {
			e.setNotice("LoTW: contact ondertekend en verstuurd")
		}
	}
}

// UploadLogboek stuurt het hele ADIF-logboek in één keer op. Voor eQSL en QRZ
// gaat dat contact voor contact; TQSL kan het bestand in zijn geheel aan.
func (e *Engine) UploadLogboek(waar string) (int, error) {
	pad := logboekPad()
	ruw, err := os.ReadFile(pad)
	if err != nil {
		return 0, errVriendelijk("het logboek is nog leeg")
	}
	e.mu.Lock()
	c := *e.cfg
	e.mu.Unlock()

	if waar == "lotw" {
		if err := StuurLoTW(c.TQSLPad, c.TQSLLoc, pad); err != nil {
			return 0, err
		}
		return -1, nil // TQSL zegt zelf hoeveel het er waren
	}
	records := splitsADIF(string(ruw))
	gedaan := 0
	for _, r := range records {
		var err error
		switch waar {
		case "eqsl":
			err = StuurEQSL(c.EQSLCall, c.EQSLPass, c.EQSLNick, r)
		case "qrz":
			err = StuurQRZ(c.QRZKey, r)
		default:
			return 0, errVriendelijk("onbekende bestemming")
		}
		if err != nil {
			return gedaan, err
		}
		gedaan++
		time.Sleep(250 * time.Millisecond) // niet als een bot roffelen
	}
	return gedaan, nil
}

// splitsADIF haalt de losse contacten uit een ADIF-bestand; de kop valt weg.
func splitsADIF(t string) []string {
	if i := strings.Index(strings.ToUpper(t), "<EOH>"); i >= 0 {
		t = t[i+5:]
	}
	var uit []string
	for {
		i := strings.Index(strings.ToUpper(t), "<EOR>")
		if i < 0 {
			break
		}
		r := strings.TrimSpace(t[:i+5])
		if r != "" {
			uit = append(uit, r)
		}
		t = t[i+5:]
	}
	return uit
}

// stripHTML maakt van een webpagina een stuk leesbare tekst, zodat we het
// antwoord van eQSL kunnen nakijken.
func stripHTML(s string) string {
	var b strings.Builder
	in := false
	for _, r := range s {
		switch {
		case r == '<':
			in = true
		case r == '>':
			in = false
			b.WriteByte(' ')
		case !in:
			b.WriteRune(r)
		}
	}
	return strings.Join(strings.Fields(b.String()), " ")
}

func eersteRegel(s string) string {
	if i := strings.IndexAny(s, "\r\n"); i >= 0 {
		return s[:i]
	}
	return s
}

// TestQRZ kijkt of de sleutel werkt, zonder iets te loggen.
func TestQRZ(key string) (string, error) {
	if strings.TrimSpace(key) == "" {
		return "", errVriendelijk("QRZ: sleutel ontbreekt")
	}
	klant := &http.Client{Timeout: 20 * time.Second}
	resp, err := klant.PostForm(qrzURL,
		url.Values{"KEY": {strings.TrimSpace(key)}, "ACTION": {"STATUS"}})
	if err != nil {
		return "", errVriendelijk("QRZ: " + kortFout(err.Error()))
	}
	defer resp.Body.Close()
	ruw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<16))
	a, _ := url.ParseQuery(strings.TrimSpace(string(ruw)))
	if strings.ToUpper(a.Get("RESULT")) == "OK" {
		naam := a.Get("CALLSIGN")
		if naam == "" {
			naam = a.Get("OWNER")
		}
		n := a.Get("COUNT")
		t := "QRZ: sleutel werkt"
		if naam != "" {
			t += " - logboek van " + naam
		}
		if n != "" {
			t += " (" + n + " contacten)"
		}
		return t, nil
	}
	reden := a.Get("REASON")
	if reden == "" {
		reden = kortFout(string(ruw))
	}
	return "", errVriendelijk("QRZ: " + reden)
}

// TestTQSL zoekt TQSL op en vraagt zijn versie op.
func TestTQSL(pad string) (string, error) {
	prog := tqslPad(pad)
	if prog == "" {
		return "", errVriendelijk("TQSL niet gevonden; vul het pad naar tqsl.exe in")
	}
	ctx, stop := context.WithTimeout(context.Background(), 20*time.Second)
	defer stop()
	uit, err := exec.CommandContext(ctx, prog, "-v").CombinedOutput()
	t := strings.TrimSpace(string(uit))
	if t == "" && err != nil {
		return "", errVriendelijk("TQSL: " + kortFout(err.Error()))
	}
	return "TQSL gevonden: " + eersteRegel(t) + " (" + prog + ")", nil
}
