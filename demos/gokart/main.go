// GoKart: a kart racer on a pseudo-3D road.
package main

import (
	"fmt"
	"time"

	"ps2go/lib/debug"
	"ps2go/lib/dmakit"
	"ps2go/lib/fonts"
	"ps2go/lib/gokart"
	"ps2go/lib/gskit"
	"ps2go/lib/iop"
	"ps2go/lib/libpad"
	"ps2go/lib/sifrpc"
)

const (
	laps      = 3
	countdown = 180 // frames of start lights before the race
)

func main() {
	debug.Init()
	must(sifrpc.ResetAndPatchIOP())
	_, err := sifrpc.LoadModuleBuffer(iop.Freesio2)
	must(err)
	_, err = sifrpc.LoadModuleBuffer(iop.Freepad)
	must(err)
	must(libpad.Init())
	pad, err := libpad.PortOpen(libpad.PORT_0, libpad.SLOT_0)
	must(err)

	dmakit.Init(dmakit.D_CTRL_RELE_OFF, dmakit.D_CTRL_MFD_OFF, dmakit.D_CTRL_STS_UNSPEC,
		dmakit.D_CTRL_STD_OFF, dmakit.D_CTRL_RCYC_8, 1<<dmakit.DMA_CHANNEL_GIF)
	dmakit.ChannelInit(dmakit.DMA_CHANNEL_GIF)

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
	load := func(w, h, psm int, data []byte) *gskit.GSTexture {
		t := gskit.NewTexture(w, h, psm, gskit.GS_FILTER_LINEAR)
		must(t.Upload(gs, data))
		return t
	}
	ct16 := gskit.GS_PSM_CT16
	r.karts[0] = load(kartFrames*kartCell, kartCell, ct16, texKartRed)
	r.karts[1] = load(kartFrames*kartCell, kartCell, ct16, texKartGreen)
	r.karts[2] = load(kartFrames*kartCell, kartCell, ct16, texKartYellow)
	r.karts[3] = load(kartFrames*kartCell, kartCell, ct16, texKartOrange)
	r.karts[4] = load(kartFrames*kartCell, kartCell, ct16, texKartPink)
	r.scenery = load(4*sceneryCell, sceneryCell, ct16, texScenery)
	r.finish = load(finishW, finishH, ct16, texFinish)
	r.backdrop = load(backdropW, backdropH, ct16, texBackdrop)
	r.lamps = load(lampFrames*lampW, lampH, ct16, texLamps)
	r.banners = load(bannerCols*bannerW, bannerRows*bannerH, ct16, texBanners)
	r.font = gskit.InitFontFromMemory(fonts.Pixel)
	r.font.SetFilter(gskit.GS_FILTER_NEAREST)
	must(gskit.FontUpload(gs, r.font))

	g := &game{r: r, pad: pad, track: buildTrack(), auto: true}
	g.msg.start, g.lampsPos.start = -1, -1
	g.restart()
	debug.Printf("Track: %d segments\n", len(g.track.Segments))
	debug.Printf("Game start\n")
	for {
		g.step()
		gskit.SyncFlip(gs)
		start := time.Now()
		gskit.SetActive(gs)
		gskit.Clear(gs, 0, 0, 0, 0x80, 0)
		g.draw()
		gskit.QueueExec(gs)
		g.work = time.Since(start)
		g.frame++
		if g.frame%100 == 0 {
			debug.Serialf("frame %d: %v\n", g.frame, g.work)
		}
	}
}

// game is one race and its presentation. The autopilot drives until a
// driving button is pressed (attract mode); Select hands the kart back to
// it, Start restarts a finished race.
type game struct {
	r     *renderer
	pad   *libpad.Pad
	track *gokart.Track
	race  *gokart.Race
	hero  int

	frame     int // since boot, drives the serial markers
	raceFrame int // since the race started, drives the countdown
	finished  int // raceFrame the hero finished at
	auto      bool
	held      libpad.ReadResult
	lastLap   int
	work      time.Duration // CPU time of a frame, without the vsync wait

	msg      banner
	lampsPos banner // the lamps slide like a banner
}

func (g *game) restart() {
	g.race = gokart.NewRace(g.track, 1, laps)
	g.raceFrame = 0
	g.lastLap = 0
	g.msg.start = -1
	g.lampsPos = banner{start: 0, hold: countdown + 45 - bannerSlide}
}

func (g *game) step() {
	var in gokart.Input
	p, ok := g.pad.Read()
	if ok {
		in = gokart.Input{Accel: p.Cross, Brake: p.Square, Left: p.Left, Right: p.Right}
		if g.auto && (in.Accel || in.Brake || in.Left || in.Right) {
			g.auto = false
			debug.Serialf("player driving\n")
		}
		if p.Select && !g.held.Select && !g.auto {
			g.auto = true
			debug.Serialf("autopilot\n")
		}
		if p.Start && !g.held.Start && g.race.Finished(g.hero) {
			g.restart()
		}
		g.held = p
	}
	k := &g.race.Karts[g.hero]
	if g.auto {
		in = gokart.Drive(g.track, k, 0)
		if g.race.Finished(g.hero) && g.raceFrame > g.finished+60*8 {
			g.restart()
		}
	}
	if g.raceFrame < countdown {
		in = gokart.Input{}
	}
	g.race.Step([]gokart.Input{in})

	switch {
	case g.raceFrame == countdown:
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

func (g *game) draw() {
	r := g.r
	k := &g.race.Karts[g.hero]
	r.drawFrame(g.race, g.hero, g.frame)
	drawHUD(r, k, g.race.Laps, g.frame, g.work)
	if y, ok := g.lampsPos.drop(g.raceFrame, lampScreenW*lampH/lampW*r.sy); ok {
		r.drawLamps(lampState(g.raceFrame), y)
	}
	g.msg.draw(r, g.frame)
	if g.auto && g.raceFrame > countdown && g.frame%60 < 40 {
		text := "PRESS X TO DRIVE"
		hudText(r, r.w/2-r.font.TextWidth(text, 2)/2, r.h-44*r.sy, 2, text)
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

func drawHUD(r *renderer, k *gokart.Kart, laps, frame int, work time.Duration) {
	lap := k.Lap // line crossings: the first one starts lap 1
	if lap < 1 {
		lap = 1
	}
	if lap > laps {
		lap = laps
	}
	hudText(r, 12, 10*r.sy, 2, fmt.Sprintf("LAP %d/%d", lap, laps))
	speed := fmt.Sprintf("%3.0f KM/H", k.Speed/gokart.MaxSpeed*220)
	hudText(r, r.w-12-r.font.TextWidth(speed, 2), 10*r.sy, 2, speed)
	ms := float32(work.Microseconds()) / 1000
	hudText(r, 12, r.h-20*r.sy, 1, fmt.Sprintf("FRAME %d  %.1f MS", frame, ms))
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
