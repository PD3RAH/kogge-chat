// KOGGE Chat - chatmode voor de korte golf
// Copyright (c) 2026 Richard A. Hendriksen, PD3RAH
// Vrije software onder de MIT-licentie; zie het bestand LICENSE.

package modem

// Kopblok van een KOGGE-CHAT-burst: 96 bits, verzonden met codesnelheid 0,22 (N=512)
// zodat de kop altijd robuuster is dan het zwakste dataniveau.
//
//	 0   3  Type
//	 3  16  Hash van de afzender
//	19  16  Hash van de geadresseerde (0 = iedereen)
//	35   3  Sessienummer
//	38   5  Volgnummer van het eerste datablok in deze burst
//	43   5  Aantal datablokken in deze burst
//	48   3  Snelheidsniveau van de datablokken
//	51   4  Vlaggen
//	55   6  Signaalrapport over het tegenstation (-32..+31 dB)
//	61   5  Aantal blokken in de huidige ronde
//	66   2  Rondenummer (loopt rond)
//	68  16  Bevestigingsbitmap (bit i = blok i van de ronde goed ontvangen)
//	84   2  Rondenummer waarop de bitmap slaat
//	86  10  reserve
const (
	HdrTypeOff    = 0
	HdrFromOff    = 3
	HdrToOff      = 19
	HdrSessOff    = 35
	HdrSeqOff     = 38
	HdrNDataOff   = 43
	HdrLevelOff   = 48
	HdrFlagsOff   = 51
	HdrSNROff     = 55
	HdrRoundNOff  = 61
	HdrRoundIDOff = 66
	HdrAckOff     = 68
	HdrAckIDOff   = 84
	HdrRsvOff     = 86 // vanaf hier reserve; in deze versie altijd nul
)

// AckWindow: aantal blokken in één ronde (en in de bevestigingsbitmap).
const AckWindow = 16

// Bursttypes.
const (
	TypeCQ      = 0 // baken / oproep
	TypeConn    = 1 // verbindingsverzoek
	TypeConnAck = 2 // verbinding aanvaard
	TypeData    = 3 // datablokken (met bevestiging van de tegenrichting)
	TypeAck     = 4 // alleen bevestiging
	TypeDisc    = 5 // verbinding verbreken
	TypePing    = 6 // signaalrapport uitwisselen
)

var typeNames = map[int]string{TypeCQ: "CQ", TypeConn: "CONN", TypeConnAck: "CONNACK",
	TypeData: "DATA", TypeAck: "ACK", TypeDisc: "DISC", TypePing: "PING"}

// Vlaggen.
const (
	FlagEnd   = 1 // laatste ronde van dit bericht
	FlagBusy  = 2 // station is bezet
	FlagImage = 4 // de huidige overdracht is een foto
)

// ChatHdr is de ontlede inhoud van een kopblok.
type ChatHdr struct {
	Type    int
	From    uint32
	To      uint32
	Sess    int
	Seq     int
	NData   int
	Level   int
	Flags   int
	SNR     int
	RoundN  int
	RoundID int
	AckMap  uint32
	AckID   int
	// Kort staat aan als dit kopblok in de korte vorm kwam; Merk is dan het
	// sessiemerk, en From/To zijn onbekend (die stonden in het lange kopblok
	// bij het opzetten van de verbinding).
	Kort bool
	Merk int
}

func (h ChatHdr) Bits() []uint8 {
	b := make([]uint8, ChatHdrBits)
	putBits(b[HdrTypeOff:HdrTypeOff+3], uint64(h.Type), 3)
	putBits(b[HdrFromOff:HdrFromOff+16], uint64(h.From), 16)
	putBits(b[HdrToOff:HdrToOff+16], uint64(h.To), 16)
	putBits(b[HdrSessOff:HdrSessOff+3], uint64(h.Sess), 3)
	putBits(b[HdrSeqOff:HdrSeqOff+5], uint64(h.Seq), 5)
	putBits(b[HdrNDataOff:HdrNDataOff+5], uint64(h.NData), 5)
	putBits(b[HdrLevelOff:HdrLevelOff+3], uint64(h.Level), 3)
	putBits(b[HdrFlagsOff:HdrFlagsOff+4], uint64(h.Flags), 4)
	putBits(b[HdrSNROff:HdrSNROff+6], uint64(h.SNR+32), 6)
	putBits(b[HdrRoundNOff:HdrRoundNOff+5], uint64(h.RoundN), 5)
	putBits(b[HdrRoundIDOff:HdrRoundIDOff+2], uint64(h.RoundID), 2)
	putBits(b[HdrAckOff:HdrAckOff+AckWindow], uint64(h.AckMap), AckWindow)
	putBits(b[HdrAckIDOff:HdrAckIDOff+2], uint64(h.AckID), 2)
	return b
}

func ParseHdr(b []uint8) ChatHdr {
	return ChatHdr{
		Type:    int(getBits(b[HdrTypeOff : HdrTypeOff+3])),
		From:    uint32(getBits(b[HdrFromOff : HdrFromOff+16])),
		To:      uint32(getBits(b[HdrToOff : HdrToOff+16])),
		Sess:    int(getBits(b[HdrSessOff : HdrSessOff+3])),
		Seq:     int(getBits(b[HdrSeqOff : HdrSeqOff+5])),
		NData:   int(getBits(b[HdrNDataOff : HdrNDataOff+5])),
		Level:   int(getBits(b[HdrLevelOff : HdrLevelOff+3])),
		Flags:   int(getBits(b[HdrFlagsOff : HdrFlagsOff+4])),
		SNR:     int(getBits(b[HdrSNROff:HdrSNROff+6])) - 32,
		RoundN:  int(getBits(b[HdrRoundNOff : HdrRoundNOff+5])),
		RoundID: int(getBits(b[HdrRoundIDOff : HdrRoundIDOff+2])),
		AckMap:  uint32(getBits(b[HdrAckOff : HdrAckOff+AckWindow])),
		AckID:   int(getBits(b[HdrAckIDOff : HdrAckIDOff+2])),
	}
}

// putBits schrijft v als n bits (MSB eerst) in dst.
func putBits(dst []uint8, v uint64, n int) {
	for i := 0; i < n; i++ {
		dst[i] = uint8((v >> (n - 1 - i)) & 1)
	}
}

// getBits leest een bitreeks (MSB eerst) terug als getal.
func getBits(src []uint8) uint64 {
	var v uint64
	for _, b := range src {
		v = v<<1 | uint64(b&1)
	}
	return v
}

// ---- kort kopblok --------------------------------------------------------

// Het korte kopblok (48 bits) is voor bursts binnen een lopende verbinding:
// datablokken en bevestigingen. De roepnaamhashes staan daar al vast sinds
// het opzetten van de verbinding, dus die hoeven niet elke burst mee; een
// sessiemerk van zes bits is genoeg om de burst bij de juiste verbinding te
// leggen. Wat overblijft is de helft van de symbolen, en bij een korte regel
// tekst is de kop meer dan de helft van de zendtijd.
//
//	 0   3  Type (alleen DATA en ACK)
//	 3   5  Sessiemerk
//	 8   4  Volgnummer van het eerste datablok
//	12   5  Aantal datablokken in deze burst
//	17   4  Aantal blokken in de ronde, min één
//	21   3  Snelheidsniveau
//	24   2  Rondenummer
//	26  16  Bevestigingsbitmap
//	42   2  Rondenummer waarop de bitmap slaat
//	44   4  Signaalrapport in stappen van 2 dB (-16..+14)
//	48   1  Vlag: laatste ronde van dit bericht
const (
	KortTypeOff    = 0
	KortMerkOff    = 3
	KortSeqOff     = 8
	KortNDataOff   = 12
	KortRoundNOff  = 17
	KortLevelOff   = 21
	KortRoundOff   = 24
	KortAckOff     = 26
	KortAckIDOff   = 42
	KortSNROff     = 44
	KortFlagsOff   = 48
	kortSNRStap    = 2
	kortSNROnder   = -16
	kortMerkBits   = 5
	kortMerkMasker = (1 << kortMerkBits) - 1
)

// Merk maakt het sessiemerk uit de twee roepnaamhashes en het sessienummer.
// Beide kanten rekenen hetzelfde getal uit, dus een luisteraar kan de bursts
// van één verbinding aan elkaar knopen.
func Merk(from, to uint32, sess int) int {
	v := from ^ (to << 3) ^ uint32(sess)*0x9E37
	v = v ^ (v >> 7) ^ (v >> 13)
	return int(v) & kortMerkMasker
}

// KortBits schrijft een kopblok in de korte vorm.
func (h ChatHdr) KortBits() []uint8 {
	b := make([]uint8, ChatKortBits)
	putBits(b[KortTypeOff:KortTypeOff+3], uint64(h.Type), 3)
	putBits(b[KortMerkOff:KortMerkOff+kortMerkBits], uint64(h.Merk&kortMerkMasker), kortMerkBits)
	putBits(b[KortSeqOff:KortSeqOff+4], uint64(h.Seq&15), 4)
	putBits(b[KortNDataOff:KortNDataOff+5], uint64(h.NData), 5)
	rn := h.RoundN - 1
	if rn < 0 {
		rn = 0
	}
	putBits(b[KortRoundNOff:KortRoundNOff+4], uint64(rn&15), 4)
	putBits(b[KortLevelOff:KortLevelOff+3], uint64(h.Level), 3)
	putBits(b[KortRoundOff:KortRoundOff+2], uint64(h.RoundID), 2)
	putBits(b[KortAckOff:KortAckOff+16], uint64(h.AckMap), 16)
	putBits(b[KortAckIDOff:KortAckIDOff+2], uint64(h.AckID), 2)
	putBits(b[KortSNROff:KortSNROff+4], uint64(kortSNRIn(h.SNR)), 4)
	putBits(b[KortFlagsOff:KortFlagsOff+1], uint64(h.Flags&FlagEnd), 1)
	return b
}

// ParseKortHdr leest een kort kopblok terug.
func ParseKortHdr(b []uint8) ChatHdr {
	h := ChatHdr{
		Kort:    true,
		Type:    int(getBits(b[KortTypeOff : KortTypeOff+3])),
		Merk:    int(getBits(b[KortMerkOff : KortMerkOff+kortMerkBits])),
		Seq:     int(getBits(b[KortSeqOff : KortSeqOff+4])),
		NData:   int(getBits(b[KortNDataOff : KortNDataOff+5])),
		RoundN:  int(getBits(b[KortRoundNOff:KortRoundNOff+4])) + 1,
		Level:   int(getBits(b[KortLevelOff : KortLevelOff+3])),
		RoundID: int(getBits(b[KortRoundOff : KortRoundOff+2])),
		AckMap:  uint32(getBits(b[KortAckOff : KortAckOff+16])),
		AckID:   int(getBits(b[KortAckIDOff : KortAckIDOff+2])),
		SNR:     kortSNRUit(int(getBits(b[KortSNROff : KortSNROff+4]))),
		Flags:   int(getBits(b[KortFlagsOff : KortFlagsOff+1])),
	}
	if h.Type == TypeAck {
		h.RoundN = 0 // een bevestiging draagt geen ronde
	}
	return h
}

// kortSNRIn/kortSNRUit zetten een signaalrapport om naar vier bits in stappen
// van 2 dB. Fijner hoeft niet: het rapport stuurt alleen de niveaukeuze.
func kortSNRIn(snr int) int {
	v := (snr - kortSNROnder + kortSNRStap/2) / kortSNRStap
	if v < 0 {
		v = 0
	}
	if v > 15 {
		v = 15
	}
	return v
}

func kortSNRUit(v int) int { return kortSNROnder + v*kortSNRStap }

// KortKan zegt of dit type burst met het korte kopblok mag. CQ, verbinden en
// verbreken dragen roepnamen en houden daarom het lange kopblok.
func KortKan(typ int) bool { return typ == TypeData || typ == TypeAck }

// ParseAnyHdr leest een kopblok in welke vorm het ook kwam. Gebruik dit
// overal waar een binnengekomen burst wordt bekeken; ParseHdr zelf gaat uit
// van de lange vorm.
func ParseAnyHdr(b []uint8) ChatHdr {
	if len(b) == ChatKortBits {
		return ParseKortHdr(b)
	}
	if len(b) < ChatHdrBits {
		return ChatHdr{}
	}
	return ParseHdr(b)
}
