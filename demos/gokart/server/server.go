package main

import (
	"errors"
	"fmt"
	"log"
	"math/rand/v2"
	"net"
	"time"

	gokart "github.com/rgsilva/ps2go-demos/demos/gokart/sim"
	"github.com/rgsilva/ps2go-demos/demos/gokart/sim/proto"
)

const (
	tickEvery    = time.Second / 60
	lobbyEvery   = 6                    // ticks between lobby states
	startAfter   = 180                  // countdown ticks once everyone is ready
	endAfter     = 600                  // ticks after the last player finishes before the lobby
	raceLimit    = 60 * 60 * 5          // ticks a race may last
	silence      = 5 * time.Second      // without a datagram, a console is gone
	inputBacklog = 3                    // queued inputs beyond which the oldest are dropped
	endRepeats   = 60                   // ticks the End is repeated
	lateTick     = 2 * time.Millisecond // a ticker event later than this is counted late
	statsEvery   = 60 * 10              // ticks between the loop's reports during a race
)

// loopStats is what the tick loop costs: the work of a tick (the race
// and the sends) and the ticker events that came late.
type loopStats struct {
	n    int
	sum  time.Duration
	max  time.Duration
	late int
}

func (l *loopStats) add(work, late time.Duration) {
	l.n++
	l.sum += work
	if work > l.max {
		l.max = work
	}
	if late > lateTick {
		l.late++
	}
}

// report is the summary of the window, which it then clears.
func (l *loopStats) report() string {
	var mean time.Duration
	if l.n > 0 {
		mean = l.sum / time.Duration(l.n)
	}
	s := fmt.Sprintf("%d ticks, work mean %.2f ms max %.2f ms, %d late (>%s)",
		l.n, millis(mean), millis(l.max), l.late, lateTick)
	*l = loopStats{}
	return s
}

func millis(d time.Duration) float64 { return float64(d.Microseconds()) / 1000 }

// A packet is a datagram with its sender.
type packet struct {
	from *net.UDPAddr
	data []byte
}

// A client is a console.
type client struct {
	addr    *net.UDPAddr
	key     string
	players int
	slots   [proto.MaxLocal]int // lobby slots, -1 for none
	seen    time.Time
	// In a race.
	karts   [proto.MaxLocal]int
	lastSeq uint32               // sequence of the last input applied
	queue   []queued             // inputs not yet applied, oldest first
	last    [proto.MaxLocal]byte // the last input applied, repeated when none is due
	spoke   bool                 // it has sent inputs for this race
	repeats int                  // ticks with no input of its own
	dropped int                  // inputs thrown away as too old
}

type queued struct {
	seq    uint32
	inputs [proto.MaxLocal]byte
}

// A slot is a human in the lobby.
type slot struct {
	c      *client
	local  int
	color  int
	gopher int
	ready  bool
	name   string // empty for the default
}

type server struct {
	conn     *net.UDPConn
	packets  chan packet
	clients  map[string]*client
	slots    []*slot
	minKarts int
	course   int
	skill    int
	class    int // the engine class of the next race
	laps     int // the laps of the next race
	// The countdown to a race, ticks left; 0 when idle.
	countdown int
	// The race.
	race     *gokart.Race
	tick     int
	bots     []gokart.Bot
	botKarts int      // karts 0..botKarts-1 are bots
	names    []string // one per kart of the race
	rng      *rand.Rand
	humanEnd int // tick every human finished at; -1 while racing
	ending   int // ticks the End has been repeated
	inputs   []gokart.Input
	races    int
	jitter   time.Duration // testing: hold datagrams this long at most
	stall    time.Duration // testing: hold them all this long once a second
	inbox    []packet      // what a stall holds on the way in
	held     [][]byte      // and on the way out
	heldTo   []*net.UDPAddr
	loss     float64           // testing: drop this share of them
	window   loopStats         // the loop's cost since the last report
	total    loopStats         // and over the whole race
	startMsg map[string][]byte // the Start for each console, resent until it answers
	page     *spectator        // the audience's page, nil without one
	done     chan struct{}     // closed when the socket is gone and read has stopped
}

func newServer(conn *net.UDPConn, minKarts int) *server {
	s := &server{conn: conn, packets: make(chan packet, 256), clients: map[string]*client{},
		minKarts: minKarts, skill: gokart.SkillNormal, class: gokart.ClassNormal, laps: gokart.Laps,
		rng:  rand.New(rand.NewPCG(uint64(time.Now().UnixNano()), 1)),
		done: make(chan struct{})}
	go s.read()
	return s
}

// read hands the datagrams to the loop, one buffer for all of them: the
// loop keeps what it is given (a stall holds it), so each is copied to
// its own length. It stops when the socket is closed, which run waits on.
func (s *server) read() {
	defer close(s.done)
	buf := make([]byte, 1500)
	for {
		n, from, err := s.conn.ReadFromUDP(buf)
		if err != nil {
			if errors.Is(err, net.ErrClosed) {
				return
			}
			log.Print(err)
			continue
		}
		s.packets <- packet{from: from, data: append([]byte(nil), buf[:n]...)}
	}
}

// run is the loop: packets as they come, a tick every 1/60 s. It returns
// once the socket is closed.
func (s *server) run() {
	ticker := time.NewTicker(tickEvery)
	defer ticker.Stop()
	for {
		select {
		case <-s.done:
			return
		case p := <-s.packets:
			if s.stalling() {
				s.inbox = append(s.inbox, p) // a stall holds both ways
				continue
			}
			for _, q := range s.inbox {
				s.handle(q)
			}
			s.inbox = s.inbox[:0]
			s.handle(p)
		case t := <-ticker.C:
			late := time.Since(t)
			at := time.Now()
			s.step()
			work := time.Since(at)
			s.window.add(work, late)
			s.total.add(work, late)
		}
	}
}

func (s *server) handle(p packet) {
	if len(p.data) == 0 {
		return
	}
	if len(p.data) >= proto.PingSize && string(p.data[:4]) == proto.PingMagic {
		s.conn.WriteToUDP(p.data, p.from)
		return
	}
	key := p.from.String()
	c := s.clients[key]
	if c != nil {
		c.seen = time.Now()
	}
	switch p.data[0] {
	case proto.KindHello:
		var h proto.Hello
		if err := h.Decode(p.data); err != nil {
			return
		}
		if c == nil {
			c = s.join(p.from, h.Players, h.Names)
			if c == nil {
				return
			}
		}
		s.send(c, (&proto.Welcome{Slots: c.slots}).Encode())
	case proto.KindLobby:
		var l proto.Lobby
		if c == nil || l.Decode(p.data) != nil {
			return
		}
		for i := 0; i < c.players; i++ {
			sl := s.slot(c, i)
			if sl == nil {
				continue
			}
			sl.ready = l.Ready
			if l.Colors[i] >= 0 && l.Colors[i] < gokart.Colors {
				sl.color = l.Colors[i]
			}
			if l.Gophers[i] >= 0 && l.Gophers[i] < gokart.Colors {
				sl.gopher = l.Gophers[i]
			}
			if n := gokart.CleanName(l.Names[i]); n != "" {
				sl.name = n
			}
		}
		if s.race == nil {
			if l.Course >= 0 && l.Course < len(gokart.Courses) {
				s.course = l.Course
			}
			if l.Skill >= 0 && l.Skill < gokart.Skills {
				s.skill = l.Skill
			}
			if l.Class >= 0 && l.Class < gokart.Classes {
				s.class = l.Class
			}
			if l.Laps >= gokart.MinLaps && l.Laps <= gokart.MaxLaps {
				s.laps = l.Laps
			}
		}
	case proto.KindInputs:
		var in proto.Inputs
		if c == nil || s.race == nil || in.Decode(p.data) != nil {
			return
		}
		c.spoke = true
		first := in.Seq - uint32(len(in.Frames)) + 1
		for i, f := range in.Frames {
			seq := first + uint32(i)
			if seq > c.lastSeq && (len(c.queue) == 0 || seq > c.queue[len(c.queue)-1].seq) {
				c.queue = append(c.queue, queued{seq: seq, inputs: f})
			}
		}
	case proto.KindBye:
		if c != nil {
			s.leave(c)
		}
	}
}

// join adds a console with players local players under names, or
// returns nil when the lobby is full.
func (s *server) join(from *net.UDPAddr, players int, names [proto.MaxLocal]string) *client {
	if players < 1 {
		players = 1
	}
	if players > proto.MaxLocal {
		players = proto.MaxLocal
	}
	if len(s.slots)+players > proto.MaxKarts {
		return nil
	}
	c := &client{addr: from, key: from.String(), players: players, seen: time.Now()}
	for i := range c.slots {
		c.slots[i], c.karts[i] = -1, -1
	}
	for i := 0; i < players; i++ {
		c.slots[i] = len(s.slots)
		s.slots = append(s.slots, &slot{c: c, local: i, color: s.freeColor(), gopher: 5, name: gokart.CleanName(names[i])})
	}
	s.clients[c.key] = c
	log.Printf("%s joined with %d player(s)", c.key, players)
	return c
}

// freeColor picks a color no human has, if any.
func (s *server) freeColor() int {
	for col := 0; col < gokart.Colors; col++ {
		taken := false
		for _, sl := range s.slots {
			if sl.color == col {
				taken = true
			}
		}
		if !taken {
			return col
		}
	}
	return 0
}

// slotName is the name slot i races under: its own, or the default.
func (s *server) slotName(i int) string {
	if i < len(s.slots) && s.slots[i].name != "" {
		return s.slots[i].name
	}
	return fmt.Sprintf("PLAYER %d", i+1)
}

func (s *server) slot(c *client, local int) *slot {
	if i := c.slots[local]; i >= 0 && i < len(s.slots) {
		return s.slots[i]
	}
	return nil
}

// leave drops a console; its karts in a race drive on as bots.
func (s *server) leave(c *client) {
	delete(s.clients, c.key)
	kept := s.slots[:0]
	for _, sl := range s.slots {
		if sl.c != c {
			kept = append(kept, sl)
		}
	}
	s.slots = kept
	for i, sl := range s.slots {
		sl.c.slots[sl.local] = i
	}
	log.Printf("%s left", c.key)
}

func (s *server) send(c *client, data []byte) {
	if s.loss > 0 && s.rng.Float64()*100 < s.loss {
		return
	}
	if s.stalling() {
		// In a stall: kept until it ends, then sent in one clump.
		s.held = append(s.held, append([]byte(nil), data...))
		s.heldTo = append(s.heldTo, c.addr)
		return
	}
	s.flush()
	if s.jitter > 0 {
		// Held for a random time: the datagrams arrive late, out of
		// order and in clumps, as they do over wifi.
		held := append([]byte(nil), data...)
		addr := c.addr
		time.AfterFunc(time.Duration(s.rng.Int64N(int64(s.jitter))), func() {
			s.conn.WriteToUDP(held, addr)
		})
		return
	}
	s.conn.WriteToUDP(data, c.addr)
}

// stalling reports whether the link is in its stall for now.
func (s *server) stalling() bool {
	return s.stall > 0 && time.Now().UnixNano()%int64(time.Second) < int64(s.stall)
}

// flush lets go of what a stall held.
func (s *server) flush() {
	for i, b := range s.held {
		s.conn.WriteToUDP(b, s.heldTo[i])
	}
	s.held, s.heldTo = s.held[:0], s.heldTo[:0]
}

// step is one tick: the lobby's countdown, or the race.
func (s *server) step() {
	now := time.Now()
	for _, c := range s.clients {
		if now.Sub(c.seen) > silence {
			s.leave(c)
		}
	}
	if s.page != nil && s.tick%spectatorEvery == 0 {
		s.page.publish(s.frame())
	}
	if s.race == nil {
		s.lobbyStep()
		return
	}
	s.raceStep()
}

func (s *server) lobbyStep() {
	ready := len(s.slots) > 0
	for _, sl := range s.slots {
		if !sl.ready {
			ready = false
		}
	}
	switch {
	case !ready:
		s.countdown = 0
	case s.countdown == 0:
		s.countdown = startAfter
		log.Printf("everyone ready, starting in %d ticks", startAfter)
	case s.countdown == 1:
		s.countdown = 0
		s.start()
		return
	default:
		s.countdown--
	}
	if s.tick%lobbyEvery == 0 {
		s.sendLobby()
	}
	s.tick++
}

func (s *server) lobbyState() *proto.LobbyState {
	st := &proto.LobbyState{Course: s.course, Skill: s.skill, Class: s.class, Laps: s.laps,
		Countdown: s.countdown, Racing: s.race != nil}
	for i, sl := range s.slots {
		st.Slots = append(st.Slots, proto.Slot{Color: sl.color, Gopher: sl.gopher, Ready: sl.ready, Name: s.slotName(i)})
	}
	return st
}

func (s *server) sendLobby() {
	data := s.lobbyState().Encode()
	for _, c := range s.clients {
		if s.race == nil || c.karts[0] < 0 {
			s.send(c, data)
		}
	}
}

// start puts the humans on the grid behind the bots and begins.
func (s *server) start() {
	n := len(s.slots)
	if n < s.minKarts {
		n = s.minKarts
	}
	if n > proto.MaxKarts {
		n = proto.MaxKarts
	}
	s.botKarts = n - len(s.slots)
	track := gokart.Courses[s.course].Build()
	seed := s.rng.Uint64()
	s.race = gokart.NewRace(track, n, s.laps, seed)
	s.races++
	s.tick = 0
	s.humanEnd = -1
	s.ending = 0
	s.inputs = make([]gokart.Input, n)
	s.bots = s.bots[:0]
	// The humans' colors, distinct, then the grid: the bots first, the
	// humans behind them.
	humans := make([]int, len(s.slots))
	for i, sl := range s.slots {
		for j := 0; j < i; j++ {
			if humans[j] == sl.color {
				sl.color = s.freeColor()
				break
			}
		}
		humans[i] = sl.color
	}
	colors := gokart.AssignColors(humans, s.botKarts)
	humanGophers := make([]int, len(s.slots))
	for i, sl := range s.slots {
		humanGophers[i] = sl.gopher
	}
	gophers := gokart.AssignGophers(colors, humanGophers, s.botKarts, seed)
	for i := 0; i < s.botKarts; i++ {
		s.bots = append(s.bots, gokart.NewBot(s.rng, i, s.botKarts, s.skill))
	}
	s.names = make([]string, n)
	copy(s.names, gokart.PickBotNames(seed, s.botKarts))
	for i := range s.slots {
		s.names[s.botKarts+i] = s.slotName(i)
	}
	for i := range s.race.Karts {
		s.race.Karts[i].Color = colors[i]
		s.race.Karts[i].Gopher = gophers[i]
	}
	s.race.SetClass(s.class)
	for _, c := range s.clients {
		for i := range c.karts {
			c.karts[i] = -1
		}
		c.lastSeq, c.queue, c.spoke = 0, nil, false
		c.repeats, c.dropped = 0, 0
		c.last = [proto.MaxLocal]byte{}
	}
	for i, sl := range s.slots {
		sl.c.karts[sl.local] = s.botKarts + i
		sl.ready = false
	}
	s.startMsg = make(map[string][]byte)
	for _, c := range s.clients {
		if c.karts[0] >= 0 {
			s.startMsg[c.key] = (&proto.Start{Course: s.course, Class: s.class, Laps: s.laps, Seed: seed,
				Colors: colors, Gophers: gophers, Karts: c.karts, Bots: s.botKarts, Names: s.names}).Encode()
		}
	}
	log.Printf("race %d on %s: %d karts, %d laps, %d %s bots, %s, colors %v, names %v",
		s.races, gokart.Courses[s.course].Name, n, s.laps, s.botKarts, gokart.SkillNames[s.skill], gokart.ClassNames[s.class], colors, s.names)
}

func (s *server) raceStep() {
	r := s.race
	for i := range s.bots {
		s.inputs[i] = s.bots[i].Input(s.rng, r, i, s.tick)
	}
	// A kart whose console is gone drives itself.
	for i := s.botKarts; i < len(r.Karts); i++ {
		s.inputs[i] = r.Drive(i, 0, 0.95)
		if s.tick < gokart.Countdown {
			s.inputs[i].Accel = false
		}
	}
	for _, c := range s.clients {
		if c.karts[0] < 0 {
			continue
		}
		if len(c.queue) == 0 {
			c.repeats++
		}
		if n := len(c.queue) - inputBacklog; n > 0 {
			c.dropped += n
		}
		for len(c.queue) > inputBacklog {
			c.queue = c.queue[1:]
		}
		if len(c.queue) > 0 {
			q := c.queue[0]
			c.queue = c.queue[1:]
			c.lastSeq, c.last = q.seq, q.inputs
		}
		for p := 0; p < c.players; p++ {
			if k := c.karts[p]; k >= 0 {
				s.inputs[k] = proto.UnpackInput(c.last[p])
			}
		}
	}
	if s.tick < gokart.Countdown {
		for i := range s.inputs {
			s.inputs[i] = gokart.Input{}
		}
	}
	r.Step(s.inputs)
	s.tick++

	snap := proto.Capture(r, 0).Encode()
	for _, c := range s.clients {
		if c.karts[0] < 0 {
			continue
		}
		if !c.spoke {
			s.send(c, s.startMsg[c.key])
		}
		// The acknowledgement is the console's own; the rest is shared.
		msg := make([]byte, len(snap))
		copy(msg, snap)
		msg[5], msg[6], msg[7], msg[8] = byte(c.lastSeq), byte(c.lastSeq>>8), byte(c.lastSeq>>16), byte(c.lastSeq>>24)
		s.send(c, msg)
	}
	if s.tick%lobbyEvery == 0 {
		s.sendLobby() // for consoles waiting the race out
	}
	if s.tick%statsEvery == 0 {
		log.Printf("race %d tick %d, %d consoles: %s", s.races, s.tick, len(s.clients), s.window.report())
	}

	humans := 0
	done := true
	for i := s.botKarts; i < len(r.Karts); i++ {
		humans++
		if !r.Finished(i) {
			done = false
		}
	}
	if done && s.humanEnd < 0 {
		s.humanEnd = s.tick
		log.Printf("race %d: everyone finished at tick %d", s.races, s.tick)
		for _, c := range s.clients {
			log.Printf("  %s: %d ticks without an input, %d inputs too old", c.key, c.repeats, c.dropped)
		}
	}
	if (s.humanEnd >= 0 && s.tick-s.humanEnd >= endAfter) || s.tick >= raceLimit || humans == 0 || len(s.clients) == 0 {
		s.end()
	}
}

// end closes the race: End is repeated for a while, then the lobby.
func (s *server) end() {
	if s.ending == 0 {
		log.Printf("race %d over the wire: %s", s.races, s.total.report())
	}
	data := (&proto.End{}).Encode()
	for _, c := range s.clients {
		if c.karts[0] >= 0 {
			s.send(c, data)
		}
	}
	s.ending++
	if s.ending >= endRepeats {
		s.race = nil
		s.countdown = 0
		for _, c := range s.clients {
			for i := range c.karts {
				c.karts[i] = -1
			}
		}
		log.Printf("race %d over, back to the lobby", s.races)
	}
}
