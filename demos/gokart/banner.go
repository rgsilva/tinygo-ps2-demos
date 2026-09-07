package main

import (
	"ps2go/lib/debug"
	"ps2go/lib/gskit"
)

// A banner is a big message that slides in from the left, holds in the
// middle with a shine sweeping across it, and slides out to the right.
type banner struct {
	text  string
	start int // frame it was shown at; -1 when idle
	hold  int // frames in the middle; -1 to stay
	color [3]uint8
}

const (
	bannerSlide = 12 // frames sliding in, and out
	bannerScale = 6  // pixels per font pixel
)

var (
	colBannerGold  = [3]uint8{0xff, 0xb0, 0x00}
	colBannerWhite = [3]uint8{0xff, 0xff, 0xff}
	colBannerGreen = [3]uint8{0x20, 0xf0, 0x20}
	colBannerRed   = [3]uint8{0xff, 0x20, 0x20}
)

func (b *banner) show(text string, hold int, color [3]uint8, frame int) {
	b.text, b.hold, b.color, b.start = text, hold, color, frame
	debug.Serialf("banner %s\n", text)
}

// position returns the x of the banner's center for its age, and whether
// it is still visible.
func (b *banner) position(age int, w, tw float32) (float32, bool) {
	switch {
	case age < 0:
		return 0, false
	case age < bannerSlide:
		p := float32(age) / bannerSlide
		p = 1 - (1-p)*(1-p) // ease out
		return -tw/2 + (w/2+tw/2)*p, true
	case b.hold < 0 || age < bannerSlide+b.hold:
		return w / 2, true
	case age < 2*bannerSlide+b.hold:
		p := float32(age-bannerSlide-b.hold) / bannerSlide
		p = p * p // ease in
		return w/2 + (w/2+tw/2)*p, true
	}
	return 0, false
}

// drop returns the top y of something of height h that drops in from
// above the screen, holds, and retracts, on the banner's timing.
func (b *banner) drop(age int, h float32) (float32, bool) {
	const top = 12
	switch {
	case age < 0:
		return 0, false
	case age < bannerSlide:
		p := float32(age) / bannerSlide
		p = 1 - (1-p)*(1-p)
		return -h + (top+h)*p, true
	case b.hold < 0 || age < bannerSlide+b.hold:
		return top, true
	case age < 2*bannerSlide+b.hold:
		p := float32(age-bannerSlide-b.hold) / bannerSlide
		p = p * p
		return top - (top+h)*p, true
	}
	return 0, false
}

// draw prints the banner for frame, letter by letter so the shine can
// brighten the letters it passes over.
func (b *banner) draw(r *renderer, frame int) {
	if b.start < 0 {
		return
	}
	age := frame - b.start
	sx, sy := float32(bannerScale), float32(bannerScale)*r.sy
	tw := r.font.TextWidth(b.text, sx)
	cx, ok := b.position(age, r.w, tw)
	if !ok {
		b.start = -1
		return
	}
	th := float32(r.font.CharHeight()) * sy
	x := cx - tw/2
	y := r.h*0.44 - th/2
	shadow := gskit.GS_SETREG_RGBAQ(0, 0, 0, 0x80, 0)
	gskit.FontPrintXY(r.gs, r.font, x+4, y+4*r.sy, 5, sx, sy, shadow, b.text)

	// The shine crosses the text once while it holds in the middle.
	shine := float32(-1)
	if age >= bannerSlide && (b.hold < 0 || age < bannerSlide+b.hold) {
		shine = x + tw*float32(age-bannerSlide)/40
	}
	for i := 0; i < len(b.text); i++ {
		c := b.text[i : i+1]
		cw := r.font.TextWidth(c, sx)
		col := b.color
		if shine >= 0 {
			d := (x + cw/2 - shine) / 40
			if d < 0 {
				d = -d
			}
			if d < 1 {
				f := 1 - d
				for j := range col {
					col[j] = uint8(float32(col[j]) + float32(0xff-int(col[j]))*f)
				}
			}
		}
		gskit.FontPrintXY(r.gs, r.font, x, y, 5, sx, sy, gskit.GS_SETREG_RGBAQ(col[0], col[1], col[2], 0x80, 0), c)
		x += cw
	}
}
