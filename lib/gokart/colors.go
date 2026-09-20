package gokart

// The kart colors, in roster order, and how many of them one race may
// show: the console holds that many kart sheets in VRAM.
const (
	Colors     = 8
	ColorSlots = 8
)

// ColorNames names the colors on the screens that choose one.
var ColorNames = [Colors]string{"RED", "GREEN", "YELLOW", "ORANGE", "PINK", "BLUE", "PURPLE", "WHITE"}

// AssignColors gives a race's karts their colors: the bots first
// (0..bots-1), then the players in the order given, as the grid is laid
// out. The players keep what they chose (distinct, as the screens that
// choose make sure); the bots take colors no player has, in roster order
// from after the last player's, until the race shows ColorSlots of them;
// then they repeat those colors in the same order, and the players'
// after them, never more than two karts to a color.
func AssignColors(players []int, bots int) []int {
	out := make([]int, bots+len(players))
	var taken [Colors]bool
	start := 0
	for i, c := range players {
		out[bots+i] = c
		taken[c] = true
		start = (c + 1) % Colors
	}
	// The colors the bots bring in, as many as the free slots hold.
	var fresh [Colors]int
	n := 0
	room := ColorSlots - len(players)
	for i := 0; i < Colors && n < room && n < bots; i++ {
		if c := (start + i) % Colors; !taken[c] {
			fresh[n] = c
			n++
		}
	}
	// The players' colors, in the same order: what is left for the bots
	// that find no color of their own.
	var rest [Colors]int
	m := 0
	for i := 0; i < Colors; i++ {
		if c := (start + i) % Colors; taken[c] {
			rest[m] = c
			m++
		}
	}
	for i := 0; i < bots; i++ {
		switch {
		case n > 0 && i < 2*n:
			out[i] = fresh[i%n]
		case m > 0:
			out[i] = rest[(i-2*n)%m]
		}
	}
	return out
}

// AssignGophers gives a race's karts their drivers' colors, in the grid
// order AssignColors lays out: the bots first (0..bots-1), then the
// players, who keep the gophers they chose. paints is that grid's kart
// colors. A bot never drives a gopher of its own color, the bots'
// gophers differ from one another while the eight colors last, and the
// colors no player drives come first. The walk through the roster
// starts where the race's seed says, so one seed lays out one grid, on
// the console and on the server alike.
func AssignGophers(paints []int, playerGophers []int, bots int, seed uint64) []int {
	out := make([]int, bots+len(playerGophers))
	var worn [Colors]bool
	for i, g := range playerGophers {
		out[bots+i] = g
		worn[g] = true
	}
	// The roster: the colors no player drives, then the players', both
	// runs from where the seed points.
	var roster [Colors]int
	n, spare, start := 0, 0, int(seed%Colors)
	for pass := 0; pass < 2; pass++ {
		for i := 0; i < Colors; i++ {
			if c := (start + i) % Colors; worn[c] == (pass == 1) {
				roster[n] = c
				n++
			}
		}
		if pass == 0 {
			spare = n // the colors no player drives, the roster's head
		}
	}
	for i := 0; i < bots; i++ {
		out[i] = -1
	}
	// Two sweeps: the colors no player drives, then all eight for the
	// bots the first sweep leaves without one.
	var used [Colors]bool
	for _, end := range [2]int{spare, Colors} {
		for i := 0; i < bots; i++ {
			if out[i] >= 0 {
				continue
			}
			own := -1
			for _, c := range roster[:end] {
				if used[c] {
					continue
				}
				if c != paints[i] {
					out[i], used[c] = c, true
					break
				}
				own = c
			}
			if out[i] >= 0 {
				continue
			}
			// Nothing is left but this bot's own color: give that one
			// to a bot that may drive it and take its gopher instead.
			for j := 0; own >= 0 && j < i; j++ {
				if out[j] >= 0 && paints[j] != own {
					out[i], out[j] = out[j], own
					used[own] = true
					break
				}
			}
		}
	}
	// The colors are spent: a bot shares a gopher with another rather
	// than drive its own color.
	for i := 0; i < bots; i++ {
		for k := 0; out[i] < 0 && k < Colors; k++ {
			if roster[k] != paints[i] {
				out[i] = roster[k]
			}
		}
	}
	return out
}
