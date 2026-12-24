// KOGGE Chat - chatmode voor de korte golf
// Copyright (c) 2026 Richard A. Hendriksen, PD3RAH
// Vrije software onder de MIT-licentie; zie het bestand LICENSE.

//go:build !windows && !linux && !darwin

package main

func ListAudio() (ins, outs []string) { return nil, nil }

func newAudioIn() AudioIn   { return &simIn{sim: NewSimRadio()} }
func newAudioOut() AudioOut { return simOut{} }
