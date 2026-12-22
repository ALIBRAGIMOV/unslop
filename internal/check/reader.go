package check

import (
	"slices"
	"strings"
	"unicode"

	"github.com/ALIBRAGIMOV/unslop/internal/protocol"
	"github.com/ALIBRAGIMOV/unslop/internal/text"
)

// The reader's own message, when the host sends it, shows two things the
// notes cannot: what was asked, and which names the reader already uses. Both
// checks are notes. They mark a passage for the writer to reread as someone
// who has seen only that message.

// readerNotes compares a candidate with the message it answers.
func readerNotes(ask, source string, askSents, candSents []sentence, cand text.Doc) []protocol.Finding {
	if ask == "" {
		return nil
	}
	return append(lateAnswer(askSents, candSents), unknownNames(ask, source, candSents, cand.Prose)...)
}

// lateAnswer notes a first sentence that does not answer the yes-or-no
// question the reader opened with: it has no answering word, and it does not
// speak about what was asked either.
func lateAnswer(askSents, cand []sentence) []protocol.Finding {
	q := yesNoQuestion(askSents)
	first := slices.IndexFunc(cand, func(s sentence) bool { return len(s.stems) > 0 && len(s.hailed) == 0 })
	if q == nil || first < 0 {
		return nil
	}
	c := &cand[first]
	for i := range first + 1 { // "Yes." is a sentence too, and has no content word
		if slices.ContainsFunc(cand[i].clause.low, func(w string) bool { return inSet(answerWords, w) }) {
			return nil
		}
	}
	if q.covered(c) {
		return nil
	}
	f := note("answer_late", c.span,
		"The reader asked a yes-or-no question, and the first sentence does not answer it. Answer it first: yes, no or not yet.")
	return []protocol.Finding{f}
}

// covered reports that c speaks about at least half of what q asks.
func (s *sentence) covered(c *sentence) bool {
	hits := 0
	for _, w := range s.stems {
		if c.has(w) {
			hits++
		}
	}
	return len(s.stems) > 0 && 2*hits >= len(s.stems)
}

// yesNoQuestion returns the first question of the message when it opens with
// a verb: "Is it fixed?", "So, can I merge?". Any other first question asks
// for something else.
func yesNoQuestion(sents []sentence) *sentence {
	for i := range sents {
		if !sents[i].ask {
			continue
		}
		low := sents[i].clause.low
		for k, w := range low[:min(4, len(low))] {
			if inSet(questionWords, w) {
				return nil
			} else if inSet(auxiliaries, w) && k+1 < len(low) {
				return &sents[i]
			}
		}
		return nil
	}
	return nil
}

// maxNamed bounds how many names one note lists.
const maxNamed = 6

// unknownNames notes the names the writer took from the notes and the reader
// never used: a ticket, a stage, a tool. It is one note, on the first of
// them, that lists the rest.
func unknownNames(ask, source string, cand []sentence, candProse string) []protocol.Finding {
	known := nameIndex{source: ask, fold: text.Fold(ask)}
	var names []string
	var at text.Span
	for i := range cand {
		for _, n := range insiderNames(&cand[i], candProse) {
			listed := slices.ContainsFunc(names, func(s string) bool { return strings.EqualFold(s, n.Text) })
			if listed || known.has(n.Text) || !wordIn(source, n.Text) || explained(candProse, n.Span) {
				continue
			}
			if len(names) == 0 {
				at = n.Span
			}
			names = append(names, n.Text)
		}
	}
	if len(names) == 0 {
		return nil
	}
	listed := strings.Join(names[:min(maxNamed, len(names))], ", ")
	return []protocol.Finding{note("name_unknown", at,
		"The reader never used these names: "+listed+". Say what each one is in plain words, or leave it out unless they will look it up.")}
}

// insiderNames returns the names in c that come from inside the work, told by
// their shape: an identifier such as "pod-7", or a label such as "Track A".
// People, places and products also start with a capital, so a plain
// capitalised word is not one.
func insiderNames(c *sentence, prose string) []text.Token {
	toks := c.clause.toks
	var out []text.Token
	for i, t := range toks {
		head, _, _ := strings.Cut(c.clause.low[i], "-")
		if inSet(commonNames, head) || inSet(knownShorthand, head) {
			continue
		}
		if identifier(t.Text) {
			out = append(out, t)
			continue
		}
		if i+1 < len(toks) && isName(t.Text) && isContent(head) && !inSet(letteredWords, head) && labelEnd(toks[i+1].Text) &&
			prose[t.Span.End:toks[i+1].Span.Start] == " " {
			sp := text.Span{Start: t.Span.Start, End: toks[i+1].Span.End}
			out = append(out, text.Token{Text: prose[sp.Start:sp.End], Span: sp})
		}
	}
	return out
}

// labelEnd reports the single capital that ends a label.
func labelEnd(w string) bool { return len(w) == 1 && w[0] >= 'A' && w[0] <= 'Z' && w != "I" }

// identifier reports a token no one writes in ordinary prose: snake_case,
// camelCase, letters mixed with digits, as in "pod-7", or capitals tied to
// something by a hyphen, as in "T-REX".
func identifier(w string) bool {
	letter, digit, lowerThenUpper := false, false, false
	capitals := 0
	var prev rune
	for _, r := range w {
		letter = letter || unicode.IsLetter(r)
		digit = digit || unicode.IsDigit(r)
		if unicode.IsUpper(r) {
			capitals++
		}
		lowerThenUpper = lowerThenUpper || unicode.IsLower(prev) && unicode.IsUpper(r)
		prev = r
	}
	return strings.Contains(w, "_") && letter || lowerThenUpper || capitals > 1 && strings.Contains(w, "-") || letter && digit && !unicode.IsDigit(rune(w[0]))
}

// explained reports a name followed at once by what it is, in brackets or
// after a comma: "Priya, who runs the database", "T-REX (the retry tool)".
func explained(prose string, sp text.Span) bool {
	after := strings.TrimLeft(prose[sp.End:], "*_`")
	return strings.HasPrefix(after, " (") || strings.HasPrefix(after, ", the ") || strings.HasPrefix(after, ", a ") ||
		strings.HasPrefix(after, ", our ") || strings.HasPrefix(after, ", who ") || strings.HasPrefix(after, ", which ")
}
