// KOGGE Chat - chatmode voor de korte golf
// Copyright (c) 2026 Richard A. Hendriksen, PD3RAH
// Vrije software onder de MIT-licentie; zie het bestand LICENSE.

package main

// De bakenronde: om de zoveel minuten één korte burst met je roepnaam en
// locator, en daartussen gewoon luisteren. Wie je hoort meldt dat aan de
// kaart, en wat jij hoort meld je zelf. Zo vult de kaart zich vanzelf, ook
// als er niemand achter de set zit.
//
// Met meer dan één band in de ronde schakelt het programma telkens door naar
// de volgende: dat is wat het aardig maakt, want dan zie je op de kaart welke
// band op welk moment open is. De set moet dan wel aan CAT hangen.

import (
	"fmt"
	"strings"
	"sync"
	"time"
)

type Bakenronde struct {
	mu      sync.Mutex
	eng     *Engine
	aan     bool
	ev      time.Duration
	banden  []string
	volgend time.Time
	beurt   int    // welke band nu aan de beurt is
	laatste string // wat er als laatste gebeurd is, voor op het scherm
	aantal  int    // hoeveel bakens deze sessie
	stop    chan struct{}
}

func NewBakenronde(e *Engine) *Bakenronde {
	b := &Bakenronde{eng: e, ev: 10 * time.Minute, stop: make(chan struct{})}
	go b.lus()
	return b
}

// Zet stelt de ronde in. Een lege bandenlijst betekent: blijf op de band
// staan waar je nu staat.
func (b *Bakenronde) Zet(aan bool, minuten int, banden []string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if minuten < 2 {
		minuten = 2
	}
	if minuten > 120 {
		minuten = 120
	}
	nieuw := aan != b.aan || minuten != int(b.ev/time.Minute) || !gelijkeLijst(banden, b.banden)
	b.aan, b.ev, b.banden = aan, time.Duration(minuten)*time.Minute, banden
	if !aan {
		b.laatste = ""
		return
	}
	if nieuw {
		// meteen beginnen; wachten tot de eerste tien minuten om zijn is
		// alleen maar verwarrend als je net op "aan" hebt gedrukt
		b.volgend = time.Now().Add(5 * time.Second)
		b.beurt = 0
	}
}

// Stand vertelt wat de ronde aan het doen is.
func (b *Bakenronde) Stand() (aan bool, over int, band, laatste string, aantal int) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if !b.aan {
		return false, 0, "", "", b.aantal
	}
	o := int(time.Until(b.volgend).Seconds())
	if o < 0 {
		o = 0
	}
	nu := ""
	if len(b.banden) > 0 {
		nu = b.banden[b.beurt%len(b.banden)]
	}
	return true, o, nu, b.laatste, b.aantal
}

func (b *Bakenronde) Halt() {
	select {
	case <-b.stop:
	default:
		close(b.stop)
	}
}

func (b *Bakenronde) lus() {
	t := time.NewTicker(time.Second)
	defer t.Stop()
	for {
		select {
		case <-b.stop:
			return
		case <-t.C:
			b.beurtje()
		}
	}
}

// beurtje kijkt of het tijd is voor een baken en zendt er dan één uit.
func (b *Bakenronde) beurtje() {
	b.mu.Lock()
	if !b.aan || time.Now().Before(b.volgend) {
		b.mu.Unlock()
		return
	}
	banden := append([]string(nil), b.banden...)
	beurt := b.beurt
	ev := b.ev
	b.mu.Unlock()

	e := b.eng
	if e == nil || e.chat == nil {
		return
	}
	// niet tussendoor zenden: een lopend gesprek of een uitzending gaat voor
	e.mu.Lock()
	call := e.cfg.MyCall
	bezig := e.transmitting || e.tuning || e.zendLoopt
	e.mu.Unlock()
	if call == "" {
		b.meld("geen roepnaam ingevuld")
		b.plan(ev)
		return
	}
	if bezig || e.chat.Bezet() {
		return // zo meteen nog maar eens kijken
	}

	band := ""
	if len(banden) > 0 {
		band = banden[beurt%len(banden)]
		e.mu.Lock()
		huidig := e.cfg.Band
		e.mu.Unlock()
		if band != huidig {
			e.ZetBand(band)
			time.Sleep(2 * time.Second) // de set even de tijd geven
		}
	}
	if err := e.chat.Beacon(); err != nil {
		b.meld("baken mislukt: " + err.Error())
		b.plan(ev)
		return
	}
	b.mu.Lock()
	b.aantal++
	n := b.aantal
	b.beurt = beurt + 1
	b.mu.Unlock()
	waar := band
	if waar == "" {
		waar = "de huidige band"
	}
	b.meld(fmt.Sprintf("%s · baken %d op %s", time.Now().Format("15:04"), n, waar))
	b.plan(ev)
}

func (b *Bakenronde) plan(ev time.Duration) {
	b.mu.Lock()
	b.volgend = time.Now().Add(ev)
	b.mu.Unlock()
}

func (b *Bakenronde) meld(t string) {
	b.mu.Lock()
	b.laatste = t
	b.mu.Unlock()
}

func gelijkeLijst(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if !strings.EqualFold(a[i], b[i]) {
			return false
		}
	}
	return true
}
