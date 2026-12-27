# KOGGE Chat — Bedienungsanleitung (Beta)

KOGGE Chat 3.6 · Richard A. Hendriksen, PD3RAH · https://koggemode.org

Andere Sprachen: [English](MANUAL-en.md) · [Nederlands](MANUAL-nl.md) · [Français](MANUAL-fr.md) · [Español](MANUAL-es.md)

Das Programm lässt sich auf Deutsch umstellen: oben rechts in der Kopfzeile **DE** wählen (oder *Einstellungen → Anzeige → Sprache*).

## 1. Was es ist

KOGGE Chat ist eine schmalbandige Digitalbetriebsart für ein Gespräch mit einer anderen Station:
Du tippst eine Nachricht, sie wird zu einem kleinen Paket komprimiert, ausgesendet, bei der
Gegenstation entpackt und als Nachricht angezeigt. Die Antwort kommt auf demselben Weg zurück.
Es gibt keine UTC-Uhr und keine Zeitschlitze: Du sendest, wenn du etwas zu sagen hast. Das
Programm hört vorher, ob der Kanal frei ist.

| Profil | Breite | Einsatz | Funktioniert bis etwa |
|---|---|---|---|
| breit (CHAT-W) | 480 Hz | normal, am schnellsten | −10 dB |
| mittel (CHAT-M) | 300 Hz | wenn breit nicht mehr reicht | −12 dB |
| schmal (CHAT-N) | 187,5 Hz | schwache Signale, volles Band | −14 dB |

Alle drei bleiben innerhalb der 500 Hz, die der IARU-Bandplan für schmalbandige Digitalbetriebsarten
erlaubt. KOGGE Chat spricht nur mit KOGGE Chat (und mit dem Chat-Modus des großen KOGGE-Programms).
Es ist kein FT8, PSK31 oder VARA.

## 2. Installation

1. Lade `KOGGE-Chat-Setup-<Version>.exe` von koggemode.org oder von der Release-Seite auf GitHub.
2. Meldet Windows *„Der Computer wurde durch Windows geschützt"* (SmartScreen)? Klicke auf
   **Weitere Informationen** und dann **Trotzdem ausführen**. Das Installationsprogramm ist noch
   nicht digital signiert.
3. Wähle die Sprache, dann *Weiter → Annehmen → Installieren → Fertig stellen*.
4. Starte KOGGE Chat über den Desktop oder das Startmenü. Es öffnet sich in einem eigenen Fenster
   (ein Edge- oder Chrome-App-Fenster).

## 3. Erster Start

Ein kurzer Assistent fragt nach:

1. **Station** — Rufzeichen und Locator. Ohne diese beiden wird nichts gesendet. Der Haken *Mich auf der
   Stationskarte zeigen* ist gesetzt: Rufzeichen, Locator, Frequenz und die gehörten Stationen gehen dann an
   koggemode.org, keine Nachrichten. Entferne ihn, wenn du das nicht möchtest, oder später unter
   *Einstellungen → Melden*.
2. **Funkgerät** — wähle dein Modell, oder *keins* und stimme von Hand ab. Gerät nicht in der
   Liste? Nimm Hamlib (rigctld), siehe Abschnitt 9.
3. **Audio** — die Soundkarte des Geräts, Ein- und Ausgang (oft *USB Audio CODEC*).

Ohne Gerät klicke oben auf **Demo**: Es wird nichts gesendet, und eine simulierte Station ruft CQ
und antwortet. Der Knopf wird orange und unten steht *DEMO-MODUS*. Klicke noch einmal auf **Demo**,
um zum Gerät zurückzukehren. KOGGE Chat startet immer im normalen Modus, mit deinem Gerät.

Bei jedem Start fragt das Programm **„IC-7300 — stimmt das?"** (mit dem Namen deines Geräts) und
zeigt die Einstellungen. Klicke **Ja, das ist es** oder **Anderes Gerät wählen**. So sendest du
nie mit den Einstellungen von gestern oder eines anderen Geräts.

## 4. Den Transceiver einstellen

Icom IC-7300 / IC-9700, Menü *SET > Connectors > CI-V*:

| Einstellung | Wert |
|---|---|
| CI-V USB Port | Unlink from [REMOTE] |
| CI-V USB Baud Rate | 19200 (oder derselbe Wert wie in KOGGE Chat) |
| CI-V Transceive | OFF |
| CI-V USB Echo Back | OFF |

Außerdem: *DATA MOD = USB*, Betrieb in **USB-D**, Filter mindestens 2,4 kHz, Sprachprozessor und
Equalizer aus. Unter Windows meldet sich das Gerät mit zwei USB-Geräten: Wähle für CAT den
COM-Port *Silicon Labs CP210x USB to UART Bridge*. Beim IC-9700 werden DATA MOD und der
USB-Pegel pro Band eingestellt.

**Leistung und Audiopegel.** Die Leistung regelst du mit RF PWR am Gerät. Drücke dann
**Einstellen** neben *Auto-ALC*: Das Programm sendet einen Träger und findet den richtigen
Audiopegel selbst. Mehr Audio bedeutet nicht mehr Leistung; es macht das Signal breiter und
schlechter lesbar.

## 5. Der Bildschirm

| Bereich | Inhalt |
|---|---|
| Kopfzeile | Rufzeichen, Frequenz, aktives Profil; Uhr, RX/TX-Lampe, **Demo**, **Logbuch**, **Einstellungen**, **Anleitung**, Vollbild, Tag/Nacht. Darunter: Gerät, CAT-Status und Verbindung |
| Bandleiste | Bänder 160 m bis 23 cm, Betriebsart, kHz-Eingabe, Abstimmschritt; breit/mittel/schmal |
| Wasserfall | das Audiospektrum mit der Spektrumkurve darüber. Orange Band = wo du CQ rufst; gelber Wimpel mit Rufzeichen und Rapport = eine gehörte Station. Beim Senden zeichnet der Wasserfall eine dunkle Zeile mit einer roten Markierung, wo du sendest. **Löschen** (neben Kontrast) leert den Wasserfall |
| Der Pfad | Rapport pro empfangener Nachricht, als Balken |
| Verbindung | Gegenstation, Entfernung und Richtung, Audiofrequenz, Geschwindigkeitsstufe, Rapporte, Blöcke gut/fehlerhaft; **Tune** (Träger, standardmäßig 15 s, einstellbar unter *Einstellungen → Funkgerät → Tune-Dauer*; erneut drücken stoppt sofort) und **Stop TX** |
| Sender | PO, SWR, ALC, Id und Vd aus dem Gerät (leer ohne CAT; es wird nichts erfunden) |
| Gespräch | alles Empfangene und Gesendete, mit Uhrzeit und Rufzeichen |
| Gehört | gehörte Stationen mit Rapport, Locator, Entfernung und Frequenz. Anklicken zum Verbinden |
| Jetzt in der Luft | KOGGE-Stationen, die die Stationskarte auf koggemode.org in der letzten halben Stunde gesehen hat, mit Band und Frequenz. Anklicken, und das Programm stellt Band, Modus und Frequenz ein (abschaltbar unter *Einstellungen → Melden*) |
| Audio | Empfangspegel, Ausgangspegel, Auto-ALC |
| Bereit | deine Skeds und die Nachrichten, die im Postfach warten; **Sked…** und **Postfach…** |

Farbe im Wasserfall und in den Listen ist Signalstärke: Blau ist schwach, Orange und Gelb sind stark.

## 6. Eine Verbindung herstellen

1. Wähle ein Band in der Bandleiste.
2. Klicke auf eine ruhige Stelle im Wasserfall: Dort rufst du CQ.
3. Drücke **CQ** (F1), oder warte, bis unter **Gehört** eine Station erscheint.
4. Klicke eine Station unter *Gehört* an, oder tippe das Rufzeichen und drücke **Verbinden** (F2).
5. Tippe deine Nachricht und drücke **Enter**. Shift+Enter ist eine neue Zeile.
6. Hinter deiner Zeile steht *senden…* und dann **zugestellt ✓**, sobald die Gegenstation alles
   empfangen hat.
7. **LOG QSO** trägt die Verbindung ins Logbuch ein; **Trennen** beendet sie. Bleibt es 10 Minuten still, fragt KOGGE Chat von selbst mit einer kurzen Aussendung, ob die Gegenstation noch da ist; diese antwortet ebenfalls von selbst. Kommt nach drei Anfragen nichts zurück, wird die Verbindung geschlossen und ins Logbuch eingetragen.

**Abstimmen ist nicht nötig.** Das Programm durchsucht ständig den ganzen Durchlassbereich
(250–2500 Hz) und dekodiert jede KOGGE-Chat-Aussendung, wo immer sie liegt. Beim Verbinden sendet
es auf der Audiofrequenz der Gegenstation, sodass das ganze QSO an einer Stelle bleibt.

Was nicht ankommt, wird blockweise automatisch wiederholt, und die Geschwindigkeit passt sich dem
Signal an (Stufe 0 bis 4).

## 7. Tasten

| Taste | Aktion |
|---|---|
| F1 · Alt+1 | CQ rufen |
| F2 · Alt+2 | mit der eingetragenen Station verbinden |
| F3–F8 · Alt+3–Alt+8 | eigene Sätze (unter *Einstellungen → Tasten* anpassen) |
| F9 · Alt+9 | senden |
| F10 · Alt+0 | Senden stoppen |
| Esc | Senden sofort stoppen |
| Enter / Shift+Enter | senden / neue Zeile |

Ein Browserfenster behält einige Funktionstasten für sich (F1 öffnet die Hilfe, F6 verschiebt den
Fokus). Funktioniert eine F-Taste nicht, nimm Alt mit der Ziffer.

## 8. Postfach, Bake und Probeaussendung

**Postfach.** Hinterlasse eine Nachricht für eine Station, die gerade nicht in der Luft ist:
Drücke **Postfach…**, trage Rufzeichen und Nachricht ein und drücke *Ins Postfach legen*. Lass das
Programm laufen. Sobald es dieses Rufzeichen hört, verbindet es, sendet die Nachricht und trennt
wieder, auch wenn du nicht dabei bist. Es muss die Station selbst hören; bleib also auf dem Band,
auf dem du sie erwartest. Eine Nachricht bleibt eine Woche stehen und wird höchstens zwanzigmal
versucht.

**Bake.** Alle paar Minuten ein kurzer CQ-Ruf über eine Reihe von Bändern, damit andere wissen,
dass du da bist.

**Probe…** Eine Aussendung ohne Gegenstation, um dein eigenes Signal mit einem Online-Empfänger
(WebSDR, KiwiSDR) oder mit KOGGE Monitor zu prüfen.

### Skeds
Ein Sked ist eine Verabredung mit einer Station. Klicke unter *Bereit* auf **Sked…** und gib Datum und
Uhrzeit (UTC), Rufzeichen, Band und auf Wunsch die Frequenz in kHz ein. Fünf Minuten vorher piept das
Programm und zeigt eine Erinnerung; zur vereinbarten Zeit stellt es das Band (und die Frequenz) ein und
trägt das Rufzeichen ein. Vergangene Skeds verschwinden nach einer halben Stunde von selbst.

### Bericht nach einer Verbindung
Wenn eine Verbindung endet, zeigt KOGGE Chat einen kurzen Bericht: Dauer, mittlerer und
niedrigster/höchster Rapport hier, dein mittlerer Rapport dort, die benutzten Geschwindigkeitsstufen,
Blöcke gut und fehlerhaft und wie viele Blöcke wiederholt werden mussten. **Kopieren** legt ihn in die
Zwischenablage: praktisch für einen Testbericht deines Geräts.

## 9. Andere Geräte (Hamlib)

Unter *Einstellungen → Funkgerät*, **Quelle**:

- **Direkt** — CI-V (Icom), Yaesu, Kenwood/Elecraft/FlexRadio, Xiegu: Modell, COM-Port und
  Baudrate wählen. Nur IC-7300 und IC-9700 wurden mit einem echten Gerät getestet.
- **Hamlib (rigctld)** — für fast jedes Gerät. Starte rigctld, zum Beispiel:
  ```
  rigctld -l                                  (Liste der Modelle mit Nummer)
  rigctld -m 1035 -r COM4 -s 38400 -T 127.0.0.1 -t 4532
  ```
  Trage in KOGGE Chat 127.0.0.1 und Port 4532 ein und drücke *CAT-Verbindung testen*. Läuft in
  deinem Logprogramm schon rigctld (Log4OM, N1MM, WSJT-X), kannst du es mitbenutzen.

PTT geht über CAT, oder wähle RTS, DTR oder VOX mit einem eigenen PTT-Port.

## 10. Wo im Band

Die schmalbandigen Digitalsegmente, in denen 500 Hz erlaubt sind, unter anderem:

| Band | Segment |
|---|---|
| 80 m | 3580–3590 kHz |
| 30 m | 10130–10150 kHz |
| 20 m | 14070–14089 kHz |
| 2 m | 144,150–144,400 MHz |
| 70 cm | 432,000–432,100 MHz (nicht 432,400–432,500: nur Baken) |
| 23 cm | um 1296,600 MHz |

Nicht in den 200-Hz-Segmenten: Die sind für CW. Die voreingestellten Frequenzen sind ein
Ausgangspunkt; ändere sie unter *Einstellungen → Bänder*. Prüfe immer deinen nationalen Bandplan
und deine Zulassung, und verabrede eine Frequenz mit der Gegenstation.

**Identifizierung.** KOGGE Chat sendet dein vollständiges Rufzeichen bei jedem CQ, beim Verbindungsaufbau, mindestens alle 4,5 Minuten während einer Verbindung und nach dem Trennen (ein kurzer Identifizierungsburst; die Gegenstation sieht dich unter *Gehört*). Prüfe die Regeln deiner eigenen Lizenz.

## 11. Wenn es nicht klappt

| Problem | Was tun |
|---|---|
| Keine Stationen | KOGGE Chat ist neu; vielleicht ist niemand in der Luft. Schau auf die Karte auf koggemode.org. Probiere zuerst den Demo-Modus. |
| „COM4 öffnen fehlgeschlagen" | Ist das Gerät an und per USB verbunden? Hält ein anderes Programm den Port? *Einstellungen → Funkgerät → Port freigeben*. |
| Wasserfall mit senkrechten Streifen, Empfang „--" | Es kommt kein Audio an: Prüfe den Audioeingang unter *Einstellungen → Audio*. Ist das USB des Geräts aus, ist auch seine Soundkarte weg. |
| Meldung *Es kommt kein Audio an* über dem Wasserfall | Das Programm bekommt eine Weile kein Audio oder nur Stille. Ist das Gerät an und das USB-Kabel eingesteckt? Ist unter *Einstellungen → Audio* der richtige Eingang gewählt? Die Meldung verschwindet, sobald Audio ankommt. |
| Gerät sendet nicht | CAT-Port, Baudrate und PTT-Methode prüfen. |
| Niedrige Rapporte | ALC zu hoch. Leistung mit RF PWR regeln, nicht mit dem Audiopegel. |
| Blöcke kommen nicht an | Das Programm schaltet selbst zurück; klappt es weiterhin nicht, ein schmaleres Profil wählen. |

## 12. Dateien

| Was | Wo |
|---|---|
| Einstellungen, Postfach, `kogge.log` | `%APPDATA%\KOGGEChat` |
| Logbuch (ADIF, MODE=MFSK, SUBMODE=KOGGECHAT) | `Dokumente\KOGGE Chat\koggechat_log.adi` |

Das Programm braucht keine Administratorrechte und schreibt nirgendwo sonst hin. Umzug auf einen
anderen PC? Beide Ordner mitnehmen.

## 13. Rückmeldung

Dies ist eine Beta. Melde Probleme und Ideen mit der Sprechblase oben (oder *Einstellungen → Feedback*): Funkgerät, Computer, Betriebssystem und eine eventuelle Fehlermeldung eintragen und bei Bedarf ein Bildschirmfoto anhängen (Win+Shift+S, dann Strg+V im Formular). Oder, per E-Mail an
feedback@koggemode.org oder als Issue auf GitHub. Nenne bitte die Version (unten rechts), dein
Gerät und deine Windows-Version.

## 14. Fernbedienung (ab 3.6)

Mit der Fernbedienung benutzt du KOGGE Chat von einem anderen PC, einem Handy oder einem Tablet aus. Funkgerät, Soundkarte und KOGGE Chat selbst bleiben auf dem PC im Shack; das andere Gerät bekommt nur den Bildschirm. Es geht kein Ton über das Netzwerk, eine normale Mobilfunkverbindung reicht also.

Aus der Ferne kannst du chatten, CQ rufen, verbinden, das Band wechseln und Tune benutzen. Einstellungen, COM-Port und Updates gehen nur am PC im Shack. Lass KOGGE Chat dort geöffnet: schließt du das Fenster, endet auch die Fernbedienung.

**Sicherheit**

- Bricht die Verbindung zum Gerät ab, während KOGGE Chat sendet, stoppt das Senden innerhalb von etwa 15 Sekunden, und eine laufende Verbindung wird ordentlich getrennt.
- Der rote Knopf **Stop TX** ist aus der Ferne immer zu sehen.
- Das Gerät aus der Ferne sendet alle paar Sekunden ein Lebenszeichen. Schläft das Handy ein oder steckst du es ein, stoppt das Senden ebenfalls. Lass den Bildschirm während einer Verbindung an.
- Postfachnachrichten und Skeds lassen sich nur im Shack anlegen: sie können viel später von selbst senden.
- Von außerhalb deines eigenen Netzes kannst du dich nur mit Zwei-Schritt-Anmeldung anmelden.
- Beachte auch die Regeln deiner Lizenz für den Fernbetrieb deiner Station.

### A. Im eigenen Netzwerk

1. Öffne am PC *Einstellungen → Fernbedienung*. Hake **Fernbedienung an** an, wähle ein Passwort mit mindestens 8 Zeichen und klicke auf **Übernehmen**.
2. Beim ersten Mal fragt Windows, ob KOGGE Chat ins Netzwerk darf. Wähle **Private Netzwerke**.
3. Scanne den QR-Code mit deinem Handy oder Tablet; es muss im selben WLAN sein. Stehen mehrere Adressen da, ist die oberste meist die richtige. Adressen mit „virtuell“ (WSL, VirtualBox) funktionieren meist nicht.
4. Beim ersten Mal warnt der Browser, dass er das Zertifikat nicht kennt. Das stimmt: es ist das eigene Zertifikat deines PCs. Vergleiche bei Bedarf den Fingerabdruck und fahre fort.
5. Melde dich mit deinem Passwort an. Unter *Angemeldete Geräte* siehst du jedes Gerät und kannst es dort wieder abmelden.

### B. Unterwegs mit einem VPN (am einfachsten)

Installiere das kostenlose Programm **Tailscale** auf dem PC im Shack und auf deinem Handy, Tablet oder Laptop, und melde dich auf beiden mit demselben Konto an. Unter *Fernbedienung* erscheint dann eine zusätzliche Adresse (100.x.x.x) mit „VPN (unterwegs)“. Scanne diese Adresse; sie funktioniert dann überall, auch über 4G. Am Router musst du nichts ändern.

### C. Über das Internet mit deinem Router

So erreichst du KOGGE Chat von jedem Browser aus, zum Beispiel bei der Arbeit, ohne zusätzliches Programm. Dein PC ist dann aber offen im Internet; mach deshalb alle Schritte.

1. **Zwei-Schritt-Anmeldung einschalten (Pflicht).** Klicke unter *Zwei-Schritt-Anmeldung* auf **Zwei-Schritt-Anmeldung einrichten**. Scanne den Code mit einer Authenticator-App (zum Beispiel Google Authenticator oder Microsoft Authenticator), gib den 6-stelligen Code ein und klicke auf **Bestätigen**. Ab dann ist beim Anmelden neben dem Passwort auch dieser Code nötig.
2. **Ein fester Name (DDNS).** Deine Adresse im Internet kann sich ändern. Lege auf duckdns.org einen kostenlosen Namen an, zum Beispiel `meincall.duckdns.org`. Stelle im Router unter *DDNS* den Anbieter auf **DuckDNS** und trage Namen und Token von DuckDNS ein.
3. **Eine feste Adresse für deinen PC.** Gib deinem PC im Router eine feste Adresse (*IP-Adressreservierung* oder *DHCP-Reservierung*). Die MAC-Adresse findest du am PC mit `ipconfig /all`: die *Physische Adresse* der Netzwerkverbindung mit deiner IPv4-Adresse.
4. **Portweiterleitung.** Leite im Router den äußeren Port **443** (TCP) an die Adresse deines PCs weiter, Port **47450** (oder den Port unter *Fernbedienung*). Nimm 443: Netzwerke bei der Arbeit oder im Hotel lassen meist nur 80 und 443 durch. Benutzt dein Router Port 443 selbst, etwa für den Fernzugriff, schalte das ab.
5. **In KOGGE Chat.** Trage unter *Über das Internet* deinen **Domainnamen** ein (zum Beispiel `meincall.duckdns.org`), hake **Zertifikat bei Let's Encrypt anfordern** an und klicke auf **Übernehmen**. KOGGE Chat fordert dann selbst ein Zertifikat an und erneuert es auch selbst. Nach einer Minute steht dort „gültig bis“ mit einem Datum.
6. **Testen.** Schalte das WLAN am Handy aus und öffne über 4G `https://meincall.duckdns.org/`. Melde dich mit Passwort und dem Code aus der App an.

Meldet sich jemand von außen an, erscheint eine Meldung auf dem Bildschirm im Shack, und es wird in `kogge.log` vermerkt. Nach 20 Fehlversuchen von außen innerhalb von 10 Minuten wird das Anmelden von außen für eine Viertelstunde gesperrt; aus deinem eigenen Netz kannst du dich weiter anmelden.

Klappt das Zertifikat nicht? Prüfe die Portweiterleitung und den DDNS-Namen. Vergleiche auch die Internetadresse (WAN-IP) im Router mit der Anzeige einer „Wie ist meine IP“-Seite: sind sie verschieden, nutzt dein Anbieter geteilte Adressen (CGNAT), und Portweiterleitung funktioniert nicht. Nimm dann B.

### D. Cloudflare Tunnel (wenn du eine eigene Domain bei Cloudflare hast)

Trage unter *Über das Internet* den Namen des Tunnels als **Domainnamen** ein (ohne Let's Encrypt anzuhaken); KOGGE Chat nimmt nur Namen an, die es kennt. Installiere `cloudflared` auf dem PC und lege in Cloudflare Zero Trust einen Tunnel mit einem *Public Hostname* auf `https://localhost:47450` an, mit *No TLS Verify* an. Setze eine *Access*-Regel davor, nur mit deiner eigenen E-Mail-Adresse. Dein Router bleibt dann zu; KOGGE Chat erkennt die echte Adresse des Besuchers hinter dem Tunnel.

### Wenn es nicht klappt

- **Das Handy findet die Adresse nicht:** ist es im selben Netzwerk? Hast du bei der Windows-Frage *Private Netzwerke* gewählt?
- **„Zu viele Versuche“:** warte die angezeigte Zeit ab.
- **Der Code wird nicht angenommen:** stelle die Uhrzeit am Handy auf automatisch. Ein Code gilt nur einmal; nimm sonst den nächsten.
- **Handy verloren:** klicke am PC unter *Zwei-Schritt-Anmeldung* auf **Neu einrichten** und melde unter *Angemeldete Geräte* alles ab.

KOGGE Chat ist freie Software unter der MIT-Lizenz.
