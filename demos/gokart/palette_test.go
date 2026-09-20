package main

import (
	"bytes"
	_ "embed"
	"testing"
)

//go:embed testdata/kart_yellow.clut.raw
var oldKartYellow []byte

func TestBuildPaletteBase(t *testing.T) {
	var out [1024]byte
	buildPalette(kartPalette, kartMask, 0, 5, out[:])
	if !bytes.Equal(out[:], kartPalette) {
		t.Fatal("red and blue changed the base palette")
	}
}

func TestBuildPaletteYellow(t *testing.T) {
	var out [1024]byte
	buildPalette(kartPalette, kartMask, 2, 5, out[:])
	for i := range out {
		d := int(out[i]) - int(oldKartYellow[i])
		if d < -2 || d > 2 {
			t.Fatalf("byte %d: got %d want %d", i, out[i], oldKartYellow[i])
		}
	}
}
