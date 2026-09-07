// Package fonts holds gsKit fonts (FNT format), embedded at compile time.
package fonts

import _ "embed"

//go:align 16
//go:embed arial.fnt
var Arial []byte

// Pixel is an 8x8 pixel font (tools/mkpixfont.py); draw it with the
// nearest filter at whole scales.
//
//go:align 16
//go:embed pixel.fnt
var Pixel []byte
