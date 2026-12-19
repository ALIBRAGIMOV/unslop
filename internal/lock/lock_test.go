package lock

import (
	"testing"

	"github.com/ALIBRAGIMOV/unslop/internal/protocol"
)

func TestCheck(t *testing.T) {
	req := protocol.Request{
		Source: "I use Go and C++ at Acme.",
		Keep:   []string{"C++"}, Terms: []string{"Go"}, Exclude: []string{"acme"}, MaxWords: 4,
	}
	cases := []struct {
		candidate string
		want      []protocol.Finding
	}{
		{"I use Go and C++.", []protocol.Finding{{Code: "word_limit", Side: protocol.SideCandidate, Start: 13, End: 17}}},
		{"Go, C++.", nil},
		{"Google C++", []protocol.Finding{{Code: "term_missing", Side: protocol.SideSource, Start: 6, End: 8}}},
		{"Go c++", []protocol.Finding{{Code: "keep_missing", Side: protocol.SideSource, Start: 13, End: 16}}},
		{"Go C++ ACME", []protocol.Finding{{Code: "excluded", Side: protocol.SideCandidate, Start: 7, End: 11}}},
	}
	for _, c := range cases {
		got := Check(req, c.candidate)
		if len(got) != len(c.want) {
			t.Errorf("Check(%q) = %v, want %v", c.candidate, got, c.want)
			continue
		}
		for i, w := range c.want {
			g := got[i]
			if g.Code != w.Code || g.Side != w.Side || g.Start != w.Start || g.End != w.End || g.Level != protocol.LevelBlock || g.Hint == "" {
				t.Errorf("Check(%q)[%d] = %+v, want %s %s [%d,%d) at level block with a hint", c.candidate, i, g, w.Code, w.Side, w.Start, w.End)
			}
		}
	}
}

func TestCheckWithoutLocks(t *testing.T) {
	if got := Check(protocol.Request{Source: "a b c"}, "anything at all here"); len(got) != 0 {
		t.Errorf("Check with no locks = %v, want none", got)
	}
}
