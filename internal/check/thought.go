package check

import (
	"cmp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/ALIBRAGIMOV/unslop/internal/protocol"
	"github.com/ALIBRAGIMOV/unslop/internal/text"
)

// Line-of-thought notes mark passages a reader without the writer's context
// cannot follow: a chain of labels the source never draws, and a text that
// qualifies point after point. Like stock phrases they are notes, a prompt to
// reread the passage as the reader, never evidence of who wrote it. Each one
// fired on replies a reader found confusing and stayed quiet on replies the
// same reader praised; signals that failed that test are not checked.

// caveatMarkers take back part of a claim. They are written folded, in upper
// case, so no marker is prepared at run time.
const caveatMarkers = "ONE CAVEAT|A CAVEAT|THE CAVEAT|CAVEAT:|THAT SAID|TO BE FAIR|ADMITTEDLY|IN FAIRNESS|" +
	"NOT EVERY|STILL DEBATED|STILL ARGUED|REMAINS DEBATED|REMAINS CONTESTED|RESULTS ARE MIXED|" +
	"MIXED RESULTS|EVIDENCE IS MIXED|MIXED EVIDENCE|ON THE OTHER HAND|ALTHOUGH THE|THOUGH THE|WITH ONE EXCEPTION"

// caveatLimit is the number of new caveats at which a text reads as arguing
// with itself.
const caveatLimit = 3

// caveats notes the third caveat the candidate adds: by then the reader
// cannot tell how sure the writer is. A caveat the source has is not new.
// Matches start at a word, so "though the" does not count again inside
// "although the", and overlapping matches count once.
func caveats(src, cand text.Folded, candProse string) []protocol.Finding {
	var found []text.Span
	for m := range strings.SplitSeq(caveatMarkers, "|") {
		spans := cand.FindFolded(m)
		if len(spans) == 0 || len(src.FindFolded(m)) > 0 {
			continue
		}
		for _, sp := range spans {
			if r, _ := utf8.DecodeLastRuneInString(candProse[:sp.Start]); sp.Start == 0 || !text.IsWordRune(r) {
				found = append(found, sp)
			}
		}
	}
	if len(found) < caveatLimit {
		return nil
	}
	slices.SortFunc(found, func(a, b text.Span) int { return cmp.Compare(a.Start, b.Start) })
	found = slices.CompactFunc(found, func(a, b text.Span) bool { return a.Overlaps(b) })
	if len(found) < caveatLimit {
		return nil
	}
	return []protocol.Finding{note("caveat_pile", found[caveatLimit-1],
		"The third caveat in this text. Say once how sure you are, where it matters, instead of qualifying each point.")}
}

// frames notes a chain of three or more labels joined by arrows, such as
// "notice → automate → consolidate", that the source does not draw: a
// framework the reader must learn before reaching the point.
func frames(source, candProse string) []protocol.Finding {
	if !strings.Contains(candProse, "→") && !strings.Contains(candProse, "->") {
		return nil
	}
	var out []protocol.Finding
	var src string
	for i, sp := range arrowChains(candProse) {
		if i == 0 {
			src = normChain(source)
		}
		if strings.Contains(src, normChain(candProse[sp.Start:sp.End])) {
			continue
		}
		out = append(out, note("frame_added", sp,
			"A chain of labels the source does not have. Explain the steps in words, or drop the chain if the reader does not need it."))
	}
	return out
}

type arrow struct{ at, end int }

// arrowChains locates runs of at least three labels joined by arrows. A label
// between two arrows has one to four words and no sentence punctuation; the
// first and last labels are the words next to the outer arrows.
func arrowChains(s string) []text.Span {
	var arrows []arrow
	for i := 0; i < len(s); {
		switch {
		case strings.HasPrefix(s[i:], "→"):
			arrows = append(arrows, arrow{i, i + len("→")})
			i += len("→")
		case strings.HasPrefix(s[i:], "->"):
			arrows = append(arrows, arrow{i, i + 2})
			i += 2
		default:
			i++
		}
	}
	var out []text.Span
	for i := 0; i < len(arrows); {
		lo := 0
		if i > 0 {
			lo = arrows[i-1].end
		}
		first, ok := wordBefore(s, lo, arrows[i].at)
		if !ok {
			i++
			continue
		}
		j := i
		for j+1 < len(arrows) && label(s[arrows[j].end:arrows[j+1].at]) {
			j++
		}
		if last, ok := wordAfter(s, arrows[j].end); ok && j > i {
			out = append(out, text.Span{Start: first.Start, End: last.End})
		}
		i = j + 1
	}
	return out
}

const chainStops = ".,;:!?|()[]{}"

func isChainStop(r rune) bool { return unicode.IsSpace(r) || strings.ContainsRune(chainStops, r) }

const markup = "*_`\"'“”‘’"

func label(s string) bool {
	s = strings.Trim(s, " \t"+markup)
	n := len(strings.Fields(s))
	return n >= 1 && n <= 4 && len(s) <= 40 && !strings.ContainsAny(s, chainStops+"\n") &&
		strings.ContainsFunc(s, func(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) })
}

// wordBefore returns the word that ends just before at, not reaching below lo.
func wordBefore(s string, lo, at int) (text.Span, bool) {
	end := at
	for end > lo && (s[end-1] == ' ' || s[end-1] == '\t') {
		end--
	}
	start := end
	for start > lo {
		r, n := utf8.DecodeLastRuneInString(s[:start])
		if isChainStop(r) {
			break
		}
		start -= n
	}
	return trimLabel(s, start, end)
}

// wordAfter returns the word that starts just after at.
func wordAfter(s string, at int) (text.Span, bool) {
	start := at
	for start < len(s) && (s[start] == ' ' || s[start] == '\t') {
		start++
	}
	end := start
	for end < len(s) {
		r, n := utf8.DecodeRuneInString(s[end:])
		if isChainStop(r) {
			break
		}
		end += n
	}
	return trimLabel(s, start, end)
}

func trimLabel(s string, start, end int) (text.Span, bool) {
	w := s[start:end]
	start += len(w) - len(strings.TrimLeft(w, markup))
	end -= len(w) - len(strings.TrimRight(w, markup))
	if start >= end || !label(s[start:end]) {
		return text.Span{}, false
	}
	return text.Span{Start: start, End: end}, true
}

// normChain folds case, spells every arrow as "→" and drops markup and
// spaces, so the same chain matches however it is typed.
func normChain(s string) string {
	s = strings.ReplaceAll(strings.ToLower(s), "->", "→")
	return strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) || strings.ContainsRune(markup, r) {
			return -1
		}
		return r
	}, s)
}
