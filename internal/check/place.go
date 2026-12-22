package check

import (
	"slices"
	"strings"

	"github.com/ALIBRAGIMOV/unslop/internal/protocol"
	"github.com/ALIBRAGIMOV/unslop/internal/text"
)

// place is a date or an amount with the words it stands among. A value that
// the source has can still be wrong in the text: "the motor arrives on
// Friday", when Friday is the inspection and the motor arrives on Thursday.
type place struct {
	span     text.Span
	value    string   // equal for two mentions of the same date or amount
	kind     string   // only values of one kind can take each other's place
	number   string   // an amount as written, without its unit
	clause   []string // the content words around it in its clause
	before   []string // the content words of the sentence that its "it" points back to
	sentence *sentence
	reach    *sentence   // the words the value speaks for: its clause where the sentence holds two values, if that has any
	beside   []*sentence // the sentences around it that hold no value of this kind
}

// timePlaces and amountPlaces read the places of one text.
func (p page) timePlaces() []place {
	var out []place
	for _, t := range p.times {
		kind, _, _ := strings.Cut(t.norm, ":")
		if kind == "day" {
			continue // "next week" and "today" hold other days, and rival none
		}
		kind = strings.TrimSuffix(kind, "12") // "clock12" is a clock time without am or pm
		out = append(out, place{span: t.span, value: t.norm, kind: kind})
	}
	return placed(out, p.sentences)
}

func (p page) amountPlaces() []place {
	var out []place
	for _, q := range p.amounts {
		if q.value != nil && q.dim != "label" && q.dim != "count" {
			out = append(out, place{span: q.span, value: q.dim + q.value.RatString(), kind: q.dim, number: strings.ToLower(q.literal)})
		}
	}
	return placed(out, p.sentences)
}

// placed fills in the sentence and the clause of every place.
func placed(ps []place, ss []sentence) []place {
	if len(ps) > maxPlaces {
		return nil
	}
	slices.SortFunc(ps, func(a, b place) int { return a.span.Start - b.span.Start })
	k := 0
	for i := range ps {
		p := &ps[i]
		for k < len(ss) && ss[k].span.End <= p.span.Start {
			k++
		}
		if k == len(ss) {
			return ps[:i]
		}
		p.sentence = &ss[k]
		c := ss[k].clause
		if k > 0 && inSet(backWords, c.word(0)) {
			p.before = ss[k-1].stems
		}
		for _, j := range []int{k - 1, k + 1} {
			if j >= 0 && j < len(ss) && !slices.ContainsFunc(ps, func(q place) bool { return ss[j].span.Contains(q.span) }) {
				p.beside = append(p.beside, &ss[j])
			}
		}
		if at := slices.IndexFunc(c.toks, func(t text.Token) bool { return t.Span.End > p.span.Start }); at >= 0 {
			p.clause = c.around(at)
		}
	}
	for i := range ps {
		p := &ps[i]
		p.reach = p.sentence
		// In "Monday, Tuesday and Friday: no nuts" a comma closes the clause
		// before it says anything, so the whole sentence speaks for each day.
		if len(p.clause) > 0 && slices.ContainsFunc(ps, func(q place) bool { return q.sentence == p.sentence && q.value != p.value }) {
			p.reach = &sentence{stems: p.clause}
		}
	}
	return ps
}

// maxPlaces bounds the values of one text, which misplaced compares pairwise.
// A longer list is a table or a log, and has no clauses to compare.
const maxPlaces = 256

// misplaced reports a value the candidate gives to something the source gives
// another value: the source has the value, but never with any of the words it
// now stands among, and it has a rival of the same kind that belongs to them.
// asked are the places of the reader's message, whose values are their own.
func misplaced(code, hint string, notes []sentence, src, cand, asked []place) []protocol.Finding {
	uses := map[string]int{} // how often the source uses each word
	for i := range notes {
		for _, w := range notes[i].stems {
			uses[w]++
		}
	}
	var out []protocol.Finding
	for _, p := range cand {
		if slices.ContainsFunc(asked, func(q place) bool { return q.kind == p.kind && q.value == p.value }) {
			continue
		}
		if rival := rivalOf(p, notes, src, cand, uses); rival != nil {
			f := review(code, protocol.SideCandidate, p.span, hint)
			f.SourceStart, f.SourceEnd = rival.sentence.span.Start, rival.sentence.span.End
			out = append(out, *f)
		}
	}
	return out
}

// rivalOf returns the source place that should have stood where p stands, or
// nil when p may be right.
func rivalOf(p place, notes []sentence, src, cand []place, uses map[string]int) *place {
	words := p.clause
	if len(words) < 2 && len(p.sentence.stems) <= shortSentence {
		words = p.sentence.stems // "Snapshots went up, from $220 to $410."
	}
	homes, own, fits := p.homes(words, notes, src)
	if fits || len(homes) == 0 {
		return nil // compareTimes and compareQuantities report a value the source lacks
	}
	var rival *place
	top := overlap(words, own)
	for i := range src {
		s := &src[i]
		if s.kind != p.kind || s.value == p.value || holds(cand, s, p.sentence) {
			continue
		}
		reach, rare := s.sentence, func(w string) bool { return uses[w] == 1 && s.sentence.has(w) }
		if slices.Contains(homes, s.sentence) { // both values in one sentence: only the clause tells them apart
			reach, rare = s.reach, func(string) bool { return false }
		}
		if n := overlap(words, reach); n > top && (n >= 2 || slices.ContainsFunc(words, rare)) {
			rival, top = s, n
		}
	}
	// The source may use one of the words with both values, as in "snapshots
	// cost" and "storage costs": the rival must share all of them and more.
	if rival == nil || slices.ContainsFunc(words, func(w string) bool { return own.has(w) && !rival.sentence.has(w) }) {
		return nil
	}
	return rival
}

// homes returns the source sentences that have p's value, with the words it
// speaks for there. It fits when one of them plainly is about the same thing
// as p, whose own words are given.
func (p place) homes(words []string, notes []sentence, src []place) (in []*sentence, own *sentence, fits bool) {
	if p.number != "" && slices.ContainsFunc(notes, func(s sentence) bool {
		return slices.Contains(s.numbers, p.number) && overlap(words, &s) > 0
	}) {
		return nil, nil, true // "take off the 90" needs no currency to be about these euros
	}
	own = &sentence{}
	for i := range src {
		s := &src[i]
		if s.kind != p.kind || s.value != p.value {
			continue
		}
		same := slices.Equal(p.clause, s.clause) && (len(p.clause) > 0 || slices.Equal(p.sentence.stems, s.sentence.stems))
		if same || overlap(p.before, s.sentence) > 0 || slices.ContainsFunc(s.beside, func(b *sentence) bool { return overlap(words, b) > 0 }) {
			return nil, nil, true
		}
		in = append(in, s.sentence)
		if overlap(words, s.reach) > 0 {
			own.stems = append(own.stems, s.reach.stems...)
		}
	}
	return in, own, false
}

func overlap(words []string, s *sentence) int {
	n := 0
	for _, w := range words {
		if s.has(w) {
			n++
		}
	}
	return n
}

// holds reports that the sentence also gives the rival value, with or without
// its unit, so both are there and the words belong to either.
func holds(ps []place, rival *place, s *sentence) bool {
	return rival.number != "" && slices.Contains(s.numbers, rival.number) ||
		slices.ContainsFunc(ps, func(p place) bool { return p.sentence == s && p.value == rival.value })
}
