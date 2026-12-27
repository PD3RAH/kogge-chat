# KOGGE Chat — specificatie v1.5

Smalbandige digimode waarmee twee stations vrije tekst uitwisselen, op HF en even goed op VHF
en UHF. Volledig eigen ontwerp: 4-FSK, polar-codering met symboolniveau-lijstdecodering, eigen
tekstcompressie.
Er is geen code of tabel uit WSJT-X, VARA of een ander bestaand programma gebruikt.

Ontwerper: Richard A. Hendriksen, PD3RAH · Licentie: MIT  
Referentie-implementatie: `modem/` (Go) in de broncode van KOGGE Chat.

Het programma stuurt vrijwel elke transceiver aan via CAT: Icom, Yaesu, Kenwood, Elecraft,
FlexRadio en Xiegu rechtstreeks, andere sets via Hamlib (rigctld).

KOGGE Chat is een **verbinding tussen twee stations** waarin vrije tekst heen en weer gaat,
zoals een berichtendienst op een telefoon. Er is geen UTC-klok en geen vaste periode:
een station zendt wanneer het iets te zeggen heeft. Een bericht
wordt samengeperst tot een klein pakketje, in één of meer bursts uitgezonden, aan de andere kant
uitgepakt en getoond; het antwoord gaat dezelfde weg terug. Techniek uit RTTY (doorlopende
FSK-stroom, geen klok) en VarAC (verbinding met bevestiging en herhaling) in één modus, maar met
de codering en de decoder van KOGGE.

### 1. Bandbreedte

Het IARU Region 1-bandplan staat in de segmenten voor smalbandige digimodes (o.a. 3580–3590,
10140–10150 en 14070–14089 kHz) **maximaal 500 Hz** toe. Alle drie de profielen blijven daarbinnen:

| Profiel | Baudrate | Toonafstand | Bandbreedte | Toepassing |
|---|---|---|---|---|
| **CHAT-W** (breed) | 120 Bd | 120 Hz | **480 Hz** | normale verbindingen, snel |
| **CHAT-M** (midden) | 75 Bd | 75 Hz | **300 Hz** | als W net niet meer wil |
| **CHAT-N** (smal) | 46,875 Bd | 46,875 Hz | **187,5 Hz** | zwakke signalen, drukke band |

4-FSK, toonafstand gelijk aan de baudrate (orthogonaal, niet-coherente detectie mogelijk).

Boven de korte golf geldt hetzelfde: de smalbandsegmenten op 2 m (144,150–144,400 MHz), 70 cm
(432,000–432,100 MHz) en 23 cm (rond 1296,600 MHz) bieden minstens 500 Hz (2700 Hz op 2 m en rond 1296,600 MHz, 500 Hz op 70 cm; de onderste
25 kHz van 432 MHz zijn voor EME), en alle
drie de profielen passen erin. De modus ziet alleen een audiokanaal en merkt het verschil niet;
wat verandert zijn de condities, en daar is de pilotstructuur op berekend.

### 2. Burst

Een burst is een vrij getimede uitzending; er is geen klok-synchronisatie nodig.

```
[ preamble 48 symbolen ] [ kopblok 256 symbolen ] [ 0..24 datablokken à 256 symbolen + pilots ]
```

![Opbouw van een KOGGE Chat-burst](images/burst-opbouw-nl.png)

- **Preamble**: vaste 4-FSK-reeks van 48 symbolen, gezocht op lage tijd/frequentie-nevenpieken
  (slechtste nevenpiek 11 van 48). De ontvanger zoekt hem doorlopend in een ringbuffer van
  40 s (zoekvenster hoogstens 30 s) over de **hele doorlaatband, 250–2500 Hz**; een grove zoektocht per halve toonafstand
  gevolgd door een fijnzoek levert tijd én frequentie. Afstemmen op het tegenstation is dus
  niet nodig: een zoekslag over de volle band kost 17 ms per seconde audio (CHAT-W) en 9 ms
  (CHAT-N), en loopt elke 700 ms.
- **Kopblok**: 96 bits + CRC-16, polar-gecodeerd met N=512 (codesnelheid 0,22) — altijd
  robuuster dan het zwakste dataniveau, zodat de kop ook meekomt als de data het niet haalt.
  De CRC begint met een register van allemaal enen. Dat is wezenlijk: met beginstand nul is de
  CRC van een kop van louter nullen ook nul, en omdat het nulcodewoord bij elke lineaire code
  geldig is, zou ruis die de decoder daarheen trekt een "geldige" kop opleveren — een
  spookstation met roepnaamhash 0. Gemeten: met beginstand nul kwamen zulke spookkoppen er
  regelmatig doorheen, met beginstand enen geen enkele in 3200 kandidaten.
- **Datablokken**: elk 512 codebits = 256 symbolen, met een polar-code waarvan de snelheid
  zich aanpast (niveau 0..4 → 128/192/256/320/384 informatiebits, codesnelheid 0,25 tot 0,75).
  Elk blok heeft een eigen CRC-16, zodat per blok vaststaat of het goed is.
- **Robuuste niveaus 5 en 6** (96 en 80 informatiebits, codesnelheid 0,19 en 0,16) zijn er voor
  blokken die koste wat kost mee moeten komen. Niveau 5 draagt het identificatieblok van CQ,
  CONN en CONNACK: daarmee is dat blok sterker beschermd dan de kop, zodat een station dat je
  hoort ook te lezen is. Gemeten in ruis (CHAT-W, aandeel goede blokken): op −12 dB haalt
  niveau 0 niets, niveau 5 zeventig procent en niveau 6 achtentachtig; op −11 dB respectievelijk
  69, 97 en 98 procent. Boven niveau 5 is niet het blok meer de zwakste schakel maar de kop.
  De snelheidsaanpassing gebruikt alleen 0..4; 5 en 6 worden per bursttype gekozen.
- **Pilots**: elke 16 symbolen één bekend symbool, voor frequentie- en faseschatting. Ze zitten in
  elke symboolstroom, dus in het kopblok én in elk datablok; de stroom begint met een pilot
  (positie 0, 17, 34, …). Een kopblok of datablok van 256 symbolen is met pilots 272 symbolen
  lang. Bij verweving houdt elke stroom zijn eigen pilots.
- **Verweving**: kop en eerste datablok staan niet achter elkaar maar om en om; even symbolen
  zijn kop, oneven zijn blok. Een burst wordt er geen symbool langer van, want beide zijn even
  lang. Een korte fading-dip raakt nu beide stromen half in plaats van één helemaal, en daar
  komen de codes wél overheen. Gemeten met een dip van 20 dB over 30% van de burst: achter
  elkaar bleef 3 van de 12 bursts compleet, gevlochten 12 van de 12 (CHAT-W, −6 dB); voor
  CHAT-N op −10 dB 30% tegen 100%. In ruis zonder dip verandert er niets, want het is enkel
  een andere volgorde. Bursts zonder datablok (bevestiging, afsluiting) hebben niets om mee te
  vlechten en blijven aaneengesloten; de ontvanger probeert de gevlochten vorm eerst en valt
  daarna terug. Omdat de kop nu tot het einde van het eerste blok doorloopt, kan hij pas
  gelezen worden als dat blok binnen is.

De decodering gebruikt een symbool-lijstdecoder (CA-SCL over Q=4) in plaats van bit-gewijze
decodering na een 4-FSK-demodulator; dat scheelt ongeveer 1,2 dB.

### 3. Kopblok (96 bits)

Type (3) · afzenderhash (16) · geadresseerdehash (16) · sessie (3) · volgnummer (5) ·
aantal datablokken (5) · snelheidsniveau (3) · vlaggen (4) · signaalrapport (6) ·
blokken in de ronde (5) · rondenummer (2) · bevestigingsbitmap (16) · ronde van de bitmap (2) ·
reserve (10).

De reservebits staan op nul en de vlaggen gebruiken drie van hun vier bits. Een ontvanger mag
een kopblok weigeren waarin dat niet klopt, en hoort dat ook te doen: de CRC-16 laat ongeveer
één op de 65536 willekeurige patronen door en de lijstdecoder probeert er acht per burst, dus
een monitor die een hele band afzoekt vangt zonder die toets af en toe een spookstation. Dat
geldt net zo voor de velden die bij een type vastliggen: CQ, CONN en CONNACK dragen altijd
precies één identificatieblok op niveau 5, een CQ is aan niemand gericht en hoort bij geen
sessie, ACK en DISC dragen geen datablokken en staan met het niveauveld op nul, en bij DATA
past het volgnummer plus het aantal blokken binnen de ronde. Een versie die de reservebits in
gebruik neemt, breekt daarmee de verenigbaarheid met oudere ontvangers.

**Kort kopblok (49 bits)**, alleen voor DATA en ACK binnen een lopende verbinding, met een eigen
CRC-16-beginwaarde (0xA5A5 in plaats van 0xFFFF). De 49 bits plus CRC-16 worden polar-gecodeerd
met N=256 (128 symbolen, met pilots 136), de helft van het lange kopblok:

| Bits | Veld |
|---|---|
| 0–2 | type (alleen DATA of ACK) |
| 3–7 | sessiemerk (5 bits, uit beide roepnaamhashes en het sessienummer) |
| 8–11 | volgnummer van het eerste datablok (4 bits) |
| 12–16 | aantal datablokken in deze burst (5 bits) |
| 17–20 | aantal blokken in de ronde, min één (4 bits) |
| 21–23 | snelheidsniveau (3 bits) |
| 24–25 | rondenummer (2 bits) |
| 26–41 | bevestigingsbitmap (16 bits) |
| 42–43 | ronde van de bitmap (2 bits) |
| 44–47 | signaalrapport in stappen van 2 dB, −16 tot +14 (4 bits) |
| 48 | vlag: laatste ronde van dit bericht |

Het korte kopblok heeft geen reservebits; elk ander type dan DATA of ACK in de korte vorm wordt
geweigerd.

Het **identificatieblok** (in CQ, CONN en CONNACK) bevat roepnaam en locator als één getal in
grondtal 39 over het alfabet A–Z, 0–9, `/` en spatie, met 0 als eindteken: vijftien tekens in
80 bits. Dat is nodig omdat niveau 5 minder ruimte biedt dan platte tekst zou vragen, en het
levert meteen twee tekens meer dan de oude vorm. Past het niet, dan gaat eerst de verfijning van
de locator eraf (zes tekens worden vier), dan de locator zelf, en pas als laatste de staart van
de roepnaam.

Types: CQ, CONN, CONNACK, DATA, ACK, DISC, PING. Roepnamen gaan als 16-bits hash over de lucht:
de roepnaam in hoofdletters, zonder spaties aan begin en eind, gaat door 32-bits FNV-1a
(beginwaarde 2166136261, priemgetal 16777619); dat wordt naar 16 bits gevouwen met
`(h ^ (h >> 16)) & 0xFFFF`, en een uitkomst 0 wordt 1, zodat hash 0 nooit een echt station is; de volledige roepnaam staat in het eerste bericht van een verbinding, zodat lengte
geen beperking is.

### 4. Protocol

1. **CQ** — een station zendt periodiek of op verzoek een CQ-burst met roepnaam en locator. Wie
   dat hoort, ziet het station in de lijst verschijnen met een signaalrapport.
2. **Verbinden** — CONN / CONNACK, met wederzijds signaalrapport. Het station dat oproept
   neemt daarbij de audiofrequentie over waarop het de ander gehoord heeft, en het
   opgeroepen station antwoordt op de frequentie waarop de oproep binnenkwam; het hele QSO
   blijft zo op één plek in de band staan zonder dat iemand afstemt. Daaruit kiest elke kant een
   snelheidsniveau voor wat hij zélf uitzendt (adaptief, drempels Es/N0 6,0 / 7,5 / 9,0 / 10,5 dB).
3. **Gegevens** — een bericht wordt in blokken van (afhankelijk van het niveau) 14 tot 46 bytes
   geknipt en in **rondes van maximaal 16 blokken** verzonden. Het kopblok staat tot 24 datablokken
   per burst toe, maar binnen een verbinding gaan er dus hoogstens 16 in één burst; 17 tot 24 zijn
   ruimte voor later en een ontvanger moet ze kunnen lezen. De kop van elke burst draagt de
   bevestigingsbitmap van de tegenrichting mee, dus bevestigen kost geen extra uitzending
   (*piggyback*). Alleen de ontbrekende blokken worden herhaald (*selective repeat*).
4. **Luisteren voor zenden** — vóór elke uitzending meet het programma het vermogen in de eigen
   band tegenover dat ernaast; is het kanaal bezet, dan wacht het. Zo rijden twee stations niet
   over elkaar heen. Het wachten duurt hoogstens 150 s, langer dan de langste burst (CHAT-N,
   24 blokken: 146 s), zodat een vaste draaggolf het zenden niet eeuwig kan blokkeren.
5. **Verbreken** — DISC, of een time-out na het ingestelde aantal pogingen.
   Blijft een verbinding 10 minuten stil, dan vraagt een station met PING of de ander er
   nog is; die antwoordt met ACK. Na drie vragen zonder antwoord, minstens een minuut uit
   elkaar, sluit de verbinding.
6. **Kort kopblok** — binnen een lopende verbinding mag het kopblok in de korte vorm van
   49 bits (zie 3). Het draagt geen roepnamen maar een vijfbits sessiemerk dat uit beide
   roepnamen en het sessienummer volgt, en het heeft een eigen CRC-beginwaarde zodat een korte
   kop nooit als lange gelezen kan worden. Dat scheelt 43 % op een bevestiging, 23 % op een
   burst van één blok en 12 % op drie blokken.
7. **Baken** — een station kan op gezette tijden een CQ-burst over een rijtje banden laten
   lopen, zodat anderen weten dat het er is. Een baken is niets anders dan een gewone CQ.
8. **Postbus** — een bericht voor een station dat nu niet in de lucht is, wordt bewaard en
   vanzelf aangeboden zodra dat station weer gehoord wordt (standaard zeven dagen, daarna
   vervalt het). Dat is een afspraak in het programma, niet in de modus: over de lucht is het
   een gewoon bericht.

### 5. Tekstcompressie

Tekst gaat niet als ASCII over de lucht maar door een eigen compressor: LZ77 met een ingebouwd
woordenboek van ongeveer 5,4 kB (Nederlandse en Engelse amateurzinnen, veelgebruikte woorden,
afkortingen, lettertrigrammen), gevolgd door een adaptieve binaire rekencoder (bereikscodering,
zoals in LZMA). Gemeten over negen typische zinnen: **3,10 bits per teken** in plaats van 7 à 8.
Een zin van 70 tekens past zo in 21–28 bytes: vanaf niveau 2 (30 bytes per blok) één datablok.

### 6. Gemeten prestaties (simulatie)

Vrije frequentie en tijdstip, echte detectie, SNR in 2500 Hz.

**Eén datablok op het traagste niveau** (14 bytes, 40 pogingen per punt). Dit is de grens van de
modus:

| Profiel | 90 % in één keer goed tot | 50 % tot | duur van zo'n burst |
|---|---|---|---|
| **CHAT-W** | −10 dB | −11 dB | 4,9 s |
| **CHAT-M** | −12 dB | −13 dB | 7,9 s |
| **CHAT-N** | −14 dB | −14 dB | 12,6 s |

Elke stap naar een smaller profiel (W → M → N) levert twee decibel op; binnen een profiel scheelt
elk snelheidsniveau ongeveer één decibel (zie de tabel hieronder). Wat misgaat wordt herhaald, dus een paar dB
lager werkt ook nog, alleen trager.

**Bursts van vier blokken,** per snelheidsniveau:

| | niveau 0 | niveau 2 | niveau 4 |
|---|---|---|---|
| informatiebits per blok | 112 | 240 | 368 |
| bruto snelheid CHAT-W | 49 bit/s | 106 bit/s | 162 bit/s |
| bruto snelheid CHAT-N | 19 bit/s | 41 bit/s | 63 bit/s |
| **CHAT-W werkt tot** | −10 dB | −8 dB | −6 dB |
| **CHAT-N werkt tot** | −14 dB | −12 dB | −10 dB |

(“werkt tot” = ≥ 94 % van de blokken in één keer goed.)

Onder −11 dB is in CHAT-W niet de decodering maar de **preamble-detectie** de grens
(100 % bij −11 dB, 70 % bij −13 dB); in CHAT-N, waar de preamble 1,0 s duurt in plaats van
0,4 s, haalt de detectie nog 85 % bij −16 dB.

**Valse koppen.** De CRC-16 van het kopblok laat ongeveer één op de 65536 willekeurige patronen
door, en de lijstdecoder biedt er acht per burst aan. Wat daar doorheen komt, moet daarna nog
kloppen met wat een zender kan maken (reservebits nul, vlaggen binnen bereik, en per type de
vaste velden). Van vijf miljoen willekeurige patronen die de CRC passeren, overleeft **0,0005 %**
die toets in het lange kopblok en 0,83 % in het korte. Zonder die toets was dat 7,5 respectievelijk
8,5 %, en dan verschijnt er op een monitor die de hele band afzoekt af en toe een station dat niet
bestaat.

Rekentijd per burstanalyse: 120 ms (CHAT-W), 225 ms (CHAT-N) op één kern.

Volledig gesprek — verbinden, twee tekstberichten heen en weer, afsluiten:

| Kanaal | CHAT-W | CHAT-N |
|---|---|---|
| AWGN −4 dB | 71 s | — |
| AWGN −6 dB | 78 s | — |
| AWGN −8 dB | 99 s | — |
| AWGN −10 dB | 143 s | 203 s |
| AWGN −12 dB | — | 329 s |
| Watterson 1 ms / 0,5 Hz, −2 dB | 88 s | — |
| Watterson 1 ms / 0,5 Hz, −4 dB | 114 s | — |
| Watterson 1 ms / 0,5 Hz, −9 dB | — | 348 s |

Fading kost ongeveer 4 à 5 dB; de verbinding blijft staan en wordt vanzelf trager doordat de
adaptieve snelheid terugschakelt en ontbrekende blokken worden herhaald.


## Gebruik

Geen versleuteling; deze openbare specificatie maakt elke uitzending door iedereen decodeerbaar.

Plaats in de band: de segmenten voor smalbandige digimodes, waar het IARU-bandplan 500 Hz
toestaat — onder meer 3580–3590, 10140–10150 en 14070–14089 kHz. Niet in de 200 Hz-segmenten:
die zijn voor CW. Controleer altijd het bandplan en de bepalingen van je machtiging, en spreek
een frequentie af met het tegenstation.

