package main

import (
	"fmt"
	"runtime"
	"time"

	"ps2go/lib/debug"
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
	last  time.Time     // when the last frame's drawing began
	work  time.Duration // CPU time of the last frame
	worst time.Duration // the longest frame of the window
	late  int           // frames that missed a vsync, this window
	gap   int           // frames since the last snapshot
	gapAt int           // the longest gap of the window
	n     int           // frames of the window so far

	alloc  uint64 // bytes allocated when the window began
	gcs    uint32 // collections then
	kb     int    // kilobytes allocated a second, at the last report
	newGCs int    // collections in the last window
	stats  runtime.MemStats
	text   string // the HUD's line, rebuilt at each report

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
		net = fmt.Sprintf("  GAP %d  PRED %s", p.gapAt, onOff(predict))
	}
	p.text = fmt.Sprintf("%.1f MS  PEAK %.1f  LATE %d%s%s", ms(p.work), ms(p.worst), p.late, mem, net)
	debug.Serialf("perf: %s\n", p.text)
	p.worst, p.late, p.gapAt, p.n = 0, 0, 0, 0
}

// snapshot notes that the server's state arrived.
func (p *perf) snapshot() { p.gap = 0 }

// race reads the heap on the way into and out of a race, where a screen
// is fading and a lost frame does not show, and reports what the race
// allocated and how often the collector ran.
func (p *perf) race(entering bool, frame int) {
	runtime.ReadMemStats(&p.stats)
	if entering {
		p.gap, p.gapAt = 0, 0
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
