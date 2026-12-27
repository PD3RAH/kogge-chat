# KOGGE Chat — handleiding (bèta)

KOGGE Chat 3.6 · Richard A. Hendriksen, PD3RAH · https://koggemode.org

Andere talen: [English](MANUAL-en.md) · [Deutsch](MANUAL-de.md) · [Français](MANUAL-fr.md) · [Español](MANUAL-es.md)

De taal van het programma kies je rechtsboven in de kopbalk (NL · EN · DE), of onder *Instellingen → Weergave → Taal*.

## 1. Wat het is

KOGGE Chat is een smalbandige digimode voor een gesprek met één ander station: je typt een
bericht, dat wordt samengeperst tot een klein pakketje, uitgezonden, bij het tegenstation
uitgepakt en als bericht getoond. Het antwoord gaat dezelfde weg terug. Er is geen UTC-klok en
er zijn geen tijdvakken: je zendt wanneer je iets te zeggen hebt. Het programma luistert eerst of
het kanaal vrij is.

| Profiel | Breedte | Gebruik | Werkt tot ongeveer |
|---|---|---|---|
| breed (CHAT-W) | 480 Hz | normaal, het snelst | −10 dB |
| midden (CHAT-M) | 300 Hz | als breed het niet meer haalt | −12 dB |
| smal (CHAT-N) | 187,5 Hz | zwakke signalen, drukke band | −14 dB |

Alle drie blijven binnen de 500 Hz die het IARU-bandplan toestaat voor smalbandige digimodes.
KOGGE Chat praat alleen met KOGGE Chat (en met de chatmodus van het grote KOGGE-programma).
Het is geen FT8, PSK31 of VARA.

## 2. Installeren

1. Download `KOGGE-Chat-Setup-<versie>.exe` van koggemode.org of de releasepagina op GitHub.
2. Zegt Windows *"Uw pc wordt beschermd"* (SmartScreen)? Klik op **Meer informatie** en dan op
   **Toch uitvoeren**. Het installatieprogramma is nog niet digitaal ondertekend.
3. Kies je taal, daarna *Volgende → Akkoord → Installeren → Voltooien*.
4. Start KOGGE Chat via het bureaublad of het Startmenu. Het opent in een eigen venster
   (een Edge- of Chrome-appvenster).

## 3. Eerste start

Een korte wizard vraagt om:

1. **Station** — roepnaam en locator. Zonder die twee gaat er niets de lucht in. Hier staat ook het vinkje
   *Toon mij op de stationskaart*. Het staat aan: je roepnaam, locator en frequentie en de stations die
   je hoort gaan dan naar koggemode.org, geen berichten. Wil je dat niet, haal het dan weg; later kan dat
   onder *Instellingen → Melden*.
2. **Transceiver** — kies je model, of *Geen CAT* en stem met de hand af. Staat je set er niet bij?
   Gebruik Hamlib (rigctld), zie hoofdstuk 9.
3. **Audio** — de geluidskaart van de set, ingang en uitgang (vaak *USB Audio CODEC*).

Zonder set klik je bovenin op **Demo**: er gaat niets de lucht in, en een gesimuleerd station roept CQ
en praat terug. De knop wordt oranje en onderin staat *DEMO-MODUS*. Klik nog eens op **Demo** om
terug te gaan naar je set. KOGGE Chat start altijd in de normale modus, met je set.

Bij elke start vraagt het programma **"IC-7300 — klopt dat?"** (met de naam van jouw set) en
toont het de instellingen. Klik op **Ja, deze gebruik ik** of **Andere set kiezen**. Zo zend je
nooit met de instellingen van gisteren of van een andere set.

## 4. De transceiver instellen

Icom IC-7300 / IC-9700, menu *SET > Connectors > CI-V*:

| Instelling | Waarde |
|---|---|
| CI-V USB Port | Unlink from [REMOTE] |
| CI-V USB Baud Rate | 19200 (of dezelfde waarde als in KOGGE Chat) |
| CI-V Transceive | OFF |
| CI-V USB Echo Back | OFF |

Verder: *DATA MOD = USB*, werk in **USB-D**, filter minstens 2,4 kHz, spraakprocessor en
equalizer uit. In Windows meldt de set zich met twee USB-apparaten: kies voor CAT de COM-poort
*Silicon Labs CP210x USB to UART Bridge*. Bij de IC-9700 stel je DATA MOD en het USB-niveau per
band in.

**Vermogen en audioniveau.** Regel het vermogen met RF PWR op de set. Druk daarna op
**Instellen** naast *Auto-ALC*: het programma zendt een draaggolf en zoekt zelf het goede
audioniveau. Meer audio is niet meer vermogen; het maakt je signaal breder en slechter leesbaar.

## 5. Het scherm

| Deel | Wat je ziet |
|---|---|
| Bovenbalk | roepnaam, frequentie, actief profiel; klok, RX/ZENDEN-lamp, **Demo**, **Logboek**, **Instellingen**, **Handleiding**, volledig scherm, dag/nacht. Daaronder: de set, de CAT-status en de verbinding |
| Bandbalk | banden 160 m tot 23 cm, mode, kHz-invoer, afstemstap; breed/midden/smal |
| Waterval | het audiospectrum met de spectrumcurve erboven. Oranje band = waar jij CQ roept; gele wimpel met roepnaam en rapport = een gehoord station. Tijdens het zenden tekent de waterval een donkere regel met een rode markering waar jij in de lucht bent. **Wissen** (naast Contrast) maakt de waterval leeg |
| Het pad | rapport per ontvangen bericht, als staafjes |
| Verbinding | tegenstation, afstand en richting, audiofrequentie, snelheidsniveau, rapporten, blokken goed/fout; **Tune** (draaggolf van standaard 15 s, in te stellen onder *Instellingen → Transceiver → Tune-duur*; nog eens drukken stopt direct) en **Stop TX** |
| Zender | PO, SWR, ALC, Id en Vd uit de set (leeg zonder CAT; er wordt niets verzonnen) |
| Ontvangen | alles wat binnenkomt en uitgaat, met tijd en roepnaam |
| Gehoord | gehoorde stations met rapport, locator, afstand en frequentie. Klik er een aan om te verbinden |
| Nu in de lucht | KOGGE-stations die de stationskaart op koggemode.org het afgelopen halfuur zag, met band en frequentie. Klik er een aan en het programma zet band, modus en frequentie voor je goed (uit te zetten onder *Instellingen → Melden*) |
| Audio | ontvangstniveau, uitgangsniveau, Auto-ALC |
| Staat klaar | je skeds en de berichten die in de postbus wachten; **Sked…** en **Postbus…** |

Kleur in de waterval en de lijsten is signaalsterkte: blauw is zwak, oranje en geel zijn sterk.

## 6. Een verbinding maken

1. Kies een band in de bandbalk.
2. Klik op een rustige plek in de waterval: daar roep jij CQ.
3. Druk op **CQ** (F1), of wacht tot er onder **Gehoord** een station verschijnt.
4. Klik een station onder *Gehoord* aan, of typ de roepnaam en druk op **Verbinden** (F2).
5. Typ je bericht en druk op **Enter**. Shift+Enter is een nieuwe regel.
6. Achter je regel staat *verzenden…* en daarna **afgeleverd ✓** zodra het tegenstation alles
   heeft ontvangen.
7. **LOG QSO** zet de verbinding in het logboek; **Verbreken** beëindigt hem. Blijft het 10 minuten stil, dan vraagt KOGGE Chat vanzelf met een korte uitzending of het tegenstation er nog is; dat antwoordt ook vanzelf. Komt er na drie keer vragen niets terug, dan sluit de verbinding en komt het contact in het logboek.

**Afstemmen hoeft niet.** Het programma doorzoekt voortdurend de hele doorlaat (250–2500 Hz) en
decodeert elke KOGGE Chat-uitzending, waar die ook zit. Bij het verbinden zendt het op de
audiofrequentie van het tegenstation, zodat het hele QSO op één plek blijft.

Wat niet aankomt wordt per blok vanzelf herhaald, en de snelheid past zich aan het signaal aan
(niveau 0 tot 4).

## 7. Toetsen

| Toets | Actie |
|---|---|
| F1 · Alt+1 | CQ roepen |
| F2 · Alt+2 | verbinden met het ingevulde station |
| F3–F8 · Alt+3–Alt+8 | je eigen zinnen (aan te passen onder *Instellingen → Toetsen*) |
| F9 · Alt+9 | versturen |
| F10 · Alt+0 | zenden stoppen |
| Esc | onmiddellijk stoppen met zenden |
| Enter / Shift+Enter | versturen / nieuwe regel |

Een browservenster houdt een paar functietoetsen voor zichzelf (F1 opent hulp, F6 verplaatst de
focus). Werkt een F-toets niet, gebruik dan Alt met het cijfer.

## 8. Postbus, baken en proefuitzending

**Postbus.** Laat een bericht achter voor een station dat nu niet in de lucht is: druk op
**Postbus…**, vul roepnaam en bericht in en druk op *In de postbus leggen*. Laat het programma
aanstaan. Zodra het die roepnaam hoort, verbindt het, stuurt het bericht en verbreekt weer, ook als
jij er niet bij zit. Het moet het station zelf horen, dus blijf op de band waar je het verwacht.
Een bericht blijft een week staan en wordt hooguit twintig keer geprobeerd.

**Baken.** Om de zoveel minuten één korte CQ over een rijtje banden, zodat anderen weten dat je
er bent.

**Proef…** Een uitzending zonder tegenstation, om je eigen signaal te controleren met een online
ontvanger (WebSDR, KiwiSDR) of met KOGGE Monitor.

### Skeds
Een sked is een afspraak met een station. Klik onder *Staat klaar* op **Sked…** en vul datum en tijd
(UTC), roepnaam, band en eventueel de frequentie in kHz in. Vijf minuten van tevoren piept het
programma en toont een herinnering; op het afgesproken tijdstip zet het de band (en frequentie) goed
en vult het de roepnaam in. Afgelopen skeds verdwijnen na een halfuur vanzelf.

### Verslag na een verbinding
Als een verbinding eindigt, toont KOGGE Chat een kort verslag: duur, gemiddeld en laagste/hoogste
rapport hier, jouw gemiddelde rapport daar, de gebruikte snelheidsniveaus, blokken goed en fout, en
hoeveel blokken herhaald moesten worden. **Kopiëren** zet het op het klembord: handig voor een
testverslag van je set.

## 9. Andere sets (Hamlib)

Onder *Instellingen → Transceiver*, **Bron**:

- **Rechtstreeks** — CI-V (Icom), Yaesu, Kenwood/Elecraft/FlexRadio, Xiegu: kies model, COM-poort
  en baudrate. Alleen de IC-7300 en IC-9700 zijn met een echte set beproefd.
- **Hamlib (rigctld)** — voor bijna elke set. Start rigctld, bijvoorbeeld:
  ```
  rigctld -l                                  (lijst met modellen en hun nummer)
  rigctld -m 1035 -r COM4 -s 38400 -T 127.0.0.1 -t 4532
  ```
  Vul in KOGGE Chat 127.0.0.1 en poort 4532 in en druk op *Test CAT-verbinding*. Draait je
  logprogramma al rigctld (Log4OM, N1MM, WSJT-X), dan kun je die delen.

PTT gaat via CAT, of kies RTS, DTR of VOX met een aparte PTT-poort.

## 10. Waar in de band

De smalbandige digisegmenten waar 500 Hz is toegestaan, onder meer:

| Band | Segment |
|---|---|
| 80 m | 3580–3590 kHz |
| 30 m | 10130–10150 kHz |
| 20 m | 14070–14089 kHz |
| 2 m | 144,150–144,400 MHz |
| 70 cm | 432,000–432,100 MHz (niet 432,400–432,500: alleen bakens) |
| 23 cm | rond 1296,600 MHz |

Niet in de 200 Hz-segmenten: die zijn voor CW. De standaard-dialfrequenties zijn een vertrekpunt;
pas ze aan onder *Instellingen → Banden*. Controleer altijd je nationale bandplan en je
machtiging, en spreek een frequentie af met je tegenstation.

**Identificatie.** KOGGE Chat zendt je volledige roepnaam mee bij CQ, bij het opbouwen van een verbinding, minstens elke 4,5 minuut tijdens een verbinding en na het verbreken (een korte identificatieburst; het tegenstation ziet je in *Gehoord*). Controleer de regels van je eigen machtiging.

## 11. Als het niet lukt

| Probleem | Wat te doen |
|---|---|
| Geen stations | KOGGE Chat is nieuw; misschien is er niemand in de lucht. Kijk op de kaart op koggemode.org. Probeer eerst de demo-modus. |
| "COM4 openen mislukt" | Staat de set aan en zit de USB-kabel erin? Houdt een ander programma de poort vast? *Instellingen → Transceiver → Poort vrijmaken*. |
| Waterval met verticale strepen, ontvangst "--" | Er komt geen audio binnen: controleer de audio-ingang onder *Instellingen → Audio*. Staat de USB van de set uit, dan is ook zijn geluidskaart weg. |
| Melding *Er komt geen audio binnen* over de waterval | Het programma krijgt een tijd lang geen geluid, of alleen stilte. Staat de set aan en zit de USB-kabel erin? Is de goede ingang gekozen onder *Instellingen → Audio*? De melding verdwijnt zodra er geluid binnenkomt. |
| Set gaat niet in zenden | Controleer CAT-poort en baudrate, en de PTT-methode. |
| Lage rapporten | ALC te hoog. Regel het vermogen met RF PWR, niet met het audioniveau. |
| Blokken komen niet aan | Het programma zakt zelf terug; blijft het misgaan, kies dan een smaller profiel. |

## 12. Bestanden

| Wat | Waar |
|---|---|
| Instellingen, postbus, `kogge.log` | `%APPDATA%\KOGGEChat` |
| Logboek (ADIF, MODE=MFSK, SUBMODE=KOGGECHAT) | `Documenten\KOGGE Chat\koggechat_log.adi` |

Het programma heeft geen beheerdersrechten nodig en schrijft nergens anders. Naar een andere pc?
Neem beide mappen mee.

## 13. Terugmelden

Dit is een bèta. Meld problemen en ideeën met het tekstballonnetje bovenin (of *Instellingen → Feedback*): vul je set, computer, besturingssysteem en eventuele foutmelding in, en voeg zo nodig een schermafdruk toe (Win+Shift+S, daarna Ctrl+V in het formulier). Of, per e-mail aan
feedback@koggemode.org, of als issue op GitHub. Vermeld de versie (rechtsonder), je set en je
Windows-versie.

## 14. Bediening op afstand (vanaf 3.6)

Met bediening op afstand gebruik je KOGGE Chat vanaf een andere pc, een telefoon of een tablet. De set, de geluidskaart en KOGGE Chat zelf blijven op de pc in de shack; het andere apparaat krijgt alleen het scherm. Er gaat geen geluid over het netwerk, dus een gewone mobiele verbinding is genoeg.

Op afstand kun je chatten, CQ roepen, verbinden, van band wisselen en Tune gebruiken. Instellingen, COM-poort en updates kunnen alleen op de pc in de shack. Laat KOGGE Chat daar openstaan: sluit je het venster, dan stopt ook de bediening op afstand.

**Veiligheid**

- Valt de verbinding met het apparaat weg terwijl KOGGE Chat zendt, dan stopt het zenden binnen ongeveer 15 seconden en wordt een lopende verbinding netjes verbroken.
- De rode knop **Stop TX** staat op afstand altijd in beeld.
- Het apparaat op afstand stuurt elke paar seconden een teken van leven. Valt de telefoon in slaap of zet je hem op zak, dan stopt het zenden ook. Houd het scherm aan tijdens een verbinding.
- Postbusberichten en skeds klaarzetten kan alleen in de shack: die kunnen veel later vanzelf gaan zenden.
- Van buiten je eigen netwerk kun je alleen inloggen als tweestapsinlog aanstaat.
- Kijk ook naar de regels die bij je machtiging horen voor het bedienen van je station op afstand.

### A. In je eigen netwerk

1. Open op de pc *Instellingen → Op afstand*. Vink **Bediening op afstand aan** aan, kies een wachtwoord van minstens 8 tekens en klik op **Toepassen**.
2. Windows vraagt de eerste keer of KOGGE Chat het netwerk op mag. Kies **Privénetwerken**.
3. Scan de QR-code met je telefoon of tablet; die moet op hetzelfde wifi-netwerk zitten. Staan er meer adressen, dan is het bovenste meestal het goede. Adressen met "virtueel" (WSL, VirtualBox) werken meestal niet.
4. De eerste keer waarschuwt de browser dat hij het certificaat niet kent. Dat klopt: het is het eigen certificaat van je pc. Vergelijk eventueel de vingerafdruk en ga door.
5. Log in met je wachtwoord. Onder *Ingelogde apparaten* zie je elk apparaat; daar kun je het ook weer afmelden.

### B. Onderweg met een VPN (het makkelijkst)

Zet het gratis programma **Tailscale** op de pc in de shack en op je telefoon, tablet of laptop, en log op allebei in met hetzelfde account. Daarna staat bij *Op afstand* een extra adres (100.x.x.x) met "VPN (onderweg)". Scan dat adres; het werkt dan overal, ook via 4G. Je hoeft niets aan je router te veranderen.

### C. Via internet met je router

Hiermee bereik je KOGGE Chat vanaf elke browser, bijvoorbeeld op je werk, zonder extra programma. Je pc staat dan wel open op internet; doe daarom alle stappen.

1. **Tweestapsinlog aanzetten (verplicht).** Klik bij *Tweestapsinlog* op **Tweestapsinlog instellen**. Scan de code met een authenticator-app (bijvoorbeeld Google Authenticator of Microsoft Authenticator), vul de code van 6 cijfers in en klik op **Bevestigen**. Voortaan is bij het inloggen naast het wachtwoord ook die code nodig.
2. **Een vaste naam (DDNS).** Je thuisadres op internet kan veranderen. Maak op duckdns.org een gratis naam aan, bijvoorbeeld `mijncall.duckdns.org`. Zet in je router bij *DDNS* de aanbieder op **DuckDNS** en vul de naam en het token van DuckDNS in.
3. **Een vast adres voor je pc.** Geef je pc in de router een vast adres (*IP-adres reservering* of *DHCP-reservering*). Het MAC-adres vind je op de pc met `ipconfig /all`: het *Fysiek adres* bij de netwerkverbinding met jouw IPv4-adres.
4. **Port forwarding.** Stuur in de router de buitenpoort **443** (TCP) door naar het adres van je pc, poort **47450** (of de poort die bij *Op afstand* staat). Neem 443: netwerken op het werk of in een hotel laten meestal alleen 80 en 443 door. Gebruikt je router poort 443 zelf, bijvoorbeeld voor beheer op afstand, zet dat dan uit.
5. **In KOGGE Chat.** Vul bij *Via internet* je **Domeinnaam** in (bijvoorbeeld `mijncall.duckdns.org`), vink **Certificaat van Let's Encrypt aanvragen** aan en klik op **Toepassen**. KOGGE Chat vraagt dan zelf een certificaat aan en vernieuwt het ook zelf. Na een minuut staat er "geldig tot" met een datum.
6. **Testen.** Zet de wifi op je telefoon uit en open via 4G `https://mijncall.duckdns.org/`. Log in met je wachtwoord en de code uit de app.

Logt iemand van buitenaf in, dan verschijnt er een melding op het scherm in de shack en komt het in `kogge.log`. Na 20 foute pogingen van buitenaf binnen 10 minuten gaat inloggen van buiten een kwartier dicht; vanaf je eigen netwerk kun je dan gewoon blijven inloggen.

Lukt het certificaat niet? Controleer de port forwarding en de DDNS-naam. Vergelijk ook het internetadres (WAN-IP) in je router met wat wieismijnip.nl laat zien: zijn ze verschillend, dan gebruikt je provider gedeelde adressen (CGNAT) en werkt port forwarding niet. Gebruik dan B.

### D. Cloudflare Tunnel (als je een eigen domein bij Cloudflare hebt)

Vul bij *Via internet* de naam van de tunnel in als **Domeinnaam** (zonder Let's Encrypt aan te vinken); KOGGE Chat accepteert alleen namen die het kent. Installeer `cloudflared` op de pc en maak in Cloudflare Zero Trust een tunnel met een *public hostname* naar `https://localhost:47450`, met *No TLS Verify* aan. Zet er een *Access*-regel voor met alleen je eigen e-mailadres. Je router hoeft dan niet open; KOGGE Chat herkent het echte adres van de bezoeker achter de tunnel.

### Als het niet lukt

- **De telefoon vindt het adres niet:** zit hij op hetzelfde netwerk? Heb je bij de vraag van Windows *Privénetwerken* gekozen?
- **"Te vaak geprobeerd":** wacht de tijd af die erbij staat.
- **De code klopt niet:** zet de tijd op je telefoon op automatisch. Een code werkt maar één keer; neem anders de volgende.
- **Telefoon kwijt:** klik op de pc bij *Tweestapsinlog* op **Opnieuw instellen** en meld bij *Ingelogde apparaten* alles af.

KOGGE Chat is vrije software onder de MIT-licentie.
