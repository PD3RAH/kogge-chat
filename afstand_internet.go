// KOGGE Chat - chatmode voor de korte golf
// Copyright (c) 2026 Richard A. Hendriksen, PD3RAH
// Vrije software onder de MIT-licentie; zie het bestand LICENSE.

package main

// Bediening op afstand via internet (3.6): tweestapsinlog en een echt
// certificaat van Let's Encrypt.
//
// Wie KOGGE Chat via de router (port forwarding) op internet zet, zet zijn
// zender open voor de hele wereld. Daarom:
//   - kan een domeinnaam (bijvoorbeeld naam.duckdns.org) pas worden ingesteld
//     als tweestapsinlog aan staat: naast het wachtwoord een code van 6 cijfers
//     uit een app op de telefoon (RFC 6238, zoals Google Authenticator);
//   - vraagt KOGGE Chat voor die naam zelf een certificaat aan bij Let's
//     Encrypt (TLS-ALPN-01 over poort 443), zodat de browser elders niet
//     waarschuwt. Voor het thuisnetwerk blijft het eigen certificaat werken;
//   - geldt naast de grens per adres ook een grens voor alle foute pogingen
//     samen; adressen uit het eigen netwerk vallen daar buiten;
//   - verschijnt er in de shack een melding als iemand van buitenaf inlogt.

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1"
	"crypto/subtle"
	"crypto/tls"
	"crypto/x509"
	"encoding/base32"
	"encoding/binary"
	"fmt"
	"log"
	"net"
	"net/http"
	"net/url"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"kogge/internal/acme"
	"kogge/internal/acme/autocert"
)

// --- tweestapsinlog (TOTP, RFC 6238) ---------------------------------------

const totpStap = 30 // seconden

func totpCode(geheim []byte, teller uint64) string {
	m := hmac.New(sha1.New, geheim)
	var b [8]byte
	binary.BigEndian.PutUint64(b[:], teller)
	m.Write(b[:])
	h := m.Sum(nil)
	o := h[len(h)-1] & 0x0f
	v := (uint32(h[o])&0x7f)<<24 | uint32(h[o+1])<<16 | uint32(h[o+2])<<8 | uint32(h[o+3])
	return fmt.Sprintf("%06d", v%1000000)
}

func totpGeheimUit(s string) ([]byte, error) {
	s = strings.ToUpper(strings.ReplaceAll(strings.TrimSpace(s), " ", ""))
	return base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(s)
}

// totpKlopt: klopt de code nu, of één stap ervoor of erna (klok die een
// halve minuut afwijkt)? Geeft de teller terug, zodat een code maar één keer
// gebruikt kan worden.
func totpKlopt(geheim []byte, code string, nu time.Time, laatst uint64) (uint64, bool) {
	code = strings.ReplaceAll(strings.TrimSpace(code), " ", "")
	if len(code) != 6 {
		return 0, false
	}
	t := uint64(nu.Unix()) / totpStap
	for _, d := range []int64{0, -1, 1} {
		c := uint64(int64(t) + d)
		if c <= laatst {
			continue // al gebruikt
		}
		if subtle.ConstantTimeCompare([]byte(totpCode(geheim, c)), []byte(code)) == 1 {
			return c, true
		}
	}
	return 0, false
}

func nieuwTotpGeheim() (string, error) {
	b := make([]byte, 20)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(b), nil
}

func totpURI(geheim, call string) string {
	label := "KOGGE Chat"
	if call != "" {
		label += ":" + call
	}
	v := url.Values{}
	v.Set("secret", geheim)
	v.Set("issuer", "KOGGE Chat")
	v.Set("digits", "6")
	v.Set("period", "30")
	return "otpauth://totp/" + url.PathEscape(label) + "?" + v.Encode()
}

// totpNodig: moet er bij het inloggen een code bij?
func (a *Afstand) totpNodig() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.b.TOTPAan && a.b.TOTPGeheim != ""
}

// totpControle: controleert de code en onthoudt hem als gebruikt.
func (a *Afstand) totpControle(code string) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	g, err := totpGeheimUit(a.b.TOTPGeheim)
	if err != nil || !a.b.TOTPAan {
		return false
	}
	c, ok := totpKlopt(g, code, time.Now(), a.b.TOTPLaatst)
	if ok {
		a.b.TOTPLaatst = c
		_ = a.bewaarLocked()
	}
	return ok
}

// --- wie zit er aan de andere kant -------------------------------------------

// eigenNetwerk: komt dit adres uit het thuisnetwerk (of de pc zelf, of een
// VPN als Tailscale)? Die vallen buiten de grens voor alle foute pogingen
// samen en geven geen "ingelogd vanaf internet"-melding.
func eigenNetwerk(ip string) bool {
	p := net.ParseIP(ip)
	if p == nil {
		return false
	}
	if p.IsLoopback() || p.IsPrivate() || p.IsLinkLocalUnicast() {
		return true
	}
	if v4 := p.To4(); v4 != nil && v4[0] == 100 && v4[1]&0xC0 == 64 {
		return true // 100.64.0.0/10: Tailscale
	}
	return false
}

// klantIPVan: het adres van de bezoeker. Komt het verzoek van de pc zelf
// (cloudflared-tunnel), dan geldt het adres dat Cloudflare meestuurt; anders
// wordt die kop genegeerd, want iedereen kan hem zelf meesturen.
func klantIPVan(r *http.Request) string {
	h := klantIP(r)
	if p := net.ParseIP(h); p != nil && p.IsLoopback() {
		if cf := strings.TrimSpace(r.Header.Get("CF-Connecting-IP")); net.ParseIP(cf) != nil {
			return cf
		}
	}
	return h
}

// --- Let's Encrypt -------------------------------------------------------------

var domeinPatroon = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?(\.[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?)+$`)

func geldigDomein(d string) bool {
	d = strings.ToLower(strings.TrimSpace(d))
	return len(d) <= 253 && domeinPatroon.MatchString(d) && net.ParseIP(d) == nil
}

// tlsInstellingen: het eigen certificaat voor het thuisnetwerk, en voor de
// domeinnaam (als die is ingesteld) een certificaat van Let's Encrypt.
func (a *Afstand) tlsInstellingen(eigen tls.Certificate) *tls.Config {
	a.mu.Lock()
	dom, le := strings.ToLower(a.b.Domein), a.b.LetsEncrypt
	a.mu.Unlock()
	cfg := &tls.Config{MinVersion: tls.VersionTLS12, Certificates: []tls.Certificate{eigen}}
	if dom == "" || !le {
		a.mu.Lock()
		a.le = nil
		a.mu.Unlock()
		return cfg
	}
	m := &autocert.Manager{
		Prompt:     autocert.AcceptTOS,
		HostPolicy: autocert.HostWhitelist(dom),
		Cache:      autocert.DirCache(filepath.Join(appDir(), "letsencrypt")),
		// geen e-mailadres: niets van de gebruiker naar buiten zonder dat hij
		// het weet; Let's Encrypt heeft het niet nodig
	}
	a.mu.Lock()
	a.le = m
	a.mu.Unlock()
	cfg.Certificates = nil
	cfg.NextProtos = []string{"h2", "http/1.1", acme.ALPNProto}
	cfg.GetCertificate = func(hello *tls.ClientHelloInfo) (*tls.Certificate, error) {
		if strings.EqualFold(hello.ServerName, dom) {
			c, err := m.GetCertificate(hello)
			if err == nil {
				return c, nil
			}
			a.zetLEFout(err)
			// uitdaging van Let's Encrypt zelf: geen terugval, anders klopt
			// het antwoord niet
			for _, p := range hello.SupportedProtos {
				if p == acme.ALPNProto {
					return nil, err
				}
			}
		}
		return &eigen, nil
	}
	return cfg
}

func (a *Afstand) zetLEFout(err error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if err == nil {
		a.leFout = ""
		return
	}
	a.leFout = err.Error()
}

// vraagCertificaat: na het starten meteen een certificaat aanvragen (of uit
// de opslag halen), zodat Instellingen kan laten zien of het gelukt is.
func (a *Afstand) vraagCertificaat() {
	a.mu.Lock()
	m, dom := a.le, strings.ToLower(a.b.Domein)
	a.mu.Unlock()
	if m == nil || dom == "" {
		return
	}
	go func() {
		ctx, stop := context.WithTimeout(context.Background(), 2*time.Minute)
		defer stop()
		klaar := make(chan error, 1)
		go func() {
			c, err := m.GetCertificate(&tls.ClientHelloInfo{ServerName: dom, CipherSuites: []uint16{tls.TLS_ECDHE_ECDSA_WITH_AES_128_GCM_SHA256}})
			if err == nil && c != nil && c.Leaf == nil && len(c.Certificate) > 0 {
				c.Leaf, _ = x509.ParseCertificate(c.Certificate[0])
			}
			if err == nil && c != nil && c.Leaf != nil {
				a.mu.Lock()
				a.leTot = c.Leaf.NotAfter
				a.mu.Unlock()
			}
			klaar <- err
		}()
		select {
		case err := <-klaar:
			a.zetLEFout(err)
			if err != nil {
				log.Printf("bediening op afstand: certificaat voor %s niet gekregen: %v", dom, err)
			} else {
				log.Printf("bediening op afstand: certificaat van Let's Encrypt voor %s in orde", dom)
			}
		case <-ctx.Done():
			a.zetLEFout(fmt.Errorf("geen antwoord van Let's Encrypt binnen 2 minuten"))
		}
	}()
}

// roepnaam: de eigen roepnaam, voor de naam in de authenticator-app.
func (e *Engine) roepnaam() string {
	e.mu.Lock()
	defer e.mu.Unlock()
	return strings.ToUpper(strings.TrimSpace(e.cfg.MyCall))
}
