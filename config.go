// KOGGE Chat - chatmode voor de korte golf
// Copyright (c) 2026 Richard A. Hendriksen, PD3RAH
// Vrije software onder de MIT-licentie; zie het bestand LICENSE.

package main

import (
	"encoding/json"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
)

type Band struct {
	Name   string `json:"name"`
	DialHz int64  `json:"dialHz"`
}

type Config struct {
	MyCall string `json:"myCall"`
	MyGrid string `json:"myGrid"`
	// SetupDone staat op waar zodra de instelronde een keer doorlopen is.
	// Tot die tijd dwingt het programma die af: zonder roepnaam en zonder
	// gekozen set valt er niets te werken.
	SetupDone bool `json:"setupDone"`

	AudioIn  string `json:"audioIn"`
	AudioOut string `json:"audioOut"`

	RigModel    string `json:"rigModel"`
	MaxW        int    `json:"maxW"`        // grootste vermogen van de set in watt; 0 = volgens het model
	RigProtocol string `json:"rigProtocol"` // none, icom, kenwood, yaesu, yaesu-legacy, rigctld
	Port        string `json:"port"`
	Baud        int    `json:"baud"`
	StopBits    int    `json:"stopBits"`
	CIVAddr     int    `json:"civAddr"`
	YaesuDigits int    `json:"yaesuDigits"`
	PTTCmd      string `json:"pttCmd"`
	PTTMethod   string `json:"pttMethod"` // cat, rts, dtr, vox
	// Bron van de CAT-besturing: "civ" praat rechtstreeks CI-V met een Icom,
	// "rigctld" laat Hamlib het werk doen en ontsluit zo elke set die Hamlib
	// kent. Leeg of "none" betekent geen CAT.
	RigSource   string `json:"rigSource"`
	RigctldHost string `json:"rigctldHost"`
	RigctldPort int    `json:"rigctldPort"`
	PTTPort     string `json:"pttPort"`
	RigctldAddr string `json:"rigctldAddr"`
	DataMode    bool   `json:"dataMode"`
	SetMode     bool   `json:"setMode"`

	Band  string `json:"band"`
	Bands []Band `json:"bands"`
	// AutoProfile laat de modus de band volgen: smal op HF, breed op VHF en
	// UHF. Op HF levert smal ruim 4 dB op doordat hetzelfde vermogen in
	// minder bandbreedte zit; op 2 m en hoger is dat zelden nodig en weegt
	// de kortere uitzending zwaarder.
	AutoProfile bool `json:"autoProfile"`
	// Melden stuurt naar een KOGGE Spot-server door dat je zendt en welke
	// stations je hoort; daar komt de wereldkaart uit. Staat standaard
	// aan (3.6.0); de instelronde laat de keuze zien, en wie het uitzet, houdt
	// het uit.
	// Macros zijn de zinnen achter F1 tot en met F8. F1 en F2 doen iets
	// (CQ roepen, verbinden); de rest zet een zin in het invoerveld.
	Macros []MacroDef `json:"macros"`

	// UpdateKijken haalt eens per dag één klein bestandje van de website om
	// te zien of er een nieuwere versie is. Er gaat niets heen: geen
	// roepnaam, geen logboek, geen telling.
	UpdateKijken bool   `json:"updateKijken"`
	UpdateURL    string `json:"updateURL"`
	UpdateGezien string `json:"updateGezien"`
	NieuwsGezien string `json:"nieuwsGezien"` // deze versie is weggeklikt

	Melden      bool   `json:"melden"`
	MeldURL     string `json:"meldURL"`
	VolgBand    bool   `json:"volgBand"`    // bandknop volgt de knop van de set
	MeldSleutel string `json:"meldSleutel"` // alleen nodig als de server op slot staat
	// Logboek doorsturen. eQSL en QRZ gaan rechtstreeks over het net; LoTW
	// loopt via TQSL, want alleen dat programma kan met jouw certificaat
	// ondertekenen. Wachtwoorden staan hier gewoon leesbaar in het
	// instellingenbestand - net als bij de meeste logprogramma's.
	EQSLAan  bool   `json:"eqslAan"`
	EQSLCall string `json:"eqslCall"`
	EQSLPass string `json:"eqslPass"`
	EQSLNick string `json:"eqslNick"` // QTH-nickname van eQSL
	QRZAan   bool   `json:"qrzAan"`
	QRZKey   string `json:"qrzKey"`
	LoTWAan  bool   `json:"lotwAan"`
	TQSLPad  string `json:"tqslPad"`
	TQSLLoc  string `json:"tqslLoc"` // stationslocatie zoals in TQSL
	// GridTracker (en elk ander programma dat naar WSJT-X luistert) krijgt
	// dezelfde UDP-berichten als WSJT-X uitstuurt.
	GTAan   bool   `json:"gtAan"`
	GTHost  string `json:"gtHost"`
	GTPoort int    `json:"gtPoort"`
	GTMode  string `json:"gtMode"` // welke modusnaam in de berichten staat
	// Thema en Taal van de bediening. Taal: nl, en of de.
	Thema string `json:"thema"`
	Taal  string `json:"taal"`

	RxFreq   float64 `json:"rxFreq"`
	TxFreq   float64 `json:"txFreq"`
	TxLevel  float64 `json:"txLevel"`
	AutoALC  bool    `json:"autoALC"` // zendniveau zelf bijregelen op de ALC-meter
	TxEven   bool    `json:"txEven"`
	AutoSeq  bool    `json:"autoSeq"`
	Watchdog int     `json:"watchdog"` // minuten
	TuneSec  int     `json:"tuneSec"`  // zo lang zendt Tune hoogstens, in seconden
	HoldTx   bool    `json:"holdTx"`

	DemoMode bool `json:"demoMode"`
	// ToonActief: de lijst "Nu in de lucht" ophalen van de stationskaart
	ToonActief bool `json:"toonActief"`
	Blanker    bool `json:"blanker"`   // stoorpulsblanker
	Notch      bool `json:"notch"`     // automatische draaggolf-onderdrukking
	Averaging  bool `json:"averaging"` // herhaalde uitzendingen optellen

	// KOGGE-CHAT
	ChatFreq   float64 `json:"chatFreq"`   // audiofrequentie van de laagste toon
	ChatBeacon bool    `json:"chatBeacon"` // periodiek CQ uitzenden
	// Bakenronde: om de zoveel minuten één burst, eventueel elke keer op een
	// andere band, zodat de kaart laat zien welke band wanneer open is.
	BakenAan    bool     `json:"bakenAan"`
	BakenMin    int      `json:"bakenMin"`    // minuten tussen twee bakens
	BakenBanden []string `json:"bakenBanden"` // banden in de ronde; leeg = blijf staan
	ChatLevel   int      `json:"chatLevel"`   // -1 = snelheid automatisch
	ChatImg     int      `json:"chatImg"`     // standaard fotoformaat (index)
	ChatImgKB   int      `json:"chatImgKb"`   // bitbudget per foto (bytes)
	Mode        string   `json:"mode"`        // KOGGE-10 of KOGGE-15
}

// Voorstel-dialfrequenties (USB). Proefwaarden buiten de FT8/FT4/JS8-vensters;
// controleer het IARU-bandplan en pas aan in Instellingen > Banden.
// profielVoorBand kiest de modus die bij een frequentie hoort. De grens ligt
// op 30 MHz: daaronder is het korte golf met vervagingen en ruis, daarboven
// zijn de condities meestal zo veel beter dat snelheid verkiesbaar is.
func profielVoorBand(hz int64) string {
	switch {
	case hz > 0 && hz < 30000000:
		return "CHAT-N" // korte golf: vervagingen en ruis, gevoeligheid wint
	case hz < 300000000:
		return "CHAT-M" // 6 en 2 meter: flutter en scatter, iets robuusts helpt
	}
	return "CHAT-W" // 70 cm en hoger: meestal schone paden, dus snelheid
}

// defaultBands: dialfrequenties (USB) waarbij een KOGGE Chat-signaal in het
// smalbandige digimodegedeelte van het IARU Region 1-bandplan terechtkomt.
// Je zendt 1000 tot 1480 Hz boven de dialfrequentie, dus het signaal ligt
// ongeveer 1 kHz hoger dan wat hier staat. Controleer altijd je eigen
// nationale bandplan; deze waarden zijn een vertrekpunt en aan te passen in
// Instellingen > Banden.
func defaultBands() []Band {
	return []Band{
		{"160m", 1843000}, {"80m", 3581000}, {"60m", 5359000}, {"40m", 7051000},
		{"30m", 10133000}, {"20m", 14083000}, {"17m", 18097000}, {"15m", 21083000},
		{"12m", 24917000}, {"10m", 28083000}, {"6m", 50320000},
		// IC-9700: 2 m in het smalbandsegment 144,150-144,400 (CW/SSB/MGM),
		// ruim boven FT8 op 144,174. 70 cm in 432,000-432,100 (500 Hz, MGM),
		// vrij van het CW-activiteitspunt 432,050 en PSK31 op 432,088.
		// 23 cm bij het activiteitspunt voor smalbandige data, 1296,600.
		{"2m", 144180000}, {"70cm", 432070000}, {"23cm", 1296600000},
	}
}

// addMissingBands vult banden aan die in een ouder instellingenbestand nog
// ontbreken, zonder de eigen frequenties van de gebruiker te overschrijven.
func addMissingBands(cur []Band) []Band {
	have := map[string]bool{}
	for _, b := range cur {
		have[b.Name] = true
	}
	for _, d := range defaultBands() {
		if !have[d.Name] {
			cur = append(cur, d)
		}
	}
	sort.Slice(cur, func(i, j int) bool { return cur[i].DialHz < cur[j].DialHz })
	return cur
}

func defaultConfig() *Config {
	return &Config{
		MyCall: "", MyGrid: "",
		RigProtocol: "none", PTTMethod: "vox", Baud: 19200, StopBits: 1,
		RigSource: "civ", RigctldHost: "127.0.0.1", RigctldPort: 4532,
		UpdateKijken: true, UpdateURL: standaardUpdateURL, Macros: StandaardMacros(),
		CIVAddr: 0x94, YaesuDigits: 9, PTTCmd: "TX1;", RigctldAddr: "127.0.0.1:4532",
		DataMode: true, SetMode: true,
		Band: "20m", Bands: defaultBands(),
		RxFreq: 1500, TxFreq: 1500, TxLevel: 0.5, TxEven: false, AutoSeq: true, AutoALC: true,
		Watchdog: 6, TuneSec: standaardTuneSec, DemoMode: false, ToonActief: true, Melden: true, HoldTx: true, Mode: "CHAT-W", Blanker: true, Notch: true, Averaging: true,
		AutoProfile: true, VolgBand: true, Thema: "dag", Taal: "",
		MeldURL:  standaardMeldURL,
		ChatFreq: 1000, ChatLevel: -1, ChatImg: 1, ChatImgKB: 600,
	}
}

func appDir() string {
	var base string
	if runtime.GOOS == "windows" {
		base = os.Getenv("APPDATA")
	}
	if base == "" {
		base, _ = os.UserConfigDir()
	}
	d := filepath.Join(base, "KOGGEChat")
	os.MkdirAll(d, 0o755)
	return d
}

func docDir() string {
	home, _ := os.UserHomeDir()
	d := filepath.Join(home, "Documents", "KOGGE Chat")
	os.MkdirAll(d, 0o755)
	return d
}

// logboekPad is de plaats van het ADIF-logboek.
func logboekPad() string { return filepath.Join(docDir(), "koggechat_log.adi") }

var cfgMu sync.Mutex

// instellingenFout: melding voor het scherm als het bestand bij het starten
// beschadigd was; Engine.Start toont hem.
var instellingenFout string

func loadConfig() *Config {
	c := defaultConfig()
	b, err := os.ReadFile(filepath.Join(appDir(), "config.json"))
	if err == nil {
		if jerr := json.Unmarshal(b, c); jerr != nil {
			// Niet stil met standaardinstellingen verder: het bestand wordt
			// zo meteen of later overschreven (27-12-2026).
			log.Printf("instellingen lezen: %v", jerr)
			instellingenFout = "Het instellingenbestand was beschadigd. Kijk je instellingen na."
			if schrijfVeilig(filepath.Join(appDir(), "config-beschadigd.json"), b) == nil {
				instellingenFout = "Het instellingenbestand was beschadigd. Kijk je instellingen na; het oude bestand is bewaard als config-beschadigd.json."
			}
		}
	}
	// Het programma start altijd in de normale modus, met de echte set. De
	// demo zet je aan met de knop Demo bovenin; die keuze geldt alleen tot
	// het programma weer sluit.
	c.DemoMode = false
	if len(c.Macros) == 0 {
		c.Macros = StandaardMacros()
	} else {
		c.Macros = macrosOpruimen(c.Macros)
	}
	if len(c.Bands) == 0 {
		c.Bands = defaultBands()
	} else {
		c.Bands = addMissingBands(c.Bands)
	}
	if c.normalise() {
		// meteen terugschrijven, anders blijft er een onbruikbare
		// instelling in het bestand staan
		if err := saveConfig(c); err != nil {
			log.Printf("instellingen opslaan: %v", err)
		}
	}
	return c
}

// MacroDef is één functietoets: het opschrift op de knop, en wat hij doet.
type MacroDef struct {
	F   string `json:"f"`             // "F1" tot en met "F8"
	K   string `json:"k"`             // opschrift op de knop
	Act string `json:"act,omitempty"` // "cq" of "conn"; leeg = tekst
	Txt string `json:"txt,omitempty"` // de zin, met %C% %M% %L% %R% %S%
}

// StandaardMacros zijn de zinnen waarmee het programma begint. Ze noemen geen
// enkel station en geen enkele set bij naam: wat hier staat gaat over de
// lucht bij iedereen die het programma installeert.
func StandaardMacros() []MacroDef {
	return []MacroDef{
		{F: "F1", K: "CQ", Act: "cq"},
		{F: "F2", K: "Verbind", Act: "conn"},
		{F: "F3", K: "Groet", Txt: "Goedemiddag %C%, bedankt voor de verbinding. Hier %M% in %L%."},
		{F: "F4", K: "Rapport", Txt: "Je komt hier binnen met %R% dB. Hoe ben ik bij jou?"},
		{F: "F5", K: "QTH", Txt: "Mijn QTH is %L%. Hoe is het weer bij jou?"},
		{F: "F6", K: "Rig", Txt: "Mijn set is een %S%."},
		{F: "F7", K: "Set?", Txt: "Wat voor set en antenne gebruik je daar?"},
		{F: "F8", K: "73", Txt: "Bedankt voor het QSO %C%, 73 en tot ziens. %M% sluit af."},
	}
}

// f6Oud: de standaardzin van F6 tot en met 3.5.0
const f6Oud = "Mijn set en antenne staan nog niet ingevuld — zet ze in Instellingen, Toetsen."

// macrosOpruimen zorgt dat er precies acht toetsen zijn, in de goede volgorde
// en met de vaste rol van F1 en F2 op hun plek. Een bestand van de hand van
// een gebruiker mag immers van alles missen.
func macrosOpruimen(in []MacroDef) []MacroDef {
	std := StandaardMacros()
	uit := make([]MacroDef, len(std))
	copy(uit, std)
	for _, m := range in {
		for i := range uit {
			if uit[i].F != m.F {
				continue
			}
			if k := strings.TrimSpace(m.K); k != "" {
				uit[i].K = kortGenoeg(k, 12)
			}
			if uit[i].Act == "" {
				uit[i].Txt = kortGenoeg(strings.TrimSpace(m.Txt), 300)
				// de oude standaardzin van F6 vervangen door de nieuwe, die de
				// gekozen set zelf invult (3.5.1); eigen zinnen blijven staan
				if m.F == "F6" && uit[i].Txt == f6Oud {
					uit[i].Txt = std[i].Txt
				}
			}
		}
	}
	return uit
}

func kortGenoeg(s string, n int) string {
	r := []rune(s)
	if len(r) > n {
		return string(r[:n])
	}
	return s
}

// standaardUpdateURL wijst naar het versiebestand op de website van de modus.
const standaardUpdateURL = "https://koggemode.org/versie.json"

// saveConfig schrijft de instellingen weg. Eerst naar een tijdelijk bestand
// naast config.json, en pas als dat helemaal gelukt is wordt het oude
// vervangen. Een volle schijf of een stroomstoring halverwege laat zo nooit
// een half bestand achter; de fout komt terug zodat het scherm hem kan tonen.
func saveConfig(c *Config) error {
	cfgMu.Lock()
	defer cfgMu.Unlock()
	b, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	return schrijfVeilig(filepath.Join(appDir(), "config.json"), b)
}

// schrijfVeilig vervangt pad pas door de nieuwe inhoud als die volledig op
// schijf staat (tijdelijk bestand, Sync, dan hernoemen).
func schrijfVeilig(pad string, b []byte) error {
	f, err := os.CreateTemp(filepath.Dir(pad), filepath.Base(pad)+".*.tmp")
	if err != nil {
		return err
	}
	tmp := f.Name()
	_, err = f.Write(b)
	if err == nil {
		err = f.Sync()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Rename(tmp, pad)
	}
	if err != nil {
		os.Remove(tmp)
	}
	return err
}

// bewaar slaat de instellingen op en meldt het op het scherm als dat niet
// lukt: de wijziging werkt dan nu wel, maar is na een herstart weg.
func (e *Engine) bewaar(c *Config) error {
	err := saveConfig(c)
	if err != nil {
		e.setNotice("Instellingen konden niet worden opgeslagen: " + err.Error())
	}
	return err
}

func (c *Config) dialHz() int64 {
	for _, b := range c.Bands {
		if b.Name == c.Band {
			return b.DialHz
		}
	}
	return 14083000
}

// RigPreset vult protocol-instellingen in per model. Zo hoef je bij het
// instellen alleen merk en model te kiezen; de rest staat dan goed.
type RigPreset struct {
	Brand    string `json:"brand"`
	Model    string `json:"model"`
	Protocol string `json:"protocol"`
	Baud     int    `json:"baud"`
	StopBits int    `json:"stopBits"`
	CIV      int    `json:"civ,omitempty"`
	Digits   int    `json:"digits,omitempty"`
	PTTCmd   string `json:"pttCmd,omitempty"`
	DataMD   string `json:"dataMD,omitempty"` // modusnummer voor data (Kenwood-familie)
	ALC      bool   `json:"alc"`              // levert deze set een ALC-meter via CAT?
	Source   string `json:"source,omitempty"` // "rigctld" voor de Hamlib-ingang
	Note     string `json:"note,omitempty"`
}

// Standaardnotities, zodat ze niet bij elk model opnieuw uitgeschreven hoeven.
const (
	nIcom     = "Menu SET > Connectors > CI-V: CI-V USB Port = Unlink, CI-V USB Baud Rate gelijk aan hieronder, CI-V Transceive = OFF. Zet DATA MOD = USB en werk in USB-D."
	nYaesu    = "Zet in het menu de CAT-snelheid gelijk aan hieronder en CAT RTS uit als je PTT via CAT doet. Werk in DATA-USB."
	nYaesuOud = "CAT-snelheid staat in menu 14 (FT-817) of 19 (FT-857/897). Geen ALC-meter via CAT: het zendniveau stel je met de hand in. Werk in DIG, met DIG MODE op USER-U (niet PKT: dat is FM)."
	nKenwood  = "Zet de CAT-snelheid in het menu gelijk aan hieronder. Deze sets geven via CAT geen bruikbare ALC-meter; het zendniveau stel je met de hand in, of gebruik Hamlib."
	nHamlib   = "Voor elke set die Hamlib kent. Start rigctld met jouw model, bijvoorbeeld: rigctld -m 2037 -r COM5 -s 38400. KOGGE Chat praat dan met rigctld in plaats van rechtstreeks met de set."
)

var rigPresets = []RigPreset{
	// ---- Icom: rechtstreeks CI-V, met ALC-, vermogen- en stroommeter
	{"Icom", "IC-7300", "icom", 19200, 1, 0x94, 0, "", "", true, "", nIcom},
	{"Icom", "IC-9700", "icom", 19200, 1, 0xA2, 0, "", "", true, "", "2 m, 70 cm en 23 cm. " + nIcom + " Let op: de 9700 heeft per band een eigen DATA MOD en een eigen USB-ingangsniveau."},
	{"Icom", "IC-705", "icom", 19200, 1, 0xA4, 0, "", "", true, "", nIcom},
	{"Icom", "IC-7610", "icom", 19200, 1, 0x98, 0, "", "", true, "", nIcom},
	{"Icom", "IC-7100", "icom", 19200, 1, 0x88, 0, "", "", true, "", nIcom},
	{"Icom", "IC-7200", "icom", 19200, 1, 0x76, 0, "", "", true, "", nIcom},
	{"Icom", "IC-7410", "icom", 19200, 1, 0x80, 0, "", "", true, "", nIcom},
	{"Icom", "IC-7600", "icom", 19200, 1, 0x7A, 0, "", "", true, "", nIcom},
	{"Icom", "IC-7700", "icom", 19200, 1, 0x74, 0, "", "", true, "", nIcom},
	{"Icom", "IC-7851", "icom", 19200, 1, 0x8E, 0, "", "", true, "", nIcom},
	{"Icom", "IC-9100", "icom", 19200, 1, 0x7C, 0, "", "", true, "", nIcom},
	{"Icom", "IC-746 / IC-746PRO", "icom", 19200, 1, 0x56, 0, "", "", true, "", nIcom},
	{"Icom", "IC-756PRO III", "icom", 19200, 1, 0x6E, 0, "", "", true, "", nIcom},
	{"Icom", "IC-718", "icom", 9600, 1, 0x5E, 0, "", "", false, "", "Oudere set: wel CAT, geen bruikbare ALC-meter. " + nIcom},
	{"Icom", "IC-706MKIIG", "icom", 19200, 1, 0x58, 0, "", "", false, "", "Oudere set: wel CAT, geen bruikbare ALC-meter."},
	{"Icom", "Overige Icom (CI-V-adres zelf invullen)", "icom", 19200, 1, 0x94, 0, "", "", true, "", "Vul het CI-V-adres van jouw model in; dat staat in de handleiding bij CI-V Address. " + nIcom},

	// ---- Yaesu, nieuwe generatie: tekst-CAT met ALC-, vermogen- en stroommeter
	{"Yaesu", "FT-991 / FT-991A", "yaesu", 38400, 1, 0, 9, "", "", true, "", nYaesu},
	{"Yaesu", "FT-891", "yaesu", 38400, 1, 0, 9, "", "", true, "", nYaesu},
	{"Yaesu", "FT-710", "yaesu", 38400, 1, 0, 9, "", "", true, "", nYaesu},
	{"Yaesu", "FTDX10", "yaesu", 38400, 1, 0, 9, "", "", true, "", nYaesu},
	{"Yaesu", "FTDX101D / FTDX101MP", "yaesu", 38400, 1, 0, 9, "", "", true, "", nYaesu},
	{"Yaesu", "FTDX3000", "yaesu", 38400, 1, 0, 9, "", "", true, "", nYaesu},
	{"Yaesu", "FTDX1200", "yaesu", 38400, 1, 0, 9, "", "", true, "", nYaesu},
	{"Yaesu", "FT-950", "yaesu", 38400, 1, 0, 9, "", "", true, "", nYaesu},
	{"Yaesu", "FT-450D", "yaesu", 38400, 1, 0, 8, "", "", true, "", "FA heeft hier acht cijfers. " + nYaesu},
	// ---- Yaesu, oudere generatie: binaire CAT, geen ALC
	{"Yaesu", "FT-817 / FT-817ND", "yaesu-legacy", 38400, 2, 0, 0, "", "", false, "", nYaesuOud},
	{"Yaesu", "FT-857 / FT-857D", "yaesu-legacy", 38400, 2, 0, 0, "", "", false, "", nYaesuOud},
	{"Yaesu", "FT-897 / FT-897D", "yaesu-legacy", 38400, 2, 0, 0, "", "", false, "", nYaesuOud},

	// ---- Kenwood en wie dezelfde taal spreekt
	{"Kenwood", "TS-590S / TS-590SG", "kenwood", 115200, 1, 0, 0, "", "", false, "", nKenwood},
	{"Kenwood", "TS-890S", "kenwood", 115200, 1, 0, 0, "", "", false, "", nKenwood},
	{"Kenwood", "TS-990S", "kenwood", 115200, 1, 0, 0, "", "", false, "", nKenwood},
	{"Kenwood", "TS-480SAT / TS-480HX", "kenwood", 9600, 1, 0, 0, "", "", false, "", nKenwood},
	{"Kenwood", "TS-2000", "kenwood", 9600, 1, 0, 0, "", "", false, "", nKenwood},
	{"Kenwood", "TS-870S", "kenwood", 4800, 1, 0, 0, "", "", false, "", nKenwood},

	{"Elecraft", "K3 / K3S", "kenwood", 38400, 1, 0, 0, "", "6", false, "", "Elecraft spreekt de Kenwood-taal. DATA A = modus 6. " + nKenwood},
	{"Elecraft", "K4", "kenwood", 38400, 1, 0, 0, "", "6", false, "", "Elecraft spreekt de Kenwood-taal. " + nKenwood},
	{"Elecraft", "KX2 / KX3", "kenwood", 38400, 1, 0, 0, "", "6", false, "", "Elecraft spreekt de Kenwood-taal. DATA A = modus 6. " + nKenwood},

	// MD9 = DIGU bij SmartSDR CAT. Met gewoon USB (MD2) zet een PGXL-eindtrap
	// zich in klasse AAB en gaat MEffA uit; met DIGU blijft hij in AB.
	{"FlexRadio", "FLEX-6000-serie (SmartSDR CAT)", "kenwood", 9600, 1, 0, 0, "", "9", false, "", "SmartSDR maakt zelf een virtuele COM-poort die de Kenwood-taal spreekt; kies die poort hier. KOGGE zet de set in DIGU."},

	{"Xiegu", "G90", "icom", 19200, 1, 0x70, 0, "", "", false, "", "Xiegu praat CI-V met adres 70. Geen ALC-meter."},
	{"Xiegu", "X6100 / X6200", "icom", 19200, 1, 0x70, 0, "", "", false, "", "Xiegu praat CI-V met adres 70. Geen ALC-meter."},

	// ---- Alles wat hier niet bij staat
	{"Hamlib", "Elke andere set via rigctld", "icom", 0, 1, 0, 0, "", "", true, "rigctld", nHamlib},
	{"Overig", "Geen CAT (VOX / handmatig)", "none", 0, 1, 0, 0, "", "", false, "", "Zet de frequentie zelf; PTT via VOX of via RTS/DTR op een COM-poort."},
}

// presetVoor zoekt de voorinstelling van een model op. Onbekend model: een
// lege voorinstelling, zodat de aanroeper gewoon de losse instellingen gebruikt.
func presetVoor(model string) RigPreset {
	for _, p := range rigPresets {
		if p.Model == model {
			return p
		}
	}
	return RigPreset{}
}

// normalise repareert instellingen die niet (meer) kunnen kloppen.
//
// De modus moet een chatprofiel zijn. Stond er iets anders — bijvoorbeeld een
// modusnaam uit het grote KOGGE-programma, of een oud instellingenbestand —
// dan sloeg het programma de hele chatlaag over en gebeurde er bij CQ niets.
func (c *Config) normalise() bool {
	changed := false
	// Tune: een oud bestand kent dit veld niet (0) -> standaard; anders
	// binnen 3 s en 2 min houden
	if t := clampTuneSec(c.TuneSec); t != c.TuneSec {
		c.TuneSec, changed = t, true
	}
	if c.MeldURL == "" || oudMeldadres(c.MeldURL) {
		c.MeldURL, changed = standaardMeldURL, true
	}
	if !IsChatMode(c.Mode) {
		c.Mode, changed = "CHAT-W", true
	}
	if c.ChatFreq < 300 || c.ChatFreq > 2400 {
		c.ChatFreq, changed = 1000, true
	}
	if c.BakenMin <= 0 {
		c.BakenMin, changed = 10, true
	}
	if c.GTHost == "" {
		c.GTHost, changed = "127.0.0.1", true
	}
	if c.GTPoort <= 0 || c.GTPoort > 65535 {
		c.GTPoort, changed = 2237, true
	}
	if c.GTMode == "" {
		c.GTMode, changed = "KOGGE", true
	}
	return changed
}

// IsChatMode geeft aan of de modusnaam een KOGGE-CHAT-profiel is.
func IsChatMode(name string) bool {
	return len(name) >= 4 && name[:4] == "CHAT"
}

// standaardMeldURL is het meldpunt van de wereldkaart op koggemode.org.
// Alleen de tests veranderen hem, zodat die nooit echt iets melden.
var standaardMeldURL = "https://koggemode.org/spot/spot.php"

// oudMeldadres herkent het meldpunt uit de proeftijd op pd3rah.nl. Dat
// draait een oudere versie zonder handdruk en geeft 401; wie het nog in zijn
// instellingen heeft staan, gaat vanzelf over op het adres van koggemode.org.
func oudMeldadres(u string) bool {
	u = strings.ToLower(u)
	return strings.Contains(u, "kogge.pd3rah.nl") || strings.Contains(u, "pd3rah.nl/spots/")
}

// maxWatt: het maximale vermogen van de set, zoals ingevuld of volgens het model.
func (c Config) maxWatt() int {
	if c.MaxW > 0 {
		return c.MaxW
	}
	return maxWattVan(c.RigModel)
}

// maxWattOp: het maximale vermogen op deze frequentie. De IC-9700 haalt niet
// op elke band hetzelfde: 100 W op 2 m, 75 W op 70 cm, 10 W op 23 cm
// (review 25-12-2026). Een zelf ingevuld maximum gaat altijd voor.
func (c Config) maxWattOp(hz int64) int {
	if c.MaxW > 0 || c.RigModel != "IC-9700" {
		return c.maxWatt()
	}
	switch {
	case hz >= 1_000_000_000:
		return 10
	case hz >= 400_000_000:
		return 75
	}
	return 100
}

// standaardTuneSec: zo lang zendt Tune als er niets is ingesteld.
const standaardTuneSec = 15

func clampTuneSec(s int) int {
	switch {
	case s <= 0:
		return standaardTuneSec
	case s < 3:
		return 3
	case s > 120:
		return 120
	}
	return s
}
