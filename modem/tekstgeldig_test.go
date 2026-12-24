package modem

import "testing"

// Ongecomprimeerde tekst met stuurtekens of ongeldige UTF-8 (een blok dat
// onterecht door de CRC kwam) wordt niet als bericht getoond (review
// 24-12-2026).
func TestRuweTekstMetStuurtekensGeweigerd(t *testing.T) {
	goed := packMessage(MsgText, "73", nil, 0) // kort: gaat ongecomprimeerd
	if m := unpackMessage(goed, true); m == nil || m.Text != "73" {
		t.Fatalf("gewone tekst geweigerd: %+v", m)
	}
	slecht := append([]byte(nil), goed...)
	slecht[4] = 0x03
	slecht[5] = 0xFF
	if m := unpackMessage(slecht, true); m != nil {
		t.Fatalf("onzin aanvaard: %q", m.Text)
	}
	if !tekstGeldig([]byte("CQ de PA3TEST\nmet regeleinde")) {
		t.Fatal("regeleinde geweigerd")
	}
}
