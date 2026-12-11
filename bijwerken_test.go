package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

func TestBijwerken(t *testing.T) {
	inhoud := []byte("MZ nep-installer")
	som := sha256.Sum256(inhoud)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write(inhoud) }))
	defer srv.Close()
	cfg := &Config{UpdateURL: srv.URL + "/versie.json"}
	u := NewUpdater(func() *Config { return cfg }, func(func(*Config)) {})

	zet := func(bestand, sha string) {
		u.mu.Lock()
		u.nu = UpdateInfo{Versie: "9.9.9", Bestand: bestand, Sha256: sha}
		u.gevonden = true
		u.mu.Unlock()
	}
	// goede code: bestand staat klaar
	zet(srv.URL+"/KOGGE-Chat-Setup-9.9.9.exe", hex.EncodeToString(som[:]))
	pad, err := u.Bijwerken(context.Background())
	if err != nil {
		t.Fatalf("goede installer geweigerd: %v", err)
	}
	if b, _ := os.ReadFile(pad); string(b) != string(inhoud) {
		t.Fatal("bestand niet goed weggeschreven")
	}
	os.Remove(pad)
	// verkeerde code: niets gebruiken
	zet(srv.URL+"/KOGGE-Chat-Setup-9.9.9.exe", strings.Repeat("0", 64))
	if _, err := u.Bijwerken(context.Background()); err == nil || !strings.Contains(err.Error(), "controlecode") {
		t.Fatalf("verkeerde code niet geweigerd: %v", err)
	}
	// andere website: weigeren
	zet("https://elders.example/KOGGE-Chat-Setup-9.9.9.exe", hex.EncodeToString(som[:]))
	if _, err := u.Bijwerken(context.Background()); err == nil {
		t.Fatal("installer van een andere website niet geweigerd")
	}
	// geen code: weigeren
	zet(srv.URL+"/KOGGE-Chat-Setup-9.9.9.exe", "")
	if _, err := u.Bijwerken(context.Background()); err == nil {
		t.Fatal("installer zonder controlecode niet geweigerd")
	}
}
