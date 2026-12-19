package check

import (
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/ALIBRAGIMOV/unslop/internal/protocol"
	"github.com/ALIBRAGIMOV/unslop/internal/text"
)

// minOverlap is the share of content words two sentences must have in
// common (Jaccard) before their cues are compared.
const minOverlap = 0.5

// sentence holds the cues that can change meaning while every content word
// stays: negation, conditions, qualifiers, certainty, strength, scope and
// recipients.
type sentence struct {
	span      text.Span
	content   map[string]bool
	neg       int      // negation words
	conds     []string // condition words, sorted, unique
	order     []string // "after" or "before", which only count when swapped
	quals     []string // qualifier words, sorted, unique
	hedged    bool
	strong    []string // stems of words that raise a claim's strength
	scope     []string // environment, metric and quantifier words, sorted, with repeats
	recips    []text.Token
	names     []text.Token // capitalised content words inside a clause
	lower     int          // content words after the first that are not capitalised
	ask       bool         // the sentence is a question
	whole     []string     // every scope word in the whole text, with repeats
	strongAll []string     // every strong stem in the whole text
}

// sentences reads every sentence of prose. Words inside the skip spans,
// such as link labels, are never taken for recipients.
func sentences(prose string, skip []text.Span) []sentence {
	var out []sentence
	var all, strong []string
	for _, sp := range text.Sentences(prose) {
		s := readSentence(prose, sp, skip)
		all = append(all, s.scope...)
		strong = append(strong, s.strong...)
		out = append(out, s)
	}
	slices.Sort(all)
	for i := range out {
		out[i].whole, out[i].strongAll = all, strong
	}
	return out
}

func readSentence(prose string, sp text.Span, skip []text.Span) sentence {
	toks := text.Tokens(prose, sp)
	s := sentence{span: sp, content: map[string]bool{}, recips: recipients(prose, toks, skip)}
	s.ask = strings.HasSuffix(strings.TrimRight(prose[sp.Start:sp.End], "\"')]’”*_ "), "?")
	for i, t := range toks {
		w := normWord(t.Text)
		switch {
		case inSet(negators, w) && !answerParticle(prose, toks, i):
			s.neg++
		case (w == "after" || w == "before") && !beforeNumber(toks, i):
			s.order = append(s.order, w)
		case conditional(toks, i, w):
			s.conds = append(s.conds, w)
		case inSet(hedgeWords, w) && t.Text != "May":
			s.hedged = true
		case inSet(qualifierWords, w) && !beforeNumber(toks, i):
			s.quals = append(s.quals, w)
		case inSet(envWords, w) || inSet(quantifierWords, w) || metricAt(toks, i):
			s.scope = append(s.scope, w)
		case isContent(w):
			s.readContent(toks, i, w)
			switch {
			case i == 0 || isRecipient(s.recips, t):
			case properNoun(prose, toks, i):
				s.names = append(s.names, t)
			case !isName(t.Text):
				s.lower++
			}
		}
	}
	s.conds, s.order, s.quals = unique(s.conds), unique(s.order), unique(s.quals)
	slices.Sort(s.scope)
	return s
}

// readContent files a content word by its stem, which is computed once: an
// evidence verb hedges the sentence, a strong word raises its claim, and
// any other word is content for alignment.
func (s *sentence) readContent(toks []text.Token, i int, w string) {
	st := stem(w)
	switch {
	case evidential(toks, i, st):
		s.hedged = true
	case inSet(strongStems, st):
		s.strong = append(s.strong, st)
	case !isRecipient(s.recips, toks[i]) && !inSet(conditionWords, w) && !inSet(qualifierWords, w):
		s.content[st] = true
	}
}

// metricAt reports a metric word at token i. "Mean" after a subject or an
// auxiliary is the verb, as in "what I mean".
func metricAt(toks []text.Token, i int) bool {
	w := normWord(toks[i].Text)
	if !isMetric(w) {
		return false
	}
	return w != "mean" || i == 0 || !inSet(meanSubjects, normWord(toks[i-1].Text))
}

// conditional reports a word that sets a condition. "What if" opens a
// suggestion, and "after 2 s" belongs to its amount.
func conditional(toks []text.Token, i int, w string) bool {
	if !inSet(conditionWords, w) || w == "after" || w == "before" || beforeNumber(toks, i) {
		return false
	}
	return w != "if" || i == 0 || normWord(toks[i-1].Text) != "what"
}

// evidential reports a verb, given by its stem, that marks its claim as
// inferred, as in "the data suggests" or "it appears that". After a person the same verb is a
// proposal ("I suggest Tuesday"), and "the dialog appears" is literal.
func evidential(toks []text.Token, i int, st string) bool {
	if i == 0 || !inSet(evidenceStems, st) {
		return false
	}
	if st == "appear" {
		return normWord(toks[i-1].Text) == "it" || i+1 < len(toks) && inSet(" to that ", normWord(toks[i+1].Text))
	}
	for k := i - 1; k >= 0 && k >= i-2; k-- {
		if inSet(proposers, normWord(toks[k].Text)) {
			return false
		}
	}
	return true
}

func unique(words []string) []string {
	slices.Sort(words)
	return slices.Compact(words)
}

// answerParticle reports a leading "No," that answers a question rather
// than negating the clause: "No, the team built it."
func answerParticle(prose string, toks []text.Token, i int) bool {
	return i == 0 && strings.HasPrefix(prose[toks[0].Span.End:], ",")
}

func isContent(w string) bool {
	if inSet(stopWords, w) || inSet(timeWords, w) {
		return false
	}
	if _, ok := numberWord(w); ok {
		return false
	}
	if _, _, ok := unitOf(w); ok {
		return false
	}
	r, _ := utf8.DecodeRuneInString(w)
	return !unicode.IsDigit(r)
}

// beforeNumber reports a word that belongs to the amount after it, as in
// "about 40%" or "after 2 s"; compareQuantities checks those.
func beforeNumber(toks []text.Token, i int) bool {
	for k := i + 1; k < len(toks) && k <= i+2; k++ {
		w := normWord(toks[k].Text)
		r, _ := utf8.DecodeRuneInString(w)
		if _, ok := numberWord(w); ok || unicode.IsDigit(r) {
			return true
		}
	}
	return false
}

// recipients finds the names a message is addressed to: after "to" or "cc",
// and after a greeting such as "Hi" or "Dear". A capitalised word followed
// by an ordinary word, as in "to Go service", is a modifier, not a name.
func recipients(prose string, toks []text.Token, skip []text.Span) []text.Token {
	var out []text.Token
	for i := 0; i+1 < len(toks); i++ {
		if !inSet(recipientPreps, normWord(toks[i].Text)) {
			continue
		}
		j := i + 1
		for j < len(toks) && isName(toks[j].Text) && !bracketed(prose, toks[j].Span) && !inSpans(skip, toks[j].Span) &&
			(j == i+1 || strings.TrimSpace(prose[toks[j-1].Span.End:toks[j].Span.Start]) == "") {
			j++
		}
		if j == i+1 || (j < len(toks) && isContent(normWord(toks[j].Text)) && !isName(toks[j].Text)) {
			continue
		}
		sp := text.Span{Start: toks[i+1].Span.Start, End: toks[j-1].Span.End}
		out = append(out, text.Token{Text: prose[sp.Start:sp.End], Span: sp})
		i = j - 1
	}
	return out
}

// bracketed reports a word that opens a template slot such as [Name].
func bracketed(prose string, sp text.Span) bool {
	return sp.Start > 0 && strings.ContainsRune("[<{", rune(prose[sp.Start-1]))
}

func inSpans(spans []text.Span, sp text.Span) bool {
	for _, s := range spans {
		if s.Overlaps(sp) {
			return true
		}
	}
	return false
}

func isName(tok string) bool {
	r, _ := utf8.DecodeRuneInString(tok)
	return unicode.IsUpper(r) && tok != "I" && !inSet(timeWords, normWord(tok))
}

func isRecipient(recips []text.Token, t text.Token) bool {
	for _, r := range recips {
		if r.Span.Contains(t.Span) {
			return true
		}
	}
	return false
}

// cue is one meaning cue. added compares the candidate sentence with every
// source sentence merged into it, so a cue that came along from a merged
// sentence is not new; merged always holds at least the sentence being
// compared. removed compares one source sentence with it.
type cue struct {
	code    string
	hint    string
	added   func(c sentence, merged []*sentence) bool
	removed func(s, c sentence) bool
	locate  func(s, c sentence) text.Span
}

func cues() []cue {
	whole := func(_, c sentence) text.Span { return c.span }
	return []cue{
		{"polarity_changed", "A negation was added or removed (not, no, never, nor), so this sentence may now say the opposite of its source.",
			func(c sentence, merged []*sentence) bool {
				return c.neg > sum(merged, func(m *sentence) int { return m.neg })
			},
			func(s, c sentence) bool { return s.neg > c.neg }, whole},
		{"condition_changed", "The condition on this sentence changed or moved (if, unless, when, once, until, after, before).",
			func(c sentence, merged []*sentence) bool {
				return newWord(c.conds, merged, func(m *sentence) []string { return m.conds })
			},
			func(s, c sentence) bool { return missing(s.conds, c.conds) || swapped(s.order, c.order) }, whole},
		{"qualifier_changed", "A qualifier or the certainty changed (only, partly, planned, may). Keep the source's strength.",
			func(c sentence, merged []*sentence) bool {
				return newWord(c.quals, merged, func(m *sentence) []string { return m.quals })
			},
			func(s, c sentence) bool { return missing(s.quals, c.quals) || s.hedged && !c.hedged }, whole},
		{"qualifier_changed", "The claim is stronger than in the source (suggests became proves, said became warned, or an added \"significantly\"). Keep the source's strength.",
			func(c sentence, merged []*sentence) bool { return missing(c.strong, merged[0].strongAll) },
			func(_, _ sentence) bool { return false }, whole},
		{"scope_changed", "The environment or extent changed (staging, production, all, some, p95).",
			scopeAdded, scopeRemoved, whole},
		{"recipient_changed", "The person or team this is addressed to changed.",
			func(c sentence, merged []*sentence) bool {
				return newWord(names(c.recips), merged, func(m *sentence) []string { return names(m.recips) })
			},
			func(s, c sentence) bool { return missing(names(s.recips), names(c.recips)) },
			func(s, c sentence) text.Span {
				for _, r := range c.recips {
					if !slices.Contains(names(s.recips), r.Text) {
						return r.Span
					}
				}
				return c.span
			}},
	}
}

// scopeAdded reports a scope word the candidate sentence uses more often
// than all its merged source sentences together: staging becoming
// production, or most becoming a second few. A word the whole source has
// as often only moved in from another sentence.
func scopeAdded(c sentence, merged []*sentence) bool {
	for _, w := range c.scope {
		if count(c.scope, w) > sum(merged, func(m *sentence) int { return count(m.scope, w) }) &&
			count(c.whole, w) > count(merged[0].whole, w) {
			return true
		}
	}
	return false
}

// scopeRemoved reports a scope word the candidate sentence lost, unless it
// only moved to a neighbouring sentence when the writer split a sentence.
func scopeRemoved(s, c sentence) bool {
	for _, w := range s.scope {
		if count(c.scope, w) < count(s.scope, w) && count(c.whole, w) < count(s.whole, w) {
			return true
		}
	}
	return false
}

func sum(ss []*sentence, f func(*sentence) int) int {
	n := 0
	for _, s := range ss {
		n += f(s)
	}
	return n
}

// newWord reports a word in have that no merged sentence has.
func newWord(have []string, merged []*sentence, words func(*sentence) []string) bool {
	for _, w := range have {
		if !slices.ContainsFunc(merged, func(m *sentence) bool { return slices.Contains(words(m), w) }) {
			return true
		}
	}
	return false
}

// missing reports a word of want that got lacks.
func missing(want, got []string) bool {
	for _, w := range want {
		if !slices.Contains(got, w) {
			return true
		}
	}
	return false
}

// swapped reports "after" becoming "before" or the reverse. Adding or
// dropping either is usually a rewrite of "then", so only a swap counts.
func swapped(src, cand []string) bool {
	return len(src) > 0 && len(cand) > 0 && missing(src, cand)
}

func count(bag []string, w string) int {
	n := 0
	for _, x := range bag {
		if x == w {
			n++
		}
	}
	return n
}

func names(recips []text.Token) []string {
	out := make([]string, len(recips))
	for i, r := range recips {
		out[i] = r.Text
	}
	return out
}

// compareSentences aligns each source sentence with the candidate sentences
// that share the most content words (Jaccard), and reports a cue only when
// every equally good match disagrees with the source. An inverted index
// keeps this near linear: only sentences that share a word are scored.
func compareSentences(mode protocol.Mode, src, cand []sentence) []protocol.Finding {
	index := map[string][]int{}
	for i, c := range cand {
		for w := range c.content {
			index[w] = append(index[w], i)
		}
	}
	best := make([][]int, len(src))
	merged := make([][]*sentence, len(cand))
	shared := make([]int, len(cand))
	var touched []int // reused: each source sentence only reads it
	for si := range src {
		s := &src[si]
		touched = touched[:0]
		for w := range s.content {
			for _, i := range index[w] {
				if shared[i] == 0 {
					touched = append(touched, i)
				}
				shared[i]++
			}
		}
		slices.Sort(touched)
		best[si] = bestMatches(*s, cand, shared, touched)
		for _, i := range touched {
			shared[i] = 0
		}
		for _, ci := range best[si] {
			merged[ci] = append(merged[ci], s)
		}
	}
	var out []protocol.Finding
	for si, s := range src {
		if len(best[si]) == 0 || mode == protocol.ModeDraft && s.ask && !cand[best[si][0]].ask {
			continue // in a draft, a statement that answers a question in the notes owes nothing to its wording
		}
		for _, k := range cues() {
			if allDiffer(k, s, cand, merged, best[si]) {
				out = append(out, *review(k.code, protocol.SideCandidate, k.locate(s, cand[best[si][0]]), k.hint))
			}
		}
	}
	return out
}

// bestMatches returns the indexes of the candidate sentences with the
// highest overlap. A match needs minOverlap, or, for a shortened sentence
// whose every word comes from the source sentence, a third of it: "Deploy
// on Monday." still answers to "If QA approves, deploy on Monday." A source
// sentence of two words or more that went whole into a longer candidate
// sentence matches it too: "The cache has no size limit." is part of "Most
// memory is in the cache, and the cache has no size limit."
func bestMatches(s sentence, cand []sentence, shared, touched []int) []int {
	top := 0.0
	var best []int
	for _, i := range touched {
		o := float64(shared[i]) / float64(len(s.content)+len(cand[i].content)-shared[i])
		absorbed := shared[i] >= 2 && shared[i] == len(s.content)
		if o < minOverlap && (o < 1.0/3 || shared[i] < len(cand[i].content)) && !absorbed {
			continue
		}
		switch {
		case o > top:
			top, best = o, append(best[:0], i)
		case o == top:
			best = append(best, i)
		}
	}
	return best
}

func allDiffer(k cue, s sentence, cand []sentence, merged [][]*sentence, best []int) bool {
	for _, ci := range best {
		if !k.added(cand[ci], merged[ci]) && !k.removed(s, cand[ci]) {
			return false
		}
	}
	return true
}

// wordIn reports whether source holds w as a whole word, in the same case.
// Only letters and digits continue a word, so "_Sam_" holds Sam.
func wordIn(source, w string) bool {
	for at := 0; ; {
		i := strings.Index(source[at:], w)
		if i < 0 {
			return false
		}
		start, end := at+i, at+i+len(w)
		before, _ := utf8.DecodeLastRuneInString(source[:start])
		after, _ := utf8.DecodeRuneInString(source[end:])
		if (start == 0 || !alnum(before)) && (end == len(source) || !alnum(after)) {
			return true
		}
		at = start + 1
	}
}

// newRecipients reports names the candidate addresses that the source never
// mentions, in sentences that did not align.
func newRecipients(source string, cand []sentence) []protocol.Finding {
	var out []protocol.Finding
	for _, c := range cand {
		for _, r := range c.recips {
			if !wordIn(source, r.Text) {
				out = append(out, *review("recipient_changed", protocol.SideCandidate, r.Span,
					"This name is not in the source. Check who the message is for."))
			}
		}
	}
	return out
}
