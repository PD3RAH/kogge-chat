// KOGGE Chat - chatmode voor de korte golf
// Copyright (c) 2026 Richard A. Hendriksen, PD3RAH
// Vrije software onder de MIT-licentie; zie het bestand LICENSE.

package modem

import (
	"math"
	"math/cmplx"
	"sort"
	"sync"
)

// chatCRCInit: beginstand van de CRC in KOGGE Chat. Allemaal enen, zodat een
// kop of blok van louter nullen nooit als geldig wordt gezien. Met beginstand
// nul is het nulcodewoord geldig en levert ruis spookstations op.
const chatCRCInit = 0xFFFF

// chatCRCInitKort: andere beginstand voor het korte kopblok. Een ruiskop die
// toevallig door de CRC van de ene vorm komt, komt dan niet ook nog door die
// van de andere - de ontvanger probeert immers beide vormen.
const chatCRCInitKort = 0xA5A5

// KOGGE-CHAT — fysieke laag.
//
// Anders dan de berichtmodi (KOGGE-30/15/10) werkt CHAT niet op de UTC-klok maar met
// vrij getimede bursts, zoals een pakketmodus. Elke burst begint met een preamble die de
// ontvanger in de doorlopende audiostroom opspoort; daarna volgt een kopblok met vaste
// (robuuste) codesnelheid en nul of meer datablokken waarvan de codesnelheid zich aan de
// condities aanpast. 4-FSK met toonafstand = baudrate; bandbreedte blijft binnen de
// 500 Hz die het IARU-bandplan voor smalbandige digimodes toestaat.

// ChatProfile: kanaalvariant.
type ChatProfile struct {
	Name string
	NSPS int // samples per symbool bij 12 kHz
	Dec  int // decimatiefactor voor de demodulatie
}

var (
	ChatWide   = ChatProfile{"CHAT-W", 100, 10} // 120 Bd, 480 Hz
	ChatMedium = ChatProfile{"CHAT-M", 160, 10} // 75 Bd, 300 Hz
	ChatNarrow = ChatProfile{"CHAT-N", 256, 16} // 46,875 Bd, 187,5 Hz
	// Volgorde: van snel naar gevoelig.
	ChatProfiles = []ChatProfile{ChatWide, ChatMedium, ChatNarrow}
)

func ChatProfileByName(n string) ChatProfile {
	for _, p := range ChatProfiles {
		if p.Name == n {
			return p
		}
	}
	return ChatWide
}

func (p ChatProfile) Baud() float64      { return float64(FS) / float64(p.NSPS) }
func (p ChatProfile) Bandwidth() float64 { return 4 * p.Baud() }
func (p ChatProfile) SNROffset() float64 { return 10 * math.Log10(p.Baud()/2500) }

const (
	ChatM       = 4  // tonen
	chatPreLen  = 48 // preamble-symbolen
	chatPilotEv = 16 // één pilot per 16 datasymbolen
	ChatHdrBits = 96
	ChatMaxData = 24 // datablokken per burst
)

// ChatPreamble: toonreeks met lage tijd/frequentie-autocorrelatie (computerzoektocht).
var ChatPreamble = []int{2, 0, 3, 2, 3, 0, 0, 3, 3, 1, 2, 3, 1, 1, 1, 0,
	3, 3, 3, 3, 0, 2, 2, 3, 0, 1, 0, 0, 0, 1, 2, 1,
	0, 3, 0, 2, 3, 2, 0, 1, 0, 2, 3, 3, 1, 0, 2, 1}

// chatPilots: toonreeks voor de pilots tussen de data (herhaalt zich).
var chatPilots = []int{2, 0, 3, 1, 1, 3, 0, 2, 3, 1, 2, 0, 0, 2, 1, 3}

// Codesnelheden van de datablokken: N=512 codebits = 256 symbolen.
// Index = "niveau"; hoger is sneller en vereist een sterker signaal.
// Index = "niveau". 0 t/m 4 lopen van langzaam naar snel; 5 en 6 zijn extra
// robuust en bedoeld voor blokken die koste wat kost mee moeten komen, zoals
// de identificatie in een CQ. Ze staan achteraan zodat de bestaande niveaus
// hun betekenis op de band houden.
var chatDataK = []int{128, 192, 256, 320, 384, 96, 80}

var (
	chatHdrCode  *QCode
	chatDataCode []*QCode
	chatCodeOnce sync.Once
)

func chatCodes() (*QCode, []*QCode) {
	chatCodeOnce.Do(func() {
		chatHdrCode = NewQCode(9, 2, ChatHdrBits+16, qRank512)
		chatDataCode = make([]*QCode, len(chatDataK))
		for i, k := range chatDataK {
			chatDataCode[i] = NewQCode(9, 2, k, qRank512)
		}
	})
	return chatHdrCode, chatDataCode
}

// ChatDataBits: aantal nuttige bits (zonder CRC) in één datablok op dit niveau.
func ChatDataBits(level int) int { return chatDataK[level] - 16 }

// ChatNumLevels geeft het aantal snelheidsniveaus.
func ChatNumLevels() int { return len(chatDataK) }

// ---------------------------------------------------------------- opbouw

// chatSymbols voegt pilots toe aan een reeks datasymbolen: [pilot][16 data] ...
func chatWithPilots(data []int) []int {
	out := make([]int, 0, len(data)+len(data)/chatPilotEv+1)
	pi := 0
	for i := 0; i < len(data); i += chatPilotEv {
		out = append(out, chatPilots[pi%len(chatPilots)])
		pi++
		e := i + chatPilotEv
		if e > len(data) {
			e = len(data)
		}
		out = append(out, data[i:e]...)
	}
	return out
}

// ChatVlecht zet het door elkaar vlechten van kop en eerste datablok aan.
//
// Achter elkaar gezet valt een fading-dip óf op de kop óf op het blok, en wat
// hij raakt is in zijn geheel weg. Gevlochten raakt dezelfde dip ze allebei
// half, en daar komen beide codes wél overheen. Gemeten met een dip van 20 dB
// over 30% van de burst (CHAT-W, −6 dB): achter elkaar 32% van de bursts
// compleet, gevlochten 100%.
//
// De burst wordt er geen symbool langer van: kop en datablok zijn even lang,
// dus de gevlochten reeks vult precies dezelfde ruimte.
var ChatVlecht = true

// chatPlan beschrijft waar elke symboolstroom van een burst ligt: eerst de
// kop, daarna de datablokken. Zenden en ontvangen gebruiken allebei dit plan,
// zodat de twee niet uit elkaar kunnen lopen.
//
// Zijn kop en eerste datablok even lang, dan staan ze om en om (zie
// ChatVlecht). Is de kop korter - dat is het korte kopblok voor data en
// bevestigingen - dan vlecht hij door het eerste stuk van het datablok en
// loopt de rest van dat blok er gewoon achteraan. Zo blijft de kop over een
// groter stuk van de burst uitgesmeerd dan zijn eigen lengte, en dat is waar
// het vlechten voor bedoeld is.
type chatPlan struct {
	Kop    []int   // symboolposities van de kop, op volgorde van de stroom
	Blok   [][]int // idem per datablok
	Totaal int     // aantal symbolen in de burst
}

func chatMaakPlan(hdrSyms, dataSyms, nData int, vlecht bool) chatPlan {
	pl := chatPlan{}
	pos := chatPreLen
	if !vlecht || nData == 0 || hdrSyms > dataSyms {
		pl.Kop = reeks(pos, hdrSyms, 1)
		pos += hdrSyms
		for i := 0; i < nData; i++ {
			pl.Blok = append(pl.Blok, reeks(pos, dataSyms, 1))
			pos += dataSyms
		}
		pl.Totaal = pos
		return pl
	}
	// gevlochten: kop op de even plaatsen, het eerste blok op de oneven; is
	// de kop korter dan het blok, dan loopt de rest van het blok door
	pl.Kop = reeks(pos, hdrSyms, 2)
	eerste := reeks(pos+1, hdrSyms, 2)
	eerste = append(eerste, reeks(pos+2*hdrSyms, dataSyms-hdrSyms, 1)...)
	pl.Blok = append(pl.Blok, eerste)
	pos += hdrSyms + dataSyms
	for i := 1; i < nData; i++ {
		pl.Blok = append(pl.Blok, reeks(pos, dataSyms, 1))
		pos += dataSyms
	}
	pl.Totaal = pos
	return pl
}

func reeks(begin, n, stap int) []int {
	out := make([]int, n)
	for i := range out {
		out[i] = begin + i*stap
	}
	return out
}

// chatStroomUit splitst de posities van één stroom in datasymbolen en pilots.
// De pilots staan op vaste plaatsen in de stroom: één per chatPilotEv data.
func chatStroomUit(pos []int) (data, pilots, tonen []int) {
	pi := 0
	for i, p := range pos {
		if i%(chatPilotEv+1) == 0 {
			pilots = append(pilots, p)
			tonen = append(tonen, chatPilots[pi%len(chatPilots)])
			pi++
			continue
		}
		data = append(data, p)
	}
	return data, pilots, tonen
}

// chatStroomPos geeft de posities van één symboolstroom in de burst: waar de
// datasymbolen staan, waar de pilots staan en welke toon elke pilot heeft.
// stap is 1 voor een stroom die aaneengesloten ligt en 2 voor een gevlochten.
func chatStroomPos(begin, aantal, stap int) (data, pilots, tonen []int) {
	pi := 0
	for i := 0; i < aantal; i++ {
		pos := begin + i*stap
		if i%(chatPilotEv+1) == 0 {
			pilots = append(pilots, pos)
			tonen = append(tonen, chatPilots[pi%len(chatPilots)])
			pi++
			continue
		}
		data = append(data, pos)
	}
	return data, pilots, tonen
}

// chatIsPilot geeft voor een reeks met pilots aan welke posities pilots zijn.
func chatPilotMask(n int) []bool {
	m := make([]bool, n)
	for i := 0; i < n; i += chatPilotEv + 1 {
		m[i] = true
	}
	return m
}

// BuildBurst maakt de symboolreeks van een burst: preamble + kop + datablokken.
// hdr is 112 bits; blocks bevat per datablok ChatDataBits(level) bits.
func BuildBurst(hdr []uint8, level int, blocks [][]uint8) []int {
	hc, dc := chatCodes()
	if len(hdr) == ChatKortBits {
		hc = chatKortCode()
	}
	hi := append(append([]uint8(nil), hdr...), crcInit(hdr, CRCPoly, 16, chatCRCStart(len(hdr)))...)
	hsym := chatWithPilots(hc.Symbols(hc.Encode(hi)))
	c := dc[level]
	var bsym [][]int
	for _, b := range blocks {
		bi := append(append([]uint8(nil), b...), crcInit(b, CRCPoly, 16, chatCRCInit)...)
		bsym = append(bsym, chatWithPilots(c.Symbols(c.Encode(bi))))
	}
	dSyms := 0
	if len(bsym) > 0 {
		dSyms = len(bsym[0])
	}
	pl := chatMaakPlan(len(hsym), dSyms, len(bsym), ChatVlecht)
	syms := make([]int, pl.Totaal)
	copy(syms, ChatPreamble)
	for i, p := range pl.Kop {
		syms[p] = hsym[i]
	}
	for b, pos := range pl.Blok {
		for i, p := range pos {
			syms[p] = bsym[b][i]
		}
	}
	return syms
}

// ChatKopKlaarSymbolen geeft hoeveel symbolen er binnen moeten zijn voordat
// de kop te lezen is. Gevlochten loopt de kop door tot het einde van het
// eerste datablok, dus dan is dat twee koplengtes in plaats van één. Een
// ontvanger die te vroeg begint, leest alleen ruis waar de rest nog moet
// komen.
func ChatKopKlaarSymbolen() int {
	// het korte kopblok is eerder uit de lucht dan het lange; wie op het
	// langste wacht, mist niets
	n := chatPreLen + chatHdrSyms()
	if ChatVlecht {
		n = chatPreLen + 2*chatHdrSyms()
	}
	return n
}

// ChatKopKlaarKort: hetzelfde voor een burst met het korte kopblok.
func ChatKopKlaarKort() int {
	hs := ChatKortSyms()
	if ChatVlecht {
		return chatPreLen + hs + chatDataSyms()
	}
	return chatPreLen + hs
}

// BurstSymbols geeft het aantal symbolen van een burst met n datablokken en
// het lange kopblok (CQ, verbinden). Voor bursts binnen een verbinding geldt
// BurstSymbolsKort.
func BurstSymbols(n int) int {
	return chatMaakPlan(chatHdrSyms(), chatDataSyms(), n, ChatVlecht).Totaal
}

// BurstSymbolsKort geeft de lengte van een burst met het korte kopblok: dat
// zijn de data- en bevestigingsbursts van een lopend gesprek.
func BurstSymbolsKort(n int) int {
	if !ChatKortKop {
		return BurstSymbols(n)
	}
	return chatMaakPlan(ChatKortSyms(), chatDataSyms(), n, ChatVlecht).Totaal
}

// ChatBurstSecondsKort: duur van zo'n burst in seconden.
func (p ChatProfile) ChatBurstSecondsKort(n int) float64 {
	return float64(BurstSymbolsKort(n)) / p.Baud()
}

func chatHdrSyms() int {
	hc, _ := chatCodes()
	return hc.NG + (hc.NG+chatPilotEv-1)/chatPilotEv
}

func chatDataSyms() int {
	_, dc := chatCodes()
	return dc[0].NG + (dc[0].NG+chatPilotEv-1)/chatPilotEv
}

// ChatBurstSeconds: duur van een burst met n datablokken.
func (p ChatProfile) ChatBurstSeconds(n int) float64 {
	return float64(BurstSymbols(n)) / p.Baud()
}

// BurstScheiding staat in een symboolreeks tussen twee bursts die in één
// uitzending achter elkaar gaan (bijvoorbeeld een identificatieburst en een
// databurst). ModulateChat zet er een korte stilte voor in de plaats; elke
// burst krijgt zijn eigen op- en afbouw.
const BurstScheiding = -1

// burstPauze: stilte tussen twee bursts in één uitzending (s). Korter dan de
// beurtpauze van het tegenstation (0,7 s), zodat dat er niet tussendoor zendt.
const burstPauze = 0.3

// BurstDuur: duur van een symboolreeks in seconden, scheidingen meegeteld.
func BurstDuur(p ChatProfile, syms []int) float64 {
	n, k := 0, 0
	for _, s := range syms {
		if s == BurstScheiding {
			k++
		} else {
			n++
		}
	}
	return float64(n)/p.Baud() + float64(k)*burstPauze
}

// ModulateChat maakt audio uit een symboolreeks (4-FSK, continue fase, zachte
// overgangen). Een BurstScheiding geeft een stilte tussen twee bursts.
func ModulateChat(p ChatProfile, syms []int, f0 float64, fs int, amp float64) []float64 {
	var uit []float64
	begin := 0
	for i := 0; i <= len(syms); i++ {
		if i < len(syms) && syms[i] != BurstScheiding {
			continue
		}
		if i > begin {
			if len(uit) > 0 {
				uit = append(uit, make([]float64, int(burstPauze*float64(fs)))...)
			}
			uit = append(uit, modulateEen(p, syms[begin:i], f0, fs, amp)...)
		}
		begin = i + 1
	}
	if uit == nil {
		return []float64{}
	}
	return uit
}

func modulateEen(p ChatProfile, syms []int, f0 float64, fs int, amp float64) []float64 {
	baud := p.Baud()
	nsps := int(math.Round(float64(fs) / baud))
	n := len(syms) * nsps
	out := make([]float64, n)
	L := float64(nsps) * TransFrac
	phase := 0.0
	for i := 0; i < n; i++ {
		k := i / nsps
		f := f0 + float64(syms[k])*baud
		pos := float64(i - k*nsps)
		if pos < L/2 && k > 0 {
			u := (pos + L/2) / L
			fp := f0 + float64(syms[k-1])*baud
			f = fp + (f-fp)*rcStep(u)
		} else if pos >= float64(nsps)-L/2 && k < len(syms)-1 {
			u := (pos - (float64(nsps) - L/2)) / L
			fn := f0 + float64(syms[k+1])*baud
			f = f + (fn-f)*rcStep(u)
		}
		phase += 2 * math.Pi * f / float64(fs)
		out[i] = amp * math.Sin(phase)
	}
	r := nsps / 4
	for i := 0; i < r && i < n/2; i++ {
		g := 0.5 - 0.5*math.Cos(math.Pi*float64(i)/float64(r))
		out[i] *= g
		out[n-1-i] *= g
	}
	return out
}

// ---------------------------------------------------------------- ontvangst

type chatGeom struct {
	p          ChatProfile
	baud       float64
	nsps, hop  int
	nfft       int
	dec, nsps2 int
	fs2        float64
	fir        []float64
}

var (
	chatGeomCache = map[string]chatGeom{}
	chatGeomMu    sync.Mutex
)

func newChatGeom(p ChatProfile) chatGeom {
	chatGeomMu.Lock()
	defer chatGeomMu.Unlock()
	if g, ok := chatGeomCache[p.Name]; ok {
		return g
	}
	g := chatGeom{p: p, baud: p.Baud(), nsps: p.NSPS, hop: p.NSPS / 4, nfft: 2 * p.NSPS, dec: p.Dec}
	g.nsps2 = p.NSPS / p.Dec
	g.fs2 = float64(FS) / float64(p.Dec)
	bw := p.Bandwidth()/2 + 10
	g.fir = designFIR(bw, g.fs2-bw)
	chatGeomCache[p.Name] = g
	return g
}

// ChatCand: gevonden preamble.
type ChatCand struct {
	Start int     // sample-index van het eerste preamble-symbool
	Freq  float64 // frequentie van toon 0 (Hz)
	Score float64
}

// FindBursts zoekt preambles in x (12 kHz). Geeft kandidaten, sterkste eerst.
//
// fmin en fmax begrenzen het stuk spectrum dat wordt geanalyseerd, niet de
// frequentie van toon 0: binnen dat stuk moet het hele toonraster passen, dus
// de hoogste kandidaat ligt ongeveer een bandbreedte onder fmax. Geef daarom
// de volle doorlaatband mee (bijvoorbeeld 250–2500 Hz) en niet een bereik waar
// de bandbreedte al van afgetrokken is; anders blijven stations in het
// bovenste deel van de band onvindbaar.
func FindBursts(x []float64, p ChatProfile, fmin, fmax float64, thr float64, maxCand int) []ChatCand {
	g := newChatGeom(p)
	n := len(x)
	need := chatPreLen * g.nsps
	if n < need+g.nsps {
		return nil
	}
	var ss float64
	for _, v := range x {
		ss += v * v
	}
	sd := math.Sqrt(ss/float64(n)) + 1e-12
	xn := make([]float64, n)
	for i, v := range x {
		xn[i] = v / sd
	}
	nfr := (n-g.nsps)/g.hop + 1
	df := float64(FS) / float64(g.nfft)
	b0, b1 := int(fmin/df), int(fmax/df)
	if b1 > g.nfft/2-2*ChatM {
		b1 = g.nfft/2 - 2*ChatM
	}
	if b0 < 1 {
		b0 = 1
	}
	nb := b1 - b0 + 1
	if nb < 1 {
		return nil
	}
	// Het spectrogram in één aaneengesloten blok: één allocatie in plaats van
	// één per frame (bij een venster van een paar seconden zijn dat er
	// duizenden, en dat merkt de garbage collector tijdens live ontvangst).
	S := make([][]float64, nfr)
	slab := make([]float64, nfr*nb)
	fft := FFTPlan(g.nfft)
	in := make([]complex128, g.nfft)
	outf := make([]complex128, g.nfft)
	for t := 0; t < nfr; t++ {
		for i := 0; i < g.nsps; i++ {
			in[i] = complex(xn[t*g.hop+i], 0)
		}
		for i := g.nsps; i < g.nfft; i++ {
			in[i] = 0
		}
		fft.Transform(outf, in)
		row := slab[t*nb : (t+1)*nb : (t+1)*nb]
		for b := 0; b < nb; b++ {
			c := outf[b0+b]
			row[b] = real(c)*real(c) + imag(c)*imag(c)
		}
		S[t] = row
	}
	nt := nfr - 4*(chatPreLen-1)
	nf := nb - 2*(ChatM-1)
	if nt <= 0 || nf <= 0 {
		return nil // zoekbereik te smal voor een volledig toonraster
	}
	A := make([]float64, nt*nf)
	B := make([]float64, nt*nf)
	for k, tone := range ChatPreamble {
		for t := 0; t < nt; t++ {
			row := S[t+4*k]
			for f := 0; f < nf; f++ {
				A[t*nf+f] += row[f+2*tone]
				d := 0.0
				for j := 0; j < ChatM; j++ {
					d += row[f+2*j]
				}
				B[t*nf+f] += d
			}
		}
	}
	// absolute ondergrens: in stilte (of waar de burst al voorbij is) mag de
	// verhouding niet meetellen, anders ontstaan kandidaten uit het niets
	// De mediaan van B; een selectie in plaats van een volledige sortering
	// geeft exact hetzelfde element voor een fractie van het werk.
	lv := append([]float64(nil), B...)
	floor := 0.25 * nthKleinste(lv, len(lv)/2)
	M := A
	for i := range M {
		if B[i] < floor {
			M[i] = 0
			continue
		}
		M[i] = A[i] / (B[i]/ChatM + 1e-30)
	}
	var cands []ChatCand
	for t := 0; t < nt; t++ {
		for f := 0; f < nf; f++ {
			v := M[t*nf+f]
			if v <= thr {
				continue
			}
			isMax := true
			for dt := -4; dt <= 4 && isMax; dt++ {
				for dfq := -3; dfq <= 3; dfq++ {
					tt, ff := t+dt, f+dfq
					if tt < 0 || tt >= nt || ff < 0 || ff >= nf || (dt == 0 && dfq == 0) {
						continue
					}
					if M[tt*nf+ff] > v {
						isMax = false
						break
					}
				}
			}
			if isMax {
				cands = append(cands, ChatCand{t * g.hop, float64(b0+f) * df, v})
			}
		}
	}
	sort.Slice(cands, func(i, j int) bool { return cands[i].Score > cands[j].Score })
	if len(cands) > maxCand {
		cands = cands[:maxCand]
	}
	return cands
}

// chatRx houdt de gedemoduleerde basisband van één burst vast, zodat tijd- en
// frequentieverfijning geen nieuwe filterbewerking vergen.
type chatRx struct {
	g    chatGeom
	bb   []complex128 // basisband, gedecimeerd
	base int          // sample-index (in x) van bb[0]
	tab  map[int][]complex128
}

func newChatRx(x []float64, g chatGeom, sStart, nSym int, f0 float64) *chatRx {
	half := float64(ChatM-1) / 2
	fc := f0 + half*g.baud
	margin := g.nsps // één symbool speling aan beide kanten
	base := sStart - margin
	nOut := (nSym*g.nsps + 2*margin) / g.dec
	return &chatRx{g: g, bb: baseband(x, base, nOut, g.dec, fc, g.fir), base: base,
		tab: map[int][]complex128{}}
}

// table levert de meng-tabel voor frequentie-afwijking dfr (gekwantiseerd op baud/240).
func (r *chatRx) table(dfr float64) []complex128 {
	key := int(math.Round(dfr / (r.g.baud / 240)))
	if t, ok := r.tab[key]; ok {
		return t
	}
	d := float64(key) * r.g.baud / 240
	half := float64(ChatM-1) / 2
	t := make([]complex128, ChatM*r.g.nsps2)
	for k := 0; k < ChatM; k++ {
		f := (float64(k)-half)*r.g.baud + d
		for i := 0; i < r.g.nsps2; i++ {
			a := -2 * math.Pi * f * float64(i) / r.g.fs2
			t[k*r.g.nsps2+i] = complex(math.Cos(a), math.Sin(a))
		}
	}
	r.tab[key] = t
	return t
}

// corr correleert nSym symbolen vanaf sample-index s0 (in x) met frequentie-afwijking dfr.
func (r *chatRx) corr(s0 int, dfr float64, nSym int, out [][]complex128) [][]complex128 {
	g := r.g
	tb := r.table(dfr)
	i0 := (s0 - r.base) / g.dec
	if out == nil || len(out) < nSym {
		out = make([][]complex128, nSym)
		for i := range out {
			out[i] = make([]complex128, ChatM)
		}
	}
	for s := 0; s < nSym; s++ {
		row := out[s]
		base := i0 + s*g.nsps2
		if base < 0 || base+g.nsps2 > len(r.bb) {
			for k := range row {
				row[k] = 0
			}
			continue
		}
		seg := r.bb[base : base+g.nsps2]
		for k := 0; k < ChatM; k++ {
			w := tb[k*g.nsps2 : (k+1)*g.nsps2]
			var re, im float64
			for i, v := range seg {
				re += real(v)*real(w[i]) - imag(v)*imag(w[i])
				im += real(v)*imag(w[i]) + imag(v)*real(w[i])
			}
			row[k] = complex(re, im)
		}
	}
	return out[:nSym]
}

// refine zoekt de beste tijd (sample) en frequentie-afwijking op de preamble.
func (r *chatRx) refine(s0 int) (int, float64, float64) {
	g := r.g
	buf := make([][]complex128, chatPreLen)
	for i := range buf {
		buf[i] = make([]complex128, ChatM)
	}
	score := func(off int, dfr float64) float64 {
		C := r.corr(off, dfr, chatPreLen, buf)
		num, den := 0.0, 0.0
		for s, tone := range ChatPreamble {
			for k := 0; k < ChatM; k++ {
				p := real(C[s][k])*real(C[s][k]) + imag(C[s][k])*imag(C[s][k])
				if k == tone {
					num += p
				}
				den += p
			}
		}
		return num / (den/ChatM + 1e-30)
	}
	step := g.dec * 2
	if step < g.dec {
		step = g.dec
	}
	bestS, bestF, best := s0, 0.0, -1.0
	// grof: tijd ±¼ symbool, frequentie ±½ toonafstand
	fc := g.baud / 6
	for off := s0 - g.nsps/4; off <= s0+g.nsps/4; off += g.nsps / 8 {
		for dfr := -3 * fc; dfr <= 3*fc+1e-9; dfr += fc {
			if v := score(off, dfr); v > best {
				best, bestS, bestF = v, off, dfr
			}
		}
	}
	s1, f1 := bestS, bestF
	for off := s1 - g.nsps/8; off <= s1+g.nsps/8; off += step {
		for dfr := f1 - fc; dfr <= f1+fc+1e-9; dfr += fc / 4 {
			if v := score(off, dfr); v > best {
				best, bestS, bestF = v, off, dfr
			}
		}
	}
	return bestS, bestF, best
}

// chatLevels schat signaal- en ruisniveau uit de pilots van de hele burst.
func chatLevels(C [][]complex128, pilotPos []int, pilotTone []int) (es, sig2 float64) {
	nn := 0
	for i, s := range pilotPos {
		for k := 0; k < ChatM; k++ {
			p := real(C[s][k])*real(C[s][k]) + imag(C[s][k])*imag(C[s][k])
			if k == pilotTone[i] {
				es += p
			} else {
				sig2 += p
				nn++
			}
		}
	}
	if nn == 0 {
		return 1, 1
	}
	sig2 /= float64(nn)
	es = es/float64(len(pilotPos)) - sig2
	if es < 0.03*sig2 {
		es = 0.03 * sig2
	}
	return
}

// chatProbs maakt kansvectoren voor de datasymbolen van één blok.
// chatProbsIdx werkt als chatProbs, maar op een opgegeven lijst posities.
// Dat is nodig zodra kop en blok door elkaar gevlochten staan.
func chatProbsIdx(C [][]complex128, idx []int, es, sig2 float64) [][]float64 {
	out := make([][]float64, 0, len(idx))
	sc := 2 * math.Sqrt(es) / sig2
	for _, i := range idx {
		if i >= len(C) {
			break
		}
		p := make([]float64, ChatM)
		lg := make([]float64, ChatM)
		mx := math.Inf(-1)
		for k := 0; k < ChatM; k++ {
			lg[k] = logI0(sc * cmplx.Abs(C[i][k]))
			mx = math.Max(mx, lg[k])
		}
		for k := 0; k < ChatM; k++ {
			p[k] = math.Exp(math.Max(lg[k]-mx, -700))
		}
		normN(p)
		out = append(out, p)
	}
	return out
}

func chatProbs(C [][]complex128, start, nData int, es, sig2 float64) [][]float64 {
	out := make([][]float64, 0, nData)
	sc := 2 * math.Sqrt(es) / sig2
	i := start
	for len(out) < nData {
		if (i-start)%(chatPilotEv+1) == 0 {
			i++ // pilot overslaan
			continue
		}
		p := make([]float64, ChatM)
		mx := math.Inf(-1)
		lg := make([]float64, ChatM)
		for k := 0; k < ChatM; k++ {
			lg[k] = logI0(sc * cmplx.Abs(C[i][k]))
			mx = math.Max(mx, lg[k])
		}
		for k := 0; k < ChatM; k++ {
			p[k] = math.Exp(math.Max(lg[k]-mx, -700))
		}
		normN(p)
		out = append(out, p)
		i++
	}
	return out
}

// ChatBurst: resultaat van een gedecodeerde burst.
type ChatBurst struct {
	Hdr    []uint8 // 112 bits
	Blocks [][]uint8
	Got    []bool // per datablok: CRC in orde
	SNR    float64
	Freq   float64
	Start  int
	NSym   int
}

// ChatListSize: lijstgrootte van de decoder.
var ChatListSize = 8

// DecodeBurst probeert een burst te decoderen vanaf een gevonden preamble.
// nData is onbekend tot de kop gedecodeerd is; de aanroeper levert genoeg audio.
func DecodeBurst(x []float64, p ChatProfile, cand ChatCand) *ChatBurst {
	g := newChatGeom(p)
	hc, dc := chatCodes()
	hdrSyms := chatHdrSyms()
	dSyms := chatDataSyms()
	// de kortst mogelijke burst is preamble + kort kopblok; daar moet de
	// drempel op staan, anders valt een bevestiging buiten de boot
	minSym := chatPreLen + minInt(hdrSyms, ChatKortSyms())
	nAvail := (len(x) - cand.Start) / g.nsps
	if nAvail < minSym {
		return nil
	}
	maxSym := chatPreLen + hdrSyms + ChatMaxData*dSyms
	if nAvail > maxSym {
		nAvail = maxSym
	}
	rx := newChatRx(x, g, cand.Start, nAvail, cand.Freq)
	s0, dfr, _ := rx.refine(cand.Start)
	nAvail = (len(x) - s0) / g.nsps
	if nAvail > maxSym {
		nAvail = maxSym
	}
	if nAvail < minSym {
		return nil
	}
	C := rx.corr(s0, dfr, nAvail, nil)
	var pre, pret []int
	for s, tone := range ChatPreamble {
		pre = append(pre, s)
		pret = append(pret, tone)
	}
	// Een burst kan vier vormen hebben: kort of lang kopblok, en gevlochten
	// (met een datablok erachter) of los. Welke het is, weet je pas na het
	// decoderen, dus we proberen ze op volgorde van hoe vaak ze voorkomen.
	// Het dure werk - het correleren - is dan al gedaan en wordt gedeeld.
	type poging struct {
		kort   bool
		vlecht bool
	}
	kortSyms := ChatKortSyms()
	pogingen := []poging{{true, true}, {true, false}, {false, true}, {false, false}}
	var hdr []uint8
	var es, sig2 float64
	gevlochten, kortekop := false, false
	for _, pg := range pogingen {
		hs := hdrSyms
		code := hc
		if pg.kort {
			hs = kortSyms
			code = chatKortCode()
		}
		if pg.vlecht && nAvail < chatPreLen+hs+dSyms {
			continue // te kort voor een gevlochten burst van deze vorm
		}
		if !pg.vlecht && nAvail < chatPreLen+hs {
			continue
		}
		nb := 0
		if pg.vlecht {
			nb = 1
		}
		pl := chatMaakPlan(hs, dSyms, nb, pg.vlecht)
		hData, hPil, hTon := chatStroomUit(pl.Kop)
		pp := append(append([]int(nil), pre...), hPil...)
		pt := append(append([]int(nil), pret...), hTon...)
		e, s2 := chatLevels(C, pp, pt)
		probs := chatProbsIdx(C, hData, e, s2)
		if len(probs) < code.NG {
			continue
		}
		crcStart := chatCRCInit
		if pg.kort {
			crcStart = chatCRCInitKort
		}
		var kandidaat []uint8
		for _, cd := range code.DecodeList(probs, ChatListSize, nil) {
			if crcOKStart(cd, 16, crcStart) {
				kandidaat = cd[:len(cd)-16]
				break
			}
		}
		if kandidaat == nil {
			continue
		}
		h := ParseAnyHdr(kandidaat)
		if pg.kort {
			if !KortKan(h.Type) {
				continue // een kort kopblok met een onmogelijk type is ruis
			}
		}
		if !hdrPlausible(h, kandidaat) {
			continue
		}
		hdr, es, sig2, gevlochten, kortekop = kandidaat, e, s2, pg.vlecht, pg.kort
		break
	}
	if hdr == nil {
		return nil
	}
	b := &ChatBurst{Hdr: hdr, Freq: cand.Freq + dfr, Start: s0,
		SNR: 10*math.Log10(math.Max(es/sig2, 1e-6)) + p.SNROffset()}
	h := ParseAnyHdr(hdr)
	hs := hdrSyms
	if kortekop {
		hs = ChatKortSyms()
	}
	b.NSym = chatPreLen + hs
	if h.NData <= 0 || h.NData > ChatMaxData || h.Level >= len(dc) {
		return b
	}
	pl := chatMaakPlan(hs, dSyms, h.NData, gevlochten)
	// signaal en ruis opnieuw schatten, nu met de pilots van kop én blokken
	_, hPil, hTon := chatStroomUit(pl.Kop)
	pp := append(append([]int(nil), pre...), hPil...)
	pt := append(append([]int(nil), pret...), hTon...)
	for _, pos := range pl.Blok {
		bd, bp, bt := chatStroomUit(pos)
		if len(bd) == 0 || bd[len(bd)-1] >= nAvail {
			break
		}
		pp = append(pp, bp...)
		pt = append(pt, bt...)
	}
	es, sig2 = chatLevels(C, pp, pt)
	b.SNR = 10*math.Log10(math.Max(es/sig2, 1e-6)) + p.SNROffset()
	c := dc[h.Level]
	b.Blocks = make([][]uint8, h.NData)
	b.Got = make([]bool, h.NData)
	for blk := 0; blk < h.NData; blk++ {
		bd, _, _ := chatStroomUit(pl.Blok[blk])
		if len(bd) == 0 || bd[len(bd)-1] >= nAvail {
			break
		}
		pr := chatProbsIdx(C, bd, es, sig2)
		if len(pr) < c.NG {
			break
		}
		for _, cd := range c.DecodeList(pr, ChatListSize, nil) {
			if crcOK(cd, 16) {
				b.Blocks[blk] = cd[:len(cd)-16]
				b.Got[blk] = true
				break
			}
		}
	}
	b.NSym = pl.Totaal
	return b
}

// hdrPlausible toetst of een gedecodeerde kop überhaupt kán kloppen.
//
// De CRC-16 laat ongeveer één op de 65536 willekeurige koppen door, en de
// lijstdecoder probeert er acht per burst, dus bij duizenden ruiskandidaten per
// kwartier komt er af en toe een spookkop doorheen. Deze toetsen kosten niets
// en halen er bijna alles uit: een echte kop heeft een bestaand berichttype,
// een snelheidsniveau binnen bereik, een aantal datablokken dat kan bestaan,
// en een afzender die niet nul is. Bij een oproep of verbindingsverzoek gaat
// er hoogstens één identificatieblok mee.
func hdrPlausible(h ChatHdr, bits []uint8) bool {
	if h.Type > TypePing || h.Level >= ChatNumLevels() || h.NData > ChatMaxData {
		return false
	}
	// De reservebits achterin het lange kopblok staan in deze versie altijd
	// op nul, en de vlaggen gebruiken maar drie van hun vier bits. Een kop
	// waarin dat niet klopt komt niet van een zender: dit is de scherpste
	// zeef die er is, en hij kost niets.
	if !h.Kort {
		if len(bits) >= ChatHdrBits {
			for _, v := range bits[HdrRsvOff:ChatHdrBits] {
				if v != 0 {
					return false
				}
			}
		}
		if h.Flags > FlagEnd|FlagBusy|FlagImage {
			return false
		}
	}
	// Het korte kopblok draagt geen roepnaamhash; daar houden het beperkte
	// aantal types en de eigen CRC-beginstand de ruis tegen.
	if !h.Kort && h.From == 0 {
		return false
	}
	switch h.Type {
	case TypeCQ, TypeConn, TypeConnAck:
		// Een oproep of verbindingsverzoek draagt altijd precies één
		// identificatieblok, en dat gaat altijd op ChatIDLevel. Een kop die
		// iets anders beweert kan niet van een zender komen.
		if h.NData != 1 || h.Level != ChatIDLevel {
			return false
		}
		// Een CQ gaat naar iedereen en hoort bij geen enkele verbinding;
		// een verbindingsverzoek is juist aan één station gericht.
		if h.Type == TypeCQ {
			if h.To != 0 || h.Sess != 0 || h.Seq != 0 {
				return false
			}
		} else if h.To == 0 {
			return false
		}
	case TypePing:
		if h.NData > 1 {
			return false
		}
	case TypeAck, TypeDisc:
		// Een bevestiging of afsluiting heeft geen datablokken, staat met
		// het niveauveld op nul en bestaat alleen binnen een verbinding.
		if h.NData != 0 || h.Level != 0 {
			return false
		}
		if !h.Kort && h.To == 0 {
			return false
		}
	case TypeData:
		// Datablokken gaan op de snelheidsniveaus; ChatIDLevel en hoger zijn
		// voor het identificatieblok. RoundN staat alleen in de eerste burst
		// van een ronde en mag nul zijn.
		if h.NData == 0 || h.Level >= ChatIDLevel || h.Seq >= AckWindow {
			return false
		}
		// Wat er in deze burst zit past binnen de ronde. Een nul betekent
		// "dezelfde ronde als hiervoor"; dan valt er niets te toetsen.
		if h.RoundN > ChatMaxData || (h.RoundN > 0 && h.Seq+h.NData > h.RoundN) {
			return false
		}
	}
	return true
}

// chatCRCStart kiest de beginstand aan de hand van de lengte van het blok:
// het korte kopblok heeft een eigen stand.
func chatCRCStart(n int) int {
	if n == ChatKortBits {
		return chatCRCInitKort
	}
	return chatCRCInit
}

func crcOK(bits []uint8, w int) bool { return crcOKStart(bits, w, chatCRCInit) }

func crcOKStart(bits []uint8, w int, start int) bool {
	n := len(bits) - w
	c := crcInit(bits[:n], CRCPoly, w, start)
	for i := 0; i < w; i++ {
		if c[i] != bits[n+i] {
			return false
		}
	}
	return true
}

// ---- kort kopblok --------------------------------------------------------

// ChatKortBits: lengte van het korte kopblok. Data- en bevestigingsbursts
// binnen een lopende verbinding hebben de roepnaamhashes niet nodig - die
// staan al vast sinds het opzetten - en redden het met een sessiemerk. Dat
// scheelt de helft van de kop, en bij korte berichten is de kop meer dan de
// helft van de zendtijd.
const ChatKortBits = 49

var (
	chatKortC    *QCode
	chatKortOnce sync.Once
)

func chatKortCode() *QCode {
	chatKortOnce.Do(func() { chatKortC = NewQCode(8, 2, ChatKortBits+16, qRank256) })
	return chatKortC
}

// ChatKortSyms geeft het aantal symbolen van een kort kopblok (met pilots).
func ChatKortSyms() int {
	c := chatKortCode()
	return c.NG + (c.NG+chatPilotEv-1)/chatPilotEv
}

// ChatKortKop zet het korte kopblok aan voor data en bevestigingen binnen een
// verbinding. Uit te zetten om met oudere versies te praten of om te meten
// wat het scheelt.
var ChatKortKop = true

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// nthKleinste geeft het element dat op plaats k zou staan als a oplopend
// gesorteerd was (k telt vanaf 0). De volgorde van a wordt daarbij door
// elkaar gehaald. Hoare-selectie met de middelste waarde van drie als spil:
// gemiddeld lineair, en zonder toeval, zodat de uitkomst altijd gelijk is
// aan die van sort.Float64s(a); a[k].
func nthKleinste(a []float64, k int) float64 {
	lo, hi := 0, len(a)-1
	for lo < hi {
		mid := lo + (hi-lo)/2
		if a[mid] < a[lo] {
			a[mid], a[lo] = a[lo], a[mid]
		}
		if a[hi] < a[lo] {
			a[hi], a[lo] = a[lo], a[hi]
		}
		if a[hi] < a[mid] {
			a[hi], a[mid] = a[mid], a[hi]
		}
		spil := a[mid]
		i, j := lo, hi
		for i <= j {
			for a[i] < spil {
				i++
			}
			for a[j] > spil {
				j--
			}
			if i <= j {
				a[i], a[j] = a[j], a[i]
				i++
				j--
			}
		}
		switch {
		case k <= j:
			hi = j
		case k >= i:
			lo = i
		default:
			return a[k]
		}
	}
	return a[k]
}
