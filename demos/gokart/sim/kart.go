package gokart

// Step is the simulation step in seconds (60 Hz).
const Step = 1.0 / 60

// Tuning, in world units and seconds.
const (
	MaxSpeed    = SegmentLength * 60 // one segment per step
	Accel       = MaxSpeed / 4
	Brake       = -MaxSpeed
	Coast       = -MaxSpeed / 5
	GrassDecel  = -MaxSpeed / 1.5
	GrassMax    = MaxSpeed / 3 // speed the grass decays to
	GrassAccel  = Accel / 3    // acceleration on the grass
	RoadEdge    = 1.0          // |X| beyond this is grass
	RailX       = 1.7          // |X| where the rail stops the kart
	RailBounce  = 0.55         // speed kept when hitting the rail
	RailPush    = 0.05         // X pushed back from the rail
	Centrifugal = 0.3          // curve pull at full speed
	SteerRate   = 4.0          // full steer in 1/4 s
	SteerReturn = 8.0          // back to center in 1/8 s
	SteerSpeed  = 2.4          // lateral units per second at full speed

	PadBoost = 45   // frames of boost a pad gives
	PadSlow  = 0.55 // top speed in a slow patch, of the kart's own
	PadDrag  = 0.35 // acceleration there, of the kart's own
)

// The engine classes: the top speed of everything (karts, missiles, the
// rocket) as a multiple of MaxSpeed.
const (
	Classes     = 4
	ClassNormal = 1 // 100cc: the speeds as tuned
)

var (
	ClassNames = [Classes]string{"50CC", "100CC", "150CC", "200CC"}
	ClassSpeed = [Classes]float32{0.75, 1, 1.25, 1.5}
)

// Input is what a driver asks for in one step.
type Input struct {
	Accel bool
	Brake bool
	Left  bool
	Right bool
	Use   bool // fire the held item
}

// Kart is one racer's state.
type Kart struct {
	Pos            float32 // distance along the track, 0 <= Pos < Length
	X              float32 // lateral offset in road half-widths, 0 is the center
	Speed          float32 // world units per second
	Steer          float32 // -1 (left) .. 1 (right), ramped from the input
	Lap            int     // completed laps
	Color          int     // kart sheet
	Gopher         int     // driver sheet
	Item           int     // held item (Item*)
	Uses           int     // uses left of the held item
	Rolling        int     // frames left of the item roll after a pickup
	Reserve        int     // the second item, moved up when the first is used up
	ReserveUses    int
	ReserveRolling int
	Cooldown       int     // frames before the next use is accepted
	Held           int     // frames the item has been held
	Boost          int     // frames of boost left
	Spin           int     // frames of spin-out left
	Star           int     // frames of star power left
	Slow           int     // frames of reduced top speed left
	Inked          int     // frames of ink on the screen left
	Shield         int     // frames of shield left
	Coins          int     // each one raises the top speed a little
	Burst          int     // frames of a coin's kick left
	BurstGap       int     // frames before a coin can kick again
	BurstSpeed     float32 // the kick, a multiplier the top speed allows meanwhile
	Bullet         int     // frames of the gopher rocket left
	Class          float32 // the race's class: the top speed as a multiple of MaxSpeed; 0 is 1
}

// top is the kart's top speed in the race's class, before its items.
func (k *Kart) top() float32 {
	if k.Class == 0 {
		return MaxSpeed
	}
	return MaxSpeed * k.Class
}

// Shielded reports whether the kart has its shield up.
func (k *Kart) Shielded() bool { return k.Shield > 0 }

// tick counts the timed states down.
func (k *Kart) tick() {
	if k.Star > 0 {
		k.Star--
	}
	if k.Bullet > 0 {
		k.Bullet--
	}
	if k.Slow > 0 {
		k.Slow--
	}
	if k.Inked > 0 {
		k.Inked--
	}
	if k.Burst > 0 {
		k.Burst--
	}
	if k.BurstGap > 0 {
		k.BurstGap--
	}
	if k.Shield > 0 {
		k.Shield--
	}
}

// OnGrass reports whether the kart is off the road.
func (k *Kart) OnGrass() bool { return k.X > RoadEdge || k.X < -RoadEdge }

// Update advances the kart by one Step on track t with input in.
func (k *Kart) Update(t *Track, in Input) {
	k.tick()
	if k.Spin > 0 {
		k.spinStep(t)
		return
	}
	if k.Bullet > 0 {
		k.bulletStep(t)
		return
	}
	// A pad boosts the kart as the item does; a slow patch holds it back
	// while it is on it.
	slowPatch := false
	if p := t.PadAt(k.Pos, k.X); p != nil {
		if p.Slow {
			slowPatch = true
		} else if k.Boost < PadBoost {
			k.Boost = PadBoost
		}
	}
	top := k.top()
	if k.Boost > 0 {
		k.Boost--
		top *= BoostSpeed
	}
	if k.Star > 0 {
		top *= StarSpeed
	}
	if k.Slow > 0 {
		top *= SlowSpeed
	}
	if slowPatch {
		top *= PadSlow
	}
	top *= 1 + CoinSpeed*float32(k.Coins)
	if k.Burst > 0 {
		top *= k.BurstSpeed
	}

	// Steering ramps so a digital pad still steers smoothly.
	target := float32(0)
	if in.Left {
		target -= 1
	}
	if in.Right {
		target += 1
	}
	rate := float32(SteerRate)
	if target == 0 {
		rate = SteerReturn
	}
	k.Steer = approach(k.Steer, target, rate*Step)

	speedPct := k.Speed / k.top()
	// Off the road or in a construction zone, unless boosting or a star.
	grass := (k.OnGrass() || t.InZone(k.Pos, k.X)) && k.Star == 0 && k.Boost == 0

	// Lateral movement: steering, then the curve pulling outward.
	dx := float32(SteerSpeed) * Step * speedPct
	k.X += dx * k.Steer
	seg := t.Segment(k.Pos)
	k.X -= dx * speedPct * seg.Curve * Centrifugal

	// The rail (no speed lost with a star).
	bounce := float32(RailBounce)
	if k.Star > 0 {
		bounce = 1
	}
	if k.X > RailX {
		k.X = RailX - RailPush
		k.Speed *= bounce
	} else if k.X < -RailX {
		k.X = -RailX + RailPush
		k.Speed *= bounce
	}

	// Longitudinal.
	accel := float32(Coast)
	switch {
	case in.Accel && grass:
		accel = GrassAccel
	case in.Accel:
		accel = Accel
	case in.Brake:
		accel = Brake
	}
	if grass && k.Speed > GrassMax*k.top()/MaxSpeed {
		accel = GrassDecel
	}
	if k.Boost > 0 {
		accel = Accel * 2
	}
	if slowPatch && accel > 0 {
		accel *= PadDrag
	}
	k.Speed += accel * Step
	if k.Speed < 0 {
		k.Speed = 0
	}
	if k.Speed > top {
		k.Speed = top
	}
	k.advance(t)
}

// bulletStep is a step of the gopher rocket: it flies to the middle of
// the road and holds BulletSpeed times the top speed, ignoring the input,
// the grass and the rail.
func (k *Kart) bulletStep(t *Track) {
	k.X = approach(k.X, 0, BulletTurn*Step)
	k.Steer = approach(k.Steer, 0, SteerReturn*Step)
	k.Speed = approach(k.Speed, k.top()*BulletSpeed, k.top()*Step*2)
	k.advance(t)
}

// spinStep is a step of a spinning kart: no control, wobbling, slowing
// down to SpinMinSpeed.
func (k *Kart) spinStep(t *Track) {
	k.Spin--
	k.Steer = spinWobble(k.Spin)
	k.X += k.Steer * 0.004
	if min := SpinMinSpeed * k.top() / MaxSpeed; k.Speed > min {
		k.Speed += (min - k.Speed) * 0.04
	}
	k.advance(t)
}

// Coast moves the kart on at the speed and steering it has, changing
// nothing else: what a console does with the other karts between two
// snapshots of a race the server runs, so that they keep going instead
// of standing still and then jumping.
func (k *Kart) Coast(t *Track) {
	if k.Spin > 0 {
		k.spinStep(t)
		return
	}
	if k.Bullet > 0 {
		k.bulletStep(t)
		return
	}
	speedPct := k.Speed / k.top()
	dx := float32(SteerSpeed) * Step * speedPct
	k.X += dx * k.Steer
	k.X -= dx * speedPct * t.Segment(k.Pos).Curve * Centrifugal
	if k.X > RailX {
		k.X = RailX - RailPush
	} else if k.X < -RailX {
		k.X = -RailX + RailPush
	}
	k.advance(t)
}

// advance moves the kart along the track, counting laps.
func (k *Kart) advance(t *Track) {
	k.Pos += k.Speed * Step
	if k.Pos >= t.Length() {
		k.Pos -= t.Length()
		k.Lap++
	}
}

func approach(v, target, step float32) float32 {
	if v < target {
		v += step
		if v > target {
			v = target
		}
	} else if v > target {
		v -= step
		if v < target {
			v = target
		}
	}
	return v
}
