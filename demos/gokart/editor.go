package main

import (
	gokart "github.com/rgsilva/ps2go-demos/demos/gokart/sim"
	"github.com/rgsilva/ps2go/debug"
	"github.com/rgsilva/ps2go/gskit"
	"github.com/rgsilva/ps2go/libpad"
)

// nameChars are the characters a name slot is spun through.
const nameChars = " ABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"

// charText holds each of nameChars on its own: a slot is drawn from the
// table instead of cutting a string out every frame.
var charText [len(nameChars)]string

func init() {
	for i := range charText {
		charText[i] = nameChars[i : i+1]
	}
}

// The directions of the editor, each with its own repeat.
const (
	dirUp = iota
	dirDown
	dirLeft
	dirRight
	dirs
)

// A held direction repeats: the first after repeatFirst frames, then one
// every repeatEvery.
const (
	repeatFirst = 18
	repeatEvery = 5
)

// editor is the name entry, arcade style: NameLen slots of one
// character, spun with up and down and stepped through with left and
// right. The setup screen and the lobby share the one editor.
type editor struct {
	on   bool
	who  int                 // the console's player the name is for
	pad  int                 // the pad driving it
	slot int                 // the slot being spun
	idx  [gokart.NameLen]int // each slot's character, into nameChars
	old  string              // the name before the edit
	held [dirs]int           // frames each direction has been held
}

// step reports whether direction d acts this frame: the press itself,
// then the repeats while it is held.
func (e *editor) step(d int, down bool) bool {
	if !down {
		e.held[d] = 0
		return false
	}
	e.held[d]++
	if n := e.held[d]; n == 1 {
		return true
	} else if n > repeatFirst {
		return (n-1-repeatFirst)%repeatEvery == 0
	}
	return false
}

// open starts editing player who's name, driven by pad.
func (e *editor) open(who, pad int, name string) {
	e.on, e.who, e.pad, e.slot, e.old = true, who, pad, 0, name
	e.held = [dirs]int{}
	for i := range e.idx {
		e.idx[i] = 0
		if i < len(name) {
			e.idx[i] = charIndex(name[i])
		}
	}
}

// charIndex is c's place in nameChars, a space for anything else.
func charIndex(c byte) int {
	for i := 0; i < len(nameChars); i++ {
		if nameChars[i] == c {
			return i
		}
	}
	return 0
}

// text is the slots as a name.
func (e *editor) text() string {
	var b [gokart.NameLen]byte
	for i, c := range e.idx {
		b[i] = nameChars[c]
	}
	return string(b[:])
}

// stepEditor runs the editor on the pad that opened it; a screen calls
// it instead of reading its own controls while the editor is on, and an
// unplugged second pad drops the edit.
func (g *game) stepEditor(p libpad.ReadResult, ok bool) {
	e := &g.editor
	switch {
	case e.pad == 1 && g.ok2:
		g.stepName(g.in2, g.held2)
	case e.pad == 1 && !g.pad2Ready():
		g.names[e.who], e.on = e.old, false
	case e.pad == 0 && ok:
		g.stepName(p, g.held)
	}
}

// stepName runs the editor for a frame on its pad's input: up and down
// spin the slot, left and right move between slots, held down they keep
// going, X or Start confirm, Triangle cancels. The screen's own controls
// are left alone meanwhile.
func (g *game) stepName(p, held libpad.ReadResult) {
	e := &g.editor
	if e.step(dirUp, p.Up) {
		e.idx[e.slot] = (e.idx[e.slot] + 1) % len(nameChars)
	}
	if e.step(dirDown, p.Down) {
		e.idx[e.slot] = (e.idx[e.slot] + len(nameChars) - 1) % len(nameChars)
	}
	if e.step(dirRight, p.Right) {
		e.slot = (e.slot + 1) % gokart.NameLen
	}
	if e.step(dirLeft, p.Left) {
		e.slot = (e.slot + gokart.NameLen - 1) % gokart.NameLen
	}
	if (p.Cross && !held.Cross) || (p.Start && !held.Start) {
		g.names[e.who] = gokart.CleanName(e.text())
		e.on = false
		debug.Serialf("name %d %s\n", e.who, g.names[e.who])
	}
	if p.Triangle && !held.Triangle {
		g.names[e.who] = e.old
		e.on = false
	}
}

// draw draws the slots from (x, y), the one being spun in gold under a
// bar and blinking; the font's cell is the step from slot to slot.
func (e *editor) draw(r *renderer, x, y float32, frame int) {
	step := 2 * float32(r.font.CharWidth())
	for i, c := range e.idx {
		sx := x + step*float32(i)
		if i != e.slot {
			hudText(r, sx, y, 2, charText[c])
			continue
		}
		if frame%60 < 40 {
			hudGold(r, sx, y, 2, charText[c])
		} else {
			hudText(r, sx, y, 2, charText[c])
		}
		gold := gskit.GS_SETREG_RGBAQ(0xFF, 0xD0, 0x30, 0x80, 0)
		gskit.PrimSprite(r.gs, sx, y+17*r.sy, sx+step-4, y+19*r.sy, 5, gold)
	}
}

// drawNameHints draws the editor's keys on the two lines above y.
func drawNameHints(r *renderer, x, y float32) {
	hudText(r, x, y-20*r.sy, 2, "UP DOWN LETTER  < > SLOT")
	hudText(r, x, y, 2, "X OK  TRIANGLE CANCEL")
}
