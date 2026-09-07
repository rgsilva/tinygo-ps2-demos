package gokart

// Race is a track with karts on it, advanced one Step at a time. A kart
// has finished after Laps crossings of the line past the first; it then
// coasts to a stop.
type Race struct {
	Track *Track
	Karts []Kart
	Laps  int
	Tick  int
}

// GridStart is how many segments before the line the first kart starts.
const GridStart = 8

// NewRace puts n karts on the grid of t for a race of laps laps, kart i in
// color i.
func NewRace(t *Track, n, laps int) *Race {
	r := &Race{Track: t, Karts: make([]Kart, n), Laps: laps}
	for i := range r.Karts {
		r.Karts[i] = Kart{Pos: t.Wrap(float32(-(i + GridStart)) * SegmentLength), Color: i}
		if i%2 == 1 {
			r.Karts[i].X = 0.5
		} else {
			r.Karts[i].X = -0.5
		}
	}
	return r
}

// Step advances every kart with its input (missing inputs are idle).
func (r *Race) Step(inputs []Input) {
	for i := range r.Karts {
		var in Input
		if i < len(inputs) && !r.Finished(i) {
			in = inputs[i]
		}
		r.Karts[i].Update(r.Track, in)
	}
	r.Tick++
}

// Finished reports whether kart i has completed the race.
func (r *Race) Finished(i int) bool { return r.Karts[i].Lap > r.Laps }

// Done reports whether every kart has finished.
func (r *Race) Done() bool {
	for i := range r.Karts {
		if !r.Finished(i) {
			return false
		}
	}
	return true
}
