// Package lock enforces the caller's explicit constraints on delivered
// text: kept substrings, whole terms, exclusions and a word limit. Every
// mode enforces them, and a lock is never relaxed to let text pass.
package lock

import (
	"fmt"
	"strings"

	"github.com/ALIBRAGIMOV/unslop/internal/protocol"
	"github.com/ALIBRAGIMOV/unslop/internal/text"
)

// Check returns a blocking finding for every lock that candidate breaks.
// Request validation has already proved that each keep and term occurs in
// the source, so a source location always exists.
func Check(r protocol.Request, candidate string) []protocol.Finding {
	var out []protocol.Finding
	for i, k := range r.Keep {
		if !strings.Contains(candidate, k) {
			at := strings.Index(r.Source, k)
			out = append(out, block("keep_missing", protocol.SideSource, text.Span{Start: at, End: at + len(k)},
				fmt.Sprintf("keep[%d] is missing. Restore it exactly, with the same case.", i)))
		}
	}
	for i, t := range r.Terms {
		if len(text.FindTerm(candidate, t)) == 0 {
			out = append(out, block("term_missing", protocol.SideSource, text.FindTerm(r.Source, t)[0],
				fmt.Sprintf("terms[%d] is missing as a whole term. Restore the exact spelling.", i)))
		}
	}
	for i, x := range r.Exclude {
		for _, sp := range text.FindFold(candidate, x) {
			out = append(out, block("excluded", protocol.SideCandidate, sp,
				fmt.Sprintf("exclude[%d] forbids this text in the result.", i)))
		}
	}
	if starts := text.WordStarts(candidate); r.MaxWords > 0 && len(starts) > r.MaxWords {
		out = append(out, block("word_limit", protocol.SideCandidate, text.Span{Start: starts[r.MaxWords], End: len(candidate)},
			fmt.Sprintf("The result has %d words; the limit is %d. Words from here on are over it.", len(starts), r.MaxWords)))
	}
	return out
}

func block(code string, side protocol.Side, sp text.Span, hint string) protocol.Finding {
	return protocol.Finding{Code: code, Level: protocol.LevelBlock, Side: side, Start: sp.Start, End: sp.End, Hint: hint}
}
