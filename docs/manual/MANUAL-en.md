# KOGGE Chat — user manual (beta)

KOGGE Chat 3.5 · Richard A. Hendriksen, PD3RAH · https://koggemode.org

Other languages: [Nederlands](MANUAL-nl.md) · [Deutsch](MANUAL-de.md) · [Français](MANUAL-fr.md) · [Español](MANUAL-es.md)

To switch the program to English, choose **EN** in the language selector at the top right of the header (or *Settings → Display → Language*).

## 1. What it is

KOGGE Chat is a narrowband digital mode for a conversation with one other station: you type a
message, it is compressed into a small packet, transmitted, unpacked at the other end and shown as
a message. The reply comes back the same way. There is no UTC clock and no time slots: you
transmit when you have something to say. The program first listens whether the channel is free.

| Profile | Width | Use | Works down to about |
|---|---|---|---|
| wide (CHAT-W) | 480 Hz | normal, fastest | −10 dB |
| medium (CHAT-M) | 300 Hz | when wide no longer holds | −12 dB |
| narrow (CHAT-N) | 187.5 Hz | weak signals, busy band | −14 dB |

All three stay inside the 500 Hz the IARU band plan allows for narrowband digital modes.
KOGGE Chat only talks to KOGGE Chat (and to the chat mode of the larger KOGGE program).
It is not FT8, PSK31 or VARA.

## 2. Installing

1. Download `KOGGE-Chat-Setup-<version>.exe` from koggemode.org or the GitHub releases page.
2. Windows SmartScreen may say *"Windows protected your PC"*: click **More info**, then
   **Run anyway**. The installer is not yet code-signed.
3. Choose your language, then *Next → I agree → Install → Finish*.
4. Start KOGGE Chat from the desktop or the Start menu. It opens in its own window
   (an Edge or Chrome app window).

## 3. First start

A short wizard asks for:

1. **Station** — call sign and locator. Nothing is transmitted without these two.
2. **Radio** — choose your model, or *No CAT* and tune by hand. Not in the list? Use the
   Hamlib (rigctld) option, see section 9.
3. **Audio** — the radio's sound card, input and output (often *USB Audio CODEC*).

Without a radio, click **Demo** at the top: nothing goes on the air and a simulated station calls CQ
and talks back. The button turns orange and the bottom line shows *DEMO MODE*. Click **Demo** again
to go back to your radio. KOGGE Chat always starts in normal mode, with your radio.

Each time the program starts it shows **"IC-7300 — is that right?"** (with your radio's name)
and the settings it will use. Click **Yes** to go on, or **Choose another radio**. This keeps you
from transmitting with yesterday's settings or another radio's.

## 4. Setting up the radio

Icom IC-7300 / IC-9700, menu *SET > Connectors > CI-V*:

| Setting | Value |
|---|---|
| CI-V USB Port | Unlink from [REMOTE] |
| CI-V USB Baud Rate | 19200 (or the same value as in KOGGE Chat) |
| CI-V Transceive | OFF |
| CI-V USB Echo Back | OFF |

Further: *DATA MOD = USB*, work in **USB-D**, filter at least 2.4 kHz, speech processor and
equaliser off. In Windows the radio shows two USB devices: choose the COM port
*Silicon Labs CP210x USB to UART Bridge* for CAT. On the IC-9700, DATA MOD and the USB input
level are set per band.

**Power and audio level.** Set the power with RF PWR on the radio. Then press **Set up** next to
*Auto-ALC*: the program sends a carrier and finds the right audio level itself. More audio does
not mean more power; it makes your signal wider and harder to read.

## 5. The screen

| Area | What it shows |
|---|---|
| Header | call sign, frequency, active profile; clock, RX/TX lamp, **Demo**, **Log**, **Settings**, **Manual**, full screen, day/night. Below: the radio, CAT status and connection status |
| Band bar | bands 160 m to 23 cm, mode, kHz entry, tuning step; wide/medium/narrow |
| Waterfall | 0–3000 Hz with spectrum above. Orange band = where you call CQ; a yellow pennant with call sign and report = a station that was heard. While you transmit, the waterfall draws a dark line with a red mark where you are on the air. **Clear** (next to Contrast) empties the waterfall |
| The path | report per received message, as small bars |
| Connection | other station, distance and bearing, audio frequency, speed level, reports, blocks good/bad; **Tune** (a carrier, 15 s by default, set under *Settings → Radio → Tune duration*; press again to stop at once) and **Stop TX** |
| Transmitter | PO, SWR, ALC, Id and Vd from the radio (empty without CAT; nothing is made up) |
| Conversation | everything received and sent, with time and call sign |
| Heard | stations heard, with report, locator, distance and frequency. Click one to connect |
| On the air now | KOGGE stations that the station map on koggemode.org saw in the last half hour, with band and frequency. Click one and the program sets band, mode and frequency for you (can be switched off under *Settings → Reporting*) |
| Audio | receive level, output level, Auto-ALC |
| Queued | your skeds and the messages waiting in the mailbox; **Sked…** and **Mailbox…** |

Colour in the waterfall and lists is signal strength: blue is weak, orange and yellow are strong.

## 6. Making a contact

1. Choose a band in the band bar.
2. Click a quiet spot in the waterfall: that is where you call CQ.
3. Press **CQ** (F1), or wait until a station appears under **Heard**.
4. Click a station under *Heard*, or type its call sign and press **Connect** (F2).
5. Type your message and press **Enter**. Shift+Enter makes a new line.
6. Behind your line you see *sending…* and then **delivered ✓** when the other station has
   received everything.
7. **LOG QSO** writes the contact to the log; **Disconnect** ends the link.

**No tuning needed.** The program searches the whole passband (250–2500 Hz) all the time and
decodes any KOGGE Chat transmission wherever it is. When you connect, it transmits on the other
station's audio frequency, so the whole contact stays in one place.

What does not arrive is repeated per block automatically, and the speed adapts to the signal
(level 0 to 4).

## 7. Keys

| Key | Action |
|---|---|
| F1 · Alt+1 | call CQ |
| F2 · Alt+2 | connect to the station entered |
| F3–F8 · Alt+3–Alt+8 | your own phrases (edit under *Settings → Keys*) |
| F9 · Alt+9 | send |
| F10 · Alt+0 | stop transmitting |
| Esc | stop transmitting immediately |
| Enter / Shift+Enter | send / new line |

A browser window keeps some function keys for itself (F1 opens help, F6 moves the focus). If a
function key does not work, use Alt with the number.

## 8. Mailbox, beacon and test transmission

**Mailbox.** Leave a message for a station that is not on the air now: press **Mailbox…**, fill in
the call sign and the message, and press *Put in the mailbox*. Leave the program running. As soon
as it hears that call sign it connects, sends the message and disconnects, even when you are away.
It must hear the station itself, so stay on the band where you expect it. A message is kept for a
week and tried at most twenty times.

**Beacon.** Every few minutes one short CQ over a list of bands, so others know you are there.

**Test…** A transmission without another station, to check your own signal with an online receiver
(WebSDR, KiwiSDR) or with KOGGE Monitor.

### Skeds
A sked is an appointment with a station. Click **Sked…** under *Queued*, fill in date and time (UTC),
call sign, band and, if you like, the frequency in kHz. Five minutes before, the program beeps and
shows a reminder; at the agreed time it sets the band (and frequency) and fills in the call sign.
Past skeds disappear by themselves after half an hour.

### Report after a contact
When a contact ends, KOGGE Chat shows a short report: duration, average and lowest/highest report
received here, your average report there, the speed levels used, blocks good and bad, and how many
blocks had to be repeated. **Copy** puts it on the clipboard: handy for a test report of your radio.

## 9. Other radios (Hamlib)

Under *Settings → Radio*, **Source**:

- **Direct** — CI-V (Icom), Yaesu, Kenwood/Elecraft/FlexRadio, Xiegu: choose model, COM port and
  baud rate. Only the IC-7300 and IC-9700 have been tested on a real radio.
- **Hamlib (rigctld)** — for almost any radio. Start rigctld, for example:
  ```
  rigctld -l                                  (list of models and their numbers)
  rigctld -m 1035 -r COM4 -s 38400 -T 127.0.0.1 -t 4532
  ```
  Enter 127.0.0.1 and port 4532 in KOGGE Chat and press *Test CAT connection*. If your logging
  program already runs rigctld (Log4OM, N1MM, WSJT-X), you can share it.

PTT goes via CAT, or choose RTS, DTR or VOX with a separate PTT port.

## 10. Where on the band

The narrowband digital segments where 500 Hz is allowed, among others:

| Band | Segment |
|---|---|
| 80 m | 3580–3590 kHz |
| 30 m | 10140–10150 kHz |
| 20 m | 14070–14089 kHz |
| 2 m | 144.150–144.400 MHz |
| 70 cm | 432.000–432.100 MHz (not 432.400–432.500: beacons only) |
| 23 cm | around 1296.600 MHz |

Not in the 200 Hz segments, which are for CW. The default dial frequencies are a starting point;
change them under *Settings → Bands*. Always check your national band plan and licence, and agree
a frequency with the other station.

## 11. When it does not work

| Problem | What to do |
|---|---|
| No stations | KOGGE Chat is new; there may be nobody on the air. Check the map on koggemode.org. Try demo mode first. |
| "COM4: cannot open" | Is the radio on and connected by USB? Is another program holding the port? *Settings → Radio → Free the port*. |
| Waterfall shows vertical stripes, receive level "--" | No audio coming in: check the audio input under *Settings → Audio*. When the radio's USB is off, its sound card disappears too. |
| Message *No audio coming in* over the waterfall | The program has received no audio, or only silence, for a while. Is the radio on and the USB cable in? Is the right input chosen under *Settings → Audio*? The message disappears as soon as sound comes in. |
| Radio does not transmit | Check CAT port and baud rate, and the PTT method. |
| Low reports | ALC too high. Regulate power with RF PWR, not with the audio level. |
| Blocks do not arrive | The program steps down by itself; if it keeps failing, choose a narrower profile. |

## 12. Files

| What | Where |
|---|---|
| Settings, mailbox, `kogge.log` | `%APPDATA%\KOGGEChat` |
| Log (ADIF, MODE=MFSK, SUBMODE=KOGGECHAT) | `Documents\KOGGE Chat\koggechat_log.adi` |

The program needs no administrator rights and writes nowhere else. Moving to another PC? Take
both folders with you.

## 13. Feedback

This is a beta. Report problems and ideas with the speech-bubble button at the top (or *Settings → Feedback*): fill in your radio, computer, operating system and any error message, and add a screenshot if it helps (Win+Shift+S, then Ctrl+V in the form). Or, by e-mail to
feedback@koggemode.org, or as an issue on GitHub. Please mention the version (bottom right),
your radio and Windows version.

KOGGE Chat is free software under the MIT licence.
