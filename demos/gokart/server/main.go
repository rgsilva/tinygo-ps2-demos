// The GoKart server: hosts races for consoles on the network. It answers
// on one UDP port and, every half second, tells the local network where
// it is with a beacon on the discovery port.
//
// Consoles join a lobby; when every player is ready the race starts
// after a short countdown, bots filling the grid. The server runs the
// race at 60 Hz from the consoles' inputs and sends each a snapshot
// every tick. See demos/gokart/sim/proto for the messages.
package main

import (
	"flag"
	"fmt"
	"log"
	"net"
	"time"

	"github.com/rgsilva/ps2go-demos/demos/gokart/sim/proto"
)

func main() {
	port := flag.Int("port", proto.GamePort, "UDP port of the server")
	beacon := flag.Bool("beacon", true, "announce the server on the local network")
	minKarts := flag.Int("karts", 5, "karts on the grid at least, bots filling in")
	jitter := flag.Duration("jitter", 0, "hold each datagram a random time up to this (a poor link)")
	stall := flag.Duration("stall", 0, "hold every datagram for this long once a second, then let them go at once (wifi)")
	loss := flag.Float64("loss", 0, "drop this percentage of the datagrams")
	httpPort := flag.Int("http", proto.SpectatorPort, "TCP port of the spectator page, 0 for none")
	flag.Parse()

	conn, err := net.ListenUDP("udp4", &net.UDPAddr{Port: *port})
	if err != nil {
		log.Fatal(err)
	}
	log.Printf("listening on udp %d", *port)
	if *beacon {
		go announce(*port)
	}
	s := newServer(conn, *minKarts)
	s.jitter, s.stall, s.loss = *jitter, *stall, *loss
	if *httpPort > 0 {
		s.page = newSpectator()
		go s.page.serve(*httpPort)
	}
	if s.jitter > 0 || s.stall > 0 || s.loss > 0 {
		log.Printf("impaired on purpose: jitter %s, stall %s, loss %.0f%%", s.jitter, s.stall, s.loss)
	}
	s.run()
}

// announce broadcasts a beacon naming this host's address on each
// network it is on.
func announce(port int) {
	conn, err := net.ListenUDP("udp4", &net.UDPAddr{})
	if err != nil {
		log.Fatal(err)
	}
	for {
		for _, ip := range localIPv4() {
			bcast := make(net.IP, 4)
			for i := range bcast {
				bcast[i] = ip.IP[i] | ^ip.Mask[i]
			}
			msg := fmt.Sprintf("%s %s %d\n", proto.BeaconMagic, ip.IP, port)
			conn.WriteToUDP([]byte(msg), &net.UDPAddr{IP: bcast, Port: proto.BeaconPort})
		}
		time.Sleep(proto.BeaconEvery)
	}
}

// localIPv4 lists the IPv4 networks of the up, non-loopback interfaces.
func localIPv4() []*net.IPNet {
	var out []*net.IPNet
	ifaces, _ := net.Interfaces()
	for _, ifc := range ifaces {
		if ifc.Flags&net.FlagUp == 0 || ifc.Flags&net.FlagLoopback != 0 || ifc.Flags&net.FlagBroadcast == 0 {
			continue
		}
		addrs, _ := ifc.Addrs()
		for _, a := range addrs {
			if n, ok := a.(*net.IPNet); ok && n.IP.To4() != nil {
				out = append(out, &net.IPNet{IP: n.IP.To4(), Mask: n.Mask})
			}
		}
	}
	return out
}
