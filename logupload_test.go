package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestEQSLAntwoorden(t *testing.T) {
	gevallen := []struct {
		antwoord string
		wilFout  bool
	}{
		{"<HTML><BODY>Result: 1 out of 1 records added</BODY></HTML>", false},
		{"<HTML>Warning: Duplicate record - not added</HTML>", false},
		{"<HTML>Error: NO MATCH ON EQSL_USER/EQSL_PSWD FOR DATE 20261127</HTML>", true},
		{"<HTML>Error: Invalid ADIF record</HTML>", true},
	}
	for _, g := range gevallen {
		var gezien string
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			gezien = r.URL.Query().Get("ADIFData")
			w.Write([]byte(g.antwoord))
		}))
		eqslURL = srv.URL
		err := StuurEQSL("PD3RAH", "wachtwoord", "THUIS", adifField("CALL", "G0ABC")+"<EOR>")
		srv.Close()
		if (err != nil) != g.wilFout {
			t.Fatalf("%q gaf %v", g.antwoord, err)
		}
		if !strings.Contains(gezien, "<EQSL_USER:6>PD3RAH") ||
			!strings.Contains(gezien, "<APP_EQSL_QTH_NICKNAME:5>THUIS") {
			t.Fatalf("inloggegevens ontbreken in %q", gezien)
		}
	}
}

func TestQRZAntwoorden(t *testing.T) {
	gevallen := []struct {
		antwoord string
		wilFout  bool
	}{
		{"RESULT=OK&LOGIDS=130877825&COUNT=1", false},
		{"RESULT=REPLACE&LOGIDS=1&COUNT=1", false},
		{"RESULT=FAIL&REASON=duplicate", false},
		{"RESULT=FAIL&REASON=Invalid API key", true},
		{"RESULT=AUTH&REASON=not authorized", true},
	}
	for _, g := range gevallen {
		var vorm string
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			r.ParseForm()
			vorm = r.Form.Get("ACTION") + "/" + r.Form.Get("KEY")
			w.Write([]byte(g.antwoord))
		}))
		qrzURL = srv.URL
		err := StuurQRZ("AAAA-BBBB", adifField("CALL", "G0ABC")+"<EOR>")
		srv.Close()
		if (err != nil) != g.wilFout {
			t.Fatalf("%q gaf %v", g.antwoord, err)
		}
		if vorm != "INSERT/AAAA-BBBB" {
			t.Fatalf("verkeerde aanvraag: %s", vorm)
		}
	}
}

func TestSplitsADIF(t *testing.T) {
	in := "kop\n<ADIF_VER:5>3.1.4\n<EOH>\n<CALL:5>G0ABC <EOR>\n<CALL:6>PA0XYZ <eor>\n"
	r := splitsADIF(in)
	if len(r) != 2 || !strings.HasPrefix(r[0], "<CALL:5>G0ABC") || !strings.Contains(r[1], "PA0XYZ") {
		t.Fatalf("verkeerd gesplitst: %q", r)
	}
}
