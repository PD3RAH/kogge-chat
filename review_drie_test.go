package main

import (
	"bytes"
	"errors"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"kogge/modem"
)

// Regressietests bij de drie reviews van 24-12-2026 (Claude, ChatGPT,
// Copilot), naast review_gpt_test.go.

// Een laat meterantwoord vóór de echte OK wordt overgeslagen; de OK telt.
func TestCIvLaatAntwoordOvergeslagen(t *testing.T) {
	p := &nepPoort{antwoord: func(cmd []byte) []byte {
		return append(auditFrame(0x15, 0x13, 0x00, 0x00), auditFrame(0xFB)...)
	}}
	rc := &RigCtl{rig: &icomRig{p: p, addr: civIC7300}, transmitting: true}
	rc.cfg.PTTMethod = "cat"
	if err := rc.PTTUit(); err != nil {
		t.Fatalf("OK na een laat meterframe werd niet aanvaard: %v", err)
	}
	if rc.Transmitting() {
		t.Fatal("zendvlag na bevestigd loslaten nog aan")
	}
}

// Zegt de set na het loslaten dat hij nog zendt, dan is het niet gelukt.
func TestCIvNalezenNaLoslaten(t *testing.T) {
	p := &nepPoort{antwoord: func(cmd []byte) []byte {
		// vraag 1C 00 (zonder waarde): "zendt nog"
		if len(cmd) == 7 && cmd[4] == 0x1C {
			return auditFrame(0x1C, 0x00, 0x01)
		}
		return auditFrame(0xFB)
	}}
	r := &icomRig{p: p, addr: civIC7300}
	if err := r.PTT(false); err == nil {
		t.Fatal("de set meldt nog zenden, maar PTT uit gold als gelukt")
	}
}

// Oudere Icoms kennen het data-modecommando niet: dat is daar geen fout.
func TestIcomOudToestelDataModeMagWeigeren(t *testing.T) {
	const oud = 0x70
	p := &nepPoort{antwoord: func(cmd []byte) []byte {
		code := byte(0xFB)
		if len(cmd) > 4 && cmd[4] == 0x1A {
			code = 0xFA
		}
		return []byte{0xFE, 0xFE, civCtl, oud, code, 0xFD}
	}}
	r := &icomRig{p: p, addr: oud}
	if err := r.SetMode(true); err != nil {
		t.Fatalf("oud toestel: weigering van USB-D hoort geen fout te zijn: %v", err)
	}
	if !bytes.Contains([]byte(p.gestuurd()), []byte{0x1A, 0x06, 0x01, 0x01, 0xFD}) {
		t.Fatalf("DATA ON hoort 1A 06 01 01 te zijn; verzonden=%X", p.gestuurd())
	}
}

// Nooit afstemmen terwijl de set zendt, ook niet als de engine het mist.
func TestSetFreqWeigertTijdensZenden(t *testing.T) {
	n := &nepCATSet{}
	rc := &RigCtl{rig: n, transmitting: true}
	if err := rc.SetFreq(14_083_000); err == nil {
		t.Fatal("afstemmen tijdens zenden werd niet geweigerd")
	}
	if telLog(n, "freq") != 0 {
		t.Fatal("de frequentieopdracht ging toch naar de set")
	}
}

// Een panic in een goroutine laat eerst de PTT los.
func TestPanicLaatPTTLos(t *testing.T) {
	n := &nepCATSet{}
	e := engineMetNepSet(t, n)
	if err := e.rig.PTT(true); err != nil {
		t.Fatal(err)
	}
	func() {
		defer func() { recover() }()
		defer e.vangPanic("test")
		panic("testfout")
	}()
	if n.zendt() {
		t.Fatal("na een panic staat de zender nog aan")
	}
}

// Tune- en ALC-tonen bouwen op en af: geen kliks.
func TestToonZachtInUit(t *testing.T) {
	r := 48000
	x := make([]float64, r)
	for i := range x {
		x[i] = 0.8 * math.Sin(2*math.Pi*1500*float64(i)/float64(r)+0.7)
	}
	zachtInUit(x, r)
	if math.Abs(x[0]) > 1e-9 || math.Abs(x[len(x)-1]) > 0.01 {
		t.Fatalf("begin %.3f / eind %.3f: toon begint of eindigt abrupt", x[0], x[len(x)-1])
	}
	if math.Abs(x[r/2]) > 0.8+1e-9 {
		t.Fatal("niveau in het midden veranderd")
	}
}

// Dubbele apparaatnamen worden onderscheidbaar; de volgorde blijft.
func TestUniekeApparaatNamen(t *testing.T) {
	uit := uniekeNamen([]string{"USB Audio CODEC", "Luidsprekers", "USB Audio CODEC"})
	wil := []string{"USB Audio CODEC", "Luidsprekers", "USB Audio CODEC (2)"}
	for i := range wil {
		if uit[i] != wil[i] {
			t.Fatalf("kreeg %q, wil %q", uit, wil)
		}
	}
}

// Een andere samplefrequentie dan een veelvoud van 12 kHz wordt geweigerd.
func TestOnAudioWeigertVreemdeRate(t *testing.T) {
	cfg := *defaultConfig()
	e := NewEngine(&cfg, NewHub())
	e.onAudio(make([]float64, 4410), 44100)
	if e.total != 0 || e.audioErr == "" {
		t.Fatalf("44,1 kHz niet geweigerd (total=%d, fout=%q)", e.total, e.audioErr)
	}
}

// Mislukt het logboek, dan geen "gelogd"; bij het volgende contact gaan
// beide alsnog het bestand in.
func TestLogboekProbeertOpnieuw(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("USERPROFILE", tmp)
	t.Setenv("HOME", tmp)
	t.Setenv("APPDATA", tmp)
	t.Setenv("XDG_CONFIG_HOME", tmp)
	adifWacht = nil
	defer func() { adifWacht = nil }()
	e := NewEngine(defaultConfig(), NewHub())
	e.gt = nil
	ch := make(chan []byte, 40)
	e.hub.clients[ch] = &hubKlant{stop: make(chan struct{})}
	pad := filepath.Join(docDir(), "koggechat_log.adi")
	if err := os.MkdirAll(pad, 0o755); err != nil {
		t.Fatal(err)
	}
	e.LogChat("PE1DEMO", "JO22", -8, -9, time.Now(), "20m", 14083000)
	os.Remove(pad)
	e.LogChat("PD0DEMO", "JO33", -3, -4, time.Now(), "20m", 14083000)
	gelogd := 0
	for len(ch) > 0 {
		if bytes.HasPrefix(<-ch, []byte("event: logged\n")) {
			gelogd++
		}
	}
	b, err := os.ReadFile(pad)
	if err != nil {
		t.Fatal(err)
	}
	if gelogd != 2 || bytes.Count(b, []byte("<EOR>")) != 2 ||
		!bytes.Contains(b, []byte("PE1DEMO")) || !bytes.Contains(b, []byte("PD0DEMO")) {
		t.Fatalf("gelogd=%d, logboek:\n%s", gelogd, b)
	}
}

// "audio-uitgang" staat niet twee keer in de melding.
func TestAudioFoutNietDubbel(t *testing.T) {
	_, err := devIDTest()
	if got := audioFout(err).Error(); strings.Count(strings.ToLower(got), "audio-uitgang") != 1 {
		t.Fatalf("dubbel voorvoegsel: %q", got)
	}
	if got := audioFout(errors.New("geen geheugen")).Error(); got != "audio-uitgang: geen geheugen" {
		t.Fatalf("voorvoegsel ontbreekt: %q", got)
	}
}

func devIDTest() (int, error) {
	return 0, errors.New(`audio-uitgang "Luidsprekers (USB Audio CODEC )" niet gevonden`)
}

// Vermogen instellen op een Icom: de set antwoordt met OK (FB), niet met de
// waarde. Na de strengere CI-V-controle van 24-12 gaf dit "geen antwoord".
func TestIcomVermogenZettenAanvaardtOK(t *testing.T) {
	p := &nepPoort{antwoord: func(cmd []byte) []byte {
		if len(cmd) == 9 && cmd[4] == 0x14 && cmd[5] == 0x0A { // zetten
			return auditFrame(0xFB)
		}
		if len(cmd) == 7 && cmd[4] == 0x14 { // vragen
			return auditFrame(0x14, 0x0A, 0x01, 0x28)
		}
		return auditFrame(0xFB)
	}}
	rc := &RigCtl{rig: &icomRig{p: p, addr: civIC7300}}
	if err := rc.ZetVermogen(50); err != nil {
		t.Fatalf("vermogen zetten mislukt: %v", err)
	}
}

// Review 25-12: een burst die vrijgegeven werd vóór een Halt (Stop of
// ingetrokken zendrecht) gaat daarna niet alsnog uit.
func TestBurstNaHaltNietUitgezonden(t *testing.T) {
	n := &nepCATSet{}
	e := engineMetNepSet(t, n)
	e.aout = &nepUit{}
	c := NewChatEngine(e)
	c.prof = modem.ChatWide
	e.chat = c
	e.mu.Lock()
	gen := e.haltGen
	e.mu.Unlock()
	e.Halt() // tussen vrijgeven en uitzenden
	c.transmitGen(make([]int, 120), 1000, gen, "")
	time.Sleep(200 * time.Millisecond)
	if telLog(n, "ptt-aan") != 0 {
		t.Fatal("een burst van vóór de Halt ging alsnog de lucht in")
	}
}

// Review 25-12: oversturing wordt op de ruwe 48-kHz-monsters gezien, ook als
// de top na decimatie onder 0,99 zakt.
func TestOversturingOpRuweMonsters(t *testing.T) {
	cfg := *defaultConfig()
	e := NewEngine(&cfg, NewHub())
	x := make([]float64, 4800)
	for i := range x {
		v := 1.4 * math.Sin(2*math.Pi*2000*float64(i)/48000)
		x[i] = math.Max(-1, math.Min(1, v))
	}
	e.onAudio(x, 48000)
	if e.overstuurdGemeld.IsZero() {
		t.Fatal("geclipte ingang niet als overstuurd gezien")
	}
}

// Review 25-12: FT-817/857/897 data = DIG (0x0A), niet PKT (FM).
func TestYaesuBinDataIsDIG(t *testing.T) {
	var gestuurd []byte
	p := &nepPoort{antwoord: func(cmd []byte) []byte {
		gestuurd = append([]byte(nil), cmd...)
		return []byte{0x00}
	}}
	r := &yaesuBinRig{p: p}
	r.SetMode(true)
	if len(gestuurd) != 5 || gestuurd[0] != 0x0A || gestuurd[4] != 0x07 {
		t.Fatalf("data-mode stuurde % X, verwacht 0A 00 00 00 07", gestuurd)
	}
}

// Review 25-12: IC-9700 maximum per band.
func TestIC9700MaxWattPerBand(t *testing.T) {
	c := Config{RigModel: "IC-9700"}
	for hz, w := range map[int64]int{144_174_000: 100, 432_174_000: 75, 1_296_174_000: 10} {
		if got := c.maxWattOp(hz); got != w {
			t.Errorf("%d Hz: %d W, verwacht %d W", hz, got, w)
		}
	}
	c.MaxW = 50
	if c.maxWattOp(1_296_174_000) != 50 {
		t.Error("zelf ingevuld maximum gaat niet voor")
	}
}

// Review 25-12 (ronde 3): een zendopdracht die nog binnenkwam toen het
// apparaat werd afgemeld, wordt geweigerd en krijgt geen zendrecht.
func TestAfstandOpdrachtNaAfmeldenGeweigerd(t *testing.T) {
	e, a, h, tok := review36Proef(t)
	review36Chat(e)
	body := &review36WachtBody{bron: strings.NewReader(`{"cmd":"chatCQ"}`), binnen: make(chan struct{}), door: make(chan struct{})}
	r := httptest.NewRequest(http.MethodPost, "https://"+testHost+"/api/cmd", body)
	r.RemoteAddr = "192.168.1.9:1234"
	r.Header.Set("Origin", "https://"+testHost)
	r.Header.Set("Content-Type", "application/json")
	r.AddCookie(&http.Cookie{Name: afstandCookie, Value: tok})
	w := httptest.NewRecorder()
	klaar := make(chan struct{})
	go func() { h.ServeHTTP(w, r); close(klaar) }()
	<-body.binnen  // de opdracht wordt ingelezen ...
	a.afmelden("") // ... en intussen wordt het apparaat afgemeld
	close(body.door)
	<-klaar
	if w.Code == 200 {
		t.Fatalf("opdracht na afmelden toch uitgevoerd: %d %s", w.Code, w.Body.String())
	}
	if syms, _ := e.chat.volgendeBurst(e.chat.now()+10, false); len(syms) != 0 {
		t.Fatal("CQ na afmelden alsnog vrijgegeven")
	}
}

// Review 25-12 (ronde 4): een uitzending die werd aangevraagd door een
// apparaat op afstand, mag niet meeliften op het zendrecht dat na het
// intrekken naar de shack ging. De controle zit onder pttMu.
func TestIngetrokkenAanvragerKrijgtGeenPTT(t *testing.T) {
	e, a, _, _ := review36Proef(t)
	n := &nepCATSet{}
	e.rig.rig = n
	e.rig.cfg.PTTMethod = "cat"
	a.mu.Lock()
	id := a.b.Sessies[0].ID
	a.mu.Unlock()
	if !a.zetEigenaar(id) {
		t.Fatal("zendrecht niet gegeven")
	}
	if err := a.afmelden(id); err != nil {
		t.Fatal(err)
	}
	if a.eigenaarNu() != "" {
		t.Fatal("zendrecht na afmelden niet terug bij de shack")
	}
	// een uitzending die het apparaat vóór het afmelden aanvroeg
	stop := make(chan struct{})
	e.mu.Lock()
	e.txStop, e.txDoor = stop, id
	e.mu.Unlock()
	if aan, _ := e.zetPTTAan(stop); aan || n.zendt() {
		t.Fatal("PTT ging aan voor een ingetrokken apparaat")
	}
	// de shack zelf mag gewoon
	stop2 := make(chan struct{})
	e.mu.Lock()
	e.txStop, e.txDoor = stop2, ""
	e.mu.Unlock()
	if aan, err := e.zetPTTAan(stop2); !aan || err != nil {
		t.Fatalf("shack mocht niet zenden: %v %v", aan, err)
	}
	e.rig.PTTUit()
}

// Afmelden wacht op een lopende afstandsopdracht en stopt daarna wat die
// startte; het loopt er nooit doorheen.
func TestAfmeldenWachtOpLopendeOpdracht(t *testing.T) {
	_, a, _, _ := review36Proef(t)
	a.opdrachtMu.Lock() // een opdracht is bezig
	klaar := make(chan struct{})
	go func() { a.afmelden(""); close(klaar) }()
	select {
	case <-klaar:
		t.Fatal("afmelden liep door een lopende opdracht heen")
	case <-time.After(100 * time.Millisecond):
	}
	a.opdrachtMu.Unlock()
	select {
	case <-klaar:
	case <-time.After(3 * time.Second):
		t.Fatal("afmelden blijft hangen")
	}
}
