package main

import (
	"math"

	"ps2go/lib/gokart"
	"ps2go/lib/gskit"
)

// The minimap: the course as a stadium-shaped loop at the top right
// (the track is one-dimensional, so the loop is a symbol of it), the
// karts as dots along it by their distance around the track, nudged
// across it by their lane.
const (
	mapW      = 64 // the loop's width, pixels
	mapH      = 36 // and height
	mapPoints = 48 // the loop's line segments
	mapRight  = 12 // from the right edge
	mapTop    = 10 // from the top
	mapLane   = 2  // pixels across the loop per road half-width
)

// The kart colors on the map, in the order of the sheets.
var kartRGB = [numColors][3]uint8{{0xf0, 0x30, 0x30}, {0x30, 0xd8, 0x40}, {0xf8, 0xe0, 0x30}, {0xf8, 0x90, 0x20}, {0xf8, 0x60, 0xc8}}

// mapRing is the loop in pixels around its center (y as on a 448-line
// screen), one point per segment, starting at the bottom middle and
// going right: the way around is clockwise as seen on screen.
var mapRing = func() (ring [mapPoints][2]float32) {
	const r = mapH / 2.0
	const l = mapW/2.0 - r
	const p = 4*l + 2*math.Pi*r
	for i := range ring {
		d := p * float64(i) / mapPoints
		var x, y float64
		switch {
		case d < l:
			x, y = d, r
		case d < l+math.Pi*r:
			a := (d - l) / r
			x, y = l+r*math.Sin(a), r*math.Cos(a)
		case d < 3*l+math.Pi*r:
			x, y = l-(d-l-math.Pi*r), -r
		case d < 3*l+2*math.Pi*r:
			a := (d - 3*l - math.Pi*r) / r
			x, y = -l-r*math.Sin(a), -r*math.Cos(a)
		default:
			x, y = -l+(d-3*l-2*math.Pi*r), r
		}
		ring[i] = [2]float32{float32(x), float32(y)}
	}
	return
}()

// mapPoint is the point of the loop at t (0..1 of the way around) and
// the unit normal there, pointing outward.
func mapPoint(t float32) (x, y, nx, ny float32) {
	f := t * mapPoints
	i := int(f)
	if i < 0 {
		i = 0
	}
	i %= mapPoints
	a, b := mapRing[i], mapRing[(i+1)%mapPoints]
	p := f - float32(i)
	x, y = a[0]+(b[0]-a[0])*p, a[1]+(b[1]-a[1])*p
	dx, dy := b[0]-a[0], b[1]-a[1]
	l := float32(math.Sqrt(float64(dx*dx + dy*dy)))
	// Clockwise on screen (y down): the outward normal is on the left of
	// the direction of travel.
	nx, ny = dy/l, -dx/l
	return
}

// drawMinimap draws the loop and the karts on it, the view's own kart
// on top.
func (r *renderer) drawMinimap(race *gokart.Race, hero int) {
	cx := r.w - mapRight - mapW/2
	cy := float32(mapTop + mapH/2)
	dark := gskit.GS_SETREG_RGBAQ(0x10, 0x10, 0x18, 0x70, 0)
	light := gskit.GS_SETREG_RGBAQ(0xe8, 0xe8, 0xf0, 0x80, 0)
	for pass, w := range [2]float32{3.5, 1.5} {
		c := dark
		if pass == 1 {
			c = light
		}
		for i := 0; i < mapPoints; i++ {
			a, b := mapRing[i], mapRing[(i+1)%mapPoints]
			r.mapLine(cx+a[0], cy+a[1], cx+b[0], cy+b[1], w, c)
		}
	}
	// The start line across the loop.
	x, y, nx, ny := mapPoint(0)
	r.mapLine(cx+x+nx*4, cy+y+ny*4, cx+x-nx*4, cy+y-ny*4, 2, light)
	for i := range race.Karts {
		if i != hero {
			r.mapDot(race, i, cx, cy, 3, false)
		}
	}
	r.mapDot(race, hero, cx, cy, 4, true)
}

// mapDot draws kart i on the loop: a square of half-size s in its
// color with a dark rim, a white one for the view's own kart.
func (r *renderer) mapDot(race *gokart.Race, i int, cx, cy, s float32, own bool) {
	k := &race.Karts[i]
	x, y, nx, ny := mapPoint(race.Track.Wrap(k.Pos) / race.Track.Length())
	x, y = cx+x+nx*k.X*mapLane, cy+y+ny*k.X*mapLane
	rim := gskit.GS_SETREG_RGBAQ(0x10, 0x10, 0x18, 0x80, 0)
	if own {
		rim = gskit.GS_SETREG_RGBAQ(0xff, 0xff, 0xff, 0x80, 0)
	}
	c := kartRGB[k.Color%numColors]
	gskit.PrimSprite(r.gs, x-s-1, (y-s-1)*r.sy, x+s+1, (y+s+1)*r.sy, 4, rim)
	gskit.PrimSprite(r.gs, x-s, (y-s)*r.sy, x+s, (y+s)*r.sy, 4, gskit.GS_SETREG_RGBAQ(c[0], c[1], c[2], 0x80, 0))
}

// mapLine draws a line of width w between two points given as on a
// 448-line screen, scaled to the view's rows.
func (r *renderer) mapLine(x1, y1, x2, y2, w float32, c uint64) {
	dx, dy := x2-x1, y2-y1
	l := float32(math.Sqrt(float64(dx*dx + dy*dy)))
	if l == 0 {
		return
	}
	nx, ny := -dy/l*w/2, dx/l*w/2
	gskit.PrimQuad(r.gs, x1+nx, (y1+ny)*r.sy, x1-nx, (y1-ny)*r.sy, x2+nx, (y2+ny)*r.sy, x2-nx, (y2-ny)*r.sy, 4, c)
}
