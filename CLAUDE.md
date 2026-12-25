# CLAUDE.md: werkafspraken voor Claude Code

Lees ook `AGENTS.md` en `CHANGELOG.md`.

## Wie en wat
- Eigenaar: Richard A. Hendriksen, **PD3RAH**. Overleg en antwoorden in het **Nederlands**,
  beknopt en technisch precies.
- KOGGE Chat: Go-programma (Windows; Linux en macOS in ontwikkeling) voor de digitale chatmode
  KOGGE. De interface staat in `ui/`, de modem in `modem/`, de installer in `installer.nsi`.
- Repo's: PD3RAH/kogge-chat en PD3RAH/kogge-monitor.

## Branches en uitgaven
- **main** = laatste publieke versie. **Nooit** iets naar main zonder uitdrukkelijk OK van
  Richard. Geen force-push.
- Werk op een eigen branch, bijvoorbeeld `36-afstand` (3.6.0) of `mac-test`. Pushen naar zo'n
  branch mag.
- Releases, tags, de site en berichten op Facebook of YouTube doet Richard zelf, of alleen na
  zijn uitdrukkelijk OK. Site-zips mogen nooit `beheer/data` of `spot/data` overschrijven.

## Commits
- Auteur: `Richard A. Hendriksen, PD3RAH` <319347234+PD3RAH@users.noreply.github.com>
- Bericht in het Nederlands; sluit af met
  `Co-Authored-By: Claude <noreply@anthropic.com>`

## Privacy en testgegevens
- In tests, schermafbeeldingen en voorbeelden **alleen** testroepnamen gebruiken: PA3TEST,
  PE1DEMO, PD0DEMO, DL0DEMO, ON0DEMO of Q-prefixen. Locators met 4 tekens (JO22).
- Nooit publiceren of naar externe diensten sturen: Richards privémailadres, zijn eigen
  DuckDNS-naam of token, IP- of MAC-adressen, TOTP-geheimen. Voor KOGGE gebruik je
  feedback@koggemode.org.

## Controles: allemaal groen vóór elke commit
```
go vet ./...
GOOS=windows go vet .
go test ./...
go test -race .            # op Windows: alleen met gcc (CGO); anders in WSL/Ubuntu
python tools/taalcheck.py ui en de
```
- Bouwen: `bash build.sh` (exe + NSIS-installer + taalcontrole).
- Bij elke opgeloste fout hoort een test die op de oude code faalt.
- Nieuwe meldingen en teksten moeten in NL, EN en DE (`taal_meldingen.go`, `ui/talen.js`).
- GitHub Actions (`.github/workflows/controle.yml`) draait dit plus staticcheck, govulncheck
  en een korte fuzzronde bij elke push.

## Zendveiligheid (niet verzwakken)
- `zendVeilig`: eerst de audio-uitgang openen, dan PTT (via `zetPTTAan`, onder `pttMu`, met
  de controle van het zendrecht), dan 60 ms voorloop, dan afspelen; de PTT gaat altijd weer los.
- Bovenaan elke goroutine die tijdens het zenden kan draaien: `defer e.vangPanic(...)`.
- Volgorde van sloten: `Afstand.opdrachtMu` → `Engine.pttMu` → `Engine.mu` / `Afstand.mu`.
- `haltGen`: een burst van vóór een Halt gaat niet meer uit.
- Identificatie: binnen `IDInterval` (270 s) en na DISC de volledige roepnaam.

## Testen met de set
- Echte apparatuur: Icom IC-7300 (HF/6 m) en IC-9700 (2 m/70 cm/23 cm). Gebruik CAT-PTT
  en zorg dat de Time-Out Timer (CI-V) van de set aan staat.
- Na een wijziging aan zenden, PTT of afstand: Richard test in de shack volgens
  `TESTLIJST.txt` of de testlijst in het gesprek.
