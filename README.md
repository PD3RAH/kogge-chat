# KOGGE Chat — beta

> **⚠ BETA SOFTWARE.** KOGGE Chat works and is used on the air, but it is still being tested.
> Expect rough edges, and please report what you find (see [Feedback](#feedback)).
> CAT works with almost every transceiver; so far only the Icom IC-7300 and IC-9700 have been tested on a real radio.

**KOGGE Chat** is a new narrowband digital mode for amateur radio in which two stations
exchange free text, like a messaging app — on HF and equally well on VHF and UHF.
It is an **original design, not a fork** of any existing program (see
[A new mode, not a fork](#a-new-mode-not-a-fork)).

![KOGGE Chat in day mode, connected to a (simulated) station](docs/images/main.png)

- **Free text, no clock.** No UTC timing, no fixed periods: a station transmits when it has something to say.
- **Narrow.** 480 Hz, 300 Hz or 187.5 Hz — inside the 500 Hz IARU Region 1 limit for narrowband digimodes.
- **Weak signals.** Down to about −14 dB SNR (CHAT-N, 2500 Hz reference); the link slows down rather than breaks.
- **No tuning.** The receiver searches the whole passband (250–2500 Hz); the contact stays on one audio frequency.
- **Reliable.** Acknowledgements ride along in every burst; only missing blocks are repeated.
- **CAT for almost every transceiver.** Icom (CI-V), Yaesu, Kenwood, Elecraft, FlexRadio and Xiegu directly, and practically any other radio through Hamlib (rigctld). PTT via CAT, RTS, DTR or VOX.
- **Demo mode.** Try the program without a radio: a simulated station that really speaks KOGGE Chat.

Website: **[koggemode.org](https://koggemode.org)** · Nederlandse uitleg: [LEESMIJ.md](LEESMIJ.md)

**New: [KOGGE Monitor](https://github.com/PD3RAH/kogge-monitor)** — listen to your own KOGGE Chat transmissions through an online SDR and see what really arrives (beta, Windows).

---

## Contents

1. [Download and install](#download-and-install)
2. [First start](#first-start)
3. [Manual](#manual) · [Screenshots](#screenshots)
4. [A new mode, not a fork](#a-new-mode-not-a-fork)
5. [Technical summary](#technical-summary)
6. [Building from source](#building-from-source)
7. [Feedback](#feedback)
8. [Privacy](#privacy) · [Verifying a download](#verifying-a-download) · [Credits](#credits)
9. [Licence](#licence)

---

## Download and install

**Requirements:** Windows 10 or 11 (64-bit), Microsoft Edge or Google Chrome (the interface opens
as an app window), a sound card or the radio's USB audio, and optionally a CAT connection.

1. Go to **[Releases](../../releases)** and download `KOGGE-Chat-Setup-3.5.1.exe`.
2. *(Optional)* check the download. In PowerShell:
   ```powershell
   Get-FileHash .\KOGGE-Chat-Setup-3.5.1.exe -Algorithm SHA256
   ```
   The result must match the SHA-256 published with the release.
3. Double-click the installer.
4. **Windows SmartScreen** may show *"Windows protected your PC"*. The installer is not
   code-signed. Click **More info**, then **Run anyway**.
   ![SmartScreen: More info](docs/images/install-1-smartscreen-en.png)
   ![SmartScreen: Run anyway](docs/images/install-2-runanyway-en.png)

   <sub>The two SmartScreen pictures are drawn after the English Windows dialog.</sub>
5. Allow the installer to make changes (UAC prompt) — it installs to `C:\Program Files\KOGGE Chat`.
6. Choose your language (English, Nederlands, Deutsch, Français, Español), then follow the steps:
   *Welcome → Licence (MIT) → Folder → Install → Finish*.

   ![Language choice](docs/images/install-0-language-en.png)
   ![Installer welcome page](docs/images/install-3-welcome-en.png)
   ![Licence](docs/images/install-4-licence-en.png)
   ![Install folder](docs/images/install-5-folder-en.png)
   ![Installer finished](docs/images/install-6-finish-en.png)
7. Start **KOGGE Chat** from the Start menu or the desktop shortcut.

**Uninstall:** *Settings → Apps → KOGGE Chat → Uninstall*. Your settings and log are kept in
`%APPDATA%\KOGGEChat` and can be deleted by hand.

## First start

On first start a short wizard asks for:

1. **Call sign and locator** (e.g. `PA3TEST`, `JO22`).
2. **Radio**: model and COM port for CAT, or *no CAT* (PTT via VOX, RTS or DTR).
3. **Audio**: the radio's USB audio input and output (e.g. *USB Audio CODEC*).

On the radio: **USB-D / DATA mode**, filter at least 2.4 kHz wide, speech processor and
equaliser off. Set the RF power with the radio's PWR control; *Auto-ALC* keeps the audio level right.

**Not sure yet?** Click **Demo** in the header: nothing is transmitted, and a simulated station
calls CQ so you can try connecting and chatting. The button turns orange while demo mode is on;
click it again to go back to your radio. KOGGE Chat always starts in normal mode.

**Where on the band:** the narrowband digital segments where 500 Hz is allowed — among others
3580–3590, 10140–10150 and 14070–14089 kHz; on VHF/UHF 144.150–144.400, 432.000–432.100 MHz.
Not in the 200 Hz CW segments. Always check your band plan and licence conditions.

Using it: click **CQ**, or click a station under **Heard** to connect. Type a message and press
**Enter**. A ✓ *delivered* appears when the other station has received it completely.

## Manual

Full user manual in five languages: **[English](docs/manual/MANUAL-en.md)** ·
[Nederlands](docs/manual/MANUAL-nl.md) · [Deutsch](docs/manual/MANUAL-de.md) ·
[Français](docs/manual/MANUAL-fr.md) · [Español](docs/manual/MANUAL-es.md).
The installer is available in the same five languages and installs the manual too.
The program itself is in English, Dutch and German (*Settings → Display → Language*).

## Screenshots

| Day | Night |
|---|---|
| ![Day mode](docs/images/main.png) | ![Night mode](docs/images/night.png) |

![Settings: station, radio, audio, bands, reporting, log, display](docs/images/settings.png)

The screenshots are taken in demo mode with test call signs; `PA3TEST` is a simulated station.

## A new mode, not a fork

KOGGE Chat is designed and written from scratch by Richard A. Hendriksen, PD3RAH.
**No code, tables or protocol from WSJT-X (FT8/FT4/JS8), VARA, VarAC, Fldigi or any other
existing program has been used.** The whole modem is in this repository under `modem/`, written
in Go using only the standard library — no external modules, no closed components.

What is the mode's own:

| Part | KOGGE Chat |
|---|---|
| Modulation | 4-FSK, tone spacing = baud rate (non-coherent), three profiles |
| Synchronisation | 48-symbol preamble (selected for low time/frequency sidelobes), full-band search, no clock |
| Error correction | **Polar codes** with CRC-aided **symbol-level list decoding over Q=4** (`modem/qpolar.go`) |
| Rate adaptation | 7 levels (code rate 0.16–0.75), chosen from the reports of both stations |
| Link protocol | CQ / CONN / CONNACK / DATA / ACK / DISC; piggyback acknowledgement bitmap; selective repeat |
| Text coding | Own compressor: LZ77 with a built-in amateur dictionary + adaptive range coder, ≈3.1 bits/character |
| Robustness | Header/first-block interleaving, pilots every 16 symbols, impulse blanker, auto-notch |

For comparison: FT8 and JS8 use 8-FSK with an LDPC(174,91) code in fixed 15 s periods; VARA is a
closed-source OFDM/PSK modem. KOGGE Chat shares none of these components. The only ideas it borrows
are general ones: free timing as in RTTY, and a link with acknowledgement and repeat as in VarAC.

The full specification, with enough detail to write an independent implementation:
**[docs/SPEC-EN.md](docs/SPEC-EN.md)** (English) · [docs/SPEC.md](docs/SPEC.md) (Nederlands).

## Technical summary

| Profile | Baud | Tone spacing | Bandwidth | 90 % decode, 1 block |
|---|---|---|---|---|
| **CHAT-W** (wide) | 120 | 120 Hz | 480 Hz | −10 dB |
| **CHAT-M** (medium) | 75 | 75 Hz | 300 Hz | −12 dB |
| **CHAT-N** (narrow) | 46.875 | 46.875 Hz | 187.5 Hz | −14 dB |

SNR in 2500 Hz, simulated, free frequency and timing with real detection.

```
burst = [ preamble 48 sym ] [ header 256 sym ] [ 0..24 data blocks × 256 sym + pilots ]
header = 96 bits + CRC-16, polar N=512 (rate 0.22)
block  = 512 code bits, 80–384 information bits + CRC-16
```

A complete contact (connect, two messages each way, disconnect) takes about 71 s at −4 dB and
143 s at −10 dB (CHAT-W, AWGN); on a Watterson fading channel the link stays up and slows down.
No encryption: every transmission can be decoded by anyone using the public specification.

Radio control: Icom CI-V, Yaesu, Kenwood/Elecraft/FlexRadio, Xiegu, and every radio Hamlib knows
via `rigctld`. PTT via CAT, RTS, DTR or VOX. ADIF log, eQSL/QRZ log upload, and reporting to the station map on koggemode.org (can be switched off).

## Building from source

Requires Go ≥ 1.23. Only the Go standard library is used.

```bash
# Run on Linux/macOS without a radio (demo mode), open http://127.0.0.1:47325/
go run . -nowindow

# Tests
go test ./...

# Windows program and installer (from Linux; needs nsis and binutils-mingw-w64-x86-64)
./build.sh
```

On Windows: `go build -ldflags "-H windowsgui" -o KOGGEChat.exe .`

| Path | Contents |
|---|---|
| `modem/chatphy.go` | Burst structure, preamble detection, 4-FSK modulation/demodulation |
| `modem/chathdr.go` | 96-bit header: types, flags, acknowledgement bitmap |
| `modem/chatlink.go` | Protocol: CQ, connect, rounds, selective repeat, adaptive rate |
| `modem/qpolar.go` | Polar codec with symbol-level list decoder |
| `modem/textcomp.go`, `modem/rangecoder.go` | Text compression |
| `modem/filters.go` | Impulse blanker and automatic notch |
| `chatengine.go` | Continuous burst detection, transmit planning, listen-before-transmit |
| `engine.go`, `audio*.go` | Audio, waterfall, noise estimate, demo station |
| `cat.go`, `yaesu.go`, `kenwood.go`, `rigctld.go` | Radio control |
| `server.go`, `ui/` | Local web server (127.0.0.1 only) and interface |
| `installer.nsi`, `res/` | NSIS installer, icon, texts |

The program listens only on `127.0.0.1`; nothing is reachable from the network.

## Feedback

This is a beta, so reports are very welcome — especially from other radios than the IC-7300/IC-9700.

- **Bugs and suggestions:** open an [issue](../../issues). Please include the version, your radio,
  Windows version and, if possible, `kogge.log` from `%APPDATA%\KOGGEChat`.
- **E-mail:** feedback@koggemode.org
- **In the program:** *Settings → Feedback*.

## Privacy

No telemetry, no account. The program only contacts other systems for these functions, each of
which can be switched off under *Settings*:

| Function | Default | What is sent | Where |
|---|---|---|---|
| Update check | on, once a day | only a request for one small file (`versie.json`), with the program version | koggemode.org |
| On the air now | when the panel refreshes | only a request for the map data; nothing of yours | koggemode.org |
| Reporting to the station map | **on**; untick it at first start or under *Settings → Reporting* | your call sign, locator, frequency and mode, and the stations you hear (call sign, locator, signal strength); no messages | koggemode.org |
| Feedback form | only when you send it | what you type, and a screenshot if you add one | koggemode.org |
| Log upload to eQSL / QRZ | **off** | the contacts you log | eqsl.cc / qrz.com |

The web interface listens on 127.0.0.1 only. Full privacy policy: <https://koggemode.org/privacy.html>.

## Verifying a download

The installer is not code-signed. Every release is built from this repository by
[GitHub Actions](../../actions), and each release lists the SHA-256 of the installer; check it with
`Get-FileHash` as shown under [Download and install](#download-and-install).

## Credits

Designed and maintained by Richard A. Hendriksen, PD3RAH. Parts of the code and documentation
were written with the help of AI tools (Claude); every design decision, the testing on the air
and the responsibility for the program are his.

## Licence

MIT — © 2026 Richard A. Hendriksen, PD3RAH. See [LICENSE](LICENSE)
(Dutch translation: [LICENSE.nl.txt](LICENSE.nl.txt)).

The beta versions are released under MIT. The first final release is planned to move to the
**European Union Public Licence (EUPL) v1.2**; released betas stay MIT. Contributions: see
[CONTRIBUTING.md](CONTRIBUTING.md).
