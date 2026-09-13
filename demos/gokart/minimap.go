package main

import (
	"math"

	"ps2go/lib/gokart"
	"ps2go/lib/gskit"
)

// The minimap: the course seen from above (Track.Shape) at the top
// right, fitted into a small box with the line at the bottom heading
// up, the karts as dots along it by their distance around the track,
// nudged across it by their lane.
const (
	mapW      = 96 // the box's width, pixels
	mapH      = 60 // and height
	mapPoints = 64 // the shape's line segments
	mapRight  = 12 // from the right edge
	mapTop    = 10 // from the top
	mapLane   = 2  // pixels across the loop per road half-width
)

// The kart colors on the map, in the order of the sheets.
var kartRGB = [numColors][3]uint8{{0xf0, 0x30, 0x30}, {0x30, 0xd8, 0x40}, {0xf8, 0xe0, 0x30}, {0xf8, 0x90, 0x20}, {0xf8, 0x60, 0xc8}}

// setMap takes the course's shape: mapPoints points of it, evenly
// spaced along the track, scaled to fit the box and centered in it (y
// as on a 448-line screen).
func (r *renderer) setMap(t *gokart.Track) {
	shape := t.Shape()
	n := len(shape)
	minX, maxX, minY, maxY := shape[0].X, shape[0].X, shape[0].Y, shape[0].Y
	for _, p := range shape {
		minX, maxX = min(minX, p.X), max(maxX, p.X)
		minY, maxY = min(minY, p.Y), max(maxY, p.Y)
	}
	// Room for the line's width and the dots inside the box.
	const inset = 5
	scale := min((mapW-2*inset)/max(maxX-minX, 1), (mapH-2*inset)/max(maxY-minY, 1))
	cx, cy := (minX+maxX)/2, (minY+maxY)/2
	for i := range r.mapRing {
		p := shape[i*n/mapPoints]
		r.mapRing[i] = [2]float32{(p.X - cx) * scale, (p.Y - cy) * scale}
	}
}

// mapPoint is the point of the loop at t (0..1 of the way around) and
// the unit vector to the right of the way there, as the road's X.
func (r *renderer) mapPoint(t float32) (x, y, rx, ry float32) {
	f := t * mapPoints
	i := int(f)
	if i < 0 {
		i = 0
	}
	i %= mapPoints
	a, b := r.mapRing[i], r.mapRing[(i+1)%mapPoints]
	p := f - float32(i)
	x, y = a[0]+(b[0]-a[0])*p, a[1]+(b[1]-a[1])*p
	dx, dy := b[0]-a[0], b[1]-a[1]
	l := float32(math.Sqrt(float64(dx*dx + dy*dy)))
	if l == 0 {
		return x, y, 0, 0
	}
	rx, ry = -dy/l, dx/l
	return
}

// drawMinimap draws the loop and the karts on it, the view's own kart
// on top.
func (r *renderer) drawMinimap(race *gokart.Race, hero int) {
	cx := r.w - mapRight - mapW/2
	cy := float32(mapTop + mapH/2)
	// A faint backing, so the loop reads over clouds and rocks.
	gskit.PrimSprite(r.gs, cx-mapW/2, (cy-mapH/2)*r.sy, cx+mapW/2, (cy+mapH/2)*r.sy, 4, gskit.GS_SETREG_RGBAQ(0, 0, 0x10, 0x38, 0))
	dark := gskit.GS_SETREG_RGBAQ(0x10, 0x10, 0x18, 0x80, 0)
	light := gskit.GS_SETREG_RGBAQ(0xd8, 0xd8, 0xe0, 0x80, 0)
	for pass, w := range [2]float32{5, 2.5} {
		c := dark
		if pass == 1 {
			c = light
		}
		for i := 0; i < mapPoints; i++ {
			a, b := r.mapRing[i], r.mapRing[(i+1)%mapPoints]
			r.mapLine(cx+a[0], cy+a[1], cx+b[0], cy+b[1], w, c)
		}
	}
	// The start line across the loop.
	x, y, nx, ny := r.mapPoint(0)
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
	x, y, nx, ny := r.mapPoint(race.Track.Wrap(k.Pos) / race.Track.Length())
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
