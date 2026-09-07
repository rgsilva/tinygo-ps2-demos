package gokart

import "math"

// Items a kart can hold and use.
const (
	ItemNone = iota
	ItemBoost
	ItemMissile
	ItemOil
	ItemShield
	itemKinds
)

// Item tuning.
const (
	BoxRespawn   = 240             // frames a taken box stays away
	BoxReach     = 0.35            // |dX| to take a box or hit an oil
	RollFrames   = 48              // frames the item roll lasts after a pickup
	RollHurry    = 10              // frames left once a press hurries the roll
	BoostFrames  = 180             // frames of boost
	BoostSpeed   = 1.3             // top speed multiplier while boosting
	SpinFrames   = 100             // frames a hit kart spins
	SpinMinSpeed = MaxSpeed * 0.25 // speed a spin decays to
	MissileSpeed = MaxSpeed * 2    // world units per second
	MissileLife  = 300             // frames before a missile dies
	MissileHome  = 12 * SegmentLength
	MissileTurn  = 3.0 // lateral units per second toward the target
)

// A BoxSpot is where an item box sits on the track.
type BoxSpot struct {
	Seg int
	X   float32
}

// A Box is an item box in a race: present unless Respawn is in the future.
type Box struct {
	BoxSpot
	Respawn int // tick it comes back at; 0 when present
}

// A Missile flies up the road, homing on the kart ahead of it.
type Missile struct {
	Pos, X float32
	Owner  int
	Life   int
}

// An Oil puddle waits on the road until a kart drives over it.
type Oil struct {
	Pos, X float32
	Owner  int
	gone   bool
}

// A Hit is a kart struck by an item in the last Step, or whose shield
// popped (Item ItemShield).
type Hit struct {
	Kart int
	Item int
}

// AddBox puts an item box on segment seg at x.
func (t *Track) AddBox(seg int, x float32) {
	t.Boxes = append(t.Boxes, BoxSpot{Seg: seg, X: x})
}

// Item weights by rank: the leader gets the first row, the last kart
// the second, the rest a mix (boost, missile, oil, shield).
var (
	leaderWeights = [itemKinds]float32{0, 15, 5, 45, 35}
	lastWeights   = [itemKinds]float32{0, 40, 45, 5, 10}
)

// roll picks an item for kart i by its position.
func (r *Race) roll(i int) int {
	f := float32(0)
	if len(r.Karts) > 1 {
		f = float32(r.Position(i)-1) / float32(len(r.Karts)-1)
	}
	var w [itemKinds]float32
	total := float32(0)
	for k := range w {
		w[k] = leaderWeights[k]*(1-f) + lastWeights[k]*f
		total += w[k]
	}
	x := r.rng.Float32() * total
	for k := 1; k < itemKinds; k++ {
		if x < w[k] {
			return k
		}
		x -= w[k]
	}
	return itemKinds - 1
}

// passed reports whether a kart that moved from prev by moved units
// went over target.
func (r *Race) passed(prev, moved, target float32) bool {
	return r.Track.Wrap(target-prev) < moved
}

// items runs the item side of a Step: pickups, the roll, uses, missiles,
// oils. A pickup starts the roll; a press during it hurries it, and the
// item can be used by a press once the roll is over.
func (r *Race) items(prev []float32, inputs []Input) {
	r.Pickups = r.Pickups[:0]
	for i := range r.Karts {
		k := &r.Karts[i]
		moved := k.Speed * Step
		use := i < len(inputs) && inputs[i].Use
		if k.Item != ItemNone {
			k.Held++
		} else {
			k.Held = 0
		}
		if k.Rolling > 0 {
			k.Rolling--
			if use && k.Rolling > RollHurry {
				k.Rolling = RollHurry
			}
		} else if use && k.Item != ItemNone && k.Spin == 0 && !r.Finished(i) {
			r.use(i)
		}
		if k.Item == ItemNone {
			for b := range r.Boxes {
				box := &r.Boxes[b]
				if box.Respawn > r.Tick {
					continue
				}
				dx := k.X - box.X
				if dx < BoxReach && dx > -BoxReach && r.passed(prev[i], moved, float32(box.Seg)*SegmentLength) {
					k.Item = r.roll(i)
					k.Rolling = RollFrames
					box.Respawn = r.Tick + BoxRespawn
					r.Pickups = append(r.Pickups, i)
					break
				}
			}
		}
		for o := range r.Oils {
			oil := &r.Oils[o]
			dx := k.X - oil.X
			if !oil.gone && dx < BoxReach && dx > -BoxReach && r.passed(prev[i], moved, oil.Pos) {
				r.strike(i, ItemOil)
				oil.gone = true
			}
		}
	}
	r.flyMissiles()
	live := r.Oils[:0]
	for _, o := range r.Oils {
		if !o.gone {
			live = append(live, o)
		}
	}
	r.Oils = live
}

// use fires kart i's item.
func (r *Race) use(i int) {
	k := &r.Karts[i]
	switch k.Item {
	case ItemBoost:
		k.Boost = BoostFrames
	case ItemMissile:
		r.Missiles = append(r.Missiles, Missile{Pos: r.Track.Wrap(k.Pos + KartLength), X: k.X, Owner: i, Life: MissileLife})
	case ItemOil:
		r.Oils = append(r.Oils, Oil{Pos: r.Track.Wrap(k.Pos - KartLength), X: k.X, Owner: i})
	case ItemShield:
		k.Shield = true
	}
	k.Item = ItemNone
}

// strike hits kart i with an item: the shield takes it, else it spins.
func (r *Race) strike(i, item int) {
	k := &r.Karts[i]
	if k.Shield {
		r.pop(i)
		return
	}
	k.Spin = SpinFrames
	k.Boost = 0
	r.Hits = append(r.Hits, Hit{Kart: i, Item: item})
}

// flyMissiles moves every missile, homing on the nearest kart ahead, and
// resolves hits.
func (r *Race) flyMissiles() {
	live := r.Missiles[:0]
	for _, m := range r.Missiles {
		m.Life--
		prev := m.Pos
		moved := float32(MissileSpeed * Step)
		m.Pos = r.Track.Wrap(m.Pos + moved)
		if t := r.nearestAhead(prev, m.X, m.Owner); t >= 0 {
			m.X = approach(m.X, r.Karts[t].X, MissileTurn*Step)
		}
		hit := false
		for i := range r.Karts {
			if i == m.Owner {
				continue
			}
			k := &r.Karts[i]
			dx := k.X - m.X
			if dx < KartWidth && dx > -KartWidth && r.passed(prev, moved+KartLength/2, k.Pos) {
				r.strike(i, ItemMissile)
				hit = true
				break
			}
		}
		if !hit && m.Life > 0 && m.X < RailX && m.X > -RailX {
			live = append(live, m)
		}
	}
	r.Missiles = live
}

// nearestAhead is the kart closest ahead of pos within the homing range
// and one road width of x, other than owner, or -1.
func (r *Race) nearestAhead(pos, x float32, owner int) int {
	best, bestD := -1, float32(MissileHome)
	for i := range r.Karts {
		if i == owner {
			continue
		}
		k := &r.Karts[i]
		d := r.Track.Wrap(k.Pos - pos)
		dx := k.X - x
		if d < bestD && dx < 1 && dx > -1 {
			best, bestD = i, d
		}
	}
	return best
}

// spinWobble is the steering shown by a spinning kart.
func spinWobble(spin int) float32 {
	return float32(math.Sin(float64(spin) * 0.35))
}

// pop bursts kart i's shield.
func (r *Race) pop(i int) {
	r.Karts[i].Shield = false
	r.Hits = append(r.Hits, Hit{Kart: i, Item: ItemShield})
}
