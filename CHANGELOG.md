# Changelog

## 3.6.0 — beta (2026-12)

Includes all changes listed under 3.5.1 below (3.5.1 was not released separately).

**Remote operation**
- Use KOGGE Chat from another PC, a phone or a tablet: *Settings → Remote*. The radio, sound card and modem stay in the shack; only the screen goes over the network.
- Password, HTTPS with the PC's own certificate, devices list with log-out, brute-force throttling, limited rights remotely (no settings, COM port or updates), big Stop TX button, transmitting stops when the remote device disappears.
- Over the internet: two-step login (authenticator app, RFC 6238) is required before a domain name can be set; KOGGE Chat requests and renews a Let's Encrypt certificate itself (port 443 forwarded); a global limit on failed attempts from outside; a notice in the shack when someone logs in from outside; real visitor address behind a Cloudflare tunnel.
- Phone and tablet layouts (F-key names and the transmitter meters readable on a phone); addresses listed with the most likely one first.
- After two external reviews (24-12): transmit rights belong to the device that gave the command and last only while that device sends a heartbeat (a second screen that only watches no longer keeps a transmission alive; a command in the shack takes over); before every burst the scheduler checks those rights, so a queued CQ cannot go out later; mailbox messages and skeds can no longer be set up remotely; logging out or a new password also closes open event streams; sessions expire after a month unused or half a year at most; from outside the own network login requires two-step login; host-name allowlist against DNS rebinding; at most one login check per address and four in total at a time; security changes are rolled back when saving fails; the theme on a remote device stays in that browser.
- Manual: new chapter 14, Remote operation (home network, Tailscale, router with DDNS, Cloudflare Tunnel).
- Second review round (25 Dec 2026):
  - A burst released just before Stop or before remote transmit rights were withdrawn can no
    longer go out afterwards.
  - A channel that stays busy for more than 2.5 minutes no longer makes KOGGE Chat transmit
    anyway: the waiting transmission is dropped (and a contact closed) with a notice.
  - A short lead time (60 ms) between PTT and the first tone.
  - Input overload is detected on the raw 48 kHz samples, before filtering.
  - A sound card that hangs even after a reset still closes the contact instead of retrying.
  - FT-817/857/897: data mode is DIG (SSB), no longer PKT (FM). Set "DIG MODE" to USER-U.
  - IC-9700: the power slider shows the right maximum per band (100 / 75 / 10 W).
  - Automatic ALC setting measures at the frequency KOGGE Chat actually transmits on.
  - Identification: your full callsign now also goes out at least every 4.5 minutes during a
    connection and after disconnecting, as a short identification burst in the same
    transmission (PTT stays on, 0.3 s pause). The other station only lists it under Heard.
  - Manual: 30 m digimode segment is 10130–10150 kHz (IARU Region 1 since 2016).
- Third review round (25 Dec 2026):
  - A remote command that was still arriving when the device was logged out is refused; transmit
    rights are checked again right before PTT on every transmit route (chat, Tune, ALC).
  - An identification only counts once it has really been transmitted; after Stop or an error
    the next transmission carries it again. A test broadcast ends with an identification.
  - The chat audio frequency is limited per profile so the whole signal stays inside the range
    other stations search (CHAT-W up to 1970 Hz, CHAT-M 2150 Hz, CHAT-N 2262 Hz).
  - Automatic ALC setting uses the same 60 ms PTT lead time.
  - Demo mode handles transmissions with an identification burst.
  - FT-817/857/897 note: work in DIG with DIG MODE set to USER-U.
- Fourth review round (25 Dec 2026): withdrawing remote transmit rights is now atomic with PTT.
  Every transmission remembers who held the transmit rights when it was requested; PTT only
  goes on if that is still the same and the device is still reachable and logged in. This check
  runs under the PTT lock, and logging out, clean-up, a new password and the watchdog take that
  lock too. A remote command and the withdrawal of transmit rights never run at the same time.
- Fifth review round (25 Dec 2026): changing the remote password while transmitting no longer
  delays Stop. The remote server is now restarted after the transmit locks are released; before,
  Stop could wait up to 2 seconds for open remote connections. For the same reason, closing the
  program while transmitting now releases PTT first and only then stops the remote server.
  Once closing has started, PTT can no longer be keyed (a request arriving at the last moment
  could key the radio just before the CAT port closed), and a restart of the remote server that
  was already under way no longer opens a new one.
- Sixth review round (26 Dec 2026): hashing a new remote password no longer happens under the
  transmit locks, so Stop does not wait for it. A new password now immediately stops a
  transmission of a device that it logs out, as logging out already did. Once the remote server
  has been closed for good, its port cannot open again, not even briefly.
- Seventh review round (26 Dec 2026): the CAT port is never closed while the radio is keyed. A
  transmission that started just as you switched to demo mode or released the port could leave
  the radio transmitting with no way to stop it. PTT is now released in the same step; if the
  radio does not confirm that, the port stays open. Demo mode never keys a real radio.
  A burst whose header has just been read now holds back a transmission at once, not one step
  later. The "channel busy" message now also suggests a wider filter: with a sharp filter
  narrower than about 2 kHz, noise can still be taken for a signal.
- Eighth review round (26 Dec 2026):
  - Changing the PTT method (for example CAT to RTS) while a transmission was starting could key the
    radio over CAT and then release it over RTS, leaving it transmitting.
  - Stop TX now also drops a CQ that is still waiting for a free channel.
  - Logging out a remote device stops its transmission, also when another device has taken over. The
    disconnect is queued before the shack gets the transmit rights back, so no waiting message can
    slip out.
  - If the other station hears you but cannot read the message, KOGGE Chat now disconnects after
    nine attempts without progress, instead of repeating it for ever.
  - Identification and repeats no longer depend on the PC clock being changed during a connection.
  - A CAT port that was just released is no longer reopened by settings saved a moment earlier.
- Ninth review round (27 Dec 2026):
  - A message, call or CQ queued by a remote device no longer goes out (or is repeated) after that
    device has been logged out, also when another device has taken over the transmit rights.
  - A login that was still being checked while the password was changed no longer succeeds with the
    old password. Logging out on a phone also holds when the PC cannot save it.
  - With PTT over RTS or DTR the port now stays open if the line cannot be released, as it already
    did for CAT. If the port itself has disappeared, restart KOGGE Chat.
  - After Stop TX, a new CQ on a busy channel gets its own full waiting time.
  - Saving the settings no longer makes KOGGE Chat answer a call from the last 30 seconds again.
  - The status no longer jumps back to "connected" just after the CAT port was released.
  - A damaged settings file is kept as config-beschadigd.json, with a notice. An incomplete temporary
    log file is no longer offered to TQSL.
- A connection no longer stays open for ever when the other station has gone or its disconnect was
  lost (27 Dec 2026). After 10 minutes of silence KOGGE Chat sends a short automatic query (PING),
  which the other station answers by itself. After three queries without an answer, at least a
  minute apart, the connection closes and the contact is logged.
- Reporting to the station map is now on by default for new installations (26 Dec 2026). The first
  start shows the choice, before anything can be sent, and you can always switch it off under
  *Settings → Reporting*. If it is off in your existing settings, it stays off.
- Fixed: the test report switched reporting on without ticking the box; pressing *Save* after that
  switched it off again.
- "No more answer, connection closed" and "the other station disconnected" now appear in English
  and German too; they stayed in Dutch (26 Dec 2026).
- Settings now shows the right file name of the logbook, `koggechat_log.adi` (26 Dec 2026).
- For developers: about 230 lines of unused code removed (26 Dec 2026). Nothing changes in how the
  program works; the transmitted signal is identical.
- For developers: running the tests no longer touches your own settings. Four tests used to
  overwrite `config.json` with the default settings (26 Dec 2026).
- The installer shows accented letters correctly again, also when it is built on Windows
  (26 Dec 2026).
- Contains a copy of golang.org/x/crypto/acme and acme/autocert (BSD licence) in internal/acme.
- The Demo button now only switches demo mode. It used to send back a copy of all settings that
  could be out of date, which could undo recent changes, such as reporting to the station map
  being switched off again after using the report test (26 Dec 2026).
- Calls and messages are repeated again when no answer comes (26 Dec 2026). Ordinary band noise was
  often taken for an occupied channel, because it was compared with the empty part of the audio
  above the radio's filter. The wait for an answer was then extended for ever: no repeat, and
  "connecting to ..." stayed on the screen. Now:
  - noise is compared with the noise inside the radio's filter, averaged over 0.8 s;
  - a signal on your frequency is also noticed when a much stronger station is on the band;
  - a KOGGE burst that is still coming in on your frequency keeps the channel occupied until it ends;
  - an occupied channel can extend the wait by 2.5 minutes at most. A repeat still only goes out
    when the channel is free;
  - the wait for an answer starts at the end of your own transmission.

## 3.5.1 — not released separately (part of 3.6.0)
**Transmitter safety**
- The audio output is checked *before* PTT is keyed. If the sound card is missing or cannot be
  opened, the radio no longer clicks to transmit without audio, and you get a clear message.
- If keying PTT fails, no audio is sent. PTT is always released afterwards, also after an error
  or an internal crash in the transmit code.
- A sound card that is no longer found (unplugged, renamed by Windows) gives an error instead of
  silently falling back to the default Windows device.
- A PTT command no longer waits behind a long series of meter readings; after a timeout the
  remaining meter readings are skipped.

- The transmit path now releases PTT even if keying PTT itself fails or crashes, reports an
  unconfirmed PTT release to the caller, and treats Stop as a normal cancel (no ALC
  adjustment after an aborted burst).
- One shutdown route for closing the window, Ctrl+C and updating: stop, release PTT, check
  the release, and only then close the CAT port.
- Three independent reviews (24 Dec 2026), all findings fixed:
  - The sound card is really opened and the audio prepared *before* PTT is keyed (not just a
    format check), also for the first step of automatic ALC setting.
  - A sound card that stops responding no longer keeps the transmitter on until the 6-minute
    watchdog: playback has a hard time limit, and the contact is closed instead of retried.
  - Icom CI-V: a late reply to an earlier question no longer counts as confirmation; only OK
    (FB) confirms a command, and after release the transmit state is read back.
  - PTT state is updated before the CAT line is free again, so reconnecting at that exact
    moment can no longer close the port while the radio transmits.
  - On connecting over CAT, PTT is released once (after a crash nobody else would do it).
  - An internal error in any part of the program releases PTT before the program stops.
  - The transmit watchdog runs on its own, independent of the decoder.
  - Never tunes while transmitting, also checked inside the CAT layer.
  - Icom data mode (USB-D): errors are reported on the IC-7300/IC-9700; DATA OFF uses the
    correct filter byte.
  - Tune and ALC tones fade in and out (no key clicks).
  - Two sound cards with the same name are shown as "name" and "name (2)".
  - A sample rate that is not a multiple of 12 kHz gives a clear error; an overloaded audio
    input gives a warning.
  - Uncompressed text with control characters or invalid UTF-8 is not shown as received.
  - A contact that could not be written to the log is no longer shown as logged; it is kept
    and written together with the next contact.
  - `go vet` is now clean on Windows too.

**Hamlib (rigctld)**
- Works with a real rigctld: reading values no longer runs into the timeout (the reply has no
  `RPRT 0`). Only a valid `RPRT 0` counts as success; after a timeout the connection is renewed.

**On the air**
- ARQ: the session number is now also checked on long headers, so an acknowledgement or
  disconnect from an earlier session can no longer mark a new message as delivered or end the
  current contact.
- Mailbox: delivery is tied to the mailbox message itself.
- A repeated connection request for the same session (lost CONNACK) is answered again
  without discarding a message that was already queued.
- The receive buffer now holds 160 s, enough for the longest burst the protocol allows.
- Auto-ALC only counts real ALC readings; a missing ALC meter no longer drives the level up.
- Damaged compressed text is rejected instead of shown as a received message.

**Interface**
- *Heard* now also shows the station you are connected to, while messages come in.
- CQ shows exactly what is transmitted, e.g. "sending: CQ PA3TEST JO22".
- The log keeps the band and frequency from the start of the contact, also if you change band
  during the contact.
- "sending…" is translated; "delivered ✓" stays after a reload; the demo answers in the chosen language.
- The *Help* tab is now in Dutch, English and German and follows the language at once.
- New **Manual** button in the header: opens the manual as a readable page in your language.
  The Start menu shortcut and the last installer page open the same page (no more Notepad).
- Manuals updated.
- More room for the conversation: F1–F8 and the transmitter meters each on one line; the
  waterfall height can be dragged (double-click resets); A−/A+ for the conversation text;
  your own messages have a light background; a "New message" badge when you scroll back.
- The left column can be collapsed (◀); *Heard* uses the free space on the right; the status
  pennant in the header is green when connected and orange while transmitting.
- Hint texts are easier to read; the Send button no longer looks faded when it is ready.
- After switching language, "Heard / On the air now" and the path caption follow at once.
- A−/A+ also apply to the input box. *Heard* has a **Clear** button and lists the strongest
  station first. The locator is shown as JO22ns in the CQ line.

**Other**
- ADIF log: one writer at a time, write errors are reported, `PROGRAMID` length fixed.
- F6 now names your radio automatically: the new placeholder %S% fills in the make and model
  chosen under Settings › Radio ("My rig here: Icom IC-7300."). The old default F6 text is
  replaced; your own F6 text is kept.
- The browser's own translate function (Chrome, Safari, Edge) is switched off for the KOGGE Chat screen: it translated the already translated texts again, and because the screen updates every second, texts jumped back and forth.
- "Free the port…" in Settings opened its window behind Settings: the screen only went
  darker, and the window appeared after Cancel. It now opens on top.
- More robust Windows audio handling and settings changes; input buffers are only freed once
  the driver has returned them. Linux audio: one owner of the player process, write errors
  reported. Hamlib refusals are typed errors.
- Licence: the betas stay MIT; the first final version is planned under the European Union
  Public Licence (EUPL) 1.2. See CONTRIBUTING.md.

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
