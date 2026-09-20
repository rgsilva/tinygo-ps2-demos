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

// BotGopher is the driver colour of bot kart in a race with seed: any of
// the eight, the same on the server and the console.
func BotGopher(seed uint64, kart int) int {
	return int((seed + uint64(kart)*0x9e3779b97f4a7c15) % Colors)
}
