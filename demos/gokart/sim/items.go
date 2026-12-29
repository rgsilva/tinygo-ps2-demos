package gokart

import "math"

// Items a kart can hold and use. The triples are rolled, then held as
// the base item with three uses.
const (
	ItemNone = iota
	ItemBoost
	ItemMissile
	ItemOil
	ItemShield
	ItemLightning
	ItemStar
	ItemRearMissile
	ItemBomb
	ItemInk
	ItemSteal
	ItemFakeBox
	ItemCoin
	ItemBullet
	ItemTripleBoost
	ItemTripleOil
	ItemTripleMissile
	itemKinds
)

// Item tuning.
const (
	BoxRespawn   = 240             // frames a taken box stays away
	BoxReach     = 0.28            // |dX| to take a box or hit an oil
	RollFrames   = 48              // frames the item roll lasts after a pickup
	RollHurry    = 10              // frames left once a press hurries the roll
	BoostFrames  = 180             // frames of boost
	BoostSpeed   = 1.3             // top speed multiplier while boosting
	SpinFrames   = 100             // frames a hit kart spins
	SpinMinSpeed = MaxSpeed * 0.25 // speed a spin decays to
	MissileSpeed = MaxSpeed * 2    // world units per second
	MissileLife  = 300             // frames before a missile dies
	MissileHome  = 12 * SegmentLength
	MissileTurn  = 6.0 // lateral units per second toward the target
	StarFrames   = 360 // frames of star power
	StarSpeed    = 1.15
	SlowFrames   = 300 // frames of reduced top speed after lightning
	SlowSpeed    = 0.7
	BombFuse     = 1200                // frames before a bomb goes off by itself
	BombTrigger  = 1.5 * SegmentLength // a kart this close sets it off
	BombBlast    = 2.5 * SegmentLength // karts this close are hit
	InkFrames    = 240                 // frames the ink covers the screen
	StealRange   = 60 * SegmentLength
	ShieldFrames = 600 // frames a shield lasts
	ShieldBlink  = 120 // its last frames, blinking
	MissileWidth = 0.4 // |dX| for a missile to hit
	UseCooldown  = 12  // frames after a use before the next one
	BulletFrames = 600 // frames of the gopher rocket
	BulletSpeed  = 1.5 // its speed, times the top speed
	BulletWidth  = 0.5 // lateral units it sweeps
	BulletTurn   = 3.0 // lateral units per second it moves to the middle
	MaxCoins     = 10  // coins a kart can carry
	TopKMH       = 220 // MaxSpeed on the speedometer
	CoinsKMH     = 2   // km/h a full purse adds to the top speed
	CoinSpeed    = float32(CoinsKMH) / TopKMH / MaxCoins
	CoinBurst    = 30              // frames a coin's kick to the current speed lasts
	CoinBurstGap = 90              // frames after a kick before the next one
	CoinBurstMin = 1.01            // the kick, rolled ...
	CoinBurstMax = 1.03            // ... between these
	ItemArm      = 60              // ticks a dropped item ignores the kart that dropped it
	MaxOils      = 10              // oil puddles on the road at once, the oldest dropped first
	MaxFakes     = 10              // and fake boxes
	PropReach    = 0.2             // |dX| to drive into an obstacle
	PropDown     = 900             // frames a knocked obstacle stays away
	ConeReach    = KartWidth / 2   // |dX| for a kart's bumper to touch a cone
	ConeHop      = KartLength      // how far forward a touched cone is knocked at full speed
	ConeAsideMin = KartWidth * 0.1 // how far aside it goes when touched slowly ...
	ConeAsideMax = KartWidth * 0.5 // ... and at full speed
	ConeSlow     = 0.92            // speed kept by a kart touching a cone
	ConeSpeed    = 0.8             // top speed while pushing a cone
)

// A Cone sits on the road; a kart touching it knocks it forward and out
// of its way.
type Cone struct {
	Pos, X float32
}

// A RoadCoin is a coin on the road, gone once taken.
type RoadCoin struct {
	Pos, X float32
	Taken  bool
}

// A ConeHit is a kart that knocked a cone in the last Step.
type ConeHit struct {
	Kart, Cone int
}

// A PropHit is a kart that drove into an obstacle in the last Step.
type PropHit struct {
	Kart, Seg, Prop int
}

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

// A Missile flies along the road (Dir 1 ahead, -1 back), homing on the
// nearest kart in its way.
type Missile struct {
	Pos, X float32
	Owner  int
	Life   int
	Dir    float32
}

// An Oil puddle waits on the road until a kart drives over it. Arm is
// the ticks left of the arming time, in which it lets its owner go.
type Oil struct {
	Pos, X float32
	Owner  int
	Arm    int
	gone   bool
}

// A Bomb waits on the road and goes off when a kart comes close, or when
// its fuse runs out.
type Bomb struct {
	Pos, X float32
	Owner  int
	Fuse   int
	Arm    int // ticks left before it can go off for its owner
	gone   bool
}

// A Fake is a fake item box on the road: it spins whoever takes it,
// except its owner while Arm ticks are left.
type Fake struct {
	Pos, X float32
	Owner  int
	Arm    int
	gone   bool
}

// An Explosion is a bomb that went off in the last Step.
type Explosion struct {
	Pos, X float32
}

// A Hit is a kart struck by an item in the last Step (ItemMissile, ItemOil,
// ItemBomb, ItemLightning, ItemInk), or whose shield popped (ItemShield),
// or whose item was stolen (ItemSteal).
type Hit struct {
	Kart int
	Item int
}

// Uses is how many uses an item comes with.
func Uses(item int) int {
	switch item {
	case ItemTripleBoost, ItemTripleOil, ItemTripleMissile:
		return 3
	}
	return 1
}

// base is the item a rolled kind is held as.
func base(item int) int {
	switch item {
	case ItemTripleBoost:
		return ItemBoost
	case ItemTripleOil:
		return ItemOil
	case ItemTripleMissile:
		return ItemMissile
	}
	return item
}

// AddBox puts an item box on segment seg at x.
func (t *Track) AddBox(seg int, x float32) {
	t.Boxes = append(t.Boxes, BoxSpot{Seg: seg, X: x})
}

// Item weights by rank: the leader gets the first row, the last kart
// the second, the rest a mix. Lightning and the triple missile only go
// to the last kart.
var (
	leaderWeights = [itemKinds]float32{
		ItemBoost: 8, ItemOil: 22, ItemShield: 6, ItemRearMissile: 15, ItemBomb: 10,
		ItemInk: 4, ItemFakeBox: 15, ItemCoin: 45, ItemTripleOil: 8,
	}
	lastWeights = [itemKinds]float32{
		ItemBoost: 15, ItemMissile: 15, ItemShield: 3, ItemLightning: 12, ItemStar: 12,
		ItemBomb: 5, ItemInk: 8, ItemSteal: 10, ItemFakeBox: 2, ItemCoin: 0, ItemBullet: 10, ItemTripleBoost: 10, ItemTripleMissile: 6,
	}
	lastOnly = [itemKinds]bool{ItemLightning: true, ItemTripleMissile: true, ItemBullet: true}
	// Never for the leader: a forward missile with nobody ahead.
	notLeader = [itemKinds]bool{ItemMissile: true, ItemTripleMissile: true}
)

// roll picks an item for kart i by its position.
func (r *Race) roll(i int) int {
	f := float32(0)
	pos := r.Position(i)
	if len(r.Karts) > 1 {
		f = float32(pos-1) / float32(len(r.Karts)-1)
	}
	var w [itemKinds]float32
	total := float32(0)
	for k := range w {
		if lastOnly[k] && pos != len(r.Karts) || notLeader[k] && pos == 1 {
			continue
		}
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
	r.CoinPickups = r.CoinPickups[:0]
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
			if k.Rolling == 0 {
				k.Cooldown = UseCooldown // the press that hurried the roll must not fire
			}
		} else if use && k.Item != ItemNone && k.Spin == 0 && k.Cooldown == 0 && k.Bullet == 0 && !r.Finished(i) {
			r.use(i)
			k.Cooldown = UseCooldown
		}
		if k.Cooldown > 0 {
			k.Cooldown--
		}
		if k.ReserveRolling > 0 {
			k.ReserveRolling--
			if use && k.Item == ItemNone && k.ReserveRolling > RollHurry {
				k.ReserveRolling = RollHurry
			}
		}
		if k.Item == ItemNone && k.Reserve != ItemNone && k.ReserveRolling == 0 {
			// Moves up with a cooldown, so the press that hurried its
			// roll (or a stray one) does not fire it.
			k.Item, k.Uses, k.Reserve, k.ReserveUses = k.Reserve, k.ReserveUses, ItemNone, 0
			k.Cooldown = UseCooldown
		}
		if k.Item == ItemNone || k.Reserve == ItemNone {
			for b := range r.Boxes {
				box := &r.Boxes[b]
				if box.Respawn > r.Tick {
					continue
				}
				dx := k.X - box.X
				if dx < BoxReach && dx > -BoxReach && r.passed(prev[i], moved, float32(box.Seg)*SegmentLength) {
					rolled := r.roll(i)
					if k.Item == ItemNone {
						k.Item, k.Uses, k.Rolling = base(rolled), Uses(rolled), RollFrames
					} else {
						k.Reserve, k.ReserveUses, k.ReserveRolling = base(rolled), Uses(rolled), RollFrames
					}
					box.Respawn = r.Tick + BoxRespawn
					r.Pickups = append(r.Pickups, i)
					break
				}
			}
		}
		for o := range r.Oils {
			oil := &r.Oils[o]
			if oil.Arm > 0 && oil.Owner == i {
				continue // it was just dropped by this kart
			}
			dx := k.X - oil.X
			if !oil.gone && dx < BoxReach && dx > -BoxReach && r.passed(prev[i], moved, oil.Pos) {
				r.strike(i, ItemOil)
				oil.gone = true
			}
		}
		for f := range r.Fakes {
			fake := &r.Fakes[f]
			if fake.Arm > 0 && fake.Owner == i {
				continue // it was just dropped by this kart
			}
			dx := k.X - fake.X
			if !fake.gone && dx < BoxReach && dx > -BoxReach && r.passed(prev[i], moved, fake.Pos) {
				r.strike(i, ItemFakeBox)
				fake.gone = true
			}
		}
	}
	r.flyMissiles()
	r.tickBombs()
	r.obstacles(prev)
	r.cones(prev)
	r.roadCoins(prev)
	live := r.Oils[:0]
	for _, o := range r.Oils {
		if !o.gone {
			if o.Arm > 0 {
				o.Arm--
			}
			live = append(live, o)
		}
	}
	r.Oils = live
	fakes := r.Fakes[:0]
	for _, f := range r.Fakes {
		if !f.gone {
			if f.Arm > 0 {
				f.Arm--
			}
			fakes = append(fakes, f)
		}
	}
	r.Fakes = fakes
}

// tickBombs burns the fuses and sets off bombs with a kart close by.
func (r *Race) tickBombs() {
	r.Explosions = r.Explosions[:0]
	for b := range r.Bombs {
		bomb := &r.Bombs[b]
		bomb.Fuse--
		if bomb.Arm > 0 {
			bomb.Arm--
		}
		near := bomb.Fuse <= 0
		for i := range r.Karts {
			// The kart that dropped it neither sets it off nor is hit
			// by it while it is arming.
			if bomb.Arm > 0 && bomb.Owner == i {
				continue
			}
			d := r.Track.Wrap(r.Karts[i].Pos - bomb.Pos)
			if d > r.Track.Length()/2 {
				d = r.Track.Length() - d
			}
			if d < BombTrigger {
				near = true
			}
		}
		if !near {
			continue
		}
		bomb.gone = true
		r.Explosions = append(r.Explosions, Explosion{Pos: bomb.Pos, X: bomb.X})
		for i := range r.Karts {
			if bomb.Arm > 0 && bomb.Owner == i {
				continue
			}
			d := r.Track.Wrap(r.Karts[i].Pos - bomb.Pos)
			if d > r.Track.Length()/2 {
				d = r.Track.Length() - d
			}
			if d < BombBlast {
				r.strike(i, ItemBomb)
			}
		}
	}
	live := r.Bombs[:0]
	for _, b := range r.Bombs {
		if !b.gone {
			live = append(live, b)
		}
	}
	r.Bombs = live
}

// use fires one use of kart i's item.
func (r *Race) use(i int) {
	k := &r.Karts[i]
	switch k.Item {
	case ItemBoost:
		k.Boost = BoostFrames
	case ItemMissile:
		r.Missiles = append(r.Missiles, Missile{Pos: r.Track.Wrap(k.Pos + 20), X: k.X, Owner: i, Life: MissileLife, Dir: 1})
	case ItemRearMissile:
		r.Missiles = append(r.Missiles, Missile{Pos: r.Track.Wrap(k.Pos - 20), X: k.X, Owner: i, Life: MissileLife, Dir: -1})
	case ItemOil:
		if len(r.Oils) >= MaxOils {
			copy(r.Oils, r.Oils[1:])
			r.Oils = r.Oils[:len(r.Oils)-1]
		}
		r.Oils = append(r.Oils, Oil{Pos: r.Track.Wrap(k.Pos - KartLength), X: k.X, Owner: i, Arm: ItemArm})
	case ItemBomb:
		r.Bombs = append(r.Bombs, Bomb{Pos: r.Track.Wrap(k.Pos - KartLength), X: k.X, Owner: i, Fuse: BombFuse, Arm: ItemArm})
	case ItemFakeBox:
		if len(r.Fakes) >= MaxFakes {
			copy(r.Fakes, r.Fakes[1:])
			r.Fakes = r.Fakes[:len(r.Fakes)-1]
		}
		r.Fakes = append(r.Fakes, Fake{Pos: r.Track.Wrap(k.Pos - KartLength), X: k.X, Owner: i, Arm: ItemArm})
	case ItemShield:
		k.Shield = ShieldFrames
	case ItemCoin:
		r.giveCoin(i)
	case ItemStar:
		k.Star = StarFrames
		k.Spin = 0
	case ItemBullet:
		k.Bullet = BulletFrames
		k.Spin = 0
	case ItemLightning:
		for j := range r.Karts {
			if j != i && r.strike(j, ItemLightning) {
				r.Karts[j].Slow = SlowFrames
			}
		}
	case ItemInk:
		for j := range r.Karts {
			if j != i && r.Position(j) < r.Position(i) && r.Karts[j].Star == 0 {
				if r.Karts[j].Shielded() {
					r.pop(j)
					continue
				}
				r.Karts[j].Inked = InkFrames
				r.Hits = append(r.Hits, Hit{Kart: j, Item: ItemInk})
			}
		}
	case ItemSteal:
		if v := r.stealTarget(i); v >= 0 {
			victim := &r.Karts[v]
			k.Item, k.Uses = victim.Item, victim.Uses
			victim.Item, victim.Uses = ItemNone, 0
			r.Hits = append(r.Hits, Hit{Kart: v, Item: ItemSteal})
			r.Stolen = append(r.Stolen, i)
			return
		}
		r.giveCoin(i) // nothing to steal: a coin instead
	}
	k.Uses--
	if k.Uses <= 0 {
		k.Item, k.Uses = ItemNone, 0
	}
}

// stealTarget is the nearest kart ahead of i holding an item, within
// range, or any kart holding one, or -1.
func (r *Race) stealTarget(i int) int {
	best, bestD := -1, float32(StealRange)
	for j := range r.Karts {
		if j == i || r.Karts[j].Item == ItemNone || r.Karts[j].Rolling > 0 {
			continue
		}
		if d := r.Track.Wrap(r.Karts[j].Pos - r.Karts[i].Pos); d < bestD {
			best, bestD = j, d
		}
	}
	if best < 0 {
		for j := range r.Karts {
			if j != i && r.Karts[j].Item != ItemNone && r.Karts[j].Rolling == 0 {
				return j
			}
		}
	}
	return best
}

// strike hits kart i with an item: a star ignores it, the shield takes
// it, else it spins. It reports whether the kart was affected.
func (r *Race) strike(i, item int) bool {
	k := &r.Karts[i]
	if k.Star > 0 || k.Bullet > 0 {
		return false
	}
	if k.Shielded() {
		r.pop(i)
		return false
	}
	k.Spin = SpinFrames
	k.Boost = 0
	if k.Coins > 0 {
		k.Coins--
	}
	r.Hits = append(r.Hits, Hit{Kart: i, Item: item})
	return true
}

// flyMissiles moves every missile, homing on the nearest kart ahead, and
// resolves hits.
func (r *Race) flyMissiles() {
	live := r.Missiles[:0]
	for _, m := range r.Missiles {
		m.Life--
		prev := m.Pos
		moved := float32(MissileSpeed*Step) * r.speedScale()
		m.Pos = r.Track.Wrap(m.Pos + moved*m.Dir)
		if t := r.nearestAhead(prev, m.X, m.Owner, m.Dir); t >= 0 {
			m.X = approach(m.X, r.Karts[t].X, MissileTurn*Step)
		}
		hit := false
		for i := range r.Karts {
			if i == m.Owner {
				continue
			}
			k := &r.Karts[i]
			dx := k.X - m.X
			from, to := prev, k.Pos
			if m.Dir < 0 {
				from, to = k.Pos, prev
			}
			if dx < MissileWidth && dx > -MissileWidth && r.passed(from, moved+KartLength/2, to) {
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

// nearestAhead is the kart closest to pos in direction dir within the
// homing range and one road width of x, other than owner, or -1.
func (r *Race) nearestAhead(pos, x float32, owner int, dir float32) int {
	best, bestD := -1, float32(MissileHome)
	for i := range r.Karts {
		if i == owner {
			continue
		}
		k := &r.Karts[i]
		d := r.Track.Wrap((k.Pos - pos) * dir)
		dx := k.X - x
		if d < bestD && dx < 1 && dx > -1 {
			best, bestD = i, d
		}
	}
	return best
}

// spinTable is the wobble of every spin frame, filled once: math.Sin is
// float64, which the console does in software.
var spinTable = func() (t [SpinFrames + 1]float32) {
	for i := range t {
		t[i] = float32(math.Sin(float64(i) * 0.35))
	}
	return
}()

// spinWobble is the steering shown by a spinning kart.
func spinWobble(spin int) float32 {
	if spin < 0 {
		spin = 0
	} else if spin > SpinFrames {
		spin = SpinFrames
	}
	return spinTable[spin]
}

// pop bursts kart i's shield.
func (r *Race) pop(i int) {
	r.Karts[i].Shield = 0
	r.Hits = append(r.Hits, Hit{Kart: i, Item: ItemShield})
}

// cones knocks the cones the karts touch: forward and aside, further the
// faster the kart, to the side the cone was on (a random one when dead
// center); the kart loses a little speed.
func (r *Race) cones(prev []float32) {
	r.ConeHits = r.ConeHits[:0]
	t := r.Track
	for c := range r.Cones {
		cone := &r.Cones[c]
		for i := range r.Karts {
			k := &r.Karts[i]
			dx := cone.X - k.X
			reach := float32(ConeReach)
			if k.Bullet > 0 {
				reach = BulletWidth
			}
			if dx < reach && dx > -reach && r.passed(prev[i]+KartLength/2, k.Speed*Step, cone.Pos) {
				side := float32(1)
				if dx < -0.02 || (dx <= 0.02 && r.rng.IntN(2) == 0) {
					side = -1
				}
				pct := k.Speed / k.top()
				cone.Pos = t.Wrap(cone.Pos + ConeHop*(0.2+0.8*pct))
				cone.X += side * (ConeAsideMin + (ConeAsideMax-ConeAsideMin)*pct)
				if k.Boost == 0 && k.Star == 0 && k.Bullet == 0 {
					k.Speed *= ConeSlow
				}
				r.ConeHits = append(r.ConeHits, ConeHit{Kart: i, Cone: c})
				break
			}
		}
	}
}

// roadCoins gives the coins on the road to the karts driving over them.
func (r *Race) roadCoins(prev []float32) {
	for c := range r.RoadCoins {
		coin := &r.RoadCoins[c]
		if coin.Taken {
			continue
		}
		for i := range r.Karts {
			k := &r.Karts[i]
			dx := coin.X - k.X
			if dx < BoxReach && dx > -BoxReach && r.passed(prev[i], k.Speed*Step, coin.Pos) {
				coin.Taken = true
				r.giveCoin(i)
				break
			}
		}
	}
}

// giveCoin adds a coin to kart i; below a full purse it also kicks the
// speed up a little for a moment, unless a kick was given lately.
func (r *Race) giveCoin(i int) {
	k := &r.Karts[i]
	if k.Coins < MaxCoins {
		k.Coins++
		if k.BurstGap == 0 {
			k.Burst = CoinBurst
			k.BurstGap = CoinBurstGap
			k.BurstSpeed = CoinBurstMin + r.rng.Float32()*(CoinBurstMax-CoinBurstMin)
			k.Speed *= k.BurstSpeed
		}
	}
	r.CoinPickups = append(r.CoinPickups, i)
}

// obstacles knocks over the solid props the karts drive into, slowing
// them, unless they are boosting or a star.
func (r *Race) obstacles(prev []float32) {
	r.PropHits = r.PropHits[:0]
	t := r.Track
	for i := range r.Karts {
		k := &r.Karts[i]
		moved := k.Speed * Step
		from := t.Index(prev[i])
		n := int(moved/SegmentLength) + 2
		for s := 0; s < n; s++ {
			seg := (from + s) % len(t.Segments)
			for p := range t.Segments[seg].Props {
				prop := &t.Segments[seg].Props[p]
				if prop.Solid == 0 || prop.Down > r.Tick {
					continue
				}
				dx := k.X - prop.X
				if dx < PropReach && dx > -PropReach && r.passed(prev[i], moved, float32(seg)*SegmentLength) {
					if prop.Knock {
						prop.Down = r.Tick + PropDown
					}
					if k.Boost == 0 && k.Star == 0 && k.Bullet == 0 {
						k.Speed *= prop.Solid
					}
					r.PropHits = append(r.PropHits, PropHit{Kart: i, Seg: seg, Prop: p})
				}
			}
		}
	}
}
