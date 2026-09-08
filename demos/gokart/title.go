package main

import (
	"math"

	"ps2go/lib/debug"
	"ps2go/lib/gskit"
	"ps2go/lib/libpad"
)

// The game's screens.
const (
	modeSplash = iota
	modeMenu
	modeRace
)

// Menu entries.
const (
	menuSingle = iota
	menuVersus
	menuOnline
	menuCourse
	menuEntries
)

const (
	fadeFrames   = 20  // frames of the black fade between screens
	attractAfter = 900 // idle frames on the splash before a demo race
	titleW       = 448 // the cover and menu scene sheets
	titleH       = 320
	logoW        = 384
	logoH        = 128
)

var menuNames = [...]string{"SINGLE PLAYER", "VERSUS", "ONLINE", "COURSE"}

// title is the splash and the menu: their textures (in the swappable VRAM
// area, like a course's), the cursor and the fade.
type title struct {
	cover, scene, logo *gskit.GSTexture
	cursor             int
	fadeAt             int // frame a fade to black started; -1 for none
	fadeTo             int // the mode after the fade
	idle               int // frames without a press on the splash
	shown              int // frame the screen was entered
}

// loadTitle puts a title screen's textures in VRAM in place of a course's
// (or the other screen's).
func (r *renderer) loadTitle(t *title, mode int) {
	gskit.VRAMRelease(r.gs, r.vramMark)
	r.theme = nil // the next setTheme uploads its course again
	picture := t.cover
	if mode == modeMenu {
		picture = t.scene
	}
	for _, tex := range []*gskit.GSTexture{picture, t.logo} {
		if err := tex.Reupload(r.gs); err != nil {
			panic(err)
		}
	}
}

// pressedAny reports whether any button went down this frame.
func pressedAny(p, held libpad.ReadResult) bool {
	return (p.Cross && !held.Cross) || (p.Circle && !held.Circle) || (p.Start && !held.Start) ||
		(p.Triangle && !held.Triangle) || (p.Square && !held.Square)
}

// stepTitle runs the splash and the menu for a frame.
func (g *game) stepTitle(p libpad.ReadResult, ok bool) {
	t := &g.title
	if t.fadeAt >= 0 {
		if g.frame-t.fadeAt >= fadeFrames {
			g.enter(t.fadeTo)
		}
		return
	}
	if g.frame-t.shown == fadeFrames {
		debug.Serialf("screen %d ready\n", g.mode)
	}
	switch g.mode {
	case modeSplash:
		t.idle++
		if ok && pressedAny(p, g.held) {
			g.fade(modeMenu)
		} else if t.idle > attractAfter {
			g.auto = true
			g.fade(modeRace)
		}
	case modeMenu:
		if !ok {
			return
		}
		if p.Down && !g.held.Down {
			t.cursor = (t.cursor + 1) % menuEntries
		}
		if p.Up && !g.held.Up {
			t.cursor = (t.cursor + menuEntries - 1) % menuEntries
		}
		if t.cursor == menuCourse {
			if p.Right && !g.held.Right {
				g.course = (g.course + 1) % len(courses)
			}
			if p.Left && !g.held.Left {
				g.course = (g.course + len(courses) - 1) % len(courses)
			}
		}
		if (p.Cross && !g.held.Cross) || (p.Start && !g.held.Start) {
			switch t.cursor {
			case menuSingle, menuCourse:
				g.auto = false
				g.fade(modeRace)
			}
		}
		if p.Triangle && !g.held.Triangle {
			g.fade(modeSplash)
		}
	}
}

// fade starts the fade to black toward mode.
func (g *game) fade(mode int) {
	g.title.fadeAt, g.title.fadeTo = g.frame, mode
}

// enter switches to mode, loading what it draws.
func (g *game) enter(mode int) {
	g.title.fadeAt = -1
	g.title.shown = g.frame
	g.title.idle = 0
	from := g.mode
	g.mode = mode
	switch mode {
	case modeSplash, modeMenu:
		if from != mode {
			g.r.loadTitle(&g.title, mode)
		}
		debug.Serialf("screen %d\n", mode)
	case modeRace:
		g.restart()
	}
}

// drawTitle draws the splash or the menu, and the fade over either.
func (g *game) drawTitle() {
	r := g.r
	t := &g.title
	white := gskit.GS_SETREG_RGBAQ(0x80, 0x80, 0x80, 0x80, 0)
	age := g.frame - t.shown
	switch g.mode {
	case modeSplash:
		gskit.PrimSpriteTexture3D(r.gs, t.cover, 0, 0, 1, 0.5, 0.5, r.w, r.h, 1, titleW-0.5, titleH-0.5, white)
		// One texel per pixel, bobbing in whole pixels: a fractional
		// position would make the outline shimmer.
		lw := float32(logoW)
		lh := lw * logoH / logoW * r.sy
		bob := float32(math.Round(2 * math.Sin(float64(g.frame)*0.05)))
		x0, y0 := float32(math.Floor(float64(r.w/2-lw/2))), float32(math.Floor(float64(10*r.sy)))+bob
		gskit.PrimSpriteTexture3D(r.gs, t.logo, x0, y0, 2, 0.5, 0.5, x0+lw, y0+lh, 2, logoW-0.5, logoH-0.5, white)
		if g.frame%60 < 40 {
			text := "PRESS ANY BUTTON"
			hudText(r, r.w/2-r.font.TextWidth(text, 2)/2, r.h-40*r.sy, 2, text)
		}
	case modeMenu:
		// The scene drifts slowly: drawn a little larger and panned.
		pan := 12 * float32(math.Sin(float64(g.frame)*0.004))
		gskit.PrimSpriteTexture3D(r.gs, t.scene, -16+pan, -8*r.sy, 1, 0.5, 0.5, r.w+16+pan, r.h+8*r.sy, 1, titleW-0.5, titleH-0.5, white)
		lw := float32(220)
		lh := lw * logoH / logoW * r.sy
		gskit.PrimSpriteTexture3D(r.gs, t.logo, 24, 12*r.sy, 2, 0.5, 0.5, 24+lw, 12*r.sy+lh, 2, logoW-0.5, logoH-0.5, white)
		y := 110 * r.sy
		for i := 0; i < menuEntries; i++ {
			text := menuNames[i]
			switch i {
			case menuVersus, menuOnline:
				text += "  (SOON)"
			case menuCourse:
				text = "COURSE  < " + courses[g.course].name + " >"
			}
			x := float32(44)
			if i == t.cursor {
				hudText(r, x-24, y, 2, ">")
				if i != menuVersus && i != menuOnline {
					hudGold(r, x, y, 2, text)
				} else {
					hudText(r, x, y, 2, text)
				}
			} else {
				hudText(r, x, y, 2, text)
			}
			y += 26 * r.sy
		}
	}
	// The fade: in for the first frames of a screen, out toward the next.
	alpha := float32(0)
	if age < fadeFrames {
		alpha = 1 - float32(age)/fadeFrames
	}
	if t.fadeAt >= 0 {
		alpha = float32(g.frame-t.fadeAt) / fadeFrames
	}
	if alpha > 0 {
		gskit.PrimSprite(r.gs, 0, 0, r.w, r.h, 6, gskit.GS_SETREG_RGBAQ(0, 0, 0, uint8(0x80*alpha), 0))
	}
}

// hudGold prints gold text with a drop shadow.
func hudGold(r *renderer, x, y, scale float32, text string) {
	shadow := gskit.GS_SETREG_RGBAQ(0, 0, 0, 0x80, 0)
	gold := gskit.GS_SETREG_RGBAQ(0xFF, 0xD0, 0x30, 0x80, 0)
	gskit.FontPrintXY(r.gs, r.font, x+scale, y+scale*r.sy, 4, scale, scale*r.sy, shadow, text)
	gskit.FontPrintXY(r.gs, r.font, x, y, 4, scale, scale*r.sy, gold, text)
}
