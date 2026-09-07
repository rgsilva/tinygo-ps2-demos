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
	var k Kart
	for i := 0; i < 60*30; i++ {
		k.Update(tr, Drive(tr, &k, 0))
		if k.X > RailX || k.X < -RailX {
			t.Fatalf("bot hit the rail at step %d, x %v", i, k.X)
		}
	}
	if k.Lap < 2 {
		t.Fatalf("bot did %d laps in 30 s", k.Lap)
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
