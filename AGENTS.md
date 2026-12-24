# Werkafspraken voor AI-assistenten (Claude, ChatGPT/Codex, …)

Project: **KOGGE Chat** — Windows-programma voor de digitale mode KOGGE (HF/VHF/UHF).
Eigenaar: Richard A. Hendriksen, PD3RAH. Taal van overleg: **Nederlands**.
Repository: https://github.com/PD3RAH/kogge-chat · Site: https://koggemode.org

## Stand van deze map (24 december 2026)
- Branch **351-release** = testversie **3.5.1 bèta** (nog niet uitgebracht; main = 3.5.0 bèta).
- Alles wat er veranderd is: `git log --oneline v3.5.0-beta..351-release` en
  `git diff v3.5.0-beta..351-release`; samengevat in `CHANGELOG.md` onder 3.5.1.
- Belangrijkste onderdelen om te controleren:
  1. Veilig zendpad: `engine.go` zendVeilig (audio-uitgang eerst, geen audio bij PTT-fout, PTT
     altijd los, ook bij panic); `audio.go` controleerUitgang; `audio_windows.go` devID/Check.
  2. Hamlib: `rigctld.go` (opvraag zonder RPRT, strikte RPRT, verbinding opnieuw na time-out).
  3. ARQ: `modem/chatlink.go` sessiecontrole bij lange kop; postbus-volgnummer (`postbus.go`).
  4. Auto-ALC: `cat.go` Meters.ALCOK; PTT-opdracht onderbreekt meterrij (Icom/Hamlib).
  5. Logboek: band/frequentie van het begin van het contact; ADIF met één schrijver.
  6. WinMM-foutafhandeling, geserialiseerde herconfiguratie, decompressie, Notch.
  7. Interface: knop Handleiding, Uitleg in 3 talen, compacte indeling, waterval versleepbaar,
     A-/A+, Gehoord (wissen, sterkste bovenaan), statusvlag in kleur, linkerkolom inklapbaar.
- Review 24-12 (Claude, ChatGPT, Copilot) verwerkt: `review_gpt_test.go`, `review_drie_test.go`.
  Klokafwijking meten: `KLOKDRIFT=1 go test -run Klokdrift -v ./modem`.
- Bij elke opgeloste fout hoort een test (o.a. `zendveilig_test.go`, `rigctld_test.go`,
  `modem/oudesessie_test.go`, `alcgeldig_test.go`, `logband_test.go`, `postbusseq_test.go`).
- Later (niet in 3.5.1): bediening op afstand via het netwerk (met wachtwoord), Linux-uitgave,
  Japanse vertaling, versie 4: CHAT-S (94 Hz) met frequentievolging, QO-100, EUPL 1.2.

## Opdracht voor een review
Beoordeel de wijzigingen sinds v3.5.0-beta kritisch: correctheid, concurrency, fail-safe
gedrag van PTT/TX, en regressies. Draai `go vet ./...`, `go test ./...` (en waar mogelijk
`go test -race ./...`) en `python3 tools/taalcheck.py ui en de`. Meld bevindingen met bestand,
regel, ernst en een concreet scenario. Pas niets aan in main en push niets.

## Bouwen en testen
- Go 1.23. `go vet ./...` en `go test ./...` moeten slagen.
- `./build.sh` bouwt de Windows-exe en de NSIS-installer en draait de vertaalcheck
  (`python3 tools/taalcheck.py ui en de`): elke tekst in de interface moet in EN en DE bestaan.
- Linux-testbuild: `go build -o kc-linux .` en `./kc-linux -port 47399` (opent in de browser).
- Versienummer staat op drie plekken: `main.go`, `installer.nsi`, `res/kogge.rc` (de interface haalt het uit main.go).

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
