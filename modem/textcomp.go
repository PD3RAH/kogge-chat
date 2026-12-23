// KOGGE Chat - chatmode voor de korte golf
// Copyright (c) 2026 Richard A. Hendriksen, PD3RAH
// Vrije software onder de MIT-licentie; zie het bestand LICENSE.

package modem

import (
	"sync"
)

// Tekstcompressie voor KOGGE-CHAT.
//
// Korte berichten comprimeren slecht met een gewone statistische codeerder: het model
// heeft geen tijd om te leren. Daarom werkt KOGGE-CHAT met een vast woordenboek van
// typisch radioamateur-verkeer. Een zin als "Bedankt voor het contact" komt daar bijna
// woordelijk in voor en kost dan maar een paar bits. Wat niet in het woordenboek staat,
// gaat via een adaptief tekenmodel (orde 1) door dezelfde rekenkundige codeerder.

const (
	lzMinMatch = 3
	lzMaxMatch = 130
	lzDistBits = 14
	lzHashBits = 15
	lzChain    = 64
)

type lzModels struct {
	isMatch [2]BitModel
	lit     []BitModel // 256 contexten x 256
	length  *BitTree
	dist    *BitTree
}

func newLZModels() *lzModels {
	m := &lzModels{lit: make([]BitModel, 256*256), length: NewBitTree(7), dist: NewBitTree(lzDistBits)}
	for i := range m.isMatch {
		m.isMatch[i] = rcOne / 2
	}
	for i := range m.lit {
		m.lit[i] = rcOne / 2
	}
	return m
}

func (m *lzModels) clone() *lzModels {
	c := &lzModels{length: NewBitTree(7), dist: NewBitTree(lzDistBits)}
	c.isMatch = m.isMatch
	c.lit = make([]BitModel, len(m.lit))
	copy(c.lit, m.lit)
	copy(c.length.m, m.length.m)
	copy(c.dist.m, m.dist.m)
	return c
}

func (m *lzModels) encLit(e *RangeEncoder, prev, b byte) {
	base := int(prev) * 256
	idx := 1
	for i := 7; i >= 0; i-- {
		bit := int(b>>i) & 1
		e.EncodeBit(&m.lit[base+idx], bit)
		idx = idx<<1 | bit
	}
}

func (m *lzModels) decLit(d *RangeDecoder, prev byte) byte {
	base := int(prev) * 256
	idx := 1
	for i := 0; i < 8; i++ {
		idx = idx<<1 | d.DecodeBit(&m.lit[base+idx])
	}
	return byte(idx - 256)
}

func lzHash(b []byte, i int) uint32 {
	return (uint32(b[i])<<16 ^ uint32(b[i+1])<<8 ^ uint32(b[i+2])) * 2654435761 >> (32 - lzHashBits)
}

type lzIndex struct {
	head []int32
	prev []int32
	buf  []byte
}

func newLZIndex(buf []byte, n int) *lzIndex {
	ix := &lzIndex{head: make([]int32, 1<<lzHashBits), prev: make([]int32, len(buf)+1), buf: buf}
	for i := range ix.head {
		ix.head[i] = -1
	}
	for i := 0; i+lzMinMatch <= n; i++ {
		h := lzHash(buf, i)
		ix.prev[i] = ix.head[h]
		ix.head[h] = int32(i)
	}
	return ix
}

func (ix *lzIndex) add(i int) {
	if i+lzMinMatch > len(ix.buf) {
		return
	}
	h := lzHash(ix.buf, i)
	ix.prev[i] = ix.head[h]
	ix.head[h] = int32(i)
}

// find zoekt de langste overeenkomst voor positie i.
func (ix *lzIndex) find(i, limit int) (best, bestDist int) {
	b := ix.buf
	maxLen := limit - i
	if maxLen > lzMaxMatch {
		maxLen = lzMaxMatch
	}
	if maxLen < lzMinMatch {
		return 0, 0
	}
	h := lzHash(b, i)
	minPos := i - (1<<lzDistBits - 1)
	if minPos < 0 {
		minPos = 0
	}
	for p, n := int(ix.head[h]), 0; p >= minPos && n < lzChain; p, n = int(ix.prev[p]), n+1 {
		if p >= i {
			continue
		}
		l := 0
		for l < maxLen && b[p+l] == b[i+l] {
			l++
		}
		if l > best {
			best, bestDist = l, i-p
			if l >= maxLen {
				break
			}
		}
	}
	if best < lzMinMatch {
		return 0, 0
	}
	return
}

var (
	lzDictBytes []byte
	lzBaseM     *lzModels
	lzOnce      sync.Once
)

func lzInit() {
	lzOnce.Do(func() {
		lzDictBytes = []byte(chatPrimer)
		lzBaseM = newLZModels()
		e := NewRangeEncoder()
		var prev byte
		for _, c := range lzDictBytes {
			lzBaseM.encLit(e, prev, c)
			prev = c
			if len(e.out) > 4096 {
				e.out = e.out[:0]
			}
		}
	})
}

// CompressText comprimeert een tekstbericht.
func CompressText(s string) []byte {
	lzInit()
	dict := lzDictBytes
	buf := make([]byte, len(dict)+len(s))
	copy(buf, dict)
	copy(buf[len(dict):], s)
	ix := newLZIndex(buf, len(dict))
	m := lzBaseM.clone()
	e := NewRangeEncoder()
	start, end := len(dict), len(buf)
	i := start
	state := 0
	for i < end {
		l, dist := ix.find(i, end)
		if l >= lzMinMatch {
			e.EncodeBit(&m.isMatch[state], 1)
			m.length.Encode(e, l-lzMinMatch)
			m.dist.Encode(e, dist-1)
			for k := 0; k < l; k++ {
				ix.add(i + k)
			}
			i += l
			state = 1
		} else {
			e.EncodeBit(&m.isMatch[state], 0)
			m.encLit(e, buf[i-1], buf[i])
			ix.add(i)
			i++
			state = 0
		}
	}
	return e.Finish()
}

// DecompressText haalt n bytes tekst terug.
func DecompressText(b []byte, n int) string {
	t, _ := DecompressTextOK(b, n)
	return t
}

// DecompressTextOK pakt uit en zegt of dat helemaal klopte: precies n tekens,
// geen afstand buiten de buffer en niet meer bits gelezen dan er waren.
// Beschadigde invoer gaf eerder stilzwijgend een "geldig" bericht met onzin
// (review 23-12-2026).
func DecompressTextOK(b []byte, n int) (string, bool) {
	if n < 0 || n > 65535 {
		return "", false
	}
	lzInit()
	dict := lzDictBytes
	buf := make([]byte, len(dict), len(dict)+n+lzMaxMatch)
	copy(buf, dict)
	m := lzBaseM.clone()
	d := NewRangeDecoder(b)
	state := 0
	for len(buf) < len(dict)+n {
		if d.Overrun() {
			return string(buf[len(dict):]), false
		}
		if d.DecodeBit(&m.isMatch[state]) == 1 {
			l := m.length.Decode(d) + lzMinMatch
			dist := m.dist.Decode(d) + 1
			if dist > len(buf) {
				return string(buf[len(dict):]), false
			}
			for k := 0; k < l && len(buf) < len(dict)+n; k++ {
				buf = append(buf, buf[len(buf)-dist])
			}
			state = 1
		} else {
			buf = append(buf, m.decLit(d, buf[len(buf)-1]))
			state = 0
		}
	}
	return string(buf[len(dict):]), !d.Overrun()
}

// chatPrimer: het ingebouwde woordenboek. Bevat veelgebruikte Nederlandse en Engelse
// woorden, zinsdelen uit radioverkeer en gangbare afkortingen. Hoe meer een bericht
// hierop lijkt, hoe korter het wordt.
const chatPrimer = `` +
	// --- Nederlands: veelgebruikte woorden, met spaties zodat ze als geheel matchen
	" de het een van en in is op te dat die zijn met voor aan er niet ook als maar om door over " +
	" naar bij nog dan wel uit heeft kan zal moet mag wil wordt werd was waren heb hebt hebben " +
	" ik jij je hij zij wij jullie ze mijn jouw zijn haar ons onze deze dit daar hier waar wie " +
	" hoe wat waarom wanneer welke veel weinig groot klein goed beter beste slecht mooi leuk " +
	" nieuw oud eerst laatste volgende vorige andere zelfde hele paar beetje heel erg zeer " +
	" misschien zeker natuurlijk inderdaad helaas gelukkig even nu straks later vandaag morgen " +
	" gisteren vanavond vanmiddag vanmorgen vannacht altijd nooit soms vaak weer terug samen " +
	" alleen graag bedankt dank je wel alsjeblieft sorry hallo hoi doei groeten mvg " +
	" ja nee oke prima jammer super mooi zo goed gaat het met gaat prima dank voor de " +
	// --- Engels
	" the and for you are with that have this from they will not but what your can all was " +
	" one out get has him his her she their there here when where which who how why now then " +
	" very good great nice best better thanks thank please sorry hello hi bye regards " +
	" about after again back because been before being both come could day did does down " +
	" each even first give give go going into just know like look made make many more most " +
	" much must need never new only other over own people right said same see seem should " +
	" since some still such take than them these think those through time today tomorrow " +
	" too two under until use used want way well were work would year yes no ok okay " +
	// --- radioverkeer, Nederlands
	" Goedemorgen, goedemiddag, goedenavond, hier is station PD3RAH uit Nederland. " +
	" Hallo, hoe gaat het met je vandaag? Bedankt voor het mooie contact en de rapporten. " +
	" Mijn naam is Richard en ik woon in West-Friesland, ten noorden van Amsterdam. " +
	" Het weer is hier vandaag zonnig met een temperatuur van ongeveer vijftien graden. " +
	" Het is bewolkt en er staat een stevige wind uit het zuidwesten, soms met wat regen. " +
	" Mijn antenne is een dipool op twintig meter hoogte, gevoed met coax via een tuner. " +
	" Ik gebruik een vermogen van vijftig watt op de twintig meter band met een delta loop. " +
	" De condities zijn vanavond redelijk goed, maar er is hier veel QRM van de buren. " +
	" Je signaal komt hier binnen met een goede sterkte, ongeveer vijf en negen met QSB. " +
	" Dank voor het rapport, ik geef je ook vijf en negen, je bent goed leesbaar. " +
	" Veel plezier verder met de hobby en hopelijk tot de volgende keer op de band. " +
	" Het was fijn om met je te praten, ik wens je nog een hele prettige avond toe. " +
	" Mijn transceiver is een Icom met een kleine lineair en een automatische tuner. " +
	" Ik ben al jaren actief op de korte golf en bouw veel zelf, vooral antennes. " +
	" Kun je het bericht goed lezen of moet ik langzamer en met meer herhaling zenden? " +
	" De foto die ik stuur laat mijn shack zien met de apparatuur en de computer. " +
	" Hier is een plaatje van de antenne in de tuin, gemaakt vanmiddag bij mooi weer. " +
	" Zal ik overschakelen naar een hogere snelheid nu de condities beter worden? " +
	" Ik stuur je zo een foto, even kijken of het pakketje goed aankomt bij jou. " +
	" Hoor je mij nog goed? Het signaal wordt hier wat zwakker door de fading. " +
	" Vanavond is het helder weer met een temperatuur rond het vriespunt hier. " +
	" Wat voor antenne gebruik jij en hoeveel vermogen zet je op de band? " +
	" Ik moet zo stoppen, het is hier al laat geworden. Tot de volgende keer! " +
	" Leuk om weer eens met je te schrijven, de verbinding is vandaag erg stabiel. " +
	// --- radioverkeer, Engels
	" Hello and good evening, this is station PD3RAH calling from the Netherlands. " +
	" Thank you very much for the nice contact and for the good signal report today. " +
	" My name is Richard and my location is near Hoorn, about forty kilometers north. " +
	" The weather here is cloudy with some rain and a moderate wind from the west. " +
	" Your signal is coming in very well here, about five nine with a little fading. " +
	" I am running fifty watts into a dipole antenna at twenty meters above ground. " +
	" Conditions on the band are quite good this evening although there is some noise. " +
	" Please send me a picture of your station, I would like to see your antenna. " +
	" Thanks for the QSO and I hope to meet you again soon on one of the bands. " +
	" 73 and all the best to you and your family, good luck with the new antenna. " +
	" Can you read my message or should I send it again at a lower speed? " +
	" I will send a photo of my shack now, please tell me if it arrives well. " +
	// --- afkortingen, roepnaamdelen, cijfers
	" CQ CQ CQ de PD3RAH PD3RAH pse k. QSL via bureau or direct, my QTH is JO22. " +
	" RST 599 579 559 429 name QTH rig pwr ant wx hr es ur tnx fb gm ga ge gn dx " +
	" QSO QRM QRN QSB QTH QRZ QRP QSL QSY QRT RST SSB CW RTTY SSTV FT8 FT4 KOGGE " +
	" 0 1 2 3 4 5 6 7 8 9 10 20 40 80 160 15 17 12 10m 20m 40m 80m 73 88 55 " +
	" JO21 JO22 JO23 JO32 JO33 IO91 JN18 JN47 JO62 JO65 KP20 FN31 EM12 " +
	" PA0 PA1 PA3 PE1 PD0 PD3 PI4 ON4 ON6 DL1 DK2 DJ5 G0 G4 M0 F5 F6 I2 EA4 SM5 " +
	" OZ1 OH2 LA9 SP5 OK1 OM3 S51 9A1 LZ1 YO3 UR5 UA3 W1 W3 K1 N4 VE3 VK2 JA1 ZS6 " +
	" .,:;?!-/()' \n" +
	// --- lettercombinaties die vaak voorkomen
	" aan ach ale all als ant ard are art ast ate ber bij cht dat de den der dig din " +
	" eeg eel een eer eft eid eke eld ele ell elk emd end eng ens ent erd ere erk ers " +
	" ert est eur gen ger ges get gro hef hel het hij hoe ief iel ien ier iet ige ijk " +
	" ijn ing isc ist ken ker kom len lij lin maa mee men met mij nde nen ner nge nie " +
	" oed oek oen oet ond ong ont oor ope ord ore ork orm ort ouw oud over pen per " +
	" raa rde ree rij rin roe ron sch sen ste str tee tel ten ter tie tij toe uit " +
	" ur ure uur van ven ver vol voo waa wat wee wel wer wij wil wor zee zel zen zij "
