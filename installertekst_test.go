// KOGGE Chat - chatmode voor de korte golf
// Copyright (c) 2026 Richard A. Hendriksen, PD3RAH
// Vrije software onder de MIT-licentie; zie het bestand LICENSE.

package main

import (
	"bytes"
	"os"
	"regexp"
	"strings"
	"testing"
	"unicode/utf8"
)

// NSIS op Windows leest een bestand zonder BOM als ANSI: "kopiëren" werd in de
// installer "kopiÃ«ren" (26-12-2026). Het script en elke licentietekst met
// andere tekens dan ASCII moeten daarom met een UTF-8-BOM beginnen.
func TestInstallerTekstenHebbenBOM(t *testing.T) {
	script, err := os.ReadFile("installer.nsi")
	if err != nil {
		t.Fatal(err)
	}
	bestanden := []string{"installer.nsi"}
	for _, m := range regexp.MustCompile(`(?m)^LicenseLangString .*"(.+)"`).FindAllSubmatch(script, -1) {
		bestanden = append(bestanden, strings.ReplaceAll(string(m[1]), `\`, "/"))
	}
	if len(bestanden) < 6 {
		t.Fatalf("licentieteksten niet gevonden: %v", bestanden)
	}
	for _, f := range bestanden {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Error(err)
			continue
		}
		ascii := !bytes.ContainsFunc(b, func(r rune) bool { return r >= utf8.RuneSelf })
		if !ascii && !bytes.HasPrefix(b, []byte("\xef\xbb\xbf")) {
			t.Errorf("%s heeft andere tekens dan ASCII maar geen UTF-8-BOM", f)
		}
	}
}
