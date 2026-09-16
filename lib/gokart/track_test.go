package gokart

import "testing"

// A prop before the line goes on the segments at the end of the loop.
func TestPropsBeforeTheLineWrap(t *testing.T) {
	track := &Track{}
	track.Straight(100)
	track.AddProp(-3, KindCone, 0.5)
	track.AddObstacle(-1, KindBarrier, 0, 0.5, false)
	if len(track.Segments[97].Props) != 1 || len(track.Segments[99].Props) != 1 {
		t.Errorf("props before the line: segment 97 has %d, 99 has %d", len(track.Segments[97].Props), len(track.Segments[99].Props))
	}
}
