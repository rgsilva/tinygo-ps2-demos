// GoKart: a kart racer on a pseudo-3D road.
package main

import (
	"fmt"
	"math/rand/v2"

	"ps2go/lib/debug"
	"ps2go/lib/dmakit"
	"ps2go/lib/fonts"
	"ps2go/lib/gokart"
	"ps2go/lib/gokart/proto"
	"ps2go/lib/gskit"
	"ps2go/lib/iop"
	"ps2go/lib/libpad"
	"ps2go/lib/ps2net"
	"ps2go/lib/sifrpc"
)

const (
	laps      = gokart.Laps
	countdown = gokart.Countdown
	bots      = 4
)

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
	dot()

	dmakit.Init(dmakit.D_CTRL_RELE_OFF, dmakit.D_CTRL_MFD_OFF, dmakit.D_CTRL_STS_UNSPEC,
		dmakit.D_CTRL_STD_OFF, dmakit.D_CTRL_RCYC_8, 1<<dmakit.DMA_CHANNEL_GIF)
	dmakit.ChannelInit(dmakit.DMA_CHANNEL_GIF)

	debug.Printf(".\n")
	gs := gskit.InitGlobal()
	gs.SetInterlace(gskit.GS_NONINTERLACED)
	gs.SetField(gskit.GS_FRAME)
	gs.SetHeight(224)
	gs.SetPSM(gskit.GS_PSM_CT24)
	gs.SetPSMZ(gskit.GS_PSMZ_16S)
	gs.SetDoubleBuffering(true)
	gs.SetZBuffering(false)
	gskit.InitScreen(gs)
	gs.SetPrimAlphaEnable(true)
	gskit.SetPrimAlpha(gs, gskit.GS_BLEND_SOURCE_ALPHA, false)

	r := newRenderer(gs)
	// The base set stays in VRAM: the effect discs and the font. The race
	// set (karts, items, ...) is uploaded when a race starts, the title
	// screens use its space meanwhile (see loadRace and loadTitle).
	must(r.puffTex.Upload(gs, r.puffData))
	must(r.ringTex.Upload(gs, r.ringData))
	r.font = gskit.InitFontFromMemory(fonts.Pixel)
	r.font.SetFilter(gskit.GS_FILTER_NEAREST)
	must(gskit.FontUpload(gs, r.font))
	r.baseMark = gskit.VRAMMark(gs)
	load := func(w, h, psm int, data []byte) *gskit.GSTexture {
		t := gskit.NewTexture(w, h, psm, gskit.GS_FILTER_LINEAR)
		t.SetData(data)
		r.raceSet = append(r.raceSet, t)
		return t
	}
	ct16 := gskit.GS_PSM_CT16
	heroColor := 0
	for i, sheet := range kartSheets {
		r.karts[i] = load(kartFrames*kartCell, kartCell, ct16, sheet)
	}
	r.hero = load(kartFrames*heroCell, heroCell, gskit.GS_PSM_CT32, heroSheets[heroColor])
	r.dirtTex = load(inkSize, inkSize, ct16, texDirt)
	r.finish = load(finishW, finishH, ct16, texFinish)
	// The courses' own textures go after the shared ones and are swapped
	// on a course change (see setTheme).
	themeForest.backdrop = gskit.NewTexture(backdropW, backdropH, ct16, gskit.GS_FILTER_LINEAR)
	themeDesert.backdrop = gskit.NewTexture(backdropW, backdropH, ct16, gskit.GS_FILTER_LINEAR)
	themeForest.scenery = gskit.NewTexture(6*sceneryCell, sceneryCell, ct16, gskit.GS_FILTER_LINEAR)
	themeDesert.scenery = gskit.NewTexture(6*sceneryCell, sceneryCell, ct16, gskit.GS_FILTER_LINEAR)
	r.lamps = load(lampFrames*lampW, lampH, ct16, texLamps)
	r.banners = load(bannerCols*bannerW, bannerRows*bannerH, ct16, texBanners)
	r.items = load(itemCells*itemCell, itemCell, gskit.GS_PSM_CT32, texItems)
	r.road = load(roadCells*roadCell, roadCell, ct16, texRoadItems)
	r.explosion = load(explCells*explCell, explCell, ct16, texExplosion)
	r.ink = load(inkSize, inkSize, ct16, texInk)
	r.bullet = load(bulletCell, bulletCell, gskit.GS_PSM_CT32, texBullet)
	themeForest.backdrop.SetData(texBackdrop)
	themeForest.scenery.SetData(texScenery)
	themeDesert.backdrop.SetData(texBackdropDesert)
	themeDesert.scenery.SetData(texSceneryDesert)

	g := &game{r: r, pad: pad, hero: bots, heroColor: heroColor, netOK: netOK, net: newNetClient(),
		skill: gokart.SkillNormal}
	g.msg.start, g.lampsPos.start = -1, -1
	g.title = title{fadeAt: -1}
	g.title.cover = gskit.NewTexture(titleW, titleH, gskit.GS_PSM_CT32, gskit.GS_FILTER_LINEAR)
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
		switch g.mode {
		case modeRace:
			g.step(p, ok)
		case modeLobby:
			g.stepLobby(p, ok)
		default:
			g.stepTitle(p, ok)
		}
		if ok {
			g.held = p
		}
		g.perf.endWork()
		gskit.SyncFlip(gs)
		g.perf.frame(g.online, g.net.predict)
		gskit.SetActive(gs)
		gskit.Clear(gs, 0, 0, 0, 0x80, 0)
		switch g.mode {
		case modeRace:
			g.draw()
		case modeLobby:
			g.drawLobby()
		default:
			g.drawTitle()
		}
		gskit.QueueExec(gs)
		g.frame++
		if g.mode == modeRace && g.raceFrame/50 != g.lastMark {
			g.lastMark = g.raceFrame / 50
			k := &g.race.Karts[g.hero]
			debug.Serialf("race %d: %v seg %d y %.0f\n", g.raceFrame, g.perf.work, g.track.Index(k.Pos), g.track.Height(k.Pos))
		}
	}
}

// game is one race and its presentation. The autopilot drives until a
// driving button is pressed (attract mode); Select hands the kart back to
// it, Start restarts a finished race.
type game struct {
	r         *renderer
	pad       *libpad.Pad
	mode      int
	title     title
	races     int // races started, seeding each
	track     *gokart.Track
	race      *gokart.Race
	course    int
	skill     int // how hard the bots are
	hero      int // the player's kart: the last grid slot, behind the bots
	heroColor int
	inputs    []gokart.Input
	bots      [bots]gokart.Bot
	rng       *rand.Rand

	frame     int // since boot, drives the serial markers
	raceFrame int // since the race started, drives the countdown
	finished  int // raceFrame the hero finished at
	autoSince int // raceFrame the autopilot last took over at
	heldItem  int // the hero's item last frame
	coinAt    int // frame of the hero's last coin
	heldUses  int
	perf      perf
	auto      bool
	online    bool // the race runs on the server
	netOK     bool // the network modules loaded
	net       *netClient
	pred      gokart.Kart // the player's kart as predicted
	held      libpad.ReadResult
	lastLap   int
	lastMark  int  // the last race marker printed, in fifties of frames
	netTick   int  // the console's own count of the server's ticks
	minLead   int  // how far the clock ran ahead of the snapshots this second
	slack     int  // frames the clock still owes back
	green     bool // the start lights have gone green
	was       [proto.MaxKarts]float32

	msg      banner
	lampsPos banner // the lamps slide like a banner
}

func (g *game) restart() {
	if g.online {
		st := &g.net.start
		g.course = st.Course
		g.track = gokart.Courses[g.course].Build()
		g.r.setTheme(themes[g.course])
		g.race = gokart.NewRace(g.track, len(st.Colors), st.Laps, st.Seed)
		for i := range g.race.Karts {
			g.race.Karts[i].Color = st.Colors[i]
		}
		g.hero = st.Karts[0]
		g.heroColor = st.Colors[g.hero]
		g.pred = g.race.Karts[g.hero]
		g.netTick, g.minLead, g.slack = 0, 1<<30, 0
	} else {
		g.hero = bots
		g.track = gokart.Courses[g.course].Build()
		g.r.setTheme(themes[g.course])
		g.race = gokart.NewRace(g.track, bots+1, laps, uint64(g.course)*7+uint64(g.races))
		for i := range g.race.Karts {
			g.race.Karts[i].Color = i + 1 // the bots take the colors after the player's
		}
		g.race.Karts[g.hero].Color = g.heroColor
	}
	g.races++
	g.finished, g.autoSince, g.coinAt = 0, 0, -1
	g.inputs = make([]gokart.Input, len(g.race.Karts))
	g.heldItem, g.heldUses = gokart.ItemNone, 0
	g.rng = rand.New(rand.NewPCG(uint64(g.races), 3))
	for i := range g.bots {
		g.bots[i] = gokart.NewBot(g.rng, i, bots, g.skill)
	}
	g.raceFrame = 0
	g.green = false
	g.lastMark = -1
	g.lastLap = 0
	g.msg.start = -1
	g.lampsPos = banner{start: 0, hold: countdown + 45 - bannerSlide}
	g.msg.show(gokart.Courses[g.course].Name, 70, colBannerGold, g.frame)
	debug.Serialf("course %s bots %s\n", gokart.Courses[g.course].Name, gokart.SkillNames[g.skill])
}

// nextCourse restarts on another course.
func (g *game) nextCourse(step int) {
	g.course = (g.course + step + len(gokart.Courses)) % len(gokart.Courses)
	g.restart()
}

// The race's own frame markers replace the boot frame in the checks.

func (g *game) step(p libpad.ReadResult, ok bool) {
	var in gokart.Input
	if g.title.fadeAt >= 0 {
		// Fading out to the menu: the race runs on underneath.
		if g.frame-g.title.fadeAt >= fadeFrames {
			g.enter(g.title.fadeTo)
			return
		}
		ok = false
	}
	if ok && g.online {
		in = gokart.Input{Accel: p.Cross, Brake: p.Square, Left: p.Left, Right: p.Right, Use: p.Circle && !g.held.Circle}
		if p.Select && !g.held.Select {
			g.net.predict = !g.net.predict
			debug.Serialf("net predict %v\n", g.net.predict)
		}
		if p.Start && !g.held.Start && g.race.Finished(g.hero) {
			g.net.close()
			g.fade(modeMenu)
		}
		if p.Triangle && !g.held.Triangle {
			g.net.close()
			g.fade(modeMenu)
		}
	} else if ok {
		in = gokart.Input{Accel: p.Cross, Brake: p.Square, Left: p.Left, Right: p.Right, Use: p.Circle && !g.held.Circle}
		if g.auto && (in.Accel || in.Brake || in.Left || in.Right) {
			g.auto = false
			debug.Serialf("player driving\n")
		}
		if p.Select && !g.held.Select && !g.auto {
			g.auto = true
			g.autoSince = g.raceFrame
			debug.Serialf("autopilot\n")
		}
		if p.Start && !g.held.Start && (g.race.Finished(g.hero) || g.auto) {
			g.fade(modeMenu)
		}
		if p.R1 && !g.held.R1 {
			g.nextCourse(1)
		}
		if p.L1 && !g.held.L1 {
			g.nextCourse(-1)
		}
	}
	if g.online {
		if !g.stepOnline(in) {
			return
		}
	} else if !g.stepLocal(in) {
		return
	}
	g.effects()
	k := &g.race.Karts[g.hero]
	switch {
	case !g.green && g.raceFrame >= countdown:
		g.green = true
		g.msg.show("GO!", 38, colBannerGreen, g.frame)
	case k.Lap != g.lastLap && k.Lap > g.race.Laps:
		g.finished = g.raceFrame
		g.msg.show("FINISH", -1, colBannerWhite, g.frame)
	case k.Lap != g.lastLap && k.Lap == g.race.Laps:
		g.msg.show("FINAL LAP", 62, colBannerRed, g.frame)
	case k.Lap != g.lastLap && k.Lap > 1:
		g.msg.show(fmt.Sprintf("LAP %d", k.Lap), 62, colBannerGold, g.frame)
	}
	g.lastLap = k.Lap
	g.raceFrame++
}

// stepLocal runs the race here: the autopilot, the bots, the sim. It
// returns false when the screen changes.
func (g *game) stepLocal(in gokart.Input) bool {
	if g.auto {
		in = g.race.Drive(g.hero, 0, 1)
		// A new race eight seconds after the finish, or after the
		// handover if that came later.
		since := g.finished
		if g.autoSince > since {
			since = g.autoSince
		}
		if g.race.Finished(g.hero) && g.raceFrame > since+60*8 {
			g.course = (g.course + 1) % len(gokart.Courses)
			g.fade(modeSplash)
			return false
		}
	}
	for i := 0; i < bots; i++ {
		g.inputs[i] = g.bots[i].Input(g.rng, g.race, i, g.raceFrame)
	}
	g.inputs[g.hero] = in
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

// clockLead is how far ahead of the newest snapshot the console's clock
// may sit before it starts giving frames back.
const clockLead = 3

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
		g.race.Karts[g.hero] = g.pred
	}
	// A kart other than the player's: how evenly it is moving.
	for i := range g.race.Karts {
		if i != g.hero && i < len(g.was) {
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
		if int(n.snap.Tick) > g.netTick {
			g.netTick = int(n.snap.Tick)
		}
		if lead := g.netTick - int(n.snap.Tick); lead < g.minLead {
			g.minLead = lead
		}
		for i := g.netTick - int(n.snap.Tick); i > 0 && i <= maxCatchUp; i-- {
			g.race.Coast(g.hero)
		}
		if n.predict {
			g.pred = n.predicted(g.track, g.race.Karts[g.hero], 0)
		} else {
			g.pred = g.race.Karts[g.hero]
		}
		g.perf.popped(signedGap(g.track, g.pred.Pos-cont.Pos))
		for i := range g.race.Karts {
			if i != g.hero && i < len(g.was) {
				moved := signedGap(g.track, g.race.Karts[i].Pos-g.was[i])
				g.perf.correction(moved - g.race.Karts[i].Speed*gokart.Step)
			}
		}
	} else {
		g.race.Coast(g.hero)
		if n.predict {
			g.pred.Update(g.track, in)
		}
	}
	if g.netTick%60 == 0 {
		if g.minLead > clockLead {
			g.slack = g.minLead - clockLead
		}
		g.minLead = 1 << 30
	}
	g.raceFrame = g.netTick - 1
}

// The events of the last step become effects.
func (g *game) effects() {
	k := &g.race.Karts[g.hero]
	for _, b := range g.race.Bumps {
		g.r.spark(b.Front, g.frame)
		if b.Rear == g.hero || b.Front == g.hero {
			debug.Serialf("bump %d %d\n", b.Rear, b.Front)
		}
	}
	for _, h := range g.race.Hits {
		switch h.Item {
		case gokart.ItemInk:
		case gokart.ItemSteal:
			if h.Kart == g.hero {
				g.r.ghost(false, g.frame)
			}
		case gokart.ItemLightning:
			g.r.spark(h.Kart, g.frame)
			g.r.flash(h.Kart == g.hero, g.frame)
		case gokart.ItemMissile:
			g.r.spark(h.Kart, g.frame)
			g.r.explodeOn(h.Kart, g.frame)
		default:
			g.r.spark(h.Kart, g.frame)
		}
		if h.Kart == g.hero {
			debug.Serialf("hit by %d\n", h.Item)
		}
	}
	for _, i := range g.race.Stolen {
		if i == g.hero {
			g.r.ghost(true, g.frame)
		}
	}
	for _, e := range g.race.Explosions {
		g.r.explode(e.Pos, e.X, g.frame)
	}
	for _, h := range g.race.ConeHits {
		k := &g.race.Karts[g.hero]
		g.r.dust(g.race, h.Cone, g.track.Wrap(k.Pos-g.r.playerZ), k.X*roadWidth, g.frame)
	}
	for _, h := range g.race.PropHits {
		g.r.spark(h.Kart, g.frame)
		if h.Kart == g.hero {
			debug.Serialf("hit prop\n")
		}
	}
	for _, i := range g.race.Pickups {
		if i == g.hero {
			debug.Serialf("item %d\n", k.Item)
		}
	}
	for _, i := range g.race.CoinPickups {
		if i == g.hero {
			g.coinAt = g.frame + 24
			g.r.coinFly(g.frame)
			debug.Serialf("coin %d\n", k.Coins)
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
		g.r.burst(b, taker == g.hero, g.frame)
	}
	if g.frame%3 == 0 {
		for i := range g.race.Karts {
			if g.race.Karts[i].Boost > 0 {
				g.r.smoke(i, g.frame)
			}
		}
	}
	if k.Bullet > 0 && g.frame%2 == 0 {
		g.r.trail(k.Pos-200, k.X, g.frame)
	}
	if g.heldItem != gokart.ItemNone && (k.Item != g.heldItem || k.Uses < g.heldUses) && k.Rolling == 0 {
		debug.Serialf("used %d\n", g.heldItem)
		if g.heldItem == gokart.ItemRearMissile {
			g.r.rearLaunch(g.frame)
		}
	}
	g.heldItem, g.heldUses = k.Item, k.Uses
}

func (g *game) draw() {
	r := g.r
	k := &g.race.Karts[g.hero]
	r.drawFrame(g.race, g.hero, g.frame)
	drawHUD(r, k, g.race.Laps, g.race.Position(g.hero), g.frame, g.perf.text)
	r.drawItemSlots(k, g.frame)
	r.drawCoins(k.Coins, g.coinAt, g.frame)
	r.drawCoinFly(g.frame)
	r.drawInk(k.Inked, g.frame)
	r.drawFlash(g.frame)

	if y, ok := g.lampsPos.drop(g.raceFrame, lampScreenW*lampH/lampW*r.sy); ok {
		r.drawLamps(lampState(g.raceFrame), y)
	}
	g.msg.draw(r, g.frame)
	if age := g.frame - g.title.shown; age < fadeFrames {
		gskit.PrimSprite(r.gs, 0, 0, r.w, r.h, 6, gskit.GS_SETREG_RGBAQ(0, 0, 0, uint8(0x80*(1-float32(age)/fadeFrames)), 0))
	}
	if g.title.fadeAt >= 0 {
		gskit.PrimSprite(r.gs, 0, 0, r.w, r.h, 6, gskit.GS_SETREG_RGBAQ(0, 0, 0, uint8(0x80*float32(g.frame-g.title.fadeAt)/fadeFrames), 0))
	}
	if g.frame%60 < 40 {
		text := ""
		switch {
		case !g.auto && g.race.Finished(g.hero):
			text = "PRESS START FOR THE MENU"
		case g.auto && g.raceFrame > countdown:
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
	speedText  [512]string  // "nnn KM/H"
	countText  [16]string   // the coin counter
	usesText   [8]string    // "X2", "X3"
	playerText [8]string    // the lobby's rows
	lapText    [8][8]string // "LAP n/m"
)

func init() {
	for i := range speedText {
		speedText[i] = fmt.Sprintf("%3d KM/H", i)
	}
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
	hudText(r, 12, 10*r.sy, 2, lapText[clamp(lap, 7)][clamp(laps, 7)])
	hudText(r, 12, 30*r.sy, 3, ordinals[(position-1)%len(ordinals)])
	speed := speedText[clamp(int(k.Speed/gokart.MaxSpeed*gokart.TopKMH+0.5), len(speedText)-1)]
	hudText(r, r.w-12-r.font.TextWidth(speed, 2), 10*r.sy, 2, speed)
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
