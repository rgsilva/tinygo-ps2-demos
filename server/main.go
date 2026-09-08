// The GoKart server: hosts races for consoles on the network. It answers
// on one UDP port and, every half second, tells the local network where
// it is with a beacon on the discovery port.
package main

import (
	"flag"
	"fmt"
	"log"
	"net"
	"time"

	"ps2go/lib/gokart/proto"
)

func main() {
	port := flag.Int("port", proto.GamePort, "UDP port of the server")
	beacon := flag.Bool("beacon", true, "announce the server on the local network")
	flag.Parse()

	conn, err := net.ListenUDP("udp4", &net.UDPAddr{Port: *port})
	if err != nil {
		log.Fatal(err)
	}
	log.Printf("listening on udp %d", *port)
	if *beacon {
		go announce(*port)
	}
	buf := make([]byte, 1500)
	for {
		n, from, err := conn.ReadFromUDP(buf)
		if err != nil {
			log.Print(err)
			continue
		}
		if n >= proto.PingSize && string(buf[:4]) == proto.PingMagic {
			conn.WriteToUDP(buf[:n], from)
		}
	}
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
