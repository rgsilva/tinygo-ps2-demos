package gskit

/*
#define _EE
#include <stdlib.h>
#include <gsKit.h>
*/
import "C"
import (
	"fmt"
	"unsafe"
)

// GSTexture is a gsKit texture (GSTEXTURE) in C memory.
type GSTexture struct {
	native   *C.struct_gsTexture
	data     []byte // keeps the pixel data alive while the native struct points at it
	clut     []byte // keeps the palette alive while the native struct points at it
	base     *GSTexture
	variants []*GSTexture
}

// NewTexture allocates a texture of the given size, pixel format (GS_PSM_*)
// and filter (GS_FILTER_*), without a CLUT. Upload it before drawing.
func NewTexture(width, height, psm, filter int) *GSTexture {
	t := (*C.struct_gsTexture)(C.calloc(1, C.size_t(unsafe.Sizeof(C.struct_gsTexture{}))))
	t.Width = C.uint(width)
	t.Height = C.uint(height)
	t.PSM = C.uchar(psm)
	t.Filter = C.uint(filter)
	return &GSTexture{native: t}
}

func (t *GSTexture) SetFilter(filter int) { t.native.Filter = C.uint(filter) }
func (t *GSTexture) Width() int           { return int(t.native.Width) }
func (t *GSTexture) Height() int          { return int(t.native.Height) }
func (t *GSTexture) PSM() int             { return int(t.native.PSM) }
func (t *GSTexture) VRAM() uint32         { return uint32(t.native.Vram) }

// Size is the texture's size in VRAM.
func (t *GSTexture) Size() int { return TextureSize(t.Width(), t.Height(), t.PSM()) }

// SetPalette attaches a 256-entry CT32 CSM1 palette to an indexed texture.
func (t *GSTexture) SetPalette(clut []byte) {
	if len(clut) != 256*4 {
		panic("gskit: palette is not 1024 bytes")
	}
	t.clut = clut
	t.native.Clut = (*C.uint)(unsafe.Pointer(&clut[0]))
	t.native.ClutPSM = C.uchar(GS_PSM_CT32)
	t.native.ClutStorageMode = C.uchar(C.GS_CLUT_STORAGE_CSM1)
}

// Variant returns a palette variant of t. Reupload the base to upload its
// pixels and every variant's palette after a VRAMRelease.
func (t *GSTexture) Variant(clut []byte) *GSTexture {
	if t.base != nil {
		panic("gskit: variants cannot have variants")
	}
	native := (*C.struct_gsTexture)(C.calloc(1, C.size_t(unsafe.Sizeof(C.struct_gsTexture{}))))
	*native = *t.native
	v := &GSTexture{native: native, data: t.data, base: t}
	v.SetPalette(clut)
	t.variants = append(t.variants, v)
	return v
}

// SendPalette sends the palette again to where it is in VRAM, after its
// bytes changed; a base sends its variants' palettes too.
func (t *GSTexture) SendPalette() {
	if t.native.VramClut != 0 && len(t.clut) == 256*4 {
		C.gsKit_texture_send((*C.uint)(unsafe.Pointer(&t.clut[0])), 16, 16, t.native.VramClut, C.uint(GS_PSM_CT32), 1, C.GS_CLUT_PALLETE)
	}
	for _, v := range t.variants {
		v.SendPalette()
	}
}

// Upload sends the pixel data (raw, in the texture's format, 16-byte
// aligned) to VRAM, allocating the VRAM on the first call.
func (t *GSTexture) Upload(gs GSGlobal, data []byte) error {
	if t.base != nil {
		return t.base.Upload(gs, data)
	}
	if len(data) == 0 {
		return fmt.Errorf("gskit: empty texture data")
	}
	t.data = data
	t.native.Mem = (*C.uint)(unsafe.Pointer(&data[0]))
	if t.native.Vram == 0 {
		vram, err := VRAMAlloc(gs, t.Size(), GSKIT_ALLOC_USERBUFFER)
		if err != nil {
			return err
		}
		t.native.Vram = C.uint(vram)
	}
	if err := t.uploadSelf(gs); err != nil {
		return err
	}
	for _, v := range t.variants {
		v.native.Vram = t.native.Vram
		v.native.VramClut = 0
		v.data = t.data
		v.native.Mem = t.native.Mem
		if err := v.uploadSelf(gs); err != nil {
			return err
		}
	}
	return nil
}

func (t *GSTexture) uploadSelf(gs GSGlobal) error {
	if t.PSM() == GS_PSM_T8 {
		if len(t.clut) != 256*4 {
			return fmt.Errorf("gskit: T8 texture has no 1024-byte palette")
		}
		if t.native.VramClut == 0 {
			vram, err := VRAMAlloc(gs, 256*4, GSKIT_ALLOC_USERBUFFER)
			if err != nil {
				return err
			}
			t.native.VramClut = C.uint(vram)
		}
	}
	C.gsKit_texture_upload(gs.toNative(), t.native)
	return nil
}

// SetData attaches the pixel data without uploading it (for Reupload).
func (t *GSTexture) SetData(data []byte) { t.data = data }

// Reupload sends the texture's data into newly allocated VRAM, after a
// VRAMRelease, or for the first time after SetData.
func (t *GSTexture) Reupload(gs GSGlobal) error {
	if t.base != nil {
		return t.base.Reupload(gs)
	}
	t.native.Vram = 0
	t.native.VramClut = 0
	return t.Upload(gs, t.data)
}

// Free releases the texture's C memory. Its VRAM stays allocated (see
// VRAMClear).
func (t *GSTexture) Free() {
	C.free(unsafe.Pointer(t.native))
	t.native = nil
	t.data = nil
	t.clut = nil
}

func TextureSize(width, height, psm int) int {
	return int(C.gsKit_texture_size(C.int(width), C.int(height), C.int(psm)))
}

// PrimSpriteTexture3D draws the texture region (u1,v1)-(u2,v2) as the
// sprite (x1,y1)-(x2,y2) at depth iz, modulated by color (GS_SETREG_RGBAQ).
func PrimSpriteTexture3D(
	gs GSGlobal,
	tex *GSTexture,
	x1, y1 float32, iz1 int, u1, v1 float32,
	x2, y2 float32, iz2 int, u2, v2 float32,
	color uint64,
) {
	C.gsKit_prim_sprite_texture_3d(
		gs.toNative(),
		tex.native,
		C.float(x1), C.float(y1), C.int(iz1),
		C.float(u1), C.float(v1),
		C.float(x2), C.float(y2), C.int(iz2),
		C.float(u2), C.float(v2),
		C.ulonglong(color),
	)
}

// PrimSprite draws a flat-colored rectangle (x1,y1)-(x2,y2) at depth z.
func PrimSprite(gs GSGlobal, x1, y1, x2, y2 float32, z int, color uint64) {
	C.gsKit_prim_sprite(gs.toNative(), C.float(x1), C.float(y1), C.float(x2), C.float(y2), C.int(z), C.ulonglong(color))
}

// PrimQuadTexture draws a textured quad; the vertices are in strip order
// (1-2 is one edge, 3-4 the opposite one), each with its texture
// coordinates, modulated by color. The mapping is affine, not
// perspective-correct.
func PrimQuadTexture(gs GSGlobal, tex *GSTexture,
	x1, y1, u1, v1, x2, y2, u2, v2, x3, y3, u3, v3, x4, y4, u4, v4 float32, z int, color uint64) {
	C.gsKit_prim_quad_texture_3d(gs.toNative(), tex.native,
		C.float(x1), C.float(y1), C.int(z), C.float(u1), C.float(v1),
		C.float(x2), C.float(y2), C.int(z), C.float(u2), C.float(v2),
		C.float(x3), C.float(y3), C.int(z), C.float(u3), C.float(v3),
		C.float(x4), C.float(y4), C.int(z), C.float(u4), C.float(v4),
		C.ulonglong(color))
}
