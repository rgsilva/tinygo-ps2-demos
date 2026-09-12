package main

import (
	"math"

	"ps2go/lib/debug"
	"ps2go/lib/gokart"
	"ps2go/lib/gskit"
	"ps2go/lib/libpad"
)

// The game's screens.
const (
	modeSplash = iota
	modeMenu
	modeLobby
	modeRace
)

// Menu entries.
const (
	menuSingle = iota
	menuVersus
	menuLAN
	menuOnline
	menuCourse
	menuBots
	menuEntries
)

const (
	fadeFrames   = 20  // frames of the black fade between screens
	attractAfter = 900 // idle frames on the splash before a demo race
	titleW       = 640 // the cover and menu scene sheets, 1:1 on screen
	titleH       = 448
	logoW        = 1024
	logoH        = 384
	logoSmallW   = 256 // the menu's logo, shrunk by the tool
	logoSmallH   = 96
)

var menuNames = [...]string{"SINGLE PLAYER", "VERSUS", "LOCAL NETWORK", "ONLINE", "COURSE", "BOTS"}

// title is the splash and the menu: their textures (in the swappable VRAM
// area, like a course's), the cursor and the fade.
type title struct {
	cover, scene, logo *gskit.GSTexture
	logoSmall          *gskit.GSTexture
	cursor             int
	fadeAt             int // frame a fade to black started; -1 for none
	fadeTo             int // the mode after the fade
	idle               int // frames without a press on the splash
	shown              int // frame the screen was entered
}

// loadTitle puts a title screen's textures in VRAM in place of the race
// set (or the other screen's).
func (r *renderer) loadTitle(t *title, mode int) {
	gskit.VRAMRelease(r.gs, r.baseMark)
	r.theme = nil // the next race uploads its set again
	set := []*gskit.GSTexture{t.cover, t.logo}
	if mode == modeMenu || mode == modeLobby {
		set = []*gskit.GSTexture{t.scene, t.logoSmall}
	}
	for _, tex := range set {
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
			g.players = 1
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
				g.course = (g.course + 1) % len(gokart.Courses)
			}
			if p.Left && !g.held.Left {
				g.course = (g.course + len(gokart.Courses) - 1) % len(gokart.Courses)
			}
		}
		if t.cursor == menuBots {
			if p.Right && !g.held.Right {
				g.skill = (g.skill + 1) % gokart.Skills
			}
			if p.Left && !g.held.Left {
				g.skill = (g.skill + gokart.Skills - 1) % gokart.Skills
			}
		}
		if (p.Cross && !g.held.Cross) || (p.Start && !g.held.Start) {
			switch t.cursor {
			case menuSingle, menuCourse, menuBots:
				g.players = 1
				g.auto = false
				g.online = false
				g.fade(modeRace)
			case menuVersus:
				if g.pad2Ready() {
					g.players = 2
					g.auto = false
					g.online = false
					g.fade(modeRace)
				}
			case menuLAN:
				if g.netOK {
					g.players = 1
					g.fade(modeLobby)
				}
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
	if from == modeRace && mode != modeRace {
		g.perf.race(false, g.frame)
	}
	g.mode = mode
	switch mode {
	case modeSplash, modeMenu, modeLobby:
		g.setScreen(false)
		if from != mode && !(from == modeMenu && mode == modeLobby) && !(from == modeLobby && mode == modeMenu) {
			g.r.loadTitle(&g.title, mode)
		}
		if mode == modeLobby && from != modeRace {
			g.net.begin(g.frame)
		}
		debug.Serialf("screen %d\n", mode)
	case modeRace:
		split := g.players > 1
		g.setScreen(split)
		// The players' sheets in the colors the race gives them.
		g.p[0].color = g.heroColor
		if g.online {
			g.p[0].color = g.net.start.Colors[g.net.start.Karts[0]]
		}
		g.p[1].color = (g.p[0].color + 1) % numColors
		if split {
			for i := range g.r.hero16 {
				g.r.hero16[i].SetData(heroSheets16[g.p[i].color])
				g.p[i].r.hero = g.r.hero16[i]
			}
		} else {
			g.r.heroTex.SetData(heroSheets[g.p[0].color])
			g.p[0].r.hero = g.r.heroTex
		}
		g.r.loadRace(split)
		g.restart()
		g.perf.race(true, g.frame)
	}
}

// drawTitle draws the splash or the menu, and the fade over either.
func (g *game) drawTitle() {
	r := g.r
	t := &g.title
	white := gskit.GS_SETREG_RGBAQ(0x80, 0x80, 0x80, 0x80, 0)
	switch g.mode {
	case modeSplash:
		gskit.PrimSpriteTexture3D(r.gs, t.cover, 0, 0, 1, 0.5, 0.5, r.w, r.h, 1, titleW-0.5, titleH-0.5, white)
		lw := float32(420)
		lh := lw * logoH / logoW * r.sy
		x0, y0 := float32(math.Floor(float64(r.w/2-lw/2))), float32(math.Floor(float64(14*r.sy)))
		r.drawLogo(t.logo, x0, y0, lw, lh, g.frame)
		if g.frame%60 < 40 {
			text := "PRESS ANY BUTTON"
			hudText(r, r.w/2-r.font.TextWidth(text, 2)/2, r.h-40*r.sy, 2, text)
		}
	case modeMenu:
		// The scene drifts slowly: drawn a little larger and panned.
		pan := 12 * float32(math.Sin(float64(g.frame)*0.004))
		gskit.PrimSpriteTexture3D(r.gs, t.scene, -16+pan, -8*r.sy, 1, 0.5, 0.5, r.w+16+pan, r.h+8*r.sy, 1, titleW-0.5, titleH-0.5, white)
		lw := float32(logoSmallW)
		lh := lw * logoSmallH / logoSmallW * r.sy
		gskit.PrimSpriteTexture3D(r.gs, t.logoSmall, 24, 12*r.sy, 2, 0.5, 0.5, 24+lw, 12*r.sy+lh, 2, logoSmallW-0.5, logoSmallH-0.5, white)
		y := 110 * r.sy
		for i := 0; i < menuEntries; i++ {
			text := menuNames[i]
			switch i {
			case menuVersus:
				if !g.pad2Ready() {
					text += "  (NO 2ND PAD)"
				}
			case menuOnline:
				text += "  (SOON)"
			case menuCourse:
				text = "COURSE  < " + gokart.Courses[g.course].Name + " >"
			case menuBots:
				text = "BOTS  < " + gokart.SkillNames[g.skill] + " >"
			}
			x := float32(44)
			if i == t.cursor {
				hudText(r, x-24, y, 2, ">")
				if i != menuOnline && (i != menuLAN || g.netOK) && (i != menuVersus || g.pad2Ready()) {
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
	drawFade(g)
}

// hudGold prints gold text with a drop shadow.
func hudGold(r *renderer, x, y, scale float32, text string) {
	shadow := gskit.GS_SETREG_RGBAQ(0, 0, 0, 0x80, 0)
	gold := gskit.GS_SETREG_RGBAQ(0xFF, 0xD0, 0x30, 0x80, 0)
	gskit.FontPrintXY(r.gs, r.font, x+scale, y+scale*r.sy, 4, scale, scale*r.sy, shadow, text)
	gskit.FontPrintXY(r.gs, r.font, x, y, 4, scale, scale*r.sy, gold, text)
}

// sinTable is a cycle of sine in 256 steps: float64 math is software on
// the EE, too slow for hundreds of slices a frame.
var sinTable = func() (t [256]float32) {
	for i := range t {
		t[i] = float32(math.Sin(float64(i) * 2 * math.Pi / 256))
	}
	return
}()

// Logo effects, each on its own switch.
const (
	logoShine  = true // a bright band sweeping across every few seconds
	logoWave   = true // a ripple running through the letters
	logoShadow = true // a dark copy behind and below, waving along
	logoSlices = 420  // one pixel each: the wave and the shine are smooth
)

// drawLogo draws the logo at (x, y) with the effects, in vertical slices.
func (r *renderer) drawLogo(tex *gskit.GSTexture, x, y, w, h float32, frame int) {
	sw := w / logoSlices
	du := float32(logoW) / logoSlices
	shine := float32(-1)
	if logoShine {
		if t := frame % 240; t < 60 {
			shine = x + w*float32(t)/60
		}
	}
	wave := func(i int) float32 {
		if !logoWave {
			return 0
		}
		return 2.5 * r.sy * sinTable[(frame*4+i)&255]
	}
	slice := func(i int, dx, dy float32, c uint64) {
		u1, u2 := du*float32(i), du*float32(i+1)
		if i == 0 {
			u1 += 0.5
		}
		if i == logoSlices-1 {
			u2 -= 0.5
		}
		gskit.PrimSpriteTexture3D(r.gs, tex, x+sw*float32(i)+dx, y+dy, 2, u1, 0.5, x+sw*float32(i+1)+dx, y+h+dy, 2, u2, logoH-0.5, c)
	}
	if logoShadow {
		dark := gskit.GS_SETREG_RGBAQ(0, 0, 0, 0x50, 0)
		for i := 0; i < logoSlices; i++ {
			slice(i, 4, 5*r.sy+wave(i), dark)
		}
	}
	for i := 0; i < logoSlices; i++ {
		v := uint8(0x80)
		if shine >= 0 {
			d := (x + sw*(float32(i)+0.5) - shine) / 40
			if d < 0 {
				d = -d
			}
			if d < 1 {
				v += uint8(0x60 * (1 - d))
			}
		}
		slice(i, 0, wave(i), gskit.GS_SETREG_RGBAQ(v, v, v, 0x80, 0))
	}
}
