package gokart

import (
	"math"
	"testing"
)

// Every course is a loop: its shape comes back to the line, heading the
// same way, and never crosses itself (the road cannot draw a bridge).
func TestCoursesClose(t *testing.T) {
	for _, c := range Courses {
		track := c.Build()
		gap, heading := track.Closure()
		shape := track.Shape()
		end := shape[len(shape)-1]
		t.Logf("%s: %d segments, ends at (%.0f, %.0f), gap %.1f segments, heading off by %.1f degrees",
			c.Name, len(shape), end.X, end.Y, gap, heading*180/math.Pi)
		if gap > 4 {
			t.Errorf("%s: the shape misses its start by %.1f segments", c.Name, gap)
		}
		if math.Abs(float64(heading)) > 5*math.Pi/180 {
			t.Errorf("%s: the shape ends %.1f degrees off its start heading", c.Name, heading*180/math.Pi)
		}
		if i, j := crossing(shape, 20); i >= 0 {
			t.Errorf("%s: the shape crosses itself near segments %d and %d", c.Name, i, j)
		}
	}
}

// A single right turn draws clockwise on the map: x grows, then y.
func TestShapeTurnsClockwise(t *testing.T) {
	track := &Track{}
	track.Straight(10)
	track.Curve(0, 100, 0, math.Pi/2*SegmentLength/100) // 90 degrees right
	track.Straight(10)
	shape := track.Shape()
	end := shape[len(shape)-1]
	if end.X <= 0 || end.Y >= shape[9].Y {
		t.Errorf("a right turn ended at (%.1f, %.1f): not to the right and no longer up", end.X, end.Y)
	}
	if _, h := track.Closure(); math.Abs(float64(h)-math.Pi/2) > 0.01 {
		t.Errorf("heading after a right turn: %.2f rad, not π/2", h)
	}
}

// crossing looks for two stretches of the shape, step segments long
// and not adjacent, that cross; it returns their starts, or -1.
func crossing(shape []Point, step int) (int, int) {
	n := len(shape)
	for i := 0; i+step < n; i += step {
		for j := i + 2*step; j+step < n; j += step {
			if i == 0 && j+2*step >= n {
				continue // the last stretch meets the first at the line
			}
			if segmentsCross(shape[i], shape[i+step], shape[j], shape[j+step]) {
				return i, j
			}
		}
	}
	return -1, -1
}

func segmentsCross(a, b, c, d Point) bool {
	side := func(p, q, r Point) float32 { return (q.X-p.X)*(r.Y-p.Y) - (q.Y-p.Y)*(r.X-p.X) }
	return side(a, b, c)*side(a, b, d) < 0 && side(c, d, a)*side(c, d, b) < 0
}
