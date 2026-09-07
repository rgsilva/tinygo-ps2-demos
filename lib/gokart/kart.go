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
)

// Input is what a driver asks for in one step.
type Input struct {
	Accel bool
	Brake bool
	Left  bool
	Right bool
}

// Kart is one racer's state.
type Kart struct {
	Pos   float32 // distance along the track, 0 <= Pos < Length
	X     float32 // lateral offset in road half-widths, 0 is the center
	Speed float32 // world units per second
	Steer float32 // -1 (left) .. 1 (right), ramped from the input
	Lap   int     // completed laps
	Color int     // kart sheet
}

// OnGrass reports whether the kart is off the road.
func (k *Kart) OnGrass() bool { return k.X > RoadEdge || k.X < -RoadEdge }

// Update advances the kart by one Step on track t with input in.
func (k *Kart) Update(t *Track, in Input) {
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

	speedPct := k.Speed / MaxSpeed
	grass := k.OnGrass()

	// Lateral movement: steering, then the curve pulling outward.
	dx := float32(SteerSpeed) * Step * speedPct
	k.X += dx * k.Steer
	seg := t.Segment(k.Pos)
	k.X -= dx * speedPct * seg.Curve * Centrifugal

	// The rail.
	if k.X > RailX {
		k.X = RailX - RailPush
		k.Speed *= RailBounce
	} else if k.X < -RailX {
		k.X = -RailX + RailPush
		k.Speed *= RailBounce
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
	if grass && k.Speed > GrassMax {
		accel = GrassDecel
	}
	k.Speed += accel * Step
	if k.Speed < 0 {
		k.Speed = 0
	}
	if k.Speed > MaxSpeed {
		k.Speed = MaxSpeed
	}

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
