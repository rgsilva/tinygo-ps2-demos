package main

import "ps2go/lib/gokart"

// Prop kinds: cells of the scenery sheet, then the finish gantry.
const (
	kindPine    = gokart.KindPine
	kindTree    = gokart.KindTree
	kindRocks   = gokart.KindRocks
	kindBoard   = gokart.KindBoard
	kindCone    = gokart.KindCone
	kindBarrier = gokart.KindBarrier
	kindFinish  = gokart.KindFinish
	kindLamp    = gokart.KindLamp
)

// Sprite geometry per prop kind: sheet, cell and world width in road
// half-widths (the height follows the cell's aspect).
type spriteDef struct {
	sheet      int // 0 scenery, 1 finish
	u, v, w, h float32
	worldW     float32
}

var spriteDefs = [...]spriteDef{
	kindPine:    {0, 0 * sceneryCell, 0, sceneryCell, sceneryCell, 1.6},
	kindTree:    {0, 1 * sceneryCell, 0, sceneryCell, sceneryCell, 1.6},
	kindRocks:   {0, 2 * sceneryCell, 0, sceneryCell, sceneryCell, 1.0},
	kindBoard:   {0, 3 * sceneryCell, 0, sceneryCell, sceneryCell, 1.3},
	kindCone:    {0, 4 * sceneryCell, 0, sceneryCell, sceneryCell, 0.17},
	kindBarrier: {0, 5 * sceneryCell, 0, sceneryCell, sceneryCell, 0.9},
	kindFinish:  {1, 0, 0, finishW, finishH, 3.6},
	kindLamp:    {0, 6 * sceneryCell, 0, sceneryCell, sceneryCell, 1.5},
}

// The look of each of gokart.Courses.
var themes = [...]*theme{&themeForest, &themeDesert, &themeCity}
