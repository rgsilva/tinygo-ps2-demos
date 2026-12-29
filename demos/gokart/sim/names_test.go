package gokart

import (
	"reflect"
	"testing"
)

// Every bot name fits a name field and is upper-case letters only.
func TestBotNamesFit(t *testing.T) {
	if len(BotNames) < 36 {
		t.Fatalf("%d bot names", len(BotNames))
	}
	seen := map[string]bool{}
	for _, n := range BotNames {
		if n == "" || len(n) > NameLen {
			t.Errorf("%q is %d characters", n, len(n))
		}
		for i := 0; i < len(n); i++ {
			if n[i] < 'A' || n[i] > 'Z' {
				t.Errorf("%q is not upper-case letters", n)
				break
			}
		}
		if seen[n] {
			t.Errorf("%q twice", n)
		}
		seen[n] = true
	}
}

// The same seed picks the same names, a different one picks others.
func TestPickBotNamesIsDeterministic(t *testing.T) {
	a := PickBotNames(12345, 8)
	if b := PickBotNames(12345, 8); !reflect.DeepEqual(a, b) {
		t.Fatalf("%v then %v", a, b)
	}
	if len(a) != 8 {
		t.Fatalf("%d names", len(a))
	}
	if reflect.DeepEqual(a, PickBotNames(12346, 8)) {
		t.Errorf("another seed picks the same names: %v", a)
	}
	// A shorter pick is the start of a longer one: the order is the seed's.
	if !reflect.DeepEqual(PickBotNames(12345, 3), a[:3]) {
		t.Errorf("3 of %v is not %v", a, PickBotNames(12345, 3))
	}
	if PickBotNames(1, 0) != nil || PickBotNames(1, -1) != nil {
		t.Error("a pick of none is not empty")
	}
}

// Picks are distinct and fit a name field, past the end of the list too.
func TestPickBotNamesAreDistinct(t *testing.T) {
	for _, n := range []int{1, 8, len(BotNames), len(BotNames) + 5, 3 * len(BotNames)} {
		names := PickBotNames(7, n)
		if len(names) != n {
			t.Fatalf("%d names of %d", len(names), n)
		}
		seen := map[string]bool{}
		known := map[string]bool{}
		for _, b := range BotNames {
			known[b] = true
		}
		for _, name := range names {
			if len(name) > NameLen || name == "" {
				t.Errorf("%q is %d characters", name, len(name))
			}
			if seen[name] {
				t.Errorf("%q twice in %d names", name, n)
			}
			seen[name] = true
		}
		for i := 0; i < n && i < len(BotNames); i++ {
			if !known[names[i]] {
				t.Errorf("%q is not a bot name", names[i])
			}
		}
	}
}

func TestCleanName(t *testing.T) {
	for _, c := range []struct{ in, want string }{
		{"", ""},
		{"homer", "HOMER"},
		{"Zoidberg!", "ZOIDBERG"},
		{"  ", ""},
		{"ab   ", "AB"},
		{"a b c d e f", "A B C D"},
		{"MILHOUSE VAN HOUTEN", "MILHOUSE"},
		{"r2-d2", "R2D2"},
		{"...", ""},
		{"ricardo\n", "RICARDO"},
		{"café", "CAF"},
	} {
		if got := CleanName(c.in); got != c.want {
			t.Errorf("CleanName(%q) = %q, want %q", c.in, got, c.want)
		}
	}
	for _, s := range []string{"a very long name indeed", "12345678901234", "  padded  "} {
		if got := CleanName(s); len(got) > NameLen {
			t.Errorf("CleanName(%q) = %q, %d characters", s, got, len(got))
		}
	}
}
