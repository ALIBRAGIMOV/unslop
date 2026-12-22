// Package check compares a candidate with its immutable source and returns
// located findings. Every comparison is pure and deterministic: the same
// request always yields the same findings in the same order.
package check

import (
	"fmt"
	"slices"
	"strings"

	"github.com/ALIBRAGIMOV/unslop/internal/clean"
	"github.com/ALIBRAGIMOV/unslop/internal/lock"
	"github.com/ALIBRAGIMOV/unslop/internal/protocol"
	"github.com/ALIBRAGIMOV/unslop/internal/text"
)

// Check returns every finding for r, sorted. Clean mode replays the edits. The
// other modes compare locks, structure, times, amounts, ownership, quotations,
// invisible characters and what each sentence denies, limits or leaves open.
// They review what the candidate adds, and note what is hard to follow for
// the reader whose message r.Ask holds.
func Check(r protocol.Request) []protocol.Finding {
	if r.Mode == protocol.ModeClean {
		fs := clean.Check(r)
		protocol.Sort(fs)
		return fs
	}
	markdown := r.Format == protocol.FormatMarkdown
	src, cand, ask := read(r.Source, markdown), read(r.Candidate, markdown), read(r.Ask, markdown)
	pose(cand.sentences, ask.sentences)
	// The reader's message is evidence too: a name, a date or an amount that
	// they used themselves is not invented.
	known := r.Source + "\n" + r.Ask
	if src.Prose != r.Source {
		known += "\n" + src.Prose // "*Ana* Lima" also names Ana Lima
	}
	knownFold, srcFold, candFold := text.Fold(known), text.Fold(r.Source), text.Fold(cand.Prose)

	fine := slices.Concat(
		lock.Check(r, r.Candidate),
		structure(r.Mode, r.Source, src.Doc, cand.Doc),
		compareTimes(r.Mode, src.times, cand.times, ask.times),
		misplaced("time_changed", "The source gives this date or time for something else.", src.sentences, src.timePlaces(), cand.timePlaces(), ask.timePlaces()),
		misplaced("quantity_changed", "The source gives this amount for something else.", src.sentences, src.amountPlaces(), cand.amountPlaces(), ask.amountPlaces()),
		compareQuantities(r.Mode, src.amounts, cand.amounts, readOtherNumbers(r.Source, src.amounts, src.times, ask.amounts)),
		compareClaims(claims(src.Prose, src.sentences), claims(cand.Prose, cand.sentences)),
		hiddenChars(r.Source, r.Candidate),
		newRecipients(known, cand.sentences),
		stock(srcFold, candFold, cand.Prose),
		caveats(srcFold, candFold, cand.Prose),
		frames(r.Source, cand.Prose),
		placeholders(known, cand.Prose),
		quotes(known, r.Candidate, cand.Prose),
		readerNotes(r.Ask, r.Source, ask.sentences, cand.sentences, cand.Doc),
	)
	if r.Source != r.Candidate { // an unchanged text adds nothing
		fine = append(fine, added(nameIndex{source: known, fold: knownFold}, slices.Concat(src.sentences, ask.sentences), cand.sentences, cand.Prose)...)
	}
	coarse := append(compareSentences(r.Mode, src.sentences, cand.sentences), compareDenials(src.sentences, cand.sentences)...)

	fs := once(merge(fine, coarse), r.Candidate)
	protocol.Sort(fs)
	return fs
}

// page is one text of a request, read once for all the rules.
type page struct {
	text.Doc
	times     []timeExpr
	amounts   []quantity
	sentences []sentence
}

func read(raw string, markdown bool) page {
	p := page{Doc: text.Parse(raw, markdown)}
	p.times = findTimes(p.Prose)
	p.amounts = findQuantities(maskTimes(p.Prose, p.times), raw)
	p.sentences = sentences(p.Prose, labels(p.Doc))
	return p
}

// pose tells a text which conditions the message it answers asked about.
func pose(cand, ask []sentence) {
	if len(cand) == 0 {
		return
	}
	for i := range ask {
		*cand[0].posed = append(*cand[0].posed, ask[i].conds...) // all its sentences share the list
	}
}

// labels are the visible text of links, which is never a recipient.
func labels(d text.Doc) []text.Span {
	var out []text.Span
	for _, l := range d.Links {
		if l.Label != l.Dest {
			out = append(out, l.Span)
		}
	}
	return out
}

// merge drops duplicates, and drops a sentence-wide finding when a finer
// finding with the same code already sits inside it.
func merge(fine, coarse []protocol.Finding) []protocol.Finding {
	type key struct {
		code       string
		side       protocol.Side
		start, end int
	}
	seen := map[key]bool{}
	var out []protocol.Finding
	add := func(f protocol.Finding) {
		k := key{f.Code, f.Side, f.Start, f.End}
		if !seen[k] {
			seen[k] = true
			out = append(out, f)
		}
	}
	for _, f := range fine {
		add(f)
	}
	for _, c := range coarse {
		if !containsFiner(fine, c) {
			add(c)
		}
	}
	return out
}

// repeatable are the findings about a word rather than a place: the same new
// name five times is one question for the host, not five.
const repeatable = " name_added time_changed quantity_changed quote_changed recipient_changed "

// once keeps the first of the findings that report the same words for the
// same reason, and says how often the words appear.
func once(fs []protocol.Finding, candidate string) []protocol.Finding {
	type key struct{ code, words string }
	first := map[key]int{}
	times := map[int]int{}
	var out []protocol.Finding
	for _, f := range fs {
		if f.Side != protocol.SideCandidate || !inSet(repeatable, f.Code) {
			out = append(out, f)
			continue
		}
		k := key{f.Code, strings.ToLower(candidate[f.Start:f.End])}
		at, seen := first[k]
		if !seen {
			first[k] = len(out)
			out = append(out, f)
			continue
		}
		times[at]++
		if f.Start < out[at].Start {
			out[at].Start, out[at].End = f.Start, f.End
		}
	}
	for at, n := range times {
		out[at].Hint += fmt.Sprintf(" It appears %d times.", n+1)
	}
	return out
}

func containsFiner(fine []protocol.Finding, c protocol.Finding) bool {
	outer := text.Span{Start: c.Start, End: c.End}
	for _, f := range fine {
		if f.Code == c.Code && f.Side == c.Side && outer.Contains(text.Span{Start: f.Start, End: f.End}) {
			return true
		}
	}
	return false
}

// compareTimes reports dates and times the candidate adds or changes, and
// in an edit, those it loses. A date from the reader's message is not new.
func compareTimes(mode protocol.Mode, src, cand, ask []timeExpr) []protocol.Finding {
	left := map[string]int{}
	known := map[string]bool{}
	for _, t := range ask {
		known[t.norm] = true
	}
	for _, t := range src {
		left[t.norm]++
		known[t.norm] = true
	}
	var out []protocol.Finding
	for _, t := range cand {
		if left[t.norm] > 0 {
			left[t.norm]--
			continue
		}
		if known[t.norm] {
			continue // the same date again, as in a subject line and the body
		}
		out = append(out, *review("time_changed", protocol.SideCandidate, t.span, "This date or time is not in the source."))
	}
	if mode != protocol.ModeEdit {
		return out
	}
	for _, t := range src {
		if left[t.norm] > 0 {
			left[t.norm]--
			out = append(out, *review("time_missing", protocol.SideSource, t.span, "This date or time from the source is missing or changed."))
		}
	}
	return out
}

func review(code string, side protocol.Side, sp text.Span, hint string) *protocol.Finding {
	return &protocol.Finding{Code: code, Level: protocol.LevelReview, Side: side, Start: sp.Start, End: sp.End, Hint: hint}
}
