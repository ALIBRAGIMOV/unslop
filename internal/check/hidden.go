package check

import (
	"unicode/utf8"

	"github.com/ALIBRAGIMOV/unslop/internal/protocol"
	"github.com/ALIBRAGIMOV/unslop/internal/text"
)

// hiddenChars reports invisible characters that the candidate introduces.
// A character counts as new unless the source has the same character
// between the same visible neighbours. Joiners inside emoji and breaks in
// scripts written without spaces are left alone.
func hiddenChars(source, candidate string) []protocol.Finding {
	seen := map[[3]rune]int{}
	for i, r := range source {
		if key, ok := hiddenKey(source, i, r); ok {
			seen[key]++
		}
	}
	var out []protocol.Finding
	for i, r := range candidate {
		key, ok := hiddenKey(candidate, i, r)
		if !ok {
			continue
		}
		if seen[key] > 0 {
			seen[key]--
			continue
		}
		f := review("hidden_char", protocol.SideCandidate, text.Span{Start: i, End: i + utf8.RuneLen(r)},
			"New invisible character "+text.Codepoint(r)+". Run unslop clean to see whether it can go.")
		f.Codepoint = text.Codepoint(r)
		out = append(out, *f)
	}
	return out
}

func hiddenKey(s string, i int, r rune) ([3]rune, bool) {
	if !text.Invisible(r) || text.Benign(s, i) {
		return [3]rune{}, false
	}
	prev, next := text.Neighbours(s, text.Span{Start: i, End: i + utf8.RuneLen(r)})
	return [3]rune{prev, r, next}, true
}
