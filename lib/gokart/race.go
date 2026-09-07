package gokart

// Race is a track with karts on it, advanced one Step at a time.
type Race struct {
	Track *Track
	Karts []Kart
	Tick  int
}

// GridStart is how many segments before the line the first kart starts.
const GridStart = 8

// NewRace puts n karts on the grid of t, kart i in color i.
func NewRace(t *Track, n int) *Race {
	r := &Race{Track: t, Karts: make([]Kart, n)}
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
		if i < len(inputs) {
			in = inputs[i]
		}
		r.Karts[i].Update(r.Track, in)
	}
	r.Tick++
}
