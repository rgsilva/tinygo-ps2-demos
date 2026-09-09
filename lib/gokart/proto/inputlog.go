package proto

import "ps2go/lib/gokart"

// InputLogSize is how many sent inputs a console keeps, for the ones
// the server has not acknowledged yet to be resent and replayed.
const InputLogSize = 64

// An InputLog is the inputs a console sent, by sequence number.
type InputLog struct {
	Seq  uint32 // the last sequence used
	ring [InputLogSize]sentInput
}

type sentInput struct {
	seq uint32
	in  [MaxLocal]byte
}

// Push logs the next frame's input and returns its sequence.
func (l *InputLog) Push(in [MaxLocal]byte) uint32 {
	l.Seq++
	l.ring[l.Seq%InputLogSize] = sentInput{seq: l.Seq, in: in}
	return l.Seq
}

// Message is the Inputs datagram for the last n frames.
func (l *InputLog) Message(n int) *Inputs {
	msg := &Inputs{Seq: l.Seq}
	for s := int64(l.Seq) - int64(n) + 1; s <= int64(l.Seq); s++ {
		if s >= 1 {
			if e := l.ring[uint32(s)%InputLogSize]; e.seq == uint32(s) {
				msg.Frames = append(msg.Frames, e.in)
			}
		}
	}
	return msg
}

// Replay applies the logged inputs after ack of local player local to
// k, on track t: the kart as it should be now if the server agrees with
// what it has been told so far.
func (l *InputLog) Replay(k gokart.Kart, t *gokart.Track, ack uint32, local int) gokart.Kart {
	for s := ack + 1; s <= l.Seq; s++ {
		if e := l.ring[s%InputLogSize]; e.seq == s {
			k.Update(t, UnpackInput(e.in[local]))
		}
	}
	return k
}
