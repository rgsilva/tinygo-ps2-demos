package gokart

// Drive is a simple driver for k: full throttle, steering against the
// curve ahead and back toward lane (in road half-widths), braking when the
// curve is too fast for full steer.
func Drive(t *Track, k *Kart, lane float32) Input {
	ahead := t.Segment(k.Pos + 4*SegmentLength).Curve
	speedPct := k.Speed / MaxSpeed
	pull := speedPct * ahead * Centrifugal // steer needed to hold the line
	steer := pull + (lane-k.X)*1.5
	in := Input{Accel: true, Left: steer < -0.05, Right: steer > 0.05}
	if pull > 0.9 || pull < -0.9 {
		in.Accel = false
		in.Brake = true
	}
	return in
}
