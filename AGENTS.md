# Werkafspraken voor AI-assistenten (Claude, ChatGPT/Codex, …)

Project: **KOGGE Chat** — Windows-programma voor de digitale mode KOGGE (HF/VHF/UHF).
Eigenaar: Richard A. Hendriksen, PD3RAH. Taal van overleg: **Nederlands**.
Repository: https://github.com/PD3RAH/kogge-chat · Site: https://koggemode.org

## Stand van deze map (23 december 2026)
- Basis: GitHub `main` = uitgebrachte **3.5.0 bèta**.
- Nog **niet gecommit**, bedoeld voor **3.5.1** (zie `git status` / `git diff`):
  1. statusregel "verzenden…" vertaald (`ui/app.js`);
  2. "afgeleverd ✓" blijft na herladen (`chatengine.go`, test `afgeleverd_test.go`);
  3. demo antwoordt in de gekozen taal (`server.go`);
  4. tabblad Uitleg/Help/Hilfe in NL/EN/DE (`ui/index.html` blokken `data-uitleg`, `ui/talen.js` zetTaal);
  5. handleidingen: kop 3.5, taal kiezen via de kopbalk, "Geen CAT" (`res/manual`, `docs/manual`);
  6. `CONTRIBUTING.md` + licentiezin in README/LEESMIJ (bèta's MIT, definitieve versie EUPL 1.2).
- Nog te bouwen voor 3.5.1: knop **Handleiding** in de kopbalk (zoals in KOGGE Monitor), die de
  handleiding als nette pagina opent in de gekozen taal; Startmenu-snelkoppeling daarnaar laten wijzen.
- Later: bediening op afstand via het netwerk (met wachtwoord), Linux-versie, Japanse vertaling.

## Bouwen en testen
- Go 1.23. `go vet ./...` en `go test ./...` moeten slagen.
- `./build.sh` bouwt de Windows-exe en de NSIS-installer en draait de vertaalcheck
  (`python3 tools/taalcheck.py ui en de`): elke tekst in de interface moet in EN en DE bestaan.
- Linux-testbuild: `go build -o kc-linux .` en `./kc-linux -port 47399` (opent in de browser).
- Versienummer staat op vier plekken: `main.go`, `installer.nsi`, `res/kogge.rc`, `ui/index.html`.

## Vaste regels
- **Nooit** echte roepnamen in tests, demo's of schermafbeeldingen. Alleen PA3TEST, PE1DEMO,
  PD0DEMO, xx0DEMO-vormen (DL0DEMO, ON0DEMO) of roepnamen met Q-prefix.
- Locator in schermafbeeldingen alleen met 4 tekens (JO22), nooit 6.
- Geen privé-mailadressen in code, documentatie of berichten; voor KOGGE: feedback@koggemode.org.
- Commits: naam `Richard A. Hendriksen, PD3RAH`,
  e-mail `319347234+PD3RAH@users.noreply.github.com`.
- **Niets pushen, taggen of publiceren** zonder uitdrukkelijk akkoord van Richard.
- "Nog niets bouwen" betekent: alleen de gevraagde code aanpassen, geen build of release.
- De webserver luistert bewust alleen op 127.0.0.1 (`lokaalwacht.go`): het programma kan de
  zender aansturen. Daar niet aan tornen zonder beveiligd ontwerp (wachtwoord) en akkoord.
- Wijzigingen klein en gericht houden; Nederlandse namen in de code (zoals nu) aanhouden.

## Waar wat staat
- `*.go` — server, CAT (`cat.go`, `yaesu.go`, `kenwood.go`, `rigctld.go`), audio, chatlogica.
- `modem/` — de KOGGE-modem, foutcorrectie en tekstcompressie (`textcomp.go`).
- `ui/` — interface (HTML/JS), vertalingen in `ui/talen.js`.
- `res/` — handleidingen (`res/manual`), licentie, iconen; `docs/` — SPEC, handleidingen, plaatjes.
- `CHANGELOG.md` — per versie bijwerken bij een release.
