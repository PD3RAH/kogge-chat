// KOGGE Chat - chatmode voor de korte golf
// Copyright (c) 2026 Richard A. Hendriksen, PD3RAH
// Vrije software onder de MIT-licentie; zie het bestand LICENSE.

package main

import (
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"
)

// Port is een seriële poort (of test-dubbel).
type Port interface {
	Read(p []byte) (int, error) // retourneert (0,nil) na korte timeout
	Write(p []byte) (int, error)
	SetRTS(bool) error
	SetDTR(bool) error
	Flush()
	Close() error
}

// Rig is een CAT-protocol.
type Rig interface {
	SetFreq(hz int64) error
	GetFreq() (int64, error)
	SetMode(data bool) error
	PTT(on bool) error
	Meters() (Meters, error)
	MeterSet(tx bool) (Meters, error)
	Close() error
}

// errMeterGestopt: een meteruitvraag die is overgeslagen omdat een
// PTT-opdracht voorgaat of de set niet meer antwoordt.
var errMeterGestopt = errors.New("meteruitvraag gestopt")

// Meters zijn de meterstanden die de transceiver zelf meldt.
type Meters struct {
	S     float64 // S-eenheden, 9 = S9; daarboven telt Over door
	Over  float64 // dB boven S9
	PO    float64 // uitgangsvermogen in procenten
	SWR   float64 // staandegolfverhouding, 1.0 = perfect
	ALC   float64 // ALC in procenten
	Id    float64 // stroom in ampère
	IdMax float64 // bovenkant van de stroommeter van dit model
	Vd    float64 // voedingsspanning in volt
	OK    bool
	// ALCOK: de ALC-meter is deze keer echt gelezen. Een set die de meter
	// niet geeft, of een vraag die mislukt, laat ALC op nul staan; zonder
	// deze vlag las de automatische niveauregeling dat als "ALC rustig" en
	// draaide het zendniveau omhoog (review 23-12-2026).
	ALCOK bool
}

// interp zet een rauwe Icom-meterwaarde (0..255) om via een ijktabel.
func interp(v float64, pts [][2]float64) float64 {
	if v <= pts[0][0] {
		return pts[0][1]
	}
	for i := 1; i < len(pts); i++ {
		if v <= pts[i][0] {
			a, b := pts[i-1], pts[i]
			if b[0] == a[0] {
				return b[1]
			}
			return a[1] + (b[1]-a[1])*(v-a[0])/(b[0]-a[0])
		}
	}
	last, prev := pts[len(pts)-1], pts[len(pts)-2]
	return last[1] + (last[1]-prev[1])*(v-last[0])/(last[0]-prev[0])
}

// readUntil leest tot terminator of timeout.
func readUntil(p Port, term byte, timeout time.Duration) ([]byte, error) {
	var out []byte
	buf := make([]byte, 1) // byte voor byte: niets na de terminator weggooien
	dl := time.Now().Add(timeout)
	for time.Now().Before(dl) {
		n, err := p.Read(buf)
		if err != nil {
			return out, err
		}
		for i := 0; i < n; i++ {
			out = append(out, buf[i])
			if buf[i] == term {
				return out, nil
			}
		}
		if n == 0 {
			time.Sleep(5 * time.Millisecond)
		}
	}
	return out, errors.New("time-out: geen antwoord van transceiver")
}

// ------------------------------------------------------------ Kenwood/Elecraft & Yaesu ASCII

// ------------------------------------------------------------ Icom CI-V

type icomRig struct {
	p    Port
	addr byte
	// afbreken: zegt of er een PTT-opdracht wacht; dan stopt de rij
	// meteruitvragen tussen twee vragen in (zie RigCtl.zetAfbreken)
	afbreken func() bool
}

func (r *icomRig) zetAfbreken(f func() bool) { r.afbreken = f }

const civCtl = 0xE0

// CI-V-adressen waaraan het model te herkennen is.
const (
	civIC7300 = 0x94
	civIC9700 = 0xA2
)

// idIjk geeft de ijkpunten van de stroommeter. Die verschillen per model: de
// IC-7300 leest tot 25 A (97=10 A), de IC-9700 tot 20 A (121=10 A). Met de
// verkeerde tabel leest de stroom er ruim een derde naast.
func (r *icomRig) idIjk() ([][2]float64, float64) {
	if r.addr == civIC9700 {
		return [][2]float64{{0, 0}, {121, 10}, {241, 20}}, 20
	}
	return [][2]float64{{0, 0}, {97, 10}, {146, 15}, {241, 25}}, 25
}

func (r *icomRig) send(payload ...byte) error {
	f := append([]byte{0xFE, 0xFE, r.addr, civCtl}, payload...)
	f = append(f, 0xFD)
	_, err := r.p.Write(f)
	return err
}

// readFrame leest CI-V-frames en slaat echo's (van de pc) over.
func (r *icomRig) readFrame(timeout time.Duration) ([]byte, error) {
	dl := time.Now().Add(timeout)
	for time.Now().Before(dl) {
		b, err := readUntil(r.p, 0xFD, time.Until(dl))
		if err != nil {
			return nil, err
		}
		i := strings.LastIndex(string(b), "\xFE\xFE")
		if i < 0 || len(b) < i+5 {
			continue
		}
		f := b[i+2:]
		if f[0] == civCtl && f[1] == r.addr {
			return f[2 : len(f)-1], nil // cmd + data
		}
	}
	return nil, errors.New("time-out CI-V")
}

// weigering: de set antwoordt met NG op een commando. Bij een frequentie
// betekent dat bijna altijd dat die band niet op deze transceiver zit.
type weigering struct{ cmd string }

func (w weigering) Error() string {
	return "transceiver weigert commando " + w.cmd + " (NG)"
}

// wachtOp stuurt een commando en leest antwoorden tot er één komt dat past.
// Een laat antwoord op een eerdere vraag (bijvoorbeeld een meterstand die
// net na de time-out binnenkwam) wordt overgeslagen in plaats van als
// antwoord op dit commando te gelden (review 24-12-2026, drie reviewers).
func (r *icomRig) wachtOp(past func(f []byte) bool, payload ...byte) ([]byte, error) {
	r.p.Flush()
	if err := r.send(payload...); err != nil {
		return nil, err
	}
	dl := time.Now().Add(500 * time.Millisecond)
	for {
		over := time.Until(dl)
		if over <= 0 {
			return nil, errors.New("time-out CI-V")
		}
		f, err := r.readFrame(over)
		if err != nil {
			return nil, err
		}
		if len(f) == 1 && f[0] == 0xFA {
			// erbij zetten wélk commando geweigerd is; anders is er niets mee
			// te beginnen als het één keer per start voorbijkomt
			return f, weigering{cmd: hexBytes(payload)}
		}
		if past(f) {
			return f, nil
		}
	}
}

// do: een vraag. Het antwoord begint met hetzelfde commando (en subcommando).
func (r *icomRig) do(payload ...byte) ([]byte, error) {
	return r.wachtOp(func(f []byte) bool {
		if len(f) == 0 || f[0] != payload[0] {
			return false
		}
		return len(payload) < 2 || (len(f) >= 2 && f[1] == payload[1])
	}, payload...)
}

// zet: een opdracht. Alleen OK (FB) telt als uitgevoerd.
func (r *icomRig) zet(payload ...byte) error {
	_, err := r.wachtOp(func(f []byte) bool { return len(f) == 1 && f[0] == 0xFB }, payload...)
	return err
}

func toBCDle(v int64, n int) []byte {
	out := make([]byte, n)
	for i := 0; i < n; i++ {
		lo := v % 10
		v /= 10
		hi := v % 10
		v /= 10
		out[i] = byte(hi<<4 | lo)
	}
	return out
}

func fromBCDle(b []byte) int64 {
	var v, mul int64 = 0, 1
	for _, x := range b {
		v += int64(x&0x0F) * mul
		mul *= 10
		v += int64(x>>4) * mul
		mul *= 10
	}
	return v
}

func (r *icomRig) SetFreq(hz int64) error {
	return r.zet(append([]byte{0x05}, toBCDle(hz, 5)...)...)
}

func (r *icomRig) GetFreq() (int64, error) {
	f, err := r.do(0x03)
	if err != nil {
		return 0, err
	}
	if len(f) >= 6 && f[0] == 0x03 {
		return fromBCDle(f[1:6]), nil
	}
	return 0, errors.New("onverwacht CI-V-antwoord")
}

func (r *icomRig) SetMode(data bool) error {
	if err := r.zet(0x06, 0x01, 0x01); err != nil {
		return err
	}
	// Data-mode (USB-D). Volgens de CI-V-gids: 1A 06 01 01 = aan met filter
	// 1, 1A 06 00 00 = uit (filterbyte 00). Oudere toestellen kennen het
	// commando niet en weigeren het (NG): dat is daar geen fout. Bij de
	// IC-7300 en IC-9700 moet het wel lukken, want zonder USB-D komt de
	// audio van de pc er niet in (review 24-12-2026).
	cmd := []byte{0x1A, 0x06, 0x00, 0x00}
	if data {
		cmd = []byte{0x1A, 0x06, 0x01, 0x01}
	}
	err := r.zet(cmd...)
	var w weigering
	if err != nil && errors.As(err, &w) && r.addr != civIC7300 && r.addr != civIC9700 {
		return nil
	}
	return err
}

func (r *icomRig) PTT(on bool) error {
	v := byte(0)
	if on {
		v = 1
	}
	if err := r.zet(0x1C, 0x00, v); err != nil {
		return err
	}
	if on {
		return nil
	}
	// Loslaten ook nalezen: een OK kan in theorie nog van een eerdere
	// opdracht zijn (CI-V heeft geen volgnummers). Zegt de set dat hij nog
	// zendt, dan is dat een fout; geeft hij geen antwoord, dan geldt het OK.
	if f, err := r.do(0x1C, 0x00); err == nil && len(f) >= 3 && f[2] == 0x01 {
		return errors.New("de set meldt na loslaten nog steeds zenden")
	}
	return nil
}

// meter leest één meter (0x15 met subcommando) als getal 0..255.
func (r *icomRig) meter(sub byte) (float64, error) {
	f, err := r.do(0x15, sub)
	if err != nil {
		return 0, err
	}
	if len(f) >= 4 && f[0] == 0x15 && f[1] == sub {
		// twee BCD-bytes, hoogste eerst
		return float64(int(f[2]>>4)*1000 + int(f[2]&0x0F)*100 + int(f[3]>>4)*10 + int(f[3]&0x0F)), nil
	}
	return 0, errors.New("onverwacht meterantwoord")
}

// RFVermogen leest de stand van de RF PWR-knop (commando 14 0A): 0..255 voor
// 0..100 procent.
func (r *icomRig) RFVermogen() (float64, error) {
	f, err := r.do(0x14, 0x0A)
	if err != nil {
		return 0, err
	}
	if len(f) >= 4 && f[0] == 0x14 && f[1] == 0x0A {
		ruw := float64(int(f[2]>>4)*1000 + int(f[2]&0x0F)*100 + int(f[3]>>4)*10 + int(f[3]&0x0F))
		return ruw * 100 / 255, nil
	}
	return 0, errors.New("onverwacht antwoord op RF PWR")
}

// MeterSet leest alleen de meters die op dit moment iets zeggen: bij ontvangst
// de S-meter, bij zenden ook vermogen, SWR, ALC, stroom en spanning. Elke
// CI-V-vraag kost tijd op de lijn, dus wat je niet nodig hebt vraag je niet.
func (r *icomRig) MeterSet(tx bool) (Meters, error) {
	var m Meters
	v, err := r.meter(0x02)
	if err != nil {
		return m, err
	}
	if v <= 120 {
		m.S = v / 120 * 9
	} else {
		m.S, m.Over = 9, (v-120)/121*60
	}
	m.OK = true
	if !tx {
		return m, nil
	}
	// Tijdens zenden vijf vragen achter elkaar. Wacht er intussen een
	// PTT-opdracht (vooral: zender los), of antwoordt de set niet meer, dan
	// de rest overslaan: de PTT gaat voor (review 23-12-2026).
	gestopt := false
	meet := func(sub byte) (float64, error) {
		if gestopt || (r.afbreken != nil && r.afbreken()) {
			gestopt = true
			return 0, errMeterGestopt
		}
		v, err := r.meter(sub)
		var w weigering
		if err != nil && !errors.As(err, &w) {
			gestopt = true // geen antwoord: niet nog vier time-outs wachten
		}
		return v, err
	}
	if v, err := meet(0x11); err == nil {
		m.PO = interp(v, [][2]float64{{0, 0}, {143, 50}, {213, 100}})
	}
	if v, err := meet(0x12); err == nil {
		m.SWR = interp(v, [][2]float64{{0, 1.0}, {48, 1.5}, {80, 2.0}, {120, 3.0}})
	}
	if v, err := meet(0x13); err == nil {
		m.ALC, m.ALCOK = v/120*100, true
	}
	// 0x16 is de stroommeter; 0x14 is de COMP-meter en leest in een
	// digitale mode altijd nul
	ijk, idMax := r.idIjk()
	m.IdMax = idMax
	if v, err := meet(0x16); err == nil {
		m.Id = interp(v, ijk)
	}
	if v, err := meet(0x15); err == nil {
		m.Vd = interp(v, [][2]float64{{0, 0}, {13, 10}, {241, 16}})
	}
	return m, nil
}

// Meters leest de meters van de IC-7300 / IC-9700. De ijkpunten komen uit de
// CI-V-tabel in de handleiding van beide toestellen.
func (r *icomRig) Meters() (Meters, error) {
	var m Meters
	v, err := r.meter(0x02) // S-meter: 0=S0, 120=S9, 241=S9+60dB
	if err != nil {
		return m, err
	}
	if v <= 120 {
		m.S = v / 120 * 9
	} else {
		m.S, m.Over = 9, (v-120)/121*60
	}
	if v, err := r.meter(0x11); err == nil { // Po: 0=0%, 143=50%, 213=100%
		m.PO = interp(v, [][2]float64{{0, 0}, {143, 50}, {213, 100}})
	}
	if v, err := r.meter(0x12); err == nil { // SWR: 0=1.0, 48=1.5, 80=2.0, 120=3.0
		m.SWR = interp(v, [][2]float64{{0, 1.0}, {48, 1.5}, {80, 2.0}, {120, 3.0}})
	}
	if v, err := r.meter(0x13); err == nil { // ALC: 0=min, 120=max
		m.ALC, m.ALCOK = v/120*100, true
	}
	// Let op: subcommando 0x14 is de COMP-meter, NIET de stroom. De
	// stroommeter is 0x16. Stond hier eerst 0x14, en dan leest Id altijd
	// 0,0 A omdat er in een digitale mode geen spraakcompressie werkt.
	ijk, idMax := r.idIjk()
	m.IdMax = idMax
	if v, err := r.meter(0x16); err == nil {
		m.Id = interp(v, ijk)
	}
	if v, err := r.meter(0x15); err == nil { // Vd: 0=0V, 13=10V, 241=16V
		m.Vd = interp(v, [][2]float64{{0, 0}, {13, 10}, {241, 16}})
	}
	m.OK = true
	return m, nil
}

func (r *icomRig) Close() error { return r.p.Close() }

// ------------------------------------------------------------ Yaesu 5-byte (FT-817/857/897)

// ------------------------------------------------------------ Hamlib rigctld (TCP)

// ------------------------------------------------------------ controller

type RigCtl struct {
	mu sync.Mutex // beschermt alleen de velden hieronder; nooit vasthouden tijdens serieel verkeer
	// io serialiseert het verkeer over de CI-V-lijn. Dat is apart van mu,
	// anders staat een trage metersuitlezing vóór de PTT in de rij en keyt de
	// zender seconden te laat.
	io           sync.Mutex
	cfg          Config
	rig          Rig
	port         Port // CAT-poort (voor RTS/DTR op dezelfde poort)
	pttPort      Port // aparte PTT-poort
	Status       string
	FreqHz       int64
	OK           bool
	Meters       Meters
	transmitting bool
	lastOK       time.Time // wanneer de set voor het laatst antwoordde
	alcPiek      float64   // hoogste ALC-stand tijdens de lopende uitzending
	poPiek       float64   // hoogste vermogensstand in diezelfde uitzending
	alcMeting    int       // aantal metingen waarop die piek berust
	wantTX       bool      // er staat een zendopdracht klaar: metersuitlezing afbreken
	rfPct        float64   // stand van de RF PWR-knop, procenten
	rfBekend     bool      // rfPct is gelezen
	rfFout       int       // mislukte pogingen om rfPct te lezen
	geenRF       bool      // de set kent het commando niet
	pollTel      int       // telt de peilingen; het vermogen lezen we om de paar keer
}

func openRig(c Config) (Rig, Port, error) {
	// Hamlib eerst: dan maakt het protocolveld niets meer uit. Dat veld is bij
	// Hamlib verborgen, dus een oude of handmatig gezette "none" mag de
	// verbinding niet stil uitschakelen.
	if c.RigSource == "rigctld" {
		r, err := openRigctld(c.RigctldHost, c.RigctldPort)
		if err != nil {
			return nil, nil, err
		}
		return r, nil, nil
	}
	switch c.RigProtocol {
	case "", "none":
		return nil, nil, nil
	}
	if c.Port == "" {
		return nil, nil, errors.New("geen COM-poort gekozen")
	}
	p, err := OpenSerial(c.Port, c.Baud, c.StopBits)
	if err != nil {
		return nil, nil, err
	}
	pre := presetVoor(c.RigModel)
	switch c.RigProtocol {
	case "icom":
		return &icomRig{p: p, addr: byte(c.CIVAddr)}, p, nil
	case "kenwood":
		return &kenwoodRig{p: p, dataMD: pre.DataMD, alc: pre.ALC, maxWatt: c.maxWatt()}, p, nil
	case "yaesu":
		return &yaesuRig{p: p, cijfers: c.YaesuDigits, maxWatt: c.maxWatt()}, p, nil
	case "yaesu-legacy":
		return &yaesuBinRig{p: p}, p, nil
	}
	p.Close()
	return nil, nil, fmt.Errorf("onbekend protocol %q", c.RigProtocol)
}

func (rc *RigCtl) Open(c Config) error {
	// eerst io: een lopende uitvraag of bandwissel maakt zijn transactie af
	// voordat de poort dichtgaat (volgorde altijd io, dan mu)
	rc.io.Lock()
	defer rc.io.Unlock()
	rc.mu.Lock()
	defer rc.mu.Unlock()
	// Staat de set (misschien) nog te zenden over CAT, dan eerst loslaten:
	// na het sluiten kan dat niet meer, en lukt het heropenen niet, dan
	// blijft hij zenden. Lukt loslaten niet, dan de poort niet aanraken.
	if err := rc.laatLosLocked(); err != nil {
		return err
	}
	rc.closeLocked()
	rc.cfg = c
	rc.rfBekend, rc.rfFout, rc.geenRF, rc.pollTel = false, 0, false, 0
	rig, port, err := openRig(c)
	if err != nil {
		rc.Status, rc.OK = err.Error(), false
		return err
	}
	rc.rig, rc.port = rig, port
	rc.zetAfbreken(rig)
	if c.PTTMethod == "rts" || c.PTTMethod == "dtr" {
		if c.PTTPort != "" && c.PTTPort != c.Port {
			pp, err := OpenSerial(c.PTTPort, 9600, 1)
			if err != nil {
				// de CAT-poort is al open: weer dicht, anders blijft hij
				// bezet en lukt opnieuw verbinden niet
				rc.closeLocked()
				rc.Status = "PTT-poort: " + err.Error()
				return err
			}
			rc.pttPort = pp
		} else if port == nil {
			pp, err := OpenSerial(c.Port, 9600, 1)
			if err != nil {
				rc.closeLocked()
				rc.Status = "PTT-poort: " + err.Error()
				return err
			}
			rc.pttPort = pp
		}
		rc.setLineLocked(false)
	}
	if rig == nil {
		rc.Status, rc.OK = "geen CAT", false
		return nil
	}
	// De poort is open, meer niet. Dat de set er ook werkelijk aan hangt en
	// antwoordt, weten we pas na de eerste geslaagde uitvraag; tot zolang
	// niet "verbonden" melden. Een COM-poort gaat namelijk gewoon open als
	// er niets aan de andere kant zit, of als de set uit staat.
	// Bij CAT-PTT meteen een keer loslaten. Na een crash of een harde stop
	// van het programma weet niemand meer of de set nog zendt; deze nieuwe
	// verbinding is dan de enige weg om hem op ontvangst te krijgen
	// (review 24-12-2026). Staat de set uit, dan komt er geen antwoord;
	// dat is hier geen fout.
	if c.PTTMethod == "cat" {
		if err := rig.PTT(false); err == nil {
			rc.transmitting = false
		}
	}
	rc.Status, rc.OK, rc.lastOK = "wacht op de set...", false, time.Time{}
	return nil
}

// laatLosLocked laat vóór het sluiten een PTT los die (misschien) nog aanstaat.
// Met io en mu vast. Ook bij RTS en DTR: eerder ging de poort daar dicht als de
// lijn niet laag wilde, en meldde een volgende poort "zender uit" terwijl de
// oude lijn nog hoog stond (review 27-12-2026).
func (rc *RigCtl) laatLosLocked() error {
	if !rc.transmitting {
		return nil
	}
	var los func() error
	switch rc.cfg.PTTMethod {
	case "cat":
		if rc.rig == nil {
			return nil
		}
		los = func() error { return rc.rig.PTT(false) }
	case "rts", "dtr":
		if rc.pttPort == nil && rc.port == nil {
			return nil
		}
		los = func() error { return rc.setLineLocked(false) }
	default:
		return nil
	}
	var err error
	for i := 0; i < 3; i++ {
		if err = los(); err == nil {
			rc.transmitting = false
			return nil
		}
		time.Sleep(150 * time.Millisecond)
	}
	return fmt.Errorf("de set heeft het loslaten van de PTT niet bevestigd; de poort blijft open: %v", err)
}

// SluitVeilig sluit de poort, maar niet terwijl de set nog zendt. Tussen een
// Halt en het sluiten kan een nieuwe uitzending de PTT hebben aangezet; die
// gaat hier in dezelfde I/O-beurt los. Lukt dat niet, dan blijft de poort open
// (review 26-12-2026).
func (rc *RigCtl) SluitVeilig() error {
	rc.io.Lock()
	defer rc.io.Unlock()
	rc.mu.Lock()
	defer rc.mu.Unlock()
	if err := rc.laatLosLocked(); err != nil {
		return err
	}
	rc.closeLocked()
	return nil
}

func (rc *RigCtl) closeLocked() {
	// Bij PTT via RTS of DTR de lijn eerst zelf laag zetten. De meeste
	// drivers doen dat ook bij het sluiten, maar niet allemaal; een lijn die
	// hoog blijft staan houdt de zender aan. Bij CAT-PTT kan dat hier niet
	// (dat vraagt een transactie over de lijn); daar laten Halt en
	// laatLosLocked de PTT los voordat er gesloten wordt.
	if rc.cfg.PTTMethod == "rts" || rc.cfg.PTTMethod == "dtr" {
		if err := rc.setLineLocked(false); err == nil {
			rc.transmitting = false
		}
	}
	if rc.rig != nil {
		rc.rig.Close()
	}
	if rc.pttPort != nil {
		rc.pttPort.Close()
	}
	rc.rig, rc.port, rc.pttPort = nil, nil, nil
}

func (rc *RigCtl) Close() {
	rc.io.Lock()
	defer rc.io.Unlock()
	rc.mu.Lock()
	defer rc.mu.Unlock()
	rc.closeLocked()
}

func (rc *RigCtl) setLineLocked(on bool) error {
	p := rc.pttPort
	if p == nil {
		p = rc.port
	}
	if p == nil {
		return errors.New("geen poort voor RTS/DTR")
	}
	if rc.cfg.PTTMethod == "rts" {
		return p.SetRTS(on)
	}
	return p.SetDTR(on)
}

// PTT keyt de zender. De vlag wantTX zorgt dat een lopende metersuitlezing
// zich terugtrekt, zodat de PTT hoogstens één CI-V-transactie hoeft af te
// wachten in plaats van de hele reeks.
//
// De zendvlag wordt bijgewerkt vóórdat het I/O-slot vrijkomt. Eerder ging
// het slot eerst open (volgorde van de defers), zodat een heropening
// precies daartussen de oude zendvlag zag, het loslaten oversloeg en de
// poort sloot terwijl de set zendt (review 24-12-2026). Ook de driver wordt
// pas binnen het slot gelezen, zodat nooit een al gesloten exemplaar wordt
// aangesproken.
//
// Ook de PTT-methode geldt pas onder het slot. Werd die gewisseld terwijl een
// PTT-aan op de lijn wachtte, dan ging de zender via CAT aan en daarna via
// RTS "uit", en bleef de set zenden (review 26-12-2026). Is de methode
// intussen veranderd, dan opnieuw kiezen.
func (rc *RigCtl) PTT(on bool) error {
	for {
		rc.mu.Lock()
		rc.wantTX = true
		method := rc.cfg.PTTMethod
		rc.mu.Unlock()
		if klaar, err := rc.pttVia(method, on); klaar {
			return err
		}
	}
}

// pttVia voert een PTT-opdracht uit via deze methode. klaar is false, en er is
// niets gestuurd, als de methode intussen een andere is.
func (rc *RigCtl) pttVia(method string, on bool) (klaar bool, err error) {
	switch method {
	case "cat":
		rc.io.Lock()
		defer rc.io.Unlock()
		rc.mu.Lock()
		rig, nu := rc.rig, rc.cfg.PTTMethod
		rc.mu.Unlock()
		if nu != method {
			return false, nil
		}
		if rig == nil {
			err = errors.New("CAT-PTT zonder CAT-verbinding")
			rc.pttKlaar(on, false, err)
			return true, err
		}
		// deze defer draait vóór het vrijgeven van io (omgekeerde volgorde)
		defer func() {
			if p := recover(); p != nil {
				rc.pttKlaar(on, true, fmt.Errorf("interne fout bij PTT: %v", p))
				panic(p)
			}
			rc.pttKlaar(on, true, err)
		}()
		return true, rig.PTT(on)
	case "rts", "dtr":
		rc.mu.Lock()
		defer rc.mu.Unlock()
		if rc.cfg.PTTMethod != method {
			return false, nil
		}
		err = rc.setLineLocked(on)
		rc.wantTX = false
		if on || err == nil {
			// ook bij een fout op "aan": misschien staat de lijn toch hoog
			rc.transmitting = on
		}
		return true, err
	}
	rc.pttKlaar(on, false, nil)
	return true, nil
}

// pttKlaar werkt na een PTT-opdracht de toestand bij.
//
// gestuurd: de opdracht is echt naar de set gegaan. Dan kan de set aan staan,
// ook als het antwoord verloren ging (RF in de USB-kabel): bij "aan" dan
// "misschien aan", zodat PTTUit het echt probeert, tot drie keer, en alarm
// slaat als het niet lukt. Lukt "uit" niet, dan blijft de vlag staan, zodat
// de zendlamp rood blijft.
func (rc *RigCtl) pttKlaar(on, gestuurd bool, err error) {
	rc.mu.Lock()
	defer rc.mu.Unlock()
	rc.wantTX = false
	switch {
	case on && gestuurd:
		rc.transmitting = true
	case !on && err == nil:
		rc.transmitting = false
	}
}

// PTTUit laat de zender los en probeert dat tot drie keer. Een CI-V- of
// seriële storing net op dat moment mag niet betekenen dat de set blijft
// zenden. Lukt het ook de derde keer niet, dan komt de fout terug en moet
// de gebruiker het direct horen.
func (rc *RigCtl) PTTUit() error {
	rc.mu.Lock()
	aan := rc.transmitting
	rc.mu.Unlock()
	var err error
	for i := 0; i < 3; i++ {
		if err = rc.PTT(false); err == nil {
			return nil
		}
		// Is de zender nooit aangegaan (het aanzetten mislukte al, bv.
		// CAT-PTT zonder CAT-verbinding), dan valt er niets los te laten:
		// geen alarm.
		if !aan {
			return nil
		}
		time.Sleep(150 * time.Millisecond)
	}
	return err
}

// SetFreq zet frequentie (en zo ingesteld de mode). Het serieel verkeer gaat
// via io, net als de uitvraag en de PTT, zodat de antwoorden van de set niet
// door elkaar lopen.
func (rc *RigCtl) SetFreq(hz int64) error {
	rc.io.Lock()
	defer rc.io.Unlock()
	rc.mu.Lock()
	rig, zetMode, mode, tx := rc.rig, rc.cfg.SetMode, rc.cfg.DataMode, rc.transmitting
	rc.mu.Unlock()
	if rig == nil {
		return nil
	}
	// Nooit afstemmen terwijl de set zendt. De engine controleert dat ook,
	// maar tussen die controle en dit punt kan net een burst gestart zijn;
	// hier, onder io, is het zeker (review 24-12-2026).
	if tx {
		return errors.New("niet afgestemd: de set zendt")
	}
	err := rig.SetFreq(hz)
	if err == nil && zetMode {
		err = rig.SetMode(mode)
	}
	rc.mu.Lock()
	defer rc.mu.Unlock()
	if err != nil {
		rc.Status, rc.OK = err.Error(), false
	} else {
		rc.FreqHz = hz
	}
	return err
}

// zetAfbreken geeft de driver, als die het kan, een manier om te zien dat er
// een PTT-opdracht wacht. Een lange rij meteruitvragen (Hamlib: vijf vragen
// van elk tot 2 s) houdt de lijn dan niet langer bezet dan één vraag.
func (rc *RigCtl) zetAfbreken(rig Rig) {
	if a, ok := rig.(interface{ zetAfbreken(func() bool) }); ok {
		a.zetAfbreken(func() bool {
			rc.mu.Lock()
			defer rc.mu.Unlock()
			return rc.wantTX
		})
	}
}

// Poll vraagt de set naar frequentie en meterstanden. Het serieel verkeer
// gebeurt buiten mu, en wordt afgebroken zodra er gezonden moet worden.
func (rc *RigCtl) Poll() {
	rc.mu.Lock()
	rig, want := rc.rig, rc.wantTX
	rc.mu.Unlock()
	if rig == nil || want {
		return
	}
	// Is de vorige peiling nog bezig - een set die niet antwoordt, kost per
	// vraag een hele time-out - dan deze overslaan in plaats van in de rij te
	// gaan staan. De planner start elke 250 ms tot 1,5 s een peiling; zonder
	// deze rem stapelen ze zich op achter rc.io, en een PTT-opdracht moet dan
	// achter al die wachtende peilingen aansluiten.
	if !rc.io.TryLock() {
		return
	}
	// opnieuw onder io: de poort kan intussen gesloten of heropend zijn
	rc.mu.Lock()
	rig, want, tx := rc.rig, rc.wantTX, rc.transmitting
	rc.mu.Unlock()
	if rig == nil || want {
		rc.io.Unlock()
		return
	}
	// Tijdens zenden de frequentie niet opvragen: die verandert toch niet, en
	// elke CI-V-transactie minder is tijd die naar de meters kan. Dat scheelt
	// genoeg om tijdens een burst een echte ALC-piek te kunnen vangen.
	if !tx {
		f, err := rig.GetFreq()
		if err != nil {
			rc.mu.Lock()
			rc.Status, rc.OK, rc.Meters = err.Error(), false, Meters{}
			rc.mu.Unlock()
			rc.io.Unlock()
			return
		}
		rc.mu.Lock()
		rc.FreqHz, rc.Status, rc.OK, rc.lastOK = f, "verbonden", true, time.Now()
		want = rc.wantTX
		rc.pollTel++
		leesRF := !rc.geenRF && (rc.pollTel%4 == 1)
		rc.mu.Unlock()
		// de vermogensknop om de paar peilingen: draait iemand eraan, dan
		// volgt de schuif binnen een paar seconden
		if leesRF && !want {
			rc.leesVermogenLocked(rig)
		}
	}
	var m Meters
	var merr error
	if !want {
		// tijdens ontvangst alleen de S-meter; de zendmeters zeggen dan toch
		// niets en elke extra CI-V-vraag kost tijd op de lijn
		m, merr = rig.MeterSet(tx)
	}
	// De uitslag verwerken vóór io vrijkomt: anders kon de poort ertussen
	// dichtgaan, en stond er daarna toch weer "verbonden" (review 27-12-2026).
	defer rc.io.Unlock()
	if merr == nil && !want {
		rc.mu.Lock()
		rc.Meters = m
		if m.OK { // ook tijdens zenden telt een geslaagde uitvraag als leven
			rc.Status, rc.OK, rc.lastOK = "verbonden", true, time.Now()
		}
		if tx && m.OK && m.ALCOK {
			// Tijdens zenden de hoogste ALC-stand onthouden; daarop regelt
			// de automatische niveauregeling later bij. Het vermogen gaat
			// mee, want een ALC van nul zegt alleen iets als de set ook
			// werkelijk vermogen maakte. Zonder die controle leest een
			// mislukte meting als "ALC rustig" en draait de regeling het
			// zendniveau juist omhoog - precies verkeerd.
			if m.ALC > rc.alcPiek {
				rc.alcPiek = m.ALC
			}
			if m.PO > rc.poPiek {
				rc.poPiek = m.PO
			}
			rc.alcMeting++
		}
		rc.mu.Unlock()
	}
}

// KanALC meldt of het gekozen protocol een ALC-meter oplevert. Zo niet, dan
// heeft automatisch bijregelen geen zin en zegt het programma dat liever dan
// dat het blijft klagen dat het niets meet.
func (rc *RigCtl) KanALC() bool {
	rc.mu.Lock()
	rig := rc.rig
	rc.mu.Unlock()
	if rig == nil {
		return false
	}
	if k, ok := rig.(interface{ KanALC() bool }); ok {
		return k.KanALC()
	}
	return true
}

// RFVermogen vraagt de set hoe hoog zijn RF-vermogensknop staat (0..100).
// Alleen Icom-sets kennen dit commando; de rest meldt dat het niet kan. Het
// antwoord is goud waard als er wel ALC maar geen vermogen is: dan staat die
// knop meestal gewoon op nul.
func (rc *RigCtl) RFVermogen() (float64, bool) {
	rc.mu.Lock()
	rig := rc.rig
	rc.mu.Unlock()
	if rig == nil {
		return 0, false
	}
	if k, ok := rig.(interface {
		RFVermogen() (float64, error)
	}); ok {
		rc.io.Lock()
		v, err := k.RFVermogen()
		rc.io.Unlock()
		if err == nil {
			return v, true
		}
	}
	return 0, false
}

// Live meldt of de set kortgeleden nog antwoord gaf. Alleen de vlag OK is niet
// genoeg: blijft de set stil, dan moet het lampje uit, niet groen blijven staan.
func (rc *RigCtl) Live() bool {
	rc.mu.Lock()
	defer rc.mu.Unlock()
	return rc.OK && time.Since(rc.lastOK) < 6*time.Second
}

// StartALCMeting begint een nieuwe meting; aanroepen vlak voor het zenden.
func (rc *RigCtl) StartALCMeting() {
	rc.mu.Lock()
	rc.alcPiek, rc.poPiek, rc.alcMeting = 0, 0, 0
	rc.mu.Unlock()
}

// ALCPiek geeft de hoogste ALC-stand van de afgelopen uitzending en het
// aantal metingen waarop die berust. Weinig metingen betekent: te korte
// uitzending om iets zinnigs over te zeggen.
func (rc *RigCtl) ALCPiek() (alc, po float64, metingen int) {
	rc.mu.Lock()
	defer rc.mu.Unlock()
	return rc.alcPiek, rc.poPiek, rc.alcMeting
}

// Transmitting meldt of de set nu zendt.
func (rc *RigCtl) Transmitting() bool {
	rc.mu.Lock()
	defer rc.mu.Unlock()
	return rc.transmitting
}

// SetTransmitting vertelt de poller of er gezonden wordt.
func (rc *RigCtl) SetTransmitting(on bool) {
	rc.mu.Lock()
	rc.transmitting = on
	rc.mu.Unlock()
}

// LastMeters geeft de laatst gelezen meterstanden.
func (rc *RigCtl) LastMeters() Meters {
	rc.mu.Lock()
	defer rc.mu.Unlock()
	return rc.Meters
}

func (rc *RigCtl) HasCAT() bool {
	rc.mu.Lock()
	defer rc.mu.Unlock()
	return rc.rig != nil
}

// hexBytes schrijft een handvol bytes leesbaar op, zoals "1A 06 01".
func hexBytes(b []byte) string {
	var sb strings.Builder
	for i, v := range b {
		if i > 0 {
			sb.WriteByte(' ')
		}
		fmt.Fprintf(&sb, "%02X", v)
	}
	return sb.String()
}
