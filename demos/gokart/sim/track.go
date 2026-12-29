// Package gokart is the GoKart race simulation: a one-dimensional track of
// segments, karts with a distance, a lateral offset and a speed, and a
// fixed 60 Hz step. It has no graphics and runs on the PS2 and on a PC.
package gokart

import "math"

// SegmentLength is the length of one track segment in world units.
const SegmentLength = 200

// Segment is one slice of the track. Curve bends the road by that much per
// segment (positive to the right); Y is the height of the road at the
// segment's start (the next segment's Y is its end). Props are the
// roadside objects.
type Segment struct {
	Curve float32
	Y     float32
	Props []Prop
}

// A Zone is a stretch of road under construction: segments From up to To,
// X0 to X1 across. A kart in it is off the road unless boosting.
type Zone struct {
	From, To int
	X0, X1   float32
}

// A Pad is a painted stretch of road: segments From up to To, X0 to X1
// across. Driving over one boosts the kart, or holds it back where Slow
// is set.
type Pad struct {
	From, To int
	X0, X1   float32
	Slow     bool
}

// Prop is an object beside the road. X is in road half-widths from the
// center (1 is the road edge, negative is left); Kind is the sprite id,
// which the simulation does not interpret; Scale is its size relative to
// its kind's (0 counts as 1).
type Prop struct {
	Kind  int
	X     float32
	Scale float32
	Solid float32 // speed kept by a kart that drives into it (0: not solid)
	Knock bool    // knocked away for a while when driven into
	Down  int     // tick it comes back at after being knocked over
}

// Track is a closed loop of segments with item boxes, construction zones
// and cones on it.
type Track struct {
	Segments []Segment
	Boxes    []BoxSpot
	Zones    []Zone
	Pads     []Pad     // boost pads and slow patches
	Cones    []BoxSpot // where the cones start
	Coins    []BoxSpot // coins lying on the road
}

// AddCoin puts a coin on segment seg at x.
func (t *Track) AddCoin(seg int, x float32) {
	t.Coins = append(t.Coins, BoxSpot{Seg: seg, X: x})
}

// AddCone puts a cone on segment seg at x.
func (t *Track) AddCone(seg int, x float32) {
	t.Cones = append(t.Cones, BoxSpot{Seg: seg, X: x})
}

// seg wraps a segment number into the loop, from either end.
func (t *Track) seg(i int) int {
	n := len(t.Segments)
	i %= n
	if i < 0 {
		i += n
	}
	return i
}

// Height is the road height at distance pos.
func (t *Track) Height(pos float32) float32 {
	i := t.Index(pos)
	p := (t.Wrap(pos) - float32(i)*SegmentLength) / SegmentLength
	a, b := t.Segments[i].Y, t.Segments[(i+1)%len(t.Segments)].Y
	return a + (b-a)*p
}

// InZone reports whether (pos, x) is inside a construction zone.
func (t *Track) InZone(pos, x float32) bool {
	i := t.Index(pos)
	for _, z := range t.Zones {
		if i >= z.From && i < z.To && x >= z.X0 && x <= z.X1 {
			return true
		}
	}
	return false
}

// ZoneAhead returns the zone that lane x runs into within n segments of
// pos, or nil.
func (t *Track) ZoneAhead(pos, x float32, n int) *Zone {
	i := t.Index(pos)
	for z := range t.Zones {
		zone := &t.Zones[z]
		d := (zone.From - i + len(t.Segments)) % len(t.Segments)
		if d < n && x >= zone.X0-KartWidth && x <= zone.X1+KartWidth {
			return zone
		}
	}
	return nil
}

// AddPad paints a boost pad (or a slow patch) on the road from segment
// from to to, between x0 and x1.
func (t *Track) AddPad(from, to int, x0, x1 float32, slow bool) {
	t.Pads = append(t.Pads, Pad{From: from, To: to, X0: x0, X1: x1, Slow: slow})
}

// PadAt is the pad under (pos, x), or nil.
func (t *Track) PadAt(pos, x float32) *Pad {
	i := t.Index(pos)
	for p := range t.Pads {
		pad := &t.Pads[p]
		if i >= pad.From && i < pad.To && x >= pad.X0 && x <= pad.X1 {
			return pad
		}
	}
	return nil
}

// PadAhead returns the pad that lane x runs into within n segments of
// pos, or nil.
func (t *Track) PadAhead(pos, x float32, n int) *Pad {
	i := t.Index(pos)
	for p := range t.Pads {
		pad := &t.Pads[p]
		d := (pad.From - i + len(t.Segments)) % len(t.Segments)
		if d < n && x >= pad.X0-KartWidth && x <= pad.X1+KartWidth {
			return pad
		}
	}
	return nil
}

// AddZone closes the road from segment from to to between x0 and x1.
func (t *Track) AddZone(from, to int, x0, x1 float32) {
	t.Zones = append(t.Zones, Zone{From: from, To: to, X0: x0, X1: x1})
}

// Length is the track length in world units.
func (t *Track) Length() float32 { return float32(len(t.Segments)) * SegmentLength }

// Segment returns the segment at distance pos, wrapping around the loop.
func (t *Track) Segment(pos float32) *Segment {
	return &t.Segments[t.Index(pos)]
}

// Index returns the index of the segment at distance pos.
func (t *Track) Index(pos float32) int {
	n := len(t.Segments)
	i := int(pos/SegmentLength) % n
	if i < 0 {
		i += n
	}
	return i
}

// Wrap brings pos into [0, Length).
func (t *Track) Wrap(pos float32) float32 {
	l := t.Length()
	for pos >= l {
		pos -= l
	}
	for pos < 0 {
		pos += l
	}
	return pos
}

// Straight appends n straight, flat segments.
func (t *Track) Straight(n int) { t.Section(n, 0, 0, 0, 0) }

// Curve appends a flat bend: enter segments easing into curve, hold at
// it, and leave easing back out.
func (t *Track) Curve(enter, hold, leave int, curve float32) { t.Section(enter, hold, leave, curve, 0) }

// Hill appends n straight segments climbing (or descending) by dy.
func (t *Track) Hill(n int, dy float32) { t.Section(n/3, n-2*(n/3), n/3, 0, dy) }

// Section appends a stretch of road: the curve eases in over enter
// segments, holds, and eases out over leave; the height changes by dy
// over the whole stretch, eased at both ends.
func (t *Track) Section(enter, hold, leave int, curve, dy float32) {
	y0 := float32(0)
	if n := len(t.Segments); n > 0 {
		y0 = t.Segments[n-1].Y
	}
	total := enter + hold + leave
	for i := 0; i < total; i++ {
		var c float32
		switch {
		case i < enter:
			c = easeIn(0, curve, float32(i)/float32(enter))
		case i < enter+hold:
			c = curve
		default:
			c = easeInOut(curve, 0, float32(i-enter-hold)/float32(leave))
		}
		t.Segments = append(t.Segments, Segment{Curve: c, Y: easeInOut(y0, y0+dy, float32(i)/float32(total))})
	}
}

// AddProp puts a prop on segment i.
func (t *Track) AddProp(i int, kind int, x float32) { t.AddPropScaled(i, kind, x, 1) }

// AddPropScaled puts a prop on segment i at scale times its kind's size.
func (t *Track) AddPropScaled(i int, kind int, x, scale float32) {
	s := &t.Segments[t.seg(i)]
	s.Props = append(s.Props, Prop{Kind: kind, X: x, Scale: scale})
}

// AddObstacle puts a prop on segment i that knocks a kart driving into it
// down to keep times its speed; with knock it is knocked away for a while.
func (t *Track) AddObstacle(i int, kind int, x, keep float32, knock bool) {
	s := &t.Segments[t.seg(i)]
	s.Props = append(s.Props, Prop{Kind: kind, X: x, Scale: 1, Solid: keep, Knock: knock})
}

func easeIn(a, b, p float32) float32 { return a + (b-a)*p*p }
func easeInOut(a, b, p float32) float32 {
	return a + (b-a)*float32(0.5-0.5*math.Cos(float64(p)*math.Pi))
}

// Point is a place on the track seen from above, in segment lengths.
type Point struct{ X, Y float32 }

// Shape is the track seen from above: one point per segment, starting
// at the line heading up (Y falls), turning by each segment's curve over
// its length, so a right bend (positive curve) turns clockwise. The
// road is one-dimensional, so this is the map of it, not what it drives
// on; a course whose shape does not come back to its start is drawn
// open (see Closure).
func (t *Track) Shape() []Point {
	shape := make([]Point, len(t.Segments))
	var x, y, heading float64
	for i, s := range t.Segments {
		heading += float64(s.Curve) / SegmentLength
		x += math.Sin(heading)
		y -= math.Cos(heading)
		shape[i] = Point{float32(x), float32(y)}
	}
	return shape
}

// Closure is how far the shape's end misses its start, in segment
// lengths, and how far its final heading misses the initial one, in
// radians, positive clockwise: 0 and 0 for a course that is a loop.
func (t *Track) Closure() (gap float32, heading float32) {
	var h float64
	for _, s := range t.Segments {
		h += float64(s.Curve) / SegmentLength
	}
	shape := t.Shape()
	end := shape[len(shape)-1]
	gap = float32(math.Hypot(float64(end.X), float64(end.Y)))
	h = math.Mod(h, 2*math.Pi)
	if h > math.Pi {
		h -= 2 * math.Pi
	} else if h < -math.Pi {
		h += 2 * math.Pi
	}
	return gap, float32(h)
}
