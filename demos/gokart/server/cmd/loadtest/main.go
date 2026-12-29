// Loadtest joins a GoKart server with a crowd of fake consoles and
// reports what the server sent them: a lobby full of clients without a
// lobby full of PlayStations.
//
// Each client is one console with one player. It says hello, sits in
// the lobby until it is ready (with -ready-at, until the lobby holds
// that many players, so that a real console still has a place), then
// drives its kart at 60 Hz from the snapshots: accelerate, steer back
// to the middle of the road, use whatever it picks up. It counts the
// snapshots it received, their size, and the ticks that never arrived,
// and stops when the race ends.
//
//	go run ./demos/gokart/server/cmd/loadtest -server 127.0.0.1:7777 -clients 7 -ready-at 8
package main

import (
	"errors"
	"flag"
	"fmt"
	"log"
	"net"
	"os"
	"sync"
	"time"

	gokart "github.com/rgsilva/ps2go-demos/demos/gokart/sim"
	"github.com/rgsilva/ps2go-demos/demos/gokart/sim/proto"
)

const (
	hz           = 60
	helloEvery   = 30 // frames between hellos
	lobbyEvery   = 10 // frames between lobby requests
	inputHistory = 3  // frames of inputs in a datagram, as the console sends
	laneDead     = 0.05
)

// The states of a client.
const (
	stHello = iota
	stLobby
	stRacing
	stDone
)

// stats is what a client saw of the race.
type stats struct {
	snaps   int
	bytes   int64
	maxSize int
	gaps    int // snapshots whose tick jumped by more than one
	lost    int // ticks those gaps skipped
	ackLag  uint32
	first   time.Time
	last    time.Time
}

// A client is one fake console.
type client struct {
	name    string
	conn    *net.UDPConn
	state   int
	slot    int
	kart    int
	slots   int // players the last lobby state had
	log     proto.InputLog
	snap    proto.Snapshot
	last    int // the last snapshot's tick, -1 before the first
	buf     []byte
	sendBuf []byte
	st      stats
	why     string // what ended the run
}

func main() {
	addr := flag.String("server", "127.0.0.1:7777", "the server, host:port")
	n := flag.Int("clients", 7, "fake consoles to join")
	prefix := flag.String("name", "LOAD", "the players' names, with a number after them")
	readyAt := flag.Int("ready-at", 0, "wait for this many players in the lobby before being ready (0: at once)")
	secs := flag.Float64("seconds", 0, "stop after this long, whatever the race is doing (0: at the end of the race)")
	join := flag.Duration("stagger", 50*time.Millisecond, "wait this long between joins")
	flag.Parse()

	server, err := net.ResolveUDPAddr("udp4", *addr)
	if err != nil {
		log.Fatal(err)
	}
	var deadline time.Time
	if *secs > 0 {
		deadline = time.Now().Add(time.Duration(*secs * float64(time.Second)))
	}
	clients := make([]*client, 0, *n)
	var wg sync.WaitGroup
	for i := 0; i < *n; i++ {
		conn, err := net.DialUDP("udp4", nil, server)
		if err != nil {
			log.Fatal(err)
		}
		c := &client{name: fmt.Sprintf("%s%d", *prefix, i+1), conn: conn, kart: -1, last: -1,
			buf: make([]byte, 2048)}
		clients = append(clients, c)
		wg.Add(1)
		go func() {
			defer wg.Done()
			c.run(deadline, *readyAt)
		}()
		time.Sleep(*join)
	}
	wg.Wait()
	report(clients)
}

func (c *client) run(deadline time.Time, readyAt int) {
	defer c.conn.Close()
	c.send((&proto.Hello{Players: 1, Names: [proto.MaxLocal]string{c.name}}).Encode())
	const period = time.Second / hz
	next := time.Now().Add(period)
	for frame := 0; c.state != stDone; frame++ {
		switch c.state {
		case stHello:
			if frame%helloEvery == 0 {
				c.send((&proto.Hello{Players: 1, Names: [proto.MaxLocal]string{c.name}}).Encode())
			}
		case stLobby:
			if frame%lobbyEvery == 0 {
				ready := readyAt <= 0 || c.slots >= readyAt
				c.send((&proto.Lobby{Ready: ready, Course: -1, Skill: -1, Class: -1, Laps: -1,
					Colors:  [proto.MaxLocal]int{-1, -1},
					Gophers: [proto.MaxLocal]int{-1, -1},
					Names:   [proto.MaxLocal]string{c.name}}).Encode())
			}
		case stRacing:
			c.log.Push([proto.MaxLocal]byte{proto.PackInput(c.drive())})
			c.sendBuf = c.log.Append(c.sendBuf, inputHistory)
			c.send(c.sendBuf)
		}
		c.drain(next)
		for now := time.Now(); !next.After(now); {
			next = next.Add(period) // a slow frame: catch up
		}
		if !deadline.IsZero() && time.Now().After(deadline) {
			c.why, c.state = "the time was up", stDone
		}
	}
	c.send([]byte{proto.KindBye})
}

// drive is the policy: full throttle, back towards the middle, and use
// an item as soon as it has rolled.
func (c *client) drive() gokart.Input {
	in := gokart.Input{Accel: true}
	if c.kart < 0 || c.kart >= len(c.snap.Karts) {
		return in
	}
	k := &c.snap.Karts[c.kart]
	switch {
	case k.X > laneDead:
		in.Left = true
	case k.X < -laneDead:
		in.Right = true
	}
	in.Use = k.Item != gokart.ItemNone && k.Rolling == 0 && k.Cooldown == 0
	return in
}

func (c *client) send(b []byte) { c.conn.Write(b) }

// drain reads until the frame is up: the wait for the next frame is the
// wait for a datagram, so a snapshot is handled as it lands.
func (c *client) drain(until time.Time) {
	for {
		c.conn.SetReadDeadline(until)
		n, err := c.conn.Read(c.buf)
		if err != nil {
			if !errors.Is(err, os.ErrDeadlineExceeded) {
				c.why, c.state = err.Error(), stDone
			}
			return
		}
		c.handle(c.buf[:n])
	}
}

func (c *client) handle(b []byte) {
	if len(b) == 0 {
		return
	}
	switch b[0] {
	case proto.KindWelcome:
		var w proto.Welcome
		if w.Decode(b) == nil && c.state == stHello {
			c.slot, c.state = w.Slots[0], stLobby
		}
	case proto.KindLobbyState:
		var st proto.LobbyState
		if st.Decode(b) == nil {
			c.slots = len(st.Slots)
		}
	case proto.KindStart:
		var s proto.Start
		if c.state != stRacing && s.Decode(b) == nil {
			c.kart, c.state = s.Karts[0], stRacing
			c.log, c.last = proto.InputLog{}, -1
			log.Printf("%s: racing as kart %d of %d, %d bots", c.name, c.kart, len(s.Colors), s.Bots)
		}
	case proto.KindSnapshot:
		if c.state != stRacing || c.snap.Decode(b) != nil {
			return
		}
		tick := int(c.snap.Tick)
		if tick <= c.last {
			return
		}
		if c.last >= 0 && tick-c.last > 1 {
			c.st.gaps++
			c.st.lost += tick - c.last - 1
		}
		c.last = tick
		c.st.snaps++
		c.st.bytes += int64(len(b))
		if len(b) > c.st.maxSize {
			c.st.maxSize = len(b)
		}
		if lag := c.log.Seq - c.snap.Ack; c.snap.Ack > 0 && lag > c.st.ackLag {
			c.st.ackLag = lag
		}
		if c.st.first.IsZero() {
			c.st.first = time.Now()
		}
		c.st.last = time.Now()
	case proto.KindEnd:
		if c.state == stRacing {
			c.why, c.state = "the race ended", stDone
		}
	}
}

func report(clients []*client) {
	fmt.Printf("%-10s %7s %8s %6s %6s %5s %5s %6s  %s\n",
		"CLIENT", "SNAPS", "SNAPS/S", "MEAN", "MAX", "GAPS", "LOST", "ACKLAG", "WHY")
	var snaps, gaps, lost int
	for _, c := range clients {
		s := &c.st
		rate, mean := 0.0, 0.0
		if d := s.last.Sub(s.first).Seconds(); d > 0 {
			rate = float64(s.snaps-1) / d
		}
		if s.snaps > 0 {
			mean = float64(s.bytes) / float64(s.snaps)
		}
		fmt.Printf("%-10s %7d %8.1f %6.0f %6d %5d %5d %6d  %s\n",
			c.name, s.snaps, rate, mean, s.maxSize, s.gaps, s.lost, s.ackLag, c.why)
		snaps += s.snaps
		gaps += s.gaps
		lost += s.lost
	}
	fmt.Printf("%d clients, %d snapshots, %d gaps, %d ticks missed\n", len(clients), snaps, gaps, lost)
}
