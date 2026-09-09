package gokart

import "math/rand/v2"

// Race timing shared by every side.
const (
	Countdown = 180 // frames of start lights before the race
	Laps      = 3
)

// Bot tuning: lane and top speed (fraction of MaxSpeed) by bot number.
var (
	botLanes = [...]float32{-0.5, 0.5, -0.5, 0.5, -0.3, 0.3, -0.6, 0.6}
	botTops  = [...]float32{0.99, 0.96, 0.93, 0.9, 0.95, 0.92, 0.94, 0.91}
)

// A Bot is a computer driver's personality for one race: a reaction
// delay at the start and a lane offset that wanders every few seconds.
type Bot struct {
	lane, top float32
	delay     int // frames after green before it accelerates
	offset    float32
	next      int // frame of the next wander
}

// NewBot makes the n-th bot of a race.
func NewBot(r *rand.Rand, n int) Bot {
	return Bot{lane: botLanes[n%len(botLanes)], top: botTops[n%len(botTops)], delay: r.IntN(24)}
}

// Input is what the bot does at frame of the race for kart i of r.
func (b *Bot) Input(r *rand.Rand, race *Race, i, frame int) Input {
	if frame >= b.next {
		b.offset = (r.Float32() - 0.5) * 0.5
		b.next = frame + 120 + r.IntN(240)
	}
	in := race.Drive(i, b.lane+b.offset, b.top)
	if frame < Countdown+b.delay {
		in.Accel = false
	}
	return in
}
