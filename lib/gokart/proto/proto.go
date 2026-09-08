// Package proto is what the GoKart server and the consoles say to each
// other, shared by both sides.
package proto

import "time"

const (
	GamePort    = 7777      // the server's UDP port
	BeaconPort  = 7778      // where consoles listen for the beacon
	BeaconMagic = "GOKART1" // a beacon: this, the server's IP and port
	BeaconEvery = 500 * time.Millisecond

	// A ping is echoed back as it came: the magic, then whatever the
	// console put in it (a sequence number and a send time).
	PingMagic = "PING"
	PingSize  = 32
)
