// KOGGE Chat - chatmode voor de korte golf
// Copyright (c) 2026 Richard A. Hendriksen, PD3RAH
// Vrije software onder de MIT-licentie; zie het bestand LICENSE.

// Regressietests uit de onafhankelijke review van 19 december 2026. Elk van
// deze tests faalde op de code van daarvoor; ze moeten blijven slagen.

package main

import (
	"bytes"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"kogge/modem"
)

// ---- A: lokale webserver zonder Origin-controle (CSRF) ----

type nepUit struct {
	bezig   atomic.Int32
	maxTeg  atomic.Int32
	klaarMu sync.Mutex
	klaar   []string
}

func (a *nepUit) Rate() int { return 12000 }
func (a *nepUit) Play(dev string, x []float64, stop <-chan struct{}) error {
	n := a.bezig.Add(1)
	for {
		m := a.maxTeg.Load()
		if n <= m || a.maxTeg.CompareAndSwap(m, n) {
			break
		}
	}
	defer a.bezig.Add(-1)
	dur := time.Duration(float64(len(x)) / 12000 * float64(time.Second))
	select {
	case <-stop:
	case <-time.After(dur):
	}
	return nil
}

func TestRegressieCSRFTune(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	n := &nepCATSet{}
	e := engineMetNepSet(t, n)
	e.aout = &nepUit{}
	url, err := startServer(e, e.hub, 0)
	if err != nil {
		t.Fatal(err)
	}
	req, _ := http.NewRequest("POST", url+"api/cmd", strings.NewReader(`{"cmd":"tune","on":true}`))
	// precies wat een <form enctype="text/plain"> of fetch(mode:"no-cors") van
	// een willekeurige website meestuurt
	req.Header.Set("Content-Type", "text/plain")
	req.Header.Set("Origin", "https://kwaadwillende-site.example")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	time.Sleep(200 * time.Millisecond)
	e.Halt()
	if res.StatusCode != http.StatusForbidden {
		t.Fatalf("vreemde website kreeg HTTP %d, verwacht 403", res.StatusCode)
	}
	for _, x := range n.log {
		if x == "ptt-aan" {
			t.Fatalf("vreemde website zette de zender aan: %v", n.log)
		}
	}
}

func TestRegressieCSRFUitvoeren(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("HOME", tmp)
	t.Setenv("XDG_CONFIG_HOME", tmp)
	merk := filepath.Join(tmp, "uitgevoerd")
	script := filepath.Join(tmp, "nep-tqsl.sh")
	os.WriteFile(script, []byte("#!/bin/sh\ntouch "+merk+"\necho TQSL 9.9\n"), 0o755)

	cfg := *defaultConfig()
	e := NewEngine(&cfg, NewHub())
	e.aout = &nepUit{}
	url, err := startServer(e, e.hub, 0)
	if err != nil {
		t.Fatal(err)
	}
	post := func(pad, body string) string {
		req, _ := http.NewRequest("POST", url+pad, strings.NewReader(body))
		req.Header.Set("Content-Type", "text/plain")
		req.Header.Set("Origin", "https://kwaadwillende-site.example")
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		var b bytes.Buffer
		b.ReadFrom(res.Body)
		return b.String()
	}
	// demoMode alleen om in de test geen hardware aan te spreken
	t.Log(post("api/config", `{"demoMode":true,"tqslPad":"`+script+`"}`))
	t.Log(post("api/log", `{"actie":"test","waar":"lotw"}`))
	e.Halt()
	if _, err := os.Stat(merk); err == nil {
		t.Fatal("vreemde website liet een programma uitvoeren")
	}
}

// ---- B: PTT-aan-antwoord kwijt -> PTT-uit zonder herhaling en zonder alarm ----

type nepAntwoordKwijt struct {
	nepCATSet
	uitPogingen atomic.Int32
}

func (n *nepAntwoordKwijt) PTT(on bool) error {
	n.mu.Lock()
	defer n.mu.Unlock()
	if on {
		n.ptt = true                                                 // de set keyt wél...
		return errors.New("time-out: geen antwoord van transceiver") // ...maar het antwoord gaat verloren
	}
	k := n.uitPogingen.Add(1)
	if k == 1 {
		return errors.New("time-out CI-V") // één verminkt uit-commando (RF in de USB-kabel)
	}
	n.ptt = false
	return nil
}
func (n *nepAntwoordKwijt) zendt() bool { n.mu.Lock(); defer n.mu.Unlock(); return n.ptt }

func TestRegressiePTTUitZonderHerhaling(t *testing.T) {
	n := &nepAntwoordKwijt{}
	cfg := *defaultConfig()
	e := NewEngine(&cfg, NewHub())
	e.rig.rig = n
	e.rig.cfg.PTTMethod = "cat"
	stop := make(chan struct{})
	aan, err := e.zetPTTAan(stop)
	t.Logf("zetPTTAan: aan=%v err=%v; rig.Transmitting()=%v", aan, err, e.rig.Transmitting())
	fout := e.rig.PTTUit()
	t.Logf("PTTUit gaf %v na %d poging(en); set zendt nog: %v; rig.Transmitting()=%v",
		fout, n.uitPogingen.Load(), n.zendt(), e.rig.Transmitting())
	if n.zendt() && fout == nil {
		t.Errorf("BUG: set blijft zenden, PTTUit meldt succes en zendbewaking ziet niets")
	}
}

// ---- C: chatburst tijdens Tune overschrijft txStop ----

func TestRegressieTuneEnChatTegelijk(t *testing.T) {
	n := &nepCATSet{}
	e := engineMetNepSet(t, n)
	uit := &nepUit{}
	e.aout = uit
	c := NewChatEngine(e)
	c.prof = modem.ChatWide
	e.chat = c
	e.Tune(true)
	time.Sleep(100 * time.Millisecond)
	// de planner kan nu een burst afleveren (herhaling, ACK, baken): transmit
	// kijkt niet naar e.tuning
	c.transmit(make([]int, 1200), 1000) // ~10 s CHAT-W
	time.Sleep(300 * time.Millisecond)
	t.Logf("gelijktijdige Play-aanroepen: %d", uit.maxTeg.Load())
	e.Halt() // gebruiker drukt Stop
	time.Sleep(300 * time.Millisecond)
	t.Logf("na Stop nog lopende Play-aanroepen: %d (tune-toon speelt door tot 15 s om zijn)", uit.bezig.Load())
	if uit.maxTeg.Load() < 2 || uit.bezig.Load() == 0 {
		t.Log("niet gereproduceerd")
	} else {
		t.Error("BUG: tune en chatburst spelen tegelijk, en Stop stopt de tune-audio niet")
	}
}

// ---- D: ChatEngine.Status/txFreq lezen e.cfg zonder e.mu ----
func TestRegressieStatusCfgRace(t *testing.T) {
	cfg := *defaultConfig()
	cfg.MyCall, cfg.MyGrid = "PA3TEST", "JO22"
	e := NewEngine(&cfg, NewHub())
	c := NewChatEngine(e)
	c.Configure(&cfg)
	e.chat = c
	klaar := make(chan struct{})
	go func() {
		defer close(klaar)
		for i := 0; i < 200; i++ {
			handleCmd(e, "chatFreq", float64(500+i), false, 0, 0, "", nil)
			e.mu.Lock()
			nieuw := *e.cfg
			nieuw.MyCall = "PD3RAH"
			*e.cfg = nieuw
			e.mu.Unlock()
		}
	}()
	for i := 0; i < 200; i++ {
		_ = c.Status()
	}
	<-klaar
}

// ---- E: applyConfig roept ain.Stop() aan onder e.mu; winIn.Stop wacht op de
// leesgoroutine, die in onAudio op e.mu wacht -> deadlock ----
type nepWinIn struct {
	stop, done chan struct{}
}

func (a *nepWinIn) Start(dev string, cb func([]float64, int)) error {
	a.stop, a.done = make(chan struct{}), make(chan struct{})
	go func(stop, done chan struct{}) { // zelfde opbouw als winIn.Start
		defer close(done)
		buf := make([]float64, 4800)
		for {
			select {
			case <-stop:
				return
			default:
			}
			time.Sleep(time.Millisecond) // "buffer klaar"
			cb(buf, 48000)
		}
	}(a.stop, a.done)
	return nil
}
func (a *nepWinIn) Stop() { // zelfde opbouw als winIn.Stop
	if a.stop == nil {
		return
	}
	close(a.stop)
	<-a.done
	a.stop = nil
}

func TestRegressieApplyConfigDeadlock(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	cfg := *defaultConfig()
	cfg.DemoMode = true // alleen om na de Stop geen echte audio te openen
	e := NewEngine(&cfg, NewHub())
	for ronde := 0; ronde < 200; ronde++ {
		in := &nepWinIn{}
		e.mu.Lock()
		e.ain = in
		e.mu.Unlock()
		in.Start("", e.onAudio)
		klaar := make(chan struct{})
		go func() { e.applyConfig(); close(klaar) }()
		select {
		case <-klaar:
		case <-time.After(3 * time.Second):
			t.Fatalf("ronde %d: applyConfig hangt (e.mu vast, leesgoroutine wacht op e.mu, Stop wacht op leesgoroutine)", ronde)
		}
	}
	t.Log("geen deadlock in 200 rondes")
}

// ---- F: "pak" (rig.Open) tijdens zenden met CAT-PTT ----
func TestRegressiePakTijdensZenden(t *testing.T) {
	n := &nepCATSet{}
	e := engineMetNepSet(t, n)
	if err := e.rig.PTT(true); err != nil {
		t.Fatal(err)
	}
	c := *defaultConfig()
	c.RigProtocol, c.Port, c.PTTMethod = "icom", "", "cat" // poort lukt niet (bv. bezet of weg)
	err := e.rig.Open(c)                                   // wat /api/poort {"actie":"pak"} doet, zonder Halt vooraf
	t.Logf("Open: %v; poort dicht: %v; set zendt: %v", err, n.dicht, n.zendt())
	perr := e.rig.PTTUit()
	t.Logf("PTTUit daarna: %v; set zendt nog: %v", perr, n.zendt())
	if n.zendt() {
		t.Error("BUG: CAT-poort gesloten terwijl de set zendt; PTT-uit kan de set niet meer bereiken")
	}
}
