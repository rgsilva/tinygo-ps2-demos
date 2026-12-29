package proto

import (
	"encoding/binary"
	"errors"
	"math"

	gokart "github.com/rgsilva/ps2go-demos/demos/gokart/sim"
)

// A writer appends little-endian fields to a message.
type writer struct{ b []byte }

func (w *writer) u8(v int)      { w.b = append(w.b, byte(v)) }
func (w *writer) i8(v int)      { w.b = append(w.b, byte(int8(v))) }
func (w *writer) u16(v int)     { w.b = binary.LittleEndian.AppendUint16(w.b, uint16(v)) }
func (w *writer) u32(v uint32)  { w.b = binary.LittleEndian.AppendUint32(w.b, v) }
func (w *writer) u64(v uint64)  { w.b = binary.LittleEndian.AppendUint64(w.b, v) }
func (w *writer) f32(v float32) { w.u32(math.Float32bits(v)) }
func (w *writer) x(v float32)   { w.i8(int(v*XScale + 0.5*sign(v))) }

// frac carries a value of about -1..1 in hundredths, mul one of 0..2.5.
func (w *writer) frac(v float32) { w.i8(int(v*100 + 0.5*sign(v))) }
func (w *writer) mul(v float32)  { w.u8(int(v*100 + 0.5)) }
func (w *writer) flag(v bool) {
	if v {
		w.u8(1)
	} else {
		w.u8(0)
	}
}

// name writes gokart.NameLen bytes of ASCII, padded with spaces.
func (w *writer) name(s string) {
	if len(s) > gokart.NameLen {
		s = s[:gokart.NameLen]
	}
	w.b = append(w.b, s...)
	for i := len(s); i < gokart.NameLen; i++ {
		w.b = append(w.b, ' ')
	}
}

// A reader takes the fields back; short reads set err and return zeros.
type reader struct {
	b   []byte
	err error
}

func (r *reader) take(n int) []byte {
	if r.err != nil || len(r.b) < n {
		r.err = ErrShort
		return make([]byte, n)
	}
	v := r.b[:n]
	r.b = r.b[n:]
	return v
}
func (r *reader) u8() int       { return int(r.take(1)[0]) }
func (r *reader) i8() int       { return int(int8(r.take(1)[0])) }
func (r *reader) u16() int      { return int(binary.LittleEndian.Uint16(r.take(2))) }
func (r *reader) u32() uint32   { return binary.LittleEndian.Uint32(r.take(4)) }
func (r *reader) u64() uint64   { return binary.LittleEndian.Uint64(r.take(8)) }
func (r *reader) f32() float32  { return math.Float32frombits(r.u32()) }
func (r *reader) x() float32    { return float32(r.i8()) / XScale }
func (r *reader) frac() float32 { return float32(r.i8()) / 100 }
func (r *reader) mul() float32  { return float32(r.u8()) / 100 }
func (r *reader) flag() bool    { return r.u8() != 0 }
func (r *reader) done() error   { return r.err }
func (r *reader) count() int    { return r.u8() }
func (w *writer) count(n int)   { w.u8(n) }

// list reads a counted list of kart numbers back into l: a method, not
// a closure, which the console would allocate on every snapshot.
func (r *reader) list(l []int) []int {
	l = fit(l, r.count())
	for i := range l {
		l[i] = r.u8()
	}
	return l
}

// name reads one back without its padding.
func (r *reader) name() string {
	b := r.take(gokart.NameLen)
	for len(b) > 0 && b[len(b)-1] == ' ' {
		b = b[:len(b)-1]
	}
	return string(b)
}

var errVersion = errors.New("proto: another version")

// fit returns s with length n, keeping the array it has when that is
// big enough: a snapshot arrives every tick, and building its lists
// again each time is what wakes the collector up in mid-frame.
func fit[T any](s []T, n int) []T {
	if cap(s) >= n {
		return s[:n]
	}
	return make([]T, n)
}

// XScale is the resolution of a road item's lateral position: 1/60 of
// a road half-width, in a byte.
const XScale = 60

func sign(v float32) float32 {
	if v < 0 {
		return -1
	}
	return 1
}

func (h *Hello) Encode() []byte {
	w := &writer{}
	w.u8(KindHello)
	w.u8(Version)
	w.u8(h.Players)
	for _, n := range h.Names {
		w.name(n)
	}
	return w.b
}

func (h *Hello) Decode(b []byte) error {
	r := &reader{b: b}
	r.u8()
	if r.u8() != Version {
		return errVersion
	}
	h.Players = r.u8()
	for i := range h.Names {
		h.Names[i] = r.name()
	}
	return r.done()
}

func (l *Lobby) Encode() []byte {
	w := &writer{}
	w.u8(KindLobby)
	w.flag(l.Ready)
	for _, c := range l.Colors {
		w.u8(c)
	}
	for _, c := range l.Gophers {
		w.u8(c)
	}
	w.i8(l.Course)
	w.i8(l.Skill)
	w.i8(l.Class)
	w.i8(l.Laps)
	for _, n := range l.Names {
		w.name(n)
	}
	return w.b
}

func (l *Lobby) Decode(b []byte) error {
	r := &reader{b: b}
	r.u8()
	l.Ready = r.flag()
	for i := range l.Colors {
		l.Colors[i] = r.u8()
	}
	for i := range l.Gophers {
		l.Gophers[i] = r.u8()
	}
	l.Course = r.i8()
	l.Skill = r.i8()
	l.Class = r.i8()
	l.Laps = r.i8()
	for i := range l.Names {
		l.Names[i] = r.name()
	}
	return r.done()
}

func (in *Inputs) Encode() []byte {
	w := &writer{}
	w.u8(KindInputs)
	w.u32(in.Seq)
	w.count(len(in.Frames))
	for _, f := range in.Frames {
		w.b = append(w.b, f[:]...)
	}
	return w.b
}

func (in *Inputs) Decode(b []byte) error {
	r := &reader{b: b}
	r.u8()
	in.Seq = r.u32()
	n := r.count()
	in.Frames = fit(in.Frames, n)
	for i := range in.Frames {
		copy(in.Frames[i][:], r.take(MaxLocal))
	}
	return r.done()
}

func (m *Welcome) Encode() []byte {
	w := &writer{}
	w.u8(KindWelcome)
	for _, s := range m.Slots {
		w.i8(s)
	}
	return w.b
}

func (m *Welcome) Decode(b []byte) error {
	r := &reader{b: b}
	r.u8()
	for i := range m.Slots {
		m.Slots[i] = r.i8()
	}
	return r.done()
}

func (l *LobbyState) Encode() []byte {
	w := &writer{}
	w.u8(KindLobbyState)
	w.u8(l.Course)
	w.u8(l.Skill)
	w.u8(l.Class)
	w.u8(l.Laps)
	w.u16(l.Countdown)
	w.flag(l.Racing)
	w.count(len(l.Slots))
	for _, s := range l.Slots {
		w.u8(s.Color)
		w.u8(s.Gopher)
		w.flag(s.Ready)
		w.flag(s.Bot)
		w.name(s.Name)
	}
	return w.b
}

func (l *LobbyState) Decode(b []byte) error {
	r := &reader{b: b}
	r.u8()
	l.Course = r.u8()
	l.Skill = r.u8()
	l.Class = r.u8()
	l.Laps = r.u8()
	l.Countdown = r.u16()
	l.Racing = r.flag()
	l.Slots = make([]Slot, r.count())
	for i := range l.Slots {
		l.Slots[i] = Slot{Color: r.u8(), Gopher: r.u8(), Ready: r.flag(), Bot: r.flag(), Name: r.name()}
	}
	return r.done()
}

func (s *Start) Encode() []byte {
	w := &writer{}
	w.u8(KindStart)
	w.u8(s.Course)
	w.u8(s.Class)
	w.u8(s.Laps)
	w.u64(s.Seed)
	w.count(len(s.Colors))
	for _, c := range s.Colors {
		w.u8(c)
	}
	w.count(len(s.Gophers))
	for _, c := range s.Gophers {
		w.u8(c)
	}
	for _, k := range s.Karts {
		w.i8(k)
	}
	w.u8(s.Bots)
	w.count(len(s.Names))
	for _, n := range s.Names {
		w.name(n)
	}
	return w.b
}

func (s *Start) Decode(b []byte) error {
	r := &reader{b: b}
	r.u8()
	s.Course = r.u8()
	s.Class = r.u8()
	s.Laps = r.u8()
	s.Seed = r.u64()
	s.Colors = make([]int, r.count())
	for i := range s.Colors {
		s.Colors[i] = r.u8()
	}
	s.Gophers = make([]int, r.count())
	for i := range s.Gophers {
		s.Gophers[i] = r.u8()
	}
	for i := range s.Karts {
		s.Karts[i] = r.i8()
	}
	s.Bots = r.u8()
	s.Names = make([]string, r.count())
	for i := range s.Names {
		s.Names[i] = r.name()
	}
	return r.done()
}

func (s *Snapshot) Encode() []byte {
	w := &writer{}
	w.u8(KindSnapshot)
	w.u32(s.Tick)
	w.u32(s.Ack)
	w.count(len(s.Karts))
	for i := range s.Karts {
		k := &s.Karts[i]
		w.f32(k.Pos)
		w.f32(k.X)
		w.f32(k.Speed)
		w.frac(k.Steer)
		w.mul(k.BurstSpeed)
		w.u8(k.Lap)
		w.u8(k.Color)
		w.u8(k.Item)
		w.u8(k.Uses)
		w.u8(k.Rolling)
		w.u8(k.Reserve)
		w.u8(k.ReserveUses)
		w.u8(k.ReserveRolling)
		w.u8(k.Cooldown)
		w.u8(k.Spin)
		w.u8(k.Inked)
		w.u8(k.Coins)
		w.u8(k.Burst)
		w.u8(k.BurstGap)
		w.u16(k.Boost)
		w.u16(k.Star)
		w.u16(k.Slow)
		w.u16(k.Shield)
		w.u16(k.Bullet)
	}
	w.count(len(s.Missiles))
	for _, m := range s.Missiles {
		w.f32(m.Pos)
		w.x(m.X)
		w.u8(m.Owner)
		w.u16(m.Life)
		w.i8(int(m.Dir))
	}
	w.count(len(s.Oils))
	for _, o := range s.Oils {
		w.f32(o.Pos)
		w.x(o.X)
		w.u8(o.Owner)
	}
	w.count(len(s.Bombs))
	for _, b := range s.Bombs {
		w.f32(b.Pos)
		w.x(b.X)
		w.u8(b.Owner)
		w.u16(b.Fuse)
	}
	w.count(len(s.Fakes))
	for _, f := range s.Fakes {
		w.f32(f.Pos)
		w.x(f.X)
		w.u8(f.Owner)
	}
	w.count(len(s.Boxes))
	for _, b := range s.Boxes {
		w.u16(b)
	}
	w.count(len(s.Coins))
	for i := 0; i < len(s.Coins); i += 8 {
		var b byte
		for j := 0; j < 8 && i+j < len(s.Coins); j++ {
			if s.Coins[i+j] {
				b |= 1 << j
			}
		}
		w.u8(int(b))
	}
	w.count(len(s.Cones))
	for _, c := range s.Cones {
		w.u8(c.Cone)
		d := int(c.Pos/ConeStep + 0.5)
		if d > 0xFFFF {
			d = 0xFFFF
		}
		w.u16(d)
		w.x(c.X)
	}
	w.count(len(s.Bumps))
	for _, b := range s.Bumps {
		w.u8(b.Rear)
		w.u8(b.Front)
	}
	w.count(len(s.Hits))
	for _, h := range s.Hits {
		w.u8(h.Kart)
		w.u8(h.Item)
	}
	list := func(l []int) {
		w.count(len(l))
		for _, v := range l {
			w.u8(v)
		}
	}
	list(s.Pickups)
	list(s.CoinPicks)
	list(s.Stolen)
	w.count(len(s.Explosions))
	for _, e := range s.Explosions {
		w.f32(e.Pos)
		w.f32(e.X)
	}
	w.count(len(s.PropHits))
	for _, h := range s.PropHits {
		w.u8(h.Kart)
		w.u16(h.Seg)
		w.u8(h.Prop)
	}
	w.count(len(s.ConeHits))
	for _, h := range s.ConeHits {
		w.u8(h.Kart)
		w.u8(h.Cone)
	}
	return w.b
}

// SnapshotTick is the tick of an encoded snapshot, read from the header
// (kind, tick, ack) without decoding the rest.
func SnapshotTick(b []byte) (uint32, bool) {
	if len(b) < 5 {
		return 0, false
	}
	return binary.LittleEndian.Uint32(b[1:5]), true
}

func (s *Snapshot) Decode(b []byte) error {
	r := &reader{b: b}
	r.u8()
	s.Tick = r.u32()
	s.Ack = r.u32()
	s.Karts = fit(s.Karts, r.count())
	for i := range s.Karts {
		k := &s.Karts[i]
		k.Pos = r.f32()
		k.X = r.f32()
		k.Speed = r.f32()
		k.Steer = r.frac()
		k.BurstSpeed = r.mul()
		k.Lap = r.u8()
		k.Color = r.u8()
		k.Item = r.u8()
		k.Uses = r.u8()
		k.Rolling = r.u8()
		k.Reserve = r.u8()
		k.ReserveUses = r.u8()
		k.ReserveRolling = r.u8()
		k.Cooldown = r.u8()
		k.Spin = r.u8()
		k.Inked = r.u8()
		k.Coins = r.u8()
		k.Burst = r.u8()
		k.BurstGap = r.u8()
		k.Boost = r.u16()
		k.Star = r.u16()
		k.Slow = r.u16()
		k.Shield = r.u16()
		k.Bullet = r.u16()
	}
	s.Missiles = fit(s.Missiles, r.count())
	for i := range s.Missiles {
		m := &s.Missiles[i]
		m.Pos = r.f32()
		m.X = r.x()
		m.Owner = r.u8()
		m.Life = r.u16()
		m.Dir = float32(r.i8())
	}
	s.Oils = fit(s.Oils, r.count())
	for i := range s.Oils {
		s.Oils[i] = gokart.Oil{Pos: r.f32(), X: r.x(), Owner: r.u8()}
	}
	s.Bombs = fit(s.Bombs, r.count())
	for i := range s.Bombs {
		s.Bombs[i] = gokart.Bomb{Pos: r.f32(), X: r.x(), Owner: r.u8(), Fuse: r.u16()}
	}
	s.Fakes = fit(s.Fakes, r.count())
	for i := range s.Fakes {
		s.Fakes[i] = gokart.Fake{Pos: r.f32(), X: r.x(), Owner: r.u8()}
	}
	s.Boxes = fit(s.Boxes, r.count())
	for i := range s.Boxes {
		s.Boxes[i] = r.u16()
	}
	s.Coins = fit(s.Coins, r.count())
	for i := 0; i < len(s.Coins); i += 8 {
		b := r.u8()
		for j := 0; j < 8 && i+j < len(s.Coins); j++ {
			s.Coins[i+j] = b&(1<<j) != 0
		}
	}
	s.Cones = fit(s.Cones, r.count())
	for i := range s.Cones {
		s.Cones[i] = ConeMove{Cone: r.u8(), Pos: float32(r.u16()) * ConeStep, X: r.x()}
	}
	s.Bumps = fit(s.Bumps, r.count())
	for i := range s.Bumps {
		s.Bumps[i] = gokart.Bump{Rear: r.u8(), Front: r.u8()}
	}
	s.Hits = fit(s.Hits, r.count())
	for i := range s.Hits {
		s.Hits[i] = gokart.Hit{Kart: r.u8(), Item: r.u8()}
	}
	s.Pickups = r.list(s.Pickups)
	s.CoinPicks = r.list(s.CoinPicks)
	s.Stolen = r.list(s.Stolen)
	s.Explosions = fit(s.Explosions, r.count())
	for i := range s.Explosions {
		s.Explosions[i] = gokart.Explosion{Pos: r.f32(), X: r.f32()}
	}
	s.PropHits = fit(s.PropHits, r.count())
	for i := range s.PropHits {
		s.PropHits[i] = gokart.PropHit{Kart: r.u8(), Seg: r.u16(), Prop: r.u8()}
	}
	s.ConeHits = fit(s.ConeHits, r.count())
	for i := range s.ConeHits {
		s.ConeHits[i] = gokart.ConeHit{Kart: r.u8(), Cone: r.u8()}
	}
	return r.done()
}
