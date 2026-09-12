package gskit

/*
#cgo LDFLAGS: -lgskit_toolkit -lgskit -ldmakit -lpng -ljpeg -lz
#include <stdlib.h>
#define _EE
#include <gsKit.h>
#include <gsToolkit.h>
*/
import "C"
import "fmt"

func InitGlobal() GSGlobal {
	return GSGlobal{native: C.gsKit_init_global_custom(
		C.int(GS_RENDER_QUEUE_OS_POOLSIZE),
		C.int(GS_RENDER_QUEUE_PER_POOLSIZE))}
}

func InitScreen(g GSGlobal) {
	C.gsKit_init_screen(g.toNative())
}

// VRAMAlloc allocates size bytes of VRAM (GSKIT_ALLOC_*) and returns the
// address. Call it after InitScreen, which takes the frame and Z buffers
// from the start of VRAM: after that no allocation can be at 0, which is
// gsKit's error value.
func VRAMAlloc(g GSGlobal, size int, typ int) (uint32, error) {
	addr := uint32(C.gsKit_vram_alloc(g.toNative(), C.uint(size), C.uchar(typ)))
	if addr == GSKIT_ALLOC_ERROR {
		return 0, fmt.Errorf("gskit: out of VRAM allocating %d bytes", size)
	}
	return addr, nil
}

// VRAMClear frees all VRAM allocations (gsKit's allocator is linear).
func VRAMClear(g GSGlobal) {
	C.gsKit_vram_clear(g.toNative())
}

// VRAMMark returns the allocator's position; VRAMRelease frees everything
// allocated after a mark, so textures loaded for one scene can be replaced
// by another's.
func VRAMMark(g GSGlobal) uint32 { return uint32(g.native.CurrentPointer) }

func VRAMRelease(g GSGlobal, mark uint32) { g.native.CurrentPointer = C.uint(mark) }

func SyncFlip(g GSGlobal) {
	C.gsKit_sync_flip(g.toNative())
}

func SetActive(g GSGlobal) {
	C.gsKit_setactive(g.toNative())
}

func Clear(gs GSGlobal, r, g, b, a, q byte) {
	C.gsKit_clear(gs.toNative(), C.ulonglong(GS_SETREG_RGBAQ(r, g, b, a, q)))
}

func QueueExec(g GSGlobal) {
	C.gsKit_queue_exec(g.toNative())
}

// SetTest applies one of the GS_ZTEST_*/GS_ATEST_*/GS_D_ATEST_* presets.
func SetTest(g GSGlobal, preset int) {
	C.gsKit_set_test(g.toNative(), C.uchar(preset))
}

// SetAlphaTest enables the alpha test: pixels whose alpha does not compare
// (GS_ATEST_* method) against ref are discarded.
func SetAlphaTest(g GSGlobal, method, ref int) {
	g.native.Test.ATST = C.uchar(method)
	g.native.Test.AREF = C.uchar(ref)
	C.gsKit_set_test(g.toNative(), GS_ATEST_ON)
}

// SetPrimAlpha sets the blending equation (GS_BLEND_* or GS_SETREG_ALPHA)
// for primitives drawn with PrimAlphaEnable, per pixel if perPixel.
func SetPrimAlpha(g GSGlobal, mode uint64, perPixel bool) {
	C.gsKit_set_primalpha(g.toNative(), C.ulonglong(mode), boolToCuchar(perPixel))
}

// PrimQuad draws a flat-colored quad; the vertices are in strip order
// (1-2 is one edge, 3-4 the opposite one).
func PrimQuad(g GSGlobal, x1, y1, x2, y2, x3, y3, x4, y4 float32, z int, color uint64) {
	C.gsKit_prim_quad_3d(g.toNative(),
		C.float(x1), C.float(y1), C.int(z),
		C.float(x2), C.float(y2), C.int(z),
		C.float(x3), C.float(y3), C.int(z),
		C.float(x4), C.float(y4), C.int(z),
		C.ulonglong(color))
}

// PrimQuadGouraud is PrimQuad with a color per vertex.
func PrimQuadGouraud(g GSGlobal, x1, y1, x2, y2, x3, y3, x4, y4 float32, z int, c1, c2, c3, c4 uint64) {
	C.gsKit_prim_quad_gouraud_3d(g.toNative(),
		C.float(x1), C.float(y1), C.int(z),
		C.float(x2), C.float(y2), C.int(z),
		C.float(x3), C.float(y3), C.int(z),
		C.float(x4), C.float(y4), C.int(z),
		C.ulonglong(c1), C.ulonglong(c2), C.ulonglong(c3), C.ulonglong(c4))
}

// SetScissor limits drawing to the pixels x1..x2, y1..y2 (inclusive) of
// the frame buffer until the next flip.
func SetScissor(g GSGlobal, x1, y1, x2, y2 int) {
	C.gsKit_set_scissor(g.toNative(), C.ulonglong(uint64(x1)|uint64(x2)<<16|uint64(y1)<<32|uint64(y2)<<48))
}
