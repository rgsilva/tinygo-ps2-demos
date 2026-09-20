package gokart

import "testing"

// A race's colors: how many karts each one is on, and how many are used.
func colorCounts(colors []int) ([Colors]int, int) {
	var n [Colors]int
	distinct := 0
	for _, c := range colors {
		if n[c] == 0 {
			distinct++
		}
		n[c]++
	}
	return n, distinct
}

// Every grid AssignColors lays out: the players keep their colors, no
// color is on three karts, and the race stays inside its slots.
func TestAssignColors(t *testing.T) {
	cases := []struct {
		name     string
		players  []int
		bots     int
		distinct int // colors in the race
		twice    int // colors on two karts
	}{
		{"one player", []int{0}, 7, 8, 0},
		{"two players", []int{0, 1}, 6, 8, 0},
		{"four players", []int{0, 1, 2, 3}, 4, 8, 0},
		{"short field", []int{0}, 3, 4, 0},
		{"late colors", []int{7, 5}, 6, 8, 0},
		{"no bots", []int{2, 4}, 0, 2, 0},
		{"no players", nil, 8, 8, 0},
		{"crowded", []int{0, 1, 2, 3, 4, 5}, 2, 8, 0},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := AssignColors(c.players, c.bots)
			if len(got) != c.bots+len(c.players) {
				t.Fatalf("%d karts, want %d", len(got), c.bots+len(c.players))
			}
			for i, want := range c.players {
				if got[c.bots+i] != want {
					t.Errorf("player %d got color %d, want %d", i, got[c.bots+i], want)
				}
			}
			n, distinct := colorCounts(got)
			if distinct != c.distinct {
				t.Errorf("%d colors %v, want %d", distinct, got, c.distinct)
			}
			if distinct > ColorSlots {
				t.Errorf("%d colors, more than %d slots", distinct, ColorSlots)
			}
			twice := 0
			for col, k := range n {
				if k > 2 {
					t.Errorf("color %d on %d karts", col, k)
				}
				if k == 2 {
					twice++
				}
			}
			if twice != c.twice {
				t.Errorf("%d colors twice %v, want %d", twice, got, c.twice)
			}
		})
	}
}

// With room to spare the bots keep away from the players' colors.
func TestAssignColorsAvoidsPlayers(t *testing.T) {
	for p := 0; p < Colors; p++ {
		colors := AssignColors([]int{p}, 4)
		for i := 0; i < 4; i++ {
			if colors[i] == p {
				t.Errorf("player color %d on bot %d: %v", p, i, colors)
			}
		}
	}
}

// A player's choice moves the bots' colors along with it.
func TestAssignColorsFollowPlayer(t *testing.T) {
	a := AssignColors([]int{0}, 4)
	b := AssignColors([]int{1}, 4)
	if a[0] == b[0] {
		t.Errorf("same first bot color %v %v", a, b)
	}
	if a[0] != 1 || b[0] != 2 {
		t.Errorf("bots start at %d and %d", a[0], b[0])
	}
}

// The same inputs give the same grid, round after round of a campaign.
func TestAssignColorsIsDeterministic(t *testing.T) {
	a := AssignColors([]int{3, 6}, 6)
	b := AssignColors([]int{3, 6}, 6)
	for i := range a {
		if a[i] != b[i] {
			t.Fatalf("%v then %v", a, b)
		}
	}
}

// Every grid AssignGophers lays out: the players keep the gophers they
// chose, no bot drives a gopher of its own color, and the bots' gophers
// differ from one another while the colors last.
func TestAssignGophers(t *testing.T) {
	cases := []struct {
		name     string
		players  []int // the kart colors the players chose
		gophers  []int // the gophers they chose
		bots     int
		distinct int  // gophers among the bots
		free     bool // and none of them a player's gopher
	}{
		{"seven bots", []int{0}, []int{3}, 7, 7, true},
		{"gopher of its own color", []int{4}, []int{4}, 7, 7, true},
		{"two players", []int{0, 1}, []int{4, 5}, 6, 6, true},
		{"two players, one gopher", []int{2, 5}, []int{7, 7}, 6, 6, true},
		{"short field", []int{0}, []int{1}, 3, 3, true},
		{"no players", nil, nil, 8, 8, false},
		{"no bots", []int{1, 2}, []int{3, 4}, 0, 0, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			paints := AssignColors(c.players, c.bots)
			for seed := uint64(0); seed < 3*Colors; seed++ {
				got := AssignGophers(paints, c.gophers, c.bots, seed)
				if len(got) != c.bots+len(c.gophers) {
					t.Fatalf("%d karts, want %d", len(got), c.bots+len(c.gophers))
				}
				for i, want := range c.gophers {
					if got[c.bots+i] != want {
						t.Errorf("seed %d: player %d drives %d, want %d", seed, i, got[c.bots+i], want)
					}
				}
				var seen [Colors]bool
				distinct := 0
				for i := 0; i < c.bots; i++ {
					if got[i] == paints[i] {
						t.Errorf("seed %d: bot %d drives its own color %d: %v on %v", seed, i, got[i], got, paints)
					}
					if !seen[got[i]] {
						seen[got[i]] = true
						distinct++
					}
					for _, g := range c.gophers {
						if c.free && got[i] == g {
							t.Errorf("seed %d: bot %d drives a player's gopher %d: %v", seed, i, g, got)
						}
					}
				}
				if distinct != c.distinct {
					t.Errorf("seed %d: %d gophers on %d bots %v, want %d", seed, distinct, c.bots, got, c.distinct)
				}
			}
		})
	}
}

// One seed lays out one grid, for the server and the console alike;
// another seed lays out another.
func TestAssignGophersSeeds(t *testing.T) {
	players := []int{4, 5}
	paints := AssignColors([]int{0, 1}, 6)
	a := AssignGophers(paints, players, 6, 9)
	b := AssignGophers(paints, players, 6, 9)
	for i := range a {
		if a[i] != b[i] {
			t.Fatalf("%v then %v", a, b)
		}
	}
	moved := false
	for seed := uint64(0); seed < Colors; seed++ {
		c := AssignGophers(paints, players, 6, seed)
		for i := 0; i < 6; i++ {
			if c[i] != a[i] {
				moved = true
			}
		}
	}
	if !moved {
		t.Errorf("every seed lays out %v", a)
	}
}
