// KOGGE Chat - chatmode voor de korte golf
// Copyright (c) 2026 Richard A. Hendriksen, PD3RAH
// Vrije software onder de MIT-licentie; zie het bestand LICENSE.

package main

import (
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"kogge/modem"
)

// nepLijn is een seriële poort waarvan alleen de stuurlijnen tellen.
type nepLijn struct{ rts, dtr atomic.Bool }

func (n *nepLijn) SetRTS(on bool) error        { n.rts.Store(on); return nil }
func (n *nepLijn) SetDTR(on bool) error        { n.dtr.Store(on); return nil }
func (n *nepLijn) Read([]byte) (int, error)    { return 0, errors.New("leeg") }
func (n *nepLijn) Write(b []byte) (int, error) { return len(b), nil }
func (n *nepLijn) Flush()                      {}
func (n *nepLijn) Close() error                { return nil }

// Wisselt de PTT-methode terwijl een PTT-aan op de lijn wacht, dan moet de
// nieuwe methode gelden: anders gaat de zender via CAT aan en via RTS "uit".
func TestPTTVolgtNieuweMethode(t *testing.T) {
	set, lijn := &nepCATSet{}, &nepLijn{}
	rc := &RigCtl{rig: set}
	rc.cfg.PTTMethod = "cat"
	rc.io.Lock() // zoals Open, of een meteruitvraag
	klaar := make(chan struct{})
	go func() { defer close(klaar); rc.PTT(true) }()
	time.Sleep(50 * time.Millisecond)
	rc.mu.Lock()
	rc.cfg.PTTMethod, rc.port = "rts", lijn
	rc.mu.Unlock()
	rc.io.Unlock()
	<-klaar
	if err := rc.PTTUit(); err != nil {
		t.Fatal(err)
	}
	if set.zendt() || lijn.rts.Load() {
		t.Fatalf("na PTT uit zendt de set nog (CAT %v, RTS %v), zendvlag %v", set.zendt(), lijn.rts.Load(), rc.Transmitting())
	}
}

// Een CQ die nog op een vrij kanaal wacht, vervalt met Stop.
func TestStopLaatWachtendeCQVervallen(t *testing.T) {
	e, c := kanaalProef(t, modem.ChatWide, 1000)
	if err := c.Beacon(); err != nil {
		t.Fatal(err)
	}
	nu := c.now()
	if s, _ := c.volgendeBurst(nu, true); s != nil {
		t.Fatal("zendt op een bezet kanaal")
	}
	e.Halt()
	if s, _ := c.volgendeBurst(nu+5, false); s != nil {
		t.Fatal("de CQ gaat na Stop alsnog uit")
	}
}

// Apparaat B neemt het over terwijl een burst van A loopt. Wordt A afgemeld,
// dan moet die burst stoppen.
func TestAfmeldenStoptEigenBurstNaOvername(t *testing.T) {
	e, a, _ := zendendeProef(t)
	eerste := a.Stand().Apparaten[0].ID
	if _, err := a.nieuweSessie("tweede"); err != nil {
		t.Fatal(err)
	}
	tweede := ""
	for _, s := range a.Stand().Apparaten {
		if s.ID != eerste {
			tweede = s.ID
		}
	}
	a.zetEigenaar(eerste)
	stop := make(chan struct{})
	e.mu.Lock()
	e.txStop, e.txDoor, e.transmitting = stop, eerste, true
	e.mu.Unlock()
	if !a.zetEigenaar(tweede) {
		t.Fatal("overname mislukt")
	}
	if err := a.afmelden(eerste); err != nil {
		t.Fatal(err)
	}
	select {
	case <-stop:
	default:
		t.Fatal("de uitzending van het afgemelde apparaat loopt door")
	}
}

// Een opening die nog klaarstond, mag een vrijgegeven poort niet weer bezetten.
func TestPoortVrijHoudtWachtendeOpeningTegen(t *testing.T) {
	e := engineMetNepSet(t, &nepCATSet{})
	gen := rigGen.Add(1)
	if ok, msg := e.maakPoortVrij(); !ok {
		t.Fatal(msg)
	}
	if rigGen.Load() == gen {
		t.Fatal("de wachtende opening is nog geldig en opent de poort weer")
	}
}

// verbindVoorProef brengt een verbinding met PE1DEMO tot stand, zonder audio.
func verbindVoorProef(t *testing.T, c *ChatEngine) {
	t.Helper()
	c.Connect("PE1DEMO", "JO21")
	c.mu.Lock()
	defer c.mu.Unlock()
	c.link.Tick(c.now(), false)
	for sess := 0; sess < 8; sess++ {
		h := modem.ChatHdr{Type: modem.TypeConnAck, From: modem.CallHash16("PE1DEMO"),
			To: modem.CallHash16(c.link.Cfg.MyCall), Sess: sess}
		c.link.OnBurst(&modem.ChatBurst{Hdr: h.Bits()}, c.now())
	}
	if c.link.State() != modem.StConnected {
		t.Fatal("geen verbinding")
	}
}

// Bij het intrekken van het zendrecht staat de afmelding (DISC) al klaar voordat
// de shack het zendrecht terugkrijgt. Anders kon in dat moment nog een bericht
// van het afgemelde apparaat uitgaan.
func TestAfmeldenLaatGeenBerichtDoor(t *testing.T) {
	e, a, _, _ := review36Proef(t)
	// het loslaten van de PTT duurt even, zodat deze test ertussen past
	e.rig.rig, e.rig.cfg.PTTMethod = &nepCATSet{vertraging: 60 * time.Millisecond}, "cat"
	e.mu.Lock()
	e.cfg.MyCall, e.cfg.MyGrid = "PA3TEST", "JO22"
	gen := e.haltGen
	e.mu.Unlock()
	review36Chat(e)
	verbindVoorProef(t, e.chat)
	if err := e.chat.SendText("dit mag niet meer uit"); err != nil {
		t.Fatal(err)
	}
	a.zetEigenaar(a.Stand().Apparaten[0].ID)
	a.mu.Lock()
	a.hartslag[a.eigenaar] = time.Now().Add(-time.Hour)
	a.mu.Unlock()
	klaar := make(chan struct{})
	go func() { defer close(klaar); a.controleerZendrecht() }()
	for {
		e.mu.Lock()
		nu := e.haltGen
		e.mu.Unlock()
		if nu != gen {
			break
		}
		time.Sleep(time.Millisecond)
	}
	// Halt is nu de PTT aan het loslaten. Het intrekken blijft daarna op
	// chat.mu staan, tot wij pttMu hebben.
	e.chat.mu.Lock()
	e.pttMu.Lock() // Halt is klaar, het zendrecht is nog niet terug
	e.chat.mu.Unlock()
	time.Sleep(50 * time.Millisecond)
	a.zetEigenaar("") // het moment waarop de shack het terugkrijgt
	s, _ := e.chat.volgendeBurst(e.chat.now()+30, false)
	st, _ := e.chat.Toestand()
	e.pttMu.Unlock()
	<-klaar
	if s == nil {
		t.Fatal("er ging geen afmelding uit")
	}
	if st != "vrij" {
		t.Fatalf("er ging geen afmelding maar een bericht uit (%s)", st)
	}
}
