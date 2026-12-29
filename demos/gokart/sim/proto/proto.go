// Package proto is what the GoKart server and the consoles say to each
// other, shared by both sides: UDP datagrams, little-endian, the first
// byte naming the message.
//
// A console sends Hello until it is welcomed, then Lobby while in the
// lobby and Inputs during a race, every frame. The server sends
// LobbyState while the console is in the lobby, Start when a race
// begins, a Snapshot every tick of it, and End when it is over.
package proto

import (
	"errors"
	"time"

	gokart "github.com/rgsilva/ps2go-demos/demos/gokart/sim"
)

const (
	Version       = 1
	GamePort      = 7777      // the server's UDP port
	SpectatorPort = 7780      // the server's page for the audience, over HTTP
	BeaconPort    = 7778      // where consoles listen for the beacon
	BeaconMagic   = "GOKART1" // a beacon: this, the server's IP and port
	BeaconEvery   = 500 * time.Millisecond

	MaxLocal = 2 // players on one console
	MaxKarts = 8
	MaxSize  = 900 // bytes of a datagram: the console receives 960 per call

	// A ping is echoed back as it came: the magic, then whatever the
	// console put in it (a sequence number and a send time).
	PingMagic = "PING"
	PingSize  = 32
)

// Message kinds, the first byte.
const (
	KindHello      = 'H' // console: Hello
	KindLobby      = 'L' // console: Lobby
	KindInputs     = 'I' // console: Inputs
	KindBye        = 'B' // console: leaving
	KindWelcome    = 'W' // server: Welcome
	KindLobbyState = 'Y' // server: LobbyState
	KindStart      = 'G' // server: Start
	KindSnapshot   = 'N' // server: Snapshot
	KindEnd        = 'E' // server: the race is over, back to the lobby
)

var ErrShort = errors.New("proto: short message")

// Hello asks to join with Players local players, under the Names they
// have chosen (an empty one takes the server's default).
type Hello struct {
	Players int
	Names   [MaxLocal]string
}

// Lobby is a console's lobby choices: whether its players are ready,
// their colors and names, and a course, a bot skill, an engine class
// and a lap count it asks for (-1 for no change). The names come with
// every Lobby, so that an edit reaches the server.
type Lobby struct {
	Ready   bool
	Colors  [MaxLocal]int
	Gophers [MaxLocal]int
	Course  int
	Skill   int
	Class   int // the engine class, -1 for no change
	Laps    int // the laps of the next race, -1 for no change
	Names   [MaxLocal]string
}

// Inputs are a console's inputs for the frames up to Seq, oldest first,
// one row per frame with a packed Input per local player: a lost
// datagram is covered by the next.
type Inputs struct {
	Seq    uint32
	Frames [][MaxLocal]byte
}

// Welcome answers a Hello with the console's slots, -1 for none.
type Welcome struct {
	Slots [MaxLocal]int
}

// A Slot is a place in the lobby.
type Slot struct {
	Color  int
	Gopher int
	Ready  bool
	Bot    bool
	Name   string
}

// LobbyState is the lobby as the server sees it; Countdown is the
// frames left before the race starts, 0 when it is not starting, and
// Racing says a race is on that the console will have to wait out.
type LobbyState struct {
	Course    int
	Skill     int
	Class     int
	Laps      int
	Countdown int
	Racing    bool
	Slots     []Slot
}

// Start begins a race: what to build, which karts are this console's,
// and how many of the karts are bots (the first ones; the rest are
// players on some console). Names is one name per kart, as long as
// Colors.
type Start struct {
	Course  int
	Class   int
	Laps    int
	Seed    uint64
	Colors  []int
	Gophers []int
	Karts   [MaxLocal]int
	Bots    int
	Names   []string
}

// A ConeMove is a cone that has been knocked out of the place the track
// gives it: how far forward it now stands, in world units, and how far
// across. The cones that have not been touched are not sent at all,
// which is most of them and keeps a snapshot inside a datagram.
type ConeMove struct {
	Cone int
	Pos  float32
	X    float32
}

// ConeStep is the precision of a cone's distance from its place.
const ConeStep = 0.25

// A Snapshot is the race after a tick: every kart, the road items, the
// events of the tick, and Ack, the sequence of the last input of the
// console the snapshot is for that went into it. Road items carry their
// lateral position in 1/XScale units; a kart's Held is not sent.
type Snapshot struct {
	Tick       uint32
	Ack        uint32
	Karts      []gokart.Kart
	Missiles   []gokart.Missile
	Oils       []gokart.Oil
	Bombs      []gokart.Bomb
	Fakes      []gokart.Fake
	Boxes      []int // frames until each box is back; 0 when present
	Coins      []bool
	Cones      []ConeMove
	Bumps      []gokart.Bump
	Hits       []gokart.Hit
	Pickups    []int
	CoinPicks  []int
	Stolen     []int
	Explosions []gokart.Explosion
	PropHits   []gokart.PropHit
	ConeHits   []gokart.ConeHit
}

// End says the race is over; the console goes back to the lobby.
type End struct{}

func (e *End) Encode() []byte { return []byte{KindEnd} }

// PackInput packs an Input in a byte.
func PackInput(in gokart.Input) byte {
	var b byte
	if in.Accel {
		b |= 1
	}
	if in.Brake {
		b |= 2
	}
	if in.Left {
		b |= 4
	}
	if in.Right {
		b |= 8
	}
	if in.Use {
		b |= 16
	}
	return b
}

// UnpackInput is the reverse of PackInput.
func UnpackInput(b byte) gokart.Input {
	return gokart.Input{Accel: b&1 != 0, Brake: b&2 != 0, Left: b&4 != 0, Right: b&8 != 0, Use: b&16 != 0}
}

// Capture takes a Snapshot of r after its last Step.
func Capture(r *gokart.Race, ack uint32) *Snapshot {
	s := &Snapshot{Tick: uint32(r.Tick), Ack: ack,
		Karts: r.Karts, Missiles: r.Missiles, Oils: r.Oils, Bombs: r.Bombs, Fakes: r.Fakes,
		Bumps: r.Bumps, Hits: r.Hits, Pickups: r.Pickups, CoinPicks: r.CoinPickups, Stolen: r.Stolen,
		Explosions: r.Explosions, PropHits: r.PropHits, ConeHits: r.ConeHits}
	s.Boxes = make([]int, len(r.Boxes))
	for i, b := range r.Boxes {
		if b.Respawn > r.Tick {
			s.Boxes[i] = b.Respawn - r.Tick
		}
	}
	s.Coins = make([]bool, len(r.RoadCoins))
	for i, c := range r.RoadCoins {
		s.Coins[i] = c.Taken
	}
	for i := range r.Cones {
		pos, x := conePlace(r.Track, i)
		dp, dx := r.Track.Wrap(r.Cones[i].Pos-pos), r.Cones[i].X-x
		if dp > ConeStep && dp < float32(len(r.Track.Segments))*gokart.SegmentLength/2 || dx > 0.01 || dx < -0.01 {
			s.Cones = append(s.Cones, ConeMove{Cone: i, Pos: dp, X: dx})
		}
	}
	return s
}

// conePlace is where the track puts cone i, before anything knocks it.
func conePlace(t *gokart.Track, i int) (pos, x float32) {
	c := t.Cones[i]
	return float32(c.Seg) * gokart.SegmentLength, c.X
}

// Apply puts the Snapshot's state into r, a race built like the
// server's; the events of the tick are r's events afterwards.
func (s *Snapshot) Apply(r *gokart.Race) {
	r.Tick = int(s.Tick)
	copy(r.Karts, s.Karts)
	r.SetClass(r.Class) // not sent with the karts
	r.Missiles = append(r.Missiles[:0], s.Missiles...)
	r.Oils = append(r.Oils[:0], s.Oils...)
	r.Bombs = append(r.Bombs[:0], s.Bombs...)
	r.Fakes = append(r.Fakes[:0], s.Fakes...)
	for i := range r.Boxes {
		if i < len(s.Boxes) {
			r.Boxes[i].Respawn = 0
			if s.Boxes[i] > 0 {
				r.Boxes[i].Respawn = r.Tick + s.Boxes[i]
			}
		}
	}
	for i := range r.RoadCoins {
		if i < len(s.Coins) {
			r.RoadCoins[i].Taken = s.Coins[i]
		}
	}
	for i := range r.Cones {
		pos, x := conePlace(r.Track, i)
		r.Cones[i] = gokart.Cone{Pos: pos, X: x}
	}
	for _, m := range s.Cones {
		if m.Cone < len(r.Cones) {
			pos, x := conePlace(r.Track, m.Cone)
			r.Cones[m.Cone] = gokart.Cone{Pos: r.Track.Wrap(pos + m.Pos), X: x + m.X}
		}
	}
	r.Bumps = append(r.Bumps[:0], s.Bumps...)
	r.Hits = append(r.Hits[:0], s.Hits...)
	r.Pickups = append(r.Pickups[:0], s.Pickups...)
	r.CoinPickups = append(r.CoinPickups[:0], s.CoinPicks...)
	r.Stolen = append(r.Stolen[:0], s.Stolen...)
	r.Explosions = append(r.Explosions[:0], s.Explosions...)
	r.PropHits = append(r.PropHits[:0], s.PropHits...)
	r.ConeHits = append(r.ConeHits[:0], s.ConeHits...)
	// Only a knockable prop goes down, as in the simulation; a hit
	// naming a prop the track does not have is dropped.
	for _, h := range s.PropHits {
		if h.Seg < 0 || h.Seg >= len(r.Track.Segments) {
			continue
		}
		props := r.Track.Segments[h.Seg].Props
		if h.Prop < 0 || h.Prop >= len(props) {
			continue
		}
		if props[h.Prop].Knock {
			props[h.Prop].Down = r.Tick + gokart.PropDown
		}
	}
}
