// GoKart: a kart racer on a pseudo-3D road.
package main

import (
	"fmt"
	"math/rand/v2"

	gokart "github.com/rgsilva/ps2go-demos/demos/gokart/sim"
	"github.com/rgsilva/ps2go-demos/demos/gokart/sim/proto"
	"github.com/rgsilva/ps2go/debug"
	"github.com/rgsilva/ps2go/dmakit"
	"github.com/rgsilva/ps2go/fonts"
	"github.com/rgsilva/ps2go/gskit"
	"github.com/rgsilva/ps2go/iop"
	"github.com/rgsilva/ps2go/libpad"
	"github.com/rgsilva/ps2go/ps2net"
	"github.com/rgsilva/ps2go/sifrpc"
)

const (
	countdown = gokart.Countdown
	bots      = 4
	viewH     = 224 // lines of a view: the screen, or half of it
)

// The screen modes: one view, 224 lines progressive in 24-bit color; two
// views stacked, 448 lines interlaced in 16-bit color, dithered, so that
// the two frame buffers take what the one took.
func initScreen(gs gskit.GSGlobal, split bool) {
	if split {
		gs.SetInterlace(gskit.GS_INTERLACED)
		gs.SetField(gskit.GS_FIELD)
		gs.SetHeight(2 * viewH)
		gs.SetPSM(gskit.GS_PSM_CT16)
	} else {
		gs.SetInterlace(gskit.GS_NONINTERLACED)
		gs.SetField(gskit.GS_FRAME)
		gs.SetHeight(viewH)
		gs.SetPSM(gskit.GS_PSM_CT24)
	}
	gs.SetPSMZ(gskit.GS_PSMZ_16S)
	gs.SetDoubleBuffering(true)
	gs.SetZBuffering(false)
	gs.SetDithering(true, [16]int8{-4, 2, -3, 3, 0, -2, 1, -1, -3, 3, -4, 2, 1, -1, 0, -2})
	gskit.InitScreen(gs)
	gs.SetPrimAlphaEnable(true)
	gskit.SetPrimAlpha(gs, gskit.GS_BLEND_SOURCE_ALPHA, false)
}

func main() {
	debug.Init()
	debug.Printf("GoKart loading")
	// The network modules go first (Load resets the IOP); the addresses
	// come when a network mode asks for them.
	netOK := true
	dot := func() { debug.Printf(".") }
	if err := ps2net.LoadWith(dot); err != nil {
		debug.Serialf("network: %v\n", err)
		netOK = false
		must(sifrpc.ResetAndPatchIOP())
	}
	dot()
	debug.Serialf("network modules %v\n", netOK)
	_, err := sifrpc.LoadModuleBuffer(iop.Freesio2)
	must(err)
	_, err = sifrpc.LoadModuleBuffer(iop.Freepad)
	must(err)
	must(libpad.Init())
	pad, err := libpad.PortOpen(libpad.PORT_0, libpad.SLOT_0)
	must(err)
	// The second pad may come later, or never.
	pad2, err := libpad.Open(libpad.PORT_1, libpad.SLOT_0)
	if err != nil {
		debug.Serialf("pad 2: %v\n", err)
	}
	dot()

	dmakit.Init(dmakit.D_CTRL_RELE_OFF, dmakit.D_CTRL_MFD_OFF, dmakit.D_CTRL_STS_UNSPEC,
		dmakit.D_CTRL_STD_OFF, dmakit.D_CTRL_RCYC_8, 1<<dmakit.DMA_CHANNEL_GIF)
	dmakit.ChannelInit(dmakit.DMA_CHANNEL_GIF)

	debug.Printf(".\n")
	gs := gskit.InitGlobal()
	initScreen(gs, false)

	r := newRenderer(gs)
	// The base set stays in VRAM: the effect discs and the font. The race
	// set (karts, items, ...) is uploaded when a race starts, the title
	// screens use its space meanwhile (see loadRace and loadTitle).
	r.font = gskit.InitFontFromMemory(fonts.Pixel)
	r.font.SetFilter(gskit.GS_FILTER_NEAREST)
	r.loadBase()
	load := func(w, h, psm int, data []byte) *gskit.GSTexture {
		t := gskit.NewTexture(w, h, psm, gskit.GS_FILTER_LINEAR)
		t.SetData(data)
		r.raceSet = append(r.raceSet, t)
		return t
	}
	ct16 := gskit.GS_PSM_CT16
	for i := range r.kartCLUT {
		r.kartCLUT[i], r.heroCLUT[i] = alignedBytes(1024), alignedBytes(1024)
	}
	kartBase := gskit.NewTexture(kartFrames*kartCell, kartCell, gskit.GS_PSM_T8, gskit.GS_FILTER_LINEAR)
	kartBase.SetData(texKart)
	kartBase.SetPalette(r.kartCLUT[0])
	r.karts[0] = kartBase
	for i := 1; i < gokart.Colors; i++ {
		r.karts[i] = kartBase.Variant(r.kartCLUT[i])
	}
	heroBase := gskit.NewTexture(kartFrames*heroCell, heroCell, gskit.GS_PSM_T8, gskit.GS_FILTER_LINEAR)
	heroBase.SetData(texHero)
	heroBase.SetPalette(r.heroCLUT[0])
	r.heroes[0] = heroBase
	for i := 1; i < gokart.Colors; i++ {
		r.heroes[i] = heroBase.Variant(r.heroCLUT[i])
	}
	r.raceSet = append(r.raceSet, kartBase, heroBase)
	r.dirtTex = load(dirtSize, dirtSize, ct16, texDirt)
	r.finish = load(finishW, finishH, ct16, texFinish)
	// The courses' own textures go after the shared ones and are swapped
	// on a course change (see setTheme).
	themeForest.backdrop = gskit.NewTexture(backdropW, backdropH, ct16, gskit.GS_FILTER_LINEAR)
	themeDesert.backdrop = gskit.NewTexture(backdropW, backdropH, ct16, gskit.GS_FILTER_LINEAR)
	themeForest.scenery = gskit.NewTexture(6*sceneryCell, sceneryCell, ct16, gskit.GS_FILTER_LINEAR)
	themeDesert.scenery = gskit.NewTexture(6*sceneryCell, sceneryCell, ct16, gskit.GS_FILTER_LINEAR)
	themeCity.backdrop = gskit.NewTexture(backdropW, backdropH, ct16, gskit.GS_FILTER_LINEAR)
	// Wider than the others: the block takes two cells and the street
	// lamp comes after it.
	themeCity.scenery = gskit.NewTexture(8*sceneryCell, sceneryCell, ct16, gskit.GS_FILTER_LINEAR)
	r.lamps = load(lampFrames*lampW, lampH, ct16, texLamps)
	r.banners = load(bannerCols*bannerW, bannerRows*bannerH, ct16, texBanners)
	r.items = load(itemCells*itemCell, itemCell, gskit.GS_PSM_CT32, texItems)
	r.road = load(roadCells*roadCell, roadCell, ct16, texRoadItems)
	r.explosion = load(explCells*explCell, explCell, ct16, texExplosion)
	r.ink = load(inkSize, inkSize, ct16, texInk)
	r.bullet = load(bulletCell, bulletCell, gskit.GS_PSM_CT32, texBullet)
	// Not in the race set: the standings screen uploads it (see enter).
	r.trophy = gskit.NewTexture(trophyCell, trophyCell, ct16, gskit.GS_FILTER_LINEAR)
	r.trophy.SetData(texTrophy)
	themeForest.backdrop.SetData(texBackdrop)
	themeForest.scenery.SetData(texScenery)
	themeDesert.backdrop.SetData(texBackdropDesert)
	themeDesert.scenery.SetData(texSceneryDesert)
	themeCity.backdrop.SetData(texBackdropCity)
	themeCity.scenery.SetData(texSceneryCity)

	g := &game{r: r, pad: pad, pad2: pad2, players: 1, netOK: netOK, net: newNetClient(),
		skill: gokart.SkillNormal, class: gokart.ClassNormal, laps: gokart.Laps}
	g.p[0].r = r
	g.p[1].r = r.forView()
	// The players' colors, theirs to change on the setup screen.
	g.p[0].color, g.p[1].color = 0, 1
	g.p[0].gopher, g.p[1].gopher = 5, 5
	g.lampsPos.start = -1
	for i := range g.p {
		g.p[i].msg.start = -1
	}
	g.title = title{fadeAt: -1}
	g.title.cover = gskit.NewTexture(coverW, coverH, ct16, gskit.GS_FILTER_LINEAR)
	g.title.scene = gskit.NewTexture(titleW, titleH, gskit.GS_PSM_CT32, gskit.GS_FILTER_LINEAR)
	g.title.logo = gskit.NewTexture(logoW, logoH, gskit.GS_PSM_CT32, gskit.GS_FILTER_LINEAR)
	g.title.cover.SetData(texCover)
	g.title.scene.SetData(texMenu)
	g.title.logo.SetData(texLogo)
	g.title.logoSmall = gskit.NewTexture(logoSmallW, logoSmallH, gskit.GS_PSM_CT32, gskit.GS_FILTER_LINEAR)
	g.title.logoSmall.SetData(texLogoSmall)
	r.loadTitle(&g.title, modeSplash)
	g.mode = modeSplash
	debug.Printf("Game start\n")
	for {
		p, ok := g.pad.Read()
		g.in2, g.ok2 = libpad.ReadResult{}, false
		if g.pad2Ready() {
			g.in2, g.ok2 = g.pad2.Read()
		}
		switch g.mode {
		case modeRace:
			g.step(p, ok)
		case modeScore:
			g.stepScore(p, ok)
		case modeLobby:
			g.stepLobby(p, ok)
		default:
			g.stepTitle(p, ok)
		}
		if ok {
			g.held = p
		}
		if g.ok2 {
			g.held2 = g.in2
		}
		g.perf.endWork()
		gskit.SyncFlip(gs)
		g.perf.frame(g.online, g.net.predict)
		gskit.SetActive(gs)
		gskit.Clear(gs, 0, 0, 0, 0x80, 0)
		switch g.mode {
		case modeRace:
			g.draw()
		case modeScore:
			g.draw()
			g.drawScore()
		case modeLobby:
			g.drawLobby()
		default:
			g.drawTitle()
		}
		gskit.QueueExec(gs)
		g.frame++
		if g.mode == modeRace && g.raceFrame/50 != g.lastMark {
			g.lastMark = g.raceFrame / 50
			k := &g.race.Karts[g.p[0].hero]
			debug.Serialf("race %d: %v seg %d y %.0f\n", g.raceFrame, g.perf.work, g.track.Index(k.Pos), g.track.Height(k.Pos))
		}
	}
}

// player is one of the console's drivers: the kart, the view it is drawn
// in, and what its HUD is telling.
type player struct {
	hero     int // the kart
	color    int // its kart's, chosen on the setup screen or the lobby
	gopher   int // its driver's, chosen on the setup screen or the lobby
	r        *renderer
	msg      banner
	finished int // raceFrame the kart finished at
	heldItem int // the item last frame
	heldUses int
	coinAt   int // frame of the last coin
	lastLap  int
}

// game is one race and its presentation. The autopilot drives until a
// driving button is pressed (attract mode); Select hands the kart back to
// it, Start restarts a finished race.
type game struct {
	r         *renderer
	pad       *libpad.Pad
	pad2      *libpad.Pad // the second port, with or without a pad
	mode      int
	title     title
	races     int // races started, seeding each
	track     *gokart.Track
	race      *gokart.Race
	course    int
	skill     int // how hard the bots are
	class     int // the engine class
	laps      int // the laps of a local race
	setup     setup
	campaign  bool   // the courses in order, with the points added up
	round     int    // the campaign's course
	totals    [8]int // the campaign's points by kart
	score     score
	players   int // drivers on this console: 1, or 2 on a split screen
	p         [2]player
	names     [2]string // this console's players' names; empty for the default
	kartNames []string  // every kart's name for the race, built by setNames
	editor    editor    // the name entry, open on one screen at a time
	split     bool      // the screen is in its two-view mode
	inputs    []gokart.Input
	bots      [bots]gokart.Bot
	rng       *rand.Rand

	frame     int // since boot, drives the serial markers
	raceFrame int // since the race started, drives the countdown
	autoSince int // raceFrame the autopilot last took over at
	perf      perf
	auto      bool // the autopilot drives the first player's kart
	attract   bool // the demo race from the splash: it restarts on its own
	online    bool // the race runs on the server
	netOK     bool // the network modules loaded
	net       *netClient
	pred      gokart.Kart // the player's kart as predicted
	held      libpad.ReadResult
	in2       libpad.ReadResult // the second pad this frame
	ok2       bool
	held2     libpad.ReadResult
	lastMark  int  // the last race marker printed, in fifties of frames
	netTick   int  // the console's own count of the server's ticks
	green     bool // the start lights have gone green
	was       [proto.MaxKarts]float32

	lampsPos banner // the lamps slide like a banner
}

// botKarts is how many of the race's karts are bots, the first ones: on
// this console's own race the constant, on the server's what it said.
func (g *game) botKarts() int {
	if g.online {
		return g.net.start.Bots
	}
	return bots
}

// playerName is player i's chosen name, or the default it races under.
func (g *game) playerName(i int) string {
	if g.names[i] != "" {
		return g.names[i]
	}
	return playerText[clamp(i, len(playerText)-1)]
}

// pad2Ready reports whether a second pad is plugged in and answering.
func (g *game) pad2Ready() bool { return g.pad2 != nil && g.pad2.Stable() }

// setScreen puts the screen in the mode a screen needs (see initScreen)
// and the base set back in VRAM; the caller reloads what it draws.
func (g *game) setScreen(split bool) {
	if g.split == split {
		return
	}
	g.split = split
	initScreen(g.r.gs, split)
	g.r.loadBase()
	for i := range g.p {
		g.p[i].r.split(split)
	}
	debug.Serialf("video %d lines\n", g.r.gs.Height())
}

func (g *game) restart() {
	seed := uint64(0)
	if g.online {
		st := &g.net.start
		seed = st.Seed
		g.course = st.Course
		g.track = gokart.Courses[g.course].Build()
		g.race = gokart.NewRace(g.track, len(st.Colors), st.Laps, st.Seed)
		for i := range g.race.Karts {
			g.race.Karts[i].Color = st.Colors[i]
			g.race.Karts[i].Gopher = st.Gophers[i]
		}
		g.race.SetClass(st.Class)
		g.p[0].hero = st.Karts[0]
		g.pred = g.race.Karts[g.p[0].hero]
		g.netTick = 0
	} else {
		seed = uint64(g.course)*7 + uint64(g.races)
		g.track = gokart.Courses[g.course].Build()
		g.race = gokart.NewRace(g.track, bots+g.players, g.laps, seed)
		// The players behind the bots, which take the colors the players
		// do not.
		for i := 0; i < g.players; i++ {
			g.p[i].hero = bots + i
		}
		g.race.SetClass(g.class)
		colors := g.localColors()
		gophers := [2]int{g.p[0].gopher, g.p[1].gopher}
		for i, gopher := range gokart.AssignGophers(colors, gophers[:g.players], bots, seed) {
			g.race.Karts[i].Color = colors[i]
			g.race.Karts[i].Gopher = gopher
		}
	}
	g.setNames(seed)
	g.r.setMap(g.track)
	g.races++
	g.autoSince = 0
	if g.campaign {
		debug.Serialf("campaign round %d\n", g.round+1)
	}
	g.inputs = make([]gokart.Input, len(g.race.Karts))
	g.rng = rand.New(rand.NewPCG(uint64(g.races), 3))
	for i := range g.bots {
		g.bots[i] = gokart.NewBot(g.rng, i, bots, g.skill)
	}
	g.raceFrame = 0
	g.green = false
	g.lastMark = -1
	g.lampsPos = banner{start: 0, hold: countdown + 45 - bannerSlide}
	for i := range g.p {
		p := &g.p[i]
		p.finished, p.coinAt, p.lastLap = 0, -1, 0
		p.heldItem, p.heldUses = gokart.ItemNone, 0
		p.msg.start = -1
		if i < g.players {
			p.msg.show(gokart.Courses[g.course].Name, 70, colBannerGold, g.frame)
		}
	}
	debug.Serialf("course %s bots %s class %s\n", gokart.Courses[g.course].Name, gokart.SkillNames[g.skill], gokart.ClassNames[g.race.Class])
	if g.players > 1 {
		debug.Serialf("players %d\n", g.players)
	}
}

// localColors is the grid's colors for a race on this console: the
// players' choices, the bots' from them (see gokart.AssignColors). It
// gives the same answer every round of a campaign.
func (g *game) localColors() []int {
	players := [2]int{g.p[0].color, g.p[1].color}
	return gokart.AssignColors(players[:g.players], bots)
}

// setNames builds the karts' names for the race, once: the bots' from
// the race's seed, the players' their own, or the list the server sent.
// A bot's carries the robot glyph, so that a name is drawn as it stands.
func (g *game) setNames(seed uint64) {
	n := len(g.race.Karts)
	g.kartNames = make([]string, n)
	if g.online {
		st := &g.net.start
		for i := 0; i < n && i < len(st.Names); i++ {
			if i < st.Bots {
				g.kartNames[i] = "\x03 " + st.Names[i]
			} else {
				g.kartNames[i] = st.Names[i]
			}
		}
		return
	}
	for i, name := range gokart.PickBotNames(seed, bots) {
		g.kartNames[i] = "\x03 " + name
	}
	for i := 0; i < g.players; i++ {
		g.kartNames[g.p[i].hero] = g.playerName(i)
	}
}

// nextCourse restarts on another course.
func (g *game) nextCourse(step int) {
	g.course = (g.course + step + len(gokart.Courses)) % len(gokart.Courses)
	g.restart()
}

// The race's own frame markers replace the boot frame in the checks.

func (g *game) step(p libpad.ReadResult, ok bool) {
	var in [2]gokart.Input
	ok2 := g.ok2 && g.players > 1
	if g.title.fadeAt >= 0 {
		// Fading out to the menu: the race runs on underneath.
		if g.frame-g.title.fadeAt >= fadeFrames {
			g.enter(g.title.fadeTo)
			return
		}
		ok, ok2 = false, false
	}
	hero := g.p[0].hero
	if ok && g.online {
		in[0] = gokart.Input{Accel: p.Cross, Brake: p.Square, Left: p.Left, Right: p.Right, Use: p.Circle && !g.held.Circle}
		if p.Select && !g.held.Select {
			g.net.predict = !g.net.predict
			debug.Serialf("net predict %v\n", g.net.predict)
		}
		if p.Start && !g.held.Start && g.race.Finished(hero) {
			g.net.close()
			g.fade(modeMenu)
		}
		if p.Triangle && !g.held.Triangle {
			g.net.close()
			g.fade(modeMenu)
		}
	} else if ok {
		in[0] = gokart.Input{Accel: p.Cross, Brake: p.Square, Left: p.Left, Right: p.Right, Use: p.Circle && !g.held.Circle}
		if g.auto && (in[0].Accel || in[0].Brake || in[0].Left || in[0].Right) {
			g.auto = false
			debug.Serialf("player driving\n")
		}
		if p.Select && !g.held.Select && !g.auto && g.players == 1 {
			g.auto = true
			g.autoSince = g.raceFrame
			debug.Serialf("autopilot\n")
		}
		if p.Start && !g.held.Start && g.attract {
			g.fade(modeMenu)
		}
		if p.Triangle && !g.held.Triangle {
			g.fade(modeMenu)
		}
		if p.R1 && !g.held.R1 {
			g.nextCourse(1)
		}
		if p.L1 && !g.held.L1 {
			g.nextCourse(-1)
		}
	}
	if ok2 {
		q := g.in2
		in[1] = gokart.Input{Accel: q.Cross, Brake: q.Square, Left: q.Left, Right: q.Right, Use: q.Circle && !g.held2.Circle}
		if q.Triangle && !g.held2.Triangle {
			g.fade(modeMenu)
		}
	}
	if g.online {
		if !g.stepOnline(in[0]) {
			return
		}
	} else if !g.stepLocal(in) {
		return
	}
	g.effects()
	if !g.green && g.raceFrame >= countdown {
		g.green = true
		for i := 0; i < g.players; i++ {
			g.p[i].msg.show("GO!", 38, colBannerGreen, g.frame)
		}
	}
	for i := 0; i < g.players; i++ {
		pl := &g.p[i]
		k := &g.race.Karts[pl.hero]
		switch {
		case k.Lap != pl.lastLap && k.Lap > g.race.Laps:
			pl.finished = g.raceFrame
			pl.msg.show("FINISH", -1, colBannerWhite, g.frame)
		case k.Lap != pl.lastLap && k.Lap == g.race.Laps:
			pl.msg.show("FINAL LAP", bannerHoldLap, colBannerRed, g.frame)
		case k.Lap != pl.lastLap && k.Lap > 1:
			pl.msg.show(bannerLapText[clamp(k.Lap, gokart.MaxLaps)], bannerHoldLap, colBannerGold, g.frame)
		}
		pl.lastLap = k.Lap
	}
	g.raceFrame++
	// The results once every player is in.
	if !g.online && !g.attract && g.title.fadeAt < 0 {
		last := -1
		for i := 0; i < g.players; i++ {
			if pl := &g.p[i]; !g.race.Finished(pl.hero) {
				return
			} else if pl.finished > last {
				last = pl.finished
			}
		}
		if g.raceFrame > last+scoreAfter {
			g.fade(modeScore)
		}
	}
}

// stepLocal runs the race here: the autopilot, the bots, the sim. It
// returns false when the screen changes.
func (g *game) stepLocal(in [2]gokart.Input) bool {
	hero := g.p[0].hero
	if g.auto {
		in[0] = g.race.Drive(hero, 0, 1)
		// A new race eight seconds after the finish, or after the
		// handover if that came later.
		since := g.p[0].finished
		if g.autoSince > since {
			since = g.autoSince
		}
		if g.attract && g.race.Finished(hero) && g.raceFrame > since+60*8 {
			g.course = (g.course + 1) % len(gokart.Courses)
			g.fade(modeSplash)
			return false
		}
	}
	for i := 0; i < bots; i++ {
		g.inputs[i] = g.bots[i].Input(g.rng, g.race, i, g.raceFrame)
	}
	for i := 0; i < g.players; i++ {
		g.inputs[g.p[i].hero] = in[i]
	}
	if g.raceFrame < countdown {
		for i := range g.inputs {
			g.inputs[i] = gokart.Input{}
		}
	}
	g.race.Step(g.inputs)
	return true
}

// maxCatchUp bounds the frames a late snapshot is carried forward by.
const maxCatchUp = 120

// signedGap is d along the track, negative when it points backwards.
func signedGap(t *gokart.Track, d float32) float32 {
	d = t.Wrap(d)
	if d > t.Length()/2 {
		d -= t.Length()
	}
	return d
}

// stepOnline sends the input, takes the server's snapshot and predicts
// the player's kart from the inputs the server has not answered yet. It
// returns false when the screen changes.
func (g *game) stepOnline(in gokart.Input) bool {
	n := g.net
	hero := g.p[0].hero
	n.sendInputs([proto.MaxLocal]byte{proto.PackInput(in)})
	switch n.poll(g.frame) {
	case proto.KindEnd:
		g.online = false
		g.fade(modeLobby)
		return false
	}
	if n.state == netFailed {
		g.online = false
		g.fade(modeLobby)
		return false
	}
	g.smoothStep(in)
	if n.predict {
		g.race.Karts[hero] = g.pred
	}
	// A kart other than the player's: how evenly it is moving.
	for i := range g.race.Karts {
		if i != hero && i < len(g.was) {
			g.perf.flow(signedGap(g.track, g.race.Karts[i].Pos-g.was[i]), g.race.Karts[i].Speed)
			break
		}
	}
	if g.race.Tick%100 == 0 && n.fresh {
		debug.Serialf("net snapshot %d ack %d seq %d\n", g.race.Tick, n.snap.Ack, n.log.Seq)
	}
	return true
}

// smoothStep keeps the console on the server's clock: a snapshot that arrives late
// (the network handing over a backlog after a stall) is carried
// forward to it instead of pulling the race back to its tick.
func (g *game) smoothStep(in gokart.Input) {
	n := g.net
	hero := g.p[0].hero
	g.netTick++
	g.race.ClearEvents()
	for i := range g.race.Karts {
		if i < len(g.was) {
			g.was[i] = g.race.Karts[i].Pos
		}
	}
	// Where the player's kart was about to be drawn, for the size of
	// the correction the server's word makes.
	cont := g.pred
	cont.Update(g.track, in)
	if n.fresh {
		g.perf.snapshot(int(n.snap.Tick), g.frame, n.clump)
		n.snap.Apply(g.race)
		for i := range g.race.Karts {
			if i < len(n.start.Gophers) {
				g.race.Karts[i].Gopher = n.start.Gophers[i]
			}
		}
		if int(n.snap.Tick) > g.netTick {
			g.netTick = int(n.snap.Tick)
		}
		// A snapshot older than the clock is carried forward to it, by
		// maxCatchUp frames at most.
		lead := g.netTick - int(n.snap.Tick)
		if lead > maxCatchUp {
			lead = maxCatchUp
		}
		for i := 0; i < lead; i++ {
			g.race.Coast(hero)
		}
		if n.predict {
			g.pred = n.predicted(g.track, g.race.Karts[hero], 0)
		} else {
			g.pred = g.race.Karts[hero]
		}
		g.perf.popped(signedGap(g.track, g.pred.Pos-cont.Pos))
		for i := range g.race.Karts {
			if i != hero && i < len(g.was) {
				moved := signedGap(g.track, g.race.Karts[i].Pos-g.was[i])
				g.perf.correction(moved - g.race.Karts[i].Speed*gokart.Step)
			}
		}
	} else {
		g.race.Coast(hero)
		if n.predict {
			g.pred.Update(g.track, in)
		}
	}
	g.raceFrame = g.netTick - 1
}

// The events of the last step become effects, in every view.
func (g *game) effects() {
	for i := 0; i < g.players; i++ {
		g.effectsFor(&g.p[i], i == 0)
	}
}

// effectsFor turns the events into effects in a player's view; log says
// whether to print the ones about the player's kart.
func (g *game) effectsFor(pl *player, log bool) {
	r := pl.r
	hero := pl.hero
	k := &g.race.Karts[hero]
	for _, b := range g.race.Bumps {
		r.spark(b.Front, g.frame)
		if log && (b.Rear == hero || b.Front == hero) {
			debug.Serialf("bump %d %d\n", b.Rear, b.Front)
		}
	}
	for _, h := range g.race.Hits {
		switch h.Item {
		case gokart.ItemInk:
		case gokart.ItemSteal:
			if h.Kart == hero {
				r.ghost(false, g.frame)
			}
		case gokart.ItemLightning:
			r.spark(h.Kart, g.frame)
			r.flash(h.Kart == hero, g.frame)
		case gokart.ItemMissile:
			r.spark(h.Kart, g.frame)
			r.explodeOn(h.Kart, g.frame)
		default:
			r.spark(h.Kart, g.frame)
		}
		if log && h.Kart == hero {
			debug.Serialf("hit by %d\n", h.Item)
		}
	}
	for _, i := range g.race.Stolen {
		if i == hero {
			r.ghost(true, g.frame)
		}
	}
	for _, e := range g.race.Explosions {
		r.explode(e.Pos, e.X, g.frame)
	}
	for _, h := range g.race.ConeHits {
		r.dust(g.race, h.Cone, g.track.Wrap(k.Pos-r.playerZ), k.X*roadWidth, g.frame)
	}
	for _, h := range g.race.PropHits {
		r.spark(h.Kart, g.frame)
		if log && h.Kart == hero {
			debug.Serialf("hit prop\n")
		}
	}
	for _, i := range g.race.Pickups {
		if log && i == hero {
			debug.Serialf("item %d\n", k.Item)
		}
	}
	for _, i := range g.race.CoinPickups {
		if i == hero {
			pl.coinAt = g.frame + 24
			r.coinFly(g.frame)
			if log {
				debug.Serialf("coin %d\n", k.Coins)
			}
		}
	}
	for b := range g.race.Boxes {
		box := &g.race.Boxes[b]
		if box.Respawn != g.race.Tick-1+gokart.BoxRespawn {
			continue
		}
		// The taker is the kart that just picked up nearest to the box.
		taker, best := -1, float32(gokart.SegmentLength*4)
		for _, i := range g.race.Pickups {
			d := g.track.Wrap(g.race.Karts[i].Pos - float32(box.Seg)*gokart.SegmentLength)
			if d < best {
				taker, best = i, d
			}
		}
		r.burst(b, taker == hero, g.frame)
	}
	if g.frame%3 == 0 {
		for i := range g.race.Karts {
			if g.race.Karts[i].Boost > 0 {
				r.smoke(i, g.frame)
			}
		}
	}
	if k.Bullet > 0 && g.frame%2 == 0 {
		r.trail(k.Pos-200, k.X, g.frame)
	}
	if pl.heldItem != gokart.ItemNone && (k.Item != pl.heldItem || k.Uses < pl.heldUses) && k.Rolling == 0 {
		if log {
			debug.Serialf("used %d\n", pl.heldItem)
		}
		if pl.heldItem == gokart.ItemRearMissile {
			r.rearLaunch(g.frame)
		}
	}
	pl.heldItem, pl.heldUses = k.Item, k.Uses
}

// draw draws the race: one view, or one per player, stacked.
func (g *game) draw() {
	for i := 0; i < g.players; i++ {
		if g.split {
			g.r.viewport(i)
		}
		g.drawView(&g.p[i], i)
	}
	if g.split {
		g.r.viewport(0)
	}
}

// drawView draws a player's view: the road from the kart, the HUD, the
// banners, the fades.
func (g *game) drawView(pl *player, i int) {
	r := pl.r
	k := &g.race.Karts[pl.hero]
	r.drawFrame(g.race, pl.hero, g.frame)
	r.drawNameTags(g.kartNames)
	perfText := ""
	if i == 0 {
		perfText = g.perf.text
	}
	drawHUD(r, k, g.race.Laps, g.race.Position(pl.hero), g.frame, perfText)
	r.drawMinimap(g.race, pl.hero, g.botKarts())
	r.drawItemSlots(k, g.frame)
	r.drawCoins(k.Coins, pl.coinAt, g.frame)
	r.drawCoinFly(g.frame)
	r.drawInk(k.Inked, g.frame)
	r.drawFlash(g.frame)

	if y, ok := g.lampsPos.drop(g.raceFrame, r.lampsHeight()); ok {
		r.drawLamps(lampState(g.raceFrame), y)
	}
	pl.msg.draw(r, g.frame)
	if i > 0 {
		// The line between the views.
		gskit.PrimSprite(r.gs, 0, 0, r.w, 2, 6, gskit.GS_SETREG_RGBAQ(0, 0, 0, 0x80, 0))
	}
	if age := g.frame - g.title.shown; age < fadeFrames {
		gskit.PrimSprite(r.gs, 0, 0, r.w, r.h, 6, gskit.GS_SETREG_RGBAQ(0, 0, 0, uint8(0x80*(1-float32(age)/fadeFrames)), 0))
	}
	if g.title.fadeAt >= 0 {
		gskit.PrimSprite(r.gs, 0, 0, r.w, r.h, 6, gskit.GS_SETREG_RGBAQ(0, 0, 0, uint8(0x80*float32(g.frame-g.title.fadeAt)/fadeFrames), 0))
	}
	if g.frame%60 < 40 {
		text := ""
		if g.attract && g.auto && g.raceFrame > countdown {
			text = "PRESS X TO DRIVE"
		}
		if text != "" {
			hudText(r, r.w/2-r.font.TextWidth(text, 2)/2, r.h-44*r.sy, 2, text)
		}
	}
}

// lampState is the start light for a frame: off, then red and yellow for
// a second each, green from the end of the countdown.
func lampState(frame int) int {
	switch {
	case frame >= countdown:
		return 3
	case frame >= countdown-60:
		return 2
	case frame >= countdown-120:
		return 1
	}
	return 0
}

var ordinals = [...]string{"1ST", "2ND", "3RD", "4TH", "5TH", "6TH", "7TH", "8TH"}

// The HUD's numbers as text, built once: formatting them every frame
// allocates, and on the console the collector runs in the middle of a
// frame once enough has piled up.
var (
	countText     [16]string                                     // the coin counter
	usesText      [8]string                                      // "X2", "X3"
	playerText    [8]string                                      // the default names and the lobby's rows
	lapText       [gokart.MaxLaps + 1][gokart.MaxLaps + 1]string // "LAP n/m"
	bannerLapText [gokart.MaxLaps + 1]string                     // the banner of a lap begun, art up to "LAP 4"
)

func init() {
	for i := range countText {
		countText[i] = fmt.Sprintf("%d", i)
	}
	for i := range usesText {
		usesText[i] = fmt.Sprintf("X%d", i)
	}
	for i := range playerText {
		playerText[i] = fmt.Sprintf("PLAYER %d", i+1)
	}
	for i := range lapText {
		for j := range lapText[i] {
			lapText[i][j] = fmt.Sprintf("LAP %d/%d", i, j)
		}
	}
	for i := range bannerLapText {
		bannerLapText[i] = fmt.Sprintf("LAP %d", i)
	}
}

// clamp keeps an index inside a table.
func clamp(v, max int) int {
	if v < 0 {
		return 0
	}
	if v > max {
		return max
	}
	return v
}

func drawHUD(r *renderer, k *gokart.Kart, laps, position, frame int, perfText string) {
	lap := k.Lap // line crossings: the first one starts lap 1
	if lap < 1 {
		lap = 1
	}
	if lap > laps {
		lap = laps
	}
	hudText(r, 12, 10*r.sy, 2, lapText[clamp(lap, gokart.MaxLaps)][clamp(laps, gokart.MaxLaps)])
	hudText(r, 12, 30*r.sy, 3, ordinals[(position-1)%len(ordinals)])
	hudText(r, 12, r.h-20*r.sy, 1, perfText)
}

// hudText prints white text with a drop shadow; scale is whole pixels of
// the pixel font.
func hudText(r *renderer, x, y, scale float32, text string) {
	shadow := gskit.GS_SETREG_RGBAQ(0, 0, 0, 0x80, 0)
	white := gskit.GS_SETREG_RGBAQ(0xFF, 0xFF, 0xFF, 0x80, 0)
	gskit.FontPrintXY(r.gs, r.font, x+scale, y+scale*r.sy, 4, scale, scale*r.sy, shadow, text)
	gskit.FontPrintXY(r.gs, r.font, x, y, 4, scale, scale*r.sy, white, text)
}

func must(err error) {
	if err != nil {
		panic(err)
	}
}
