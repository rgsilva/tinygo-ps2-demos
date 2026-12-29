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
	KindLamp
)

// A Course is a named track builder; every side of a race builds the
// same track from the same index.
type Course struct {
	Name  string
	Build func() *Track
}

var Courses = [...]Course{{"SUNNY LOOP", buildSunnyLoop}, {"HILL CLIMB", buildHillClimb}, {"NEON CITY", buildNeonCity}}

// flora is how the trees of a course are scattered: the gap between them
// in segments, and their size range relative to the sprite.
type flora struct {
	gap, gapVar int
	minScale    float32
	maxScale    float32
	rockX       float32 // where the rocks go, 0 for a course without any
}

var (
	floraForest = flora{6, 6, 1, 1, 2.4}
	floraDesert = flora{14, 20, 0.4, 0.75, 2.4}
	// Trees between the lamps, in the dark; the city's blocks stand on
	// the road itself, so scatter leaves them alone.
	floraCity = flora{26, 14, 0.8, 1.1, 0}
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
	if f.rockX != 0 {
		for i := 40; i < n; i += 90 + r.IntN(120) {
			t.AddProp(i, KindRocks, f.rockX)
		}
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

// closeRoad puts a construction zone on the road with a barrier at its
// mouth and cones down both edges.
func closeRoad(t *Track, from, to int, x0, x1 float32) {
	t.AddZone(from, to, x0, x1)
	t.AddObstacle(from-1, KindBarrier, (x0+x1)/2, 0.5, false)
	for i := from - 1; i < to; i += 3 {
		t.AddCone(i, x0)
		t.AddCone(i, x1)
	}
}

// closeWorks closes the lane from x0 to x1 the way a road crew does:
// blocks staggered across its mouth, each row reaching further out than
// the one before, then cones down the edge that faces the open road. A
// knocked cone is sent in every snapshot after, so they stand step
// segments apart rather than the barrier's three.
func closeWorks(t *Track, from, to int, x0, x1 float32, step int) {
	t.AddZone(from, to, x0, x1)
	inner, outer := x0, x1
	if x1 < 0 {
		inner, outer = x1, x0
	}
	dir := float32(1)
	if outer < inner {
		dir = -1
	}
	// One block out on the far side of the lane, then another well along
	// it and over by the cones: a kart passes one on its inside and the
	// next on its outside.
	t.AddObstacle(from-20, KindRocks, inner+dir*0.66, 0.75, false)
	t.AddObstacle(from-6, KindRocks, inner+dir*0.2, 0.75, false)
	for i := from; i < to; i += step {
		t.AddCone(i, inner)
	}
}

// A bend turns by curve times its effective length over SegmentLength
// radians, the effective length being the hold plus about a third of
// the ease in and half of the ease out; a circuit turns a net 360
// degrees clockwise and its shape comes back to the line (see
// Track.Closure and the test that holds every course to it).

// buildSunnyLoop is the first circuit: a clockwise loop of about 1760
// segments, a kink on the way out, a long sweeper into the back
// straight with the hill, a chicane; trees along the way, a few rocks
// and billboards, the finish gantry over segment 0.
func buildSunnyLoop() *Track {
	t := &Track{}
	t.Straight(120)
	t.AddPad(58, 88, 0.1, 0.76, false) // the first pads, where nothing can go wrong
	t.Curve(40, 60, 40, 3.4)           // right, to the east
	t.Straight(30)
	t.Curve(30, 40, 30, -2) // a kink to the left
	t.Straight(150)
	t.Curve(50, 100, 50, 3.1) // the sweeper, to the south
	t.Straight(40)
	t.Curve(30, 30, 30, -4) // the chicane
	t.Straight(30)
	t.Curve(30, 30, 30, 4)
	t.Straight(20)
	t.Hill(50, 900)
	t.Hill(40, -900)
	t.Straight(20)
	t.Curve(60, 120, 60, 1.85) // to the west
	t.Straight(360)
	t.Curve(40, 40, 40, 4.3) // to the north, home
	t.Straight(144)

	scatter(t, rand.New(rand.NewPCG(7, 11)), []int{60, 330, 640, 900, 1210}, floraForest)
	return t
}

// buildHillClimb is the second circuit: a clockwise loop of about 1340
// segments with hills, a hairpin at the top of the big climb, sharper
// curves, and a closed lane on the first straight.
func buildHillClimb() *Track {
	t := &Track{}
	t.Straight(80)
	t.Section(30, 40, 30, 4.8, 700) // right, climbing
	t.Section(20, 30, 20, -3, 0)    // a kink to the left
	t.Hill(60, -1100)
	t.Section(25, 25, 25, 5, 400) // the chicane
	t.Section(25, 25, 25, -5, -400)
	t.Hill(90, 2600) // the big one
	t.Hill(70, -2200)
	t.Section(40, 70, 40, 6, 1300) // the hairpin, climbing
	t.Hill(50, -1300)
	t.Section(30, 30, 30, -3, 0) // left, to the south
	t.Straight(139)
	t.Hill(40, 600)
	t.Hill(40, -600)
	t.Section(30, 40, 30, 4.8, 0) // right, to the west
	t.Straight(288)
	t.Section(30, 40, 30, 4.95, 0) // right, to the north, home
	t.Straight(63)
	closeRoad(t, 30, 50, 0.05, 1.05)
	// A second closed lane on the left, right before the hairpin.
	closeRoad(t, 596, 616, -1.05, -0.05)
	t.AddPad(470, 500, -0.76, -0.1, false) // at the foot of the big climb
	t.AddPad(800, 836, -0.85, -0.19, true) // sand off the hairpin
	t.AddPad(1290, 1326, 0.19, 0.85, true) // and on the long straight
	scatter(t, rand.New(rand.NewPCG(19, 23)), []int{100, 400, 700, 950, 1150}, floraDesert)
	return t
}

// buildNeonCity is the third circuit: four right-angle turns around the
// city blocks, a chicane, a flyover, and the pads and patches thick on
// the ground.
func buildNeonCity() *Track {
	t := &Track{}
	t.Straight(140)
	t.Curve(40, 60, 40, 3.36) // the first block
	t.Straight(206)
	t.Curve(25, 25, 25, -4) // the chicane
	t.Curve(25, 25, 25, 4)
	t.Straight(60)
	t.Curve(40, 60, 40, 3.36) // the second block
	t.Hill(60, 900)           // the flyover
	t.Straight(80)
	t.Hill(60, -900)
	t.Straight(120)
	t.Curve(40, 60, 40, 3.36) // the third block
	t.Straight(100)
	t.Curve(30, 30, 30, -2.2) // a kink around a square
	t.Straight(80)
	t.Curve(30, 30, 30, 2.2)
	t.Straight(60)
	t.Curve(40, 60, 40, 3.36) // the last block, home
	t.Straight(218)

	// The night course gets the lot: pads on every straight, wet patches
	// at the chicane and on the far side, and a lane closed for works.
	t.AddPad(330, 370, 0.1, 0.76, false)
	t.AddPad(1060, 1100, -0.76, -0.1, false)
	t.AddPad(1900, 1940, 0.1, 0.76, false)
	t.AddPad(640, 676, -0.85, -0.19, true)
	t.AddPad(1310, 1346, 0.19, 0.85, true)
	// Lanes closed for works, marked by a concrete block and cones, the
	// way the desert's are by a barrier.
	closeWorks(t, 480, 504, 0.25, 1.05, 5)
	closeWorks(t, 1150, 1174, -1.05, -0.25, 5)
	closeWorks(t, 1720, 1744, 0.25, 1.05, 5)
	scatter(t, rand.New(rand.NewPCG(31, 37)), []int{120, 380, 700, 1000, 1300}, floraCity)
	// Street lights down both sides, staggered, at the road's edge.
	for i := 0; i < len(t.Segments)-23; i += 46 {
		t.AddProp(i, KindLamp, -1.9)
		t.AddProp(i+23, KindLamp, 1.9)
	}
	return t
}
