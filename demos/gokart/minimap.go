package main

import (
	"math"
	"unsafe"

	"ps2go/lib/gokart"
	"ps2go/lib/gskit"
)

// The minimap: the course seen from above (Track.Shape) at the top
// right, fitted into a box with the line at the bottom heading up; the
// karts that matter as discs along it by their distance around the
// track, nudged across it by their lane: the view's own kart, the other
// players, and the leader when that is a bot.
const (
	mapW      = 130 // the box's width, pixels
	mapH      = 80  // and height
	mapPoints = 64  // the shape's line segments
	mapRight  = 12  // from the right edge
	mapTop    = 10  // from the top
	mapLane   = 2   // pixels across the loop per road half-width
	mapSplit  = 0.7 // the box's scale in a split screen's view
	dotSize   = 16  // the disc texture
)

// The kart colors on the map, in the order of the sheets.
var kartRGB = [numColors][3]uint8{{0xf0, 0x30, 0x30}, {0x30, 0xd8, 0x40}, {0xf8, 0xe0, 0x30}, {0xf8, 0x90, 0x20}, {0xf8, 0x60, 0xc8}}

// mapScale is the box's scale in this view.
func (r *renderer) mapScale() float32 {
	if r.zoom < 1 {
		return mapSplit
	}
	return 1
}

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
	// Room for the line's width and the discs inside the box.
	w, h := mapW*r.mapScale(), mapH*r.mapScale()
	const inset = 8
	scale := min((w-2*inset)/max(maxX-minX, 1), (h-2*inset)/max(maxY-minY, 1))
	cx, cy := (minX+maxX)/2, (minY+maxY)/2
	for i := range r.mapRing {
		p := shape[i*n/mapPoints]
		r.mapRing[i] = [2]float32{(p.X - cx) * scale, (p.Y - cy) * scale}
	}
}

// makeDot builds the disc for the map's karts: white with a dark rim,
// tinted when drawn.
func (r *renderer) makeDot() {
	buf := make([]byte, dotSize*dotSize*4+16)
	off := (16 - int(uintptr(unsafe.Pointer(&buf[0]))%16)) % 16
	r.dotData = buf[off : off+dotSize*dotSize*4]
	const c = dotSize - 1
	for y := 0; y < dotSize; y++ {
		for x := 0; x < dotSize; x++ {
			dx, dy := 2*x-c, 2*y-c
			d2 := dx*dx + dy*dy
			i := (y*dotSize + x) * 4
			switch {
			case d2 > c*c:
				continue
			case d2 > (c-5)*(c-5):
				r.dotData[i], r.dotData[i+1], r.dotData[i+2], r.dotData[i+3] = 0x10, 0x10, 0x18, 0x80
			default:
				r.dotData[i], r.dotData[i+1], r.dotData[i+2], r.dotData[i+3] = 0xff, 0xff, 0xff, 0x80
			}
		}
	}
	r.dotTex = gskit.NewTexture(dotSize, dotSize, gskit.GS_PSM_CT32, gskit.GS_FILTER_LINEAR)
	r.dotTex.SetData(r.dotData)
}

// The gopher's face for the players' markers, a pixel per letter: b
// blue, w white, k black, . clear.
var faceArt = [dotSize]string{
	"....bbbbbbbb....",
	"..bbbbbbbbbbbb..",
	".bbbbbbbbbbbbbb.",
	"bbbwwwwbbwwwwbbb",
	"bbwwwwwwwwwwwwbb",
	"bbwwwkkwwwkkwwbb",
	"bbwwwkkwwwkkwwbb",
	"bbbwwwwbbwwwwbbb",
	"bbbbbbbkkbbbbbbb",
	"bbbbbbwwwwbbbbbb",
	"bbbbbbwwwwbbbbbb",
	".bbbbbbwwbbbbbb.",
	"..bbbbbbbbbbbb..",
	"....bbbbbbbb....",
	"................",
	"................",
}

// makeFace builds the face texture from faceArt.
func (r *renderer) makeFace() {
	buf := make([]byte, dotSize*dotSize*4+16)
	off := (16 - int(uintptr(unsafe.Pointer(&buf[0]))%16)) % 16
	r.faceData = buf[off : off+dotSize*dotSize*4]
	for y, row := range faceArt {
		for x := 0; x < dotSize; x++ {
			i := (y*dotSize + x) * 4
			var c [4]byte
			switch row[x] {
			case 'b':
				c = [4]byte{0x58, 0xc4, 0xf4, 0x80}
			case 'w':
				c = [4]byte{0xff, 0xff, 0xff, 0x80}
			case 'k':
				c = [4]byte{0x10, 0x10, 0x18, 0x80}
			default:
				c = [4]byte{0x58, 0xc4, 0xf4, 0} // the head's color, so the edge does not darken
			}
			copy(r.faceData[i:], c[:])
		}
	}
	r.faceTex = gskit.NewTexture(dotSize, dotSize, gskit.GS_PSM_CT32, gskit.GS_FILTER_LINEAR)
	r.faceTex.SetData(r.faceData)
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
// on top. shown says which karts are players; the leader is shown too.
func (r *renderer) drawMinimap(race *gokart.Race, hero int, shown func(i int) bool) {
	s := r.mapScale()
	cx := r.w - mapRight - mapW*s/2
	cy := float32(mapTop + mapH*s/2)
	dark := gskit.GS_SETREG_RGBAQ(0x10, 0x10, 0x18, 0x80, 0)
	light := gskit.GS_SETREG_RGBAQ(0xd8, 0xd8, 0xe0, 0x80, 0)
	for pass, w := range [2]float32{7, 3.5} {
		c := dark
		if pass == 1 {
			c = light
		}
		for i := 0; i < mapPoints; i++ {
			a, b := r.mapRing[i], r.mapRing[(i+1)%mapPoints]
			r.mapLine(cx+a[0], cy+a[1], cx+b[0], cy+b[1], w*s, c)
		}
	}
	// The start line across the loop.
	x, y, nx, ny := r.mapPoint(0)
	r.mapLine(cx+x+nx*6*s, cy+y+ny*6*s, cx+x-nx*6*s, cy+y-ny*6*s, 3*s, light)
	for i := range race.Karts {
		if i != hero && (shown(i) || race.Position(i) == 1) {
			r.mapDot(race, i, cx, cy, 5*s, shown(i), false)
		}
	}
	r.mapDot(race, hero, cx, cy, 6*s, true, true)
}

// mapDot draws kart i on the loop: a disc of radius s in its color,
// translucent, with the gopher's face on it for a player; the view's
// own kart gets a white rim.
func (r *renderer) mapDot(race *gokart.Race, i int, cx, cy, s float32, face, own bool) {
	k := &race.Karts[i]
	x, y, nx, ny := r.mapPoint(race.Track.Wrap(k.Pos) / race.Track.Length())
	x, y = cx+x+nx*k.X*mapLane, cy+y+ny*k.X*mapLane
	if face {
		s += 2
	}
	if own {
		white := gskit.GS_SETREG_RGBAQ(0xff, 0xff, 0xff, 0x80, 0)
		r.disc(r.dotTex, x, y, s+2, white)
	}
	c := kartRGB[k.Color%numColors]
	r.disc(r.dotTex, x, y, s, gskit.GS_SETREG_RGBAQ(c[0], c[1], c[2], 0x5a, 0))
	if face {
		r.disc(r.faceTex, x, y, s-2, gskit.GS_SETREG_RGBAQ(0x80, 0x80, 0x80, 0x80, 0))
	}
}

// disc draws a dot-sized texture centered on (x, y as on a 448-line
// screen) with radius s, tinted.
func (r *renderer) disc(tex *gskit.GSTexture, x, y, s float32, c uint64) {
	gskit.PrimSpriteTexture3D(r.gs, tex, x-s, (y-s)*r.sy, 4, 0.5, 0.5, x+s, (y+s)*r.sy, 4, dotSize-0.5, dotSize-0.5, c)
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
