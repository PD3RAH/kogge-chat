// KOGGE Chat - chatmode voor de korte golf
// Copyright (c) 2026 Richard A. Hendriksen, PD3RAH
// Vrije software onder de MIT-licentie; zie het bestand LICENSE.

package main

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// Een luisterpost (KOGGE Monitor) meldt het rapport met een decimaal. De lijst
// "Nu in de lucht" moet dat gewoon kunnen lezen (19-12-2026: -9.3 brak hem).
func TestActiefSnrMetDecimaal(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"nu":1,"venster":60,"stations":[
			{"call":"QA1ABC","grid":"JO22","band":"40m","mode":"CHAT-N","freq":7052488,"zond":false,"gehoord":1,"besteSnr":-9.3,"geleden":60},
			{"call":"QA1ABC/SDR","grid":"JN02","band":"40m","mode":"CHAT-N","freq":7052488,"zond":false,"gehoord":0,"besteSnr":null,"luistert":true,"geleden":60}]}`))
	}))
	defer srv.Close()
	actief.mu.Lock()
	actief.tijd = time.Time{}
	actief.mu.Unlock()
	lijst, fout := haalActief(srv.URL+"/spot/spot.php", "")
	if fout != "" {
		t.Fatalf("fout: %s", fout)
	}
	if len(lijst) != 1 || lijst[0].Call != "QA1ABC" || lijst[0].Snr == nil || *lijst[0].Snr != -9 {
		t.Fatalf("lijst: %+v", lijst)
	}
}

// Een laag maar echt zendniveau (door de Auto-ALC gevonden, set meldt
// vermogen) blijft bij de start staan; alleen een onmogelijk lage waarde uit
// een oude versie wordt teruggezet.
func TestStartHoudtLaagZendniveau(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	for _, g := range []struct{ in, wil float64 }{{0.07, 0.07}, {0.06, 0.06}, {0.30, 0.30}, {0.02, alcGeenVermogenBodem}} {
		cfg := *defaultConfig()
		cfg.AutoALC, cfg.TxLevel = true, g.in
		e := NewEngine(&cfg, NewHub())
		e.herstelTxNiveau()
		e.mu.Lock()
		uit := e.cfg.TxLevel
		e.mu.Unlock()
		if uit != g.wil {
			t.Errorf("niveau %.2f werd %.2f, wil %.2f", g.in, uit, g.wil)
		}
	}
}
