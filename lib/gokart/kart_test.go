package gokart

import "testing"

func testTrack() *Track {
	t := &Track{}
	t.Straight(20)
	t.Curve(5, 10, 5, 4)
	t.Straight(20)
	return t
}

func TestAccelerateAndLap(t *testing.T) {
	tr := testTrack()
	var k Kart
	for i := 0; i < 60*20; i++ {
		c := tr.Segment(k.Pos).Curve
		k.Update(tr, Input{Accel: true, Right: c > 0, Left: c < 0})
	}
	if k.Speed != MaxSpeed {
		t.Fatalf("speed %v, want %v", k.Speed, float32(MaxSpeed))
	}
	if k.Lap < 1 {
		t.Fatalf("no lap after 20 s at full speed (pos %v)", k.Pos)
	}
	if k.Pos < 0 || k.Pos >= tr.Length() {
		t.Fatalf("pos %v out of range", k.Pos)
	}
}

func TestGrassSlowsDown(t *testing.T) {
	tr := &Track{}
	tr.Straight(100)
	k := Kart{Speed: MaxSpeed, X: 1.3}
	for i := 0; i < 60*3; i++ {
		k.Update(tr, Input{Accel: true})
	}
	if k.Speed > GrassMax+1 {
		t.Fatalf("speed on grass %v, want <= %v", k.Speed, float32(GrassMax))
	}
}

func TestRailStops(t *testing.T) {
	tr := testTrack()
	k := Kart{Speed: MaxSpeed}
	for i := 0; i < 60*3; i++ {
		k.Update(tr, Input{Accel: true, Right: true})
	}
	if k.X > RailX || k.X < 0 {
		t.Fatalf("x %v beyond the rail %v", k.X, float32(RailX))
	}
	if k.Speed >= MaxSpeed {
		t.Fatalf("no speed penalty at the rail")
	}
}

func TestCurvePullsOutward(t *testing.T) {
	tr := testTrack()
	k := Kart{Speed: MaxSpeed, Pos: 25 * SegmentLength}
	k.Update(tr, Input{Accel: true})
	if k.X >= 0 {
		t.Fatalf("a right curve should pull left, x %v", k.X)
	}
}

func TestSteerRamps(t *testing.T) {
	tr := testTrack()
	var k Kart
	k.Update(tr, Input{Left: true})
	if k.Steer >= 0 || k.Steer <= -1 {
		t.Fatalf("steer after one step %v", k.Steer)
	}
	for i := 0; i < 60; i++ {
		k.Update(tr, Input{Left: true})
	}
	if k.Steer != -1 {
		t.Fatalf("steer not at full lock: %v", k.Steer)
	}
}

func TestDriveLaps(t *testing.T) {
	tr := testTrack()
	tr.Curve(20, 40, 20, 5)
	r := NewRace(tr, 1, 5)
	k := &r.Karts[0]
	for i := 0; i < 60*30; i++ {
		r.Step([]Input{r.Drive(0, 0, 1)})
		if k.X > RailX || k.X < -RailX {
			t.Fatalf("bot hit the rail at step %d, x %v", i, k.X)
		}
	}
	if k.Lap < 2 {
		t.Fatalf("bot did %d laps in 30 s", k.Lap)
	}
}

func TestCollisionSlowsTheRearKart(t *testing.T) {
	tr := &Track{}
	tr.Straight(100)
	r := NewRace(tr, 2, 5)
	r.Karts[0] = Kart{Pos: 1000, X: 0, Speed: MaxSpeed / 2}
	r.Karts[1] = Kart{Pos: 1000 - KartLength/2, X: 0.1, Speed: MaxSpeed}
	r.Step(nil)
	if r.Karts[1].Speed > r.Karts[0].Speed {
		t.Fatalf("rear kart still faster: %v vs %v", r.Karts[1].Speed, r.Karts[0].Speed)
	}
	if r.Karts[0].Speed <= MaxSpeed/2 {
		t.Fatalf("front kart got no push: %v", r.Karts[0].Speed)
	}
	if len(r.Bumps) != 1 || r.Bumps[0] != (Bump{Rear: 1, Front: 0}) {
		t.Fatalf("bumps %v", r.Bumps)
	}
	if r.Karts[1].X <= 0.1 || r.Karts[0].X >= 0 {
		t.Fatalf("karts not pushed apart: %v %v", r.Karts[0].X, r.Karts[1].X)
	}
}

func TestPositions(t *testing.T) {
	tr := &Track{}
	tr.Straight(100)
	r := NewRace(tr, 3, 5)
	r.Karts[0] = Kart{Pos: 500, Lap: 1}
	r.Karts[1] = Kart{Pos: 19000, Lap: 0}
	r.Karts[2] = Kart{Pos: 600, Lap: 1}
	if p := []int{r.Position(0), r.Position(1), r.Position(2)}; p[0] != 2 || p[1] != 3 || p[2] != 1 {
		t.Fatalf("positions %v", p)
	}
}

func TestBotsRaceWithoutSticking(t *testing.T) {
	tr := testTrack()
	r := NewRace(tr, 5, 3)
	in := make([]Input, 5)
	for i := 0; i < 60*40; i++ {
		for j := range in {
			in[j] = r.Drive(j, float32(j%2)-0.5, 0.9+0.025*float32(j))
		}
		r.Step(in)
	}
	for j := range r.Karts {
		if r.Karts[j].Lap < 2 {
			t.Fatalf("kart %d only on lap %d after 40 s (speed %v)", j, r.Karts[j].Lap, r.Karts[j].Speed)
		}
	}
}

func TestRaceFinishes(t *testing.T) {
	tr := &Track{}
	tr.Straight(30)
	r := NewRace(tr, 1, 2)
	in := []Input{{Accel: true}}
	for i := 0; i < 60*60 && !r.Done(); i++ {
		r.Step(in)
	}
	if !r.Done() {
		t.Fatalf("race not done after 60 s, lap %d", r.Karts[0].Lap)
	}
	for i := 0; i < 60*10; i++ {
		r.Step(in)
	}
	if r.Karts[0].Speed != 0 {
		t.Fatalf("finished kart still moving at %v", r.Karts[0].Speed)
	}
}
