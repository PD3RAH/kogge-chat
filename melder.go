// KOGGE Chat - chatmode voor de korte golf
// Copyright (c) 2026 Richard A. Hendriksen, PD3RAH
// Vrije software onder de MIT-licentie; zie het bestand LICENSE.

package main

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"
)

// De handdruk met de kaartserver. Het programma haalt eerst een eenmalig
// woord op en ondertekent daarmee zijn melding. Dat houdt scanners en losse
// curl-opdrachten buiten de deur en voorkomt dat een onderschepte melding
// later opnieuw gebruikt wordt.
//
// Eerlijk is eerlijk: dit woord staat ook in de broncode en in het
// programmabestand, dus wie het echt wil weten, vindt het. Het is een slot op
// de deur, geen kluis. Draai je een eigen net, verander hem dan hier én in
// koggespot.php.
const melderProgramma = "KOGGE-Chat-spotnet-2026"

// De melder stuurt naar een KOGGE Spot-server wat er bij jou gebeurt: dat je
// zendt, en welke stations je hoort. Daar komt de wereldkaart uit.
//
// Twee dingen staan voorop. Het mag het zenden en ontvangen nooit ophouden,
// dus alles gaat via een wachtrij en een eigen draad; loopt de server niet,
// dan merkt het programma daar niets van. En zonder vinkje
// gaat er niets de deur uit; het staat standaard aan en is bij de eerste start
// en onder Instellingen > Melden uit te zetten.
type melding struct {
	Kind   string   `json:"kind"` // "tx" (ik zend) of "rx" (ik hoorde iemand)
	Call   string   `json:"call"`
	Grid   string   `json:"grid,omitempty"`
	Freq   int64    `json:"freq"` // werkelijke frequentie in Hz, dus dial plus toon
	Mode   string   `json:"mode"`
	SNR    *float64 `json:"snr,omitempty"`
	By     string   `json:"by,omitempty"`
	ByGrid string   `json:"byGrid,omitempty"`
	T      int64    `json:"t"`
	Ver    string   `json:"ver,omitempty"`
}

const (
	melderRondje = 30 * time.Second // zo vaak gaat de wachtrij de deur uit
	melderMaxRij = 200              // zoveel wachten er hoogstens; daarna de oudste weg
)

type Melder struct {
	mu      sync.Mutex
	aan     bool
	url     string
	sleutel string
	rij     []melding
	gezien  map[string]int64 // roepnaam -> tijdstip van de laatste melding erover
	aantal  int              // hoeveel er sinds de start verstuurd zijn
	fout    string           // laatste fout, voor op het scherm
	antw    string           // wat de server de laatste keer terugzei, in gewone taal
	klant   *http.Client
	stop    chan struct{}
}

func NewMelder() *Melder {
	m := &Melder{
		gezien: map[string]int64{},
		klant:  &http.Client{Timeout: 8 * time.Second},
		stop:   make(chan struct{}),
	}
	go m.lus()
	return m
}

// Zet stelt de melder in. Een lege of niet-https-achtige URL zet hem uit.
func (m *Melder) Zet(aan bool, url, sleutel string) {
	url = strings.TrimSpace(url)
	m.mu.Lock()
	defer m.mu.Unlock()
	if !strings.HasPrefix(url, "http://") && !strings.HasPrefix(url, "https://") {
		aan = false
	}
	if !aan && m.aan {
		m.rij = nil // uitgezet: wat nog klaarstond gaat niet alsnog weg
	}
	m.aan, m.url, m.sleutel = aan, url, strings.TrimSpace(sleutel)
}

// Meld zet een melding in de wachtrij.
func (m *Melder) Meld(x melding) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.aan || x.Call == "" {
		return
	}
	if x.T == 0 {
		x.T = time.Now().Unix()
	}
	x.Ver = "KOGGE Chat " + Versie
	m.rij = append(m.rij, x)
	if len(m.rij) > melderMaxRij {
		m.rij = m.rij[len(m.rij)-melderMaxRij:]
	}
}

// MeldGehoord meldt een station dat je gehoord hebt, maar niet vaker dan eens
// per vijf minuten per roepnaam: de kaart heeft aan één stip genoeg, en het
// scheelt de server een hoop werk.
func (m *Melder) MeldGehoord(call, grid string, freq int64, mode string, snr float64, at int64,
	mijnCall, mijnGrid string) {
	m.mu.Lock()
	if !m.aan {
		m.mu.Unlock()
		return
	}
	if laatst, ok := m.gezien[call]; ok && at-laatst < 300 {
		m.mu.Unlock()
		return
	}
	m.gezien[call] = at
	m.mu.Unlock()
	s := snr
	m.Meld(melding{Kind: "rx", Call: call, Grid: grid, Freq: freq, Mode: mode,
		SNR: &s, By: mijnCall, ByGrid: mijnGrid, T: at})
}

// Stand geeft terug wat de melder tot nu toe gedaan heeft.
func (m *Melder) Stand() (aan bool, aantal int, wacht int, fout string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.aan, m.aantal, len(m.rij), m.fout
}

// Stuur verstuurt wat er klaarstaat. Geeft terug hoeveel er weg zijn.
func (m *Melder) Stuur() (int, error) {
	m.mu.Lock()
	if !m.aan || len(m.rij) == 0 {
		m.mu.Unlock()
		return 0, nil
	}
	rij, url, sleutel := m.rij, m.url, m.sleutel
	m.rij = nil
	m.mu.Unlock()

	body, err := json.Marshal(rij)
	if err != nil {
		return 0, err
	}
	woord, err := m.haalWoord(url)
	if err != nil {
		m.terugInDeRij(rij, kortFout(err.Error()))
		return 0, err
	}
	req, err := http.NewRequest("POST", url, bytes.NewReader(body))
	if err != nil {
		return 0, err
	}
	req.Header.Set("Content-Type", "application/json")
	if woord != "" {
		mac := hmac.New(sha256.New, []byte(melderProgramma))
		mac.Write([]byte(woord + "\n"))
		mac.Write(body)
		req.Header.Set("X-KOGGE-Woord", woord)
		req.Header.Set("X-KOGGE-Mac", hex.EncodeToString(mac.Sum(nil)))
	}
	req.Header.Set("User-Agent", "KOGGE-Chat/"+Versie)
	if sleutel != "" {
		req.Header.Set("X-KOGGE-Sleutel", sleutel)
	}
	resp, err := m.klant.Do(req)
	if err != nil {
		m.terugInDeRij(rij, kortFout(err.Error()))
		return 0, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		// De server zegt in gewone taal wat er mis is; zet dat erbij.
		var antw struct {
			Fout string `json:"fout"`
		}
		if b, _ := io.ReadAll(io.LimitReader(resp.Body, 2048)); json.Unmarshal(b, &antw) == nil && antw.Fout != "" {
			resp.Status += " (" + antw.Fout + ")"
		}
		// Bij 429 (te snel) of een serverfout houden we ze vast; bij een
		// afgekeurd bericht niet, want dat wordt de volgende keer ook niets.
		if resp.StatusCode == 429 || resp.StatusCode >= 500 {
			m.terugInDeRij(rij, "server: "+resp.Status)
		} else {
			m.mu.Lock()
			m.fout = "server: " + resp.Status
			m.mu.Unlock()
		}
		return 0, nil
	}
	// De server zegt hoeveel hij bewaard heeft en waarom de rest afviel. Een
	// 200 met niets bewaard is géén succes: dan staat er niets op de kaart.
	var antw struct {
		Bewaard    int      `json:"bewaard"`
		Afgevallen int      `json:"afgevallen"`
		Reden      []string `json:"reden"`
	}
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	gelezen := json.Unmarshal(b, &antw) == nil
	host := resp.Request.URL.Host
	m.mu.Lock()
	defer m.mu.Unlock()
	if gelezen && antw.Bewaard == 0 && antw.Afgevallen > 0 {
		reden := "onbekende reden"
		if len(antw.Reden) > 0 {
			reden = antw.Reden[0]
		}
		m.fout = "server " + host + " nam de melding niet aan: " + reden
		m.antw = ""
		return 0, nil
	}
	m.aantal += len(rij)
	m.fout = ""
	if gelezen {
		m.antw = fmt.Sprintf("aangekomen op %s: %d bewaard", host, antw.Bewaard)
		if antw.Afgevallen > 0 {
			m.antw += fmt.Sprintf(", %d afgevallen", antw.Afgevallen)
		}
	} else {
		m.antw = "aangekomen op " + host
	}
	return len(rij), nil
}

// Antwoord: wat de server de laatste keer terugzei, voor de proefmelding.
func (m *Melder) Antwoord() string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.antw
}

// terugInDeRij zet mislukte meldingen vooraan terug, zodat ze bij het
// volgende rondje opnieuw meegaan.
func (m *Melder) terugInDeRij(rij []melding, fout string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.fout = fout
	m.rij = append(rij, m.rij...)
	if len(m.rij) > melderMaxRij {
		m.rij = m.rij[len(m.rij)-melderMaxRij:]
	}
}

// haalWoord vraagt het eenmalige woord op. Vraagt de server er niet om, dan
// komt er een lege tekst terug en gaat de melding zonder handtekening weg.
func (m *Melder) haalWoord(url string) (string, error) {
	scheiding := "?"
	if strings.Contains(url, "?") {
		scheiding = "&"
	}
	resp, err := m.klant.Get(url + scheiding + "hallo=1")
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		return "", nil // oudere server zonder handdruk: gewoon proberen
	}
	var a struct {
		Handdruk bool   `json:"handdruk"`
		Woord    string `json:"woord"`
	}
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	if json.Unmarshal(b, &a) != nil || !a.Handdruk {
		return "", nil
	}
	return a.Woord, nil
}

func (m *Melder) lus() {
	t := time.NewTicker(melderRondje)
	defer t.Stop()
	for {
		select {
		case <-t.C:
			m.Stuur()
		case <-m.stop:
			return
		}
	}
}

func (m *Melder) Halt() {
	select {
	case <-m.stop:
	default:
		close(m.stop)
	}
}

// kortFout haalt het ruisgedeelte uit een netwerkfout weg en zet de
// bekendste gevallen om in gewone taal.
func kortFout(s string) string {
	switch {
	case strings.Contains(s, "no such host"), strings.Contains(s, "lookup"):
		return "de website is niet te vinden"
	case strings.Contains(s, "timeout"), strings.Contains(s, "deadline exceeded"):
		return "de website antwoordde niet op tijd"
	case strings.Contains(s, "certificate"), strings.Contains(s, "x509"):
		return "het beveiligingscertificaat van de website klopt niet"
	case strings.Contains(s, "connection refused"):
		return "de verbinding werd niet aangenomen"
	}
	if i := strings.LastIndex(s, ": "); i > 0 && len(s)-i < 60 {
		return s[i+2:]
	}
	if len(s) > 70 {
		return s[:70]
	}
	return s
}
