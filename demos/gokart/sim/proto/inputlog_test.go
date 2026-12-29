package proto

import (
	"testing"

	gokart "github.com/rgsilva/ps2go-demos/demos/gokart/sim"
)

// message decodes what Append wrote, as the server sees it.
func message(t *testing.T, l *InputLog, buf []byte, n int) (Inputs, []byte) {
	t.Helper()
	buf = l.Append(buf, n)
	var in Inputs
	if err := in.Decode(buf); err != nil {
		t.Fatal(err)
	}
	return in, buf
}

func TestInputLogMessages(t *testing.T) {
	var l InputLog
	m, buf := message(t, &l, nil, 3)
	if m.Seq != 0 || len(m.Frames) != 0 {
		t.Fatalf("empty log: %+v", m)
	}
	l.Push([MaxLocal]byte{1})
	m, buf = message(t, &l, buf, 3)
	if m.Seq != 1 || len(m.Frames) != 1 || m.Frames[0][0] != 1 {
		t.Fatalf("one input: %+v", m)
	}
	for i := 2; i <= 100; i++ {
		l.Push([MaxLocal]byte{byte(i)})
	}
	m, buf = message(t, &l, buf, 3)
	if m.Seq != 100 || len(m.Frames) != 3 || m.Frames[0][0] != 98 || m.Frames[2][0] != 100 {
		t.Fatalf("history: %+v", m)
	}
	// The buffer is reused: a shorter message must not leave a tail.
	if n := len(l.Append(buf, 1)); n != 1+4+1+MaxLocal {
		t.Fatalf("one frame in %d bytes", n)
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
