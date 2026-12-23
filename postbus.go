// KOGGE Chat - chatmode voor de korte golf
// Copyright (c) 2026 Richard A. Hendriksen, PD3RAH
// Vrije software onder de MIT-licentie; zie het bestand LICENSE.

package main

// De postbus: een bericht achterlaten voor een station dat nu niet in de
// lucht is. Het programma onthoudt het, luistert verder, en zodra die
// roepnaam voorbijkomt maakt het zelf verbinding, levert het af en verbreekt
// het weer. Zo hoef je niet tegelijk aan de set te zitten - wat op de korte
// golf nu juist zelden lukt.
//
// Het bericht blijft een week staan; daarna vervalt het. Alles ligt in
// postbus.json in de instellingenmap, dus het overleeft een herstart.

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const (
	postMaxItems  = 50
	postVervalt   = 7 * 24 * time.Hour
	postMaxPoging = 20
	postWachtNa   = 3 * time.Minute // na een mislukte poging even niet opnieuw
)

type PostItem struct {
	ID       int    `json:"id"`
	Aan      string `json:"aan"`
	Tekst    string `json:"tekst"`
	Gemaakt  int64  `json:"gemaakt"`
	Status   string `json:"status"` // wacht, bezig, afgeleverd, verlopen, gestopt
	Pogingen int    `json:"pogingen"`
	Laatste  string `json:"laatste"`
	Af       int64  `json:"af"`
	volgende time.Time
}

type Postbus struct {
	mu      sync.Mutex
	eng     *Engine
	pad     string
	items   []*PostItem
	nr      int
	bezig   *PostItem
	gezet   bool      // het bericht is al klaargezet op de verbinding
	seq     int       // volgnummer van dat bericht in de chat (zie Afgeleverd)
	sinds   time.Time // wanneer de poging begon
	stop    chan struct{}
	laatste string
}

func NewPostbus(e *Engine) *Postbus {
	p := &Postbus{eng: e, pad: filepath.Join(appDir(), "postbus.json"), stop: make(chan struct{})}
	p.laad()
	go p.lus()
	return p
}

// ---------------------------------------------------------------- bewaren

func (p *Postbus) laad() {
	ruw, err := os.ReadFile(p.pad)
	if err != nil {
		return
	}
	var items []*PostItem
	if json.Unmarshal(ruw, &items) != nil {
		return
	}
	p.items = items
	for _, it := range items {
		if it.ID > p.nr {
			p.nr = it.ID
		}
		if it.Status == "bezig" {
			it.Status = "wacht" // onderweg afgebroken door een herstart
		}
	}
}

// bewaarLocked schrijft de postbus weg, in één keer (tijdelijk bestand, dan
// hernoemen). Lukt dat niet, dan een melding: de berichten staan nu wel klaar,
// maar zijn na een herstart weg.
func (p *Postbus) bewaarLocked() {
	ruw, err := json.MarshalIndent(p.items, "", "  ")
	if err == nil {
		err = schrijfVeilig(p.pad, ruw)
	}
	if err != nil {
		log.Printf("postbus opslaan: %v", err)
		if p.eng != nil {
			// niet onder p.mu op de hub wachten
			go p.eng.setNotice("De postbus kon niet worden opgeslagen: " + err.Error())
		}
	}
}

// ---------------------------------------------------------------- bediening

// Zet legt een bericht klaar voor een station.
func (p *Postbus) Zet(aan, tekst string) (*PostItem, error) {
	aan = strings.ToUpper(strings.TrimSpace(aan))
	tekst = strings.TrimSpace(tekst)
	if aan == "" {
		return nil, errVriendelijk("voor wie is het bericht?")
	}
	if tekst == "" {
		return nil, errVriendelijk("er staat nog niets in het bericht")
	}
	// 300 tekens, niet bytes: anders kan er een half teken (é, ü) achter blijven
	tekst = kortGenoeg(tekst, 300)
	p.mu.Lock()
	defer p.mu.Unlock()
	if len(p.items) >= postMaxItems {
		return nil, errVriendelijk("de postbus zit vol; ruim eerst wat op")
	}
	p.nr++
	it := &PostItem{ID: p.nr, Aan: aan, Tekst: tekst, Gemaakt: time.Now().Unix(), Status: "wacht"}
	p.items = append(p.items, it)
	p.bewaarLocked()
	return it, nil
}

// errPostOnderweg: het bericht staat al op de verbinding en gaat de lucht in;
// weghalen uit de postbus zou dat niet meer tegenhouden.
var errPostOnderweg = errors.New("Dit bericht wordt nu verstuurd en kan niet meer worden tegengehouden. Druk op Verbreken als je de verbinding wilt beëindigen.")

// Weg haalt een bericht uit de postbus. Is de postbus voor dit bericht nog
// een verbinding aan het opzetten, dan wordt die afgebroken. Staat het
// bericht al op de verbinding, dan kan het niet meer weg.
func (p *Postbus) Weg(id int) error {
	p.mu.Lock()
	var afbreken string
	for i, it := range p.items {
		if it.ID != id {
			continue
		}
		if p.bezig == it {
			if p.gezet {
				p.mu.Unlock()
				return errPostOnderweg
			}
			p.bezig, p.gezet = nil, false
			afbreken = it.Aan
		}
		p.items = append(p.items[:i], p.items[i+1:]...)
		p.bewaarLocked()
		break
	}
	p.mu.Unlock()
	// de verbinding die de postbus voor dit bericht aan het opzetten was
	if afbreken != "" && p.eng != nil && p.eng.chat != nil {
		if _, peer := p.eng.chat.Toestand(); strings.EqualFold(peer, afbreken) {
			p.eng.chat.Disconnect()
		}
	}
	return nil
}

// Lijst geeft alles wat er in de postbus ligt, nieuwste eerst.
func (p *Postbus) Lijst() []PostItem {
	p.mu.Lock()
	defer p.mu.Unlock()
	out := make([]PostItem, 0, len(p.items))
	for i := len(p.items) - 1; i >= 0; i-- {
		out = append(out, *p.items[i])
	}
	return out
}

// Wachtend telt wat er nog weg moet, voor op het scherm.
func (p *Postbus) Wachtend() (int, string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	n := 0
	for _, it := range p.items {
		if it.Status == "wacht" || it.Status == "bezig" {
			n++
		}
	}
	return n, p.laatste
}

func (p *Postbus) Halt() {
	select {
	case <-p.stop:
	default:
		close(p.stop)
	}
}

// Afgeleverd wordt door de chatmotor aangeroepen zodra het tegenstation de
// ontvangst van ons bericht bevestigd heeft.
func (p *Postbus) Afgeleverd(seq int) {
	p.mu.Lock()
	it := p.bezig
	if it == nil || !p.gezet || seq != p.seq {
		p.mu.Unlock()
		return
	}
	it.Status, it.Af = "afgeleverd", time.Now().Unix()
	it.Laatste = "afgeleverd om " + time.Now().Format("15:04")
	p.laatste = fmt.Sprintf("%s: bericht afgeleverd bij %s", time.Now().Format("15:04"), it.Aan)
	p.bezig, p.gezet = nil, false
	p.bewaarLocked()
	p.mu.Unlock()
	// netjes afsluiten; het station weet nu wat het weten moest
	if p.eng != nil && p.eng.chat != nil {
		p.eng.chat.Disconnect()
	}
}

// ---------------------------------------------------------------- de lus

func (p *Postbus) lus() {
	t := time.NewTicker(2 * time.Second)
	defer t.Stop()
	for {
		select {
		case <-p.stop:
			return
		case <-t.C:
			p.beurt()
		}
	}
}

func (p *Postbus) beurt() {
	e := p.eng
	if e == nil || e.chat == nil {
		return
	}
	p.verlopen()

	p.mu.Lock()
	bezig, gezet, sinds := p.bezig, p.gezet, p.sinds
	p.mu.Unlock()

	// loopt er een aflevering? dan die afmaken
	if bezig != nil {
		staat, peer := e.chat.Toestand()
		switch {
		case staat == "verbonden" && strings.EqualFold(peer, bezig.Aan) && !gezet:
			// eerst vastleggen dat het bericht de deur uitgaat, en alleen als
			// het intussen niet is weggehaald; Weg ziet dan dat het te laat is
			p.mu.Lock()
			if p.bezig != bezig {
				p.mu.Unlock()
				return
			}
			p.gezet = true
			p.mu.Unlock()
			seq, err := e.chat.SendTextSeq(bezig.Tekst)
			if err == nil {
				p.mu.Lock()
				p.seq = seq
				p.mu.Unlock()
			}
			if err != nil {
				p.mu.Lock()
				if p.bezig == bezig {
					p.gezet = false
				}
				p.mu.Unlock()
				p.misluk(bezig, "versturen lukte niet: "+err.Error())
				return
			}
			p.mu.Lock()
			p.laatste = fmt.Sprintf("%s: bericht onderweg naar %s", time.Now().Format("15:04"), bezig.Aan)
			p.mu.Unlock()
		case staat == "vrij" && time.Since(sinds) > 20*time.Second:
			// verbinding kwam niet tot stand of viel weg voordat het af was
			p.misluk(bezig, "geen verbinding gekregen")
		case time.Since(sinds) > 8*time.Minute:
			p.misluk(bezig, "het duurde te lang")
			e.chat.Disconnect()
		}
		return
	}

	// niets onderweg: is er een bericht waarvan het station nu te horen is?
	staat, _ := e.chat.Toestand()
	if staat != "vrij" {
		return
	}
	e.mu.Lock()
	bakenBezig := e.baken != nil && e.transmitting
	e.mu.Unlock()
	if bakenBezig {
		return
	}
	gehoord := e.chat.GehoordNu(15 * time.Minute)
	p.mu.Lock()
	var kies *PostItem
	for _, it := range p.items {
		if it.Status != "wacht" || time.Now().Before(it.volgende) {
			continue
		}
		if _, ok := gehoord[strings.ToUpper(it.Aan)]; ok {
			kies = it
			break
		}
	}
	if kies == nil {
		p.mu.Unlock()
		return
	}
	kies.Status, kies.Pogingen = "bezig", kies.Pogingen+1
	kies.Laatste = fmt.Sprintf("poging %d om %s", kies.Pogingen, time.Now().Format("15:04"))
	p.bezig, p.gezet, p.sinds = kies, false, time.Now()
	p.laatste = fmt.Sprintf("%s: %s gehoord, verbinding opzetten", time.Now().Format("15:04"), kies.Aan)
	p.bewaarLocked()
	call := kies.Aan
	p.mu.Unlock()

	e.chat.Connect(call, "")
}

// misluk zet een poging terug op "wacht", of geeft het op na te veel keer.
func (p *Postbus) misluk(it *PostItem, waarom string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.bezig == it {
		p.bezig, p.gezet = nil, false
	}
	it.Laatste = waarom
	if it.Pogingen >= postMaxPoging {
		it.Status = "gestopt"
		p.laatste = fmt.Sprintf("%s: opgegeven voor %s (%s)", time.Now().Format("15:04"), it.Aan, waarom)
	} else {
		it.Status = "wacht"
		it.volgende = time.Now().Add(postWachtNa)
		p.laatste = fmt.Sprintf("%s: %s - later opnieuw", time.Now().Format("15:04"), waarom)
	}
	p.bewaarLocked()
}

// verlopen ruimt berichten op die te lang blijven liggen.
func (p *Postbus) verlopen() {
	p.mu.Lock()
	defer p.mu.Unlock()
	nu := time.Now()
	veranderd := false
	for _, it := range p.items {
		if it.Status == "wacht" && nu.Sub(time.Unix(it.Gemaakt, 0)) > postVervalt {
			it.Status, it.Laatste = "verlopen", "een week blijven liggen"
			veranderd = true
		}
	}
	if veranderd {
		p.bewaarLocked()
	}
}
