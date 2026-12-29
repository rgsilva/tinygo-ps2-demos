package main

import (
	"net/netip"
	"strconv"
	"strings"
	"time"

	gokart "github.com/rgsilva/ps2go-demos/demos/gokart/sim"
	"github.com/rgsilva/ps2go-demos/demos/gokart/sim/proto"
	"github.com/rgsilva/ps2go/debug"
	"github.com/rgsilva/ps2go/netman"
	"github.com/rgsilva/ps2go/ps2ip"
	"github.com/rgsilva/ps2go/ps2net"
	"tinygo.org/x/drivers/netdev"
)

// The states of the connection to the server.
const (
	netIdle   = iota
	netLink   // waiting for the ethernet link
	netDHCP   // waiting for an address
	netSearch // listening for the beacon
	netHello  // saying hello until welcomed
	netLobby  // in the lobby
	netRacing // in a race
	netFailed // gave up; status says why
)

const (
	linkFrames    = 60 * 3  // frames to wait for the link before trying anyway
	dhcpFrames    = 60 * 20 // frames to wait for a lease
	searchFrames  = 60 * 3  // frames to listen for the beacon
	helloEvery    = 30      // frames between hellos
	lobbyEvery    = 10      // frames between lobby requests
	silentFrames  = 60 * 5  // frames without a datagram before giving up
	addrEvery     = 60      // frames between readings of the console's address
	inputHistory  = 3       // frames of inputs in every datagram
	fallbackHost  = "host.ps2go"
	pollsPerFrame = 4 // datagrams read in one frame at most
)

// netClient is the console's side of the protocol, polled every frame.
type netClient struct {
	d        ps2net.Driver
	state    int
	since    int // frame the state was entered
	status   string
	fd       int // the game socket, -1 when closed
	beaconFd int
	server   netip.AddrPort
	players  int
	names    [proto.MaxLocal]string // this console's players', empty for the server's default
	slots    [proto.MaxLocal]int
	lobby    proto.LobbyState
	req      proto.Lobby
	start    proto.Start
	log      proto.InputLog
	lastRecv int               // frame of the last datagram from the server
	snaps    [2]proto.Snapshot // the snapshot in use and the one a datagram decodes into
	snap     *proto.Snapshot   // the newest snapshot accepted
	lastTick int               // its tick; an older one is dropped
	clump    int               // snapshots read in the last frame
	fresh    bool              // a snapshot arrived this frame
	predict  bool
	sendBuf  []byte
	ticks    int // snapshots applied
	buf      []byte
	addrLine string // the lobby's address line, built now and then
	addrAt   int    // the frame it was built
}

// address is the lobby's line naming the server and this console.
// Reading the configuration and formatting the addresses allocates, so
// it is done once a second and not on every frame drawn.
func (n *netClient) address(frame int) string {
	if n.addrLine == "" || frame-n.addrAt >= addrEvery {
		n.addrAt = frame
		console := ""
		if cfg, err := ps2ip.GetConfig(); err == nil {
			console = "   CONSOLE " + cfg.IP.String()
		}
		n.addrLine = "SERVER " + n.server.Addr().String() + console
	}
	return n.addrLine
}

func newNetClient() *netClient {
	n := &netClient{fd: -1, beaconFd: -1, players: 1, predict: true, buf: make([]byte, 1024), lastTick: -1}
	n.snap = &n.snaps[0]
	return n
}

// scratch is the Snapshot not in use, which the next datagram decodes
// into: a half-decoded one must not replace the one being drawn.
func (n *netClient) scratch() *proto.Snapshot {
	if n.snap == &n.snaps[0] {
		return &n.snaps[1]
	}
	return &n.snaps[0]
}

func (n *netClient) enter(state int, frame int, status string) {
	n.state, n.since, n.status = state, frame, status
}

// begin starts the connection: an address, then the server.
func (n *netClient) begin(frame int) {
	n.req = proto.Lobby{Course: -1, Skill: -1, Class: -1, Laps: -1, Colors: [proto.MaxLocal]int{-1, -1}, Gophers: [proto.MaxLocal]int{-1, -1}}
	n.ticks = 0
	cfg, err := ps2ip.GetConfig()
	if err == nil && cfg.Bound {
		n.enter(netSearch, frame, "LOOKING FOR A SERVER")
		n.listen()
		return
	}
	n.enter(netLink, frame, "WAITING FOR THE LINK")
}

// dhcp asks for an address.
func (n *netClient) dhcp(frame int) {
	if err := ps2ip.StartDHCP(); err != nil {
		n.enter(netFailed, frame, "NO NETWORK")
		return
	}
	n.enter(netDHCP, frame, "GETTING AN ADDRESS")
}

// listen opens the beacon socket.
func (n *netClient) listen() {
	fd, err := n.d.Socket(netdev.AF_INET, netdev.SOCK_DGRAM, netdev.IPPROTO_UDP)
	if err != nil {
		n.state, n.status = netFailed, "NO SOCKET"
		return
	}
	if err := n.d.Bind(fd, netip.AddrPortFrom(netip.IPv4Unspecified(), proto.BeaconPort)); err != nil {
		n.d.Close(fd)
		n.state, n.status = netFailed, "NO SOCKET"
		return
	}
	n.beaconFd = fd
}

// connect opens the game socket to the server and starts the hellos.
func (n *netClient) connect(frame int) {
	if n.beaconFd >= 0 {
		n.d.Close(n.beaconFd)
		n.beaconFd = -1
	}
	fd, err := n.d.Socket(netdev.AF_INET, netdev.SOCK_DGRAM, netdev.IPPROTO_UDP)
	if err != nil {
		n.enter(netFailed, frame, "NO SOCKET")
		return
	}
	// A local port of our own choosing: the stack would hand every
	// console the same first port, and behind the emulator's network
	// (one host address for all instances) that made them one client.
	port := uint16(40000 + (time.Now().UnixNano()/1000)%20000)
	n.d.Bind(fd, netip.AddrPortFrom(netip.IPv4Unspecified(), port))
	if err := n.d.Connect(fd, "", n.server); err != nil {
		n.d.Close(fd)
		n.enter(netFailed, frame, "NO SOCKET")
		return
	}
	n.fd = fd
	n.lastRecv = frame
	n.addrLine = "" // another server: the line is built again
	n.enter(netHello, frame, "JOINING "+n.server.Addr().String())
	debug.Serialf("net server %s\n", n.server)
	n.send((&proto.Hello{Players: n.players, Names: n.names}).Encode())
}

// close leaves the server and drops the sockets.
func (n *netClient) close() {
	if n.fd >= 0 {
		n.send([]byte{proto.KindBye})
		n.d.Close(n.fd)
		n.fd = -1
	}
	if n.beaconFd >= 0 {
		n.d.Close(n.beaconFd)
		n.beaconFd = -1
	}
	n.state = netIdle
}

func (n *netClient) send(b []byte) {
	if n.fd >= 0 {
		n.d.Send(n.fd, b, 0, time0())
	}
}

// poll runs the connection for a frame: the state's own business, then
// whatever the server sent. It returns the messages that change the
// game's screen: KindStart, KindEnd, or 0.
func (n *netClient) poll(frame int) byte {
	switch n.state {
	case netLink:
		// The emulated adapter never reports the link: after a while
		// DHCP is the test.
		if netman.LinkUp() || frame-n.since > linkFrames {
			n.dhcp(frame)
		}
	case netDHCP:
		if frame%10 == 0 {
			if cfg, err := ps2ip.GetConfig(); err == nil && cfg.Bound {
				debug.Serialf("net address %s\n", cfg.IP)
				n.enter(netSearch, frame, "LOOKING FOR A SERVER")
				n.listen()
			} else if frame-n.since > dhcpFrames {
				n.enter(netFailed, frame, "NO ADDRESS (CABLE?)")
			}
		}
	case netSearch:
		if n.beaconFd < 0 {
			return 0
		}
		if ready, _ := ps2net.Ready(n.beaconFd); ready {
			m, err := n.d.Recv(n.beaconFd, n.buf, 0, time0())
			if err == nil {
				if addr, ok := parseBeacon(n.buf[:m]); ok {
					n.server = addr
					n.connect(frame)
				}
			}
		} else if frame-n.since > searchFrames {
			// No beacon: the harness host, by name.
			if ip, err := n.d.GetHostByName(fallbackHost); err == nil {
				n.server = netip.AddrPortFrom(ip, proto.GamePort)
				n.connect(frame)
			} else {
				n.enter(netFailed, frame, "NO SERVER FOUND")
			}
		}
	case netHello:
		if (frame-n.since)%helloEvery == 0 {
			n.send((&proto.Hello{Players: n.players, Names: n.names}).Encode())
		}
	case netLobby:
		if (frame-n.since)%lobbyEvery == 0 {
			n.send(n.req.Encode())
			n.req.Course, n.req.Skill, n.req.Class, n.req.Laps = -1, -1, -1, -1
		}
	}
	if n.fd < 0 {
		return 0
	}
	if frame-n.lastRecv > silentFrames {
		debug.Serialf("net lost\n")
		n.close()
		n.enter(netFailed, frame, "CONNECTION LOST")
		return 0
	}
	n.fresh, n.clump = false, 0
	var change byte
	for i := 0; i < pollsPerFrame; i++ {
		ready, err := ps2net.Ready(n.fd)
		if err != nil || !ready {
			break
		}
		m, err := n.d.Recv(n.fd, n.buf, 0, time0())
		if err != nil || m == 0 {
			break
		}
		n.lastRecv = frame
		if c := n.handle(n.buf[:m], frame); c != 0 {
			change = c
		}
	}
	return change
}

// handle takes one datagram from the server.
func (n *netClient) handle(b []byte, frame int) byte {
	switch b[0] {
	case proto.KindWelcome:
		var w proto.Welcome
		if w.Decode(b) == nil && n.state == netHello {
			n.slots = w.Slots
			n.req.Colors = [proto.MaxLocal]int{-1, -1}
			n.req.Gophers = [proto.MaxLocal]int{-1, -1}
			n.enter(netLobby, frame, "")
			debug.Serialf("net lobby slot %d\n", w.Slots[0])
		}
	case proto.KindLobbyState:
		if n.lobby.Decode(b) == nil && n.state == netLobby {
			// The server's pick of a color stands until the player
			// changes it.
			for i := 0; i < n.players; i++ {
				if s := n.slots[i]; n.req.Colors[i] < 0 && s >= 0 && s < len(n.lobby.Slots) {
					n.req.Colors[i] = n.lobby.Slots[s].Color
					n.req.Gophers[i] = n.lobby.Slots[s].Gopher
				}
			}
		}
	case proto.KindStart:
		if n.state != netRacing && n.start.Decode(b) == nil {
			n.enter(netRacing, frame, "")
			n.log = proto.InputLog{}
			n.ticks = 0
			n.lastTick = -1 // a new race counts from its own first tick
			debug.Serialf("net start course %d kart %d of %d color %d\n", n.start.Course, n.start.Karts[0], len(n.start.Colors), n.start.Colors[n.start.Karts[0]])
			return proto.KindStart
		}
	case proto.KindSnapshot:
		tick, ok := proto.SnapshotTick(b)
		if n.state == netRacing && ok && int(tick) > n.lastTick {
			if s := n.scratch(); s.Decode(b) == nil {
				n.snap, n.lastTick = s, int(tick)
				n.fresh = true
				n.clump++
				n.ticks++
			}
		}
	case proto.KindEnd:
		if n.state == netRacing {
			n.enter(netLobby, frame, "")
			n.req.Ready = false
			debug.Serialf("net end\n")
			return proto.KindEnd
		}
	}
	return 0
}

// sendInputs sends this frame's input with the last few before it.
func (n *netClient) sendInputs(in [proto.MaxLocal]byte) {
	n.log.Push(in)
	n.sendBuf = n.log.Append(n.sendBuf, inputHistory)
	n.send(n.sendBuf)
}

// predicted is the console's kart as it should look now: the server's
// last word on it, with the inputs the server has not seen yet replayed.
func (n *netClient) predicted(t *gokart.Track, base gokart.Kart, local int) gokart.Kart {
	return n.log.Replay(base, t, n.snap.Ack, local)
}

// time0 is the deadline of a call that must not wait: the socket was
// checked ready, or the send takes what the socket takes.
func time0() time.Time { return time.Now() }

// parseBeacon reads "GOKART1 <ip> <port>".
func parseBeacon(b []byte) (netip.AddrPort, bool) {
	f := strings.Fields(string(b))
	if len(f) != 3 || f[0] != proto.BeaconMagic {
		return netip.AddrPort{}, false
	}
	ip, err1 := netip.ParseAddr(f[1])
	port, err2 := strconv.Atoi(f[2])
	if err1 != nil || err2 != nil {
		return netip.AddrPort{}, false
	}
	return netip.AddrPortFrom(ip, uint16(port)), true
}
