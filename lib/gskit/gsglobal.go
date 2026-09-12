package gskit

/*
#define _EE
#include <gsKit.h>
*/
import "C"

// GSGlobal is gsKit's global state (GSGLOBAL). Reads and writes go straight
// to the native struct, so nothing gsKit changes itself is lost.
type GSGlobal struct {
	native *C.struct_gsGlobal
}

func (g GSGlobal) toNative() *C.struct_gsGlobal { return g.native }

func (g GSGlobal) Width() int            { return int(g.native.Width) }
func (g GSGlobal) Height() int           { return int(g.native.Height) }
func (g GSGlobal) PSM() int              { return int(g.native.PSM) }
func (g GSGlobal) PSMZ() int             { return int(g.native.PSMZ) }
func (g GSGlobal) DoubleBuffering() bool { return g.native.DoubleBuffering != 0 }
func (g GSGlobal) ZBuffering() bool      { return g.native.ZBuffering != 0 }
func (g GSGlobal) PrimAlphaEnable() bool { return g.native.PrimAlphaEnable != 0 }
func (g GSGlobal) PrimAlpha() uint64     { return uint64(g.native.PrimAlpha) }

// The mode settings take effect at InitScreen.
func (g GSGlobal) SetWidth(w int)            { g.native.Width = C.int(w) }
func (g GSGlobal) SetHeight(h int)           { g.native.Height = C.int(h) }
func (g GSGlobal) SetPSM(psm int)            { g.native.PSM = C.int(psm) }
func (g GSGlobal) SetPSMZ(psmz int)          { g.native.PSMZ = C.int(psmz) }
func (g GSGlobal) SetDoubleBuffering(b bool) { g.native.DoubleBuffering = boolToCuchar(b) }
func (g GSGlobal) SetZBuffering(b bool)      { g.native.ZBuffering = boolToCuchar(b) }
func (g GSGlobal) SetPrimAlphaEnable(b bool) { g.native.PrimAlphaEnable = boolToCint(b) }
func (g GSGlobal) SetInterlace(v int)        { g.native.Interlace = C.short(v) }
func (g GSGlobal) SetField(v int)            { g.native.Field = C.short(v) }

// SetOffset moves the window offset the primitives are placed with
// (2048*16, 2048*16 puts 0,0 at the buffer's top left): a view drawn
// lower in the buffer keeps its own 0,0.
func (g GSGlobal) SetOffset(x, y int) {
	g.native.OffsetX = C.int(x)
	g.native.OffsetY = C.int(y)
}

// Offset is the window offset in 1/16 pixels (see SetOffset).
func (g GSGlobal) Offset() (x, y int) { return int(g.native.OffsetX), int(g.native.OffsetY) }

// SetDithering turns dithering on for 16-bit frame buffers, with the
// matrix, at the next InitScreen.
func (g GSGlobal) SetDithering(on bool, matrix [16]int8) {
	g.native.Dithering = boolToCuchar(on)
	for i, v := range matrix {
		g.native.DitherMatrix[i] = C.schar(v)
	}
}
