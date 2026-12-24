package main

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"sync/atomic"
	"testing"
	"time"
)

// Reproducties uit de review van 24-12-2026 (ChatGPT), na reparatie
// opgenomen als regressietests. Uitsluitend mocks en tijdelijke bestanden.
func auditFrame(payload ...byte) []byte {
	return append(append([]byte{0xFE, 0xFE, civCtl, civIC7300}, payload...), 0xFD)
}

func TestAuditCIvPTTUitVereistOK(t *testing.T) {
	for _, antwoord := range [][]byte{{0xFB}, {0xFA}, {0x15, 0x13, 0x00, 0x00}} {
		t.Run(hexBytes(antwoord), func(t *testing.T) {
			p := &nepPoort{antwoord: func([]byte) []byte { return auditFrame(antwoord...) }}
			rc := &RigCtl{rig: &icomRig{p: p, addr: civIC7300}, transmitting: true}
			rc.cfg.PTTMethod = "cat"
			err := rc.PTTUit()
			t.Logf("antwoord=%X, fout=%v, transmitting=%v", antwoord, err, rc.Transmitting())
			if antwoord[0] == 0xFB {
				if err != nil || rc.Transmitting() {
					t.Fatal("echte OK werd niet aanvaard")
				}
			} else if err == nil || !rc.Transmitting() {
				t.Fatal("geen OK ontvangen maar PTT-uit wordt als bevestigd beschouwd")
			}
		})
	}
}

func TestAuditIcomDataModeWeigering(t *testing.T) {
	p := &nepPoort{antwoord: func(cmd []byte) []byte {
		if len(cmd) > 4 && cmd[4] == 0x1A {
			return auditFrame(0xFA)
		}
		return auditFrame(0xFB)
	}}
	r := &icomRig{p: p, addr: civIC7300}
	if err := r.SetMode(true); err == nil {
		t.Fatal("USB-D geweigerd met FA; SetMode(true) retourneert toch nil")
	}
}

func TestAuditIcom9700DataModeUitFilter(t *testing.T) {
	p := &nepPoort{antwoord: func([]byte) []byte { return auditFrame(0xFB) }}
	r := &icomRig{p: p, addr: civIC9700}
	// Antwoordadres van deze mock eveneens op de IC-9700 zetten.
	p.antwoord = func([]byte) []byte {
		return []byte{0xFE, 0xFE, civCtl, civIC9700, 0xFB, 0xFD}
	}
	if err := r.SetMode(false); err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains([]byte(p.gestuurd()), []byte{0x1A, 0x06, 0x00, 0x00, 0xFD}) {
		t.Fatalf("DATA OFF vereist filterbyte 00 voor IC-9700; verzonden=%X", p.gestuurd())
	}
}

func TestAuditAudioWerkelijkOpenVoorPTT(t *testing.T) {
	n := &nepCATSet{}
	e := engineMetNepSet(t, n)
	_, err := e.zendVeilig(reviewControleUit{}, "", []float64{0}, make(chan struct{}), 0)
	if err == nil {
		t.Fatal("verwacht audiofout")
	}
	t.Logf("PTT-aan=%d, PTT-uit=%d, fout=%v", telLog(n, "ptt-aan"), telLog(n, "ptt-uit"), err)
	if telLog(n, "ptt-aan") != 0 {
		t.Fatal("PTT geactiveerd hoewel werkelijk openen van de audio faalt")
	}
}

func TestAuditLogfoutGeenSuccesmelding(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("USERPROFILE", tmp)
	t.Setenv("HOME", tmp)
	t.Setenv("APPDATA", tmp)
	t.Setenv("XDG_CONFIG_HOME", tmp)
	e := NewEngine(defaultConfig(), NewHub())
	e.gt = nil
	ch := make(chan []byte, 20)
	e.hub.clients[ch] = &hubKlant{stop: make(chan struct{})}
	pad := filepath.Join(docDir(), "koggechat_log.adi")
	if err := os.Mkdir(pad, 0755); err != nil {
		t.Fatal(err)
	}
	e.LogChat("PE1DEMO", "JO22", -8, -9, time.Now(), "20m", 14083000)
	for len(ch) > 0 {
		msg := <-ch
		if bytes.HasPrefix(msg, []byte("event: logged\n")) {
			t.Fatal("ADIF schrijven mislukt, maar logged-event meldt toch succes")
		}
	}
}

type auditOpenRig struct {
	*nepCATSet
	onClose atomic.Bool
}

func (n *auditOpenRig) PTT(on bool) error {
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.dicht {
		return errors.New("poort al gesloten")
	}
	n.ptt = on
	return nil
}

func (n *auditOpenRig) Close() error {
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.ptt {
		n.onClose.Store(true)
	}
	n.dicht = true
	return nil
}

func TestAuditPTTAanEnHeropenen(t *testing.T) {
	vorige := runtime.GOMAXPROCS(4)
	defer runtime.GOMAXPROCS(vorige)
	for i := 0; i < 20000; i++ {
		n := &auditOpenRig{nepCATSet: &nepCATSet{}}
		rc := &RigCtl{rig: n}
		rc.cfg.PTTMethod = "cat"
		begin, klaar := make(chan struct{}), make(chan struct{})
		go func() { <-begin; _ = rc.PTT(true); close(klaar) }()
		close(begin)
		runtime.Gosched()
		_ = rc.Open(*defaultConfig()) // protocol=none: opent geen echte poort
		<-klaar
		if n.onClose.Load() {
			t.Fatalf("ronde %d: CAT gesloten terwijl de gesimuleerde set nog zendt", i)
		}
	}
}
