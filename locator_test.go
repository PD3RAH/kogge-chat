// KOGGE Chat - chatmode voor de korte golf
// Copyright (c) 2026 Richard A. Hendriksen, PD3RAH
// Vrije software onder de MIT-licentie; zie het bestand LICENSE.

package main

import "testing"

func TestLocatorNetjes(t *testing.T) {
	for in, uit := range map[string]string{
		"PD3RAH JO22NS":  "PD3RAH JO22ns",
		"PA3TEST JO22":   "PA3TEST JO22",
		"PA3TEST":        "PA3TEST",
		"DL0DEMO jo62qk": "DL0DEMO JO62qk",
	} {
		if g := locatorNetjes(in); g != uit {
			t.Errorf("%q -> %q, verwacht %q", in, g, uit)
		}
	}
}
