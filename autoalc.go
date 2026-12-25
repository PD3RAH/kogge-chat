// KOGGE Chat - chatmode voor de korte golf
// Copyright (c) 2026 Richard A. Hendriksen, PD3RAH
// Vrije software onder de MIT-licentie; zie het bestand LICENSE.

package main

import (
	"fmt"
	"log"
	"math"
	"runtime/debug"
	"time"
)

// Automatische ALC-regeling.
//
// De ALC van de set is een terugregeling: krijgt hij meer audio aangeboden
// dan hij lineair kwijt kan, dan knijpt hij de versterking dicht. Bij een
// digitale mode wil je dat niet - het verbreedt je signaal en maakt het aan
// de andere kant juist slechter leesbaar. Het vermogen hoort met RF PWR
// geregeld te worden, niet met het audioniveau.
//
// Het goede niveau opzoeken is een kwestie van een paar keer zenden en
// terugdraaien. Dat kan het programma zelf doen: het leest de ALC-meter over
// CI-V en zet zijn eigen TX-schuif bij.
//
// Twee regels waar niet van afgeweken wordt:
//
//  1. Nooit bijregelen TIJDENS een burst. Een niveausprong halverwege geeft
//     een amplitudestap, en dat is precies de rommel in de band die we juist
//     willen vermijden. Er wordt gemeten tijdens, en bijgesteld erna.
//  2. Omlaag mag snel, omhoog gaat langzaam en alleen als de ALC een paar
//     uitzendingen achtereen helemaal stil bleef. Te hoog zitten is schadelijk
//     voor de band, te laag zitten kost alleen jezelf wat vermogen.
const (
	// alcDoel: streefwaarde in procenten van de ALC-schaal. Bewust laag: bij een
	// digitale mode hoort de ALC nauwelijks te bewegen. Moet onder de drempel
	// blijven waarop het scherm waarschuwt dat de ALC uitslaat (15 %, app.js),
	// anders roept het programma "fout" terwijl de regeling doet wat hij moet.
	alcDoel       = 10.0
	alcVeelTeHoog = 2.0  // factor boven het doel waarbij een grote stap mag
	alcStapGroot  = 0.70 // -3,1 dB
	alcStapKlein  = 0.85 // -1,4 dB
	alcStapOp     = 1.10 // +0,8 dB
	alcMinNiveau  = 0.05
	alcStilRondes = 2 // zo vaak stil voordat het niveau omhoog mag
	// Omhoog stappen mag alleen na een meting met genoeg uitlezingen; een
	// gemiste piek leest anders als ruimte.
	alcMinMetingenOp = 4

	// alcGeenVermogenBodem: zover mag de regeling zakken zolang de set geen
	// vermogen meldt. Daaronder houdt het op en krijgt de operator uitleg.
	alcGeenVermogenBodem = 0.25

	// alcMinVermogen: vanaf deze stand van de vermogensmeter (in procent van
	// de schaal) is een meting bruikbaar. Lager dan dit zegt de meter niets
	// meer: op een IC-7300 staat 2 watt van de honderd rond de twee procent,
	// en daaronder wijst de naald gewoon niet meer. Dat is geen storing maar
	// QRP.
	alcMinVermogen = 2.0
)

// alcRegeling houdt bij hoe vaak de ALC achtereen stil bleef.
type alcRegeling struct {
	stilTeller int
	laatste    time.Time
	gemeld     time.Time // wanneer er voor het laatst gemeld is dat meten niet lukte
}

// regelALC kijkt na een uitzending naar de gemeten ALC-piek en past zo nodig
// het zendniveau aan. Geeft terug of er iets veranderd is, plus een regel
// uitleg voor op het scherm.
//
// duur is de lengte van de uitzending; metingen is het aantal keren dat de
// ALC-meter tijdens die uitzending gelezen is.
func (a *alcRegeling) regel(niveau, piek, vermogen float64, metingen int, duur time.Duration) (nieuw float64, veranderd bool, uitleg string) {
	// Te kort of te weinig gemeten: dan zegt de piek niets. Bij een ACK van
	// nog geen drie seconden haal je hooguit een of twee metingen.
	if duur < 1500*time.Millisecond || metingen < 2 {
		return niveau, false, ""
	}
	// Meldde de set geen vermogen, dan is er niets zinnigs gemeten: de set
	// stond misschien niet op zenden, of de meters kwamen niet door. Een ALC
	// van nul betekent dan NIET dat er ruimte over is. Zonder deze controle
	// draait de regeling het zendniveau in zo'n geval omhoog, en dat is de
	// verkeerde kant op.
	// Meldt de set helemaal geen vermogen, dan is er niets zinnigs gemeten en
	// blijft het zendniveau waar het staat - in beide richtingen. Een hoge
	// ALC zonder vermogen is namelijk geen te hard uitgestuurde zender maar
	// een zender die niets uitstuurt: RF PWR op nul, de verkeerde uitgang, of
	// meters die niet doorkomen. Zonder deze rem draaide de regeling het
	// niveau rondje na rondje omlaag tot op de bodem, en dan is er helemaal
	// geen signaal meer.
	if vermogen < alcMinVermogen {
		a.stilTeller = 0
		if piek <= alcDoel {
			// Antwoordde de set wel op de metervraag, dan is er niets kapot:
			// bij heel laag vermogen blijven zowel de vermogens- als de
			// ALC-meter op nul staan. Er valt dan alleen niets te regelen.
			if metingen >= alcMinMetingenOp {
				return niveau, false, "qrp"
			}
			return niveau, false, "nietgemeten"
		}
		// Wel ALC, geen vermogen: terugregelen mag, want te veel ALC is
		// schadelijk, maar niet eindeloos. Komt er bij een kwart uitsturing
		// nog steeds geen vermogen, dan ligt het niet aan de uitsturing maar
		// aan de set (RF PWR op nul, verkeerde uitgang, geen antenne) en zou
		// doorregelen het signaal helemaal wegdraaien.
		if niveau <= alcGeenVermogenBodem {
			return niveau, false, "welalcgeenvermogen"
		}
	}
	switch {
	case piek > alcDoel*alcVeelTeHoog:
		a.stilTeller = 0
		nieuw = niveau * alcStapGroot
	case piek > alcDoel:
		a.stilTeller = 0
		nieuw = niveau * alcStapKlein
	case piek < alcDoel*0.35:
		// Omhoog alleen op een meting die stevig genoeg is. Met twee of drie
		// uitlezingen in een hele burst kun je de ALC-piek net gemist hebben,
		// en dan is "stil" geen bewijs van ruimte.
		if metingen < alcMinMetingenOp {
			return niveau, false, ""
		}
		a.stilTeller++
		if a.stilTeller < alcStilRondes || niveau >= 1 {
			return niveau, false, ""
		}
		a.stilTeller = 0
		nieuw = niveau * alcStapOp
	default:
		// precies goed: niets doen
		a.stilTeller = 0
		return niveau, false, ""
	}
	nieuw = math.Max(alcMinNiveau, math.Min(1, nieuw))
	// zolang de set geen vermogen meldt, niet door de bodem zakken
	if vermogen < alcMinVermogen {
		nieuw = math.Max(nieuw, alcGeenVermogenBodem)
	}
	if math.Abs(nieuw-niveau) < 0.004 {
		return niveau, false, ""
	}
	richting := "omlaag"
	if nieuw > niveau {
		richting = "omhoog"
	}
	a.laatste = time.Now()
	return nieuw, true, fmt.Sprintf("Auto-ALC: ALC was %.0f%%, zendniveau %s van %.0f%% naar %.0f%%",
		piek, richting, niveau*100, nieuw*100)
}

// regelALCNaBurst past het zendniveau aan op wat er tijdens de zojuist
// afgelopen uitzending aan ALC gemeten is.
func (e *Engine) regelALCNaBurst(duur time.Duration) {
	e.mu.Lock()
	aan, niveau := e.cfg.AutoALC, e.cfg.TxLevel
	e.mu.Unlock()
	if !aan || !e.rig.Live() {
		return
	}
	// Geeft het protocol geen ALC-meter, dan valt er niets te regelen. Dat is
	// geen storing maar een eigenschap van de set; eenmaal melden is genoeg.
	if !e.rig.KanALC() {
		e.zetALCInfo(e.vert("deze set geeft geen ALC-meter via CAT"))
		return
	}
	piek, vermogen, metingen := e.rig.ALCPiek()
	nieuw, veranderd, uitleg := e.alc.regel(niveau, piek, vermogen, metingen, duur)
	if uitleg == "qrp" {
		// niets aan de hand, alleen niets te regelen; één keer per kwartier
		// uitleggen is genoeg
		if time.Since(e.alc.gemeld) > 15*time.Minute {
			e.alc.gemeld = time.Now()
			e.setNotice("De set meldt bij dit vermogen geen meterstanden meer - dat hoort zo bij " +
				"QRP. Auto-ALC laat het zendniveau staan; regel je vermogen met RF PWR.")
		}
		e.zetALCInfo(e.vert("laag vermogen: niets te regelen"))
		return
	}
	if uitleg == "welalcgeenvermogen" {
		if time.Since(e.alc.gemeld) > time.Minute {
			e.alc.gemeld = time.Now()
			t := e.vert("De set krijgt wel audio (de ALC slaat uit) maar meldt geen vermogen.") + " "
			if pwr, ok := e.rig.RFVermogen(); ok {
				t += fmt.Sprintf(e.vert("RF PWR staat op %.0f%%."), pwr) + " "
				if pwr < 10 {
					t += e.vert("Draai die omhoog.") + " "
				} else {
					t += e.vert("Zit de antenne erop en staat de set op de juiste uitgang?") + " "
				}
			} else {
				t += e.vert("Staat RF PWR niet op nul, en zit de antenne erop?") + " "
			}
			e.setNotice(t + e.vert("Het zendniveau blijft zo staan."))
		}
		e.zetALCInfo(e.vert("wel ALC, geen vermogen"))
		return
	}
	if uitleg == "nietgemeten" {
		// hoogstens eens per minuut melden, anders wordt het geklaag
		if time.Since(e.alc.gemeld) > time.Minute {
			e.alc.gemeld = time.Now()
			e.setNotice("Auto-ALC kon niets meten: de set meldde geen vermogen tijdens " +
				"het zenden. Staat PTT op CAT en leest de set zijn meters uit?")
		}
		e.zetALCInfo(e.vert("niets gemeten: set meldde geen vermogen"))
		return
	}
	if !veranderd {
		// Onderscheid maken: op zijn plek, of wel ruimte maar niet verder
		// omhoog te regelen. "Goed" zeggen terwijl de ALC nul leest en het
		// niveau al vol open staat, is misleidend.
		switch {
		case piek < alcDoel*0.35 && niveau >= 1:
			e.zetALCInfo(fmt.Sprintf(e.vert("ALC %.0f%% — niveau staat al op 100%%; meer stuurspanning "+
				"moet uit de set komen (USB MOD Level)"), piek))
		case piek < alcDoel*0.35:
			e.zetALCInfo(fmt.Sprintf(e.vert("ALC %.0f%% — ruimte over, nog even aankijken"), piek))
		default:
			e.zetALCInfo(fmt.Sprintf(e.vert("ALC %.0f%% bij niveau %.0f%% — goed"), piek, niveau*100))
		}
		return
	}
	e.mu.Lock()
	e.cfg.TxLevel = nieuw
	e.alcInfo = fmt.Sprintf(tr(e.cfg.Taal, "ALC was %.0f%% → niveau naar %.0f%%"), piek, nieuw*100)
	cfg := *e.cfg
	e.mu.Unlock()
	e.bewaar(&cfg)
	e.setNotice(uitleg)
}

// StelALCIn zoekt het goede zendniveau op met een draaggolf, in stapjes:
// zenden, meten, bijstellen, opnieuw. Dat is wat je met de hand ook zou
// doen bij het afregelen, alleen dan in een paar seconden.
//
// De PTT blijft de hele tijd staan; alleen het niveau verandert tussen de
// stukjes door. Het is een draaggolf, geen data, dus daar zit niets mis mee.
func (e *Engine) StelALCIn() {
	e.mu.Lock()
	if e.transmitting || e.tuning || e.zendLoopt {
		e.mu.Unlock()
		return
	}
	if e.cfg.DemoMode {
		e.mu.Unlock()
		e.setNotice("Dit werkt alleen met een echte set, niet in demo-modus.")
		return
	}
	if !e.rig.KanALC() {
		e.mu.Unlock()
		e.setNotice("Deze set geeft geen ALC-meter via CAT. Stel het zendniveau met " +
			"de hand in: zo laag dat de ALC van de set net niet uitslaat.")
		return
	}
	e.tuning, e.zendLoopt = true, true
	stop := make(chan struct{})
	e.txStop = stop
	// meten op de plek waar KOGGE Chat werkelijk zendt (CQ-frequentie plus
	// ongeveer een halve signaalbreedte), niet op een vaste 1560 Hz: de
	// zendketen is niet op elke toonhoogte even vlak (review 25-12-2026)
	f := e.cfg.ChatFreq + 200
	if f < 300 || f > 2700 {
		f = e.cfg.TxFreq + 60
	}
	aout, dev := e.aout, e.cfg.AudioOut
	niveau := e.cfg.TxLevel
	e.mu.Unlock()

	if !e.rig.Live() {
		e.mu.Lock()
		e.tuning, e.zendLoopt = false, false
		if e.txStop == stop {
			e.txStop = nil
		}
		e.mu.Unlock()
		e.setNotice("Hiervoor moet de set via CAT verbonden zijn; de ALC-meter wordt uitgelezen.")
		return
	}

	go func() {
		defer func() {
			if r := recover(); r != nil {
				log.Printf("panic tijdens ALC-instellen: %v\n%s", r, debug.Stack())
				e.setNotice(fmt.Sprintf("Interne fout bij het instellen van de ALC: %v", r))
			}
			e.pttMu.Lock()
			e.pttUit()
			e.pttMu.Unlock()
			e.mu.Lock()
			e.tuning, e.zendLoopt = false, false
			if e.txStop == stop {
				e.txStop = nil
			}
			cfg := *e.cfg
			e.mu.Unlock()
			e.bewaar(&cfg)
		}()
		r := aout.Rate()
		const stukje = 1200 * time.Millisecond
		maak := func(lvl float64) []float64 {
			n := int(float64(r) * stukje.Seconds())
			x := make([]float64, n)
			for i := range x {
				x[i] = lvl * math.Sin(2*math.Pi*f*float64(i)/float64(r))
			}
			zachtInUit(x, r)
			return x
		}
		// eerst de audio-uitgang, dan pas de zender; en bij een PTT-fout
		// geen audio (de defer hierboven laat de PTT hoe dan ook los)
		// het eerste stuk echt openen vóór de PTT (review B1)
		var eerste speler
		if op, ok := aout.(uitgangOpener); ok {
			sp, err := op.Open(dev, maak(niveau))
			if err != nil {
				e.setNotice(audioFout(err).Error())
				return
			}
			eerste = sp
			defer func() {
				if eerste != nil {
					eerste.Sluit()
				}
			}()
		} else if err := controleerUitgang(aout, dev); err != nil {
			e.setNotice(audioFout(err).Error())
			return
		}
		if a := e.afstand; a != nil && !a.zendenToegestaan() {
			return
		}
		aan, pttErr := e.zetPTTAan(stop)
		if !aan {
			return
		}
		if pttErr != nil {
			e.setNotice("PTT aan niet gelukt: " + pttErr.Error())
			return
		}
		// zelfde voorlooptijd als bij chat en Tune (review 25-12-2026)
		select {
		case <-stop:
			return
		case <-time.After(pttVoorloop):
		}
		var reg alcRegeling
		for ronde := 1; ronde <= 8; ronde++ {
			select {
			case <-stop:
				return
			default:
			}
			e.rig.StartALCMeting()
			var err error
			if eerste != nil {
				err = eerste.Speel(stop)
				eerste.Sluit()
				eerste = nil
			} else {
				err = aout.Play(dev, maak(niveau), stop)
			}
			if err != nil {
				e.setNotice(audioFout(err).Error())
				return
			}
			piek, vermogen, metingen := e.rig.ALCPiek()
			if metingen < 2 {
				e.setNotice("De set antwoordt te traag om de ALC te kunnen meten.")
				return
			}
			if vermogen < 5 {
				e.setNotice("De set meldt geen vermogen tijdens het zenden, dus de ALC " +
					"is niet te beoordelen. Staat PTT op CAT, en komt er werkelijk audio " +
					"naar de set?")
				return
			}
			nw, veranderd, _ := reg.regel(niveau, piek, vermogen, metingen, stukje+time.Second)
			e.mu.Lock()
			e.cfg.TxLevel = nw
			e.mu.Unlock()
			if !veranderd {
				bij := ""
				if piek < 1 {
					bij = " De ALC blijft nu rustig, en dat is precies waar je hem wilt hebben."
				}
				e.setNotice(fmt.Sprintf(
					"Klaar: zendniveau %.0f%%, ALC %.0f%%.%s Zet je vermogen verder met RF PWR.",
					nw*100, piek, bij))
				return
			}
			e.setNotice(fmt.Sprintf("Bezig met instellen (%d): ALC %.0f%%, niveau %.0f%%",
				ronde, piek, nw*100))
			niveau = nw
		}
		e.setNotice(fmt.Sprintf("Gestopt na acht pogingen op %.0f%%. "+
			"Staat het USB-ingangsniveau van de set niet veel te hoog?", niveau*100))
	}()
}

// zetALCInfo onthoudt in één regel wat de regeling als laatste gedaan heeft,
// zodat je op het scherm kunt zien dat hij echt iets doet.
func (e *Engine) zetALCInfo(s string) {
	e.mu.Lock()
	e.alcInfo = s
	e.mu.Unlock()
}
