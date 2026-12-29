package gokart

import "math/rand/v2"

// Race timing shared by every side.
const (
	Countdown = 180 // frames of start lights before the race
	Laps      = 3   // the default lap count
	MinLaps   = 3   // the range a chosen lap count is kept in
	MaxLaps   = 10
)

// Lane held by each bot, so they do not all drive the same line.
var botLanes = [...]float32{-0.5, 0.5, -0.5, 0.5, -0.3, 0.3, -0.6, 0.6}

// How hard the computer drivers are.
const (
	SkillEasy = iota
	SkillNormal
	SkillHard
	SkillCrazy
	Skills
)

var SkillNames = [Skills]string{"EASY", "NORMAL", "HARD", "CRAZY"}

// CrazyKMH is what the crazy bots get on top of everything else (a
// float: whole numbers would divide as integers below).
const CrazyKMH = 5.0

// A skill is what a profile changes: the top speed of the first and the
// last bot as a fraction of the player's, how late they react to the
// green light, how far their lane wanders, and how long they sit on an
// item before using it.
type skill struct {
	fast, slow float32
	delay      int
	wander     float32
	hold       int
}

var skills = [Skills]skill{
	SkillEasy:   {fast: 0.88, slow: 0.78, delay: 60, wander: 0.8, hold: 120},
	SkillNormal: {fast: 0.99, slow: 0.90, delay: 24, wander: 0.5, hold: 30},
	SkillHard:   {fast: 1.03, slow: 0.96, delay: 8, wander: 0.25, hold: 0},
	SkillCrazy:  {fast: 1.03 + CrazyKMH/TopKMH, slow: 0.96 + CrazyKMH/TopKMH, delay: 4, wander: 0.2, hold: 0},
}

// A Bot is a computer driver's personality for one race: its lane and
// top speed, a reaction delay at the start, and a lane offset that
// wanders every few seconds.
type Bot struct {
	lane, top float32
	delay     int // frames after green before it accelerates
	offset    float32
	next      int // frame of the next wander
	s         skill
}

// NewBot makes the n-th of a race's bots, one of of them, at the given
// skill: the first is the fastest, the last the slowest.
func NewBot(r *rand.Rand, n, of, level int) Bot {
	if level < 0 || level >= Skills {
		level = SkillNormal
	}
	s := skills[level]
	top := s.fast
	if of > 1 {
		top += (s.slow - s.fast) * float32(n) / float32(of-1)
	}
	return Bot{lane: botLanes[n%len(botLanes)], top: top, delay: r.IntN(s.delay + 1), s: s}
}

// Input is what the bot does at frame of the race for kart i of r.
func (b *Bot) Input(r *rand.Rand, race *Race, i, frame int) Input {
	if frame >= b.next {
		b.offset = (r.Float32() - 0.5) * b.s.wander
		b.next = frame + 120 + r.IntN(240)
	}
	in := race.Drive(i, b.lane+b.offset, b.top)
	if frame < Countdown+b.delay {
		in.Accel = false
	}
	if race.Karts[i].Held < b.s.hold {
		in.Use = false // slower to see the moment
	}
	return in
}
