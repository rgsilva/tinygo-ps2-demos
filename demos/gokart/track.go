package main

import gokart "github.com/rgsilva/ps2go-demos/demos/gokart/sim"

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

// spriteTable is the geometry of every kind on one course's sheet.
type spriteTable [kindLamp + 1]spriteDef

// spriteDefsDay is the layout of the forest and desert sheets: six cells
// of the same size, then the finish gantry on its own sheet.
var spriteDefsDay = spriteTable{
	kindPine:    {0, 0 * sceneryCell, 0, sceneryCell, sceneryCell, 1.6},
	kindTree:    {0, 1 * sceneryCell, 0, sceneryCell, sceneryCell, 1.6},
	kindRocks:   {0, 2 * sceneryCell, 0, sceneryCell, sceneryCell, 1.0},
	kindBoard:   {0, 3 * sceneryCell, 0, sceneryCell, sceneryCell, 1.3},
	kindCone:    {0, 4 * sceneryCell, 0, sceneryCell, sceneryCell, 0.17},
	kindBarrier: {0, 5 * sceneryCell, 0, sceneryCell, sceneryCell, 0.9},
	kindFinish:  {1, 0, 0, finishW, finishH, 3.6},
}

// spriteDefsCity is the night sheet: the concrete block takes two cells,
// being wide and driven right past, and the street lamp comes last.
var spriteDefsCity = spriteTable{
	kindPine:    {0, 0 * sceneryCell, 0, sceneryCell, sceneryCell, 1.6},
	kindTree:    {0, 1 * sceneryCell, 0, sceneryCell, sceneryCell, 1.6},
	kindRocks:   {0, 2 * sceneryCell, 0, 2 * sceneryCell, sceneryCell, 0.5},
	kindBoard:   {0, 4 * sceneryCell, 0, sceneryCell, sceneryCell, 1.3},
	kindCone:    {0, 5 * sceneryCell, 0, sceneryCell, sceneryCell, 0.17},
	kindBarrier: {0, 6 * sceneryCell, 0, sceneryCell, sceneryCell, 0.9},
	kindFinish:  {1, 0, 0, finishW, finishH, 3.6},
	kindLamp:    {0, 7 * sceneryCell, 0, sceneryCell, sceneryCell, 1.5},
}

// The look of each of gokart.Courses.
var themes = [...]*theme{&themeForest, &themeDesert, &themeCity}
