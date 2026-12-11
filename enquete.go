// KOGGE Chat - chatmode voor de korte golf
// Copyright (c) 2026 Richard A. Hendriksen, PD3RAH
// Vrije software onder de MIT-licentie; zie het bestand LICENSE.

package main

// Op- en aanmerkingen versturen. Het gaat met dezelfde handdruk als het
// meldpunt naar enquete.php op de eigen server. Lukt dat niet, dan zegt het
// programma dat eerlijk; de tekst blijft in het scherm staan zodat je hem
// kunt kopiëren en mailen.

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"runtime"
	"strings"
	"time"
)

type Enquete struct {
	Soort   string `json:"soort"`
	Tekst   string `json:"tekst"`
	Call    string `json:"call"`
	Email   string `json:"email"`
	Versie  string `json:"versie"`
	Systeem string `json:"systeem"`
	Prog    string `json:"programma"`
	// apparatuur en foutmelding, allemaal vrij in te vullen
	Transceiver string `json:"transceiver,omitempty"`
	Computer    string `json:"computer,omitempty"`
	OS          string `json:"os,omitempty"`
	Foutcode    string `json:"foutcode,omitempty"`
	// schermafdruk als data-URL (image/png of image/jpeg), hooguit maxBijlage
	Bijlage string `json:"bijlage,omitempty"`
}

// maxBijlage is de grootte van een schermafdruk als data-URL. De interface
// verkleint de afbeelding vooraf, dus dit wordt zelden gehaald.
const maxBijlage = 3 << 20

func kortTot(s string, n int) string {
	s = strings.TrimSpace(s)
	if len([]rune(s)) > n {
		return string([]rune(s)[:n])
	}
	return s
}

// enqueteURL leidt het adres af van dat van het meldpunt: spot.php wordt
// enquete.php. Zo hoeft er niets extra's ingesteld te worden.
func enqueteURL(meldURL string) string {
	u := strings.TrimSpace(meldURL)
	if u == "" {
		u = "https://koggemode.org/spot/spot.php"
	}
	if i := strings.Index(u, "?"); i >= 0 {
		u = u[:i]
	}
	if i := strings.LastIndex(u, "/"); i >= 0 {
		return u[:i+1] + "enquete.php"
	}
	return "enquete.php"
}

// StuurEnquete zet een bericht op de server. Geeft een korte uitleg terug als
// het niet lukt.
func StuurEnquete(url string, e Enquete) error {
	e.Tekst = strings.TrimSpace(e.Tekst)
	if e.Tekst == "" {
		return errVriendelijk("er staat nog niets in het bericht")
	}
	if len(e.Tekst) > 4000 {
		e.Tekst = e.Tekst[:4000]
	}
	e.Transceiver = kortTot(e.Transceiver, 80)
	e.Computer = kortTot(e.Computer, 120)
	e.OS = kortTot(e.OS, 80)
	e.Foutcode = kortTot(e.Foutcode, 300)
	if e.Bijlage != "" {
		if len(e.Bijlage) > maxBijlage {
			return errVriendelijk("de schermafdruk is te groot")
		}
		if !strings.HasPrefix(e.Bijlage, "data:image/png;base64,") && !strings.HasPrefix(e.Bijlage, "data:image/jpeg;base64,") {
			return errVriendelijk("de schermafdruk moet een PNG of JPEG zijn")
		}
	}
	e.Versie = Versie
	e.Prog = "KOGGE Chat"
	if e.Systeem == "" {
		e.Systeem = fmt.Sprintf("%s/%s, Go %s", runtime.GOOS, runtime.GOARCH, runtime.Version())
	}
	body, err := json.Marshal(e)
	if err != nil {
		return err
	}
	klant := &http.Client{Timeout: 60 * time.Second}

	// eerst het eenmalige woord halen, net als bij het meldpunt
	woord := ""
	scheiding := "?"
	if strings.Contains(url, "?") {
		scheiding = "&"
	}
	if resp, err := klant.Get(url + scheiding + "hallo=1"); err == nil {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		resp.Body.Close()
		var a struct {
			Handdruk bool   `json:"handdruk"`
			Woord    string `json:"woord"`
		}
		if json.Unmarshal(b, &a) == nil && a.Handdruk {
			woord = a.Woord
		}
	} else {
		return errVriendelijk("de server is niet bereikbaar: " + kortFout(err.Error()))
	}

	req, err := http.NewRequest("POST", url, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "KOGGE-Chat/"+Versie)
	if woord != "" {
		mac := hmac.New(sha256.New, []byte(melderProgramma))
		mac.Write([]byte(woord + "\n"))
		mac.Write(body)
		req.Header.Set("X-KOGGE-Woord", woord)
		req.Header.Set("X-KOGGE-Mac", hex.EncodeToString(mac.Sum(nil)))
	}
	resp, err := klant.Do(req)
	if err != nil {
		return errVriendelijk("versturen mislukt: " + kortFout(err.Error()))
	}
	defer resp.Body.Close()
	ruw, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	if resp.StatusCode >= 300 {
		var a struct {
			Fout string `json:"fout"`
		}
		json.Unmarshal(ruw, &a)
		if a.Fout != "" {
			return errVriendelijk("de server weigert het: " + a.Fout)
		}
		return errVriendelijk("de server antwoordt " + resp.Status)
	}
	return nil
}
