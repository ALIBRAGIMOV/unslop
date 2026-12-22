package check

import (
	"maps"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/ALIBRAGIMOV/unslop/internal/protocol"
	"github.com/ALIBRAGIMOV/unslop/internal/text"
)

// minOverlap is the share of content words two sentences must have in
// common (Jaccard) before their cues are compared.
const minOverlap = 0.5

// minShare is how close a source sentence must come to the best match of its
// candidate sentence for the two to be compared.
const minShare = 0.7

// cue is one meaning cue. diff compares the source sentence s with the
// candidate sentence c and returns the cue words c gained and lost. A gained
// word counts only against every source sentence merged into c, so a cue that
// came along from a merged sentence is not new; merged always holds s.
type cue struct {
	code   string
	hint   string
	diff   func(s, c *sentence, merged []*sentence) (gained, lost []string)
	locate func(s, c *sentence) text.Span
}

func cues() []cue {
	whole := func(_, c *sentence) text.Span { return c.span }
	return []cue{
		{"polarity_changed", "A negation was added or removed, so this may now say the opposite of its source.", polarity, whole},
		{"condition_changed", "The condition on this sentence changed or moved.", condition, whole},
		{"qualifier_changed", "A qualifier or the certainty changed. Keep the source's strength.", certainty, whole},
		{"qualifier_changed", "The claim is stronger than in the source. Keep the source's strength.",
			func(_, c *sentence, merged []*sentence) ([]string, []string) {
				return missing(c.strong, merged[0].strongAll), nil
			}, whole},
		{"scope_changed", "The environment or extent changed.", scope, whole},
		{"recipient_changed", "The person or team this is addressed to changed.", addressee,
			func(s, c *sentence) text.Span {
				for _, r := range c.recips {
					if !slices.Contains(names(s.recips), r.Text) {
						return r.Span
					}
				}
				return c.span
			}},
	}
}

// polarity reports a sentence with more negations than all its merged source
// sentences together, or with fewer than the source sentence it answers to,
// when what was negated is on both sides. "Instead of" and "rather than" also
// deny what follows them, so one that came or went makes up for a "not".
func polarity(s, c *sentence, merged []*sentence) (gained, lost []string) {
	had, now := s.denials(), c.denials()
	contrasts := len(c.negs) - len(now)
	var before []mark
	for _, m := range merged {
		for _, n := range m.negs {
			// "We should have asked" denies that anyone did, and answers "without
			// asking", but not "we should not have asked".
			if !slices.Contains(c.modals, n.word) {
				before = append(before, n)
			}
		}
	}
	denied := sum(merged, func(m *sentence) int { return len(m.denials()) })
	switch {
	case len(now) > denied+max(0, len(before)-denied-contrasts):
		for _, n := range unpaired(now, before) {
			if slices.ContainsFunc(merged, func(m *sentence) bool { return m.covers(n) && !m.creditsOther(n) }) {
				gained = append(gained, n.word)
			}
		}
	case len(had) > len(now)+max(0, contrasts-(len(s.negs)-len(had))):
		for _, n := range unpaired(had, c.negs) {
			if (c.covers(n) || c.elided) && !excused(c, n) && !c.denies(n) {
				lost = append(lost, n.word)
			}
		}
	}
	return gained, lost
}

// unpaired returns the negations in ns that deny something no negation in
// others does. Each of others answers for one at most.
func unpaired(ns, others []mark) []mark {
	used := make([]bool, len(others))
	return slices.DeleteFunc(slices.Clone(ns), func(n mark) bool {
		for i, o := range others {
			if !used[i] && n.about(o) {
				used[i] = true
				return true
			}
		}
		return false
	})
}

// excused reports a denial that c answers without reversing it: "not tested"
// becoming the next step "Test it" or "Get it tested", or "I did not lead it, Nadia did"
// becoming "Nadia led it".
func excused(c *sentence, n mark) bool {
	return n.done && (n.in(c.todo) && !n.in(c.stated) || slices.Contains(c.todo, "get")) || c.creditsOther(n)
}

// creditsOther reports that s says someone else did what the writer denies
// doing: "the team built it" bears out "I didn't build it".
func (s *sentence) creditsOther(n mark) bool { return n.self && n.in(s.byOther) }

// condition reports a condition the sentence gained or lost, and "after"
// becoming "before" or the reverse. Adding or dropping either of those two is
// usually a rewrite of "then", so only a swap counts. "Any outage over 30
// minutes" keeps the condition of "when an outage is over 30 minutes".
func condition(s, c *sentence, merged []*sentence) (gained, lost []string) {
	for _, m := range fresh(c.conds, merged, func(m *sentence) []mark { return m.conds }) {
		if m.word == "until" && c.framed || slices.ContainsFunc(*c.posed, m.about) {
			continue // "Until it is back, take the stairs" says when, and the reader asked "if it rains"
		}
		if m.word != "if" || len(m.focus) == 0 || !restates(s, m) {
			gained = append(gained, m.word)
		}
	}
	for _, m := range s.conds {
		if m.vague && !c.covers(m) {
			continue // what held "until then" is gone too
		}
		if !slices.Contains(words(c.conds), m.word) && !answersQuestion(c, m) && !m.about(mark{focus: c.general}) {
			lost = append(lost, m.word)
		}
	}
	if len(s.order) == 1 && len(c.order) == 1 && s.order[0] != c.order[0] && !c.has("wait") { // "wait 5 s before you retry"
		gained, lost = append(gained, c.order[0]), append(lost, s.order[0])
	}
	return gained, lost
}

// restates reports that s already holds all a new condition is about: "only
// with energy" against "only if you have energy".
func restates(s *sentence, m mark) bool {
	return !slices.ContainsFunc(m.focus, func(w string) bool { return !s.has(w) })
}

// answersQuestion reports that the condition moved into the question in front
// of c: "If time is short, skip part 1" and "Short of time? Skip part 1."
func answersQuestion(c *sentence, m mark) bool {
	return len(c.asked) > 0 && slices.ContainsFunc(m.focus, func(w string) bool {
		return slices.ContainsFunc(c.asked, func(q string) bool { return sameWord(q, w) })
	})
}

// certainty reports a qualifier gained or lost, and a claim whose every hedge
// is gone. A qualifier that another candidate sentence puts on the same word
// only moved.
func certainty(s, c *sentence, merged []*sentence) (gained, lost []string) {
	for _, m := range fresh(c.quals, merged, func(m *sentence) []mark { return m.quals }) {
		if slices.ContainsFunc(merged, func(s *sentence) bool { return s.covers(m) }) {
			gained = append(gained, m.word)
		}
	}
	for _, m := range s.quals {
		if m.word == "mostly" && slices.Contains(words(c.scope), "most") {
			continue // "mostly soil" and "most of it soil"
		}
		if !slices.Contains(words(c.quals), m.word) && c.covers(m) && !slices.ContainsFunc(*c.allQuals, func(q mark) bool { return q.word == m.word && q.about(m) }) {
			lost = append(lost, m.word)
		}
	}
	if len(c.hedges) > 0 || c.soft {
		return gained, lost
	}
	for _, m := range s.hedges {
		if c.covers(m) && (!inSet(" should would ", m.word) || !m.in(c.todo)) {
			lost = append(lost, m.word)
		}
	}
	return gained, lost
}

// scope reports a scope word the candidate sentence uses more often than all
// its merged source sentences together: most becoming a second few. A word
// the whole source has as often only moved in from another sentence. It also
// reports a word the sentence lost, unless it only moved to a neighbouring
// sentence when the writer split one. One environment replacing another
// counts wherever else the source names it: staging becoming production. So
// does one quantifier replacing another, whatever noun follows it.
func scope(s, c *sentence, merged []*sentence) (gained, lost []string) {
	cw, sw := words(c.scope), words(s.scope)
	gone := func(set string) bool {
		return slices.ContainsFunc(sw, func(w string) bool { return inSet(set, w) && !slices.Contains(cw, w) })
	}
	swapped, recounted := gone(envWords), gone(quantifierWords)
	for _, m := range c.scope {
		w := m.word
		if m.word == "all" && restates(s, mark{focus: m.focus}) && slices.ContainsFunc(m.focus, func(w string) bool { return slices.Contains(s.definite, w) }) {
			continue // "the verdicts are real" already means all of them
		}
		if count(cw, w) <= sum(merged, func(m *sentence) int { return count(words(m.scope), w) }) ||
			!slices.ContainsFunc(merged, func(s *sentence) bool { return s.covers(m) }) && (!recounted || !inSet(quantifierWords, w)) {
			continue
		}
		had := count(merged[0].whole, w)
		if inSet(envWords, w) && (swapped || had == 0) || !inSet(envWords, w) && count(c.whole, w) > had {
			gained = append(gained, w)
		}
	}
	for _, m := range s.scope {
		w := m.word
		if count(cw, w) < count(sw, w) && c.covers(m) && (len(s.numbers) == 0 || len(c.numbers) == 0 || !inSet(quantifierWords, w)) &&
			(count(c.whole, w) < count(s.whole, w) || len(gained) > 0) {
			lost = append(lost, w)
		}
	}
	return withNoun(c.scope, gained, lost), withNoun(s.scope, lost, gained)
}

// withNoun drops from changed a quantifier that stands alone, as in "each
// one" or "all is well", unless another word took its place: "some passed"
// becoming "all passed".
func withNoun(marks []mark, changed, other []string) []string {
	if len(other) > 0 {
		return changed
	}
	return slices.DeleteFunc(changed, func(w string) bool {
		return inSet(quantifierWords, w) && !slices.ContainsFunc(marks, func(m mark) bool { return m.word == w && len(m.focus) > 0 })
	})
}

// addressee compares whom something is sent or said to. A greeting is judged
// by newRecipients alone, because notes often hold the message being
// answered, and its greeting names the writer.
func addressee(s, c *sentence, merged []*sentence) (gained, lost []string) {
	for _, n := range names(c.recips) {
		if !slices.ContainsFunc(merged, func(m *sentence) bool { return slices.Contains(names(m.recips), n) }) {
			gained = append(gained, n)
		}
	}
	return gained, missing(names(s.recips), names(c.recips))
}

func sum(ss []*sentence, f func(*sentence) int) int {
	n := 0
	for _, s := range ss {
		n += f(s)
	}
	return n
}

// fresh returns the marks in have whose word no merged sentence has.
func fresh(have []mark, merged []*sentence, marks func(*sentence) []mark) []mark {
	var out []mark
	for _, h := range have {
		if !slices.ContainsFunc(merged, func(m *sentence) bool { return slices.Contains(words(marks(m)), h.word) }) {
			out = append(out, h)
		}
	}
	return out
}

// missing returns the words of want that got lacks.
func missing(want, got []string) []string {
	var out []string
	for _, w := range want {
		if !slices.Contains(got, w) {
			out = append(out, w)
		}
	}
	return out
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
	overlap := make([]float64, len(src))
	closest := make([]float64, len(cand)) // each candidate sentence's best overlap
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
		best[si], overlap[si] = bestMatches(s, cand, shared, touched)
		for _, i := range touched {
			shared[i] = 0
		}
		for _, ci := range best[si] {
			merged[ci] = append(merged[ci], s)
			closest[ci] = max(closest[ci], overlap[si])
		}
	}
	var out []protocol.Finding
	for si := range src {
		s := &src[si]
		if len(best[si]) > 0 && overlap[si] < minShare*closest[best[si][0]] && !cand[best[si][0]].hasAll(slices.Collect(maps.Keys(s.content))) {
			continue // that candidate sentence renders another source sentence
		}
		if len(best[si]) == 0 || mode == protocol.ModeDraft && s.ask && !cand[best[si][0]].ask {
			continue // in a draft, a statement that answers a question in the notes owes nothing to its wording
		}
		for _, k := range cues() {
			gained, lost, ok := allDiffer(k, s, cand, merged, best[si])
			if !ok {
				continue
			}
			f := review(k.code, protocol.SideCandidate, k.locate(s, &cand[best[si][0]]), k.hint+changedWords(gained, lost))
			f.SourceStart, f.SourceEnd = s.span.Start, s.span.End
			out = append(out, *f)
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
//
// A condition is not needed for the match, or dropping it would hide itself:
// "Old logs can go after 30 days to save space" answers to "Old logs can go
// after 30 days if legal agrees".
func bestMatches(s *sentence, cand []sentence, shared, touched []int) ([]int, float64) {
	top := 0.0
	var best []int
	core := s.core()
	for _, i := range touched {
		o := float64(shared[i]) / float64(len(s.content)+len(cand[i].content)-shared[i])
		absorbed := shared[i] >= 2 && (shared[i] == len(s.content) || len(core) >= 2 && cand[i].hasAll(core))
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
	return best, top
}

// allDiffer returns what the cue finds against the first of the equally good
// matches, and whether every one of them disagrees with the source.
func allDiffer(k cue, s *sentence, cand []sentence, merged [][]*sentence, best []int) (gained, lost []string, ok bool) {
	for i, ci := range best {
		g, l := k.diff(s, &cand[ci], merged[ci])
		if len(g)+len(l) == 0 {
			return nil, nil, false
		}
		if i == 0 {
			gained, lost = g, l
		}
	}
	return gained, lost, true
}

// changedWords names the cue words behind a finding, so the host does not
// have to search two sentences for the difference.
func changedWords(gained, lost []string) string {
	var out string
	if g := unique(slices.Clone(gained)); len(g) > 0 {
		out += " Added: " + strings.Join(g, ", ") + "."
	}
	if l := unique(slices.Clone(lost)); len(l) > 0 {
		out += " Missing: " + strings.Join(l, ", ") + "."
	}
	return out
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
		for _, r := range slices.Concat(c.recips, c.hailed) {
			if !wordIn(source, r.Text) {
				out = append(out, *review("recipient_changed", protocol.SideCandidate, r.Span,
					"This name is not in the source. Check who the message is for."))
			}
		}
	}
	return out
}
