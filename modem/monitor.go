// KOGGE Chat - chatmode voor de korte golf
// Copyright (c) 2026 Richard A. Hendriksen, PD3RAH
// Vrije software onder de MIT-licentie; zie het bestand LICENSE.

package modem

// Passief meeluisteren.
//
// De Monitor luistert naar KOGGE Chat-uitzendingen zonder zelf te zenden en
// zonder deel te nemen aan het protocol. Hij ontleedt elke burst die hij
// opvangt, houdt per station bij welke datablokken al binnen zijn, en zet de
// blokken weer in elkaar tot tekst of een foto zodra een ronde compleet is.
//
// Dit is wat je nodig hebt om via een online SDR te controleren of je eigen
// uitzending werkelijk de lucht in gaat en leesbaar aankomt: de monitor ziet
// precies wat een tegenstation zou zien.

import (
	"fmt"
	"strings"
)

// MonBurst beschrijft één opgevangen burst.
type MonBurst struct {
	OK       bool    // kop met geldige CRC gedecodeerd
	Profile  string  // CHAT-W of CHAT-N
	Freq     float64 // audiofrequentie van toon 0
	SNR      float64 // gemeten signaal-ruisverhouding
	Secs     float64 // duur van de burst
	Start    float64 // begintijd binnen het geanalyseerde venster, in seconden
	TypeName string
	Hdr      ChatHdr
	FromCall string // roepnaam als die bekend is, anders de hash in hex
	ToCall   string
	BlocksOK int
	BlocksNo int
	Note     string       // korte beschrijving in gewone taal
	Msg      *ChatMessage // ingevuld zodra een bericht compleet is
	Progress int          // percentage van de lopende ronde
	// Spook: een kort kopblok van een verbinding die de monitor niet kent,
	// zonder één goed datablok. Dat is vrijwel altijd ruis die toevallig
	// door de CRC kwam (één op de 65536, en de zoeker bekijkt er duizenden
	// per uur). Niet tonen; telt als verworpen kandidaat.
	Spook bool
}

// monState is wat de monitor per zendend station onthoudt.
type monState struct {
	buf     []byte         // afgeronde rondes
	blocks  map[int][]byte // blokken van de lopende ronde
	roundN  int
	roundID int
	started bool
	isImg   bool
	// klaarID is het nummer van de ronde die net compleet werd. Komt
	// diezelfde ronde nog een keer langs - bij een testuitzending die
	// herhaalt, of als een bevestiging onderweg verloren ging en de zender
	// de ronde overdoet - dan is hij al verwerkt en mag hij er niet nog een
	// keer achter geplakt worden.
	klaarID int
}

// Monitor houdt het meeluisteren bij.
type Monitor struct {
	calls map[uint32]string
	grids map[uint32]string
	st    map[uint32]*monState
	// merken koppelt het sessiemerk uit een kort kopblok aan de twee
	// stations van die verbinding. Wie hun CONN hoorde, kan de rest van het
	// gesprek dus op naam zetten; wie later inschakelt ziet "merk 17" en
	// weet dat het bij elkaar hoort zonder te weten van wie.
	merken map[int][2]uint32
	MyCall string // eigen roepnaam, om je eigen uitzendingen te herkennen
}

func NewMonitor() *Monitor {
	return &Monitor{calls: map[uint32]string{}, grids: map[uint32]string{},
		st: map[uint32]*monState{}, merken: map[int][2]uint32{}}
}

// Learn koppelt een roepnaam aan zijn hash, bijvoorbeeld je eigen roepnaam of
// een roepnaam die de gebruiker zelf invult.
func (m *Monitor) Learn(call, grid string) {
	call = strings.ToUpper(strings.TrimSpace(call))
	if call == "" {
		return
	}
	h := CallHash16(call)
	m.calls[h] = call
	if grid != "" {
		m.grids[h] = strings.ToUpper(grid)
	}
}

// Call geeft de roepnaam bij een hash, of de hash in hex als die onbekend is.
func (m *Monitor) Call(h uint32) string {
	if c, ok := m.calls[h]; ok {
		return c
	}
	if h == 0 {
		return "allen"
	}
	return fmt.Sprintf("#%04X", h)
}

// Grid geeft de locator bij een hash, als die is opgevangen.
func (m *Monitor) Grid(h uint32) string { return m.grids[h] }

// Known meldt of de roepnaam achter deze hash bekend is.
func (m *Monitor) Known(h uint32) bool { _, ok := m.calls[h]; return ok }

// Calls geeft alle opgevangen roepnamen.
func (m *Monitor) Calls() map[uint32]string {
	out := map[uint32]string{}
	for k, v := range m.calls {
		out[k] = v
	}
	return out
}

// OnBurst verwerkt één gedecodeerde burst en beschrijft wat erin stond.
func (m *Monitor) OnBurst(b *ChatBurst, p ChatProfile) *MonBurst {
	r := &MonBurst{
		Profile: p.Name,
		Freq:    b.Freq,
		SNR:     b.SNR,
		Secs:    float64(b.NSym) / p.Baud(),
		Start:   float64(b.Start) / float64(FS),
	}
	if b.Hdr == nil {
		r.Note = "burst gevonden, kop niet te decoderen"
		return r
	}
	h := ParseAnyHdr(b.Hdr)
	r.OK, r.Hdr = true, h
	r.TypeName = typeNames[h.Type]
	if r.TypeName == "" {
		r.TypeName = fmt.Sprintf("type %d", h.Type)
	}
	for i, ok := range b.Got {
		if i >= len(b.Blocks) {
			break
		}
		if ok {
			r.BlocksOK++
		} else {
			r.BlocksNo++
		}
	}

	// Roepnamen leren uit het identificatieblok van CQ, CONN en CONNACK.
	if h.Type == TypeCQ || h.Type == TypeConn || h.Type == TypeConnAck {
		if len(b.Blocks) > 0 && len(b.Got) > 0 && b.Got[0] {
			if c, g := parseIDBlock(b.Blocks[0]); c != "" {
				m.calls[h.From] = c
				if g != "" {
					m.grids[h.From] = g
				}
			}
		}
	}
	// Een nieuwe verbinding: beide kanten beginnen weer bij ronde 0. Wat de
	// monitor nog van een vorige sessie onthield, moet weg; anders lijkt de
	// eerste ronde van het nieuwe gesprek een herhaling (19-12-2026).
	if h.Type == TypeConn || h.Type == TypeConnAck {
		delete(m.st, h.From)
		delete(m.st, h.To)
	}
	// Een CQ gaat vooraf aan een nieuwe proefuitzending (met identificatie):
	// wat er daarna van dat station komt, is een nieuw bericht (19-12-2026).
	if h.Type == TypeCQ {
		delete(m.st, h.From)
	}
	// een lange kop verraadt wie er praten; onthoud dat bij het sessiemerk,
	// zodat de korte koppen van hetzelfde gesprek ook een naam krijgen
	if !h.Kort && h.Type != TypeCQ && h.From != 0 && h.To != 0 {
		m.merken[Merk(h.From, h.To, h.Sess)] = [2]uint32{h.From, h.To}
		m.merken[Merk(h.To, h.From, h.Sess)] = [2]uint32{h.To, h.From} // de andere kant
	}
	if h.Kort {
		if paar, ok := m.merken[h.Merk]; ok {
			h.From, h.To = paar[0], paar[1]
			r.Hdr = h
		}
	}
	// Een kort kopblok draagt geen roepnaam. Kennen we de verbinding niet en
	// kwam er geen enkel datablok goed door, dan is er niets dat bevestigt
	// dat dit een echte zender was: als spook terug, vóór er iets van in de
	// berichten of de stand terechtkomt. Een echte burst uit een gesprek
	// waar we laat in vielen, met wel goede blokken, blijft gewoon staan.
	if h.Kort && h.From == 0 && r.BlocksOK == 0 {
		r.Spook = true
		return r
	}
	r.FromCall, r.ToCall = m.Call(h.From), m.Call(h.To)
	if h.Kort && h.From == 0 {
		r.FromCall = fmt.Sprintf("merk %d", h.Merk)
		r.ToCall = ""
	}

	switch h.Type {
	case TypeCQ:
		r.Note = "roept CQ"
		if g := m.grids[h.From]; g != "" {
			r.Note += " vanuit " + g
		}
	case TypeConn:
		r.Note = "vraagt verbinding met " + r.ToCall
	case TypeConnAck:
		r.Note = "aanvaardt de verbinding met " + r.ToCall
	case TypeAck:
		r.Note = fmt.Sprintf("bevestigt ronde %d (bitmap %04X)", h.AckID, h.AckMap)
	case TypeDisc:
		r.Note = "verbreekt de verbinding"
	case TypePing:
		r.Note = "wisselt een signaalrapport uit"
	case TypeData:
		r.Note = fmt.Sprintf("datablokken %d t/m %d van ronde %d",
			h.Seq, h.Seq+maxInt(1, len(b.Blocks))-1, h.RoundID)
		if h.Flags&FlagImage != 0 {
			r.Note += " (foto)"
		}
		m.feed(r, h, b)
	}
	if h.Type != TypeData && h.NData > 0 {
		r.Note += fmt.Sprintf(" · %d blok(ken)", h.NData)
	}
	return r
}

// feed voegt de datablokken van een burst toe aan wat al binnen is en levert
// het bericht op zodra het compleet is.
func (m *Monitor) feed(r *MonBurst, h ChatHdr, b *ChatBurst) {
	s := m.st[h.From]
	if s == nil {
		s = &monState{blocks: map[int][]byte{}, klaarID: -1}
		m.st[h.From] = s
	}
	if s.started && h.RoundID == s.klaarID {
		// deze ronde zit er al in; alleen melden dat hij nogmaals langskwam
		r.Progress = 100
		r.Note += " · ronde al binnen"
		return
	}
	// Een nieuwe ronde: de zender begint opnieuw te tellen.
	if !s.started || h.RoundID != s.roundID {
		s.blocks = map[int][]byte{}
		s.roundID, s.started, s.klaarID = h.RoundID, true, -1
	}
	if h.RoundN > 0 {
		s.roundN = h.RoundN
	}
	s.isImg = h.Flags&FlagImage != 0
	for i := 0; i < len(b.Got) && i < len(b.Blocks); i++ {
		if b.Got[i] && h.Seq+i < AckWindow {
			s.blocks[h.Seq+i] = bitsToBytes(b.Blocks[i])
		}
	}
	if s.roundN == 0 {
		return
	}
	for i := 0; i < s.roundN; i++ {
		if _, ok := s.blocks[i]; !ok {
			r.Progress = 100 * len(s.blocks) / s.roundN
			r.Note += fmt.Sprintf(" · %d van %d blokken binnen", len(s.blocks), s.roundN)
			// Een foto laat zich al deels bekijken.
			if s.isImg {
				r.Msg = m.partial(s)
			}
			return
		}
	}
	// Ronde compleet.
	buf := append([]byte(nil), s.buf...)
	for i := 0; i < s.roundN; i++ {
		buf = append(buf, s.blocks[i]...)
	}
	end := h.Flags&FlagEnd != 0
	r.Progress = 100
	if msg := unpackMessage(buf, end); msg != nil {
		msg.FromCall = r.FromCall
		msg.SNR = int(r.SNR + 0.5)
		if end || msg.Kind == MsgImage {
			r.Msg = msg
		}
	}
	s.klaarID = h.RoundID
	if end {
		// started blijft staan, met het nummer van de ronde die net af kwam:
		// gaat dezelfde laatste ronde nog een keer de lucht in - en bij een
		// testuitzending gebeurt dat - dan hoort het bericht niet nog een
		// tweede keer afgeleverd te worden.
		s.buf = nil
		s.blocks = map[int][]byte{}
		r.Note += " · bericht compleet"
	} else {
		s.buf = buf
		s.blocks = map[int][]byte{}
		r.Note += " · ronde compleet"
	}
}

// partial stelt het beeld samen uit wat er tot nu toe binnen is.
func (m *Monitor) partial(s *monState) *ChatMessage {
	buf := append([]byte(nil), s.buf...)
	for i := 0; i < s.roundN; i++ {
		blk, ok := s.blocks[i]
		if !ok {
			break
		}
		buf = append(buf, blk...)
	}
	return unpackMessage(buf, false)
}

// Reset vergeet de halve berichten, bijvoorbeeld bij het wisselen van band.
func (m *Monitor) Reset() { m.st = map[uint32]*monState{} }
