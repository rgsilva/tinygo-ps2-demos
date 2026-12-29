package main

import (
	"math"
	"unsafe"

	gokart "github.com/rgsilva/ps2go-demos/demos/gokart/sim"
	"github.com/rgsilva/ps2go/debug"
	"github.com/rgsilva/ps2go/gskit"
)

// The camera: a pinhole above the road looking along it. Distances are in
// world units; the road is 2*roadWidth wide.
const (
	roadWidth    = 2000.0
	cameraHeight = 1000.0
	fovDegrees   = 100.0
	drawDistance = 200 // segments
	fogDensity   = 5.0
	kartWorldW   = 600.0 // a kart is 0.3 road half-widths wide
	heroScreenW  = 176.0 // the player's kart on screen, pixels
)

// A theme is a course's look: the backdrop and the colors of the ground
// (two alternating shades), the road and the haze the distance fades to.
type theme struct {
	backdrop *gskit.GSTexture
	scenery  *gskit.GSTexture // the roadside sprites, in the scenery sheet's cell order
	fog      [3]uint8
	ground   [2][3]uint8
	road     [2][3]uint8
	rumble   [2][3]uint8 // the kerbs, the lane markings and the rails: at
	lane     [3]uint8    // night they are only as bright as the karts'
	rail     [2][3]uint8 // lights make them
	sprites  *spriteTable
	beam     bool     // the karts light the road ahead of them
	dark     [3]uint8 // the tint of a kart no light reaches
}

// Palette (r, g, b) of a course in daylight.
var (
	colRumble     = [2][3]uint8{{0xe8, 0xe8, 0xe8}, {0xd0, 0x20, 0x20}}
	colLane       = [3]uint8{0xe0, 0xe0, 0xe0}
	colRail       = [2][3]uint8{{0xc8, 0xc8, 0xd0}, {0x90, 0x90, 0x98}}
	colHeroShadow = gskit.GS_SETREG_RGBAQ(0, 0, 0, 0x78, 0)
)

var (
	themeForest = theme{
		fog:    [3]uint8{0xa8, 0xd8, 0xf8},
		ground: [2][3]uint8{{0x4c, 0xa8, 0x2a}, {0x40, 0x94, 0x22}},
		road:   [2][3]uint8{{0x6c, 0x6c, 0x74}, {0x64, 0x64, 0x6c}},
		rumble: colRumble, lane: colLane, rail: colRail, sprites: &spriteDefsDay,
	}
	themeDesert = theme{
		fog:    [3]uint8{0xf8, 0xc8, 0x90},
		ground: [2][3]uint8{{0xe0, 0xa8, 0x60}, {0xd0, 0x98, 0x54}},
		road:   [2][3]uint8{{0x78, 0x6c, 0x68}, {0x70, 0x64, 0x60}},
		rumble: colRumble, lane: colLane, rail: colRail, sprites: &spriteDefsDay,
	}
	// Night in the city: the road is nearly black, its markings carry the
	// little light there is, and the karts light their own way.
	themeCity = theme{
		fog:     [3]uint8{0x06, 0x0e, 0x22},
		ground:  [2][3]uint8{{0x0a, 0x14, 0x2c}, {0x08, 0x11, 0x26}},
		road:    [2][3]uint8{{0x17, 0x19, 0x22}, {0x14, 0x16, 0x1e}},
		rumble:  [2][3]uint8{{0x8a, 0x8a, 0x92}, {0x74, 0x16, 0x16}},
		lane:    [3]uint8{0x96, 0x96, 0x9c},
		rail:    [2][3]uint8{{0x4c, 0x4c, 0x58}, {0x38, 0x38, 0x42}},
		beam:    true,
		dark:    [3]uint8{0x30, 0x34, 0x48},
		sprites: &spriteDefsCity,
	}
)

// renderer holds the screen geometry and the per-frame scratch.
type renderer struct {
	gs      gskit.GSGlobal
	w, h    float32
	sy      float32 // vertical pixel scale: 1 at 448 lines, 0.5 at 224
	zoom    float32 // the scene's size: 1 on a screen of its own, 0.5 in a view of half of it
	depth   float32 // camera depth, 1/tan(fov/2)
	playerZ float32 // distance from the camera to the player's kart

	theme     *theme
	baseMark  uint32             // VRAM after the base set (font, discs)
	vramMark  uint32             // VRAM after the race set; a course's come after
	raceSet   []*gskit.GSTexture // the textures every race needs, uploaded by loadRace
	karts     [gokart.Colors]*gskit.GSTexture
	heroes    [gokart.Colors]*gskit.GSTexture
	kartCLUT  [gokart.Colors][]byte // one palette per kart, 16-byte aligned for the DMA
	heroCLUT  [gokart.Colors][]byte
	hero      *gskit.GSTexture
	scenery   *gskit.GSTexture
	finish    *gskit.GSTexture
	backdrop  *gskit.GSTexture
	lamps     *gskit.GSTexture
	banners   *gskit.GSTexture
	items     *gskit.GSTexture // HUD icons and the shield bubble
	road      *gskit.GSTexture // box, missile, oil, bomb on the road
	explosion *gskit.GSTexture
	bullet    *gskit.GSTexture
	trophy    *gskit.GSTexture // the gopher on the podium, uploaded by the standings screen
	trophyIn  bool             // the trophy is in VRAM
	ink       *gskit.GSTexture
	dirtTex   *gskit.GSTexture
	font      *gskit.GSFont

	mapRing  [mapPoints][2]float32       // the course's shape on the minimap (setMap)
	mapQuads [2*mapPoints + 1][8]float32 // the ring in two widths and the start line, as drawn
	mapDark  int                         // the first this many quads are the dark pass
	mapLines int                         // quads built
	mapAtS   float32                     // the box scale they were built at
	mapAtSy  float32                     // and the view's row scale
	fog      [drawDistance]float32       // 1 near .. 0 far
	fade     [drawDistance]float32       // sprite alpha: 1 until the far third, then 0
	colors   [drawDistance][2][5]uint64
	segX     [drawDistance + 1]float32 // curve offset of each drawn segment's near edge
	edgeZ    [drawDistance + 1]float32 // depth of each segment boundary this frame
	edgeX    [drawDistance + 1]float32 // and where it projects: screen x, y and
	edgeY    [drawDistance + 1]float32 // the road half-width in pixels there
	edgeW    [drawDistance + 1]float32
	segs     [drawDistance]segView // the drawn segments this frame
	camY     float32               // camera height this frame
	sprites  []sprite
	lights   [24]light // the frame's lights, at night (setLights)
	nLights  int
	heroTint [3]uint8 // the light on the player's kart
	skyX     float32  // backdrop scroll, texels

	kartAt    [8]kartScreen // where each kart was drawn this frame
	kartLight [8][3]float32 // the light on each kart, eased frame to frame
	heroIndex int
	sparks    []sparkFX
	shields   [8]shieldFX
	bursts    []burstFX
	puffs     []puff
	puffTex   *gskit.GSTexture
	puffData  []byte
	ringTex   *gskit.GSTexture // the HUD item slot: a dark disc with a light rim
	ringData  []byte
	dotTex    *gskit.GSTexture // the minimap's kart disc
	dotData   []byte
	booms     []boomFX
	trails    []trailFX
	flashAt   int  // frame of the last lightning flash; -1 for none
	flashHero bool // the hero was struck (flash and tint) or another kart
	launchAt  int  // frame of the rear missile launch; -1 for none
	ghostAt   int  // frame of the steal effect; -1 for none
	ghostGain bool // the hero stole (else was robbed)
	coinFlyAt int  // frame a coin started flying to the counter; -1 for none
}

// A trailFX is a smoke puff left on the track by a missile.
type trailFX struct {
	pos, x float32
	start  int
}

const trailFrames = 20

// A boomFX is an explosion playing at a track position, or on a kart
// (kart >= 0).
type boomFX struct {
	pos, x float32
	kart   int
	start  int
}

const boomFrames = 24

// A burstFX is a taken item box flying apart; onHero draws it at the
// player's kart, where the box would be behind the camera.
type burstFX struct {
	box    int
	onHero bool
	start  int
}

const burstFrames = 10

// A puff is a smoke ball behind a boosting kart, in screen space.
type puff struct {
	x, y, size float32
	drift      float32 // sideways, in puff sizes over its life
	start      int
}

const puffFrames = 22
const puffSize = 64

// shieldFX animates a kart's bubble: fading in when raised, bursting
// when popped.
type shieldFX struct {
	on    bool
	since int // frame it was raised or popped
}

const shieldAnim = 8

// shieldLook returns the bubble's scale and alpha factors for kart i with
// left frames of shield, and whether to draw it at all. It blinks in its
// last frames.
func (r *renderer) shieldLook(i int, left int, frame int) (scale, alpha float32, show bool) {
	fx := &r.shields[i]
	on := left > 0
	if on != fx.on {
		fx.on, fx.since = on, frame
	}
	age := frame - fx.since
	switch {
	case on && age < shieldAnim:
		p := float32(age) / shieldAnim
		return 0.6 + 0.4*p, p, true
	case on && left < gokart.ShieldBlink:
		return 1, 0.55 + 0.45*sinF(float32(frame)*0.5), true
	case on:
		return 1, 1, true
	case age < shieldAnim:
		p := float32(age) / shieldAnim
		return 1 + 0.8*p, 1 - p, true
	}
	return 0, 0, false
}

// kartScreen is a kart's place on screen: bottom center and width.
type kartScreen struct {
	x, y, w float32
	visible bool
}

// A sparkFX is an impact burst on a kart.
type sparkFX struct {
	kart  int
	start int
}

const sparkFrames = 14

// Road item sizes in road half-widths.
const (
	boxWorldW     = 0.28
	missileWorldW = 0.3
	oilWorldW     = 0.4
)

// segView is a segment as projected this frame: its near (1) and far (2)
// edges on screen, and the y below which its sprites are hidden by nearer
// road (a crest).
type segView struct {
	z1                     float32
	x1, y1, w1, x2, y2, w2 float32
	ax, ay, aw             float32 // the near edge before clipping, for its sprites
	clip                   float32
	visible                bool
}

// A sprite to draw after the road, sorted far to near.
type sprite struct {
	z          float32
	tex        *gskit.GSTexture
	u, v, w, h float32 // texture region
	flip       bool
	x, y       float32 // screen, bottom center
	sw, sh     float32 // screen size
	alpha      uint8
	tint       [3]uint8 // vertex color, 0x80 is neutral
	clip       float32  // hidden below this y (a crest in front)
}

func newRenderer(gs gskit.GSGlobal) *renderer {
	r := &renderer{gs: gs, w: float32(gs.Width()), h: float32(gs.Height()), zoom: 1, flashAt: -1, launchAt: -1, ghostAt: -1, coinFlyAt: -1}
	r.makePuff()
	r.makeRing()
	r.makeDot()
	r.sy = r.h / 448
	r.depth = float32(1 / math.Tan(fovDegrees/2*math.Pi/180))
	r.playerZ = cameraHeight * r.depth
	for n := 0; n < drawDistance; n++ {
		d := float64(n) / drawDistance
		r.fog[n] = float32(math.Exp(-d * d * fogDensity))
		r.fade[n] = 1
		if d > 0.66 {
			r.fade[n] = float32((1 - d) / 0.34)
		}
	}
	r.sprites = make([]sprite, 0, 256)
	return r
}

// sortByDepth orders the sprites far to near, a shell sort: the
// standard sort takes an interface and swaps through reflection, which
// allocates on every frame and is slow on the R5900.
func sortByDepth(s []sprite) {
	for gap := len(s) / 2; gap > 0; gap /= 2 {
		for i := gap; i < len(s); i++ {
			v := s[i]
			j := i
			for ; j >= gap && s[j-gap].z < v.z; j -= gap {
				s[j] = s[j-gap]
			}
			s[j] = v
		}
	}
}

// loadBase puts the base set in VRAM after an InitScreen: the effect
// discs and the font.
func (r *renderer) loadBase() {
	for _, tex := range []*gskit.GSTexture{r.puffTex, r.ringTex, r.dotTex} {
		if err := tex.Reupload(r.gs); err != nil {
			panic(err)
		}
	}
	if err := r.font.Reupload(r.gs); err != nil {
		panic(err)
	}
	r.baseMark = gskit.VRAMMark(r.gs)
	debug.Serialf("vram base %d KB\n", r.baseMark/1024)
}

// uploadTrophy puts the trophy in VRAM past the race's textures, for the
// standings screen; loadRace and loadTitle take the room back.
func (r *renderer) uploadTrophy() {
	if r.trophyIn {
		return
	}
	r.upload(r.trophy)
	r.trophyIn = true
	debug.Serialf("vram trophy %d KB free\n", (4096*1024-int(gskit.VRAMMark(r.gs)))/1024)
}

// upload puts a texture in VRAM where the allocator stands.
func (r *renderer) upload(tex *gskit.GSTexture) {
	if err := tex.Reupload(r.gs); err != nil {
		panic(err)
	}
}

// loadRace puts the race set in VRAM after the base set (over whatever
// the title screens had there); the course's textures follow.
func (r *renderer) loadRace() {
	gskit.VRAMRelease(r.gs, r.baseMark)
	r.trophyIn = false
	for _, tex := range r.raceSet {
		r.upload(tex)
	}
	r.vramMark = gskit.VRAMMark(r.gs)
	r.theme = nil
	debug.Serialf("vram race set %d KB\n", r.vramMark/1024)
}

// forView returns a renderer for a second view: the same textures, its
// own effects.
func (r *renderer) forView() *renderer {
	v := *r
	v.sprites = make([]sprite, 0, cap(r.sprites))
	v.sparks, v.bursts, v.puffs, v.booms, v.trails = nil, nil, nil, nil, nil
	v.shields = [8]shieldFX{}
	return &v
}

// shareTheme takes the theme from the renderer that uploaded it.
func (r *renderer) shareTheme(from *renderer) {
	r.theme, r.backdrop, r.scenery, r.colors, r.mapRing = from.theme, from.backdrop, from.scenery, from.colors, from.mapRing
	r.buildMap() // the shape is this view's to draw at its own scale
}

// viewport aims the drawing at view i of a split screen: the window
// offset puts the view's 0,0 at its top, the scissor keeps what it draws
// off the other view.
func (r *renderer) viewport(i int) {
	y := i * int(r.h)
	r.gs.SetOffset(2048*16, (2048+y)*16)
	gskit.SetScissor(r.gs, 0, y, int(r.w)-1, y+int(r.h)-1)
}

// setTheme switches the look: the course's textures replace the previous
// course's in VRAM, and the fogged color tables are rebuilt.
func (r *renderer) setTheme(t *theme) {
	if r.theme != t {
		gskit.VRAMRelease(r.gs, r.vramMark)
		r.trophyIn = false
		for _, tex := range []*gskit.GSTexture{t.backdrop, t.scenery} {
			if err := tex.Reupload(r.gs); err != nil {
				panic(err)
			}
		}
	}
	r.theme = t
	for i := range r.kartLight {
		r.kartLight[i] = [3]float32{}
	}
	r.backdrop = t.backdrop
	r.scenery = t.scenery
	debug.Serialf("vram %d KB free\n", (4096*1024-int(gskit.VRAMMark(r.gs)))/1024)
	for n := 0; n < drawDistance; n++ {
		for i := 0; i < 2; i++ {
			r.colors[n][i][0] = r.fogged(t.ground[i], n)
			r.colors[n][i][1] = r.fogged(t.rumble[i], n)
			r.colors[n][i][2] = r.fogged(t.road[i], n)
			r.colors[n][i][3] = r.fogged(t.lane, n)
			r.colors[n][i][4] = r.fogged(t.rail[i], n)
		}
	}
}

func (r *renderer) fogged(c [3]uint8, n int) uint64 {
	f := r.fog[n]
	fog := r.theme.fog
	mix := func(a, b uint8) uint8 { return uint8(float32(a)*f + float32(b)*(1-f)) }
	return gskit.GS_SETREG_RGBAQ(mix(c[0], fog[0]), mix(c[1], fog[1]), mix(c[2], fog[2]), 0x80, 0)
}

func rgb(c [3]uint8) uint64 { return gskit.GS_SETREG_RGBAQ(c[0], c[1], c[2], 0x80, 0) }

// project maps a world point (x across, y up, z ahead) seen from the
// camera at (camX, camY) to screen x, y and the road half-width in
// pixels there.
func (r *renderer) project(x, y, z, camX float32) (sx, sy, hw float32) {
	scale := r.depth / z
	sx = r.w/2 + scale*(x-camX)*r.w/2*r.zoom
	sy = r.h/2 - scale*(y-r.camY)*r.h/2
	hw = scale * roadWidth * r.w / 2 * r.zoom
	return
}

// split sets the pixel scales for a view of half a 448-line screen:
// square pixels, the scene at half size; or back for a screen of its own.
func (r *renderer) split(on bool) {
	if on {
		r.sy, r.zoom = 1, 0.5
	} else {
		r.sy, r.zoom = 0.5, 1
	}
}

// lampsHeight is the start lights' height on screen.
func (r *renderer) lampsHeight() float32 { return lampScreenW * r.zoom * lampH / lampW * r.sy }

// drawFrame renders the race as seen from kart hero.
func (r *renderer) drawFrame(race *gokart.Race, hero int, frame int) {
	gs := r.gs
	k := &race.Karts[hero]
	r.heroIndex = hero
	t := race.Track
	segs := t.Segments

	camZ := t.Wrap(k.Pos - r.playerZ)
	camX := k.X * roadWidth
	for i := range r.kartAt {
		r.kartAt[i].visible = false
	}
	base := t.Index(camZ)
	basePct := (camZ - float32(base)*gokart.SegmentLength) / gokart.SegmentLength

	// The road's slope ahead pitches the camera: the backdrop sinks on a
	// climb and rises on a descent.
	const pitchAhead = 20 * gokart.SegmentLength
	slope := (t.Height(k.Pos+pitchAhead) - t.Height(k.Pos)) / pitchAhead
	horizon := r.drawSky(segs[t.Index(k.Pos)].Curve, k.Speed/gokart.MaxSpeed, slope)

	// Ground under everything, from the backdrop's foot (which the slope
	// moves) so that no gap opens between them, fading into the fog.
	gskit.PrimSprite(gs, 0, horizon, r.w, r.h, 1, rgb(r.theme.fog))

	// x is the accumulated curve offset at the near edge of each segment,
	// dx its growth per segment.
	x := float32(0)
	dx := -segs[base].Curve * basePct
	for n := 0; n < drawDistance; n++ {
		r.segX[n] = x
		x += dx
		dx += segs[(base+n)%len(segs)].Curve
	}
	r.segX[drawDistance] = x
	r.camY = cameraHeight + t.Height(k.Pos)

	// Each boundary between segments projected once: the far edge of one
	// segment is the near edge of the next. A boundary behind the camera
	// is left alone, and so are the segments that would use it.
	for n := 1; n <= drawDistance; n++ {
		z := float32(base+n)*gokart.SegmentLength - camZ
		r.edgeZ[n] = z
		if z > 1 {
			r.edgeX[n], r.edgeY[n], r.edgeW[n] = r.project(r.segX[n], segs[(base+n)%len(segs)].Y, z, camX)
		}
	}

	// Near to far: the segments from their edges, and which are hidden
	// behind a crest (their far edge would be below the nearest road so far).
	maxy := r.h
	for n := 1; n < drawDistance; n++ {
		sv := &r.segs[n]
		sv.z1 = r.edgeZ[n]
		sv.clip = maxy
		sv.visible = false
		if sv.z1 <= 1 {
			continue
		}
		sv.x1, sv.y1, sv.w1 = r.edgeX[n], r.edgeY[n], r.edgeW[n]
		sv.x2, sv.y2, sv.w2 = r.edgeX[n+1], r.edgeY[n+1], r.edgeW[n+1]
		sv.ax, sv.ay, sv.aw = sv.x1, sv.y1, sv.w1
		if sv.y1 > r.h {
			// Clip the near edge to the bottom of the screen.
			p := (r.h - sv.y2) / (sv.y1 - sv.y2)
			sv.x1, sv.w1, sv.y1 = sv.x2+(sv.x1-sv.x2)*p, sv.w2+(sv.w1-sv.w2)*p, r.h
		}
		if sv.y2 >= maxy || sv.y2 >= sv.y1 {
			continue
		}
		sv.visible = true
		maxy = sv.y2
	}

	// Far to near: the road, then its sprites sorted later.
	r.sprites = r.sprites[:0]
	for n := drawDistance - 1; n >= 1; n-- {
		idx := (base + n) % len(segs)
		sv := &r.segs[n]
		if !sv.visible {
			continue
		}
		x1, y1, w1, x2, y2, w2 := sv.x1, sv.y1, sv.w1, sv.x2, sv.y2, sv.w2
		c := &r.colors[n][idx%2]
		gskit.PrimSprite(gs, 0, y2, r.w, y1, 1, c[0])
		r.strip(x1, y1, w1*1.0, w1*1.15, x2, y2, w2*1.0, w2*1.15, c[1])
		r.strip(x1, y1, -w1*1.0, -w1*1.15, x2, y2, -w2*1.0, -w2*1.15, c[1])
		r.strip(x1, y1, -w1, w1, x2, y2, -w2, w2, c[2])
		if idx%4 < 2 {
			r.strip(x1, y1, -w1*0.02, w1*0.02, x2, y2, -w2*0.02, w2*0.02, c[3])
		}
		rail := float32(gokart.RailX)
		r.strip(x1, y1, w1*rail, w1*(rail+0.04), x2, y2, w2*rail, w2*(rail+0.04), c[4])
		r.strip(x1, y1, -w1*rail, -w1*(rail+0.04), x2, y2, -w2*rail, -w2*(rail+0.04), c[4])
		r.dirt(t, idx, sv, n)
	}
	r.drawPads(t, camZ, camX, frame)
	r.heroTint = [3]uint8{0x80, 0x80, 0x80}
	if r.theme.beam {
		r.drawBeam(t, k, camZ, camX)
		for i := range race.Karts {
			if i == hero {
				continue
			}
			// Ahead, or just behind with its beam reaching past the camera.
			o := &race.Karts[i]
			if dz := t.Wrap(o.Pos - camZ); dz < drawDistance*gokart.SegmentLength || dz > t.Length()-beamFar {
				r.drawBeam(t, o, camZ, camX)
			}
		}
		r.setLights(race, base)
		r.heroTint = r.kartLit(t, hero, k)
	}
	for n := drawDistance - 1; n >= 1; n-- {
		idx := (base + n) % len(segs)
		sv := &r.segs[n]
		if sv.z1 <= 1 {
			continue
		}
		for _, p := range segs[idx].Props {
			if p.Down > race.Tick {
				continue
			}
			d := &r.theme.sprites[p.Kind]
			sx := sv.ax + sv.aw*p.X
			sw := sv.aw * d.worldW
			if p.Scale > 0 {
				sw *= p.Scale
			}
			// A lamp on the right of the road is the same one mirrored,
			// so that its head always leans over the road.
			flip := p.Kind == kindLamp && p.X > 0
			sh := sw * d.h / d.w * r.sy
			if r.addSprite(sv.z1, r.sheet(d.sheet), d.u, d.v, d.w, d.h, flip, sx, sv.ay, sw, sh, r.fade[n]) {
				r.clipLast(sv.clip)
				// The emitters and the gantry keep their own colors.
				if r.theme.beam && p.Kind != kindLamp && p.Kind != kindBoard && p.Kind != kindFinish {
					r.tintLast(propTint(r.lightAt(t, float32(idx)*gokart.SegmentLength+gokart.SegmentLength/2, p.X)))
				}
			}
			if p.Kind == kindLamp {
				r.addGlow(sv.z1, sx, sv.ay, sw, sh, flip, idx, frame, r.fade[n], sv.clip)
			}
		}
	}

	// The other karts, placed by their distance ahead of the camera.
	for i := range race.Karts {
		if i == hero {
			continue
		}
		o := &race.Karts[i]
		dz := t.Wrap(o.Pos - camZ)
		n := int(dz / gokart.SegmentLength)
		if n < 1 || n >= drawDistance {
			continue
		}
		p := dz/gokart.SegmentLength - float32(n)
		cx := r.segX[n] + (r.segX[n+1]-r.segX[n])*p
		sx, sy, hw := r.project(cx+o.X*roadWidth, t.Height(o.Pos), dz, camX)
		if sy > r.h {
			continue
		}
		sw := hw * kartWorldW / roadWidth
		if o.Slow > 0 {
			sw *= 0.75
		}
		fr, flip := kartFrame(o.Steer)
		queued := false
		if o.Bullet > 0 {
			bw := sw * 1.5
			queued = r.addSprite(dz, r.bullet, 0, 0, bulletCell, bulletCell, false, sx, sy+bw*0.1*r.sy, bw, bw*r.sy, r.fade[n])
			if frame%2 == 0 {
				r.trail(o.Pos-150, o.X, frame)
			}
		} else {
			queued = r.addSprite(dz, r.karts[i], float32(fr*kartCell), 0, kartCell, kartCell, flip, sx, sy, sw, sw*r.sy, r.fade[n])
		}
		if queued {
			r.clipLast(r.segs[n].clip)
			if o.Star > 0 {
				r.tintLast(starTint(frame))
			} else if r.theme.beam && o.Bullet == 0 {
				r.tintLast(r.kartLit(t, i, o))
			}
		}
		if i < len(r.kartAt) {
			r.kartAt[i] = kartScreen{x: sx, y: sy, w: sw, visible: true}
		}
		if sc, al, show := r.shieldLook(i, o.Shield, frame); show {
			if r.addSprite(dz-1, r.items, 4*itemCell, 0, itemCell, itemCell, false, sx, sy+sw*0.2*r.sy, sw*1.4*sc, sw*1.4*sc*r.sy, r.fade[n]*0.55*al) {
				r.clipLast(r.segs[n].clip)
			}
		}
	}

	r.addRoadItems(race, camZ, camX, frame)
	r.addBursts(race, camZ, camX, frame)

	// Far to near, with the hero drawn among them at its own depth.
	sortByDepth(r.sprites)
	heroDrawn := false
	for i := range r.sprites {
		if !heroDrawn && r.sprites[i].z < r.playerZ {
			r.drawHero(k, frame)
			heroDrawn = true
		}
		r.drawSprite(&r.sprites[i])
	}
	if !heroDrawn {
		r.drawHero(k, frame)
	}
	r.drawPuffs(frame)
	r.drawSparks(frame)
	r.drawKartBooms(frame)
	r.drawLaunch(frame)
	r.drawGhost(frame)
}

// drawNameTags floats the other karts' names above them, at one of three
// sizes and fading out as they shrink into the distance.
func (r *renderer) drawNameTags(names []string) {
	// The visible karts, sorted by drawn width so the near ones, drawn
	// last, land on top.
	var order [len(r.kartAt)]int
	n := 0
	for i := range r.kartAt {
		if !r.kartAt[i].visible || i == r.heroIndex || i >= len(names) || names[i] == "" {
			continue
		}
		j := n
		for j > 0 && r.kartAt[order[j-1]].w > r.kartAt[i].w {
			order[j] = order[j-1]
			j--
		}
		order[j] = i
		n++
	}
	ref := heroScreenW * r.zoom // the player's own kart at this view's scale
	for j := 0; j < n; j++ {
		at := &r.kartAt[order[j]]
		// The font is sampled nearest, so only whole and half scales.
		var scale, alpha float32
		switch {
		case at.w >= ref/3:
			scale, alpha = 2, 0x50
		case at.w >= ref/5:
			scale, alpha = 1.5, 0x50
		case at.w >= ref/10:
			scale, alpha = 1, 0x50*(at.w-ref/10)/(ref/5-ref/10)
		default:
			continue
		}
		name := names[order[j]]
		tw := r.font.TextWidth(name, scale)
		x := at.x - tw/2
		if x+tw < 0 || x > r.w {
			continue
		}
		// Just over the kart, inside the top of a shield bubble if it has one.
		th := float32(r.font.CharHeight()) * scale * r.sy
		y := at.y - at.w*r.sy*1.08 - th
		a := uint8(alpha)
		// A dark plate under the letters, so they read over sky and
		// asphalt alike; it fades with them.
		pad := 2 * scale
		plate := gskit.GS_SETREG_RGBAQ(0x08, 0x0a, 0x14, uint8(alpha*0.85), 0)
		gskit.PrimSprite(r.gs, x-pad, y-pad*r.sy, x+tw+pad, y+th+pad*r.sy, 4, plate)
		white := gskit.GS_SETREG_RGBAQ(0xFF, 0xFF, 0xFF, a, 0)
		gskit.FontPrintXY(r.gs, r.font, x, y, 4, scale, scale*r.sy, white, name)
	}
}

// roadAt is roadPoint for something painted on the road: it keeps the
// point when it falls below the screen, which the scissor cuts, so that
// a pad does not vanish as the kart drives onto it.
func (r *renderer) roadAt(pos, x, camZ, camX float32, t *gokart.Track) (sx, sy float32, n int, ok bool) {
	dz := t.Wrap(pos - camZ)
	n = int(dz / gokart.SegmentLength)
	if n < 1 || n >= drawDistance {
		return 0, 0, n, false
	}
	p := dz/gokart.SegmentLength - float32(n)
	cx := r.segX[n] + (r.segX[n+1]-r.segX[n])*p
	sx, sy, _ = r.project(cx+x*roadWidth, t.Height(pos), dz, camX)
	return sx, sy, n, true
}

// roadPoint places a world position (pos along the track, x across) seen
// from the camera: screen x, y, the road half-width there, the segment
// distance n, and whether it is in view.
func (r *renderer) roadPoint(pos, x, camZ, camX float32, t *gokart.Track) (sx, sy, hw float32, n int, ok bool) {
	dz := t.Wrap(pos - camZ)
	n = int(dz / gokart.SegmentLength)
	if n < 1 || n >= drawDistance {
		return 0, 0, 0, n, false
	}
	p := dz/gokart.SegmentLength - float32(n)
	cx := r.segX[n] + (r.segX[n+1]-r.segX[n])*p
	sx, sy, hw = r.project(cx+x*roadWidth, t.Height(pos), dz, camX)
	return sx, sy, hw, n, sy <= r.h
}

// dirt draws the construction zone's dirt over segment idx, as drawn
// in sv, fogged like the segment.
func (r *renderer) dirt(t *gokart.Track, idx int, sv *segView, n int) {
	for _, z := range t.Zones {
		if idx < z.From || idx >= z.To {
			continue
		}
		v1 := dirtSize * float32(idx-z.From) / float32(z.To-z.From)
		v2 := dirtSize * float32(idx+1-z.From) / float32(z.To-z.From)
		c := gskit.GS_SETREG_RGBAQ(0x80, 0x80, 0x80, uint8(0x80*r.fog[n]), 0)
		gskit.PrimQuadTexture(r.gs, r.dirtTex,
			sv.x1+sv.w1*z.X0, sv.y1, 0, v1, sv.x1+sv.w1*z.X1, sv.y1, dirtSize, v1,
			sv.x2+sv.w2*z.X0, sv.y2, 0, v2, sv.x2+sv.w2*z.X1, sv.y2, dirtSize, v2, 1, c)
	}
}

// addRoadItems queues the item boxes (spinning and bobbing), missiles and
// oil puddles as sprites.
func (r *renderer) addRoadItems(race *gokart.Race, camZ, camX float32, frame int) {
	t := race.Track
	for i := range race.Boxes {
		b := &race.Boxes[i]
		if b.Respawn > race.Tick {
			continue
		}
		sx, sy, hw, n, ok := r.roadPoint(float32(b.Seg)*gokart.SegmentLength, b.X, camZ, camX, t)
		if !ok {
			continue
		}
		spin := absF(cosF(float32(frame+i*7) * 0.08))
		w := hw * boxWorldW
		bob := hw * 0.03 * sinF(float32(frame+i*5)*0.1)
		if r.addSprite(t.Wrap(float32(b.Seg)*gokart.SegmentLength-camZ), r.road, 0, 0, roadCell, roadCell, false,
			sx, sy-hw*0.08*r.sy-bob*r.sy, w*(0.6+0.4*spin), w*r.sy, r.fade[n]) {
			r.clipLast(r.segs[n].clip)
		}
	}
	for i := range race.Missiles {
		m := &race.Missiles[i]
		sx, sy, hw, n, ok := r.roadPoint(m.Pos, m.X, camZ, camX, t)
		if !ok {
			continue
		}
		w := hw * missileWorldW
		cell := roadMissileBack
		if m.Dir < 0 {
			cell = roadMissileFront
		}
		if r.addSprite(t.Wrap(m.Pos-camZ), r.road, float32(cell*roadCell), 0, roadCell, roadCell, false, sx, sy-hw*0.05*r.sy, w, w*r.sy, r.fade[n]) {
			r.clipLast(r.segs[n].clip)
		}
		if frame%2 == 0 {
			r.trail(m.Pos-m.Dir*80, m.X, frame)
		}
	}
	for i := range race.Oils {
		o := &race.Oils[i]
		sx, sy, hw, n, ok := r.roadPoint(o.Pos, o.X, camZ, camX, t)
		if !ok {
			continue
		}
		w := hw * oilWorldW
		if r.addSprite(t.Wrap(o.Pos-camZ), r.road, roadOil*roadCell, 0, roadCell, roadCell, false, sx, sy, w, w*0.5*r.sy, r.fade[n]) {
			r.clipLast(r.segs[n].clip)
		}
	}
	for i := range race.Fakes {
		f := &race.Fakes[i]
		sx, sy, hw, n, ok := r.roadPoint(f.Pos, f.X, camZ, camX, t)
		if !ok {
			continue
		}
		spin := absF(cosF(float32(frame+i*7) * 0.08))
		w := hw * boxWorldW
		bob := hw * 0.03 * sinF(float32(frame+i*5)*0.1)
		if r.addSprite(t.Wrap(f.Pos-camZ), r.road, roadFakeBox*roadCell, 0, roadCell, roadCell, false,
			sx, sy-hw*0.08*r.sy-bob*r.sy, w*(0.6+0.4*spin), w*r.sy, r.fade[n]) {
			r.clipLast(r.segs[n].clip)
		}
	}
	for i := range race.RoadCoins {
		c := &race.RoadCoins[i]
		if c.Taken {
			continue
		}
		sx, sy, hw, n, ok := r.roadPoint(c.Pos, c.X, camZ, camX, t)
		if !ok {
			continue
		}
		spin := absF(cosF(float32(frame+i*9) * 0.1))
		w := hw * 0.13
		bob := hw * 0.02 * sinF(float32(frame+i*5)*0.12)
		if r.addSprite(t.Wrap(c.Pos-camZ), r.items, cellCoin*itemCell, 0, itemCell, itemCell, false,
			sx, sy-hw*0.04*r.sy-bob*r.sy, w*(0.25+0.75*spin), w*r.sy, r.fade[n]) {
			r.clipLast(r.segs[n].clip)
		}
	}
	for i := range race.Cones {
		c := &race.Cones[i]
		sx, sy, hw, n, ok := r.roadPoint(c.Pos, c.X, camZ, camX, t)
		if !ok {
			continue
		}
		d := &r.theme.sprites[kindCone]
		w := hw * d.worldW
		if r.addSprite(t.Wrap(c.Pos-camZ), r.scenery, d.u, d.v, d.w, d.h, false, sx, sy, w, w*r.sy, r.fade[n]) {
			r.clipLast(r.segs[n].clip)
			if r.theme.beam {
				r.tintLast(propTint(r.lightAt(t, c.Pos, c.X)))
			}
		}
	}
	r.addTrails(race, camZ, camX, frame)
	for i := range race.Bombs {
		b := &race.Bombs[i]
		sx, sy, hw, n, ok := r.roadPoint(b.Pos, b.X, camZ, camX, t)
		if !ok {
			continue
		}
		// The blast area pulses red on the road under the bomb.
		_, yFar, _, _, okFar := r.roadPoint(b.Pos+gokart.BombBlast, b.X, camZ, camX, t)
		_, yNear, _, _, okNear := r.roadPoint(b.Pos-gokart.BombBlast, b.X, camZ, camX, t)
		if !okNear {
			yNear = r.h
		}
		if okFar {
			pulse := 0.5 + 0.5*sinF(float32(frame)*0.25)
			if r.addSprite(t.Wrap(b.Pos-camZ)+1, r.puffTex, 0, 0, puffSize, puffSize, false,
				sx, yNear, hw*2.4, yNear-yFar, r.fade[n]*(0.55+0.45*pulse)) {
				r.clipLast(r.segs[n].clip)
				r.tintLast([3]uint8{0xff, 0x20, 0x20})
			}
		}
		// The bomb swells and reddens as the fuse burns, blinking at the end.
		burn := 1 - float32(b.Fuse)/gokart.BombFuse
		w := hw * boxWorldW * (1 + 0.5*burn)
		if r.addSprite(t.Wrap(b.Pos-camZ), r.road, roadBomb*roadCell, 0, roadCell, roadCell, false, sx, sy, w, w*r.sy, r.fade[n]) {
			r.clipLast(r.segs[n].clip)
			red := uint8(0x80 + 0x7f*burn)
			low := uint8(0x80 - 0x50*burn)
			if b.Fuse < 60 && frame%6 < 3 {
				red, low = 0x80, 0x80
			}
			r.tintLast([3]uint8{red, low, low})
		}
	}
	r.addExplosions(race, camZ, camX, frame)
}

// makePuff builds the smoke texture: a white disc with a soft alpha edge
// (alpha 1 - r² in integer math).
func (r *renderer) makePuff() {
	buf := make([]byte, puffSize*puffSize*4+16)
	off := (16 - int(uintptr(unsafe.Pointer(&buf[0]))%16)) % 16
	r.puffData = buf[off : off+puffSize*puffSize*4]
	const c = puffSize - 1 // the center is at c/2; distances are doubled
	for y := 0; y < puffSize; y++ {
		for x := 0; x < puffSize; x++ {
			dx, dy := 2*x-c, 2*y-c
			d2 := dx*dx + dy*dy // 0 at the center, c*c at the edge
			alpha := 0x80 * (c*c - d2) / (c * c)
			if alpha < 0 {
				alpha = 0
			}
			i := (y*puffSize + x) * 4
			r.puffData[i], r.puffData[i+1], r.puffData[i+2], r.puffData[i+3] = 0xff, 0xff, 0xff, uint8(alpha)
		}
	}
	r.puffTex = gskit.NewTexture(puffSize, puffSize, gskit.GS_PSM_CT32, gskit.GS_FILTER_LINEAR)
	r.puffTex.SetData(r.puffData)
}

// makeRing builds the item slot texture: a light translucent disc with a
// white rim, in integer math.
func (r *renderer) makeRing() {
	buf := make([]byte, puffSize*puffSize*4+16)
	off := (16 - int(uintptr(unsafe.Pointer(&buf[0]))%16)) % 16
	r.ringData = buf[off : off+puffSize*puffSize*4]
	const c = puffSize - 1
	for y := 0; y < puffSize; y++ {
		for x := 0; x < puffSize; x++ {
			dx, dy := 2*x-c, 2*y-c
			d2 := dx*dx + dy*dy
			i := (y*puffSize + x) * 4
			switch {
			case d2 > c*c:
				continue
			case d2 > (c-8)*(c-8):
				r.ringData[i], r.ringData[i+1], r.ringData[i+2], r.ringData[i+3] = 0x30, 0x30, 0x40, 0x80
			default:
				r.ringData[i], r.ringData[i+1], r.ringData[i+2], r.ringData[i+3] = 0xf0, 0xf0, 0xf8, 0x48
			}
		}
	}
	r.ringTex = gskit.NewTexture(puffSize, puffSize, gskit.GS_PSM_CT32, gskit.GS_FILTER_LINEAR)
	r.ringTex.SetData(r.ringData)
}

// burst starts the break-up of box b, on the player's kart if it took it.
func (r *renderer) burst(b int, onHero bool, frame int) {
	r.bursts = append(r.bursts, burstFX{box: b, onHero: onHero, start: frame})
}

// addBursts queues the breaking boxes: the box growing and fading, with
// white shards flying out.
func (r *renderer) addBursts(race *gokart.Race, camZ, camX float32, frame int) {
	t := race.Track
	live := r.bursts[:0]
	for _, fx := range r.bursts {
		age := frame - fx.start
		if age >= burstFrames {
			continue
		}
		live = append(live, fx)
		b := &race.Boxes[fx.box]
		var sx, sy, hw, z float32
		clip := r.h
		fade := float32(1)
		if fx.onHero {
			at := r.kartAt[r.heroIndex]
			sx, sy, hw, z = at.x, at.y-at.w*0.3*r.sy, at.w*0.4/boxWorldW, r.playerZ-1
		} else {
			var n int
			var ok bool
			sx, sy, hw, n, ok = r.roadPoint(float32(b.Seg)*gokart.SegmentLength, b.X, camZ, camX, t)
			if !ok {
				continue
			}
			fade, z, clip = r.fade[n], t.Wrap(float32(b.Seg)*gokart.SegmentLength-camZ), r.segs[n].clip
		}
		p := float32(age) / burstFrames
		w := hw * boxWorldW * (1 + 1.2*p)
		if r.addSprite(z, r.road, 0, 0, roadCell, roadCell, false,
			sx, sy-hw*0.08*r.sy+w*0.6*p*r.sy, w, w*r.sy, fade*(1-p)) && !fx.onHero {
			r.clipLast(clip)
		}
		for j := 0; j < 6; j++ {
			a := float32(j) * 3.14159 / 3
			d := hw * boxWorldW * (0.3 + 1.5*p)
			x := sx + cosF(a)*d
			y := sy - hw*0.2*r.sy - sinF(a)*d*r.sy
			size := hw * 0.02
			if !fx.onHero && y > clip {
				continue // behind a crest
			}
			c := gskit.GS_SETREG_RGBAQ(0xff, 0xff, 0xff, uint8(0x80*(1-p)), 0)
			gskit.PrimSprite(r.gs, x-size, y-size*r.sy, x+size, y+size*r.sy, 3, c)
		}
	}
	r.bursts = live
}

// smoke adds a puff behind kart i, sized to it.
func (r *renderer) smoke(i, frame int) {
	at := r.kartAt[i]
	if !at.visible || len(r.puffs) >= 64 {
		return
	}
	side := float32((frame/3)%3-1) * 0.12
	r.puffs = append(r.puffs, puff{x: at.x + at.w*side, y: at.y - at.w*0.12*r.sy, size: at.w * 0.16, start: frame, drift: side})
}

// drawPuffs draws the smoke: puffs rise from the exhaust, spread, grow
// and fade.
func (r *renderer) drawPuffs(frame int) {
	live := r.puffs[:0]
	for _, p := range r.puffs {
		age := frame - p.start
		if age >= puffFrames {
			continue
		}
		live = append(live, p)
		f := float32(age) / puffFrames
		size := p.size * (0.6 + 1.6*f)
		x := p.x + p.drift*p.size*8*f
		y := p.y - p.size*2*f*r.sy
		v := uint8(0x70 - 0x30*f)
		c := gskit.GS_SETREG_RGBAQ(v, v, v, uint8(0x60*(1-f)), 0)
		gskit.PrimSpriteTexture3D(r.gs, r.puffTex, x-size, y-size*r.sy, 3, 0, 0, x+size, y+size*r.sy, 3, puffSize, puffSize, c)
	}
	r.puffs = live
}

// dust puffs up at a cone that was just knocked.
func (r *renderer) dust(race *gokart.Race, cone int, camZ, camX float32, frame int) {
	c := &race.Cones[cone]
	sx, sy, hw, _, ok := r.roadPoint(c.Pos-gokart.ConeHop/2, c.X, camZ, camX, race.Track)
	if !ok {
		return
	}
	for j := 0; j < 3 && len(r.puffs) < 64; j++ {
		r.puffs = append(r.puffs, puff{x: sx + hw*0.06*float32(j-1), y: sy, size: hw * 0.05, start: frame, drift: float32(j-1) * 0.15})
	}
}

// spark starts an impact burst on kart i.
func (r *renderer) spark(i, frame int) {
	for j := range r.sparks {
		if r.sparks[j].kart == i && frame-r.sparks[j].start < sparkFrames/2 {
			return
		}
	}
	r.sparks = append(r.sparks, sparkFX{kart: i, start: frame})
}

// drawSparks draws the live bursts: bright shards flying out from the
// kart's rear bumper, fading over sparkFrames.
func (r *renderer) drawSparks(frame int) {
	live := r.sparks[:0]
	for _, s := range r.sparks {
		age := frame - s.start
		if age >= sparkFrames {
			continue
		}
		live = append(live, s)
		at := r.kartAt[s.kart]
		if !at.visible {
			continue
		}
		p := float32(age) / sparkFrames
		alpha := uint8(0x80 * (1 - p))
		size := at.w * 0.08
		for j := 0; j < 10; j++ {
			// Directions spread over the upper half, a little random per shard.
			a := (float32(j) + 0.5*float32((s.start+j)%3)) * 3.14159 / 10
			d := at.w * (0.15 + 0.5*p)
			x := at.x + cosF(a)*d
			y := at.y - at.w*0.12*r.sy - sinF(a)*d*r.sy + p*p*at.w*0.4*r.sy
			var c uint64
			if j%2 == 0 {
				c = gskit.GS_SETREG_RGBAQ(0xff, 0xf0, 0x60, alpha, 0)
			} else {
				c = gskit.GS_SETREG_RGBAQ(0xff, 0xff, 0xff, alpha, 0)
			}
			gskit.PrimSprite(r.gs, x-size, y-size*r.sy, x+size, y+size*r.sy, 3, c)
		}
	}
	r.sparks = live
}

// sqrt32 is a square root in single precision, which is what the EE
// does in hardware: a guess from the exponent, then two Newton steps.
// math.Sqrt goes through float64, which the EE has to emulate, and at
// least one call site of it came back with the wrong answer.
func sqrt32(v float32) float32 {
	if v <= 0 {
		return 0
	}
	g := math.Float32frombits(math.Float32bits(v)>>1 + 0x1fc0_0000)
	g = 0.5 * (g + v/g)
	g = 0.5 * (g + v/g)
	return g
}

// hypot32 is the length of (x, y).
func hypot32(x, y float32) float32 { return sqrt32(x*x + y*y) }

// cosF and sinF are the sine table read at an angle in radians: the
// animation phases here need no more than its 256 steps, and float64
// trigonometry is software on the EE, at a hundred and more calls a
// frame with the coins and boxes spinning.
func sinF(a float32) float32 { return sinTable[int(a*(256/(2*math.Pi)))&255] }
func cosF(a float32) float32 { return sinTable[(int(a*(256/(2*math.Pi)))+64)&255] }

// absF is |v|.
func absF(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
}

// strip draws one road band of the segment: from x1+l1..x1+r1 at the near
// edge to x2+l2..x2+r2 at the far edge.
func (r *renderer) strip(x1, y1, l1, r1, x2, y2, l2, r2 float32, color uint64) {
	gskit.PrimQuad(r.gs, x1+l1, y1, x1+r1, y1, x2+l2, y2, x2+r2, y2, 1, color)
}

func (r *renderer) sheet(i int) *gskit.GSTexture {
	if i == 1 {
		return r.finish
	}
	return r.scenery
}

// addSprite queues a sprite and reports whether it went in: a full queue
// drops it, and clipLast and tintLast would then change the one before.
func (r *renderer) addSprite(z float32, tex *gskit.GSTexture, u, v, w, h float32, flip bool, x, y, sw, sh, fog float32) bool {
	if len(r.sprites) == cap(r.sprites) {
		return false
	}
	r.sprites = append(r.sprites, sprite{z: z, tex: tex, u: u, v: v, w: w, h: h, flip: flip,
		x: x, y: y, sw: sw, sh: sh, alpha: uint8(0x80 * fog), tint: [3]uint8{0x80, 0x80, 0x80}, clip: r.h})
	return true
}

// clipLast hides the sprite just added below y.
func (r *renderer) clipLast(y float32) {
	if n := len(r.sprites); n > 0 && y < r.sprites[n-1].clip {
		r.sprites[n-1].clip = y
	}
}

// tintLast colors the sprite just added.
func (r *renderer) tintLast(c [3]uint8) {
	if n := len(r.sprites); n > 0 {
		r.sprites[n-1].tint = c
	}
}

// starTint is the cycling color of a kart with star power.
func starTint(frame int) [3]uint8 {
	colors := [...][3]uint8{{0xff, 0x70, 0x70}, {0xff, 0xff, 0x70}, {0x70, 0xff, 0x70}, {0x70, 0xff, 0xff}, {0x80, 0x80, 0xff}, {0xff, 0x70, 0xff}}
	return colors[frame/3%len(colors)]
}

// drawSprite draws a sprite clipped to the screen (the GS coordinate
// range is small and near sprites can be larger than the screen).
func (r *renderer) drawSprite(s *sprite) {
	x1, y1, x2, y2 := s.x-s.sw/2, s.y-s.sh, s.x+s.sw/2, s.y
	// Half a texel in from the cell's edges, so bilinear sampling does not
	// bleed the neighbouring cell.
	u1, v1, u2, v2 := s.u+0.5, s.v+0.5, s.u+s.w-0.5, s.v+s.h-0.5
	if s.flip {
		u1, u2 = u2, u1
	}
	if x1 >= r.w || x2 <= 0 || y1 >= r.h || y2 <= 0 {
		return
	}
	if x1 < 0 {
		u1 += (u2 - u1) * (0 - x1) / (x2 - x1)
		x1 = 0
	}
	if x2 > r.w {
		u2 -= (u2 - u1) * (x2 - r.w) / (x2 - x1)
		x2 = r.w
	}
	if y1 < 0 {
		v1 += (v2 - v1) * (0 - y1) / (y2 - y1)
		y1 = 0
	}
	if s.clip < r.h && y1 >= s.clip {
		return
	}
	if bottom := min(r.h, s.clip); y2 > bottom {
		v2 -= (v2 - v1) * (y2 - bottom) / (y2 - y1)
		y2 = bottom
	}
	c := gskit.GS_SETREG_RGBAQ(s.tint[0], s.tint[1], s.tint[2], s.alpha, 0)
	gskit.PrimSpriteTexture3D(r.gs, s.tex, x1, y1, 2, u1, v1, x2, y2, 2, u2, v2, c)
}

// kartFrame picks the sheet frame for a steering value; the sheet turns
// left, so right is the mirrored frame.
func kartFrame(steer float32) (frame int, flip bool) {
	flip = steer > 0
	if steer < 0 {
		steer = -steer
	}
	switch {
	case steer < 0.25:
		return 0, false
	case steer < 0.7:
		return 1, flip
	}
	return 2, flip
}

// skyPitch is how far the backdrop moves per unit of road slope, in
// pixels of a 448-line screen.
const skyPitch = 150

// drawSky fills the top half with the backdrop, which scrolls against the
// curve and drops with the slope; above it, the backdrop's top texel row
// is stretched, so the sky continues in exactly its color.
func (r *renderer) drawSky(curve, speedPct, slope float32) float32 {
	r.skyX -= curve * speedPct * 0.8
	for r.skyX < 0 {
		r.skyX += backdropW
	}
	for r.skyX >= backdropW {
		r.skyX -= backdropW
	}
	horizon := r.h/2 + slope*skyPitch*r.zoom*r.sy
	scale := r.w / backdropW * r.zoom
	bh := scale * backdropH * r.sy
	white := gskit.GS_SETREG_RGBAQ(0x80, 0x80, 0x80, 0x80, 0)
	// Tiles from the scroll position to the right edge.
	x, u := float32(0), r.skyX
	for x < r.w {
		x2 := x + (backdropW-u)*scale
		u2 := float32(backdropW)
		if x2 > r.w {
			u2 = u + (r.w-x)/scale
			x2 = r.w
		}
		gskit.PrimSpriteTexture3D(r.gs, r.backdrop, x, 0, 1, u, 0.5, x2, horizon-bh, 1, u2, 0.5, white)
		gskit.PrimSpriteTexture3D(r.gs, r.backdrop, x, horizon-bh, 1, u, 0, x2, horizon, 1, u2, backdropH, white)
		x, u = x2, 0
	}
	return horizon
}

// drawHero draws the player's kart at the bottom, bobbing with speed.
func (r *renderer) drawHero(k *gokart.Kart, frame int) {
	fr, flip := kartFrame(k.Steer)
	bob := float32(0)
	if k.Speed > 0 && frame%6 < 3 {
		bob = 1
	}
	if k.OnGrass() && frame%2 == 0 {
		bob += 2
	}
	sw := float32(heroScreenW) * r.zoom
	if k.Slow > 0 {
		sw *= 0.75
	}
	sh := sw * r.sy
	x := r.w/2 - k.Steer*8
	y := r.h - 12*r.sy + bob*r.sy
	// A soft elliptical shadow: the puff disc, black, squashed.
	gskit.PrimSpriteTexture3D(r.gs, r.puffTex, x-sw*0.46, y-sh*0.16, 2, 0, 0, x+sw*0.46, y+sh*0.06, 2, puffSize, puffSize, colHeroShadow)
	u1, u2 := float32(fr)*heroCell+0.5, float32(fr+1)*heroCell-0.5
	if flip {
		u1, u2 = u2, u1
	}
	tint := [3]uint8{0x80, 0x80, 0x80}
	if k.Bullet == 0 {
		tint = r.heroTint // the rocket carries no night shading
	}
	if k.Star > 0 {
		tint = starTint(frame)
	}
	white := gskit.GS_SETREG_RGBAQ(tint[0], tint[1], tint[2], 0x80, 0)
	if k.Bullet > 0 {
		// The gopher rocket instead of the kart, shaking a little.
		bw := sw * 1.4
		bh := bw * r.sy
		jx := float32(frame%3-1) * 2
		gskit.PrimSpriteTexture3D(r.gs, r.bullet, x-bw/2+jx, y-bh+bh*0.08, 3, 0.5, 0.5, x+bw/2+jx, y+bh*0.08, 3, bulletCell-0.5, bulletCell-0.5, white)
		if r.heroIndex < len(r.kartAt) {
			r.kartAt[r.heroIndex] = kartScreen{x: x, y: y, w: bw, visible: true}
		}
		return
	}
	gskit.PrimSpriteTexture3D(r.gs, r.hero, x-sw/2, y-sh, 3, u1, 0, x+sw/2, y, 3, u2, heroCell, white)
	if r.heroIndex < len(r.kartAt) {
		r.kartAt[r.heroIndex] = kartScreen{x: x, y: y, w: sw, visible: true}
	}
	if sc, al, show := r.shieldLook(r.heroIndex, k.Shield, frame); show {
		r.drawShield(x, y-sh*0.45, sw*0.62*sc, al, frame)
	}
	if k.Boost > 0 {
		r.drawBoost(frame)
	}
}

// drawShield draws the bubble around a kart center, pulsing, at alpha
// (0..1 of its normal translucency).
func (r *renderer) drawShield(cx, cy, size, alpha float32, frame int) {
	size *= 1 + 0.04*sinF(float32(frame)*0.2)
	c := gskit.GS_SETREG_RGBAQ(0x80, 0x80, 0x80, uint8(0x48*alpha), 0)
	gskit.PrimSpriteTexture3D(r.gs, r.items, cx-size, cy-size*r.sy, 3, 4*itemCell, 0,
		cx+size, cy+size*r.sy, 3, 5*itemCell, itemCell, c)
}

// drawBoost draws speed streaks along the sides while boosting.
func (r *renderer) drawBoost(frame int) {
	for i := 0; i < 12; i++ {
		seed := (i*37 + frame/2*17) % 97
		y := r.h*0.3 + r.h*0.7*float32(seed)/97
		l := 30 + float32(seed%5)*12
		side := float32(1)
		if i%2 == 0 {
			side = -1
		}
		x := r.w/2 + side*(r.w*0.32+float32((seed*3)%40))
		c := gskit.GS_SETREG_RGBAQ(0xff, 0xff, 0xff, 0x50, 0)
		gskit.PrimSprite(r.gs, x-l/2, y, x+l/2, y+2*r.sy, 3, c)
	}
}

// drawLamps shows the start lights at the top center, their top edge at
// y: frame 0 off, 1 red, 2 yellow, 3 green.
func (r *renderer) drawLamps(state int, y float32) {
	w := float32(lampScreenW) * r.zoom
	h := r.lampsHeight()
	x := r.w/2 - w/2
	white := gskit.GS_SETREG_RGBAQ(0x80, 0x80, 0x80, 0x80, 0)
	u := float32(state * lampW)
	gskit.PrimSpriteTexture3D(r.gs, r.lamps, x, y, 4, u, 0, x+w, y+h, 4, u+lampW, lampH, white)
}

// rollTicks are the frames left in the roll at which the shown icon
// changes: fast at first, then slowing to land on the item.
var rollTicks = [...]int{46, 44, 42, 40, 38, 36, 34, 32, 30, 28, 25, 22, 19, 15, 10, 5}

// rollCell is the icon shown with rolling frames left of a roll that ends
// on item: each remaining tick steps back one icon through the item kinds,
// so the sequence ends on the item itself.
func rollCell(item, rolling int) int {
	left := 0
	for _, t := range rollTicks {
		if rolling > t {
			left++
		}
	}
	kinds := gokart.ItemCoin // the single items, 1..kinds
	return itemIcons[(item-1+left)%kinds+1]
}

// drawItemSlots draws the item slots at the bottom right: the held item in
// the big circle (with its uses when more than one), the reserve in the
// small one; a rolling slot shows the roll landing on its item.
func (r *renderer) drawItemSlots(k *gokart.Kart, frame int) {
	// The same margin to the right edge (past the reserve) and the bottom.
	const margin, big, small = 11.5, 26, 15
	bx, by := r.w-margin-small-34, r.h-(margin+big)*r.sy
	r.drawSlot(bx, by, big, k.Item, k.Uses, k.Rolling, 2)
	r.drawSlot(bx+34, by-12*r.sy, small, k.Reserve, k.ReserveUses, k.ReserveRolling, 1)
}

// drawSlot draws one circular slot of radius rad centered on (cx, cy);
// the uses badge is at badge times the font, at the lower right, or
// above the circle for the small slot, which sits by the screen's edge.
func (r *renderer) drawSlot(cx, cy, rad float32, item, uses, rolling int, badge float32) {
	white := gskit.GS_SETREG_RGBAQ(0x80, 0x80, 0x80, 0x80, 0)
	gskit.PrimSpriteTexture3D(r.gs, r.ringTex, cx-rad, cy-rad*r.sy, 4, 0, 0, cx+rad, cy+rad*r.sy, 4, puffSize, puffSize, white)
	if item == gokart.ItemNone {
		return
	}
	cell := itemIcons[item]
	if rolling > 0 {
		cell = rollCell(item, rolling)
	}
	u := float32(cell * itemCell)
	ir := rad * 0.68
	gskit.PrimSpriteTexture3D(r.gs, r.items, cx-ir, cy-ir*r.sy, 4, u, 0, cx+ir, cy+ir*r.sy, 4, u+itemCell, itemCell, white)
	if rolling == 0 && uses > 1 {
		text := usesText[clamp(uses, len(usesText)-1)]
		if badge >= 2 {
			hudText(r, cx+rad*0.45, cy+rad*0.5*r.sy, badge, text)
		} else {
			hudText(r, cx-r.font.TextWidth(text, badge)/2, cy-(rad+10)*r.sy, badge, text)
		}
	}
}

// trail leaves a smoke puff at a track position.
func (r *renderer) trail(pos, x float32, frame int) {
	if len(r.trails) < 96 {
		r.trails = append(r.trails, trailFX{pos: pos, x: x, start: frame})
	}
}

// addTrails queues the missile smoke: puffs that grow and fade in place.
func (r *renderer) addTrails(race *gokart.Race, camZ, camX float32, frame int) {
	live := r.trails[:0]
	for _, tr := range r.trails {
		age := frame - tr.start
		if age >= trailFrames {
			continue
		}
		live = append(live, tr)
		sx, sy, hw, n, ok := r.roadPoint(tr.pos, tr.x, camZ, camX, race.Track)
		if !ok {
			continue
		}
		p := float32(age) / trailFrames
		w := hw * 0.12 * (0.5 + p)
		if r.addSprite(race.Track.Wrap(tr.pos-camZ), r.puffTex, 0, 0, puffSize, puffSize, false,
			sx, sy-hw*0.06*r.sy+w*r.sy/2, w, w*r.sy, r.fade[n]*0.7*(1-p)) {
			r.clipLast(r.segs[n].clip)
			r.tintLast([3]uint8{0x60, 0x60, 0x60})
		}
	}
	r.trails = live
}

// explode starts an explosion at a track position.
func (r *renderer) explode(pos, x float32, frame int) {
	r.booms = append(r.booms, boomFX{pos: pos, x: x, kart: -1, start: frame})
}

// explodeOn starts an explosion on kart i.
func (r *renderer) explodeOn(i, frame int) {
	r.booms = append(r.booms, boomFX{kart: i, start: frame})
}

// drawKartBooms draws the explosions bound to karts over everything.
func (r *renderer) drawKartBooms(frame int) {
	for _, b := range r.booms {
		if b.kart < 0 {
			continue
		}
		age := frame - b.start
		at := r.kartAt[b.kart]
		if age >= boomFrames || !at.visible {
			continue
		}
		cell := age * explCells / boomFrames
		w := at.w * (0.7 + 0.5*float32(age)/boomFrames)
		cx, cy := at.x, at.y-at.w*0.3*r.sy
		c := gskit.GS_SETREG_RGBAQ(0x80, 0x80, 0x80, 0x80, 0)
		gskit.PrimSpriteTexture3D(r.gs, r.explosion, cx-w/2, cy-w*r.sy/2, 4, float32(cell*explCell), 0,
			cx+w/2, cy+w*r.sy/2, 4, float32((cell+1)*explCell), explCell, c)
	}
}

// addExplosions queues the explosions in view: three frames of the sheet
// over boomFrames, growing.
func (r *renderer) addExplosions(race *gokart.Race, camZ, camX float32, frame int) {
	live := r.booms[:0]
	for _, b := range r.booms {
		age := frame - b.start
		if age >= boomFrames {
			continue
		}
		live = append(live, b)
		if b.kart >= 0 {
			continue
		}
		sx, sy, hw, n, ok := r.roadPoint(b.pos, b.x, camZ, camX, race.Track)
		if !ok {
			continue
		}
		cell := age * explCells / boomFrames
		w := hw * (0.8 + 0.6*float32(age)/boomFrames)
		if r.addSprite(race.Track.Wrap(b.pos-camZ), r.explosion, float32(cell*explCell), 0, explCell, explCell, false,
			sx, sy+hw*0.05*r.sy, w, w*r.sy, r.fade[n]) {
			r.clipLast(r.segs[n].clip)
		}
	}
	r.booms = live
}

// The lightning strike: a white flash, then, on the hero, a blue-grey
// tint fading to nothing.
const (
	flashFrames         = 2    // frames of white
	flashAlpha          = 0x80 // white at full strength
	distantFade         = 0.3  // the flash of a strike on another kart
	tintFrames          = 30   // frames the tint takes to fade
	tintAlpha           = 0x60
	tintR, tintG, tintB = 0x30, 0x40, 0x60
)

// flash starts the lightning effect: the flash and the tint when the
// hero is struck, the flash alone otherwise.
func (r *renderer) flash(hero bool, frame int) {
	if r.flashAt < 0 || hero {
		r.flashAt, r.flashHero = frame, hero
	}
}

// drawFlash draws the white flash, then the tint fading out.
func (r *renderer) drawFlash(frame int) {
	if r.flashAt < 0 {
		return
	}
	age := frame - r.flashAt
	life := flashFrames
	if r.flashHero {
		life += tintFrames
	}
	if age >= life {
		r.flashAt = -1
		return
	}
	if age < flashFrames {
		a := float32(flashAlpha)
		if !r.flashHero {
			a *= distantFade
		}
		gskit.PrimSprite(r.gs, 0, 0, r.w, r.h, 5, gskit.GS_SETREG_RGBAQ(0xff, 0xff, 0xff, uint8(a), 0))
		return
	}
	a := float32(tintAlpha) * (1 - float32(age-flashFrames)/tintFrames)
	gskit.PrimSprite(r.gs, 0, 0, r.w, r.h, 5, gskit.GS_SETREG_RGBAQ(tintR, tintG, tintB, uint8(a), 0))
}

// drawInk covers the screen with splats while the hero is inked: they
// grow in fast, drip slowly, and fade at the end.
func (r *renderer) drawInk(inked, frame int) {
	if inked <= 0 {
		return
	}
	age := gokart.InkFrames - inked
	spots := [...][3]float32{{0.2, 0.3, 0.55}, {0.72, 0.25, 0.5}, {0.5, 0.62, 0.6}, {0.88, 0.7, 0.4}}
	for i, sp := range spots {
		grow := float32(age-i*3) / 10
		if grow < 0 {
			continue
		}
		if grow > 1 {
			grow = 1
		}
		alpha := float32(1)
		if inked < 40 {
			alpha = float32(inked) / 40
		}
		size := r.w * sp[2] * 0.27 * grow * r.zoom
		x := r.w * sp[0]
		y := r.h*sp[1] + float32(age)*0.15*r.sy*float32(i%3+1)
		c := gskit.GS_SETREG_RGBAQ(0x80, 0x80, 0x80, uint8(0x80*alpha), 0)
		gskit.PrimSpriteTexture3D(r.gs, r.ink, x-size, y-size*r.sy, 5, 0, 0, x+size, y+size*r.sy, 5, inkSize, inkSize, c)
	}
}

// rearLaunch starts the rear missile effect on the hero.
func (r *renderer) rearLaunch(frame int) { r.launchAt = frame }

// drawLaunch shows the rear missile leaving toward the camera: it grows
// from the kart's rear and drops off the bottom of the screen.
func (r *renderer) drawLaunch(frame int) {
	if r.launchAt < 0 {
		return
	}
	age := frame - r.launchAt
	const life = 14
	if age >= life {
		r.launchAt = -1
		return
	}
	at := r.kartAt[r.heroIndex]
	p := float32(age) / life
	w := at.w * (0.3 + 1.4*p*p)
	x := at.x + at.w*0.1
	y := at.y - at.w*0.12*r.sy + p*p*r.h*0.6
	c := gskit.GS_SETREG_RGBAQ(0x80, 0x80, 0x80, 0x80, 0)
	gskit.PrimSpriteTexture3D(r.gs, r.road, x-w/2, y-w*r.sy/2, 3, roadMissileFront*roadCell, 0,
		x+w/2, y+w*r.sy/2, 3, (roadMissileFront+1)*roadCell, roadCell, c)
}

// ghost starts the steal effect: the ghost rising from the hero to the
// item slot with the loot, or leaving the slot with the hero's item.
func (r *renderer) ghost(gain bool, frame int) { r.ghostAt, r.ghostGain = frame, gain }

// drawGhost draws the ghost flying between the hero and the item slot.
func (r *renderer) drawGhost(frame int) {
	if r.ghostAt < 0 {
		return
	}
	age := frame - r.ghostAt
	const life = 30
	if age >= life {
		r.ghostAt = -1
		return
	}
	p := float32(age) / life
	if !r.ghostGain {
		p = 1 - p
	}
	at := r.kartAt[r.heroIndex]
	x := at.x + (r.w/2-at.x)*p
	y := at.y - at.w*0.6*r.sy + (30*r.sy-(at.y-at.w*0.6*r.sy))*p
	size := float32(28)
	c := gskit.GS_SETREG_RGBAQ(0x80, 0x80, 0x80, 0x70, 0)
	gskit.PrimSpriteTexture3D(r.gs, r.items, x-size, y-size*r.sy, 5, cellGhost*itemCell, 0,
		x+size, y+size*r.sy, 5, (cellGhost+1)*itemCell, itemCell, c)
}

// coinFly starts a coin flying from the hero to the counter.
func (r *renderer) coinFly(frame int) { r.coinFlyAt = frame }

// drawCoinFly draws the coin on its way from the kart to the counter.
func (r *renderer) drawCoinFly(frame int) {
	if r.coinFlyAt < 0 {
		return
	}
	age := frame - r.coinFlyAt
	const life = 24
	if age >= life {
		r.coinFlyAt = -1
		return
	}
	p := float32(age) / life
	p = p * p
	at := r.kartAt[r.heroIndex]
	x0, y0 := at.x, at.y-at.w*0.5*r.sy
	x1, y1 := float32(20), 64*r.sy
	x, y := x0+(x1-x0)*p, y0+(y1-y0)*p
	// From a quarter of the kart to the counter's size.
	size := 22*r.zoom + (12-22*r.zoom)*p
	white := gskit.GS_SETREG_RGBAQ(0x80, 0x80, 0x80, 0x80, 0)
	u := float32(cellCoin*itemCell) + 0.5
	gskit.PrimSpriteTexture3D(r.gs, r.items, x-size, y-size*r.sy, 5, u, 0.5, x+size, y+size*r.sy, 5, u+itemCell-1, itemCell-0.5, white)
}

// drawCoins shows the coin count under the position, with a pixel coin
// (two font glyphs: a dark rim and a bright face); it pops for a moment
// after a pickup.
func (r *renderer) drawCoins(coins int, since int, frame int) {
	scale := float32(2)
	x, y := float32(12), 56*r.sy
	if age := frame - since; since >= 0 && age < 12 {
		scale += 0.6 * float32(12-age) / 12
	}
	rim := gskit.GS_SETREG_RGBAQ(0xa0, 0x70, 0x10, 0x80, 0)
	face := gskit.GS_SETREG_RGBAQ(0xff, 0xd0, 0x30, 0x80, 0)
	shadow := gskit.GS_SETREG_RGBAQ(0, 0, 0, 0x80, 0)
	gskit.FontPrintXY(r.gs, r.font, x+scale, y+scale*r.sy, 4, scale, scale*r.sy, shadow, "\x01")
	gskit.FontPrintXY(r.gs, r.font, x, y, 4, scale, scale*r.sy, rim, "\x01")
	gskit.FontPrintXY(r.gs, r.font, x, y, 4, scale, scale*r.sy, face, "\x02")
	hudText(r, x+8*scale+6, y, 2, countText[clamp(coins, len(countText)-1)])
}

// Pads on the road: chevrons painted along them, green and pointing
// away on a boost pad, red and pointing back at the driver on a slow
// patch. They are drawn from flat quads, with a dark edge under the
// color so that they read on grey asphalt.
const (
	// The road's perspective flattens distance far more than width, so a
	// chevron takes several times more depth than width to read as an
	// arrow on screen.
	padTip   = 700  // world units from a chevron's base to its point
	padThick = 240  // and across its arms
	padGap   = 1300 // between one row of chevrons and the next
	padEdge  = 45   // the dark edge around an arm
	padJoin  = 0.0  // the arms meet at the point; any overlap crosses into an X
	// A chevron pointing back has its point nearer the camera, where the
	// same length of road covers about twice the screen: the slow ones
	// take this much of the depth to look the size of the boost ones.
	padBack   = 0.6
	padGrow   = 0.13  // the dark edge runs this much past each end of an arm
	padEdgeTo = 14000 // world units within which the dark edge is drawn
	padWidth  = 0.33  // road half-widths of the pad each chevron takes
	padFill   = 0.7   // the share of that the chevron itself is, the rest a gap
	shineSpan = 2200  // world units the shine lights on either side
	shineTime = 70    // frames it takes to run the length of a pad
)

var (
	colPadBoost = [3]uint8{0x40, 0xf0, 0x50}
	colPadSlow  = [3]uint8{0xf4, 0x40, 0x30}
)

// drawPads paints the pads of the track in view: rows of chevrons half
// a lane wide, with a shine running along the pad the way they point.
func (r *renderer) drawPads(t *gokart.Track, camZ, camX float32, frame int) {
	for i := range t.Pads {
		p := &t.Pads[i]
		tip := float32(padTip)
		color := colPadBoost
		if p.Slow {
			tip, color = -tip*padBack, colPadSlow
		}
		// The chevrons divide the pad's width evenly, about padWidth each.
		across := int((p.X1-p.X0)/padWidth + 0.5)
		if across < 1 {
			across = 1
		}
		w := (p.X1 - p.X0) / float32(across)
		start := float32(p.From) * gokart.SegmentLength
		length := float32(p.To-p.From) * gokart.SegmentLength
		// Behind the camera or past the draw distance: the chevrons
		// reach margin before the first row and past the last.
		margin := absF(tip)*(1+padGrow) + padEdge + padThick
		if d := t.Wrap(start - margin - camZ); d > drawDistance*gokart.SegmentLength && d+length+2*margin < t.Length() {
			continue
		}
		shine := float32(frame%shineTime)/shineTime*(length+2*shineSpan) - shineSpan
		for pos := start; pos < start+length; pos += padGap {
			d := pos - start
			if p.Slow {
				d = length - d
			}
			bright := float32(0.85)
			if k := 1 - abs(d-shine)/shineSpan; k > 0 {
				bright += 0.6 * k * k
			}
			for j := 0; j < across; j++ {
				// The chevron sits in the middle of its share, with a
				// gap to the next one.
				xc := p.X0 + w*(float32(j)+0.5)
				x0 := xc - w*padFill/2
				w := w * padFill
				// The arms run a little past the point, so that the
				// dark edge of one does not show through the other.
				join := w * padJoin
				dark := gskit.GS_SETREG_RGBAQ(0x10, 0x10, 0x18, 0x60, 0)
				lit := gskit.GS_SETREG_RGBAQ(scale8(color[0], bright), scale8(color[1], bright), scale8(color[2], bright), 0x74, 0)
				// The dark arms first, longer at the outer end and
				// thicker, so the color that follows leaves an edge; far
				// off the edge would be as wide as the chevron itself
				// and turn it into a speck, so the color alone carries.
				if t.Wrap(pos-camZ) < padEdgeTo {
					r.padArmEdged(t, camZ, camX, pos, x0, xc+join, tip, padEdge, padGrow, dark)
					r.padArmEdged(t, camZ, camX, pos, x0+w, xc-join, tip, padEdge, padGrow, dark)
				}
				r.padArmEdged(t, camZ, camX, pos, x0, xc+join, tip, 0, 0, lit)
				r.padArmEdged(t, camZ, camX, pos, x0+w, xc-join, tip, 0, 0, lit)
			}
		}
	}
}

// scale8 brightens a color channel, up to white.
func scale8(v uint8, f float32) uint8 {
	x := float32(v) * f
	if x > 255 {
		return 255
	}
	return uint8(x)
}

func abs(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
}

// padArmEdged draws an arm from x to xc with its base at pos, thickened
// by edge on both sides and lengthened by grow (a share of its length)
// past its outer end only: past the point it would stick out of the
// chevron and break it.
func (r *renderer) padArmEdged(t *gokart.Track, camZ, camX, pos, x, xc, tip, edge, grow float32, c uint64) {
	d := (xc - x) * grow
	r.padArm(t, camZ, camX, pos-edge-grow*tip, x-d, xc, tip*(1+grow), padThick+2*edge, c)
}

// padArm draws one arm of a chevron: a band of the road from (pos, x)
// at the edge to (pos+tip, xc) at the middle, thick units long. It is
// drawn in pieces, the road's perspective being too strong for one quad
// to follow it near the camera.
func (r *renderer) padArm(t *gokart.Track, camZ, camX, pos, x, xc, tip, thick float32, c uint64) {
	const pieces = 4
	for i := 0; i < pieces; i++ {
		p0 := float32(i) / pieces
		p1 := float32(i+1) / pieces
		a0, x0 := pos+tip*p0, x+(xc-x)*p0
		a1, x1 := pos+tip*p1, x+(xc-x)*p1
		sx1, sy1, n1, ok1 := r.roadAt(a0, x0, camZ, camX, t)
		sx2, sy2, _, ok2 := r.roadAt(a0+thick, x0, camZ, camX, t)
		sx3, sy3, n3, ok3 := r.roadAt(a1, x1, camZ, camX, t)
		sx4, sy4, _, ok4 := r.roadAt(a1+thick, x1, camZ, camX, t)
		if !ok1 || !ok2 || !ok3 || !ok4 {
			continue
		}
		// Behind a crest: the road that hides it was drawn already. An
		// arm's base sits on a segment's near edge, which is the clip
		// itself, so it takes a pixel of slack.
		if sy1 > r.segs[n1].clip+1 || sy3 > r.segs[n3].clip+1 {
			continue
		}
		gskit.PrimQuad(r.gs, sx1, sy1, sx2, sy2, sx3, sy3, sx4, sy4, 1, c)
	}
}

// The headlights: a cone of light the kart throws down the road at
// night, swinging with the steering. It is drawn as a strip of the road
// in slices, brightest just ahead of the kart and fading out.
const (
	beamNear  = 150  // world units ahead of the kart the light begins
	beamFar   = 5200 // and ends
	beamSlice = 8    // pieces it is drawn in
	beamWide  = 0.05 // half-widths across at the kart, where the lamps are
	beamSpan  = 0.92 // and how much wider it grows by beamFar
	beamSwing = 0.55 // half-widths the far end swings at full steer
	beamAlpha = 0x4c // the light at its brightest, in the middle
)

// A beamEdge is one slice's edge across the beam: its left, middle and
// right on screen, the segment it is on, and how bright it is.
type beamEdge struct {
	lx, ly, cx, cy, rx, ry float32
	n                      int
	a                      uint8
	ok                     bool
}

// beamAt projects edge i of beamSlice of the beam ahead of kart k.
func (r *renderer) beamAt(t *gokart.Track, k *gokart.Kart, camZ, camX float32, i int) (e beamEdge) {
	p := float32(i) / beamSlice
	d := k.Pos + beamNear + (beamFar-beamNear)*p
	x := k.X + k.Steer*beamSwing*p
	hw := beamWide + beamSpan*p
	// The three points share a depth: the middle is projected and the
	// edges are hw road half-widths either side of it, in pixels.
	sx, sy, pw, n, _ := r.roadPoint(d, x, camZ, camX, t)
	e.cx, e.cy, e.n = sx, sy, n
	e.lx, e.ly = sx-pw*hw, sy
	e.rx, e.ry = sx+pw*hw, sy
	// The light falls away down the road, not just at its edges.
	e.a = uint8(beamAlpha * (1 - p) * (1 - p))
	e.ok = n >= 1 && n < drawDistance
	return e
}

// drawBeam lights the road in front of kart k. Each slice is drawn in
// two halves, dark at the outer edge and bright in the middle, so the
// light has no hard side.
func (r *renderer) drawBeam(t *gokart.Track, k *gokart.Kart, camZ, camX float32) {
	clear := gskit.GS_SETREG_RGBAQ(0xff, 0xe8, 0xaa, 0, 0)
	prev := r.beamAt(t, k, camZ, camX, 0)
	for i := 1; i <= beamSlice; i++ {
		e := r.beamAt(t, k, camZ, camX, i)
		if prev.ok && e.ok && prev.ly <= r.segs[prev.n].clip+1 && e.ly <= r.segs[e.n].clip+1 {
			a := gskit.GS_SETREG_RGBAQ(0xff, 0xe8, 0xaa, prev.a, 0)
			b := gskit.GS_SETREG_RGBAQ(0xff, 0xe8, 0xaa, e.a, 0)
			gskit.PrimQuadGouraud(r.gs, prev.lx, prev.ly, prev.cx, prev.cy, e.lx, e.ly, e.cx, e.cy, 1, clear, a, clear, b)
			gskit.PrimQuadGouraud(r.gs, prev.cx, prev.cy, prev.rx, prev.ry, e.cx, e.cy, e.rx, e.ry, 1, a, clear, b, clear)
		}
		prev = e
	}
}

// The lamp's own light: a warm disc over its head, breathing slowly and
// out of step with the next lamp's.
const (
	glowSize  = 0.20  // of the lamp sprite's width
	glowUp    = 0.804 // up the sprite, where the head is (measured in the sheet)
	glowSide  = 0.023 // and across, the head leaning over the road
	glowAlpha = 0.5   // of the sprite's own fade
)

// addGlow queues the halo of a lamp drawn at (sx, ay) of size sw by sh.
func (r *renderer) addGlow(z, sx, ay, sw, sh float32, flip bool, seg, frame int, fade, clip float32) {
	side := float32(glowSide)
	if flip {
		side = -side
	}
	// Each lamp breathes on its own phase, a slow pulse with a shorter
	// one over it, so the line of them never blinks together.
	wave := 0.82 + 0.12*sinTable[(frame*2+seg*37)&255] + 0.06*sinTable[(frame*5+seg*91)&255]
	g := sw * glowSize * wave
	if r.addSprite(z-1, r.puffTex, 0, 0, puffSize, puffSize, false,
		sx+sw*side, ay-sh*glowUp+g*r.sy, 2*g, 2*g*r.sy, fade*glowAlpha*wave) {
		r.tintLast([3]uint8{0xff, 0xd8, 0x80})
		r.clipLast(clip)
	}
}

// The lights that fall on the karts and the scenery at night: one cone
// down the road per kart, one pool under each street lamp.
const (
	lampReach = 6 * gokart.SegmentLength // world units a lamp's pool reaches along the road
	lampSide  = 2.2                      // and across it, in road half-widths
	lampPower = 0.9                      // its light at the lamp's foot
	lampBack  = 8                        // segments behind the camera lamps are still collected from
	kartLit   = 0x90                     // the tint of a kart in full light
	lightWide = 0.35                     // half-widths the light reaches across at the kart, wider than the drawn beam
	lightEase = 0.2                      // the share of the way a kart's light moves toward this frame's value
)

// A light is a kart's headlights (cone, swinging with steer) or a lamp's
// pool, at a track position and a lateral offset.
type light struct {
	pos, x, steer float32
	cone          bool
	color         [3]float32
}

// setLights rebuilds the frame's light list: every kart's headlights,
// then the street lamps from just behind the camera to the draw distance.
func (r *renderer) setLights(race *gokart.Race, base int) {
	segs := race.Track.Segments
	r.nLights = 0
	for i := range race.Karts {
		if r.nLights == len(r.lights) {
			return
		}
		o := &race.Karts[i]
		r.lights[r.nLights] = light{pos: o.Pos, x: o.X, steer: o.Steer, cone: true,
			color: [3]float32{0xff / 255.0, 0xe8 / 255.0, 0xaa / 255.0}}
		r.nLights++
	}
	for n := -lampBack; n < drawDistance; n++ {
		idx := (base + n + len(segs)) % len(segs)
		for _, p := range segs[idx].Props {
			if p.Kind != kindLamp {
				continue
			}
			if r.nLights == len(r.lights) {
				return
			}
			r.lights[r.nLights] = light{pos: float32(idx) * gokart.SegmentLength, x: p.X,
				color: [3]float32{0xff / 255.0, 0xd8 / 255.0, 0x80 / 255.0}}
			r.nLights++
		}
	}
}

// lightAt sums the light reaching (pos, x): a cone falls off down the
// road and across itself, a pool falls off around its lamp. Each channel
// stops at 1.
func (r *renderer) lightAt(t *gokart.Track, pos, x float32) (l [3]float32) {
	for i := 0; i < r.nLights; i++ {
		lt := &r.lights[i]
		d := t.Wrap(pos - lt.pos)
		var f float32
		if lt.cone {
			if d < beamNear || d > beamFar {
				continue
			}
			p := (d - beamNear) / (beamFar - beamNear)
			u := absF(x-(lt.x+lt.steer*beamSwing*p)) / (lightWide + beamSpan*p)
			if u >= 1 {
				continue
			}
			f = (1 - p) * (1 - u*u)
		} else {
			if d > t.Length()/2 {
				d -= t.Length()
			}
			d /= lampReach
			side := (x - lt.x) / lampSide
			f = lampPower * (1 - d*d - side*side)
			if f <= 0 {
				continue
			}
		}
		for c := 0; c < 3; c++ {
			l[c] += f * lt.color[c]
			if l[c] > 1 {
				l[c] = 1
			}
		}
	}
	return l
}

// clamp8 is a color channel from a value that may run past either end.
func clamp8(v float32) uint8 {
	if v <= 0 {
		return 0
	}
	if v >= 255 {
		return 255
	}
	return uint8(v)
}

// kartTint shades a kart by the light on it: the theme's dark in the
// night, back to neutral in full light. The sheets are daylight art.
func (r *renderer) kartTint(l [3]float32) (c [3]uint8) {
	d := r.theme.dark
	for i := 0; i < 3; i++ {
		c[i] = clamp8(float32(d[i]) + (kartLit-float32(d[i]))*l[i])
	}
	return c
}

// kartLit is the tint for kart i: the light reaching it, eased toward
// this frame's value, shaded by kartTint.
func (r *renderer) kartLit(t *gokart.Track, i int, k *gokart.Kart) [3]uint8 {
	l := r.lightAt(t, k.Pos, k.X)
	if i < len(r.kartLight) {
		for c := 0; c < 3; c++ {
			r.kartLight[i][c] += (l[c] - r.kartLight[i][c]) * lightEase
		}
		l = r.kartLight[i]
	}
	return r.kartTint(l)
}

// propTint brightens a prop by the light on it, up to twice its own
// color. The night sheet is painted dark.
func propTint(l [3]float32) (c [3]uint8) {
	for i := 0; i < 3; i++ {
		c[i] = clamp8(0x80 + 0x7f*l[i])
	}
	return c
}
