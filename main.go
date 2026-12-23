// KOGGE Chat - chatmode voor de korte golf
// Copyright (c) 2026 Richard A. Hendriksen, PD3RAH
// Vrije software onder de MIT-licentie; zie het bestand LICENSE.

package main

import (
	"flag"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"time"
)

const defaultPort = 47325 // eigen poort, zodat KOGGE Chat naast KOGGE kan draaien

// Versie is het versienummer van het programma. Hou dit gelijk met
// installer.nsi (VERSION) en res/kogge.rc.
const Versie = "3.5.0"

// Fase staat los van het versienummer, zodat meldingen aan de kaartserver
// een schoon nummer houden. Leeg maken zodra de set-ondersteuning buiten de
// IC-7300 en IC-9700 door anderen is beproefd.
const Fase = "bèta"

func main() {
	port := flag.Int("port", defaultPort, "HTTP-poort (localhost)")
	noWin := flag.Bool("nowindow", false, "geen venster openen")
	handleiding := flag.String("handleiding", "", "alleen de handleiding openen, in deze taal (nl, en, de, fr of es)")
	flag.Parse()
	pad := "/"
	if *handleiding != "" {
		pad = handleidingPad(handleidingTaal(*handleiding, ""))
	}

	lf, err := os.OpenFile(filepath.Join(appDir(), "kogge.log"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err == nil {
		log.SetOutput(lf)
		vangFoutenOp(lf)
	}
	// draait KOGGE al? Dan alleen het venster openen.
	if r, err := http.Get("http://127.0.0.1:" + itoa(*port) + "/api/ping"); err == nil {
		r.Body.Close()
		if !*noWin {
			openWindow("http://127.0.0.1:" + itoa(*port) + pad)
		}
		return
	}
	cfg := loadConfig()
	hub := NewHub()
	if *handleiding != "" {
		// Startmenu > Handleiding, terwijl KOGGE Chat niet draait: alleen de
		// pagina tonen; set, audio en zender blijven ongemoeid.
		url, err := startHandleidingServer(cfg, hub)
		if err != nil {
			fatal("Kan lokale server niet starten: " + err.Error())
		}
		if *noWin {
			println("Handleiding op", url+pad)
		} else {
			openWindow(url + pad)
		}
		wachtOpVenster(hub)
		return
	}
	eng := NewEngine(cfg, hub)
	url, err := startServer(eng, hub, *port)
	if err != nil {
		url, err = startServer(eng, hub, 0)
		if err != nil {
			fatal("Kan lokale server niet starten: " + err.Error())
		}
	}
	// bij het starten kort melden van wie het is en onder welke
	// voorwaarden het verspreid wordt
	log.Println("KOGGE Chat " + Versie + " - Copyright (C) 2026 Richard A. Hendriksen, PD3RAH\nVrije software onder de MIT-licentie; ZONDER ENIGE GARANTIE.\nJe mag dit programma verspreiden en aanpassen; zie het bestand LICENSE.")
	log.Println("KOGGE Chat gestart op", url)
	eng.Start()
	if *noWin {
		println("KOGGE Chat draait op", url)
		select {}
	}
	openWindow(url)
	wachtOpVenster(hub)
	eng.Halt()
	eng.rig.Close()
}

// wachtOpVenster keert terug zodra er geen pagina meer openstaat.
func wachtOpVenster(hub *Hub) {
	// Hoe lang het programma draait, hangt af van het venster - maar niet van
	// het proces dat we net gestart hebben. Edge en Chrome geven een nieuw
	// proces meteen door aan een exemplaar dat al met hetzelfde profiel
	// draait en sluiten zichzelf; wachten op dat proces betekent dan dat
	// KOGGE Chat meteen afsluit terwijl het venster gewoon openstaat, en dat
	// venster krijgt vervolgens "verbinding geweigerd" te zien.
	//
	// Daarom kijken we naar het venster zelf: zolang er een pagina verbonden
	// is, draaien we door, en we stoppen pas als er twintig seconden lang
	// geen meer hangt. Bij het starten krijgt het venster een minuut de tijd
	// om zich te melden.
	begonnen := time.Now()
	for {
		time.Sleep(2 * time.Second)
		n, last := hub.Clients()
		if n > 0 {
			continue
		}
		if last.IsZero() {
			if time.Since(begonnen) > 60*time.Second {
				break
			}
			continue
		}
		if time.Since(last) > 20*time.Second {
			break
		}
	}
}

func itoa(i int) string {
	return strconv.Itoa(i)
}
