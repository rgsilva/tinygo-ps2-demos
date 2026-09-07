// Package gokart is the GoKart race simulation: a one-dimensional track of
// segments, karts with a distance, a lateral offset and a speed, and a
// fixed 60 Hz step. It has no graphics and runs on the PS2 and on a PC.
package gokart

import "math"

// SegmentLength is the length of one track segment in world units.
const SegmentLength = 200

// Segment is one slice of the track. Curve bends the road by that much per
// segment (positive to the right). Props are the roadside objects.
type Segment struct {
	Curve float32
	Props []Prop
}

// Prop is an object beside the road. X is in road half-widths from the
// center (1 is the road edge, negative is left); Kind is the sprite id,
// which the simulation does not interpret.
type Prop struct {
	Kind int
	X    float32
}

// Track is a closed loop of segments with item boxes on it.
type Track struct {
	Segments []Segment
	Boxes    []BoxSpot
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

// Straight appends n straight segments.
func (t *Track) Straight(n int) {
	for i := 0; i < n; i++ {
		t.Segments = append(t.Segments, Segment{})
	}
}

// Curve appends a bend: enter segments easing into curve, hold at it, and
// leave easing back out.
func (t *Track) Curve(enter, hold, leave int, curve float32) {
	for i := 0; i < enter; i++ {
		t.Segments = append(t.Segments, Segment{Curve: easeIn(0, curve, float32(i)/float32(enter))})
	}
	for i := 0; i < hold; i++ {
		t.Segments = append(t.Segments, Segment{Curve: curve})
	}
	for i := 0; i < leave; i++ {
		t.Segments = append(t.Segments, Segment{Curve: easeInOut(curve, 0, float32(i)/float32(leave))})
	}
}

// AddProp puts a prop on segment i.
func (t *Track) AddProp(i int, kind int, x float32) {
	s := &t.Segments[i%len(t.Segments)]
	s.Props = append(s.Props, Prop{Kind: kind, X: x})
}

func easeIn(a, b, p float32) float32 { return a + (b-a)*p*p }
func easeInOut(a, b, p float32) float32 {
	return a + (b-a)*float32(0.5-0.5*math.Cos(float64(p)*math.Pi))
}
