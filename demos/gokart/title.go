package main

import (
	"fmt"
	"math"

	gokart "github.com/rgsilva/ps2go-demos/demos/gokart/sim"
	"github.com/rgsilva/ps2go/debug"
	"github.com/rgsilva/ps2go/gskit"
	"github.com/rgsilva/ps2go/libpad"
)

// The game's screens.
const (
	modeSplash = iota
	modeMenu
	modeLobby
	modeRace
	modeSetup // the choices before a local race
	modeScore // the results over the race still running
)

// Menu entries.
const (
	menuCampaign = iota
	menuSingle
	menuVersus
	menuLAN
	menuOnline
	menuEntries
)

// Setup lines.
const (
	setupCourse = iota
	setupBots
	setupClass
	setupLaps
	setupPlayers
	setupColor1
	setupColor2
	setupGopher1
	setupGopher2
	setupName1
	setupName2
	setupLines
)

// The setup screen's geometry: where a line's value starts past the
// labels, and, with two players, the second player's column and the
// value's offset inside a column.
const (
	setupValueX   = 185
	setupCol2X    = 330
	setupColValue = 106
)

const (
	fadeFrames   = 20  // frames of the black fade between screens
	attractAfter = 900 // idle frames on the splash before a demo race
	scoreAfter   = 150 // frames after the last player's finish before the results
	titleW       = 640 // the menu scene sheet, 1:1 on screen
	titleH       = 448
	coverW       = 1024 // the splash's cover, as large as the GS and the VRAM allow
	coverH       = 640
	logoW        = 1024
	logoH        = 384
	logoSmallW   = 256 // the menu's logo, shrunk by the tool
	logoSmallH   = 96
)

var menuNames = [...]string{"CAMPAIGN", "SINGLE RACE", "VERSUS", "LOCAL NETWORK", "ONLINE"}

// nameLabel titles a name line when there are two of them.
var nameLabel = [...]string{"NAME 1", "NAME 2"}

// The lines of the two kinds of setup screen, with and without the
// second player's: a slice of these allocates nothing on the way to the
// screen. The two-player lists run down one player's column, then the
// other's.
var (
	campaignSetup  = [...]int{setupBots, setupClass, setupLaps, setupPlayers, setupColor1, setupGopher1, setupName1}
	campaignSetup2 = [...]int{setupBots, setupClass, setupLaps, setupPlayers, setupColor1, setupGopher1, setupName1, setupColor2, setupGopher2, setupName2}
	raceSetup      = [...]int{setupCourse, setupBots, setupClass, setupLaps, setupColor1, setupGopher1, setupName1}
	raceSetup2     = [...]int{setupCourse, setupBots, setupClass, setupLaps, setupColor1, setupGopher1, setupName1, setupColor2, setupGopher2, setupName2}
)

// racePoints are the points for each finishing place.
var racePoints = [...]int{10, 8, 6, 5, 4, 3, 2, 1}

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

// setup is the screen of choices before a local race: for which menu
// entry, and which line the cursor is on.
type setup struct {
	kind    int
	cursor  int
	players int // for the campaign
}

// lines are the choices a setup screen offers: the second player's choices
// only with a second player.
func (s *setup) lines() []int {
	switch {
	case s.kind == menuCampaign && s.players > 1:
		return campaignSetup2[:]
	case s.kind == menuCampaign:
		return campaignSetup[:]
	case s.players > 1:
		return raceSetup2[:]
	}
	return raceSetup[:]
}

// A scoreRow is one kart's line of the results.
type scoreRow struct {
	kart  int
	place string
	name  string
	pts   string // this race's points
	total string // the campaign's, empty for a single race
	gold  bool   // a player's
}

// score is the results screen: the rows of the race, then of the
// campaign on its last one.
type score struct {
	rows   []scoreRow
	final  bool // the campaign's standings are on
	title  string
	winner string // the line under the trophy, built with the standings
}

// loadTitle puts a title screen's textures in VRAM in place of the race
// set (or the other screen's).
func (r *renderer) loadTitle(t *title, mode int) {
	gskit.VRAMRelease(r.gs, r.baseMark)
	r.theme = nil // the next race uploads its set again
	r.trophyIn = false
	set := []*gskit.GSTexture{t.cover, t.logo}
	if mode != modeSplash {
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

// stepTitle runs the splash, the menu and the setup screen for a frame.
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
			g.auto, g.attract = true, true
			g.campaign = false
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
		if (p.Cross && !g.held.Cross) || (p.Start && !g.held.Start) {
			switch t.cursor {
			case menuCampaign, menuSingle:
				g.setup = setup{kind: t.cursor, players: 1}
				g.fade(modeSetup)
			case menuVersus:
				if g.pad2Ready() {
					g.setup = setup{kind: t.cursor, players: 2}
					g.fade(modeSetup)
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
	case modeSetup:
		s := &g.setup
		if g.editor.on {
			g.stepEditor(p, ok)
			return
		}
		// The second pad edits its own name from wherever the cursor is.
		if s.players > 1 && g.ok2 && g.in2.Cross && !g.held2.Cross {
			g.editor.open(1, 1, g.names[1])
			return
		}
		if !ok {
			return
		}
		lines := s.lines()
		if p.Down && !g.held.Down {
			s.cursor = (s.cursor + 1) % len(lines)
		}
		if p.Up && !g.held.Up {
			s.cursor = (s.cursor + len(lines) - 1) % len(lines)
		}
		step := 0
		if p.Right && !g.held.Right {
			step = 1
		}
		if p.Left && !g.held.Left {
			step = -1
		}
		if step != 0 {
			switch lines[s.cursor] {
			case setupCourse:
				g.course = (g.course + step + len(gokart.Courses)) % len(gokart.Courses)
			case setupBots:
				g.skill = (g.skill + step + gokart.Skills) % gokart.Skills
			case setupClass:
				g.class = (g.class + step + gokart.Classes) % gokart.Classes
			case setupLaps:
				g.laps = stepLaps(g.laps, step)
			case setupPlayers:
				if g.pad2Ready() {
					s.players = 3 - s.players
					g.splitColors()
				}
			case setupColor1, setupColor2:
				g.stepColor(lines[s.cursor]-setupColor1, step)
			case setupGopher1, setupGopher2:
				who := lines[s.cursor] - setupGopher1
				g.p[who].gopher = (g.p[who].gopher + step + gokart.Colors) % gokart.Colors
			}
		}
		if p.Cross && !g.held.Cross && lines[s.cursor] >= setupName1 {
			who := lines[s.cursor] - setupName1
			g.editor.open(who, 0, g.names[who])
		} else if (p.Cross && !g.held.Cross) || (p.Start && !g.held.Start) {
			g.players = s.players
			if g.players > 1 && !g.pad2Ready() {
				g.players = 1
			}
			g.campaign = s.kind == menuCampaign
			if g.campaign {
				g.course, g.round = 0, 0
				g.totals = [8]int{}
			}
			g.auto, g.attract, g.online = false, false, false
			g.fade(modeRace)
		}
		if p.Triangle && !g.held.Triangle {
			g.fade(modeMenu)
		}
	}
}

// stepLaps moves a lap count by step, wrapping inside the range the
// game allows.
func stepLaps(laps, step int) int {
	n := gokart.MaxLaps - gokart.MinLaps + 1
	return (laps-gokart.MinLaps+step+n)%n + gokart.MinLaps
}

// stepColor moves a player's color choice along the roster, past the
// other player's when there is one.
func (g *game) stepColor(who, step int) {
	other := -1
	if g.setup.players > 1 {
		other = g.p[1-who].color
	}
	c := (g.p[who].color + step + gokart.Colors) % gokart.Colors
	if c == other {
		c = (c + step + gokart.Colors) % gokart.Colors
	}
	g.p[who].color = c
}

// splitColors moves the second player off the first's color.
func (g *game) splitColors() {
	if g.p[1].color == g.p[0].color {
		g.p[1].color = (g.p[1].color + 1) % gokart.Colors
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
	racing := func(m int) bool { return m == modeRace || m == modeScore }
	if racing(from) && !racing(mode) {
		g.perf.race(false, g.frame)
	}
	g.mode = mode
	switch mode {
	case modeSplash, modeMenu, modeLobby, modeSetup:
		g.setScreen(false)
		if racing(from) || from == modeSplash || mode == modeSplash {
			g.r.loadTitle(&g.title, mode)
		}
		if mode == modeLobby && from != modeRace {
			g.net.begin(g.frame)
		}
		debug.Serialf("screen %d\n", mode)
	case modeRace:
		split := g.players > 1
		g.setScreen(split)
		g.restart()
		g.r.buildRacePalettes(g.race)
		if from != modeScore {
			g.r.loadRace()
		} else {
			g.r.sendPalettes()
		}
		g.r.setTheme(themes[g.course])
		if g.players > 1 {
			g.p[1].r.shareTheme(g.r)
		}
		for i := 0; i < g.players; i++ {
			g.p[i].r.hero = g.r.heroes[g.p[i].hero]
		}
		if from != modeScore {
			g.perf.race(true, g.frame)
		}
	case modeScore:
		g.tally()
	}
}

// tally works out the race's results: the places, the points, the
// campaign's totals.
func (g *game) tally() {
	s := &g.score
	s.final = false
	s.title = "RESULTS: " + gokart.Courses[g.course].Name
	s.rows = s.rows[:0]
	n := len(g.race.Karts)
	for place := 1; place <= n; place++ {
		for i := 0; i < n; i++ {
			if g.race.Position(i) != place {
				continue
			}
			pts := racePoints[clamp(place-1, len(racePoints)-1)]
			g.totals[i] += pts
			row := scoreRow{kart: i, place: ordinals[place-1], name: g.kartName(i), pts: fmt.Sprintf("%d PTS", pts), gold: i >= bots}
			if g.campaign {
				row.total = fmt.Sprintf("TOTAL %d", g.totals[i])
			}
			s.rows = append(s.rows, row)
			debug.Serialf("score: %s %s %d\n", row.place, row.name, pts)
		}
	}
}

// standings turns the results into the campaign's final standings, by
// the totals.
func (g *game) standings() {
	s := &g.score
	s.final = true
	s.title = "CAMPAIGN STANDINGS"
	// By total, the higher first; a shell sort, as in the renderer.
	rows := s.rows
	for gap := len(rows) / 2; gap > 0; gap /= 2 {
		for i := gap; i < len(rows); i++ {
			v := rows[i]
			j := i
			for ; j >= gap && g.totals[rows[j-gap].kart] < g.totals[v.kart]; j -= gap {
				rows[j] = rows[j-gap]
			}
			rows[j] = v
		}
	}
	for i := range rows {
		rows[i].place = ordinals[i]
		rows[i].pts = ""
		debug.Serialf("campaign final: %s %s %d\n", rows[i].place, rows[i].name, g.totals[rows[i].kart])
	}
	s.winner = ""
	if len(rows) > 0 {
		s.winner = rows[0].name + " WINS"
	}
}

// kartName is a kart's name on the results, from the race's table.
func (g *game) kartName(i int) string {
	if i < 0 || i >= len(g.kartNames) {
		return ""
	}
	return g.kartNames[i]
}

// stepScore keeps the race going under the results and moves on when a
// player presses X: the next course of the campaign, its standings, or
// the menu.
func (g *game) stepScore(p libpad.ReadResult, ok bool) {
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
	g.stepLocal([2]gokart.Input{})
	g.effects()
	g.raceFrame++
	next := ok && ((p.Cross && !g.held.Cross) || (p.Start && !g.held.Start))
	next = next || (g.ok2 && g.players > 1 && g.in2.Cross && !g.held2.Cross)
	if !next || g.frame-t.shown < fadeFrames {
		return
	}
	switch {
	case !g.campaign:
		g.fade(modeMenu)
	case g.score.final:
		g.fade(modeMenu)
	case g.round+1 < len(gokart.Courses):
		g.round++
		g.course = g.round
		g.fade(modeRace)
	default:
		g.standings()
		t.shown = g.frame
		g.r.uploadTrophy()
	}
}

// drawScore draws the results over the race, across the whole screen.
func (g *game) drawScore() {
	r := g.r
	s := &g.score
	if g.split {
		r.gs.SetOffset(2048*16, 2048*16)
		gskit.SetScissor(r.gs, 0, 0, int(r.w)-1, r.gs.Height()-1)
	}
	h := float32(r.gs.Height())
	gskit.PrimSprite(r.gs, 0, 0, r.w, h, 5, gskit.GS_SETREG_RGBAQ(0, 0, 0, 0x58, 0))
	hudGold(r, 44, 20*r.sy, 2, s.title)
	const placeX, nameX, ptsX, totalX = 44, 110, 300, 420
	y := 60 * r.sy
	for _, row := range s.rows {
		print := hudText
		if row.gold {
			print = hudGold
		}
		print(r, placeX, y, 2, row.place)
		print(r, nameX, y, 2, row.name)
		print(r, ptsX, y, 2, row.pts)
		print(r, totalX, y, 2, row.total)
		y += 20 * r.sy
	}
	if s.final {
		// The trophy under the table, the winner's name under it.
		w := float32(150)
		th := w * r.sy
		x := r.w/2 - w/2
		ty := y + 6*r.sy
		white := gskit.GS_SETREG_RGBAQ(0x80, 0x80, 0x80, 0x80, 0)
		gskit.PrimSpriteTexture3D(r.gs, r.trophy, x, ty, 6, 0.5, 0.5, x+w, ty+th, 6, trophyCell-0.5, trophyCell-0.5, white)
		if s.winner != "" {
			hudGold(r, x+w/2-r.font.TextWidth(s.winner, 2)/2, ty+th+8*r.sy, 2, s.winner)
		}
	}
	if g.frame%60 < 40 {
		text := "PRESS X TO CONTINUE"
		hudText(r, r.w/2-r.font.TextWidth(text, 2)/2, h-30*r.sy, 2, text)
	}
	if g.title.fadeAt >= 0 {
		gskit.PrimSprite(r.gs, 0, 0, r.w, h, 6, gskit.GS_SETREG_RGBAQ(0, 0, 0, uint8(0x80*float32(g.frame-g.title.fadeAt)/fadeFrames), 0))
	}
}

// drawTitle draws the splash, the menu or the setup screen, and the
// fade over any.
func (g *game) drawTitle() {
	r := g.r
	t := &g.title
	white := gskit.GS_SETREG_RGBAQ(0x80, 0x80, 0x80, 0x80, 0)
	switch g.mode {
	case modeSplash:
		gskit.PrimSpriteTexture3D(r.gs, t.cover, 0, 0, 1, 0.5, 0.5, r.w, r.h, 1, coverW-0.5, coverH-0.5, white)
		lw := float32(420)
		lh := lw * logoH / logoW * r.sy
		x0, y0 := float32(math.Floor(float64(r.w/2-lw/2))), float32(math.Floor(float64(14*r.sy)))
		r.drawLogo(t.logo, x0, y0, lw, lh, g.frame)
		if g.frame%60 < 40 {
			text := "PRESS ANY BUTTON"
			hudText(r, r.w/2-r.font.TextWidth(text, 2)/2, r.h-40*r.sy, 2, text)
		}
	case modeMenu:
		g.drawScene()
		y := 110 * r.sy
		for i := 0; i < menuEntries; i++ {
			text := menuNames[i]
			open := true
			switch i {
			case menuVersus:
				if !g.pad2Ready() {
					text += "  (NO 2ND PAD)"
					open = false
				}
			case menuOnline:
				text += "  (SOON)"
				open = false
			case menuLAN:
				open = g.netOK
			}
			x := float32(44)
			if i == t.cursor {
				hudText(r, x-24, y, 2, ">")
			}
			if i == t.cursor && open {
				hudGold(r, x, y, 2, text)
			} else {
				hudText(r, x, y, 2, text)
			}
			y += 26 * r.sy
		}
	case modeSetup:
		g.drawScene()
		s := &g.setup
		hudGold(r, 44, 110*r.sy, 2, menuNames[s.kind])
		y := 150 * r.sy
		for i, line := range s.lines() {
			if s.players > 1 && line >= setupColor1 {
				continue // drawn in the players' columns below
			}
			if i == s.cursor {
				hudText(r, 20, y, 2, ">")
			}
			if line >= setupName1 {
				g.drawNameLine(line-setupName1, 44, setupValueX, y, i == s.cursor)
				y += 26 * r.sy
				continue
			}
			text := ""
			switch line {
			case setupCourse:
				text = "COURSE   < " + gokart.Courses[g.course].Name + " >"
			case setupBots:
				text = "BOTS     < " + gokart.SkillNames[g.skill] + " >"
			case setupClass:
				text = "CLASS    < " + gokart.ClassNames[g.class] + " >"
			case setupLaps:
				text = "LAPS     < " + countText[clamp(g.laps, len(countText)-1)] + " >"
			case setupPlayers:
				text = "PLAYERS  < " + countText[s.players] + " >"
			case setupColor1:
				text = "COLOR    < " + gokart.ColorNames[g.p[0].color] + " >"
			case setupGopher1:
				text = "GOPHER   < " + gokart.ColorNames[g.p[0].gopher] + " >"
			}
			if i == s.cursor {
				hudGold(r, 44, y, 2, text)
			} else {
				hudText(r, 44, y, 2, text)
			}
			y += 26 * r.sy
		}
		if s.players > 1 {
			y = g.drawSetupColumns(y)
		}
		if s.kind == menuCampaign {
			text := "COURSES  "
			for i, c := range gokart.Courses {
				if i > 0 {
					text += ", "
				}
				text += c.Name
			}
			hudText(r, 44, y, 2, text)
		}
		switch {
		case g.editor.on:
			drawNameHints(r, 44, r.h-44*r.sy)
		case s.lines()[s.cursor] >= setupName1:
			hudText(r, 44, r.h-44*r.sy, 2, "X NAME    START GO    TRIANGLE BACK")
		default:
			hudText(r, 44, r.h-44*r.sy, 2, "X START    TRIANGLE BACK")
		}
	}
	drawFade(g)
}

// drawSetupColumns draws the two players' choices side by
// side, a blank line under the shared ones, each column headed by whose
// it is. It returns the y past them.
func (g *game) drawSetupColumns(y float32) float32 {
	r := g.r
	s := &g.setup
	y += 26 * r.sy
	hudText(r, 44, y, 2, "PLAYER 1")
	hudText(r, setupCol2X, y, 2, "PLAYER 2")
	y += 8 * r.sy // a little air under the headings
	for i, line := range s.lines() {
		if line < setupColor1 {
			continue
		}
		who := 0
		x := float32(44)
		if line == setupColor2 || line == setupGopher2 || line == setupName2 {
			who, x = 1, setupCol2X
		}
		row := float32(1)
		if line == setupGopher1 || line == setupGopher2 {
			row = 2
		}
		if line >= setupName1 {
			row = 3
		}
		ly := y + row*26*r.sy
		cursor := i == s.cursor
		if cursor {
			hudText(r, x-24, ly, 2, ">")
		}
		if line >= setupName1 {
			g.drawNameLine(who, x, x+setupColValue, ly, cursor)
			continue
		}
		print := hudText
		if cursor {
			print = hudGold
		}
		if line == setupGopher1 || line == setupGopher2 {
			print(r, x, ly, 2, "GOPHER")
			print(r, x+setupColValue, ly, 2, "< "+gokart.ColorNames[g.p[who].gopher]+" >")
		} else {
			print(r, x, ly, 2, "COLOR")
			print(r, x+setupColValue, ly, 2, "< "+gokart.ColorNames[g.p[who].color]+" >")
		}
	}
	return y + 4*26*r.sy
}

// drawNameLine draws a player's name line from x: the label, then the
// name or the editor's slots in its place at valueX.
func (g *game) drawNameLine(who int, x, valueX, y float32, cursor bool) {
	r := g.r
	if cursor {
		hudGold(r, x, y, 2, "NAME")
	} else {
		hudText(r, x, y, 2, "NAME")
	}
	if e := &g.editor; e.on && e.who == who {
		e.draw(r, valueX, y, g.frame)
	} else if cursor {
		hudGold(r, valueX, y, 2, g.playerName(who))
	} else {
		hudText(r, valueX, y, 2, g.playerName(who))
	}
}

// drawScene draws the menu's background: the scene drifting slowly
// (drawn a little larger and panned), the logo in the corner.
func (g *game) drawScene() {
	r := g.r
	t := &g.title
	white := gskit.GS_SETREG_RGBAQ(0x80, 0x80, 0x80, 0x80, 0)
	pan := 12 * sinF(float32(g.frame)*0.004)
	gskit.PrimSpriteTexture3D(r.gs, t.scene, -16+pan, -8*r.sy, 1, 0.5, 0.5, r.w+16+pan, r.h+8*r.sy, 1, titleW-0.5, titleH-0.5, white)
	lw := float32(logoSmallW)
	lh := lw * logoSmallH / logoSmallW * r.sy
	gskit.PrimSpriteTexture3D(r.gs, t.logoSmall, 24, 12*r.sy, 2, 0.5, 0.5, 24+lw, 12*r.sy+lh, 2, logoSmallW-0.5, logoSmallH-0.5, white)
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
	if logoShadow {
		dark := gskit.GS_SETREG_RGBAQ(0, 0, 0, 0x50, 0)
		for i := 0; i < logoSlices; i++ {
			r.logoSlice(tex, x, y, h, sw, du, i, 4, 5*r.sy+logoWaveAt(r.sy, i, frame), dark)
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
		r.logoSlice(tex, x, y, h, sw, du, i, 0, logoWaveAt(r.sy, i, frame), gskit.GS_SETREG_RGBAQ(v, v, v, 0x80, 0))
	}
}

// logoWaveAt is the ripple's offset at slice i.
func logoWaveAt(sy float32, i, frame int) float32 {
	if !logoWave {
		return 0
	}
	return 2.5 * sy * sinTable[(frame*4+i)&255]
}

// logoSlice draws slice i of the logo: sw wide, h tall, from (x, y) and
// offset by (dx, dy), reading du texels of the sheet.
func (r *renderer) logoSlice(tex *gskit.GSTexture, x, y, h, sw, du float32, i int, dx, dy float32, c uint64) {
	u1, u2 := du*float32(i), du*float32(i+1)
	if i == 0 {
		u1 += 0.5
	}
	if i == logoSlices-1 {
		u2 -= 0.5
	}
	gskit.PrimSpriteTexture3D(r.gs, tex, x+sw*float32(i)+dx, y+dy, 2, u1, 0.5, x+sw*float32(i+1)+dx, y+h+dy, 2, u2, logoH-0.5, c)
}
