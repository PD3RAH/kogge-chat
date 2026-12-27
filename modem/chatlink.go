// KOGGE Chat - chatmode voor de korte golf
// Copyright (c) 2026 Richard A. Hendriksen, PD3RAH
// Vrije software onder de MIT-licentie; zie het bestand LICENSE.

package modem

import (
	"encoding/binary"
	"fmt"
	"math"
	"strings"
	"unicode/utf8"
)

// KOGGE-CHAT — verbindingslaag.
//
// Half-duplex pakketprotocol: wie iets te zenden heeft stuurt een burst met één of meer
// datablokken; het tegenstation bevestigt met een bitmap welke blokken goed aankwamen.
// Alleen de ontbrekende blokken worden herhaald. De codesnelheid past zich aan het
// gemeten signaalniveau aan. Een bericht (tekst of foto) wordt gecomprimeerd, in blokken
// gesneden en in rondes van hoogstens AckWindow blokken overgedragen.

// Berichtsoorten binnen de datastroom.
const (
	MsgText  = 0
	MsgImage = 1
)

// ChatMessage is een volledig bericht.
type ChatMessage struct {
	Kind     int
	Text     string
	Image    []byte // RGB-pixels
	ImgSize  ImgSize
	Partial  bool // foto nog onvolledig
	FromCall string
	SNR      int
}

// Verbindingstoestanden.
const (
	StIdle = iota
	StCalling
	StConnected
	// StUitzending: een bericht de lucht in zonder tegenstation, voor het
	// testen van de ontvangstkant via een online ontvanger. Er wordt niet op
	// bevestigingen gewacht; in plaats daarvan gaat elke ronde een paar keer
	// achter elkaar, met hetzelfde rondenummer, zodat een meeluisteraar de
	// blokken die hij de eerste keer miste er later alsnog bij kan rapen.
	StUitzending
)

// ChatEvent meldt iets aan de gebruikersinterface.
type ChatEvent struct {
	Kind    string // cq, connect, disconnect, message, progress, status, tx
	Call    string
	Grid    string
	Text    string
	SNR     int
	Pct     int
	Freq    float64
	Message *ChatMessage
}

// ChatConfig bevat de instellingen van de verbindingslaag.
type ChatConfig struct {
	MyCall   string
	MyGrid   string
	Profile  ChatProfile
	MaxBurst int     // datablokken per burst
	TurnGap  float64 // stilte tussen bursts (s)
	Timeout  float64 // wachttijd op antwoord (s)
	Retries  int
	Beacon   bool
	BeaconEv float64 // baken-interval (s)
	FixLevel int     // -1 = automatisch
}

func DefaultChatConfig() ChatConfig {
	c := ChatConfig{Profile: ChatWide, TurnGap: 0.7, Retries: 8, BeaconEv: 300, FixLevel: -1}
	c.Tune()
	return c
}

// Tune stelt de burstlengte en de wachttijd af op het gekozen kanaal: een burst mag
// hooguit ongeveer 25 seconden duren, en de wachttijd op een antwoord moet langer zijn
// dan de langst mogelijke burst van het tegenstation.
func (c *ChatConfig) Tune() {
	c.MaxBurst = 1
	for n := 2; n <= ChatMaxData; n++ {
		if c.Profile.ChatBurstSeconds(n) <= 25 {
			c.MaxBurst = n
		}
	}
	c.Timeout = c.TurnGap + c.Profile.ChatBurstSeconds(c.MaxBurst) + 4
}

type outRound struct {
	blocks [][]byte
	acked  []bool
	level  int
	id     int
	last   bool
}

// ChatLink is de toestandsmachine van één station.
type ChatLink struct {
	Cfg    ChatConfig
	Events func(ChatEvent)

	// laatsteID: wanneer we voor het laatst onze volledige roepnaam
	// uitzonden (CQ, CONN, CONNACK of een identificatieburst); tickNu: de
	// tijd van de lopende Tick.
	laatsteID, tickNu float64
	// vorigeID/idVoorlopig: de stand van vóór de lopende uitzending, voor
	// als die niet uitgaat
	vorigeID    float64
	idVoorlopig bool

	state    int
	peer     string
	peerHash uint32
	peerGrid string
	sess     int
	myHash   uint32

	// uitgaand
	outData     []byte
	outSent     int
	outKind     string
	round       *outRound
	roundID     int
	needConnAck bool
	sendDisc    bool
	onleesbaar  bool // wij verbreken omdat het bericht niet te lezen is
	dataUit     bool // er is een datablok gezonden sinds het laatste antwoord
	vergeefs    int  // zoveel antwoorden achter elkaar zonder nieuw blok

	// inkomend
	inBlocks map[int][]byte
	inRoundN int

	// uitzending zonder tegenstation
	uitNiveau  int  // niveau waarop een testuitzending gaat; -1 = het gewone
	uitHerhaal int  // hoe vaak elke ronde gaat
	uitID      bool // de roepnaam moet nog vooraf de lucht in
	uitPas     int  // de hoeveelste keer we nu bezig zijn
	uitBlok    int  // het eerstvolgende blok van deze ronde
	inID       int
	inDone     bool
	inBuf      []byte
	inLevel    int
	inIsImg    bool

	lastSNR  int
	blkOK    int
	blkBad   int
	peerSNR  int
	level    int
	retries  int
	waiting  bool
	deadline float64
	// uiterlijk: tot dan mag een bezet kanaal de deadline opschuiven
	uiterlijk float64
	txArmed   bool
	txAt      float64

	gehoordOp float64 // wanneer het tegenstation voor het laatst te horen was
	vraagt    bool    // het bleef lang stil: we vragen of het er nog is
	vraagOp   float64 // wanneer de laatste vraag uitging

	nextBeacon float64
	beaconNow  bool
	Heard      map[uint32]HeardStation
	PeerFreq   float64 // audiofrequentie waarop het tegenstation binnenkomt
}

// HeardStation is een station dat we hoorden roepen.
type HeardStation struct {
	Call string
	Grid string
	SNR  int
	At   float64
	Freq float64 // audiofrequentie waarop het station gehoord is
}

func NewChatLink(cfg ChatConfig) *ChatLink {
	l := &ChatLink{Cfg: cfg, state: StIdle, inBlocks: map[int][]byte{}, inID: -1,
		Heard: map[uint32]HeardStation{}, level: 0}
	// zolang we het tegenstation niet gehoord hebben geldt het signaal als onbekend:
	// -32 in het kopveld betekent "nog geen meting", waarop de tegenpartij de
	// voorzichtigste codesnelheid kiest
	l.lastSNR, l.peerSNR = -32, -32
	l.myHash = CallHash16(cfg.MyCall)
	return l
}

// CallHash16 is de korte stationscode in het kopblok.
func CallHash16(call string) uint32 {
	c := strings.ToUpper(strings.TrimSpace(call))
	if c == "" {
		return 0
	}
	var h uint32 = 2166136261
	for i := 0; i < len(c); i++ {
		h ^= uint32(c[i])
		h *= 16777619
	}
	h = (h ^ (h >> 16)) & 0xFFFF
	if h == 0 {
		h = 1
	}
	return h
}

func (l *ChatLink) emit(e ChatEvent) {
	if l.Events != nil {
		l.Events(e)
	}
}

func (l *ChatLink) State() int   { return l.state }
func (l *ChatLink) Peer() string { return l.peer }
func (l *ChatLink) Level() int   { return l.level }

// MySNR is het rapport dat wij van het tegenstation meten.
func (l *ChatLink) MySNR() int { return l.lastSNR }

// Blocks geeft het aantal goed en fout ontvangen datablokken sinds het begin.
func (l *ChatLink) Blocks() (int, int) { return l.blkOK, l.blkBad }

// PeerGrid is de locator van het tegenstation, als die bekend is.
func (l *ChatLink) PeerGrid() string { return l.peerGrid }

func (l *ChatLink) PeerSNR() int { return l.peerSNR }
func (l *ChatLink) Sending() bool {
	return l.outData != nil
}

// ---------------------------------------------------------------- berichten

func packMessage(kind int, text string, img []byte, sizeIdx int) []byte {
	hdr := make([]byte, 4)
	var body []byte
	opt := 0
	extra := 0
	switch kind {
	case MsgText:
		c := CompressText(text)
		raw := []byte(text)
		body = c
		extra = len(raw)
		if len(raw) <= len(c) {
			body, opt = raw, 1
		}
	case MsgImage:
		body = img
		opt = sizeIdx
		extra = len(img)
	}
	hdr[0] = byte(kind<<5) | byte(opt<<2) | byte(len(body)>>8&0x03)
	hdr[1] = byte(len(body))
	binary.BigEndian.PutUint16(hdr[2:], uint16(extra))
	return append(hdr, body...)
}

func unpackMessage(b []byte, complete bool) *ChatMessage {
	if len(b) < 4 {
		return nil
	}
	kind := int(b[0] >> 5)
	opt := int(b[0] >> 2 & 7)
	n := int(b[0]&0x03)<<8 | int(b[1])
	extra := int(binary.BigEndian.Uint16(b[2:]))
	body := b[4:]
	if len(body) > n {
		body = body[:n]
	}
	switch kind {
	case MsgText:
		if !complete || len(body) < n {
			return nil
		}
		if opt == 1 {
			// Ongecomprimeerde tekst heeft geen eigen controle. Een blok dat
			// onterecht door de CRC kwam (de lijstdecoder probeert tot acht
			// kandidaten) geeft hier bijna altijd ongeldige UTF-8 of
			// stuurtekens: dan liever niets dan onzin als ontvangen tonen
			// (review 24-12-2026).
			if !tekstGeldig(body) {
				return nil
			}
			return &ChatMessage{Kind: MsgText, Text: string(body)}
		}
		t, ok := DecompressTextOK(body, extra)
		if !ok {
			return nil // beschadigd: liever niets dan onzin als "ontvangen" tonen
		}
		return &ChatMessage{Kind: MsgText, Text: t}
	case MsgImage:
		if opt >= len(ImgSizes) {
			return nil
		}
		size := ImgSizes[opt]
		return &ChatMessage{Kind: MsgImage, Image: DecompressImage(body, size), ImgSize: size,
			Partial: !complete || len(body) < n}
	}
	return nil
}

// MaxProefHerhaal: zo vaak wordt een proefuitzending hoogstens herhaald.
const MaxProefHerhaal = 3

// MaxBerichtBytes: het lengteveld in de berichtkop is tien bits breed (spec
// v1.5), dus de ingepakte inhoud mag hoogstens 1023 bytes zijn. Gewone tekst
// komt daar nooit aan; 400 tekens Chinees of Japans wel (19-12-2026).
const MaxBerichtBytes = 1023

// ErrTeLang: het bericht past niet in één berichtkop.
var ErrTeLang = fmt.Errorf("het bericht is te lang; maak het korter")

// SendText zet een tekstbericht klaar.
func (l *ChatLink) SendText(s string) error {
	if l.outData != nil {
		return fmt.Errorf("vorige bericht wordt nog verstuurd")
	}
	if l.state != StConnected {
		return fmt.Errorf("geen verbinding")
	}
	pk := packMessage(MsgText, s, nil, 0)
	if len(pk)-4 > MaxBerichtBytes || len(s) > 0xFFFF {
		return ErrTeLang
	}
	l.outData = pk
	l.outSent, l.round, l.outKind = 0, nil, "tekst"
	return nil
}

// SendImageData zet een al gecomprimeerde foto klaar.
func (l *ChatLink) SendImageData(comp []byte, sizeIdx int) error {
	if l.outData != nil {
		return fmt.Errorf("vorige bericht wordt nog verstuurd")
	}
	if l.state != StConnected {
		return fmt.Errorf("geen verbinding")
	}
	if len(comp) > MaxBerichtBytes {
		return ErrTeLang
	}
	l.outData = packMessage(MsgImage, "", comp, sizeIdx)
	l.outSent, l.round, l.outKind = 0, nil, "foto"
	return nil
}

// StuurUitzending zendt een bericht uit zonder tegenstation. Bedoeld om te
// controleren wat er van een foto overkomt bij een meeluisteraar, bijvoorbeeld
// via een online ontvanger ver weg: je hebt er geen tweede station voor nodig.
//
// herhaal zegt hoe vaak elke ronde de lucht in gaat. Twee keer is een goede
// keus: wat de ontvanger de eerste keer mist, vult hij meestal de tweede keer
// aan, en de blokken die al goed binnen waren worden gewoon overschreven met
// dezelfde inhoud.
func (l *ChatLink) StuurUitzending(data []byte, soort string, sizeIdx, herhaal, niveau int,
	metID bool, now float64) error {
	if l.state != StIdle {
		return fmt.Errorf("eerst de verbinding verbreken")
	}
	// hoogstens drie keer: zoveel biedt het scherm aan, en de bediening mag de
	// zender niet langer laten werken dan de gebruiker koos (19-12-2026)
	if herhaal < 1 {
		herhaal = 1
	}
	if herhaal > MaxProefHerhaal {
		herhaal = MaxProefHerhaal
	}
	// Een nieuw bericht krijgt een volgend rondenummer. Anders lijkt een
	// tweede proefuitzending vlak na de eerste voor elke ontvanger een
	// herhaling van ronde 0 en wordt hij weggegooid (19-12-2026).
	l.roundID = (l.roundID + 1) & 3
	// data is al een kant-en-klaar berichtblok (zie PakProef)
	l.outData = append([]byte(nil), data...)
	l.outSent, l.round, l.outKind = 0, nil, soort
	l.uitHerhaal, l.uitPas, l.uitBlok = herhaal, 1, 0
	l.uitNiveau = -1
	if niveau >= 0 && niveau < ChatNumLevels() {
		l.uitNiveau = niveau
	}
	l.uitID = metID                            // eerst zeggen wie er zendt, dan pas de inhoud
	l.peer, l.peerHash, l.peerGrid = "", 0, "" // gericht aan allen
	l.state = StUitzending
	l.arm(now)
	l.emit(ChatEvent{Kind: "status", Text: "testuitzending: " + soort + " naar allen"})
	return nil
}

// StopUitzending breekt een testuitzending af.
func (l *ChatLink) StopUitzending() {
	if l.state != StUitzending {
		return
	}
	l.state = StIdle
	l.outData, l.outSent, l.round = nil, 0, nil
	l.emit(ChatEvent{Kind: "status", Text: "testuitzending gestopt"})
}

// Connect start een verbindingspoging.
func (l *ChatLink) Connect(call, grid string, now float64) {
	l.peer = strings.ToUpper(strings.TrimSpace(call))
	l.peerHash = CallHash16(l.peer)
	l.peerGrid = grid
	l.state = StCalling
	l.sess = (l.sess + 1) & 7
	l.onleesbaar = false
	l.resetTransfer()
	l.retries = 0
	l.waiting = false
	l.arm(now)
	l.emit(ChatEvent{Kind: "status", Text: "verbinding opbouwen met " + l.peer})
}

// Disconnect verbreekt de verbinding netjes.
func (l *ChatLink) Disconnect(now float64) {
	if l.state == StIdle {
		return
	}
	// een testuitzending heeft geen tegenstation; die hoeft dus geen DISC de
	// lucht in te sturen maar stopt gewoon
	if l.state == StUitzending {
		l.StopUitzending()
		return
	}
	l.sendDisc = true
	l.arm(now)
	l.waiting = false
}

func (l *ChatLink) resetTransfer() {
	l.outData, l.round, l.outSent = nil, nil, 0
	l.dataUit, l.vergeefs = false, 0
	l.vraagt = false
	l.inBlocks = map[int][]byte{}
	l.inBuf, l.inID, l.inDone, l.inRoundN = nil, -1, false, 0
	l.roundID = 0
}

// ---------------------------------------------------------------- blokken

func (l *ChatLink) blockBytes(level int) int { return ChatDataBits(level) / 8 }

func (l *ChatLink) buildRound() {
	lvl := l.level
	// een testuitzending mag zijn eigen niveau hebben: niemand bevestigt
	// toch, dus de keuze tussen bereik en zendtijd is aan de operator
	if l.state == StUitzending && l.uitNiveau >= 0 {
		lvl = l.uitNiveau
	}
	bs := l.blockBytes(lvl)
	rest := l.outData[l.outSent:]
	n := (len(rest) + bs - 1) / bs
	last := true
	if n > AckWindow {
		n, last = AckWindow, false
	}
	r := &outRound{level: lvl, acked: make([]bool, n), id: l.roundID, last: last}
	for i := 0; i < n; i++ {
		a, b := i*bs, (i+1)*bs
		if b > len(rest) {
			b = len(rest)
		}
		blk := make([]byte, bs)
		copy(blk, rest[a:b])
		r.blocks = append(r.blocks, blk)
	}
	l.round = r
}

func bytesToBits(b []byte, nbits int) []uint8 {
	out := make([]uint8, nbits)
	for i := 0; i < nbits && i/8 < len(b); i++ {
		out[i] = b[i/8] >> (7 - i%8) & 1
	}
	return out
}

func bitsToBytes(bits []uint8) []byte {
	out := make([]byte, (len(bits)+7)/8)
	for i, v := range bits {
		if v != 0 {
			out[i/8] |= 1 << (7 - i%8)
		}
	}
	return out
}

// ---------------------------------------------------------------- uitzenden

func clampSNR(v int) int {
	if v < -32 {
		return -32
	}
	if v > 31 {
		return 31
	}
	return v
}

func (l *ChatLink) ackMap() (uint32, int) {
	var m uint32
	for i := 0; i < AckWindow; i++ {
		if _, ok := l.inBlocks[i]; ok {
			m |= 1 << uint(i)
		}
	}
	id := l.inID
	if id < 0 {
		id = 0
	}
	return m, id
}

func (l *ChatLink) idBlock(level int) []uint8 {
	return PackID(l.Cfg.MyCall, l.Cfg.MyGrid, ChatDataBits(level))
}

func parseIDBlock(bits []uint8) (call, grid string) {
	return UnpackID(bits)
}

// kopBits kiest de vorm van het kopblok. Binnen een lopende verbinding kan
// het kort: beide kanten kennen elkaars roepnaam al, dus een sessiemerk is
// genoeg en de burst wordt een stuk korter. Buiten een verbinding (CQ,
// verbinden, verbreken) moet de lange vorm, want daar staan de roepnamen in.
func (l *ChatLink) kopBits(h ChatHdr) []uint8 {
	if !ChatKortKop || !KortKan(h.Type) || l.state != StConnected {
		return h.Bits()
	}
	h.Merk = Merk(l.myHash, l.peerHash, l.sess)
	return h.KortBits()
}

// buildBurst stelt de volgende uitzending samen.
func (l *ChatLink) buildBurst() ([]int, string) {
	h := ChatHdr{From: l.myHash, To: l.peerHash, Sess: l.sess, SNR: clampSNR(l.lastSNR)}
	h.AckMap, h.AckID = l.ackMap()
	switch {
	case l.sendDisc:
		l.sendDisc = false
		h.Type = TypeDisc
		syms := BuildBurst(h.Bits(), 0, nil)
		// de eigen kant sluit meteen; het tegenstation hoort de DISC
		if l.onleesbaar {
			l.closeLink("tegenstation kan het bericht niet lezen, verbinding gesloten")
		} else {
			l.closeLink("verbinding verbroken")
		}
		return syms, "DISC"
	case l.state == StCalling:
		l.zetID()
		h.Type, h.NData, h.Level = TypeConn, 1, ChatIDLevel
		return BuildBurst(h.Bits(), ChatIDLevel, [][]uint8{l.idBlock(ChatIDLevel)}), "CONN " + l.peer
	case l.needConnAck:
		l.needConnAck = false
		l.zetID()
		h.Type, h.NData, h.Level = TypeConnAck, 1, ChatIDLevel
		return BuildBurst(h.Bits(), ChatIDLevel, [][]uint8{l.idBlock(ChatIDLevel)}), "CONNACK"
	case l.state == StUitzending && l.outData != nil:
		if l.uitID {
			// Een meeluisteraar kent alleen de korte sleutel van je roepnaam;
			// die leert hij uit een CQ. Zonder dit zou de foto van "#C274"
			// komen in plaats van van jou.
			l.uitID = false
			return l.BeaconBurst()
		}
		if l.round == nil {
			l.buildRound()
			l.uitBlok = 0
		}
		r := l.round
		if l.uitBlok >= len(r.blocks) {
			// deze ronde is rond: nog een keer, door naar de volgende, of klaar
			switch {
			case l.uitPas < l.uitHerhaal:
				l.uitPas++
				l.uitBlok = 0
			case !r.last:
				l.outSent += len(r.blocks) * l.blockBytes(r.level)
				l.roundID = (l.roundID + 1) & 3
				l.round, l.uitPas, l.uitBlok = nil, 1, 0
				l.buildRound()
			default:
				l.state = StIdle
				l.outData, l.outSent, l.round = nil, 0, nil
				l.emit(ChatEvent{Kind: "status", Text: "testuitzending klaar"})
				// afsluitende identificatie, zoals na een DISC (review 25-12)
				return l.BeaconBurst()
			}
			r = l.round
		}
		var uit [][]uint8
		for i := l.uitBlok; i < len(r.blocks) && len(uit) < l.Cfg.MaxBurst; i++ {
			uit = append(uit, bytesToBits(r.blocks[i], ChatDataBits(r.level)))
		}
		h.Type, h.Level, h.NData, h.Seq = TypeData, r.level, len(uit), l.uitBlok
		h.RoundN, h.RoundID = len(r.blocks), r.id
		if r.last {
			h.Flags |= FlagEnd
		}
		if l.outKind == "foto" {
			h.Flags |= FlagImage
		}
		eerste := l.uitBlok
		l.uitBlok += len(uit)
		tot := len(r.blocks) * maxInt(1, l.uitHerhaal)
		gedaan := (l.uitPas-1)*len(r.blocks) + l.uitBlok
		l.emit(ChatEvent{Kind: "progress", Pct: 100 * gedaan / maxInt(1, tot), Text: l.outKind})
		return BuildBurst(l.kopBits(h), h.Level, uit),
			fmt.Sprintf("UITZENDING %d-%d van %d (ronde %d, keer %d van %d)",
				eerste, eerste+len(uit)-1, len(r.blocks), r.id, l.uitPas, l.uitHerhaal)

	case l.state == StConnected && l.outData != nil:
		if l.round == nil {
			l.buildRound()
		}
		r := l.round
		var blocks [][]uint8
		first := -1
		for i, a := range r.acked {
			if a {
				continue
			}
			if first < 0 {
				first = i
			} else if i != first+len(blocks) {
				break // alleen aaneengesloten blokken in één burst
			}
			blocks = append(blocks, bytesToBits(r.blocks[i], ChatDataBits(r.level)))
			if len(blocks) >= l.Cfg.MaxBurst {
				break
			}
		}
		if len(blocks) > 0 {
			h.Type, h.Level, h.NData, h.Seq = TypeData, r.level, len(blocks), first
			h.RoundN, h.RoundID = len(r.blocks), r.id
			if r.last {
				h.Flags |= FlagEnd
			}
			l.dataUit = true
			return BuildBurst(l.kopBits(h), h.Level, blocks),
				fmt.Sprintf("DATA %d-%d van %d", first, first+len(blocks)-1, len(r.blocks))
		}
		h.Type = TypeAck
		return BuildBurst(l.kopBits(h), 0, nil), "ACK"
	case l.state == StConnected && l.vraagt:
		h.Type = TypePing
		return BuildBurst(l.kopBits(h), 0, nil), "PING"
	case l.state == StConnected:
		h.Type = TypeAck
		return BuildBurst(l.kopBits(h), 0, nil), "ACK"
	}
	return nil, ""
}

// zetID: deze uitzending bevat de volledige roepnaam (voorlopig, tot de
// engine meldt dat hij echt is afgespeeld).
func (l *ChatLink) zetID() {
	if !l.idVoorlopig {
		l.vorigeID = l.laatsteID
		l.idVoorlopig = true
	}
	l.laatsteID = l.tickNu
}

// IDInterval: binnen zoveel seconden na de vorige volledige identificatie
// moet de volgende uitzending klaar zijn; anders gaat er een
// identificatieburst mee. Nederlandse regels: roepnaam bij begin en einde en
// minstens elke vijf minuten; 270 s laat ruimte (review 25-12-2026).
var IDInterval = 270.0

// metIdentificatie zet een identificatieburst (een CQ-burst met volledige
// roepnaam en locator) mee in dezelfde uitzending:
//   - na een DISC, zodat elke verbinding eindigt met de volledige roepnaam;
//   - vóór een burst tijdens een verbinding of testuitzending als anders
//     langer dan IDInterval zonder volledige roepnaam gezonden zou zijn.
//
// Een CQ-burst hoort bij geen enkele verbinding: het tegenstation zet hem
// alleen in "Gehoord" en reageert er niet op. Tussen de twee bursts zit
// 0,3 s stilte, korter dan de beurtpauze, zodat niemand ertussendoor zendt.
// De PTT gaat er niet tussen uit.
func (l *ChatLink) metIdentificatie(now float64, syms []int, desc string) ([]int, string, float64) {
	if l.myHash == 0 {
		return syms, desc, 0
	}
	if desc == "DISC" {
		id, _ := l.BeaconBurst()
		return append(append(syms, BurstScheiding), id...), desc + " + ID", 0
	}
	if l.state == StIdle || strings.HasPrefix(desc, "CONN") || desc == "CQ" {
		return syms, desc, 0
	}
	// ligt de vorige identificatie in de toekomst, dan is de klok
	// teruggezet en zegt het verschil niets: de roepnaam gaat mee
	if now >= l.laatsteID && now+BurstDuur(l.Cfg.Profile, syms)-l.laatsteID <= IDInterval {
		return syms, desc, 0
	}
	id, _ := l.BeaconBurst()
	extra := BurstDuur(l.Cfg.Profile, id) + burstPauze
	return append(append(id, BurstScheiding), syms...), "ID + " + desc, extra
}

// IDNietUitgezonden: de laatst klaargezette uitzending is niet (helemaal) de
// lucht in gegaan (Stop, audio- of PTT-fout). Een identificatie die erin zat,
// telt dan niet: de volgende uitzending moet hem opnieuw meenemen
// (review 25-12-2026).
func (l *ChatLink) IDNietUitgezonden() {
	if l.idVoorlopig {
		l.laatsteID = l.vorigeID
		l.idVoorlopig = false
	}
}

// IDUitgezonden: de uitzending is helemaal afgespeeld.
func (l *ChatLink) IDUitgezonden() { l.idVoorlopig = false }

// BeaconBurst maakt een CQ-burst.
func (l *ChatLink) BeaconBurst() ([]int, string) {
	l.zetID()
	h := ChatHdr{Type: TypeCQ, From: l.myHash, SNR: clampSNR(l.lastSNR), NData: 1, Level: ChatIDLevel}
	return BuildBurst(h.Bits(), ChatIDLevel, [][]uint8{l.idBlock(ChatIDLevel)}), "CQ"
}

// ---------------------------------------------------------------- ontvangst

// OnBurst verwerkt een gedecodeerde burst.
func (l *ChatLink) OnBurst(b *ChatBurst, now float64) {
	h := ParseAnyHdr(b.Hdr)
	if len(b.Hdr) == ChatKortBits {
		// korte kop: geen roepnaamhashes, wel een sessiemerk. Hij hoort bij
		// deze verbinding als het merk klopt met wat wij samen afspraken.
		h = ParseKortHdr(b.Hdr)
		if l.state != StConnected || h.Merk != Merk(l.peerHash, l.myHash, l.sess) {
			return
		}
		h.From, h.To, h.Sess = l.peerHash, l.myHash, l.sess
	} else if h.From == l.myHash || h.From == 0 {
		return
	}
	snr := int(b.SNR + 0.5)
	if h.Type == TypeCQ {
		if len(b.Blocks) > 0 && b.Got[0] {
			call, grid := parseIDBlock(b.Blocks[0])
			if call != "" {
				l.Heard[h.From] = HeardStation{call, grid, snr, now, b.Freq}
				l.emit(ChatEvent{Kind: "cq", Call: call, Grid: grid, SNR: snr, Freq: b.Freq})
			}
		}
		return
	}
	if h.To != l.myHash {
		return
	}
	// Frequentie en rapport pas overnemen als de burst bij ons gesprek hoort:
	// een derde station dat verbinding vraagt terwijl wij bezet zijn, mag de
	// frequentie van het lopende gesprek niet verzetten (19-12-2026).
	neem := func() {
		l.gehoordOp = now
		if l.vraagt { // het is er nog
			l.vraagt, l.txArmed, l.waiting, l.retries = false, false, false, 0
		}
		l.lastSNR = snr
		l.peerSNR = h.SNR
		l.PeerFreq = b.Freq
	}
	// Het station waarmee we praten hoort ook in de lijst "Gehoord", en blijft
	// erin zolang er bursts van hem komen. Eerder vulde alleen een CQ die
	// lijst, zodat hij tijdens een gesprek leeg kon blijven (23-12-2026).
	gehoord := func() {
		if l.peer != "" {
			l.Heard[l.peerHash] = HeardStation{l.peer, l.peerGrid, snr, now, b.Freq}
		}
	}
	switch h.Type {
	case TypeConn:
		call, grid := "", ""
		if len(b.Blocks) > 0 && b.Got[0] {
			call, grid = parseIDBlock(b.Blocks[0])
		}
		if call == "" {
			call = fmt.Sprintf("%04X", h.From)
		}
		if l.state == StConnected && h.From != l.peerHash {
			return // al bezet met een ander station
		}
		// Hetzelfde verzoek nog eens (ons CONNACK ging verloren door QSB of
		// een botsing): opnieuw antwoorden, maar niets wissen - er kan al een
		// bericht klaarstaan (review 24-12-2026).
		if l.state == StConnected && h.From == l.peerHash && h.Sess == l.sess {
			neem()
			gehoord()
			l.needConnAck = true
			l.reply(now)
			return
		}
		neem()
		l.peer, l.peerHash, l.peerGrid = call, h.From, grid
		gehoord()
		l.sess = h.Sess
		l.state = StConnected
		l.resetTransfer()
		l.needConnAck = true
		l.adaptLevel()
		l.emit(ChatEvent{Kind: "connect", Call: l.peer, Grid: grid, SNR: snr})
		l.reply(now)
	case TypeConnAck:
		// alleen het antwoord op ónze oproep, met ons sessienummer
		if l.state == StCalling && h.From == l.peerHash && h.Sess == l.sess {
			neem()
			if len(b.Blocks) > 0 && b.Got[0] {
				if c, g := parseIDBlock(b.Blocks[0]); c != "" {
					l.peer, l.peerGrid = c, g
				}
			}
			gehoord()
			l.state = StConnected
			l.adaptLevel()
			l.emit(ChatEvent{Kind: "connect", Call: l.peer, Grid: l.peerGrid, SNR: snr})
			l.reply(now)
		}
	case TypeDisc:
		// een DISC uit een eerdere sessie met hetzelfde station mag de
		// huidige verbinding niet verbreken
		if h.From == l.peerHash && h.Sess == l.sess {
			l.closeLink("tegenstation heeft de verbinding verbroken")
		}
	case TypeData, TypeAck, TypePing:
		// Ook het sessienummer moet kloppen. De korte kop controleert dat via
		// het sessiemerk; bij de lange kop gebeurde dat niet, zodat een ACK
		// uit een vorige sessie (zelfde ronde-ID, 2 bits) een nieuw bericht
		// als afgeleverd kon markeren - fataal voor de postbus (review
		// 23-12-2026).
		if l.state != StConnected || h.From != l.peerHash || h.Sess != l.sess {
			return
		}
		neem()
		gehoord()
		l.handleAck(h)
		if h.Type == TypeData {
			l.handleData(h, b)
		}
		// Een kale bevestiging vraagt niets. Hebben we zelf niets te
		// versturen, dan geen antwoord: anders blijven twee verbonden
		// stations elkaar eindeloos bevestigingen sturen en is het kanaal
		// continu bezet (gevonden 19-12-2026). Wel stoppen met wachten.
		if h.Type == TypeAck && l.outData == nil && !l.needConnAck {
			l.waiting = false
			l.retries = 0
			return
		}
		l.reply(now)
	}
}

// geenVoortgang telt een antwoord op onze data zonder dat er een blok bij
// kwam. Het tegenstation hoort ons dan wel, maar kan het bericht niet lezen.
// Zonder grens herhaalde de zender hetzelfde blok voor altijd; nu verbreekt
// hij na evenveel vergeefse pogingen als zonder antwoord (review 26-12-2026).
func (l *ChatLink) geenVoortgang() {
	if !l.dataUit {
		return // dit antwoord gaat niet over een nieuwe poging
	}
	l.dataUit = false
	l.vergeefs++
	if l.vergeefs > l.Cfg.Retries {
		l.sendDisc, l.onleesbaar = true, true
	}
}

func (l *ChatLink) handleAck(h ChatHdr) {
	r := l.round
	if r == nil || l.outData == nil {
		return
	}
	if h.AckID != r.id {
		l.geenVoortgang()
		return
	}
	nieuw := false
	for i := range r.acked {
		if i < AckWindow && h.AckMap&(1<<uint(i)) != 0 {
			nieuw = nieuw || !r.acked[i]
			r.acked[i] = true
		}
	}
	if nieuw {
		l.dataUit, l.vergeefs = false, 0
	} else {
		l.geenVoortgang()
	}
	nAck := 0
	for _, a := range r.acked {
		if a {
			nAck++
		}
	}
	tot := len(l.outData)
	done := l.outSent + nAck*l.blockBytes(r.level)
	if done > tot {
		done = tot
	}
	l.emit(ChatEvent{Kind: "progress", Pct: 100 * done / maxInt(1, tot), Text: l.outKind})
	if nAck == len(r.acked) {
		l.outSent += len(r.blocks) * l.blockBytes(r.level)
		l.roundID = (l.roundID + 1) & 3
		l.round = nil
		if l.outSent >= len(l.outData) {
			l.outData, l.outSent = nil, 0
			l.emit(ChatEvent{Kind: "status", Text: l.outKind + " afgeleverd"})
		} else {
			l.adaptLevel()
			l.buildRound()
		}
	}
}

func (l *ChatLink) handleData(h ChatHdr, b *ChatBurst) {
	if h.RoundID != l.inID {
		l.inBlocks = map[int][]byte{}
		l.inID, l.inDone, l.inRoundN = h.RoundID, false, h.RoundN
	}
	if h.RoundN > 0 {
		l.inRoundN = h.RoundN
	}
	l.inLevel = h.Level
	l.inIsImg = h.Flags&FlagImage != 0
	for i := 0; i < len(b.Got); i++ {
		if b.Got[i] {
			l.blkOK++
		} else {
			l.blkBad++
		}
		if b.Got[i] && h.Seq+i < AckWindow {
			l.inBlocks[h.Seq+i] = bitsToBytes(b.Blocks[i])
		}
	}
	if l.inDone || l.inRoundN == 0 {
		return
	}
	for i := 0; i < l.inRoundN; i++ {
		if _, ok := l.inBlocks[i]; !ok {
			got := len(l.inBlocks)
			l.emit(ChatEvent{Kind: "progress", Pct: 100 * got / maxInt(1, l.inRoundN),
				Text: "ontvangen"})
			return
		}
	}
	l.inDone = true
	buf := append([]byte(nil), l.inBuf...)
	for i := 0; i < l.inRoundN; i++ {
		buf = append(buf, l.inBlocks[i]...)
	}
	end := h.Flags&FlagEnd != 0
	if msg := unpackMessage(buf, end); msg != nil {
		msg.FromCall = l.peer
		msg.SNR = l.lastSNR
		if end || msg.Kind == MsgImage {
			l.emit(ChatEvent{Kind: "message", Message: msg, Call: l.peer, SNR: l.lastSNR})
		}
	}
	if end {
		l.inBuf = nil
	} else {
		l.inBuf = buf
	}
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

// Afbreken sluit de verbinding hier, zonder DISC uit te zenden. Voor als
// zenden zelf niet meer gaat (de audio-uitgang loopt vast): herhalen zou de
// zender telkens opnieuw aanzetten zonder dat er iets uitgaat.
func (l *ChatLink) Afbreken(reden string) {
	if l.state != StIdle {
		l.closeLink(reden)
	}
}

func (l *ChatLink) closeLink(reason string) {
	l.state = StIdle
	l.peer, l.peerHash, l.PeerFreq = "", 0, 0
	l.resetTransfer()
	l.waiting, l.txArmed = false, false
	l.sendDisc, l.onleesbaar = false, false
	l.emit(ChatEvent{Kind: "disconnect", Text: reason})
}

// adaptLevel kiest de codesnelheid op basis van het door de tegenpartij gemelde niveau.
func (l *ChatLink) adaptLevel() {
	if l.Cfg.FixLevel >= 0 {
		l.level = l.Cfg.FixLevel
		return
	}
	es := float64(l.peerSNR) - l.Cfg.Profile.SNROffset() // terug naar Es/N0
	lv := 0
	switch {
	case es >= 10.5:
		lv = 4
	case es >= 9.0:
		lv = 3
	case es >= 7.5:
		lv = 2
	case es >= 6.0:
		lv = 1
	}
	if lv != l.level {
		l.level = lv
		l.emit(ChatEvent{Kind: "status",
			Text: fmt.Sprintf("snelheid niveau %d (%d bytes per blok)", lv, ChatDataBits(lv)/8)})
	}
}

func (l *ChatLink) arm(at float64) { l.txArmed, l.txAt = true, at }

// Pending meldt of er een uitzending klaarstaat. De aanroeper gebruikt dat om
// te zien of wachten op een vrij kanaal nog zin heeft.
func (l *ChatLink) Pending(now float64) bool {
	return (l.txArmed && now >= l.txAt) || l.beaconNow
}

func (l *ChatLink) reply(now float64) {
	l.arm(now + l.Cfg.TurnGap)
	l.waiting = false
	l.retries = 0
}

// maxUitstel: zoveel seconden kan een bezet kanaal het wachten op antwoord
// hoogstens verlengen; iets langer dan de langste burst (CHAT-N, 24 blokken:
// 146 s).
const maxUitstel = 150.0

// verlopen kijkt of het wachten op antwoord voorbij is. Dan staat er een
// herhaling klaar, die nog steeds pas uitgaat als het kanaal vrij is, of is na
// te veel pogingen de verbinding gesloten; in dat geval geeft hij true.
func (l *ChatLink) verlopen(now float64) bool {
	if !l.waiting || now < l.deadline {
		return false
	}
	l.retries++
	if l.vraagt && l.outData == nil {
		if l.retries >= stilVragen {
			l.closeLink("geen antwoord meer, verbinding gesloten")
			return true
		}
		// ruim uit elkaar, zodat een korte QSB niet alle vragen raakt
		l.emit(ChatEvent{Kind: "status", Text: fmt.Sprintf("geen antwoord, poging %d", l.retries+1)})
		l.arm(math.Max(now, l.vraagOp+stilTussen))
		l.waiting = false
		return false
	}
	if l.retries > l.Cfg.Retries {
		l.closeLink("geen antwoord meer, verbinding gesloten")
		return true
	}
	l.emit(ChatEvent{Kind: "status", Text: fmt.Sprintf("geen antwoord, poging %d", l.retries+1)})
	l.arm(now)
	l.waiting = false
	return false
}

// Blijft een verbinding lang stil, dan vraagt het programma of het tegenstation
// er nog is (PING); dat antwoordt vanzelf. Zonder die vraag bleef een station
// voorgoed "verbonden" als de afmelding van de ander verloren ging: het nam geen
// andere oproep aan en het contact kwam niet in het logboek (27-12-2026).
const (
	stilNa     = 600.0 // zoveel seconden stilte, dan de eerste vraag
	stilTussen = 60.0  // tijd tussen twee vragen
	stilVragen = 3     // na zoveel vragen zonder antwoord sluit de verbinding
)

// vraagNaStilte zet de vraag klaar als het lang genoeg stil is. Van de twee
// stations wacht er één wat langer, zodat ze niet tegelijk vragen.
func (l *ChatLink) vraagNaStilte(now float64) {
	if l.state != StConnected || l.outData != nil || l.txArmed || l.waiting || l.vraagt {
		return
	}
	na := stilNa
	if l.myHash > l.peerHash {
		na += 45
	}
	if now-l.gehoordOp < na {
		return
	}
	l.vraagt, l.retries = true, 0
	l.emit(ChatEvent{Kind: "status", Text: "al 10 minuten stil; vragen of " + l.peer + " er nog is"})
	l.arm(now)
}

// Tick geeft de symboolreeks die nu uitgezonden moet worden (of nil).
// busy geeft aan dat er signaal op het kanaal staat: dan wordt niet gezonden.
func (l *ChatLink) Tick(now float64, busy bool) []int {
	l.tickNu = now
	if busy {
		// kanaal bezet: zenden uitstellen en de wachttijd mee opschuiven
		if l.txArmed && now >= l.txAt {
			l.txAt = now + 0.3
		}
		// Niet onbeperkt: op een kanaal dat bezet blijft (of door ruis bezet
		// lijkt) kwam er anders nooit een herhaling en bleef de verbinding
		// voorgoed hangen (26-12-2026).
		if l.waiting {
			l.deadline = math.Max(l.deadline, math.Min(now+l.Cfg.TurnGap+3, l.uiterlijk))
			l.verlopen(now)
		}
		return nil
	}
	l.vraagNaStilte(now)
	if l.txArmed && now >= l.txAt {
		l.txArmed = false
		syms, desc := l.buildBurst()
		if desc == "PING" {
			l.vraagOp = now
		}
		if syms != nil {
			var extra float64
			syms, desc, extra = l.metIdentificatie(now, syms, desc)
			// Bij een testuitzending komt er niets terug, dus wachten we
			// nergens op: meteen de volgende burst klaarzetten. De pauze
			// ertussen is dezelfde die we een tegenstation zouden gunnen,
			// zodat het kanaal niet dichtgeplamuurd wordt.
			if l.state == StUitzending {
				l.waiting = false
				l.arm(now + l.Cfg.TurnGap + extra)
				l.emit(ChatEvent{Kind: "tx", Text: desc})
				return syms
			}
			// Op een kale bevestiging komt geen antwoord (zie OnBurst), dus
			// daarna ook niet wachten: anders volgt na de wachttijd een
			// herhaling en uiteindelijk "geen antwoord, verbinding gesloten".
			l.waiting = l.state != StIdle && desc != "ACK" && desc != "ID + ACK"
			// De wachttijd begint na afloop van de eigen uitzending (met
			// een eventuele identificatie). Eerder telde hij vanaf het begin
			// en hing het van de bezet-meting af of het antwoord op een lange
			// burst nog afgewacht werd (26-12-2026).
			l.deadline = now + BurstDuur(l.Cfg.Profile, syms) + l.Cfg.Timeout
			l.uiterlijk = l.deadline + maxUitstel
			l.emit(ChatEvent{Kind: "tx", Text: desc})
			return syms
		}
		return nil
	}
	if l.verlopen(now) {
		return nil
	}
	if l.state == StIdle && (l.beaconNow || l.Cfg.Beacon) && now >= l.nextBeacon && l.nextBeacon > 0 {
		l.beaconNow = false
		l.nextBeacon = 0
		if l.Cfg.Beacon {
			l.nextBeacon = now + l.Cfg.BeaconEv
		}
		syms, desc := l.BeaconBurst()
		l.emit(ChatEvent{Kind: "tx", Text: desc})
		return syms
	}
	return nil
}

// Kick geeft onszelf de beurt (na het klaarzetten van een bericht).
func (l *ChatLink) Kick(now float64) {
	if l.vraagt && l.txArmed && l.outData != nil {
		// een bericht hoeft niet op de volgende vraag te wachten
		l.vraagt, l.retries = false, 0
		l.arm(now)
	}
	if !l.txArmed && !l.waiting {
		l.arm(now)
	}
}

// Klaargezet meldt of er iets op een vrij kanaal wacht, ook als de volgende
// poging pas over een moment is. Pending is dan steeds even onwaar.
func (l *ChatLink) Klaargezet() bool { return l.txArmed || l.beaconNow }

// StopCQ laat een klaargezette CQ vervallen (Stop TX). Staat het vaste baken aan,
// dan komt dat pas na zijn gewone tussenpoos weer.
func (l *ChatLink) StopCQ(now float64) {
	if !l.beaconNow && (l.nextBeacon == 0 || l.nextBeacon > now) {
		return
	}
	l.beaconNow, l.nextBeacon = false, 0
	if l.Cfg.Beacon {
		l.nextBeacon = now + l.Cfg.BeaconEv
	}
}

// AnnuleerWachtend: een klaargezette CQ (en het vaste baken) vervalt.
// Gebruikt als de bediening op afstand wegvalt (3.6): dan mag er niets meer
// "later vanzelf" de lucht in gaan.
func (l *ChatLink) AnnuleerWachtend() {
	l.beaconNow = false
	l.nextBeacon = 0
}

// ArmBeacon plant een CQ-uitzending (ook als het automatische baken uit staat).
func (l *ChatLink) ArmBeacon(now float64) {
	l.beaconNow = true
	l.nextBeacon = now + 1
}

// PakProef maakt het berichtblok voor een proefuitzending: gewoon een
// tekstbericht, zodat elke meeluisteraar het leest zoals elk ander bericht.
func PakProef(tekst string) []byte { return packMessage(MsgText, tekst, nil, 0) }

// PakFoto maakt het berichtblok voor een al ingepakte foto. Versturen doet
// KOGGE Chat niet meer, maar een meeluisteraar moet ze wel kunnen opbouwen,
// en de proef erop blijft dus bestaan.
func PakFoto(comp []byte, sizeIdx int) []byte { return packMessage(MsgImage, "", comp, sizeIdx) }

// tekstGeldig: geldige UTF-8 zonder stuurtekens (tab en regeleinde mogen).
func tekstGeldig(b []byte) bool {
	if !utf8.Valid(b) {
		return false
	}
	for _, r := range string(b) {
		if r < 0x20 && r != '\n' && r != '\r' && r != '\t' {
			return false
		}
		if r == 0x7F {
			return false
		}
	}
	return true
}
