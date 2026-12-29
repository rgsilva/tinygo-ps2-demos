package main

import (
	"net"
	"testing"
	"time"

	gokart "github.com/rgsilva/ps2go-demos/demos/gokart/sim"
	"github.com/rgsilva/ps2go-demos/demos/gokart/sim/proto"
)

// A testConsole talks to a server over loopback.
type testConsole struct {
	t    *testing.T
	conn *net.UDPConn
	buf  []byte
}

func startServer(t *testing.T) (*server, *net.UDPAddr) {
	conn, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	s := newServer(conn, 5)
	go s.run()
	return s, conn.LocalAddr().(*net.UDPAddr)
}

func dial(t *testing.T, addr *net.UDPAddr) *testConsole {
	conn, err := net.DialUDP("udp4", nil, addr)
	if err != nil {
		t.Fatal(err)
	}
	return &testConsole{t: t, conn: conn, buf: make([]byte, 1500)}
}

func (c *testConsole) send(b []byte) { c.conn.Write(b) }

// recv waits for a message of kind, dropping others, for a few seconds.
func (c *testConsole) recv(kind byte) []byte {
	c.conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	for {
		n, err := c.conn.Read(c.buf)
		if err != nil {
			c.t.Fatalf("waiting for %c: %v", kind, err)
		}
		if c.buf[0] == kind {
			return append([]byte(nil), c.buf[:n]...)
		}
	}
}

func TestLobbyToRaceAndBack(t *testing.T) {
	s, addr := startServer(t)
	a := dial(t, addr)
	a.send((&proto.Hello{Players: 1}).Encode())
	var w proto.Welcome
	if err := w.Decode(a.recv(proto.KindWelcome)); err != nil || w.Slots != [proto.MaxLocal]int{0, -1} {
		t.Fatalf("welcome %v %v", w, err)
	}
	b := dial(t, addr)
	b.send((&proto.Hello{Players: 2}).Encode())
	if err := w.Decode(b.recv(proto.KindWelcome)); err != nil || w.Slots != [proto.MaxLocal]int{1, 2} {
		t.Fatalf("welcome %v %v", w, err)
	}
	var st proto.LobbyState
	if err := st.Decode(a.recv(proto.KindLobbyState)); err != nil || len(st.Slots) != 3 || st.Countdown != 0 {
		t.Fatalf("lobby %+v %v", st, err)
	}
	if st.Slots[0].Color == st.Slots[1].Color || st.Slots[1].Color == st.Slots[2].Color {
		t.Fatalf("colors clash: %+v", st.Slots)
	}
	if st.Laps != gokart.Laps {
		t.Fatalf("lobby laps %d", st.Laps)
	}
	// Everyone ready, b asking for the second course and seven laps, a
	// for more laps than the game allows: the countdown runs.
	a.send((&proto.Lobby{Ready: true, Colors: [proto.MaxLocal]int{3, 0}, Gophers: [proto.MaxLocal]int{5, 6}, Course: -1,
		Laps: gokart.MaxLaps + 1}).Encode())
	b.send((&proto.Lobby{Ready: true, Colors: [proto.MaxLocal]int{1, 2}, Gophers: [proto.MaxLocal]int{7, 0}, Course: 1,
		Laps: 7}).Encode())
	deadline := time.Now().Add(2 * time.Second)
	for st.Countdown == 0 {
		if time.Now().After(deadline) {
			t.Fatal("no countdown")
		}
		st.Decode(a.recv(proto.KindLobbyState))
	}
	if st.Course != 1 || st.Slots[0].Color != 3 || !st.Slots[2].Ready || st.Laps != 7 {
		t.Fatalf("lobby %+v", st)
	}
	var start proto.Start
	if err := start.Decode(a.recv(proto.KindStart)); err != nil {
		t.Fatal(err)
	}
	if start.Course != 1 || len(start.Colors) != 5 || len(start.Gophers) != 5 || start.Karts != [proto.MaxLocal]int{2, -1} {
		t.Fatalf("start %+v", start)
	}
	if start.Laps != 7 || s.race.Laps != 7 {
		t.Fatalf("start laps %d, race laps %d", start.Laps, s.race.Laps)
	}
	var startB proto.Start
	startB.Decode(b.recv(proto.KindStart))
	if startB.Karts != [proto.MaxLocal]int{3, 4} || startB.Seed != start.Seed {
		t.Fatalf("start for b %+v", startB)
	}
	// The Start keeps coming until the console sends inputs.
	a.recv(proto.KindStart)
	a.send((&proto.Inputs{Seq: 1, Frames: [][proto.MaxLocal]byte{{proto.PackInput(gokart.Input{Accel: true})}}}).Encode())
	var snap proto.Snapshot
	for snap.Ack != 1 {
		if err := snap.Decode(a.recv(proto.KindSnapshot)); err != nil {
			t.Fatal(err)
		}
	}
	if len(snap.Karts) != 5 || snap.Karts[2].Color != 3 {
		t.Fatalf("snapshot %d karts, kart 2 color %d", len(snap.Karts), snap.Karts[2].Color)
	}
	if start.Gophers[2] != 5 {
		t.Fatalf("human gopher %d", start.Gophers[2])
	}
	// Inputs 2..4 in one datagram, 3 repeated: applied once each, in order.
	frames := [][proto.MaxLocal]byte{{1}, {1}, {5}}
	a.send((&proto.Inputs{Seq: 4, Frames: frames}).Encode())
	for snap.Ack != 4 {
		snap.Decode(a.recv(proto.KindSnapshot))
	}
	a.send((&proto.Inputs{Seq: 4, Frames: frames[1:]}).Encode())
	a.send((&proto.Inputs{Seq: 5, Frames: [][proto.MaxLocal]byte{{5}, {9}}}).Encode())
	for snap.Ack != 5 {
		snap.Decode(a.recv(proto.KindSnapshot))
	}
	if snap.Tick < uint32(gokart.Countdown) {
		// Before the green light every kart stands still.
		if snap.Karts[2].Speed != 0 {
			t.Fatalf("moved during the countdown: %v", snap.Karts[2].Speed)
		}
	}
	// A console that leaves: its kart drives on, the other keeps racing.
	b.send([]byte{proto.KindBye})
	time.Sleep(50 * time.Millisecond)
	if len(s.clients) != 1 || len(s.slots) != 1 {
		t.Fatalf("after bye: %d clients %d slots", len(s.clients), len(s.slots))
	}
	// The race ends when every human has finished: make it so.
	for i := range s.race.Karts {
		s.race.Karts[i].Lap = s.race.Laps + 1
	}
	s.humanEnd = 0
	s.tick = endAfter
	a.recv(proto.KindEnd)
	deadline = time.Now().Add(3 * time.Second)
	for s.race != nil {
		if time.Now().After(deadline) {
			t.Fatal("the race never ended")
		}
		time.Sleep(20 * time.Millisecond)
	}
	if err := st.Decode(a.recv(proto.KindLobbyState)); err != nil || st.Racing || len(st.Slots) != 1 || st.Slots[0].Ready {
		t.Fatalf("lobby after the race %+v %v", st, err)
	}
}

func TestLateJoinerWaits(t *testing.T) {
	s, addr := startServer(t)
	a := dial(t, addr)
	a.send((&proto.Hello{Players: 1}).Encode())
	a.recv(proto.KindWelcome)
	a.send((&proto.Lobby{Ready: true, Course: -1, Skill: -1, Class: -1, Laps: -1}).Encode())
	a.recv(proto.KindStart)
	b := dial(t, addr)
	b.send((&proto.Hello{Players: 1}).Encode())
	b.recv(proto.KindWelcome)
	var st proto.LobbyState
	if err := st.Decode(b.recv(proto.KindLobbyState)); err != nil || !st.Racing {
		t.Fatalf("late joiner's lobby %+v %v", st, err)
	}
	if s.race == nil || len(s.race.Karts) != 5 {
		t.Fatal("the race changed for the late joiner")
	}
}

// A name travels from a console's Hello to the lobby and on to the
// grid, an edit in a Lobby goes with it, and a console without a name
// is PLAYER n.
func TestNamesReachTheLobbyAndTheRace(t *testing.T) {
	_, addr := startServer(t)
	a := dial(t, addr)
	a.send((&proto.Hello{Players: 1, Names: [proto.MaxLocal]string{"ricardo!"}}).Encode())
	a.recv(proto.KindWelcome)
	b := dial(t, addr)
	b.send((&proto.Hello{Players: 1}).Encode())
	b.recv(proto.KindWelcome)
	var st proto.LobbyState
	deadline := time.Now().Add(2 * time.Second)
	for len(st.Slots) < 2 {
		if time.Now().After(deadline) {
			t.Fatalf("lobby %+v", st)
		}
		st.Decode(a.recv(proto.KindLobbyState))
	}
	if st.Slots[0].Name != "RICARDO" || st.Slots[1].Name != "PLAYER 2" {
		t.Fatalf("lobby names %+v", st.Slots)
	}
	// An edit reaches the server with the next Lobby.
	a.send((&proto.Lobby{Ready: true, Course: -1, Skill: -1, Class: -1, Laps: -1,
		Names: [proto.MaxLocal]string{"lisa simpson"}}).Encode())
	deadline = time.Now().Add(2 * time.Second)
	for st.Slots[0].Name != "LISA SIM" {
		if time.Now().After(deadline) {
			t.Fatalf("the edit never arrived: %+v", st.Slots)
		}
		st.Decode(a.recv(proto.KindLobbyState))
	}
	b.send((&proto.Lobby{Ready: true, Course: -1, Skill: -1, Class: -1, Laps: -1}).Encode())
	var start proto.Start
	if err := start.Decode(a.recv(proto.KindStart)); err != nil {
		t.Fatal(err)
	}
	if len(start.Names) != len(start.Colors) || start.Bots != 3 {
		t.Fatalf("start %+v", start)
	}
	if start.Names[3] != "LISA SIM" || start.Names[4] != "PLAYER 2" {
		t.Fatalf("the humans are %q", start.Names[3:])
	}
	known := map[string]bool{}
	for _, n := range gokart.BotNames {
		known[n] = true
	}
	seen := map[string]bool{}
	for _, n := range start.Names[:start.Bots] {
		if !known[n] {
			t.Errorf("%q is not a bot name", n)
		}
		if seen[n] {
			t.Errorf("%q twice", n)
		}
		seen[n] = true
	}
}
