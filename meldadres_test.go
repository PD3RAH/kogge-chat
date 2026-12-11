package main

import "testing"

// Een oud meldadres uit de proeftijd gaat vanzelf over op koggemode.org;
// een eigen adres van iemand anders blijft staan.
func TestOudMeldadresWordtOmgezet(t *testing.T) {
	for _, u := range []string{"https://kogge.pd3rah.nl/spots/spot.php", "http://www.pd3rah.nl/spots/spot.php", ""} {
		c := defaultConfig()
		c.MeldURL = u
		c.normalise()
		if c.MeldURL != standaardMeldURL {
			t.Errorf("%q werd %q, verwacht %q", u, c.MeldURL, standaardMeldURL)
		}
	}
	c := defaultConfig()
	c.MeldURL = "https://example.org/eigen/spot.php"
	c.normalise()
	if c.MeldURL != "https://example.org/eigen/spot.php" {
		t.Errorf("eigen adres is veranderd in %q", c.MeldURL)
	}
}
