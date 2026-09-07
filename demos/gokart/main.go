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
	load := func(w, h int, data []byte) *gskit.GSTexture {
		t := gskit.NewTexture(w, h, gskit.GS_PSM_CT32, gskit.GS_FILTER_LINEAR)
		must(t.Upload(gs, data))
		return t
	}
	r.karts[0] = load(kartFrames*kartCell, kartCell, texKartRed)
	r.karts[1] = load(kartFrames*kartCell, kartCell, texKartGreen)
	r.karts[2] = load(kartFrames*kartCell, kartCell, texKartYellow)
	r.karts[3] = load(kartFrames*kartCell, kartCell, texKartOrange)
	r.karts[4] = load(kartFrames*kartCell, kartCell, texKartPink)
	r.scenery = load(4*sceneryCell, sceneryCell, texScenery)
	r.finish = load(finishW, finishH, texFinish)
	r.backdrop = load(backdropW, backdropH, texBackdrop)
	r.lamps = load(3*lampW, lampH, texLamps)
	r.font = gskit.InitFontFromMemory(fonts.Arial)
	must(gskit.FontUpload(gs, r.font))

	race := gokart.NewRace(buildTrack(), 1)
	hero := 0
	debug.Printf("Track: %d segments\n", len(race.Track.Segments))
	debug.Printf("Game start\n")

	// The autopilot drives until a driving button is pressed (attract
	// mode); Select hands the kart back to it.
	frame := 0
	auto, selectHeld := true, false
	var work time.Duration // CPU time of a frame, without the vsync wait
	for {
		var in gokart.Input
		if p, ok := pad.Read(); ok {
			in = gokart.Input{Accel: p.Cross, Brake: p.Square, Left: p.Left, Right: p.Right}
			if auto && (in.Accel || in.Brake || in.Left || in.Right) {
				auto = false
				debug.Serialf("player driving\n")
			}
			if p.Select && !selectHeld && !auto {
				auto = true
				debug.Serialf("autopilot\n")
			}
			selectHeld = p.Select
		}
		if auto {
			in = gokart.Drive(race.Track, &race.Karts[hero], 0)
		}
		if frame < countdown {
			in = gokart.Input{}
		}
		race.Step([]gokart.Input{in})

		gskit.SyncFlip(gs)
		start := time.Now()
		gskit.SetActive(gs)
		gskit.Clear(gs, 0, 0, 0, 0x80, 0)
		r.drawFrame(race, hero, frame)
		drawHUD(r, &race.Karts[hero], frame, work)
		if frame < countdown+60 {
			r.drawLamps(lampState(frame))
		}
		if auto && frame > countdown && frame%60 < 40 {
			gskit.FontPrintXY(gs, r.font, r.w/2-92, r.h-40*r.sy, 4, 1, r.sy,
				gskit.GS_SETREG_RGBAQ(0xFF, 0xFF, 0xFF, 0x80, 0), "PRESS X TO DRIVE")
		}
		gskit.QueueExec(gs)
		work = time.Since(start)

		frame++
		if frame%100 == 0 {
			debug.Serialf("frame %d: %v\n", frame, work)
		}
	}
}

// lampState is the start light for a frame: off, red for the last second
// of the countdown, green after it.
func lampState(frame int) int {
	switch {
	case frame >= countdown:
		return 2
	case frame >= countdown-60:
		return 1
	}
	return 0
}

func drawHUD(r *renderer, k *gokart.Kart, frame int, work time.Duration) {
	white := gskit.GS_SETREG_RGBAQ(0xFF, 0xFF, 0xFF, 0x80, 0)
	sx, sy := float32(1.0), r.sy
	lap := k.Lap // line crossings: the first one starts lap 1
	if lap < 1 {
		lap = 1
	}
	gskit.FontPrintXY(r.gs, r.font, 10, 8*r.sy, 4, sx, sy, white, fmt.Sprintf("LAP %d/%d", lap, laps))
	gskit.FontPrintXY(r.gs, r.font, r.w-200, 8*r.sy, 4, sx, sy, white, fmt.Sprintf("%3.0f km/h", k.Speed/gokart.MaxSpeed*220))
	ms := float32(work.Microseconds()) / 1000
	gskit.FontPrintXY(r.gs, r.font, 10, r.h-24*r.sy, 4, sx*0.6, sy*0.6, white, fmt.Sprintf("frame %d  %.1f ms", frame, ms))
}

func must(err error) {
	if err != nil {
		panic(err)
	}
}
