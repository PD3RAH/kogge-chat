package main

import "testing"

// Na herladen of een taalwissel haalt het venster de bewaarde berichten op.
// Een eigen bericht dat al afgeleverd was, moet dan niet weer als
// "verzenden…" verschijnen.
func TestBewaardBerichtOnthoudtAfgeleverd(t *testing.T) {
	c := &ChatEngine{}
	c.msgs = []map[string]any{
		{"mine": true, "id": 1, "kind": "text", "text": "eerste"},
		{"from": "PA3TEST", "kind": "text", "text": "antwoord"},
		{"mine": true, "id": 2, "kind": "text", "text": "tweede"},
	}
	oud := c.msgs[0]
	c.markeerAfgeleverd(1)
	m := c.Msgs()
	if k, _ := m[0]["klaar"].(bool); !k {
		t.Fatal("bericht 1 niet als afgeleverd bewaard")
	}
	if k, _ := m[2]["klaar"].(bool); k {
		t.Fatal("bericht 2 ten onrechte als afgeleverd gemarkeerd")
	}
	if _, ok := oud["klaar"]; ok {
		t.Fatal("de al verstuurde map is aangepast in plaats van gekopieerd")
	}
}
