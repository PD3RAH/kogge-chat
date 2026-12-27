// KOGGE Chat - chatmode voor de korte golf
// Copyright (c) 2026 Richard A. Hendriksen, PD3RAH
// Vrije software onder de MIT-licentie; zie het bestand LICENSE.

package main

import (
	"regexp"
	"sort"
	"strings"
	"sync/atomic"
)

// globaleTaal: de taal van het scherm, voor plekken die de engine niet
// kennen (zoals het antwoord van de webserver).
var globaleTaal atomic.Value

func huidigeTaal() string {
	if v, ok := globaleTaal.Load().(string); ok && v != "" {
		return v
	}
	return "nl"
}

// Meldingen die de kern opstelt met getallen of een foutmelding erin. Die
// komen niet letterlijk in de tabel van taal.go voor, dus herkennen we ze aan
// hun vorm. Elk patroon heeft per taal een sjabloon; $1, $2 ... zijn de
// stukken die uit de Nederlandse melding komen.
type meldPatroon struct {
	re  *regexp.Regexp
	uit map[string]string
}

var meldPatronen = []meldPatroon{
	{regexp.MustCompile(`^Het kanaal was langer dan 2,5 minuut bezet; de wachtende uitzending is niet verstuurd\. Is de band stil, kies dan in de set een breder filter \(2,4 kHz of meer\)\.$`), map[string]string{
		"en": "The channel was busy for more than 2.5 minutes; the waiting transmission was not sent. If the band is quiet, select a wider filter in the radio (2.4 kHz or more).",
		"de": "Der Kanal war länger als 2,5 Minuten belegt; die wartende Aussendung wurde nicht gesendet. Ist das Band ruhig, wähle im Gerät ein breiteres Filter (2,4 kHz oder mehr)."}},
	{regexp.MustCompile(`^De audio-ingang is overstuurd\. Zet het USB-audioniveau van de set \(of het opnameniveau in Windows\) lager\.$`), map[string]string{
		"en": "The audio input is overloaded. Turn down the radio's USB audio level (or the recording level in Windows).",
		"de": "Der Audioeingang ist übersteuert. Stelle den USB-Audiopegel des Geräts (oder den Aufnahmepegel in Windows) niedriger ein."}},
	{regexp.MustCompile(`^Het contact met (\S+) kon niet in het logboek worden geschreven: (.+)$`), map[string]string{
		"en": "The contact with $1 could not be written to the log: $2",
		"de": "Die Verbindung mit $1 konnte nicht ins Logbuch geschrieben werden: $2"}},
	{regexp.MustCompile(`^Interne fout bij het instellen van de ALC: (.+)$`), map[string]string{
		"en": "Internal error while setting the ALC: $1",
		"de": "Interner Fehler beim Einstellen der ALC: $1"}},
	{regexp.MustCompile(`^De postbus kon niet worden opgeslagen: (.+)$`), map[string]string{
		"en": "The mailbox could not be saved: $1",
		"de": "Das Postfach konnte nicht gespeichert werden: $1"}},
	{regexp.MustCompile(`^Verbonden! Dialfrequentie ([0-9.]+) kHz$`), map[string]string{
		"en": "Connected! Dial frequency $1 kHz",
		"de": "Verbunden! Dialfrequenz $1 kHz"}},
	{regexp.MustCompile(`^De afspraken konden niet worden opgeslagen: (.+)$`), map[string]string{
		"en": "The skeds could not be saved: $1",
		"de": "Die Verabredungen konnten nicht gespeichert werden: $1"}},
	{regexp.MustCompile(`^Instellingen konden niet worden opgeslagen: (.+)$`), map[string]string{
		"en": "Settings could not be saved: $1",
		"de": "Einstellungen konnten nicht gespeichert werden: $1"}},
	{regexp.MustCompile(`^Zendbewaking: de zender stond langer dan (\d+) minuten aan, maar de set bevestigt het loslaten niet\. Zet hem meteen met de hand op ontvangst\.$`), map[string]string{
		"en": "Transmit watchdog: the transmitter was on for more than $1 minutes, but the radio does not confirm the release. Switch it to receive by hand at once.",
		"de": "Sendeüberwachung: Der Sender war länger als $1 Minuten an, aber das Gerät bestätigt das Freigeben nicht. Schalte es sofort von Hand auf Empfang."}},
	{regexp.MustCompile(`^Zendbewaking: de zender stond langer dan (\d+) minuten aan en is losgelaten\. Controleer de audio-uitgang en de verbinding met de set\.$`), map[string]string{
		"en": "Transmit watchdog: the transmitter was on for more than $1 minutes and has been released. Check the audio output and the connection to the radio.",
		"de": "Sendeüberwachung: Der Sender war länger als $1 Minuten an und wurde freigegeben. Prüfe den Audioausgang und die Verbindung zum Gerät."}},
	{regexp.MustCompile(`^Klaar: zendniveau (\d+)%, ALC (\d+)%\. De ALC blijft nu rustig, en dat is precies waar je hem wilt hebben\. Zet je vermogen verder met RF PWR\.$`), map[string]string{
		"en": "Done: transmit level $1%, ALC $2%. The ALC now stays quiet, which is exactly where you want it. Set your power further with RF PWR.",
		"de": "Fertig: Sendepegel $1%, ALC $2%. Die ALC bleibt jetzt ruhig, und genau so soll es sein. Stelle die Leistung weiter mit RF PWR ein."}},
	{regexp.MustCompile(`^Klaar: zendniveau (\d+)%, ALC (\d+)%\. Zet je vermogen verder met RF PWR\.$`), map[string]string{
		"en": "Done: transmit level $1%, ALC $2%. Set your power further with RF PWR.",
		"de": "Fertig: Sendepegel $1%, ALC $2%. Stelle die Leistung weiter mit RF PWR ein."}},
	{regexp.MustCompile(`^Bezig met instellen \((\d+)\): ALC (\d+)%, niveau (\d+)%$`), map[string]string{
		"en": "Adjusting ($1): ALC $2%, level $3%",
		"de": "Wird eingestellt ($1): ALC $2%, Pegel $3%"}},
	{regexp.MustCompile(`^Gestopt na acht pogingen op (\d+)%\. Staat het USB-ingangsniveau van de set niet veel te hoog\?$`), map[string]string{
		"en": "Stopped after eight attempts at $1%. Is the radio's USB input level set much too high?",
		"de": "Nach acht Versuchen bei $1% gestoppt. Ist der USB-Eingangspegel des Geräts viel zu hoch?"}},
	{regexp.MustCompile(`^Auto-ALC: ALC was (\d+)%, zendniveau omlaag van (\d+)% naar (\d+)%$`), map[string]string{
		"en": "Auto-ALC: ALC was $1%, transmit level down from $2% to $3%",
		"de": "Auto-ALC: ALC war $1%, Sendepegel herunter von $2% auf $3%"}},
	{regexp.MustCompile(`^Auto-ALC: ALC was (\d+)%, zendniveau omhoog van (\d+)% naar (\d+)%$`), map[string]string{
		"en": "Auto-ALC: ALC was $1%, transmit level up from $2% to $3%",
		"de": "Auto-ALC: ALC war $1%, Sendepegel hinauf von $2% auf $3%"}},
	{regexp.MustCompile(`^Het zendniveau stond op (\d+)%, te laag om nog iets uit te sturen; teruggezet op (\d+)%\. Kijk of de set nu wel vermogen meldt\.$`), map[string]string{
		"en": "The transmit level was at $1%, too low to drive anything; reset to $2%. Check whether the radio now reports power.",
		"de": "Der Sendepegel stand auf $1%, zu niedrig, um etwas auszusteuern; zurückgesetzt auf $2%. Prüfe, ob das Gerät jetzt Leistung meldet."}},
	{regexp.MustCompile(`^De transceiver kan niet naar (\S+) MHz: de (\S+)-band zit waarschijnlijk niet op deze set\. Kies een andere band, of pas de frequentie aan onder Instellingen > Banden\.$`), map[string]string{
		"en": "The transceiver cannot go to $1 MHz: the $2 band is probably not on this radio. Choose another band, or change the frequency under Settings > Bands.",
		"de": "Der Transceiver kann nicht auf $1 MHz: das $2-Band gibt es auf diesem Gerät wohl nicht. Wähle ein anderes Band oder ändere die Frequenz unter Einstellungen > Bänder."}},
	{regexp.MustCompile(`^De set staat op (\S+) MHz: band (\S+) gekozen\.$`), map[string]string{
		"en": "The radio is on $1 MHz: band $2 selected.",
		"de": "Das Gerät steht auf $1 MHz: Band $2 gewählt."}},
	{regexp.MustCompile(`^CAT losgelaten: (.+) is nu vrij voor een ander programma$`), map[string]string{
		"en": "CAT released: $1 is now free for another program",
		"de": "CAT freigegeben: $1 ist jetzt frei für ein anderes Programm"}},
	{regexp.MustCompile(`^LoTW: contact ondertekend en verstuurd$`), map[string]string{"en": "LoTW: contact signed and uploaded", "de": "LoTW: Kontakt signiert und hochgeladen"}},
	{regexp.MustCompile(`^(eQSL|QRZ): contact verstuurd$`), map[string]string{"en": "$1: contact uploaded", "de": "$1: Kontakt hochgeladen"}},
}

func init() {
	extra := map[string][2]string{
		"frequentie buiten bereik":                         {"frequency out of range", "Frequenz außerhalb des Bereichs"},
		"audio-uitgang reageert niet meer na stoppen":      {"audio output no longer responds after stopping", "Audioausgang reagiert nach dem Stoppen nicht mehr"},
		"geen roepnaam":                                    {"no call sign", "kein Rufzeichen"},
		"je hebt de nieuwste versie":                       {"you have the latest version", "du hast die neueste Version"},
		"er ging niets weg; staat het adres goed?":         {"nothing was sent; is the address right?", "es wurde nichts gesendet; stimmt die Adresse?"},
		"onbekende taal":                                   {"unknown language", "unbekannte Sprache"},
		"vul eerst je roepnaam in":                         {"enter your call sign first", "trage zuerst dein Rufzeichen ein"},
		"Geen CAT gekozen; poort voor PTT is wel geopend.": {"No CAT selected; the port for PTT is open.", "Kein CAT gewählt; der Port für PTT ist geöffnet."},
		"TQSL heeft het logboek verwerkt":                  {"TQSL has processed the log", "TQSL hat das Logbuch verarbeitet"},
		"geen poort gekozen":                               {"no port selected", "kein Port gewählt"},
		"nog geen tekst":                                   {"no text yet", "noch kein Text"},
		"postbus is niet beschikbaar":                      {"the mailbox is not available", "der Postkasten ist nicht verfügbar"},
		"De set meldt bij dit vermogen geen meterstanden meer - dat hoort zo bij QRP. Auto-ALC laat het zendniveau staan; regel je vermogen met RF PWR.": {
			"At this power the radio no longer reports meter readings - that is normal for QRP. Auto-ALC leaves the transmit level as it is; set your power with RF PWR.",
			"Bei dieser Leistung meldet das Gerät keine Messwerte mehr - das ist bei QRP normal. Auto-ALC lässt den Sendepegel, wie er ist; regle die Leistung mit RF PWR."},
		"De set krijgt wel audio (de ALC slaat uit) maar meldt geen vermogen.": {
			"The radio does get audio (the ALC moves) but reports no power.",
			"Das Gerät bekommt Audio (die ALC schlägt aus), meldet aber keine Leistung."},
		"RF PWR staat op %.0f%%.": {"RF PWR is at %.0f%%.", "RF PWR steht auf %.0f%%."},
		"Draai die omhoog.":       {"Turn it up.", "Dreh ihn hoch."},
		"Zit de antenne erop en staat de set op de juiste uitgang?": {
			"Is the antenna connected, and is the radio on the right output?",
			"Ist die Antenne angeschlossen, und steht das Gerät auf dem richtigen Ausgang?"},
		"Staat RF PWR niet op nul, en zit de antenne erop?": {
			"Is RF PWR not at zero, and is the antenna connected?",
			"Steht RF PWR nicht auf null, und ist die Antenne angeschlossen?"},
		"Het zendniveau blijft zo staan.": {"The transmit level stays as it is.", "Der Sendepegel bleibt so."},
		"laag vermogen: niets te regelen": {"low power: nothing to adjust", "geringe Leistung: nichts zu regeln"},
		"wel ALC, geen vermogen":          {"ALC but no power", "ALC, aber keine Leistung"},
		"Hiervoor moet de set via CAT verbonden zijn; de ALC-meter wordt uitgelezen.": {
			"For this the radio must be connected via CAT; the ALC meter is read out.",
			"Dafür muss das Gerät über CAT verbunden sein; die ALC-Anzeige wird ausgelesen."},
		"De set antwoordt te traag om de ALC te kunnen meten.": {
			"The radio answers too slowly to measure the ALC.",
			"Das Gerät antwortet zu langsam, um die ALC zu messen."},
		"De set meldt geen vermogen tijdens het zenden, dus de ALC is niet te beoordelen. Staat PTT op CAT, en komt er werkelijk audio naar de set?": {
			"The radio reports no power while transmitting, so the ALC cannot be judged. Is PTT set to CAT, and is audio really reaching the radio?",
			"Das Gerät meldet beim Senden keine Leistung, also ist die ALC nicht zu beurteilen. Steht PTT auf CAT, und kommt wirklich Audio am Gerät an?"},
		"een ander programma houdt de poort vast; Instellingen > Radio > Poort vrijmaken": {
			"another program is holding the port; Settings > Radio > Free the port",
			"ein anderes Programm hält den Port fest; Einstellungen > Radio > Port freigeben"},
		"bestaat die poort nog? Staat de set aan en is de USB-kabel erin?": {
			"does that port still exist? Is the radio on and the USB cable plugged in?",
			"gibt es den Port noch? Ist das Gerät an und das USB-Kabel eingesteckt?"},
		"De installer is gestart; KOGGE Chat sluit nu af.": {
			"The installer has started; KOGGE Chat is closing now.",
			"Das Installationsprogramm ist gestartet; KOGGE Chat wird jetzt beendet."},
	}
	for nl, v := range extra {
		if _, ok := vertalingen["en"][nl]; !ok {
			vertalingen["en"][nl] = v[0]
		}
		if _, ok := vertalingen["de"][nl]; !ok {
			vertalingen["de"][nl] = v[1]
		}
	}
}

// vertaalMelding: eerst letterlijk (taal.go), dan op vorm. Lukt geen van
// beide, dan gaat de melding zoals hij is - liever Nederlands dan niets.
func vertaalMelding(taal, nl string) string {
	if taal == "" || taal == "nl" {
		return nl
	}
	if v := tr(taal, nl); v != nl {
		return v
	}
	for _, p := range meldPatronen {
		if sj, ok := p.uit[taal]; ok && p.re.MatchString(nl) {
			return p.re.ReplaceAllString(nl, sj)
		}
	}
	if taal != "en" && taal != "de" {
		return nl
	}
	// samengestelde foutmeldingen: "Transceiver: poort COM5 openen mislukt: ..."
	return vertaalFout(taal, nl, 0)
}

// Foutmeldingen uit de aansturing van de set, de geluidskaart en het
// bijwerken. Ze komen vaak in elkaar geschoven ("poort COM5 openen mislukt:
// time-out ..."); elk stuk dat op %s staat wordt daarom zelf ook weer
// vertaald. De sjablonen hieronder zijn de Nederlandse fmt.Errorf-teksten,
// met %v, %w, %q en %d allemaal als %s geschreven.
var foutSjablonen = [][3]string{
	{"Vermogen instellen mislukt: %s", "Setting the power failed: %s", "Leistung einstellen fehlgeschlagen: %s"},
	{"audio-uitgang reageert niet meer; de uitzending is afgebroken", "the audio output no longer responds; the transmission was aborted", "der Audioausgang reagiert nicht mehr; die Aussendung wurde abgebrochen"},
	{"de set meldt na loslaten nog steeds zenden", "the radio still reports transmitting after release", "das Gerät meldet nach dem Freigeben weiterhin Senden"},
	{"interne fout bij PTT: %s", "internal error in PTT: %s", "interner Fehler bei der PTT: %s"},
	{"niet afgestemd: de set zendt", "not tuned: the radio is transmitting", "nicht abgestimmt: das Gerät sendet"},
	{"samplefrequentie %s Hz wordt niet ondersteund; stel de geluidskaart in op 48 kHz", "sample rate %s Hz is not supported; set the sound card to 48 kHz", "Abtastrate %s Hz wird nicht unterstützt; stelle die Soundkarte auf 48 kHz ein"},
	{"de set heeft het loslaten van de PTT niet bevestigd; de poort blijft open: %s", "the radio did not confirm that PTT was released; the port stays open: %s", "das Gerät hat das Lösen der PTT nicht bestätigt; der Port bleibt offen: %s"},
	{"aangekomen op %s: %s bewaard", "arrived at %s: %s stored", "angekommen auf %s: %s gespeichert"},
	{"aangekomen op %s", "arrived at %s", "angekommen auf %s"},
	{"GridTracker staat uit of de verbinding lukt niet: %s", "GridTracker is off or the connection fails: %s", "GridTracker ist aus oder die Verbindung klappt nicht: %s"},
	{"proefbericht verstuurd naar %s", "test message sent to %s", "Testnachricht gesendet an %s"},
	{"versturen mislukt: %s", "sending failed: %s", "Senden fehlgeschlagen: %s"},
	{"OK:Gelukt, %s.", "OK:Done, %s.", "OK:Geschafft, %s."},
	{"CAT-PTT zonder CAT-verbinding", "CAT PTT without a CAT connection", "CAT-PTT ohne CAT-Verbindung"},
	{"audio-uitgang schrijven mislukt", "writing to the audio output failed", "Schreiben auf den Audioausgang fehlgeschlagen"},
	{"bijwerken met de installer kan alleen op Windows; het bestand staat in %s", "updating with the installer only works on Windows; the file is in %s", "Aktualisieren mit dem Installationsprogramm geht nur unter Windows; die Datei liegt in %s"},
	{"de controlecode klopt niet; het bestand is niet gebruikt", "the checksum does not match; the file was not used", "die Prüfsumme stimmt nicht; die Datei wurde nicht verwendet"},
	{"de installer is onverwacht groot", "the installer is unexpectedly large", "das Installationsprogramm ist unerwartet groß"},
	{"de installer wordt niet via https aangeboden", "the installer is not offered over https", "das Installationsprogramm wird nicht über https angeboten"},
	{"de website noemt geen controlecode; haal de nieuwe versie zelf op", "the website gives no checksum; download the new version yourself", "die Website nennt keine Prüfsumme; lade die neue Version selbst herunter"},
	{"deze set laat zijn vermogen niet via CAT instellen", "this radio does not allow setting its power via CAT", "dieses Gerät lässt seine Leistung nicht über CAT einstellen"},
	{"er staat geen nieuwere versie klaar", "no newer version is available", "es steht keine neuere Version bereit"},
	{"geen COM-poort gekozen", "no COM port selected", "kein COM-Port gewählt"},
	{"geen geluid binnen de wachttijd", "no sound within the waiting time", "kein Ton innerhalb der Wartezeit"},
	{"geen meterstanden van de set", "no meter readings from the radio", "keine Messwerte vom Gerät"},
	{"geen poort voor RTS/DTR", "no port for RTS/DTR", "kein Port für RTS/DTR"},
	{"het bijwerken is al bezig", "the update is already running", "die Aktualisierung läuft bereits"},
	{"het downloadadres is niet te lezen", "the download address cannot be read", "die Download-Adresse ist nicht lesbar"},
	{"onverwacht CI-V-antwoord", "unexpected CI-V reply", "unerwartete CI-V-Antwort"},
	{"onverwacht antwoord op RF PWR", "unexpected reply to RF PWR", "unerwartete Antwort auf RF PWR"},
	{"onverwacht meterantwoord", "unexpected meter reply", "unerwartete Messwert-Antwort"},
	{"meteruitvraag gestopt", "meter reading stopped", "Messwertabfrage abgebrochen"},
	{"onverwachte bestandsnaam voor de installer", "unexpected file name for the installer", "unerwarteter Dateiname für das Installationsprogramm"},
	{"set kent deze opdracht niet", "the radio does not know this command", "das Gerät kennt diesen Befehl nicht"},
	{"time-out CI-V", "CI-V time-out", "CI-V-Zeitüberschreitung"},
	{"time-out: geen antwoord van transceiver", "time-out: no reply from the transceiver", "Zeitüberschreitung: keine Antwort vom Transceiver"},
	{"%s instellen mislukt: %s", "setting %s failed: %s", "%s einstellen fehlgeschlagen: %s"},
	{"%s openen mislukt: %s (in gebruik door ander programma?)", "opening %s failed: %s (in use by another program?)", "%s öffnen fehlgeschlagen: %s (von einem anderen Programm belegt?)"},
	{"audio-ingang openen mislukt (MMSYSERR %s)", "opening the audio input failed (MMSYSERR %s)", "Öffnen des Audioeingangs fehlgeschlagen (MMSYSERR %s)"},
	{"audio-ingang openen mislukt: %s", "opening the audio input failed: %s", "Öffnen des Audioeingangs fehlgeschlagen: %s"},
	{"audio-uitgang openen mislukt (MMSYSERR %s)", "opening the audio output failed (MMSYSERR %s)", "Öffnen des Audioausgangs fehlgeschlagen (MMSYSERR %s)"},
	{"audio-uitgang openen mislukt: %s", "opening the audio output failed: %s", "Öffnen des Audioausgangs fehlgeschlagen: %s"},
	{"audio-uitgang: %s", "audio output: %s", "Audioausgang: %s"},
	{"audio-uitgang schrijven: %s", "writing to audio output: %s", "Schreiben auf den Audioausgang: %s"},
	{"audio-uitgang sluiten: %s", "closing audio output: %s", "Schließen des Audioausgangs: %s"},
	{"interne fout bij PTT uit: %s", "internal error at PTT off: %s", "interner Fehler bei PTT aus: %s"},
	{"PTT uit niet bevestigd: %s", "PTT off not confirmed: %s", "PTT aus nicht bestätigt: %s"},
	{"het wachtwoord moet minstens %s tekens hebben", "the password must have at least %s characters", "das Passwort muss mindestens %s Zeichen haben"},
	{"eerst een wachtwoord kiezen", "choose a password first", "zuerst ein Passwort wählen"},
	{"geen antwoord van Let's Encrypt binnen 2 minuten", "no answer from Let's Encrypt within 2 minutes", "keine Antwort von Let's Encrypt innerhalb von 2 Minuten"},
	{"Die code klopt niet. Kijk of de klok van je telefoon goed staat en probeer de nieuwe code.", "That code is not correct. Check that your phone's clock is right and try the new code.", "Der Code stimmt nicht. Prüfe, ob die Uhr deines Handys richtig geht, und versuche den neuen Code."},
	{"Haal eerst de domeinnaam weg: via internet blijft tweestapsinlog verplicht.", "Remove the domain name first: over the internet, two-step login stays required.", "Entferne zuerst den Domainnamen: über das Internet bleibt die Zwei-Schritt-Anmeldung Pflicht."},
	{"Dat is geen geldige domeinnaam (bijvoorbeeld naam.duckdns.org).", "That is not a valid domain name (for example name.duckdns.org).", "Das ist kein gültiger Domainname (zum Beispiel name.duckdns.org)."},
	{"Zet eerst tweestapsinlog aan: via internet is dat verplicht.", "Turn on two-step login first: over the internet it is required.", "Schalte zuerst die Zwei-Schritt-Anmeldung ein: über das Internet ist sie Pflicht."},
	{"Ingelogd op afstand via internet: %s (%s)", "Logged in remotely over the internet: %s (%s)", "Aus der Ferne über das Internet angemeldet: %s (%s)"},
	{"kies een poort tussen 1024 en 65535", "choose a port between 1024 and 65535", "wähle einen Port zwischen 1024 und 65535"},
	{"poort %s is niet beschikbaar: %s", "port %s is not available: %s", "Port %s ist nicht verfügbar: %s"},
	{"certificaat: %s", "certificate: %s", "Zertifikat: %s"},
	{"Dit kan alleen op de pc waar KOGGE Chat draait, niet op afstand.", "This can only be done on the PC where KOGGE Chat runs, not remotely.", "Das geht nur am PC, auf dem KOGGE Chat läuft, nicht aus der Ferne."},
	{"Een uitzending die een afgemeld apparaat had klaargezet, is vervallen.", "A transmission queued by a device that was logged out has been cancelled.", "Eine Aussendung, die ein abgemeldetes Gerät vorbereitet hatte, wurde verworfen."},
	{"Het instellingenbestand was beschadigd. Kijk je instellingen na; het oude bestand is bewaard als config-beschadigd.json.", "The settings file was damaged. Check your settings; the old file has been kept as config-beschadigd.json.", "Die Einstellungsdatei war beschädigt. Prüfe deine Einstellungen; die alte Datei wurde als config-beschadigd.json aufbewahrt."},
	{"Het instellingenbestand was beschadigd. Kijk je instellingen na.", "The settings file was damaged. Check your settings.", "Die Einstellungsdatei war beschädigt. Prüfe deine Einstellungen."},
	{"Zenden gestopt en verbinding verbroken: het apparaat op afstand was niet meer bereikbaar.", "Transmitting stopped and connection closed: the remote device could no longer be reached.", "Senden gestoppt und Verbindung getrennt: das Gerät aus der Ferne war nicht mehr erreichbar."},
	{"audio-ingang: geen geheugen voor de buffers", "audio input: no memory for the buffers", "Audioeingang: kein Speicher für die Puffer"},
	{"audio-uitgang: geen geheugen voor de buffer", "audio output: no memory for the buffer", "Audioausgang: kein Speicher für den Puffer"},
	{"audio-ingang %s niet gevonden; is de set losgekoppeld of heeft Windows de naam veranderd? Kies hem opnieuw onder Instellingen → Audio", "audio input %s not found; is the radio disconnected, or did Windows change its name? Choose it again under Settings → Audio", "Audioeingang %s nicht gefunden; ist das Gerät getrennt, oder hat Windows den Namen geändert? Wähle ihn neu unter Einstellungen → Audio"},
	{"audio-uitgang %s niet gevonden; is de set losgekoppeld of heeft Windows de naam veranderd? Kies hem opnieuw onder Instellingen → Audio", "audio output %s not found; is the radio disconnected, or did Windows change its name? Choose it again under Settings → Audio", "Audioausgang %s nicht gefunden; ist das Gerät getrennt, oder hat Windows den Namen geändert? Wähle ihn neu unter Einstellungen → Audio"},
	{"audio-uitgang %s kan niet openen (MMSYSERR %s)", "audio output %s cannot be opened (MMSYSERR %s)", "Audioausgang %s lässt sich nicht öffnen (MMSYSERR %s)"},
	{"interne fout tijdens zenden: %s", "internal error while transmitting: %s", "interner Fehler beim Senden: %s"},
	{"PTT aan niet gelukt: %s", "PTT on failed: %s", "PTT ein fehlgeschlagen: %s"},
	{"baudrate %s wordt niet ondersteund", "baud rate %s is not supported", "Baudrate %s wird nicht unterstützt"},
	{"chatmodus staat niet aan", "chat mode is not on", "Chatmodus ist nicht an"},
	{"de installer kon niet starten (code %s)", "the installer could not start (code %s)", "das Installationsprogramm konnte nicht starten (Code %s)"},
	{"de installer staat niet op %s; haal hem zelf op", "the installer is not on %s; download it yourself", "das Installationsprogramm liegt nicht auf %s; lade es selbst herunter"},
	{"de server antwoordde met %s", "the server replied with %s", "der Server antwortete mit %s"},
	{"geen antwoord van rigctld: %s", "no reply from rigctld: %s", "keine Antwort von rigctld: %s"},
	{"onverwacht antwoord van rigctld: %s", "unexpected reply from rigctld: %s", "unerwartete Antwort von rigctld: %s"},
	{"geen verbinding met rigctld op %s: %s", "no connection with rigctld on %s: %s", "keine Verbindung mit rigctld auf %s: %s"},
	{"het versiebestand is niet te lezen", "the version file cannot be read", "die Versionsdatei ist nicht lesbar"},
	{"het versiebestand noemt geen versie", "the version file gives no version", "die Versionsdatei nennt keine Version"},
	{"leeg antwoord op %s", "empty reply to %s", "leere Antwort auf %s"},
	{"onbegrijpelijk antwoord %s op %s", "unintelligible reply %s to %s", "unverständliche Antwort %s auf %s"},
	{"onbegrijpelijk vermogen %s", "unintelligible power %s", "unverständliche Leistung %s"},
	{"onbekend protocol %s", "unknown protocol %s", "unbekanntes Protokoll %s"},
	{"onverwacht antwoord %s", "unexpected reply %s", "unerwartete Antwort %s"},
	{"onverwachte S-meter %s", "unexpected S-meter %s", "unerwartetes S-Meter %s"},
	{"onverwachte meterwaarde %s", "unexpected meter value %s", "unerwarteter Messwert %s"},
	{"ophalen afgebroken: %s", "download cancelled: %s", "Herunterladen abgebrochen: %s"},
	{"ophalen mislukt: %s", "download failed: %s", "Herunterladen fehlgeschlagen: %s"},
	{"poort %s openen mislukt: %s", "opening port %s failed: %s", "Öffnen von Port %s fehlgeschlagen: %s"},
	{"poort instellen mislukt: %s", "setting up the port failed: %s", "Einrichten des Ports fehlgeschlagen: %s"},
	{"poortinstellingen lezen mislukt: %s", "reading the port settings failed: %s", "Lesen der Port-Einstellungen fehlgeschlagen: %s"},
	{"rigctld meldt fout %s op %s", "rigctld reports error %s on %s", "rigctld meldet Fehler %s bei %s"},
	{"rigctld op %s antwoordt, maar de set niet: %s", "rigctld on %s answers, but the radio does not: %s", "rigctld auf %s antwortet, aber das Gerät nicht: %s"},
	{"verbinding met rigctld is gesloten", "the connection with rigctld was closed", "die Verbindung mit rigctld wurde geschlossen"},
	{"melden mislukt: %s", "reporting failed: %s", "Melden fehlgeschlagen: %s"},
	{"kijken lukte niet: %s", "checking failed: %s", "Prüfen fehlgeschlagen: %s"},
	{"Transceiver: %s", "Transceiver: %s", "Transceiver: %s"},
	{"Audio-uitgang: %s", "Audio output: %s", "Audioausgang: %s"},
	{"LET OP: de set heeft het loslaten van de PTT niet bevestigd. Kijk meteen of hij nog zendt en zet hem zo nodig met de hand op ontvangst. (%s)", "WARNING: the radio did not confirm releasing PTT. Check at once whether it is still transmitting, and switch it to receive by hand if needed. (%s)", "ACHTUNG: das Gerät hat das Loslassen der PTT nicht bestätigt. Prüfe sofort, ob es noch sendet, und schalte es nötigenfalls von Hand auf Empfang. (%s)"},
	{"CAT: %s", "CAT: %s", "CAT: %s"},
	{"PTT: %s", "PTT: %s", "PTT: %s"},
	{"Audio: %s", "Audio: %s", "Audio: %s"},
	{"LoTW: %s", "LoTW: %s", "LoTW: %s"},
}

type foutPatroon struct {
	re     *regexp.Regexp
	en, de string
}

var foutPatronen = func() []foutPatroon {
	uit := make([]foutPatroon, 0, len(foutSjablonen))
	for _, f := range foutSjablonen {
		delen := strings.Split(f[0], "%s")
		for i := range delen {
			delen[i] = regexp.QuoteMeta(delen[i])
		}
		// het laatste gat mag alles bevatten, de andere zo weinig mogelijk
		re := strings.Join(delen, "(.+?)")
		if strings.HasSuffix(f[0], "%s") {
			re = strings.TrimSuffix(re, "(.+?)") + "(.+)"
		}
		uit = append(uit, foutPatroon{regexp.MustCompile("^" + re + "$"), f[1], f[2]})
	}
	// Een sjabloon dat met een invulplek begint ("%s openen mislukt") past op
	// bijna alles; die komen pas als niets anders paste. Verder gaan de
	// langste voor, dan wint "aangekomen op %s: %s bewaard" van "aangekomen op %s".
	sort.SliceStable(uit, func(i, j int) bool {
		a, b := uit[i].re.String(), uit[j].re.String()
		va, vb := strings.HasPrefix(a, "^(.+"), strings.HasPrefix(b, "^(.+")
		if va != vb {
			return !va
		}
		return len(a) > len(b)
	})
	return uit
}()

// vertaalFout vertaalt een (samengestelde) foutmelding, tot vier lagen diep.
func vertaalFout(taal, s string, diepte int) string {
	if v := tr(taal, s); v != s {
		return v
	}
	if diepte > 4 {
		return s
	}
	for _, p := range foutPatronen {
		m := p.re.FindStringSubmatch(s)
		if m == nil {
			continue
		}
		sj := p.en
		if taal == "de" {
			sj = p.de
		}
		i := 0
		return regexp.MustCompile(`%s`).ReplaceAllStringFunc(sj, func(string) string {
			i++
			if i < len(m) {
				return vertaalFout(taal, m[i], diepte+1)
			}
			return ""
		})
	}
	return s
}
