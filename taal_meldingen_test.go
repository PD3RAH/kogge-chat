package main

import (
	"fmt"
	"os"
	"regexp"
	"strings"
	"testing"
)

// Elke melding die de kern op het scherm zet, moet in het Engels en Duits
// uitkomen. Dit test de meldingen met getallen erin, en zoekt in de broncode
// naar vaste meldingen en e.vert-teksten zonder vertaling.
func TestMeldingenVertaald(t *testing.T) {
	voorbeelden := []string{
		fmt.Sprintf("Klaar: zendniveau %.0f%%, ALC %.0f%%.%s Zet je vermogen verder met RF PWR.", 9.0, 0.0, " De ALC blijft nu rustig, en dat is precies waar je hem wilt hebben."),
		fmt.Sprintf("Klaar: zendniveau %.0f%%, ALC %.0f%%.%s Zet je vermogen verder met RF PWR.", 40.0, 12.0, ""),
		fmt.Sprintf("Bezig met instellen (%d): ALC %.0f%%, niveau %.0f%%", 3, 25.0, 40.0),
		fmt.Sprintf("Gestopt na acht pogingen op %.0f%%. Staat het USB-ingangsniveau van de set niet veel te hoog?", 5.0),
		fmt.Sprintf("Auto-ALC: ALC was %.0f%%, zendniveau %s van %.0f%% naar %.0f%%", 30.0, "omlaag", 50.0, 40.0),
		fmt.Sprintf("Auto-ALC: ALC was %.0f%%, zendniveau %s van %.0f%% naar %.0f%%", 0.0, "omhoog", 30.0, 40.0),
		"De set staat op 14.083 MHz: band 20m gekozen.",
		"Audio-uitgang: apparaat niet gevonden",
	}
	for _, v := range voorbeelden {
		for _, taal := range []string{"en", "de"} {
			if uit := vertaalMelding(taal, v); uit == v {
				t.Errorf("[%s] niet vertaald: %s", taal, v)
			}
		}
	}
	// vaste teksten in de broncode
	re := regexp.MustCompile(`(?s)(?:e\.vert|e\.setNotice)\(((?:"(?:[^"\\]|\\.)*"\s*\+?\s*)+)\)`)
	stuk := regexp.MustCompile(`"((?:[^"\\]|\\.)*)"`)
	bestanden, _ := os.ReadDir(".")
	for _, b := range bestanden {
		if !strings.HasSuffix(b.Name(), ".go") || strings.HasSuffix(b.Name(), "_test.go") {
			continue
		}
		src, _ := os.ReadFile(b.Name())
		for _, m := range re.FindAllStringSubmatch(string(src), -1) {
			tekst := ""
			for _, s := range stuk.FindAllStringSubmatch(m[1], -1) {
				tekst += s[1]
			}
			for _, taal := range []string{"en", "de"} {
				if vertaalMelding(taal, tekst) == tekst && !strings.HasPrefix(tekst, "LoTW") {
					t.Errorf("[%s] %s: geen vertaling voor %q", taal, b.Name(), tekst)
				}
			}
		}
	}
}

func TestFoutenVertaald(t *testing.T) {
	gevallen := map[string]string{
		"Transceiver: COM5 openen mislukt: time-out CI-V (in gebruik door ander programma?)": "Transceiver: opening COM5 failed: CI-V time-out (in use by another program?)",
		"Transceiver: poort COM5 openen mislukt: time-out: geen antwoord van transceiver":    "Transceiver: opening port COM5 failed: time-out: no reply from the transceiver",
		"CAT: onverwacht antwoord \"?;\"":                                                    "CAT: unexpected reply \"?;\"",
		"Audio-uitgang: audio-uitgang openen mislukt (MMSYSERR 4)":                           "Audio output: opening the audio output failed (MMSYSERR 4)",
		"geen verbinding met rigctld op 127.0.0.1:4532: dial tcp: refused":                   "no connection with rigctld on 127.0.0.1:4532: dial tcp: refused",
		"melden mislukt: de server antwoordde met 500 Internal Server Error":                 "reporting failed: the server replied with 500 Internal Server Error",
	}
	for nl, wil := range gevallen {
		if uit := vertaalMelding("en", nl); uit != wil {
			t.Errorf("\n nl:  %s\n uit: %s\n wil: %s", nl, uit, wil)
		}
	}
	// geen sjabloon zonder vertaling, en elk sjabloon past op zijn eigen tekst
	for _, f := range foutSjablonen {
		if f[1] == "" || f[2] == "" {
			t.Errorf("sjabloon zonder vertaling: %s", f[0])
		}
	}
	// elke fmt.Errorf/errors.New in de broncode moet een sjabloon hebben
	re := regexp.MustCompile(`(?:fmt\.Errorf|errors\.New)\("((?:[^"\\]|\\.)*)"`)
	verb := regexp.MustCompile(`%[-+# 0-9.]*[vwqdsf]`)
	bekend := map[string]bool{}
	for _, f := range foutSjablonen {
		bekend[f[0]] = true
	}
	bestanden, _ := os.ReadDir(".")
	for _, b := range bestanden {
		if !strings.HasSuffix(b.Name(), ".go") || strings.HasSuffix(b.Name(), "_test.go") {
			continue
		}
		src, _ := os.ReadFile(b.Name())
		for _, m := range re.FindAllStringSubmatch(string(src), -1) {
			sj := verb.ReplaceAllString(m[1], "%s")
			if strings.HasPrefix(sj, "bijwerken met de installer") {
				sj += "%s"
			}
			if !bekend[sj] && tr("en", m[1]) == m[1] && !strings.Contains(sj, "pulseaudio") && !strings.Contains(sj, "seriële poorten alleen") {
				t.Errorf("%s: foutmelding zonder vertaling: %q", b.Name(), m[1])
			}
		}
	}
}

// De meldingen van de knop "CAT testen" volgen de taal van het scherm.
func TestCATTestMeldingVertaald(t *testing.T) {
	for taal, wil := range map[string]string{"en": "Connected! Dial frequency 7051.000 kHz", "de": "Verbunden! Dialfrequenz 7051.000 kHz", "nl": "Verbonden! Dialfrequentie 7051.000 kHz"} {
		if uit := vertaalMelding(taal, "Verbonden! Dialfrequentie 7051.000 kHz"); uit != wil {
			t.Errorf("%s: %q, wil %q", taal, uit, wil)
		}
	}
	if uit := vertaalFout("en", "Geen CAT gekozen; poort voor PTT is wel geopend.", 0); uit != "No CAT selected; the port for PTT is open." {
		t.Errorf("geen-CAT-melding: %q", uit)
	}
}
