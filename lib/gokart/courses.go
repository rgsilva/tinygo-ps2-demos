package gokart

import "math/rand/v2"

// Prop kinds: what a prop looks like is the presentation's business.
const (
	KindPine = iota
	KindTree
	KindRocks
	KindBoard
	KindCone
	KindBarrier
	KindFinish
)

// A Course is a named track builder; every side of a race builds the
// same track from the same index.
type Course struct {
	Name  string
	Build func() *Track
}

var Courses = [...]Course{{"SUNNY LOOP", buildSunnyLoop}, {"HILL CLIMB", buildHillClimb}}

// flora is how the trees of a course are scattered: the gap between them
// in segments, and their size range relative to the sprite.
type flora struct {
	gap, gapVar int
	minScale    float32
	maxScale    float32
}

var (
	floraForest = flora{6, 6, 1, 1}
	floraDesert = flora{14, 20, 0.4, 0.75}
)

// scatter puts trees, rocks and billboards along t (no trees in front of
// the billboards), item boxes in loose groups at the box segments, and
// the finish gantry over segment 0.
func scatter(t *Track, r *rand.Rand, boxes []int, f flora) {
	n := len(t.Segments)
	t.AddProp(0, KindFinish, 0)
	boards := map[int]bool{}
	for i := 200; i < n; i += 250 + r.IntN(100) {
		t.AddProp(i, KindBoard, -2.6)
		for j := i - 16; j <= i+2; j++ {
			boards[j] = true
		}
	}
	tree := func(i int, kind int, x float32) {
		if x < 0 && boards[i] {
			return
		}
		t.AddPropScaled(i, kind, x, f.minScale+r.Float32()*(f.maxScale-f.minScale))
	}
	for i := 10; i < n; i += f.gap + r.IntN(f.gapVar) {
		kind := KindPine
		if r.IntN(3) == 0 {
			kind = KindTree
		}
		side := float32(1)
		if r.IntN(2) == 0 {
			side = -1
		}
		tree(i, kind, side*(2.3+r.Float32()*2))
		if r.IntN(2) == 0 {
			tree(i+3, kind, -side*(2.3+r.Float32()*2))
		}
	}
	for i := 40; i < n; i += 90 + r.IntN(120) {
		t.AddProp(i, KindRocks, 2.4)
	}
	for _, seg := range boxes {
		for _, x := range [...]float32{-0.65, 0, 0.65} {
			t.AddBox(seg+r.IntN(7), x+(r.Float32()-0.5)*0.1)
		}
	}
	// Lines of coins along a lane, between the box groups.
	for i := 120; i < n-40; i += 130 + r.IntN(120) {
		x := float32(r.IntN(3)-1) * 0.55
		for j := 0; j < 5; j++ {
			t.AddCoin(i+j*3, x)
		}
	}
}

// closeRoad puts a construction zone on the road with a barrier and
// cones around it.
func closeRoad(t *Track, from, to int, x0, x1 float32) {
	t.AddZone(from, to, x0, x1)
	t.AddObstacle(from-1, KindBarrier, (x0+x1)/2, 0.5, false)
	for i := from - 1; i < to; i += 3 {
		t.AddCone(i, x0)
		t.AddCone(i, x1)
	}
}

// buildSunnyLoop is the first circuit: about 1500 segments, trees along the
// way, a few rocks and billboards, the finish gantry over segment 0.
func buildSunnyLoop() *Track {
	t := &Track{}
	t.Straight(120)
	t.Curve(40, 60, 40, 3)
	t.Straight(60)
	t.Curve(30, 40, 30, -2)
	t.Straight(150)
	t.Curve(50, 100, 50, 4)
	t.Straight(40)
	t.Curve(30, 30, 30, -4)
	t.Straight(30)
	t.Curve(30, 30, 30, 4)
	t.Straight(60)
	t.Hill(50, 900)
	t.Hill(40, -900)
	t.Straight(50)
	t.Curve(60, 120, 60, -3)
	t.Straight(100)
	t.Curve(40, 40, 40, 2)
	t.Straight(80)

	scatter(t, rand.New(rand.NewPCG(7, 11)), []int{60, 330, 640, 900, 1210}, floraForest)
	return t
}

// buildHillClimb is the second circuit: hills, sharper curves, and a closed
// lane on the first straight.
func buildHillClimb() *Track {
	t := &Track{}
	t.Straight(80)
	t.Section(30, 40, 30, 4, 700)
	t.Section(20, 30, 20, -5, 0)
	t.Hill(60, -1100)
	t.Straight(40)
	t.Section(25, 25, 25, 5, 400)
	t.Section(25, 25, 25, -5, -400)
	t.Straight(60)
	t.Hill(90, 2600) // the big one
	t.Hill(70, -2200)
	t.Section(40, 60, 40, -4, 1300) // a long left, climbing
	t.Hill(50, -1300)
	t.Section(30, 30, 30, 6, 0)
	t.Straight(100)
	t.Hill(40, 600)
	t.Hill(40, -600)
	t.Section(30, 40, 30, -4, 0)
	t.Straight(60)
	closeRoad(t, 30, 50, 0.05, 1.05)
	scatter(t, rand.New(rand.NewPCG(19, 23)), []int{100, 400, 700, 950, 1150}, floraDesert)
	return t
}
