// Net ping: what talking to the GoKart server costs a frame on the
// console. It brings the network up, finds the server (its beacon on the
// local network, else the harness host), then sends it a ping every frame
// and polls for the echo, timing every socket call. The averages and
// maxima of a second's worth go on screen and on the serial port.
package main

import (
	"encoding/binary"
	"strconv"
	"strings"
	"time"

	"net/netip"

	"github.com/rgsilva/ps2go-demos/demos/gokart/sim/proto"
	"github.com/rgsilva/ps2go/debug"
	"github.com/rgsilva/ps2go/ps2ip"
	"github.com/rgsilva/ps2go/ps2net"
	"tinygo.org/x/drivers/netdev"
)

const (
	fallback   = "host.ps2go" // the harness's name for this machine
	listenFor  = 3 * time.Second
	frameEvery = 16667 * time.Microsecond
	report     = 60  // pings per report
	giveUp     = 300 // pings without an echo before searching again
	pollEvery  = 1 * time.Millisecond
)

var d = &ps2net.Driver{}

func main() {
	debug.Init()
	debug.Printf("GoKart net ping\n\n")
	debug.Printf("Bringing the network up (DHCP)...\n")
	cfg, err := ps2net.Up(ps2ip.Config{DHCP: true}, 30*time.Second)
	if err != nil {
		debug.Printf("fatal: %v\n", err)
		for {
		}
	}
	debug.Printf("Network up: %s\n\n", cfg)
	for {
		server, ok := discover()
		if !ok {
			debug.Printf("no server; listening again\n")
			continue
		}
		debug.Printf("server %s\n", server)
		ping(server)
	}
}

// discover waits for the server's beacon; without one it tries the
// harness host by name.
func discover() (netip.AddrPort, bool) {
	debug.Printf("Listening for a beacon on port %d...\n", proto.BeaconPort)
	fd, err := d.Socket(netdev.AF_INET, netdev.SOCK_DGRAM, netdev.IPPROTO_UDP)
	if err != nil {
		debug.Printf("socket: %v\n", err)
		return netip.AddrPort{}, false
	}
	defer d.Close(fd)
	if err := d.Bind(fd, netip.AddrPortFrom(netip.IPv4Unspecified(), proto.BeaconPort)); err != nil {
		debug.Printf("bind: %v\n", err)
		return netip.AddrPort{}, false
	}
	buf := make([]byte, 64)
	n, err := d.Recv(fd, buf, 0, time.Now().Add(listenFor))
	if err == nil {
		f := strings.Fields(string(buf[:n]))
		if len(f) == 3 && f[0] == proto.BeaconMagic {
			ip, err1 := netip.ParseAddr(f[1])
			port, err2 := strconv.Atoi(f[2])
			if err1 == nil && err2 == nil {
				debug.Printf("beacon from %s\n", f[1])
				return netip.AddrPortFrom(ip, uint16(port)), true
			}
		}
		debug.Printf("odd beacon: %q\n", buf[:n])
	}
	debug.Printf("no beacon; trying %s\n", fallback)
	ip, err := d.GetHostByName(fallback)
	if err != nil {
		debug.Printf("%s: %v\n", fallback, err)
		return netip.AddrPort{}, false
	}
	return netip.AddrPortFrom(ip, proto.GamePort), true
}

// A stat is the sum and the maximum of a call's durations since the
// last report.
type stat struct {
	sum, max time.Duration
	n        int
}

func (s *stat) add(t time.Duration) {
	s.sum += t
	s.n++
	if t > s.max {
		s.max = t
	}
}

func (s *stat) String() string {
	if s.n == 0 {
		return "-"
	}
	return us(s.sum/time.Duration(s.n)) + "/" + us(s.max)
}

// us formats a duration in microseconds (the console font has no mu).
func us(t time.Duration) string { return strconv.Itoa(int(t/time.Microsecond)) + "us" }

func (s *stat) reset() { *s = stat{} }

// ping sends the server a ping a frame and waits for the echo within the
// frame, polling, so the round trip is measured whole; it gives up when
// the echoes stop.
func ping(server netip.AddrPort) {
	fd, err := d.Socket(netdev.AF_INET, netdev.SOCK_DGRAM, netdev.IPPROTO_UDP)
	if err != nil {
		debug.Printf("socket: %v\n", err)
		return
	}
	defer d.Close(fd)
	if err := d.Connect(fd, "", server); err != nil {
		debug.Printf("connect: %v\n", err)
		return
	}
	var send, poll, recv, rtt stat
	pkt := make([]byte, proto.PingSize)
	copy(pkt, proto.PingMagic)
	buf := make([]byte, 64)
	seq, got, silent, reports := 0, 0, 0, 0
	next := time.Now()
	for {
		for time.Now().Before(next) {
		}
		next = next.Add(frameEvery)
		seq++
		binary.LittleEndian.PutUint32(pkt[4:], uint32(seq))
		binary.LittleEndian.PutUint64(pkt[8:], uint64(time.Now().UnixNano()))
		t := time.Now()
		if _, err := d.Send(fd, pkt, 0, time.Now().Add(100*time.Millisecond)); err != nil {
			debug.Printf("send: %v\n", err)
			return
		}
		send.add(time.Since(t))
		silent++
		for at := time.Now(); at.Before(next); at = at.Add(pollEvery) {
			for time.Now().Before(at) {
			}
			t = time.Now()
			ready, err := ps2net.Ready(fd)
			poll.add(time.Since(t))
			if err != nil {
				debug.Printf("select: %v\n", err)
				return
			}
			if !ready {
				continue
			}
			t = time.Now()
			n, err := d.Recv(fd, buf, 0, time.Now().Add(100*time.Millisecond))
			recv.add(time.Since(t))
			if err != nil {
				debug.Printf("recv: %v\n", err)
				return
			}
			if n < proto.PingSize || string(buf[:4]) != proto.PingMagic {
				continue
			}
			sent := time.Unix(0, int64(binary.LittleEndian.Uint64(buf[8:])))
			rtt.add(time.Since(sent))
			got++
			silent = 0
			break
		}
		if silent >= giveUp {
			debug.Printf("no echo for %d pings\n", giveUp)
			return
		}
		if seq%report == 0 {
			reports++
			debug.Printf("ping %d: send %s poll %s recv %s rtt %s echoes %d/%d\n",
				reports, send.String(), poll.String(), recv.String(), rtt.String(), got, seq)
			send.reset()
			poll.reset()
			recv.reset()
			rtt.reset()
		}
	}
}
