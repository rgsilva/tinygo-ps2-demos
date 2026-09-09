package proto

import (
	"testing"

	"ps2go/lib/gokart"
)

func TestInputLogMessages(t *testing.T) {
	var l InputLog
	if m := l.Message(3); m.Seq != 0 || len(m.Frames) != 0 {
		t.Fatalf("empty log: %+v", m)
	}
	l.Push([MaxLocal]byte{1})
	if m := l.Message(3); m.Seq != 1 || len(m.Frames) != 1 || m.Frames[0][0] != 1 {
		t.Fatalf("one input: %+v", m)
	}
	for i := 2; i <= 100; i++ {
		l.Push([MaxLocal]byte{byte(i)})
	}
	m := l.Message(3)
	if m.Seq != 100 || len(m.Frames) != 3 || m.Frames[0][0] != 98 || m.Frames[2][0] != 100 {
		t.Fatalf("history: %+v", m)
	}
}

func TestInputLogReplayMatchesTheServer(t *testing.T) {
	tr := gokart.Courses[0].Build()
	server := gokart.NewRace(tr, 1, 3, 1)
	var l InputLog
	in := gokart.Input{Accel: true, Left: true}
	base := server.Karts[0]
	// Three frames sent, none acknowledged: the replay from the base
	// state is where the server will be after applying them.
	for i := 0; i < 3; i++ {
		l.Push([MaxLocal]byte{PackInput(in)})
	}
	k := l.Replay(base, tr, 0, 0)
	for i := 0; i < 3; i++ {
		server.Step([]gokart.Input{in})
	}
	if k.Pos != server.Karts[0].Pos || k.X != server.Karts[0].X || k.Speed != server.Karts[0].Speed {
		t.Fatalf("replay %+v, server %+v", k, server.Karts[0])
	}
	// The server acknowledges 2: only the third is replayed.
	k2 := l.Replay(server.Karts[0], tr, 3, 0)
	if k2 != server.Karts[0] {
		t.Fatal("a fully acknowledged log changed the kart")
	}
	if k3 := l.Replay(base, tr, 2, 0); k3.Pos >= k.Pos || k3.Pos <= base.Pos {
		t.Fatalf("partial replay %v, base %v, full %v", k3.Pos, base.Pos, k.Pos)
	}
	// Sequences that fell out of the ring are skipped, not replayed.
	for i := 0; i < InputLogSize+10; i++ {
		l.Push([MaxLocal]byte{})
	}
	if k4 := l.Replay(base, tr, 0, 0); k4.Speed != 0 {
		t.Fatalf("idle inputs moved the kart: %v", k4.Speed)
	}
}
