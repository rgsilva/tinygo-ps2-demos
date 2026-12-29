package gokart

import (
	"math/rand/v2"
	"strconv"
)

// NameLen is the characters a kart's name may have.
const NameLen = 8

// BotNames are the names the computer drivers race under: upper case,
// letters only, none longer than NameLen.
var BotNames = [...]string{
	"HOMER", "MARGE", "BART", "LISA", "MAGGIE", "MILHOUSE", "FLANDERS", "MOE",
	"BARNEY", "APU", "RALPH", "NELSON", "WIGGUM", "SKINNER", "KRUSTY", "LENNY",
	"CARL", "SMITHERS", "BURNS", "PATTY", "SELMA", "WILLIE", "OTTO", "EDNA",
	"QUIMBY", "HIBBERT", "ITCHY", "SCRATCHY", "MARTIN", "FRY", "LEELA", "BENDER",
	"ZOIDBERG", "HERMES", "AMY", "KIF", "ZAPP", "NIBBLER", "MOM", "CALCULON",
	"SCRUFFY", "LRRR", "URL", "ELZAR", "MORBO", "ROBERTO", "FLEXO", "HUBERT",
}

// nameStream is the second word of the name generator's seed, so that
// the same race seed picks the same names everywhere.
const nameStream = 0x6b617274

// PickBotNames picks n names from BotNames, distinct and in a shuffled
// order that only depends on seed. Past the end of the list the names
// come round again with the round's number stuck on the end, the name
// cut short to leave room for it (MILHOUS2).
func PickBotNames(seed uint64, n int) []string {
	if n <= 0 {
		return nil
	}
	r := rand.New(rand.NewPCG(seed, nameStream))
	order := make([]int, len(BotNames))
	for i := range order {
		order[i] = i
	}
	r.Shuffle(len(order), func(i, j int) { order[i], order[j] = order[j], order[i] })
	names := make([]string, n)
	for i := range names {
		s := BotNames[order[i%len(order)]]
		if round := i / len(order); round > 0 {
			suffix := strconv.Itoa(round + 1)
			if len(s)+len(suffix) > NameLen {
				s = s[:NameLen-len(suffix)]
			}
			s += suffix
		}
		names[i] = s
	}
	return names
}

// CleanName is s as a name: upper case, A-Z, 0-9 and spaces only, at
// most NameLen characters, without trailing spaces.
func CleanName(s string) string {
	b := make([]byte, 0, NameLen)
	for i := 0; i < len(s) && len(b) < NameLen; i++ {
		c := s[i]
		if c >= 'a' && c <= 'z' {
			c -= 'a' - 'A'
		}
		if c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == ' ' {
			b = append(b, c)
		}
	}
	for len(b) > 0 && b[len(b)-1] == ' ' {
		b = b[:len(b)-1]
	}
	return string(b)
}
