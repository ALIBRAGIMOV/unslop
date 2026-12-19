// Package check compares a candidate with its immutable source and returns
// located findings. Every comparison is pure and deterministic: the same
// request always yields the same findings in the same order.
package check

import (
	"github.com/ALIBRAGIMOV/unslop/internal/clean"
	"github.com/ALIBRAGIMOV/unslop/internal/lock"
	"github.com/ALIBRAGIMOV/unslop/internal/protocol"
	"github.com/ALIBRAGIMOV/unslop/internal/text"
)

// Check returns every finding for r, sorted. Clean mode replays the edits;
// the other modes compare locks, structure, times, amounts, sentence cues,
// ownership, quotations and invisible characters, and note stock phrases,
// new chains of labels and piles of caveats.
func Check(r protocol.Request) []protocol.Finding {
	if r.Mode == protocol.ModeClean {
		fs := clean.Check(r)
		protocol.Sort(fs)
		return fs
	}
	markdown := r.Format == protocol.FormatMarkdown
	src, cand := text.Parse(r.Source, markdown), text.Parse(r.Candidate, markdown)
	srcTimes, candTimes := findTimes(src.Prose), findTimes(cand.Prose)
	srcSents, candSents := sentences(src.Prose, labels(src)), sentences(cand.Prose, labels(cand))

	var fine []protocol.Finding
	fine = append(fine, lock.Check(r, r.Candidate)...)
	fine = append(fine, structure(r.Mode, r.Source, src, cand)...)
	fine = append(fine, compareTimes(r.Mode, srcTimes, candTimes)...)
	fine = append(fine, compareQuantities(r.Mode,
		findQuantities(maskTimes(src.Prose, srcTimes), r.Source), findQuantities(maskTimes(cand.Prose, candTimes), r.Candidate))...)
	fine = append(fine, compareClaims(claims(src.Prose), claims(cand.Prose))...)
	fine = append(fine, newRecipients(r.Source, candSents)...)
	fine = append(fine, hiddenChars(r.Source, r.Candidate)...)
	srcFold, candFold := text.Fold(r.Source), text.Fold(cand.Prose)
	fine = append(fine, stock(srcFold, candFold, cand.Prose)...)
	fine = append(fine, caveats(srcFold, candFold, cand.Prose)...)
	fine = append(fine, frames(r.Source, cand.Prose)...)
	fine = append(fine, added(r.Source, srcFold, srcSents, candSents, cand.Prose)...)
	fine = append(fine, placeholders(r.Source, cand.Prose)...)
	fine = append(fine, quotes(r.Source, r.Candidate, cand.Prose)...)

	fs := merge(fine, compareSentences(r.Mode, srcSents, candSents))
	protocol.Sort(fs)
	return fs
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
// in an edit, those it loses.
func compareTimes(mode protocol.Mode, src, cand []timeExpr) []protocol.Finding {
	left := map[string]int{}
	known := map[string]bool{}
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
