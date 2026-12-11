// KOGGE Chat - zichzelf bijwerken op verzoek
// Copyright (c) 2026 Richard A. Hendriksen, PD3RAH
// Vrije software onder de MIT-licentie; zie het bestand LICENSE.
//
// Alleen als de gebruiker op "Nu bijwerken" drukt: de installer van de nieuwe
// versie wordt opgehaald van dezelfde website als versie.json, de SHA-256 wordt
// vergeleken met wat versie.json noemt, en pas als die klopt wordt de
// installer gestart en sluit KOGGE Chat zichzelf af, zodat de installer het
// programmabestand kan vervangen. De instellingen in %APPDATA%\KOGGEChat
// worden daarbij niet aangeraakt. Klopt de controlecode niet, of komt het
// bestand van een andere website, dan gebeurt er niets.
package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

const (
	bijwerkMaxBytes = 100 << 20 // een installer is een paar MB; meer is verdacht
	bijwerkTimeout  = 5 * time.Minute
)

var veiligeNaam = regexp.MustCompile(`^[A-Za-z0-9._-]+\.exe$`)

// Bijwerken haalt de installer op, controleert hem en geeft het pad terug.
// De voortgang staat intussen in de stand (bezig, procent).
func (u *Updater) Bijwerken(ctx context.Context) (string, error) {
	u.mu.Lock()
	info, gevonden, bezig := u.nu, u.gevonden, u.bijBezig
	if !bezig {
		u.bijBezig, u.bijPct, u.bijFout, u.bijKlaar = true, 0, "", false
	}
	u.mu.Unlock()
	if bezig {
		return "", errors.New("het bijwerken is al bezig")
	}
	pad, err := u.haalInstaller(ctx, info, gevonden)
	u.mu.Lock()
	u.bijBezig = false
	if err != nil {
		u.bijFout = kortFout(err.Error())
	} else {
		u.bijKlaar = true
	}
	u.mu.Unlock()
	return pad, err
}

func (u *Updater) haalInstaller(ctx context.Context, info UpdateInfo, gevonden bool) (string, error) {
	if !gevonden || info.Bestand == "" {
		return "", errors.New("er staat geen nieuwere versie klaar")
	}
	verwacht := strings.ToLower(strings.TrimSpace(info.Sha256))
	if len(verwacht) != 64 {
		return "", errors.New("de website noemt geen controlecode; haal de nieuwe versie zelf op")
	}
	// alleen van dezelfde website als het versiebestand, en via https
	bron, err := url.Parse(info.Bestand)
	if err != nil {
		return "", errors.New("het downloadadres is niet te lezen")
	}
	basis := strings.TrimSpace(u.cfg().UpdateURL)
	if basis == "" {
		basis = standaardUpdateURL
	}
	thuis, _ := url.Parse(basis)
	if thuis == nil || !strings.EqualFold(bron.Host, thuis.Host) {
		return "", fmt.Errorf("de installer staat niet op %s; haal hem zelf op", hostVan(thuis))
	}
	if bron.Scheme != "https" && !lokaal(bron.Hostname()) {
		return "", errors.New("de installer wordt niet via https aangeboden")
	}
	naam := filepath.Base(bron.Path)
	if !veiligeNaam.MatchString(naam) {
		return "", errors.New("onverwachte bestandsnaam voor de installer")
	}

	ctx, stop := context.WithTimeout(ctx, bijwerkTimeout)
	defer stop()
	req, err := http.NewRequestWithContext(ctx, "GET", bron.String(), nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "KOGGE Chat/"+Versie)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("ophalen mislukt: %v", err)
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return "", fmt.Errorf("de server antwoordde met %s", res.Status)
	}
	if res.ContentLength > bijwerkMaxBytes {
		return "", errors.New("de installer is onverwacht groot")
	}

	map_ := filepath.Join(os.TempDir(), "KOGGEChat-bijwerken")
	if err := os.MkdirAll(map_, 0o755); err != nil {
		return "", err
	}
	pad := filepath.Join(map_, naam)
	tijdelijk := pad + ".deel"
	f, err := os.Create(tijdelijk)
	if err != nil {
		return "", err
	}
	h := sha256.New()
	totaal := res.ContentLength
	var n int64
	buf := make([]byte, 64<<10)
	for {
		k, rerr := res.Body.Read(buf)
		if k > 0 {
			n += int64(k)
			if n > bijwerkMaxBytes {
				f.Close()
				os.Remove(tijdelijk)
				return "", errors.New("de installer is onverwacht groot")
			}
			if _, werr := f.Write(buf[:k]); werr != nil {
				f.Close()
				os.Remove(tijdelijk)
				return "", werr
			}
			h.Write(buf[:k])
			if totaal > 0 {
				u.mu.Lock()
				u.bijPct = int(n * 100 / totaal)
				u.mu.Unlock()
			}
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			f.Close()
			os.Remove(tijdelijk)
			return "", fmt.Errorf("ophalen afgebroken: %v", rerr)
		}
	}
	if err := f.Close(); err != nil {
		os.Remove(tijdelijk)
		return "", err
	}
	if kreeg := hex.EncodeToString(h.Sum(nil)); kreeg != verwacht {
		os.Remove(tijdelijk)
		return "", errors.New("de controlecode klopt niet; het bestand is niet gebruikt")
	}
	os.Remove(pad)
	if err := os.Rename(tijdelijk, pad); err != nil {
		return "", err
	}
	u.mu.Lock()
	u.bijPct = 100
	u.mu.Unlock()
	return pad, nil
}

func hostVan(u *url.URL) string {
	if u == nil || u.Host == "" {
		return "de eigen website"
	}
	return u.Host
}

func lokaal(h string) bool { return h == "127.0.0.1" || h == "localhost" || h == "::1" }
