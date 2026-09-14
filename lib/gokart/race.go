package gokart

import "math/rand/v2"

// Race is a track with karts on it, advanced one Step at a time. A kart
// has finished after Laps crossings of the line past the first; it then
// drives itself around at a cruising pace.
type Race struct {
	Class       int // the engine class (Class*): the top speed of everything
	Track       *Track
	Karts       []Kart
	Laps        int
	Tick        int
	Boxes       []Box
	Missiles    []Missile
	Oils        []Oil
	Bombs       []Bomb
	Fakes       []Fake
	Cones       []Cone
	RoadCoins   []RoadCoin
	Bumps       []Bump      // collisions of the last Step
	Hits        []Hit       // item strikes of the last Step
	Pickups     []int       // karts that took a box in the last Step
	CoinPickups []int       // karts whose box was a coin in the last Step
	Stolen      []int       // karts that stole an item in the last Step
	Explosions  []Explosion // bombs that went off in the last Step
	PropHits    []PropHit   // obstacles driven into in the last Step
	ConeHits    []ConeHit   // cones knocked in the last Step

	rng  *rand.Rand
	prev []float32 // positions before the last Step
}

const (
	GridStart  = 8   // segments before the line where the first kart starts
	GridGap    = 4   // segments between grid rows
	KartLength = 300 // world units, for collisions
	KartWidth  = 0.3 // road half-widths, for collisions
	BumpSlow   = 0.8 // speed kept by a kart that runs into the one ahead
	BumpGive   = 0.2 // share of the speed difference handed to the kart hit
	BumpPush   = 0.6 // lateral units per second the karts are pushed apart

	FinishedCruise = 0.7 // top speed a finished kart drives itself at
)

// A Bump is a collision in the last Step: Rear ran into Front.
type Bump struct {
	Rear, Front int
}

// NewRace puts n karts on the grid of t for a race of laps laps, kart i in
// color i, in two columns from the line back. seed drives the item rolls.
func NewRace(t *Track, n, laps int, seed uint64) *Race {
	r := &Race{Track: t, Karts: make([]Kart, n), Laps: laps,
		rng: rand.New(rand.NewPCG(seed, 0x60ca27)), prev: make([]float32, n)}
	for _, b := range t.Boxes {
		r.Boxes = append(r.Boxes, Box{BoxSpot: b})
	}
	for _, c := range t.Cones {
		r.Cones = append(r.Cones, Cone{Pos: float32(c.Seg) * SegmentLength, X: c.X})
	}
	for _, c := range t.Coins {
		r.RoadCoins = append(r.RoadCoins, RoadCoin{Pos: float32(c.Seg) * SegmentLength, X: c.X})
	}
	for i := range r.Karts {
		r.Karts[i] = Kart{Pos: t.Wrap(float32(-(i*GridGap + GridStart)) * SegmentLength), Color: i}
		if i%2 == 1 {
			r.Karts[i].X = 0.5
		} else {
			r.Karts[i].X = -0.5
		}
	}
	r.SetClass(ClassNormal)
	return r
}

// Step advances every kart with its input (missing inputs are idle).
func (r *Race) Step(inputs []Input) {
	for i := range r.Karts {
		r.prev[i] = r.Karts[i].Pos
		var in Input
		switch {
		case r.Finished(i):
			in = r.Drive(i, 0, FinishedCruise)
			in.Use = false
		case i < len(inputs):
			in = inputs[i]
		}
		r.Karts[i].Update(r.Track, in)
	}
	r.collide()
	r.items(r.prev, inputs)
	r.Tick++
}

// Coast moves everything but kart except that kart on at the speed it
// has: a console's frame with no snapshot from the server.
func (r *Race) Coast(except int) {
	for i := range r.Karts {
		if i != except {
			r.Karts[i].Coast(r.Track)
		}
	}
	for i := range r.Missiles {
		m := &r.Missiles[i]
		m.Pos = r.Track.Wrap(m.Pos + MissileSpeed*Step*m.Dir*r.speedScale())
	}
}

// ClearEvents empties the event lists of the last Step.
func (r *Race) ClearEvents() {
	r.Bumps, r.Hits, r.Pickups, r.CoinPickups = r.Bumps[:0], r.Hits[:0], r.Pickups[:0], r.CoinPickups[:0]
	r.Stolen, r.Explosions, r.PropHits, r.ConeHits = r.Stolen[:0], r.Explosions[:0], r.PropHits[:0], r.ConeHits[:0]
}

// collide resolves overlapping karts: the one behind is slowed to below
// the one ahead's speed, which gets part of the difference, both are
// pushed apart sideways, and shields pop.
func (r *Race) collide() {
	r.Bumps = r.Bumps[:0]
	r.Hits = r.Hits[:0]
	r.Stolen = r.Stolen[:0]
	for i := range r.Karts {
		for j := i + 1; j < len(r.Karts); j++ {
			a, b := &r.Karts[i], &r.Karts[j]
			dx := b.X - a.X
			if dx > KartWidth || dx < -KartWidth {
				continue
			}
			d := r.Track.Wrap(b.Pos - a.Pos) // how far b is ahead of a
			rear, front := a, b
			if d > r.Track.Length()/2 {
				d = r.Track.Length() - d
				rear, front = b, a
			}
			if d >= KartLength {
				continue
			}
			if rear.Speed > front.Speed*BumpSlow {
				ri, fi := i, j
				if rear == b {
					ri, fi = j, i
				}
				if rear.Star > 0 || rear.Bullet > 0 {
					// A star kart or the gopher rocket plows through: the
					// one hit spins.
					r.strike(fi, ItemStar)
				} else {
					front.Speed += (rear.Speed - front.Speed) * BumpGive
					if top := front.top(); front.Speed > top {
						front.Speed = top
					}
					rear.Speed = front.Speed * BumpSlow
				}
				r.Bumps = append(r.Bumps, Bump{Rear: ri, Front: fi})
				if a.Shielded() && b.Star == 0 && b.Bullet == 0 {
					r.pop(i)
				}
				if b.Shielded() && a.Star == 0 && a.Bullet == 0 {
					r.pop(j)
				}
			}
			push := float32(BumpPush * Step)
			if dx > 0 {
				a.X -= push
				b.X += push
			} else {
				a.X += push
				b.X -= push
			}
		}
	}
}

// SetClass puts the race in an engine class: every kart's top speed.
func (r *Race) SetClass(class int) {
	r.Class = class
	for i := range r.Karts {
		r.Karts[i].Class = ClassSpeed[class%Classes]
	}
}

// speedScale is the class's multiple of the speeds as tuned.
func (r *Race) speedScale() float32 { return ClassSpeed[r.Class%Classes] }

// Position returns kart i's place in the race, 1 for the leader, by laps
// and distance.
func (r *Race) Position(i int) int {
	p := 1
	mine := r.progress(i)
	for j := range r.Karts {
		if j != i && r.progress(j) > mine {
			p++
		}
	}
	return p
}

func (r *Race) progress(i int) float32 {
	return float32(r.Karts[i].Lap)*r.Track.Length() + r.Karts[i].Pos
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
