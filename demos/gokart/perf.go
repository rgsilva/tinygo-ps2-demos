package main

import (
	"fmt"
	"runtime"
	"time"

	gokart "github.com/rgsilva/ps2go-demos/demos/gokart/sim"
	"github.com/rgsilva/ps2go/debug"
)

const (
	framePeriod = time.Second / 60
	lateFrame   = framePeriod * 3 / 2 // a frame that missed its vsync
	perfWindow  = 60                  // frames between reports
	// Allocation counts on the HUD's line. Reading them walks the heap
	// (14 ms, a dropped frame of its own), so it is off unless something
	// is being measured; the race totals below are free and always on.
	perfMem = false
)

// perf watches what a player sees as a stutter: frames that miss their
// vsync, gaps in the stream of snapshots, and the collector, which runs
// in the middle of a frame once enough has been allocated.
type perf struct {
	last   time.Time     // when the last frame's drawing began
	work   time.Duration // CPU time of the last frame
	worst  time.Duration // the longest frame of the window
	late   int           // frames that missed a vsync, this window
	gap    int           // frames since the last snapshot
	gapAt  int           // the longest gap of the window
	burst  int           // the most snapshots that arrived in one frame
	behind int           // frames the state has fallen behind since the race began
	skew   int           // the console's clock against the server's, at the first snapshot
	tick0  int           // the tick applied when the window began
	ticks  int           // ticks the state advanced in the last window
	jump   float32       // the largest correction a snapshot made to another kart
	pop    float32       // and to the player's own, both in kart lengths
	slow   float32       // the least a kart advanced in a frame, against its own speed
	fast   float32       // and the most
	n      int           // frames of the window so far

	alloc  uint64 // bytes allocated when the window began
	gcs    uint32 // collections then
	kb     int    // kilobytes allocated a second, at the last report
	newGCs int    // collections in the last window
	stats  runtime.MemStats
	text   string // the HUD's line, rebuilt at each report

	tick      int    // the last tick applied
	raceAlloc uint64 // bytes allocated when the race started
	raceGCs   uint32
	raceFrom  int
}

// endWork closes the frame's CPU time, before the wait for the vsync.
func (p *perf) endWork() {
	if !p.last.IsZero() {
		p.work = time.Since(p.last)
		if p.work > p.worst {
			p.worst = p.work
		}
	}
}

// frame starts a frame, just after the vsync: it counts the one that
// ended and reports every perfWindow frames.
func (p *perf) frame(online bool, predict bool) {
	now := time.Now()
	if !p.last.IsZero() {
		if now.Sub(p.last) > lateFrame {
			p.late++
		}
	}
	p.last = now
	p.gap++
	if p.gap > p.gapAt {
		p.gapAt = p.gap
	}
	p.n++
	if p.n < perfWindow {
		return
	}
	mem := ""
	if perfMem {
		runtime.ReadMemStats(&p.stats)
		if p.alloc > 0 {
			p.kb = int((p.stats.TotalAlloc - p.alloc) * 60 / uint64(p.n) / 1024)
			p.newGCs = int(p.stats.NumGC - p.gcs)
		}
		p.alloc, p.gcs = p.stats.TotalAlloc, p.stats.NumGC
		mem = fmt.Sprintf("  %d KB/S  GC %d", p.kb, p.newGCs)
	}
	net := ""
	if online {
		net = fmt.Sprintf("  GAP %d  JUMP %.1f  POP %.2f  FLOW %.1f-%.1f  PRED %s",
			p.gapAt, p.jump, p.pop, p.slow, p.fast, onOff(predict))
	}
	p.text = fmt.Sprintf("%.1f MS  PEAK %.1f  LATE %d%s%s", ms(p.work), ms(p.worst), p.late, mem, net)
	if online {
		debug.Serialf("perf: %s  BEHIND %d  TICKS %d\n", p.text, p.behind, p.ticks)
	} else {
		debug.Serialf("perf: %s\n", p.text)
	}
	p.ticks = p.tick - p.tick0
	p.tick0 = p.tick
	p.worst, p.late, p.gapAt, p.burst, p.jump, p.pop, p.n = 0, 0, 0, 0, 0, 0, 0
	p.slow, p.fast = -1, 0
}

// correction notes how far a snapshot moved a kart that the console had
// been guessing at, in kart lengths: what a player sees as a jump.
func (p *perf) correction(d float32) {
	if d < 0 {
		d = -d
	}
	if d /= gokart.KartLength; d > p.jump {
		p.jump = d
	}
}

// popped notes how far the server moved the player's own kart from
// where the console was about to draw it.
func (p *perf) popped(d float32) {
	if d < 0 {
		d = -d
	}
	if d /= gokart.KartLength; d > p.pop {
		p.pop = d
	}
}

// flow notes how far a kart moved in a frame against the distance its
// own speed calls for: 1 is smooth, 0 is a kart standing still waiting
// for the network, 2 is one making up for it afterwards.
func (p *perf) flow(moved, speed float32) {
	if speed <= 0 {
		return
	}
	r := moved / (speed * gokart.Step)
	if p.slow < 0 || r < p.slow {
		p.slow = r
	}
	if r > p.fast {
		p.fast = r
	}
}

// snapshot notes the server's state arriving: how many came at once,
// and how far the state has fallen behind the server since the race
// began (the console's clock runs at the server's rate, so the two only
// drift apart when snapshots are lost or read late).
func (p *perf) snapshot(tick, frame, clump int) {
	p.gap = 0
	p.tick = tick
	if clump > p.burst {
		p.burst = clump
	}
	if p.skew == 0 {
		p.skew = frame - p.raceFrom - tick
		p.tick0 = tick
	}
	if b := frame - p.raceFrom - tick - p.skew; b > p.behind {
		p.behind = b
	}
}

// race reads the heap on the way into and out of a race, where a screen
// is fading and a lost frame does not show, and reports what the race
// allocated and how often the collector ran.
func (p *perf) race(entering bool, frame int) {
	runtime.ReadMemStats(&p.stats)
	if entering {
		p.gap, p.gapAt, p.burst, p.behind, p.skew, p.tick, p.tick0, p.jump = 0, 0, 0, 0, 0, 0, 0, 0
		p.slow, p.fast = -1, 0
		p.raceAlloc, p.raceGCs, p.raceFrom = p.stats.TotalAlloc, p.stats.NumGC, frame
		return
	}
	if n := frame - p.raceFrom; n > 0 {
		kb := (p.stats.TotalAlloc - p.raceAlloc) / 1024
		debug.Serialf("perf race: %d frames, %d KB (%d KB/s), %d collections\n",
			n, kb, kb*60/uint64(n), p.stats.NumGC-p.raceGCs)
	}
}

func ms(d time.Duration) float32 { return float32(d.Microseconds()) / 1000 }

func onOff(v bool) string {
	if v {
		return "ON"
	}
	return "OFF"
}
