# KOGGE Chat — specification v1.5

A narrowband digital mode in which two stations exchange free text, on HF and equally well on
VHF and UHF.
An entirely original design: 4-FSK, polar coding with symbol-level list decoding, its own
text compression. No code or table from WSJT-X, VARA or any other existing program
has been used.

Designed by Richard A. Hendriksen, PD3RAH · Licence: MIT  
Reference implementation: `modem/` (Go) in the KOGGE Chat source.

The program drives almost any transceiver through CAT: Icom, Yaesu, Kenwood, Elecraft,
FlexRadio and Xiegu directly, other radios through Hamlib (rigctld).

KOGGE Chat is **a link between two stations** carrying free text back and forth, like a
messaging app on a phone. There is no UTC clock and no fixed period: a station
transmits when it has something to say. A message is compressed into a small packet,
transmitted in one or more bursts, unpacked at the far end and displayed; the reply travels
back the same way. Techniques from RTTY (a continuous FSK stream, no clock) and VarAC (a link
with acknowledgement and repeat) in one mode, but with
KOGGE's own coding and decoder.

### 1. Bandwidth

In the narrowband digital segments (among others 3580–3590, 10140–10150 and 14070–14089 kHz)
the IARU Region 1 band plan allows **500 Hz at most**. All three profiles stay inside that:

| Profile | Baud rate | Tone spacing | Bandwidth | Use |
|---|---|---|---|---|
| **CHAT-W** (wide) | 120 Bd | 120 Hz | **480 Hz** | normal contacts, faster |
| **CHAT-M** (medium) | 75 Bd | 75 Hz | **300 Hz** | when W no longer quite holds |
| **CHAT-N** (narrow) | 46.875 Bd | 46.875 Hz | **187.5 Hz** | weak signals, crowded band |

4-FSK with the tone spacing equal to the baud rate (orthogonal, so non-coherent detection is
possible).

The same holds above HF: the narrowband segments on 2 m (144.150–144.400 MHz), 70 cm
(432.000–432.100 MHz) and 23 cm (around 1296.600 MHz) offer at least 500 Hz (2700 Hz on 2 m and around 1296.600 MHz, 500 Hz on 70 cm; the lowest
25 kHz of 432 MHz are for EME), and all
three profiles fit inside them. The mode only sees an audio channel and does not notice the
difference; what changes are the conditions, and the pilot structure is designed for that.

### 2. Burst

A burst is a freely timed transmission; no clock synchronisation is required.

```
[ preamble 48 symbols ] [ header 256 symbols ] [ 0..24 data blocks of 256 symbols + pilots ]
```

![Structure of a KOGGE Chat burst](images/burst-structure-en.png)

- **Preamble**: a fixed 4-FSK sequence of 48 symbols, selected for low time/frequency
  sidelobes (worst sidelobe 11 out of 48). The receiver searches for it continuously in an
  40 s ring buffer (search window at most 30 s) across the **entire passband, 250–2500 Hz**; a coarse search at half the
  tone spacing followed by a fine search yields both time and frequency. Tuning to the other
  station is therefore unnecessary: a full-band search costs 17 ms per second of audio
  (CHAT-W) and 9 ms (CHAT-N), and runs every 700 ms.
- **Header**: 96 bits + CRC-16, polar coded with N=512 (code rate 0.22) — always more robust
  than the weakest data level, so that the header still arrives when the data does not.
  The CRC starts from an all-ones register. That matters: with an all-zero start the CRC of
  an all-zero header is also zero, and because the all-zero codeword is valid for any linear
  code, noise that pulls the decoder there would produce a "valid" header — a ghost station
  with callsign hash 0. Measured: with a zero start such ghost headers regularly got through;
  with an all-ones start, none in 3200 candidates.
- **Data blocks**: 512 code bits = 256 symbols each, with a polar code whose rate adapts
  (level 0..4 → 128/192/256/320/384 information bits, code rate 0.25 to 0.75). Each block
  carries its own CRC-16, so it is known per block whether it is good.
- **Robust levels 5 and 6** (96 and 80 information bits, code rate 0.19 and 0.16) exist for
  blocks that must get through at all costs. Level 5 carries the identification block of CQ,
  CONN and CONNACK, which makes that block better protected than the header: a station you
  hear is a station you can read. Measured in noise (CHAT-W, share of good blocks): at −12 dB
  level 0 gets nothing through, level 5 seventy per cent and level 6 eighty-eight; at −11 dB
  69, 97 and 98 per cent respectively. Beyond level 5 the header, not the block, is the weakest
  link. Rate adaptation uses only levels 0..4; 5 and 6 are chosen per burst type.
- **Pilots**: one known symbol every 16 symbols, for frequency and phase estimation. They are in
  every symbol stream, so in the header as well as in each data block; the stream starts with a
  pilot (position 0, 17, 34, …). A header or data block of 256 symbols is 272 symbols long with
  pilots. When interleaved, each stream keeps its own pilots.
- **Interleaving**: the header and the first data block are not sent one after the other but
  alternated; even symbols are header, odd ones are block. The burst does not grow by a single
  symbol, since both are the same length. A short fade now damages half of each stream instead
  of all of one, and the codes recover from that. Measured with a 20 dB fade over 30% of the
  burst: sequentially 3 of 12 bursts stayed complete, interleaved 12 of 12 (CHAT-W, −6 dB); for
  CHAT-N at −10 dB, 30% against 100%. In noise without a fade nothing changes, as it is only a
  different order. Bursts without a data block (ack, disconnect) have nothing to interleave
  with and stay sequential; the receiver tries the interleaved layout first and falls back.
  Because the header now runs to the end of the first block, it can only be read once that
  block has arrived.

Decoding uses a symbol-level list decoder (CA-SCL over Q=4) rather than bitwise decoding after
a 4-FSK demodulator; that is worth about 1.2 dB.

### 3. Header block (96 bits)

Type (3) · sender hash (16) · addressee hash (16) · session (3) · sequence number (5) ·
number of data blocks (5) · rate level (3) · flags (4) · signal report (6) ·
blocks in the round (5) · round number (2) · acknowledgement bitmap (16) ·
round of the bitmap (2) · reserved (10).


**Short header (49 bits)**, only for DATA and ACK inside a running contact, with its own CRC-16
seed (0xA5A5 instead of 0xFFFF). The 49 bits plus CRC-16 are polar coded with N=256 (128 symbols,
136 with pilots), half the length of the long header:

| Bits | Field |
|---|---|
| 0–2 | type (DATA or ACK only) |
| 3–7 | session tag (5 bits, from both call-sign hashes and the session number) |
| 8–11 | sequence number of the first data block (4 bits) |
| 12–16 | number of data blocks in this burst (5 bits) |
| 17–20 | number of blocks in the round, minus one (4 bits) |
| 21–23 | rate level (3 bits) |
| 24–25 | round number (2 bits) |
| 26–41 | acknowledgement bitmap (16 bits) |
| 42–43 | round of the bitmap (2 bits) |
| 44–47 | signal report in 2 dB steps, −16 to +14 (4 bits) |
| 48 | flag: last round of this message |

The short header has no reserved bits; any type other than DATA or ACK in the short form is
rejected.

The **identification block** (in CQ, CONN and CONNACK) holds callsign and locator as a single
number in base 39 over the alphabet A–Z, 0–9, `/` and space, with 0 as the end marker: fifteen
characters in 80 bits. Level 5 offers less room than plain text would need, and the packing
gains two characters over the earlier form. If it still does not fit, the locator loses its
refinement first (six characters become four), then the locator goes entirely, and only then is
the tail of the callsign cut.

Types: CQ, CONN, CONNACK, DATA, ACK, DISC, PING. Callsigns travel as a 16-bit hash: the callsign in upper case,
with leading and trailing spaces removed, goes through 32-bit FNV-1a (offset 2166136261, prime
16777619); the result is folded to 16 bits with `(h ^ (h >> 16)) & 0xFFFF`, and a result of 0
becomes 1, so hash 0 is never a real station;
the full callsign is in the first message of a link, so length is not a constraint.

### 4. Protocol

1. **CQ** — a station transmits a CQ burst with callsign and locator, periodically or on
   request. Anyone who hears it sees the station appear in the list with a signal report.
2. **Connecting** — CONN / CONNACK, with signal reports both ways. The calling station adopts
   the audio frequency on which it heard the other, and the called station answers on the
   frequency the call arrived on; the whole contact therefore stays in one place in the band
   without anybody tuning. From the reports each side picks a rate level for what **it**
   transmits (adaptive, thresholds Es/N0 6.0 / 7.5 / 9.0 / 10.5 dB).
3. **Data** — a message is cut into blocks of 14 to 46 bytes (depending on the level) and sent
   in **rounds of at most 16 blocks**. The header allows up to 24 data blocks per burst, but inside
   a link no more than 16 go into one burst; 17 to 24 are room for later and a receiver must be
   able to read them. The header of every burst carries the acknowledgement
   bitmap for the opposite direction, so acknowledging costs no transmission of its own
   (*piggyback*). Only the missing blocks are repeated (*selective repeat*).
4. **Listen before transmit** — before each transmission the program measures the power in its
   own band against the power beside it; if the channel is busy it waits. That keeps two
   stations from transmitting over each other. The wait is capped at 150 s, longer than the
   longest burst (CHAT-N, 24 blocks: 146 s), so a steady carrier cannot block forever.
5. **Disconnect** — DISC, or a time-out after the configured number of attempts.
6. **Short header** — inside a running contact the header may take the short 49-bit form (see
   3). It carries no callsigns but a five-bit session mark derived from both callsigns and the
   session number, and it has its own CRC seed so a short header can never be read as a long
   one. It saves 43 % on an acknowledgement, 23 % on a one-block burst and 12 % on three.
7. **Beacon** — a station may send a CQ burst across a list of bands at set intervals, so that
   others know it is there. A beacon is nothing but an ordinary CQ.
8. **Mailbox** — a message for a station that is not on the air now is held and offered by
   itself as soon as that station is heard again (seven days by default, after which it
   expires). That is an arrangement in the program, not in the mode: over the air it is an
   ordinary message.

### 5. Text compression

Text does not go over the air as ASCII but through a purpose-built compressor: LZ77 with a
built-in dictionary of about 5.4 kB (Dutch and English amateur phrases, common words,
abbreviations, letter trigrams), followed by an adaptive binary range coder (as in LZMA).
Measured over nine typical sentences: **3.10 bits per character** instead of 7 to 8. A
sentence of 70 characters therefore fits in 21–28 bytes: one data block from level 2 (30 bytes
per block) upward.

### 6. Measured performance (simulation)

Free frequency and timing, real detection, SNR in 2500 Hz.

**One data block at the slowest level** (14 bytes, 40 attempts per point). This is the limit of
the mode:

| Profile | 90 % right first time down to | 50 % down to | length of such a burst |
|---|---|---|---|
| **CHAT-W** | −10 dB | −11 dB | 4.9 s |
| **CHAT-M** | −12 dB | −13 dB | 7.9 s |
| **CHAT-N** | −14 dB | −14 dB | 12.6 s |

Every step to a narrower profile (W → M → N) is worth two decibels; within a profile each rate
level is worth about one decibel (see the table below). Whatever fails is repeated, so a few dB lower
still works, only more slowly.

**Bursts of four blocks,** per rate level. 40 bursts per point.

| | level 0 | level 2 | level 4 |
|---|---|---|---|
| information bits per block | 112 | 240 | 368 |
| gross rate CHAT-W | 49 bit/s | 106 bit/s | 162 bit/s |
| gross rate CHAT-N | 19 bit/s | 41 bit/s | 63 bit/s |
| **CHAT-W works down to** | −10 dB | −8 dB | −6 dB |
| **CHAT-N works down to** | −14 dB | −12 dB | −10 dB |

("works down to" = at least 94 % of blocks correct on the first try; what fails is repeated, so
1 to 2 dB lower still works, only more slowly.)

Below −11 dB in CHAT-W the limit is not the decoding but the **preamble detection**
(100 % at −11 dB, 70 % at −13 dB); in CHAT-N, where the preamble lasts 1.0 s instead of 0.4 s,
detection still reaches 85 % at −16 dB.

**False headers.** The header CRC-16 passes roughly one in 65536 random patterns, and the list
decoder offers it eight per burst. Whatever gets through must then still agree with what a
transmitter can produce (reserved bits zero, flags in range, and the fields that are fixed per
type). Of five million random patterns that pass the CRC, **0.0005 %** survive that test in the
long header and 0.83 % in the short one. Without the test those figures were 7.5 % and 8.5 %,
and then a monitor scanning a whole band occasionally shows a station that does not exist.

Computation per burst analysis: 120 ms (CHAT-W), 225 ms (CHAT-N) on one core.

A complete conversation — connect, two text messages each way, disconnect:

| Channel | CHAT-W | CHAT-N |
|---|---|---|
| AWGN −4 dB | 71 s | — |
| AWGN −6 dB | 78 s | — |
| AWGN −8 dB | 99 s | — |
| AWGN −10 dB | 143 s | 203 s |
| AWGN −12 dB | — | 329 s |
| Watterson 1 ms / 0.5 Hz, −2 dB | 88 s | — |
| Watterson 1 ms / 0.5 Hz, −4 dB | 114 s | — |
| Watterson 1 ms / 0.5 Hz, −9 dB | — | 348 s |

Fading costs about 4 to 5 dB; the link stays up and simply slows down as the adaptive rate
steps back and missing blocks are repeated.

## Use

No encryption; this public specification makes every transmission decodable by anyone.

Place in the band: the narrowband digital segments, where the IARU band plan allows 500 Hz —
among others 3580–3590, 10140–10150 and 14070–14089 kHz. Not in the 200 Hz segments: those are
for CW. Always check the band plan and the terms of your licence, and agree a frequency with
the other station.

