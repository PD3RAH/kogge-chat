// KOGGE Chat - chatmode voor de korte golf
// Copyright (c) 2026 Richard A. Hendriksen, PD3RAH
// Vrije software onder de MIT-licentie; zie het bestand LICENSE.

package main

import (
	"bytes"
	"io"
	"net/http"
)

func ioReadAllMax(r *http.Request, max int64) ([]byte, error) {
	return io.ReadAll(io.LimitReader(r.Body, max))
}

func ioNopCloser(b []byte) io.ReadCloser { return io.NopCloser(bytes.NewReader(b)) }

// bezigMetZenden: zendt de set, of loopt er een gesprek of uitzending die
// zelf nog kan gaan zenden?
func (e *Engine) bezigMetZenden() bool {
	e.mu.Lock()
	z := e.transmitting || e.tuning
	ch := e.chat
	e.mu.Unlock()
	return z || (ch != nil && ch.Bezet())
}
