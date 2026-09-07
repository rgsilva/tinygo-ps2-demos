package main

import (
	"math/rand/v2"

	"ps2go/lib/gokart"
)

// Prop kinds: cells of the scenery sheet, then the finish gantry.
const (
	kindPine = iota
	kindTree
	kindRocks
	kindBoard
	kindFinish
)

// Sprite geometry per prop kind: sheet, cell and world width in road
// half-widths (the height follows the cell's aspect).
type spriteDef struct {
	sheet      int // 0 scenery, 1 finish
	u, v, w, h float32
	worldW     float32
}

var spriteDefs = [...]spriteDef{
	kindPine:   {0, 0 * sceneryCell, 0, sceneryCell, sceneryCell, 1.6},
	kindTree:   {0, 1 * sceneryCell, 0, sceneryCell, sceneryCell, 1.6},
	kindRocks:  {0, 2 * sceneryCell, 0, sceneryCell, sceneryCell, 1.0},
	kindBoard:  {0, 3 * sceneryCell, 0, sceneryCell, sceneryCell, 1.3},
	kindFinish: {1, 0, 0, finishW, finishH, 3.6},
}

// buildTrack is the first circuit: about 1500 segments, trees along the
// way, a few rocks and billboards, the finish gantry over segment 0.
func buildTrack() *gokart.Track {
	t := &gokart.Track{}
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
	t.Straight(200)
	t.Curve(60, 120, 60, -3)
	t.Straight(100)
	t.Curve(40, 40, 40, 2)
	t.Straight(80)

	t.AddProp(0, kindFinish, 0)
	r := rand.New(rand.NewPCG(7, 11))
	n := len(t.Segments)

	// Billboards on the left, with nothing on that side in front of them.
	boards := map[int]bool{}
	for i := 200; i < n; i += 250 + r.IntN(100) {
		t.AddProp(i, kindBoard, -2.6)
		for j := i - 16; j <= i+2; j++ {
			boards[j] = true
		}
	}
	tree := func(i int, kind int, x float32) {
		if x < 0 && boards[i] {
			return
		}
		t.AddProp(i, kind, x)
	}
	for i := 10; i < n; i += 6 + r.IntN(6) {
		kind := kindPine
		if r.IntN(3) == 0 {
			kind = kindTree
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
		t.AddProp(i, kindRocks, 2.4)
	}
	// Item boxes in loose groups of three, one per lane, a few segments apart.
	for _, seg := range [...]int{60, 330, 640, 900, 1210} {
		for _, x := range [...]float32{-0.6, 0, 0.6} {
			t.AddBox(seg+r.IntN(7), x+(r.Float32()-0.5)*0.2)
		}
	}
	return t
}
