package main

import (
	"context"
	"flag"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Een ander programma op de vaste poort mag de Startmenu-handleiding
// niet onderscheppen. Start main in een eigen proces met een leeg profiel.
func TestHandleidingBezettePoort(t *testing.T) {
	if poort := os.Getenv("KOGGE_TEST_HANDLEIDING_POORT"); poort != "" {
		flag.CommandLine = flag.NewFlagSet("kogge", flag.ExitOnError)
		os.Args = []string{"kogge", "-port", poort, "-handleiding", "de", "-nowindow"}
		main()
		return
	}
	ander := httptest.NewServer(http.NotFoundHandler())
	defer ander.Close()
	profiel := t.TempDir()
	ctx, stop := context.WithTimeout(context.Background(), 10*time.Second)
	defer stop()
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestHandleidingBezettePoort$")
	cmd.Env = append(os.Environ(), "APPDATA="+profiel, "USERPROFILE="+profiel,
		"KOGGE_TEST_HANDLEIDING_POORT="+strings.TrimPrefix(ander.URL, "http://127.0.0.1:"))
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	klaar := make(chan error, 1)
	go func() { klaar <- cmd.Wait(); close(klaar) }()
	defer func() { stop(); <-klaar }()
	for {
		select {
		case err := <-klaar:
			t.Fatalf("handleiding voortijdig gestopt: %v", err)
		case <-time.After(50 * time.Millisecond):
			b, _ := os.ReadFile(filepath.Join(profiel, "KOGGEChat", "kogge.log"))
			_, adres, ok := strings.Cut(string(b), "Handleiding op ")
			if !ok || !strings.HasSuffix(adres, "\n") {
				continue
			}
			controleerPagina(t, strings.TrimSpace(adres))
			return
		}
	}
}

func controleerPagina(t *testing.T, adres string) {
	t.Helper()
	client := http.Client{Timeout: 2 * time.Second}
	r, err := client.Get(adres)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Body.Close()
	if r.StatusCode != 200 || r.Request.URL.RequestURI() != "/handleiding?taal=de" {
		t.Fatalf("%s: %s", adres, r.Status)
	}
}
