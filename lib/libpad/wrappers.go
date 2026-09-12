package libpad

/*
#cgo LDFLAGS: -lpad

#define _EE
#include <stdlib.h>
#include <malloc.h>
#include <string.h>
#include <tamtypes.h>
#include <kernel.h>

#include <libpad.h>
*/
import "C"
import (
	"fmt"
	"time"
	"unsafe"
)

type (
	Pad struct {
		buf    unsafe.Pointer            // 256 bytes, 64-byte aligned, written by the IOP
		status *C.struct_padButtonStatus // in C memory: padRead is called every frame
		port   int
		slot   int
	}

	ReadResult struct {
		Up, Down, Left, Right           bool
		L1, L2, R1, R2                  bool
		Triangle, Circle, Cross, Square bool
		Select, Start                   bool
	}
)

func Init() error {
	if C.padInit(0) != 1 {
		return fmt.Errorf("libpad: padInit failed")
	}
	return nil
}

// PortOpen opens a controller port and waits for the pad to become stable.
func PortOpen(port int, slot int) (*Pad, error) {
	p, err := Open(port, slot)
	if err != nil {
		return nil, err
	}
	deadline := time.Now().Add(5 * time.Second)
	for !p.Stable() {
		if time.Now().After(deadline) {
			state := p.State()
			p.Close()
			return nil, fmt.Errorf("libpad: pad %d/%d did not become stable (state %d)", port, slot, state)
		}
		time.Sleep(time.Millisecond)
	}
	return p, nil
}

// Open opens a controller port without waiting for a pad: one may be
// plugged in later (see Stable).
func Open(port int, slot int) (*Pad, error) {
	// libpad requires the pad buffer to be 64-byte aligned (it is written by
	// the IOP through DMA); with a misaligned buffer padPortOpen fails and
	// the pad never becomes stable.
	buf := unsafe.Pointer(C.memalign(64, 256))
	C.memset(buf, 0, 256)

	if C.padPortOpen(C.int(port), C.int(slot), buf) == 0 {
		C.free(buf)
		return nil, fmt.Errorf("libpad: padPortOpen(%d, %d) failed", port, slot)
	}
	return &Pad{
		buf:    buf,
		status: (*C.struct_padButtonStatus)(C.calloc(1, C.size_t(unsafe.Sizeof(C.struct_padButtonStatus{})))),
		port:   port,
		slot:   slot,
	}, nil
}

// State is the pad's state (PAD_STATE_*).
func (p *Pad) State() int { return int(C.padGetState(C.int(p.port), C.int(p.slot))) }

// Stable reports whether a pad is connected and answering.
func (p *Pad) Stable() bool { return p.State() == PAD_STATE_STABLE }

// Read returns the buttons held down. ok is false when the pad had no data
// this frame (the result is then all released).
func (p *Pad) Read() (r ReadResult, ok bool) {
	if C.padRead(C.int(p.port), C.int(p.slot), p.status) == 0 {
		return r, false
	}
	btns := p.status.btns // active low
	r.Up = btns&PAD_UP == 0
	r.Down = btns&PAD_DOWN == 0
	r.Left = btns&PAD_LEFT == 0
	r.Right = btns&PAD_RIGHT == 0
	r.L1 = btns&PAD_L1 == 0
	r.L2 = btns&PAD_L2 == 0
	r.R1 = btns&PAD_R1 == 0
	r.R2 = btns&PAD_R2 == 0
	r.Triangle = btns&PAD_TRIANGLE == 0
	r.Circle = btns&PAD_CIRCLE == 0
	r.Cross = btns&PAD_CROSS == 0
	r.Square = btns&PAD_SQUARE == 0
	r.Start = btns&PAD_START == 0
	r.Select = btns&PAD_SELECT == 0
	return r, true
}

// Close closes the port and frees the pad's buffers.
func (p *Pad) Close() {
	C.padPortClose(C.int(p.port), C.int(p.slot))
	C.free(p.buf)
	C.free(unsafe.Pointer(p.status))
	p.buf = nil
	p.status = nil
}
