// KOGGE Chat - chatmode voor de korte golf
// Copyright (c) 2026 Richard A. Hendriksen, PD3RAH
// Vrije software onder de MIT-licentie; zie het bestand LICENSE.

package modem

import (
	"errors"
	"math/rand"
	"testing"
)

// Een bericht dat niet in het lengteveld van tien bits past, wordt geweigerd
// in plaats van verminkt verstuurd; een gewoon lang bericht gaat gewoon.
func TestBerichtTeLang(t *testing.T) {
	r := rand.New(rand.NewSource(1))
	tekst := func(lo, hi, n int) string {
		b := make([]rune, n)
		for i := range b {
			b[i] = rune(lo + r.Intn(hi-lo))
		}
		return string(b)
	}
	nieuw := func() *ChatLink {
		l := NewChatLink(ChatConfig{MyCall: "PA3TEST", MyGrid: "JO22"})
		l.state = StConnected
		return l
	}
	if err := nieuw().SendText(tekst('a', 'z', 400)); err != nil {
		t.Fatalf("400 letters geweigerd: %v", err)
	}
	if err := nieuw().SendText(tekst(0x4e00, 0x9fa5, 400)); !errors.Is(err, ErrTeLang) {
		t.Fatalf("400 Chinese tekens: %v, wil ErrTeLang", err)
	}
	l := nieuw()
	l.SendText(tekst(0x4e00, 0x9fa5, 400))
	if l.outData != nil {
		t.Fatal("geweigerd bericht staat toch klaar")
	}
	if err := nieuw().SendImageData(make([]byte, 2000), 0); !errors.Is(err, ErrTeLang) {
		t.Fatalf("te grote foto: %v", err)
	}
}
