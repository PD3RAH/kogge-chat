#!/bin/bash
# Bouwt KOGGE Chat voor Linux (64-bits pc en arm64, bijvoorbeeld een
# Raspberry Pi of de Linux-omgeving van een Chromebook).
set -e
cd "$(dirname "$0")"
V=$(grep -oP 'const Versie = "\K[^"]+' main.go)
mkdir -p build
for arch in amd64 arm64; do
  map="build/kogge-chat-$V-linux-$arch"
  rm -rf "$map"; mkdir -p "$map"
  GOOS=linux GOARCH=$arch CGO_ENABLED=0 go build -trimpath -ldflags "-s -w" -o "$map/kogge-chat" .
  cp LICENSE "$map/"
  cat > "$map/LEESMIJ.txt" <<TXT
KOGGE Chat $V voor Linux
========================

Starten:

    ./kogge-chat

Het programma opent je browser op http://127.0.0.1:47325/ . Gebeurt dat niet,
open dat adres dan zelf. Bij de eerste start loop je door drie korte stappen:
roepnaam, transceiver en geluidskaart.

Geluid
------
KOGGE Chat gebruikt de hulpprogramma's van PulseAudio (parec en pacat), en
anders die van ALSA (arecord en aplay). Op Debian, Ubuntu en Raspberry Pi OS:

    sudo apt install pulseaudio-utils      (of: alsa-utils)

PipeWire doet zich voor als PulseAudio, dus daar werkt het ook.

Transceiver
-----------
Seriële poorten heten hier /dev/ttyUSB0, /dev/ttyACM0 of
/dev/serial/by-id/... . Die laatste namen blijven gelijk als je de USB-stekker
verwisselt; het programma zet ze bovenaan de lijst. Je moet wel in de groep
dialout zitten:

    sudo usermod -aG dialout \$USER        (daarna opnieuw aanmelden)

Chromebook
----------
Zet de Linux-omgeving aan en kopieer deze map erin. Geluid van en naar een
USB-interface werkt via PulseAudio zodra je het apparaat met Crostini deelt.

Vrije software onder de MIT-licentie; zie LICENSE.
Richard A. Hendriksen, PD3RAH
TXT
  tar -czf "build/kogge-chat-$V-linux-$arch.tar.gz" -C build "kogge-chat-$V-linux-$arch"
  rm -rf "$map"
done
ls -la build/*.tar.gz
