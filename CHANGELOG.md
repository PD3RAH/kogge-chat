# Changelog

## 3.5.0 — beta (2026-12) — important update
**Security:** the local web interface now only accepts requests from this computer's own pages
(Host and Origin are checked). In 3.4.9 and earlier, a malicious web page open in the same browser
could send commands to KOGGE Chat. Please update.

**On the air**
- Fixed an endless exchange of acknowledgements: an idle connection no longer keeps transmitting ACKs.
- A third station calling or connecting no longer changes the frequency or report of your current contact.
- Listen-before-transmit waits up to 150 s (longer than the longest burst) instead of 20 s, so you
  no longer transmit over someone else's message.
- Band and dial changes are refused while transmitting, to protect the final amplifier.
- Tune: duration adjustable (*Settings → Radio → Tune duration*, default 15 s); pressing Tune again stops at once.
- TX watchdog: if the radio does not confirm that PTT was released, you get an alarm instead of "released".
- Messages are limited to 1023 bytes; test transmissions to 1–3 repeats; two test transmissions in a row both arrive.
- Opening the CAT port releases a PTT that is still keyed.

**Interface**
- Newest messages at the top.
- Changing the language takes effect immediately, without F5.
- F-keys translated (labels and tooltips) and usable in the test-transmission window; filled in straight away at start.
- Countdown on the Test button while waiting for a free channel.
- *Clear* also removes the pennants in the waterfall and the bars under *The path*.
- When the audio input is silent, the hint now asks first whether the squelch is closed.
- Radio model names, CAT test messages and server messages translated.
- Settings fields no longer prefilled by the browser; the TX level is no longer reset to 25 %.
- Demo: PA3TEST calls CQ after 3 s; the path is cleared when demo mode is switched off.
- "On the air now" fixed for map data with decimal SNR.

## 3.4.9 — beta (2026-12)
- The program always starts in normal mode, with your radio. A new **Demo** button in the header switches demo mode on and off (orange while on).
- Waterfall while transmitting: instead of bright stripes (the radio mutes its receiver), a calm dark line with a red mark where you transmit.
- Waterfall no longer turns silence into colourful stripes (for example with the radio switched off): a fixed lower limit keeps it dark.
- **Clear** button next to Contrast empties the waterfall.
- Manuals updated; the listening post program is called KOGGE Monitor.

## 3.4.8 — beta (2026-12)
- Demo mode never reports to the station map (the simulated station PA3TEST appeared on the map).
- Call-sign hint in the settings translated.

## 3.4.7 — beta (2026-12)
- The whole interface in English and German, including the messages in the conversation (calls CQ, connecting, speed level, delivered) and the TX lamp.
- The demo station answers in the language of the interface.
- Installer always asks for the language, also when updating.
- Installer welcome page states what the program sends over the network, with a link to the privacy policy.

## 3.4.6 — beta (2026-12)
- Support dialog explains the Certificate of Appreciation that contributors receive, with a link to an example.

## 3.4.5 — beta (2026-12)
- Feedback button (speech bubble) in the header.
- Feedback form asks for radio, computer, operating system and error message; these are filled in where the program knows them.
- A screenshot can be added to feedback (choose a file, or paste with Ctrl+V).

## 3.4.4 — beta (2026-12)
- Heart button in the header: support KOGGE (domain, hosting and bandwidth) via PayPal. Nothing is unlocked by it.
- Installer and user manual in English, Dutch, German, French and Spanish.
- More of the interface translated (Keys, Help, Test…, medium, block counters, mailbox hint).

## 3.4.3 — beta (2026-12)
- First public release on GitHub.
- Fix: no false "CAT PTT without CAT connection" alarm when the transmitter was never keyed.
- Header shows LIVE or DEMO; switching to demo asks for confirmation, and saved settings
  can no longer be undone by a stale screen.

Earlier versions (1.0–3.4.1) were distributed via koggemode.org only.
