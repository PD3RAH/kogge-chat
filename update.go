// KOGGE Chat - chatmode voor de korte golf
// Copyright (c) 2026 Richard A. Hendriksen, PD3RAH
// Vrije software onder de MIT-licentie; zie het bestand LICENSE.

package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Kijken of er een nieuwere versie klaarstaat. Het programma haalt daarvoor
// één klein bestandje op van de website - verder gaat er niets heen en weer,
// geen roepnaam, geen logboek, geen telling. Wie dat toch niet wil, zet het
// uit in de instellingen.

const (
	updateInterval = 24 * time.Hour   // niet vaker dan eens per dag kijken
	updateEersteNa = 20 * time.Second // na de start even wachten tot alles draait
	updateTimeout  = 10 * time.Second
	updateMaxBytes = 64 << 10
)

// UpdateInfo is wat er in versie.json staat voor één programma.
type UpdateInfo struct {
	Versie  string            `json:"versie"`
	Fase    string            `json:"fase"`
	Datum   string            `json:"datum"`
	Pagina  string            `json:"pagina"`
	Bestand string            `json:"bestand"`
	Sha256  string            `json:"sha256"`
	Nieuw   map[string]string `json:"nieuw"`
}

// Updater kijkt af en toe of er een nieuwere versie is en onthoudt wat hij
// vond. De engine geeft dat door aan het venster.
// Nieuws is één kort bericht van de website: een kopregel per taal en een
// link. Het staat in hetzelfde versiebestand, dus er komt geen extra
// contact met de server bij.
type Nieuws struct {
	Datum string            `json:"datum"`
	Kop   map[string]string `json:"kop"`
	URL   string            `json:"url"`
}

type Updater struct {
	nieuws   Nieuws
	mu       sync.Mutex
	cfg      func() *Config
	bewaar   func(func(*Config))
	nu       UpdateInfo // wat er op de server staat
	gevonden bool       // en of dat nieuwer is dan wijzelf
	gekeken  time.Time
	fout     string
	// Nu bijwerken: voortgang van het ophalen
	bijBezig bool
	bijPct   int
	bijFout  string
	bijKlaar bool
}

func NewUpdater(cfg func() *Config, bewaar func(func(*Config))) *Updater {
	return &Updater{cfg: cfg, bewaar: bewaar}
}

// Lus kijkt na de start één keer en daarna eens per dag.
func (u *Updater) Lus(ctx context.Context) {
	t := time.NewTimer(updateEersteNa)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			if u.cfg().UpdateKijken {
				u.Kijk(ctx)
			}
			t.Reset(updateInterval)
		}
	}
}

// Kijk haalt het versiebestand op. Hij geeft terug of er iets nieuwers is.
func (u *Updater) Kijk(ctx context.Context) (bool, error) {
	adres := strings.TrimSpace(u.cfg().UpdateURL)
	if adres == "" {
		adres = standaardUpdateURL
	}
	ctx, stop := context.WithTimeout(ctx, updateTimeout)
	defer stop()

	req, err := http.NewRequestWithContext(ctx, "GET", adres, nil)
	if err != nil {
		u.zetFout(err)
		return false, err
	}
	req.Header.Set("User-Agent", "KOGGE Chat/"+Versie)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		u.zetFout(err)
		return false, err
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		err = fmt.Errorf("de server antwoordde met %s", res.Status)
		u.zetFout(err)
		return false, err
	}
	ruw, err := io.ReadAll(io.LimitReader(res.Body, updateMaxBytes))
	if err != nil {
		u.zetFout(err)
		return false, err
	}
	var alles map[string]json.RawMessage
	if err := json.Unmarshal(ruw, &alles); err != nil {
		u.zetFout(fmt.Errorf("het versiebestand is niet te lezen"))
		return false, err
	}
	var info UpdateInfo
	if deel, ok := alles["chat"]; ok {
		if err := json.Unmarshal(deel, &info); err != nil {
			u.zetFout(fmt.Errorf("het versiebestand is niet te lezen"))
			return false, err
		}
	}
	if info.Versie == "" {
		err = fmt.Errorf("het versiebestand noemt geen versie")
		u.zetFout(err)
		return false, err
	}

	var nws Nieuws
	if deel, ok := alles["nieuws"]; ok {
		if json.Unmarshal(deel, &nws) != nil || !geldigNieuws(nws) {
			nws = Nieuws{}
		}
	}
	nieuwer := VergelijkVersie(info.Versie, Versie) > 0
	u.mu.Lock()
	u.nieuws = nws
	u.nu, u.gevonden, u.gekeken, u.fout = info, nieuwer, time.Now(), ""
	u.mu.Unlock()
	return nieuwer, nil
}

func (u *Updater) zetFout(err error) {
	u.mu.Lock()
	u.fout, u.gekeken = kortFout(err.Error()), time.Now()
	u.mu.Unlock()
}

// Wegklikken onthoudt dat de gebruiker deze versie gezien heeft, zodat de
// melding niet elke dag terugkomt.
func (u *Updater) Wegklikken() {
	u.mu.Lock()
	v := u.nu.Versie
	u.mu.Unlock()
	if v == "" {
		return
	}
	u.bewaar(func(c *Config) { c.UpdateGezien = v })
}

// Stand is wat het venster te zien krijgt.
func (u *Updater) Stand() map[string]any {
	u.mu.Lock()
	defer u.mu.Unlock()
	uit := map[string]any{"aan": u.cfg().UpdateKijken}
	if !u.gekeken.IsZero() {
		uit["gekeken"] = u.gekeken.UTC().Format("2006-01-02 15:04")
	}
	if u.fout != "" {
		uit["fout"] = vertaalMelding(huidigeTaal(), u.fout)
	}
	if u.bijBezig || u.bijFout != "" || u.bijKlaar {
		uit["bij"] = map[string]any{"bezig": u.bijBezig, "pct": u.bijPct, "fout": vertaalMelding(huidigeTaal(), u.bijFout), "klaar": u.bijKlaar}
	}
	if n := u.nieuws; n.Datum != "" {
		gezien := u.cfg().NieuwsGezien
		uit["nieuws"] = map[string]any{"datum": n.Datum, "kop": n.Kop, "url": n.URL, "nieuw": n.Datum > gezien}
	}
	if !u.gevonden {
		return uit
	}
	uit["kanBijwerken"] = len(strings.TrimSpace(u.nu.Sha256)) == 64 && u.nu.Bestand != ""
	uit["versie"] = u.nu.Versie
	uit["fase"] = u.nu.Fase
	uit["datum"] = u.nu.Datum
	uit["pagina"] = u.nu.Pagina
	uit["bestand"] = u.nu.Bestand
	if u.nu.Nieuw != nil {
		uit["nieuw"] = u.nu.Nieuw
	}
	// weggeklikt blijft weggeklikt, tot er weer een nieuwere verschijnt
	uit["weg"] = VergelijkVersie(u.nu.Versie, u.cfg().UpdateGezien) <= 0
	return uit
}

// VergelijkVersie vergelijkt twee nummers als 3.1.6: -1, 0 of 1. Alles wat
// geen cijfer is telt als nul, zodat een rare waarde nooit een melding
// oplevert die er niet hoort te zijn.
func VergelijkVersie(a, b string) int {
	va, vb := versiedelen(a), versiedelen(b)
	for i := 0; i < len(va) || i < len(vb); i++ {
		x, y := 0, 0
		if i < len(va) {
			x = va[i]
		}
		if i < len(vb) {
			y = vb[i]
		}
		if x != y {
			if x > y {
				return 1
			}
			return -1
		}
	}
	return 0
}

func versiedelen(v string) []int {
	v = strings.TrimSpace(v)
	if i := strings.IndexAny(v, " -+"); i > 0 { // "3.2.0 bèta" -> "3.2.0"
		v = v[:i]
	}
	stukken := strings.Split(v, ".")
	uit := make([]int, 0, len(stukken))
	for _, s := range stukken {
		n, _ := strconv.Atoi(strings.TrimSpace(s))
		uit = append(uit, n)
	}
	return uit
}

func (u *Updater) zetBijFout(err error) {
	u.mu.Lock()
	u.bijFout, u.bijKlaar = kortFout(err.Error()), false
	u.mu.Unlock()
}

// geldigNieuws: een datum als 2026-12-15 en een link naar de eigen website.
// Zo kan een gekaapt versiebestand de gebruiker niet naar een vreemde site
// sturen.
func geldigNieuws(n Nieuws) bool {
	if len(n.Datum) != 10 || n.Datum[4] != '-' || n.Datum[7] != '-' {
		return false
	}
	return strings.HasPrefix(n.URL, "https://koggemode.org/") || strings.HasPrefix(n.URL, "https://www.koggemode.org/")
}

// NieuwsGezien onthoudt dat de gebruiker het bericht geopend heeft.
func (u *Updater) NieuwsGezien() {
	u.mu.Lock()
	d := u.nieuws.Datum
	u.mu.Unlock()
	if d != "" {
		u.bewaar(func(c *Config) { c.NieuwsGezien = d })
	}
}
