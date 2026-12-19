// KOGGE Chat - chatmode voor de korte golf
// Copyright (c) 2026 Richard A. Hendriksen, PD3RAH
// Vrije software onder de MIT-licentie; zie het bestand LICENSE.

package main

import (
	"sync"
	"testing"
	"time"
)

// De ARQ-toestandsmachine (ChatLink) is niet thread-safe. De planner roept
// Poll aan terwijl de webinterface, de postbus en het baken tegelijk tekst
// versturen, verbinden en de stand opvragen. Draai met -race: zonder een
// gemeenschappelijk slot op de verbinding meldt de race-detector hier een
// gelijktijdige schrijfactie.
func TestChatGelijktijdigPollEnBediening(t *testing.T) {
	cfg := *defaultConfig()
	cfg.MyCall, cfg.MyGrid, cfg.Mode = "PA3TEST", "JO22", "CHAT-W"
	cfg.DemoMode = false
	e := NewEngine(&cfg, NewHub())
	e.aout = simOut{} // zenden gaat naar niets
	// genoeg (stille) audio in de ring om te kunnen zoeken
	e.mu.Lock()
	e.total = int64(4 * 12000)
	e.mu.Unlock()
	c := NewChatEngine(e)
	e.chat = c
	c.Configure(&cfg)

	stop := make(chan struct{})
	var wg sync.WaitGroup
	wg.Add(3)
	go func() { // de planner
		defer wg.Done()
		for {
			select {
			case <-stop:
				return
			default:
				c.Poll()
			}
		}
	}()
	go func() { // de interface
		defer wg.Done()
		for i := 0; ; i++ {
			select {
			case <-stop:
				return
			default:
				_ = c.Status()
				c.Bezet()
				c.Toestand()
			}
		}
	}()
	go func() { // een nieuwe instelling midden in het werk
		defer wg.Done()
		for i := 0; ; i++ {
			select {
			case <-stop:
				return
			default:
				c.Connect("PE1DEMO", "JO21")
				c.Disconnect()
				if i%20 == 0 {
					c.Configure(&cfg)
				}
			}
		}
	}()
	time.Sleep(1500 * time.Millisecond)
	close(stop)
	wg.Wait()
}
