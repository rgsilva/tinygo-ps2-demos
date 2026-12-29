package main

import (
	"unsafe"

	gokart "github.com/rgsilva/ps2go-demos/demos/gokart/sim"
)

type paletteHLS struct {
	h, l, s float32
}

// These are the medians recolor.py measured from kart-red.png.
var paintTargets = [gokart.Colors]paletteHLS{
	{0.006880734, 0.388235294, 0.928934010},
	{0.273809524, 0.335294118, 0.916167665},
	{0.136098981, 0.464705882, 0.983122363},
	{0.075880759, 0.478431373, 0.991769547},
	{0.911458333, 0.517647059, 0.821138211},
	{0.622076023, 0.447058824, 0.991596639},
	{0.760752688, 0.382352941, 0.989743590},
	{0, 0.892156863, 0.018181818},
}

var gopherTargets = [gokart.Colors]paletteHLS{
	{0.006880734, 0.650980392, 0.734104046},
	{0.273809524, 0.650980392, 0.734104046},
	{0.136098981, 0.650980392, 0.734104046},
	{0.075880759, 0.650980392, 0.734104046},
	{0.911458333, 0.650980392, 0.734104046},
	{0.528423773, 0.650980392, 0.734104046},
	{0.760752688, 0.650980392, 0.734104046},
	{0, 0.850980392, 0.080000000},
}

var paintBase = paintTargets[0]
var gopherBase = gopherTargets[5]

// buildPalette recolours the paint and gopher entries of a CSM1 palette.
func buildPalette(base []byte, mask []byte, paint, gopher int, out []byte) {
	copy(out, base)
	if paint < 0 || paint >= gokart.Colors {
		paint = 0
	}
	if gopher < 0 || gopher >= gokart.Colors {
		gopher = 5
	}
	for i := 0; i < 256; i++ {
		kind := mask[i]
		if (kind != 1 || paint == 0) && (kind != 2 || gopher == 5) {
			continue
		}
		at := i * 4
		_, l, s := rgbHLS(float32(base[at])/255, float32(base[at+1])/255, float32(base[at+2])/255)
		target, source := paintTargets[paint], paintBase
		if kind == 2 {
			target, source = gopherTargets[gopher], gopherBase
		}
		l *= target.l / source.l
		if l > 1 {
			l = 1
		}
		s *= target.s / source.s
		if s > 1 {
			s = 1
		}
		r, g, b := hlsRGB(target.h, l, s)
		out[at] = paletteByte(r)
		out[at+1] = paletteByte(g)
		out[at+2] = paletteByte(b)
	}
}

// alignedBytes is n bytes starting at a 16-byte boundary, as the DMA
// reads them.
func alignedBytes(n int) []byte {
	b := make([]byte, n+16)
	off := (16 - int(uintptr(unsafe.Pointer(&b[0]))%16)) % 16
	return b[off : off+n]
}

// sendPalettes puts the palettes built since the upload back in VRAM,
// for a race whose textures are already there.
func (r *renderer) sendPalettes() {
	r.karts[0].SendPalette()
	r.heroes[0].SendPalette()
}

// buildRacePalettes builds every kart's palettes for both sheets.
func (r *renderer) buildRacePalettes(race *gokart.Race) {
	for i := range race.Karts {
		k := &race.Karts[i]
		buildPalette(kartPalette, kartMask, k.Color, k.Gopher, r.kartCLUT[i])
		buildPalette(heroPalette, heroMask, k.Color, k.Gopher, r.heroCLUT[i])
	}
}

func paletteByte(v float32) byte {
	if v <= 0 {
		return 0
	}
	if v >= 1 {
		return 255
	}
	return byte(v*255 + 0.5)
}

func rgbHLS(r, g, b float32) (h, l, s float32) {
	max, min := r, r
	if g > max {
		max = g
	}
	if b > max {
		max = b
	}
	if g < min {
		min = g
	}
	if b < min {
		min = b
	}
	l = (max + min) / 2
	if max == min {
		return
	}
	d := max - min
	if l > 0.5 {
		s = d / (2 - max - min)
	} else {
		s = d / (max + min)
	}
	switch max {
	case r:
		h = (g - b) / d
		if g < b {
			h += 6
		}
	case g:
		h = (b-r)/d + 2
	default:
		h = (r-g)/d + 4
	}
	h /= 6
	return
}

func hlsRGB(h, l, s float32) (r, g, b float32) {
	if s == 0 {
		return l, l, l
	}
	q := l * (1 + s)
	if l > 0.5 {
		q = l + s - l*s
	}
	p := 2*l - q
	return hueRGB(p, q, h+1.0/3), hueRGB(p, q, h), hueRGB(p, q, h-1.0/3)
}

func hueRGB(p, q, t float32) float32 {
	if t < 0 {
		t++
	}
	if t > 1 {
		t--
	}
	if t < 1.0/6 {
		return p + (q-p)*6*t
	}
	if t < 0.5 {
		return q
	}
	if t < 2.0/3 {
		return p + (q-p)*(2.0/3-t)*6
	}
	return p
}
