//go:build !darwin || !cgo

package main

func rexFonts() (regular, bold []fontFile) { return nil, nil }
