package gokart

// Drive is a simple driver for kart i: throttle up to top (a fraction of
// MaxSpeed), steering against the curve ahead and back toward lane (in
// road half-widths), braking when the curve is too fast for full steer,
// and changing lane around a slower kart just ahead.
func (r *Race) Drive(i int, lane, top float32) Input {
	k := &r.Karts[i]
	ahead := r.Track.Segment(k.Pos + 4*SegmentLength).Curve
	speedPct := k.Speed / k.top()
	pull := speedPct * ahead * Centrifugal // steer needed to hold the line
	if j := r.blocker(i); j >= 0 {
		if r.Karts[j].X > k.X {
			lane = r.Karts[j].X - 0.55
		} else {
			lane = r.Karts[j].X + 0.55
		}
		if lane > RoadEdge {
			lane = RoadEdge
		} else if lane < -RoadEdge {
			lane = -RoadEdge
		}
	}
	if z := r.Track.ZoneAhead(k.Pos, lane, 30); z != nil {
		// Go around the closed part of the road.
		if z.X0 > -RoadEdge+KartWidth {
			lane = z.X0 - KartWidth*1.5
		} else {
			lane = z.X1 + KartWidth*1.5
		}
	} else if p := r.Track.PadAhead(k.Pos, lane, 25); p != nil {
		if p.Slow {
			// Around the slow patch, on whichever side is road.
			if p.X0 > -RoadEdge+KartWidth {
				lane = p.X0 - KartWidth*1.5
			} else {
				lane = p.X1 + KartWidth*1.5
			}
		} else {
			lane = (p.X0 + p.X1) / 2 // over the boost pad
		}
	}
	steer := pull + (lane-k.X)*1.5
	in := Input{Accel: speedPct < top, Left: steer < -0.05, Right: steer > 0.05}
	if pull > 0.9 || pull < -0.9 {
		in.Accel = false
		in.Brake = true
	}
	in.Use = k.Rolling == 0 && r.wantsToUse(i, ahead)
	return in
}

// wantsToUse decides when a bot fires its item: a missile with a kart in
// range ahead, oil with one close behind, boost on a gentle stretch, a
// shield at once.
func (r *Race) wantsToUse(i int, curveAhead float32) bool {
	k := &r.Karts[i]
	switch k.Item {
	case ItemMissile:
		for j := range r.Karts {
			if j != i && r.Track.Wrap(r.Karts[j].Pos-k.Pos) < 40*SegmentLength {
				return true
			}
		}
	case ItemRearMissile:
		for j := range r.Karts {
			if j != i && r.Track.Wrap(k.Pos-r.Karts[j].Pos) < 20*SegmentLength {
				return true
			}
		}
	case ItemInk:
		for j := range r.Karts {
			if j != i && r.Track.Wrap(r.Karts[j].Pos-k.Pos) < 30*SegmentLength {
				return true
			}
		}
	case ItemLightning, ItemStar, ItemSteal, ItemBullet, ItemCoin:
		return true
	case ItemBomb:
		for j := range r.Karts {
			if j != i && r.Track.Wrap(k.Pos-r.Karts[j].Pos) < 6*SegmentLength {
				return true
			}
		}
		return k.Held > 300
	case ItemOil, ItemFakeBox:
		// With someone close behind, or anyway within a few seconds,
		// preferably on a straight where it is hard to see coming.
		for j := range r.Karts {
			if j != i && r.Track.Wrap(k.Pos-r.Karts[j].Pos) < 6*SegmentLength {
				return true
			}
		}
		return k.Held > 240 && curveAhead < 1 && curveAhead > -1 || k.Held > 600
	case ItemBoost:
		return curveAhead < 2 && curveAhead > -2
	case ItemShield:
		return true
	}
	return false
}

// blocker returns a kart within a few segments ahead of kart i in its
// path, or -1.
func (r *Race) blocker(i int) int {
	k := &r.Karts[i]
	for j := range r.Karts {
		if j == i {
			continue
		}
		o := &r.Karts[j]
		d := r.Track.Wrap(o.Pos - k.Pos)
		dx := o.X - k.X
		if d < 3*SegmentLength && dx < KartWidth*1.5 && dx > -KartWidth*1.5 {
			return j
		}
	}
	return -1
}
