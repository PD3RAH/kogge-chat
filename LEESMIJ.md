# KOGGE Chat — bèta

> **⚠ BÈTA.** KOGGE Chat werkt en wordt in de lucht gebruikt, maar is nog in de testfase.
> Meld wat je tegenkomt (zie [Terugmelden](#terugmelden)). CAT werkt met bijna elke transceiver;
> tot nu toe zijn alleen de Icom IC-7300 en IC-9700 met een echte set beproefd.

**KOGGE Chat** is een nieuwe smalbandige digimode waarmee twee stations vrije tekst uitwisselen,
zoals een berichtendienst op je telefoon — op HF en even goed op VHF en UHF. Het is een
**volledig eigen ontwerp en geen vork** van een bestaand programma.

![KOGGE Chat in de dagstand, verbonden met een (gesimuleerd) station](docs/images/main.png)

**Nieuw: [KOGGE Monitor](https://github.com/PD3RAH/kogge-monitor)** — luister via een online SDR mee met je eigen KOGGE Chat-uitzendingen en zie wat er werkelijk aankomt (bèta, Windows).

**CAT voor bijna elke transceiver:** Icom (CI-V), Yaesu, Kenwood, Elecraft, FlexRadio en Xiegu
rechtstreeks, en vrijwel elke andere set via Hamlib (rigctld). PTT via CAT, RTS, DTR of VOX.

English: [README.md](README.md) · Website: [koggemode.org](https://koggemode.org)

## Installeren

**Nodig:** Windows 10 of 11 (64-bit), Edge of Chrome, de USB-audio van je set of een geluidskaart,
eventueel een CAT-verbinding.

1. Download `KOGGE-Chat-Setup-3.5.0.exe` bij **[Releases](../../releases)**.
2. *(Optioneel)* controleer het bestand in PowerShell met
   `Get-FileHash .\KOGGE-Chat-Setup-3.5.0.exe -Algorithm SHA256` en vergelijk met de SHA-256 bij de release.
3. Dubbelklik op het installatiebestand.
4. Toont Windows **"Uw pc wordt beschermd"** (SmartScreen)? Het installatieprogramma is niet
   digitaal ondertekend. Klik op **Meer informatie** en daarna **Toch uitvoeren**.
   ![SmartScreen: Meer info](docs/images/install-1-smartscreen.png)
   ![SmartScreen: Toch uitvoeren](docs/images/install-2-runanyway.png)
5. Sta wijzigingen toe (UAC). Het programma komt in `C:\Program Files\KOGGE Chat`.
6. Kies eerst de taal (Nederlands, English, Deutsch, Français, Español) en volg dan de stappen:
   *Welkom → Licentie (MIT) → Map → Installeren → Voltooien*.
   ![Welkomstscherm](docs/images/install-3-welcome-en.png)
   ![Licentie](docs/images/install-4-licence-en.png)
   ![Installatiemap](docs/images/install-5-folder-en.png)
   ![Installatie voltooid](docs/images/install-6-finish-en.png)
7. Start **KOGGE Chat** via het Startmenu of het bureaublad.

Verwijderen: *Instellingen → Apps → KOGGE Chat → Verwijderen*. Instellingen en logboek blijven in
`%APPDATA%\KOGGEChat` staan.

## Eerste start

Een korte wizard vraagt om **roepnaam en locator**, de **set** (model en COM-poort, of geen CAT met
PTT via VOX, RTS of DTR) en de **audio** (in- en uitgang van de set).

Op de set: **USB-D / DATA**, filter minstens 2,4 kHz, spraakprocessor en equalizer uit. Het
vermogen stel je in met PWR op de set; *Auto-ALC* houdt het audioniveau goed.

Klik bovenin op **Demo** om zonder set te oefenen: er gaat niets de lucht in, en een gesimuleerd
station roept CQ. De knop is oranje zolang de demo aanstaat; klik nog eens om terug te gaan naar
je set. KOGGE Chat start altijd in de normale modus.

**Waar in de band:** de smalbandige digisegmenten met 500 Hz, o.a. 3580–3590, 10140–10150 en
14070–14089 kHz; op 2 m 144,150–144,400 en op 70 cm 432,000–432,100 MHz. Niet in de 200 Hz-segmenten
voor CW. Controleer altijd het bandplan en je vergunningsvoorwaarden.

## Handleiding

Volledige handleiding in vijf talen: **[Nederlands](docs/manual/MANUAL-nl.md)** ·
[English](docs/manual/MANUAL-en.md) · [Deutsch](docs/manual/MANUAL-de.md) ·
[Français](docs/manual/MANUAL-fr.md) · [Español](docs/manual/MANUAL-es.md).
Het installatieprogramma is er in dezelfde vijf talen en zet de handleiding mee op je pc.
Het programma zelf is Nederlands, Engels en Duits (*Instellingen → Weergave → Taal*).

## Plaatjes

| Dag | Nacht |
|---|---|
| ![Dag](docs/images/main.png) | ![Nacht](docs/images/night.png) |

![Instellingen](docs/images/settings.png)

De plaatjes zijn gemaakt in de demo-modus met testroepnamen; `PA3TEST` is een gesimuleerd station. De installatieplaatjes tonen de Engelse taalkeuze.

## Een nieuwe mode, geen vork

KOGGE Chat is vanaf nul ontworpen en geschreven door Richard A. Hendriksen, PD3RAH. **Er is geen
code, tabel of protocol gebruikt uit WSJT-X (FT8/FT4/JS8), VARA, VarAC, Fldigi of een ander
bestaand programma.** Het hele modem staat in `modem/`, in Go met alleen de standaardbibliotheek.

- **Modulatie:** 4-FSK, drie profielen: CHAT-W 480 Hz, CHAT-M 300 Hz, CHAT-N 187,5 Hz.
- **Synchronisatie:** eigen preamble van 48 symbolen, zoeken over de hele doorlaat, geen klok.
- **Foutcorrectie:** polar codes met CRC-ondersteunde lijstdecodering op symboolniveau (Q=4).
- **Protocol:** CQ, verbinden, bevestiging mee in elke burst, alleen ontbrekende blokken herhalen,
  adaptieve snelheid in zeven niveaus.
- **Tekst:** eigen compressie (LZ77 met amateurwoordenboek + rekencoder), ±3,1 bit per teken.
- **Gevoeligheid:** tot ongeveer −10 dB (CHAT-W) en −14 dB (CHAT-N) in 2500 Hz.

De volledige specificatie: [docs/SPEC.md](docs/SPEC.md) · [docs/SPEC-EN.md](docs/SPEC-EN.md).

## Terugmelden

- **Fouten en ideeën:** open een [issue](../../issues) met versie, set, Windows-versie en zo
  mogelijk `kogge.log` uit `%APPDATA%\KOGGEChat`.
- **E-mail:** feedback@koggemode.org
- **In het programma:** *Instellingen → Feedback*.

## Makers

Ontworpen en onderhouden door Richard A. Hendriksen, PD3RAH. Delen van de code en de documentatie
zijn geschreven met hulp van AI (Claude); alle ontwerpkeuzes, het testen in de lucht en de
verantwoordelijkheid voor het programma liggen bij hem.

## Licentie

MIT — © 2026 Richard A. Hendriksen, PD3RAH.

De bèta's vallen onder MIT. De eerste definitieve versie gaat naar de **European Union Public
Licence (EUPL) v1.2**; uitgebrachte bèta's blijven MIT. Bijdragen: zie
[CONTRIBUTING.md](CONTRIBUTING.md).
