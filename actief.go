package main

// Nu in de lucht: welke KOGGE-stations de stationskaart op koggemode.org de
// afgelopen tijd heeft gezien. Zolang er nog weinig gebruikers zijn, is dat
// de snelste manier om iemand te vinden. Het programma haalt dezelfde lijst
// op die de kaart toont (spots.php); er gaat niets van de gebruiker mee,
// alleen een gewone GET zoals bij de updatecontrole.

import (
	"encoding/json"
	"io"
	"log"
	"math"
	"net/http"
	"sort"
	"strings"
	"sync"
	"time"
)

// ActiefStation is één station uit de lijst "nu in de lucht".
type ActiefStation struct {
	Call    string `json:"call"`
	Grid    string `json:"grid"`
	Band    string `json:"band"`
	Mode    string `json:"mode"`
	Freq    int64  `json:"freq"` // Hz, de zendfrequentie (dial + toon)
	Geleden int64  `json:"geleden"`
	Snr     *int   `json:"snr,omitempty"`
}

type actiefCache struct {
	mu    sync.Mutex
	tijd  time.Time
	lijst []ActiefStation
	fout  string
}

var actief actiefCache

// actiefMinuten: hoe ver terug een station nog als "in de lucht" telt.
const actiefMinuten = 30

// spotsAdres maakt van het meldadres (…/spot/spot.php) het adres van de
// kaartgegevens (…/spot/spots.php).
func spotsAdres(meld string) string {
	if meld == "" {
		meld = standaardMeldURL
	}
	if i := strings.LastIndex(meld, "/"); i >= 0 {
		return meld[:i+1] + "spots.php"
	}
	return meld
}

// haalActief geeft de stations van de afgelopen actiefMinuten. De lijst wordt
// hooguit eens per minuut opgehaald, hoe vaak het venster ook vraagt.
func haalActief(meldURL, eigen string) ([]ActiefStation, string) {
	actief.mu.Lock()
	defer actief.mu.Unlock()
	if time.Since(actief.tijd) < time.Minute && (actief.lijst != nil || actief.fout != "") {
		return filterEigen(actief.lijst, eigen), actief.fout
	}
	actief.tijd = time.Now()
	req, err := http.NewRequest("GET", spotsAdres(meldURL)+"?min=60", nil)
	if err != nil {
		actief.fout = err.Error()
		return nil, actief.fout
	}
	req.Header.Set("User-Agent", "KOGGE Chat/"+Versie)
	resp, err := (&http.Client{Timeout: 8 * time.Second}).Do(req)
	if err != nil {
		log.Printf("stationskaart: %v", err)
		actief.lijst, actief.fout = nil, "kaart niet bereikbaar"
		return nil, actief.fout
	}
	defer resp.Body.Close()
	var d struct {
		Stations []struct {
			Call     string   `json:"call"`
			Grid     string   `json:"grid"`
			Band     string   `json:"band"`
			Mode     string   `json:"mode"`
			Freq     int64    `json:"freq"`
			Geleden  int64    `json:"geleden"`
			Zond     bool     `json:"zond"`
			Gehoord  int      `json:"gehoord"`
			BesteSnr *float64 `json:"besteSnr"` // luisterposten (Monitor) melden met een decimaal
		} `json:"stations"`
	}
	if resp.StatusCode != 200 {
		log.Printf("stationskaart: %s", resp.Status)
		actief.lijst, actief.fout = nil, "kaart gaf geen bruikbaar antwoord"
		return nil, actief.fout
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&d); err != nil { // hoogstens 1 MB
		log.Printf("stationskaart: antwoord niet te lezen: %v", err)
		actief.lijst, actief.fout = nil, "kaart gaf geen bruikbaar antwoord"
		return nil, actief.fout
	}
	var uit []ActiefStation
	for _, s := range d.Stations {
		// alleen wie zelf zond of gehoord is; een luisterpost alleen telt niet
		if (!s.Zond && s.Gehoord == 0) || s.Freq <= 0 || s.Geleden > actiefMinuten*60 {
			continue
		}
		if strings.Contains(s.Call, "/SDR") || strings.HasSuffix(s.Call, "DEMO") || s.Call == "PA3TEST" {
			continue
		}
		uit = append(uit, ActiefStation{Call: s.Call, Grid: s.Grid, Band: s.Band, Mode: s.Mode,
			Freq: s.Freq, Geleden: s.Geleden, Snr: rondSnr(s.BesteSnr)})
	}
	sort.Slice(uit, func(i, j int) bool { return uit[i].Geleden < uit[j].Geleden })
	actief.lijst, actief.fout = uit, ""
	if actief.lijst == nil {
		actief.lijst = []ActiefStation{}
	}
	return filterEigen(actief.lijst, eigen), ""
}

func filterEigen(l []ActiefStation, eigen string) []ActiefStation {
	eigen = strings.ToUpper(strings.TrimSpace(eigen))
	uit := []ActiefStation{}
	for _, s := range l {
		if eigen != "" && strings.EqualFold(strings.SplitN(s.Call, "/", 2)[0], strings.SplitN(eigen, "/", 2)[0]) {
			continue
		}
		uit = append(uit, s)
	}
	return uit
}

// rondSnr maakt van een rapport met decimaal een heel getal in dB.
func rondSnr(v *float64) *int {
	if v == nil {
		return nil
	}
	n := int(math.Round(*v))
	return &n
}
