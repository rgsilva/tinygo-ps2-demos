package proto

import (
	"reflect"
	"testing"

	gokart "github.com/rgsilva/ps2go-demos/demos/gokart/sim"
)

func TestInputBits(t *testing.T) {
	for b := 0; b < 32; b++ {
		if got := PackInput(UnpackInput(byte(b))); got != byte(b) {
			t.Fatalf("%d -> %d", b, got)
		}
	}
}

func TestSmallMessagesRoundTrip(t *testing.T) {
	h := Hello{Players: 2, Names: [MaxLocal]string{"RICARDO", ""}}
	var h2 Hello
	if err := h2.Decode(h.Encode()); err != nil || h2 != h {
		t.Fatalf("hello %v %v", h2, err)
	}
	l := Lobby{Ready: true, Colors: [MaxLocal]int{3, 4}, Gophers: [MaxLocal]int{5, 6}, Course: -1, Skill: gokart.SkillHard,
		Class: -1, Laps: gokart.MaxLaps, Names: [MaxLocal]string{"BART", "LISA"}}
	var l2 Lobby
	if err := l2.Decode(l.Encode()); err != nil || l2 != l {
		t.Fatalf("lobby %v %v", l2, err)
	}
	in := Inputs{Seq: 70000, Frames: [][MaxLocal]byte{{1, 0}, {5, 16}, {9, 2}}}
	var in2 Inputs
	if err := in2.Decode(in.Encode()); err != nil || !reflect.DeepEqual(in2, in) {
		t.Fatalf("inputs %v %v", in2, err)
	}
	w := Welcome{Slots: [MaxLocal]int{2, -1}}
	var w2 Welcome
	if err := w2.Decode(w.Encode()); err != nil || w2 != w {
		t.Fatalf("welcome %v %v", w2, err)
	}
	ls := LobbyState{Course: 1, Skill: gokart.SkillCrazy, Laps: gokart.MaxLaps, Countdown: 180,
		Slots: []Slot{{Color: 2, Gopher: 5, Ready: true, Name: "PLAYER 1"}, {Color: 5, Gopher: 1, Bot: true, Name: "KRUSTY"}}}
	var ls2 LobbyState
	if err := ls2.Decode(ls.Encode()); err != nil || !reflect.DeepEqual(ls2, ls) {
		t.Fatalf("lobby state %v %v", ls2, err)
	}
	s := Start{Course: 1, Laps: gokart.MaxLaps, Seed: 1 << 40, Colors: []int{0, 1, 2, 3, 4}, Gophers: []int{5, 6, 7, 0, 1}, Karts: [MaxLocal]int{0, -1},
		Names: []string{"HOMER", "MARGE", "BART", "LISA", "PLAYER 1"}}
	var s2 Start
	if err := s2.Decode(s.Encode()); err != nil || !reflect.DeepEqual(s2, s) {
		t.Fatalf("start %v %v", s2, err)
	}
	var bad Hello
	if err := bad.Decode([]byte{KindHello}); err == nil {
		t.Fatal("a short hello decoded")
	}
	// A name too long for the wire is cut, and the padding is trimmed.
	long := Hello{Players: 1, Names: [MaxLocal]string{"MILHOUSE VAN HOUTEN", "A"}}
	var long2 Hello
	if err := long2.Decode(long.Encode()); err != nil {
		t.Fatal(err)
	}
	if long2.Names != [MaxLocal]string{"MILHOUSE", "A"} {
		t.Fatalf("names %q", long2.Names)
	}
}

// The biggest lobby and the biggest grid fit a datagram with room over.
func TestLobbyAndStartFitADatagram(t *testing.T) {
	ls := LobbyState{Course: 2, Skill: gokart.SkillCrazy, Laps: gokart.MaxLaps, Countdown: 180}
	st := Start{Course: 2, Laps: gokart.MaxLaps, Seed: ^uint64(0)}
	for i := 0; i < MaxKarts; i++ {
		ls.Slots = append(ls.Slots, Slot{Color: i % 5, Gopher: (i + 1) % 5, Ready: true, Name: "SCRATCHY"})
		st.Colors = append(st.Colors, i%5)
		st.Gophers = append(st.Gophers, (i+1)%5)
		st.Names = append(st.Names, "SCRATCHY")
	}
	n, m := len(ls.Encode()), len(st.Encode())
	t.Logf("lobby state %d bytes, start %d bytes", n, m)
	if n > MaxSize/2 || m > MaxSize/2 {
		t.Fatalf("lobby state of %d bytes, start of %d, of %d", n, m, MaxSize)
	}
	var ls2 LobbyState
	if err := ls2.Decode(ls.Encode()); err != nil || !reflect.DeepEqual(ls2, ls) {
		t.Fatalf("lobby state %+v %v", ls2, err)
	}
	var st2 Start
	if err := st2.Decode(st.Encode()); err != nil || !reflect.DeepEqual(st2, st) {
		t.Fatalf("start %+v %v", st2, err)
	}
}

// A race with a lot going on: every kart holds items and uses them.
func busyRace(course, n int) *gokart.Race {
	tr := gokart.Courses[course].Build()
	r := gokart.NewRace(tr, n, 3, 5)
	inputs := make([]gokart.Input, n)
	for i := range inputs {
		inputs[i] = gokart.Input{Accel: true}
	}
	for f := 0; f < 600; f++ {
		for i := range r.Karts {
			if f%50 == i*5 {
				r.Karts[i].Item, r.Karts[i].Uses = gokart.ItemMissile+i%3, 1
				inputs[i].Use = true
			} else {
				inputs[i].Use = false
			}
		}
		r.Step(inputs)
	}
	r.Karts[0].Item, r.Karts[0].Uses = gokart.ItemTripleOil, 3
	r.Karts[1].Item, r.Karts[1].Uses = gokart.ItemBomb, 1
	r.Karts[2].Shield, r.Karts[2].Star = 600, 300
	inputs[0].Use, inputs[1].Use = true, true
	r.Step(inputs)
	return r
}

func TestSnapshotRoundTrip(t *testing.T) {
	r := busyRace(1, 5)
	r.Bumps = append(r.Bumps, gokart.Bump{Rear: 1, Front: 2})
	r.Hits = append(r.Hits, gokart.Hit{Kart: 3, Item: gokart.ItemMissile})
	r.Pickups = append(r.Pickups, 4)
	r.CoinPickups = append(r.CoinPickups, 1)
	r.Stolen = append(r.Stolen, 2)
	r.Explosions = append(r.Explosions, gokart.Explosion{Pos: 1000, X: 0.5})
	r.PropHits = append(r.PropHits, gokart.PropHit{Kart: 0, Seg: 29, Prop: 0})
	r.ConeHits = append(r.ConeHits, gokart.ConeHit{Kart: 0, Cone: 3})
	r.Boxes[2].Respawn = r.Tick + 100
	r.RoadCoins[5].Taken = true
	r.Cones[3].Pos += 500
	for i := range r.Karts {
		r.Karts[i].Held = 0
		r.Karts[i].Steer = quantizedFrac(r.Karts[i].Steer)
		r.Karts[i].BurstSpeed = quantizedMul(r.Karts[i].BurstSpeed)
	}
	for i := range r.Boxes {
		if r.Boxes[i].Respawn <= r.Tick {
			r.Boxes[i].Respawn = 0 // a box back on the road: sent as present
		}
	}
	for i := range r.Oils {
		r.Oils[i].X = quantized(r.Oils[i].X)
		r.Oils[i].Arm = 0 // not sent: the server resolves the hits
	}
	for i := range r.Missiles {
		r.Missiles[i].X = quantized(r.Missiles[i].X)
	}
	for i := range r.Cones {
		r.Cones[i].X = quantized(r.Cones[i].X)
	}
	s := Capture(r, 1234)
	b := s.Encode()
	if len(b) > MaxSize {
		t.Fatalf("snapshot of %d bytes", len(b))
	}
	var s2 Snapshot
	if err := s2.Decode(b); err != nil {
		t.Fatal(err)
	}
	if b2 := s2.Encode(); !reflect.DeepEqual(b2, b) {
		t.Fatalf("snapshot differs:\n%+v\n%+v", *s, s2)
	}
	// Applied to a fresh race of the same build, the state comes back.
	r2 := gokart.NewRace(gokart.Courses[1].Build(), 5, 3, 5)
	s2.Apply(r2)
	for _, c := range []struct {
		name string
		a, b interface{}
	}{{"karts", r2.Karts, r.Karts}, {"missiles", r2.Missiles, r.Missiles}, {"oils", r2.Oils, r.Oils},
		{"cones", r2.Cones, r.Cones}, {"boxes", r2.Boxes, r.Boxes}, {"coins", r2.RoadCoins, r.RoadCoins},
		{"hits", r2.Hits, r.Hits}, {"cone hits", r2.ConeHits, r.ConeHits}, {"tick", r2.Tick, r.Tick}} {
		if !reflect.DeepEqual(c.a, c.b) {
			t.Fatalf("the applied race differs in %s:\n%+v\n%+v", c.name, c.a, c.b)
		}
	}
	// The prop hit names a barrier, which stays up: only a knockable
	// prop is hidden, as in the simulation.
	if r2.Track.Segments[29].Props[0].Down != 0 {
		t.Fatal("a prop that is not knocked away was hidden by the hit")
	}
	r2.Track.Segments[29].Props[0].Knock = true
	s2.Apply(r2)
	if r2.Track.Segments[29].Props[0].Down != r.Tick+gokart.PropDown {
		t.Fatal("the prop hit was not applied to the track")
	}
}

func quantized(x float32) float32 {
	var w writer
	w.x(x)
	return (&reader{b: w.b}).x()
}

func quantizedFrac(v float32) float32 {
	var w writer
	w.frac(v)
	return (&reader{b: w.b}).frac()
}

func quantizedMul(v float32) float32 {
	var w writer
	w.mul(v)
	return (&reader{b: w.b}).mul()
}

func TestSnapshotFitsADatagram(t *testing.T) {
	for course := range gokart.Courses {
		r := busyRace(course, MaxKarts)
		for i := 0; i < 6; i++ {
			r.Missiles = append(r.Missiles, gokart.Missile{Life: 100, Dir: 1})
			r.Bombs = append(r.Bombs, gokart.Bomb{Fuse: 100})
			r.Bumps = append(r.Bumps, gokart.Bump{})
			r.Hits = append(r.Hits, gokart.Hit{})
			r.Explosions = append(r.Explosions, gokart.Explosion{})
		}
		// The road carries as many oils and fake boxes as the race allows.
		for len(r.Oils) < gokart.MaxOils {
			r.Oils = append(r.Oils, gokart.Oil{})
		}
		for len(r.Fakes) < gokart.MaxFakes {
			r.Fakes = append(r.Fakes, gokart.Fake{})
		}
		// The worst case: every cone knocked out of its place, as they
		// are by the end of a race.
		for i := range r.Cones {
			r.Cones[i].Pos += 500
			r.Cones[i].X += 0.3
		}
		if len(r.Cones) > 255 {
			t.Fatalf("course %d: %d cones, a snapshot names them in a byte", course, len(r.Cones))
		}
		n := len(Capture(r, 0).Encode())
		t.Logf("course %d: %d boxes %d coins %d cones, snapshot %d bytes", course, len(r.Boxes), len(r.RoadCoins), len(r.Cones), n)
		if n > MaxSize {
			t.Fatalf("course %d: snapshot of %d bytes", course, n)
		}
	}
}
