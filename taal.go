// KOGGE Chat - chatmode voor de korte golf
// Copyright (c) 2026 Richard A. Hendriksen, PD3RAH
// Vrije software onder de MIT-licentie; zie het bestand LICENSE.

package main

// Meldingen uit de kern in de taal van de gebruiker. De Nederlandse tekst is
// de sleutel; staat een melding hier niet in, dan gaat hij zoals hij is naar
// het scherm. Zo kan er nooit een melding wegvallen doordat een vertaling
// ontbreekt.
//
// De bediening zelf wordt in de pagina vertaald (ui/talen.js); hier staat
// alleen wat de kern zelf opstelt, inclusief de opmaakregels waar getallen in
// komen - die worden vertaald vóór het invullen.
var vertalingen = map[string]map[string]string{
	"en": {
		"Smal (CHAT-N) aangezet: op HF haalt dat ruim 4 dB meer uit hetzelfde vermogen.":                                              "Narrow (CHAT-N) switched on: on HF that gets over 4 dB more out of the same power.",
		"Breed (CHAT-W) aangezet: op VHF en hoger is snelheid meestal nuttiger dan gevoeligheid.":                                     "Wide (CHAT-W) switched on: on VHF and up, speed is usually worth more than sensitivity.",
		"Midden (CHAT-M) aangezet: 300 Hz, ruim 2 dB gevoeliger dan breed en bijna twee keer zo snel als smal.":                       "Medium (CHAT-M) switched on: 300 Hz, over 2 dB more sensitive than wide and nearly twice as fast as narrow.",
		"Auto-ALC kon niets meten: de set meldde geen vermogen tijdens het zenden. Staat PTT op CAT en leest de set zijn meters uit?": "Auto-ALC could not measure anything: the radio reported no power while transmitting. Is PTT set to CAT, and is the radio reporting its meters?",
		"Dit werkt alleen met een echte set, niet in demo-modus.":                                                                     "This only works with a real radio, not in demo mode.",
		"Deze set geeft geen ALC-meter via CAT. Stel het zendniveau met de hand in: zo laag dat de ALC van de set net niet uitslaat.": "This radio offers no ALC meter over CAT. Set the transmit level by hand: just low enough that the radio's ALC stays down.",
		"ALC was %.0f%% → niveau naar %.0f%%":                                                                                         "ALC was %.0f%% → level to %.0f%%",
		"ALC %.0f%% bij niveau %.0f%% — goed":                                                                                         "ALC %.0f%% at level %.0f%% — good",
		"ALC %.0f%% — ruimte over, nog even aankijken":                                                                                "ALC %.0f%% — room to spare, keeping an eye on it",
		"ALC %.0f%% — niveau staat al op 100%%; meer stuurspanning moet uit de set komen (USB MOD Level)":                             "ALC %.0f%% — level is already at 100%%; more drive has to come from the radio (USB MOD Level)",
		"niets gemeten: set meldde geen vermogen":                                                                                     "nothing measured: radio reported no power",
		"deze set geeft geen ALC-meter via CAT":                                                                                       "this radio offers no ALC meter over CAT",
		"wacht op de set...":                                                                                                          "waiting for the radio...",
		"verbonden":                                                                                                                   "connected",
		"geen CAT":                                                                                                                    "no CAT",
		"het bericht is te lang; maak het korter":                                                                                     "the message is too long; please shorten it",
		"Niet tijdens het zenden. Wacht tot de uitzending klaar is, of druk op Stop TX.":                                              "Not while transmitting. Wait until the transmission has finished, or press Stop TX.",
		"Dit bericht wordt nu verstuurd en kan niet meer worden tegengehouden. Druk op Verbreken als je de verbinding wilt beëindigen.":                                                                     "This message is being sent now and can no longer be stopped. Press Disconnect if you want to end the connection.",
		"De set heeft het loslaten van de PTT niet bevestigd. De poort blijft open, zodat KOGGE Chat hem nog op ontvangst kan zetten. Zet de set zo nodig met de hand op ontvangst en probeer het opnieuw.": "The radio did not confirm that PTT was released. The port stays open so KOGGE Chat can still switch it back to receive. If needed, switch the radio to receive by hand and try again.",
		"Instellingen konden niet worden opgeslagen": "Settings could not be saved",
	},
	"de": {
		"Smal (CHAT-N) aangezet: op HF haalt dat ruim 4 dB meer uit hetzelfde vermogen.":                                              "Schmal (CHAT-N) eingeschaltet: auf KW holt das gut 4 dB mehr aus derselben Leistung.",
		"Breed (CHAT-W) aangezet: op VHF en hoger is snelheid meestal nuttiger dan gevoeligheid.":                                     "Breit (CHAT-W) eingeschaltet: auf UKW und höher ist Geschwindigkeit meist mehr wert als Empfindlichkeit.",
		"Midden (CHAT-M) aangezet: 300 Hz, ruim 2 dB gevoeliger dan breed en bijna twee keer zo snel als smal.":                       "Mittel (CHAT-M) eingeschaltet: 300 Hz, gut 2 dB empfindlicher als breit und fast doppelt so schnell wie schmal.",
		"Auto-ALC kon niets meten: de set meldde geen vermogen tijdens het zenden. Staat PTT op CAT en leest de set zijn meters uit?": "Auto-ALC konnte nichts messen: das Gerät meldete beim Senden keine Leistung. Steht PTT auf CAT, und liest das Gerät seine Instrumente aus?",
		"Dit werkt alleen met een echte set, niet in demo-modus.":                                                                     "Das geht nur mit einem echten Gerät, nicht im Demo-Modus.",
		"Deze set geeft geen ALC-meter via CAT. Stel het zendniveau met de hand in: zo laag dat de ALC van de set net niet uitslaat.": "Dieses Gerät liefert keine ALC-Anzeige über CAT. Stelle die Aussteuerung von Hand ein: so niedrig, dass die ALC des Geräts gerade nicht ausschlägt.",
		"ALC was %.0f%% → niveau naar %.0f%%":                                                                                         "ALC war %.0f%% → Pegel auf %.0f%%",
		"ALC %.0f%% bij niveau %.0f%% — goed":                                                                                         "ALC %.0f%% bei Pegel %.0f%% — gut",
		"ALC %.0f%% — ruimte over, nog even aankijken":                                                                                "ALC %.0f%% — noch Luft, wird beobachtet",
		"ALC %.0f%% — niveau staat al op 100%%; meer stuurspanning moet uit de set komen (USB MOD Level)":                             "ALC %.0f%% — Pegel steht schon auf 100%%; mehr Ansteuerung muss aus dem Gerät kommen (USB MOD Level)",
		"niets gemeten: set meldde geen vermogen":                                                                                     "nichts gemessen: Gerät meldete keine Leistung",
		"deze set geeft geen ALC-meter via CAT":                                                                                       "dieses Gerät liefert keine ALC-Anzeige über CAT",
		"wacht op de set...":                                                                                                          "warte auf das Gerät...",
		"verbonden":                                                                                                                   "verbunden",
		"geen CAT":                                                                                                                    "kein CAT",
		"het bericht is te lang; maak het korter":                                                                                     "die Nachricht ist zu lang; bitte kürzen",
		"Niet tijdens het zenden. Wacht tot de uitzending klaar is, of druk op Stop TX.":                                              "Nicht während des Sendens. Warte, bis die Aussendung fertig ist, oder drücke TX stopp.",
		"Dit bericht wordt nu verstuurd en kan niet meer worden tegengehouden. Druk op Verbreken als je de verbinding wilt beëindigen.":                                                                     "Diese Nachricht wird gerade gesendet und kann nicht mehr aufgehalten werden. Drücke Trennen, wenn du die Verbindung beenden willst.",
		"De set heeft het loslaten van de PTT niet bevestigd. De poort blijft open, zodat KOGGE Chat hem nog op ontvangst kan zetten. Zet de set zo nodig met de hand op ontvangst en probeer het opnieuw.": "Das Gerät hat das Lösen der PTT nicht bestätigt. Der Port bleibt offen, damit KOGGE Chat es noch auf Empfang schalten kann. Schalte das Gerät bei Bedarf von Hand auf Empfang und versuche es erneut.",
		"Instellingen konden niet worden opgeslagen": "Einstellungen konnten nicht gespeichert werden",
	},
}

// tr vertaalt één tekst naar de gekozen taal.
func tr(taal, nl string) string {
	if taal == "" || taal == "nl" {
		return nl
	}
	if w, ok := vertalingen[taal]; ok {
		if v, ok := w[nl]; ok {
			return v
		}
	}
	return nl
}

// taalNu geeft de ingestelde taal; standaard Nederlands.
//
// Dit gaat bewust niet via de hoofdvergrendeling van de engine: meldingen
// worden soms opgesteld terwijl die al vastgehouden wordt, en een slot dat
// zichzelf opnieuw wil pakken laat het programma hangen. Een eigen kopie van
// alleen de taal kost niets en kan nooit klemlopen.
func (e *Engine) taalNu() string {
	if v, ok := e.taalKopie.Load().(string); ok && v != "" {
		return v
	}
	return "nl"
}

// zetTaalKopie wordt aangeroepen zodra de instellingen veranderen.
func (e *Engine) zetTaalKopie(taal string) {
	if taal == "" {
		taal = "nl"
	}
	e.taalKopie.Store(taal)
	globaleTaal.Store(taal)
}

// vert vertaalt een tekst of opmaakregel naar de taal van de gebruiker.
func (e *Engine) vert(nl string) string { return tr(e.taalNu(), nl) }
