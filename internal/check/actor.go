package check

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/ALIBRAGIMOV/unslop/internal/protocol"
	"github.com/ALIBRAGIMOV/unslop/internal/text"
)

// Who a claim is attributed to.
const (
	subjectNone  = iota // no subject, as in notes: "Built the service."
	subjectI            // the writer
	subjectOther        // we, the team, a named person
)

// claim is a verb of ownership (built, led, wrote, shipped) in verb
// position, with the subject it is attributed to.
type claim struct {
	stem    string
	span    text.Span
	subject int
}

func claims(prose string) []claim {
	var out []claim
	for _, sp := range text.Sentences(prose) {
		toks := text.Tokens(prose, sp)
		inSentence := false
		for i, t := range toks {
			w := normWord(t.Text)
			st := stem(w)
			// "co-led" shares the work: its own claim, more than "helped
			// with" and less than "led".
			if rest, joint := strings.CutPrefix(w, "co-"); joint && inSet(ownershipStems, stem(rest)) {
				st = "co-" + stem(rest)
			} else if !inSet(ownershipStems, st) {
				continue
			}
			switch {
			case verbPosition(toks, i, inSentence):
				inSentence = true
			case inSentence && assisted(toks, i):
				// "I helped lead the rollout" claims less than "I led it" and
				// more than "I helped with it", so the pair is its own claim.
				st = "help " + st
			default:
				continue
			}
			out = append(out, claim{stem: st, span: t.Span, subject: subjectOf(toks, i)})
		}
	}
	return out
}

// assisted reports a verb that follows "helped" or "helped to".
func assisted(toks []text.Token, i int) bool {
	j := i - 1
	if j > 0 && normWord(toks[j].Text) == "to" {
		j--
	}
	return j >= 0 && stem(normWord(toks[j].Text)) == "help"
}

func isI(w string) bool {
	return w == "i" || w == "i'm" || w == "i've" || w == "i'd" || w == "i'll"
}

func capitalised(tok string) bool {
	r, _ := utf8.DecodeRuneInString(tok)
	return unicode.IsUpper(r)
}

// verbPosition tells "I built it" and "Team built it" from "the build", by
// what stands before the word: a subject, an adverb or auxiliary after a
// subject, the start of the sentence, or "and" after an earlier claim or
// an explicit subject.
func verbPosition(toks []text.Token, i int, earlierClaim bool) bool {
	j := i - 1
	for j >= 0 && inSet(claimAdverbs, normWord(toks[j].Text)) {
		j--
	}
	if j < 0 {
		return true
	}
	w := normWord(toks[j].Text)
	switch {
	case isI(w), inSet(otherPronouns, w), inSet(subjectNouns, w):
		return true
	case capitalised(toks[j].Text) && j == i-1:
		return true
	}
	// "I supported the rollout and built the checks": a verb after "and"
	// belongs to the subject named earlier in the sentence.
	return (w == "and" || w == "then") && (earlierClaim || subjectOf(toks, j) != subjectNone)
}

// subjectOf finds who the verb at i belongs to. A noun or name counts only
// right before the verb, so "I deployed the Go service and wrote tests"
// still gives "wrote" to the writer.
func subjectOf(toks []text.Token, i int) int {
	for j := i - 1; j >= 0; j-- {
		w := normWord(toks[j].Text)
		switch {
		case isI(w):
			return subjectI
		case inSet(otherPronouns, w):
			return subjectOther
		case j == i-1 && (inSet(subjectNouns, w) || capitalised(toks[j].Text)):
			return subjectOther
		}
	}
	return subjectNone
}

// compareClaims reports ownership the candidate gives the writer that the
// source does not, and ownership the source gives the writer that the
// candidate moves to someone else.
func compareClaims(src, cand []claim) []protocol.Finding {
	var out []protocol.Finding
	for _, c := range cand {
		if c.subject != subjectI {
			continue
		}
		switch attributions(src, c.stem) {
		case attributedToWriter:
		case attributedToOthers:
			out = append(out, *review("actor_changed", protocol.SideCandidate, c.span,
				"The source gives this action to someone else. Restore who did it."))
		default:
			out = append(out, *review("actor_changed", protocol.SideCandidate, c.span,
				"The source has no matching action by the writer. Do not claim more than the notes support."))
		}
	}
	for _, s := range src {
		if s.subject != subjectI || attributions(cand, s.stem) != attributedToOthers {
			continue
		}
		for _, c := range cand {
			if c.stem == s.stem {
				out = append(out, *review("actor_changed", protocol.SideCandidate, c.span,
					"The source says the writer did this. Do not hand their work to someone else."))
				break
			}
		}
	}
	return out
}

const (
	attributedNowhere = iota
	attributedToWriter
	attributedToOthers
)

// attributions says whether claims with this stem belong to the writer (or
// to no one, as in notes), only to others, or do not occur.
func attributions(cs []claim, st string) int {
	found := attributedNowhere
	for _, c := range cs {
		if c.stem != st {
			continue
		}
		if c.subject != subjectOther {
			return attributedToWriter
		}
		found = attributedToOthers
	}
	return found
}
