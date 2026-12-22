package check

import (
	"slices"
	"strings"

	"github.com/ALIBRAGIMOV/unslop/internal/protocol"
)

// compareDenials looks for statements that turned around anywhere in the
// text. compareSentences sees a lost "not" only between two sentences that
// share most of their words, and a rewrite that merges or splits sentences
// hides it. Here a denied verb is matched wherever it stands: the candidate
// says "the fix is tested" and every source sentence about testing the fix
// denies it, or the reverse. Denied nouns stay with compareSentences, because
// "option B has no size limit" says nothing about option A.
func compareDenials(src, cand []sentence) []protocol.Finding {
	var out []protocol.Finding
	if !slices.ContainsFunc(src, hasDoubt) && !slices.ContainsFunc(cand, hasDoubt) {
		return nil
	}
	srcIndex, candIndex := indexWords(src), indexWords(cand)
	for i := range cand {
		c := &cand[i]
		for _, n := range c.denials() {
			if !n.verb {
				continue
			}
			if s := srcIndex.reversed(n, c); s != nil && !s.creditsOther(n) {
				out = append(out, turned(c, s, changedWords([]string{n.word}, nil)))
				break
			}
		}
	}
	for i := range src {
		s := &src[i]
		for _, n := range append(s.denials(), s.open...) {
			if !n.verb && !inSet(openWords, n.word) {
				continue
			}
			if c := candIndex.reversed(n, s); c != nil && !excused(c, n) && len(c.hedges) == 0 && !srcIndex.states(c, n) {
				out = append(out, turned(c, s, changedWords(nil, []string{n.word})))
				break
			}
		}
	}
	for i := range src {
		out = append(out, candIndex.loosened(&src[i], srcIndex)...)
	}
	return out
}

// loosened reports two more words whose loss changes a claim wherever its
// sentence went: an "only" that no candidate sentence about the same matter
// keeps, and a "may", "can" or "plan to" that became "will".
func (x *wordIndex) loosened(s *sentence, source *wordIndex) []protocol.Finding {
	var out []protocol.Finding
	for _, m := range s.quals {
		if m.word != "only" || len(m.clause) < 3 {
			continue
		}
		var found *sentence
		for _, c := range x.near(m.clause) {
			if c.ask || c.conditional() || !c.covers(m) || !mostly(m.clause, c) {
				continue
			}
			if c.limited || len(c.negs) > 0 {
				found = nil
				break
			}
			if found == nil {
				found = c
			}
		}
		if found != nil {
			out = append(out, claimed(found, s, "A qualifier or the certainty changed. Keep the source's strength. Missing: only."))
		}
	}
	for _, m := range slices.Concat(s.hedges, s.able) {
		if len(m.focus) == 0 || len(s.certain) > 0 {
			continue
		}
		// A verb that each text uses once ties the two sentences together.
		unique := x.count[m.focus[0]] == 1 && source.count[m.focus[0]] == 1 && !inSet(commonVerbs, m.focus[0])
		for _, c := range x.near(m.clause) {
			sameNumber := slices.ContainsFunc(s.numbers, func(n string) bool { return slices.Contains(c.numbers, n) })
			if m.in(c.certain) && (unique || sameNumber || x.sameMatter(mark{focus: m.focus, clause: m.clause, did: true}, c)) {
				out = append(out, claimed(c, s, "The source leaves this open and the text says it will happen. Keep the source's strength. Added: will. Missing: "+m.word+"."))
				break
			}
		}
	}
	return out
}

// mostly reports that c has at least three quarters of the words.
func mostly(words []string, c *sentence) bool {
	hits := 0
	for _, w := range words {
		if c.has(w) {
			hits++
		}
	}
	return 4*hits >= 3*len(words)
}

func claimed(c, s *sentence, hint string) protocol.Finding {
	f := review("qualifier_changed", protocol.SideCandidate, c.span, hint)
	f.SourceStart, f.SourceEnd = s.span.Start, s.span.End
	return *f
}

func turned(c, s *sentence, words string) protocol.Finding {
	f := review("polarity_changed", protocol.SideCandidate, c.span,
		"A negation was added or removed, so this may now say the opposite of its source."+words)
	f.SourceStart, f.SourceEnd = s.span.Start, s.span.End
	return *f
}

// reversed returns the sentence of others that states what n, a negation in
// own, denies. It returns nil when no sentence is about the same thing, or
// when any that is also denies it, doubts it or says it in the negative.
func (x *wordIndex) reversed(n mark, own *sentence) *sentence {
	if own.ask || own.conditional() {
		return nil
	}
	var found *sentence
	for _, o := range x.near(n.clause) {
		if !x.sameMatter(n, o) {
			continue
		}
		if o.ask || o.soft || o.denies(n) || len(o.negs) > 0 && !o.has(n.focus[0]) || slices.ContainsFunc(o.negative, func(w string) bool { return !sameWord(w, n.focus[0]) }) {
			return nil
		}
		if found == nil {
			found = o
		}
	}
	return found
}

// denies reports a negation in s about the matter of n: it denies the same
// word, or it stands among at least half of the same words, as "hard words
// are not the problem" does for "the problem is not hard words".
func (s *sentence) denies(n mark) bool {
	return slices.ContainsFunc(s.negs, func(m mark) bool {
		if m.about(n) || len(m.focus) == 0 {
			return true
		}
		shared := 0
		for _, w := range n.clause {
			if (mark{focus: []string{w}}).in(m.clause) {
				shared++
			}
		}
		return shared > 0 && 2*shared >= len(n.clause)
	})
}

// shortSentence is how many content words a sentence may have when one verb
// alone ties it to a denial.
const shortSentence = 6

// sameMatter reports that o is about what n denies: it has the denied verb
// and at least half of the words around it, or a second word when the text
// uses that verb once. A clause with little but the verb, as in "we did not
// test that", counts when the verb is as rare. With another verb, "notify"
// for "tell", most of the clause must be there.
func (x *wordIndex) sameMatter(n mark, o *sentence) bool {
	if len(n.focus) == 0 {
		return false
	}
	shared := 0
	for _, w := range n.clause {
		if o.has(w) {
			shared++
		}
	}
	if !o.has(n.focus[0]) {
		return shared >= 3 && 3*shared >= 2*len(n.clause)
	}
	rare := x.count[n.focus[0]] == 1 && !inSet(commonVerbs, n.focus[0])
	if len(n.clause) <= 2 && n.did && rare && len(o.stems) <= shortSentence {
		return true
	}
	return shared >= 2 && (2*shared >= len(n.clause) || rare)
}

// wordIndex finds the sentences of one text that use a word.
type wordIndex struct {
	in    map[string][]*sentence // by wordKey
	count map[string]int         // how many sentences use each stem
}

func indexWords(ss []sentence) *wordIndex {
	x := &wordIndex{in: map[string][]*sentence{}, count: map[string]int{}}
	for i := range ss {
		s := &ss[i]
		for _, w := range slices.Compact(slices.Sorted(slices.Values(s.stems))) {
			x.count[w]++
			k := wordKey(w)
			if at := x.in[k]; len(at) == 0 || at[len(at)-1] != s {
				x.in[k] = append(at, s)
			}
		}
	}
	return x
}

// maxNear bounds how many sentences one denial is compared with. A text that
// uses its words in more places than that repeats itself, and says nothing
// about which sentence answers which.
const maxNear = 64

// states reports that a sentence of this text already says what c says about
// n's verb, so c renders that one: "Two students asked for subtitles" is not
// the reverse of "I have not asked the students why".
func (x *wordIndex) states(c *sentence, n mark) bool {
	for _, s := range x.near(n.focus[:1]) {
		if s.has(n.focus[0]) && !s.denies(n) && mostly(c.stems, s) {
			return true
		}
	}
	return false
}

// near returns the sentences that use any of the words, in text order.
func (x *wordIndex) near(words []string) []*sentence {
	var out []*sentence
	for _, w := range words {
		at := x.in[wordKey(w)]
		if len(at) > maxNear {
			continue
		}
		for _, s := range at {
			if !slices.Contains(out, s) {
				out = append(out, s)
			}
		}
	}
	slices.SortFunc(out, func(a, b *sentence) int { return a.span.Start - b.span.Start })
	return out
}

// hasDoubt reports a sentence that denies, restricts or leaves something
// open, which is all compareDenials reads.
func hasDoubt(s sentence) bool {
	return len(s.negs)+len(s.open)+len(s.quals)+len(s.hedges)+len(s.able) > 0
}

// conditional reports a sentence with a condition or a proposal, which does
// not state its clauses as facts.
func (s *sentence) conditional() bool { return len(s.conds) > 0 }

// negativeWord reports a word that denies or withholds by itself: "untested",
// "failed", "lacks". A sentence with one does not state its other words as
// plain facts.
func negativeWord(w, st string) bool {
	if inSet(negativeStems, st) || w == "0" {
		return true
	}
	rest, ok := strings.CutPrefix(w, "un")
	return ok && len(rest) >= 4 && !slices.ContainsFunc([]string{"der", "til", "it", "iq", "ion", "iver", "iform", "less"},
		func(p string) bool { return strings.HasPrefix(rest, p) })
}
