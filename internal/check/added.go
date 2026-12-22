package check

import (
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/ALIBRAGIMOV/unslop/internal/protocol"
	"github.com/ALIBRAGIMOV/unslop/internal/text"
)

// A fact with no number or date in it can still be invented: a name the
// source never gives, or a sentence that says mostly what the source does
// not. Both are reviews, because a faithful paraphrase can look the same:
// the host matches the passage to the source and keeps a harmless one.

// minAdded is the number of new content words at which a sentence counts as
// added, when they are also most of its content words. A shorter addition,
// such as "Check came back clear.", is a preamble, not an invented fact.
const minAdded = 5

// added reports candidate sentences whose content is mostly absent from the
// source sentences, and names that names does not hold.
func added(names nameIndex, src, cand []sentence, candProse string) []protocol.Finding {
	var out []protocol.Finding
	var known []string // every source content stem, sorted; built on first use
	for i := range cand {
		c := &cand[i]
		if len(c.content) >= minAdded && 2*c.linked < len(c.stems) {
			if known == nil {
				known = sourceStems(src)
			}
			if mostlyNew(known, c) {
				out = append(out, *review("content_added", protocol.SideCandidate, c.span,
					"Most of this sentence is not in the source. Keep it only if the source supports it; do not invent a fact, a reason or a story."))
				continue // the sentence is one review; its names are part of it
			}
		}
		out = append(out, names.added(c, candProse)...)
	}
	return out
}

// courtesyStems are stem() forms of words of thanks, apology and goodwill.
// A polite line is not a fact, so they never count as added content.
const courtesyStems = " thank sorry apology apologiz apologis appreciat grateful glad happy pleas pleasur welcom regard wish kind kindly patienc "

// mostlyNew reports a sentence with at least minAdded content words the
// source lacks, when they are three fifths of its content words or more.
func mostlyNew(known []string, c *sentence) bool {
	fresh, counted := 0, 0
	for w := range c.content {
		if !english(w) || inSet(courtesyStems, w) {
			continue
		}
		counted++
		if !knownStem(known, w) {
			fresh++
		}
	}
	return fresh >= minAdded && fresh*5 >= counted*3
}

func sourceStems(src []sentence) []string {
	known := []string{} // non-nil, so an empty source is built once
	for i := range src {
		for w := range src[i].content {
			known = append(known, w)
		}
	}
	slices.Sort(known)
	return slices.Compact(known)
}

// knownStem reports whether the source has w, a word that shares its start
// ("agree" and "agreement", "Somali" and "Somalia"), or the first part of a
// hyphenated w.
func knownStem(known []string, w string) bool {
	if _, ok := slices.BinarySearch(known, w); ok {
		return true
	}
	if head, _, compound := strings.Cut(w, "-"); compound {
		return knownStem(known, head) // "build-7520" is a build
	}
	if len(w) < 5 {
		return false
	}
	p := w[:sharedStart(len(w))]
	i, _ := slices.BinarySearch(known, p)
	return i < len(known) && strings.HasPrefix(known[i], p)
}

// sharedStart is how many leading bytes two forms of one word must share:
// all but the last three, and at least four.
func sharedStart(n int) int { return max(4, n-3) }

// english reports a word in unaccented Latin letters, the only words the
// stemmer reduces; inflected forms in other languages would all look new.
func english(w string) bool {
	for i := range len(w) {
		if c := w[i]; c >= utf8.RuneSelf {
			return false
		}
	}
	return true
}

// nameIndex answers whether the source has a name, remembering each answer.
type nameIndex struct {
	source string
	fold   text.Folded
	seen   map[string]bool
}

// added reports the names in c that the source never mentions. A line in
// title case, such as a heading, holds no names.
func (x *nameIndex) added(c *sentence, candProse string) []protocol.Finding {
	if n, ok := opener(c); ok && !x.has(n.Text) {
		return []protocol.Finding{*review("name_added", protocol.SideCandidate, n.Span,
			"This name is not in the source. Keep it only if the source supports it.")}
	}
	if len(c.names) == 0 || (len(c.names) > 1 && c.lower == 0 && !strings.ContainsAny(candProse[c.span.End-1:c.span.End], ".!?")) {
		return nil
	}
	var out []protocol.Finding
	for _, n := range c.names {
		if head, _, _ := strings.Cut(normWord(n.Text), "-"); inSet(commonNames, head) || x.has(n.Text) {
			continue
		}
		if k := len(out) - 1; k >= 0 && strings.TrimSpace(candProse[out[k].End:n.Span.Start]) == "" {
			out[k].End = n.Span.End // "Acme Analytics" is one name
			continue
		}
		out = append(out, *review("name_added", protocol.SideCandidate, n.Span,
			"This name is not in the source. Keep it only if the source supports it."))
	}
	return out
}

// opener returns the first word of c when it is a person's name, which only
// the verb after it can show: "Marcus joined late", but "Snapshots rose".
func opener(c *sentence) (text.Token, bool) {
	words := c.clause
	if !inSet(personalVerbs, words.word(1)) || inSet(peopleWords, words.word(0)) || !isContent(words.word(0)) {
		return text.Token{}, false
	}
	first := words.toks[0]
	return first, isName(first.Text) && english(first.Text)
}

// has looks a name up once. Past maxNames different names it answers yes:
// the text is not prose, and a review for each would help no one.
func (x *nameIndex) has(name string) bool {
	if in, ok := x.seen[name]; ok {
		return in
	}
	if len(x.seen) >= maxNames {
		return true
	}
	if x.seen == nil {
		x.seen = map[string]bool{}
	}
	in := nameInSource(x.source, x.fold, name)
	x.seen[name] = in
	return in
}

// nameInSource reports whether a word of the source starts like name, in
// any case. A short name must match a whole word, so "Go" is not found
// inside "Google". A name that starts with a whole source word is a form of
// it, as MacBook is of Mac; this also keeps the substring meaning of the
// keep lock, under which "Google" still holds a kept "Go".
func nameInSource(source string, srcFold text.Folded, name string) bool {
	if sourceWord(source, srcFold, name, true) {
		return true // the same word, whatever its hyphens or apostrophes
	}
	name = strings.TrimSuffix(strings.ReplaceAll(name, "’", "'"), "'s")
	if head, _, _ := strings.Cut(name, "-"); len(head) > 1 {
		name = head // "Boulder-based" names Boulder
	}
	if len(name) >= 5 && sourceWord(source, srcFold, name[:sharedStart(len(name))], false) {
		return true
	}
	for n := min(len(name), maxNameStart); n >= min(2, len(name)) && n > 0; n-- {
		if sourceWord(source, srcFold, name[:n], true) {
			return true
		}
	}
	return false
}

// maxNameStart bounds how long a source word a name is tested against, and
// maxNames how many different names one check looks up, so a text made of
// thousands of unknown names costs no more than a long ordinary one.
const (
	maxNameStart = 12
	maxNames     = 128
)

// sourceWord reports whether the source has w at the start of a word, or,
// when whole is set, as a whole word. Only letters and digits continue a
// word here, so "_Sam_" and "Sam's" both hold the word Sam.
func sourceWord(source string, srcFold text.Folded, w string, whole bool) bool {
	for _, sp := range srcFold.Find(w) {
		before, _ := utf8.DecodeLastRuneInString(source[:sp.Start])
		after, _ := utf8.DecodeRuneInString(source[sp.End:])
		if (sp.Start == 0 || !alnum(before)) && (!whole || sp.End == len(source) || !alnum(after)) {
			return true
		}
	}
	return false
}

func alnum(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.IsMark(r) }

// properNoun reports a capitalised word inside a clause: not the first word
// of a sentence, a quotation, a bracket or the part after a colon.
func properNoun(prose string, toks []text.Token, i int) bool {
	t := toks[i].Text
	if i == 0 || len(t) < 2 || !isName(t) || !english(t) || bracketed(prose, toks[i].Span) {
		return false
	}
	if _, _, unit := unitOf(t); unit {
		return false
	}
	return !strings.ContainsAny(prose[toks[i-1].Span.End:toks[i].Span.Start], ":\"“‘'(—–|")
}
