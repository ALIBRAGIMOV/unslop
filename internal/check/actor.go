package check

import (
	"slices"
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
// position, with the subject it is attributed to and what it was done to.
type claim struct {
	stem    string
	span    text.Span
	subject int
	plain   bool     // an everyday verb: "joined", "asked", not a claim of work
	offer   bool     // future or conditional: "I'll fix it", "I'd build"
	thing   string   // stem of the object's head noun: "tests" in "our service's tests"
	object  []string // stems of the content words after the verb
	pronoun bool     // the object is a pronoun: "I built it"
}

// claims reads who did what. A question claims nothing, and neither do words
// inside quotation marks, unless the whole text is one line to say.
func claims(prose string, ss []sentence) []claim {
	quoted := slices.DeleteFunc(text.Quotes(prose), func(sp text.Span) bool { return wholeText(prose, sp) })
	var out []claim
	for k := range ss {
		if ss[k].ask {
			continue
		}
		c := ss[k].clause
		inSentence := false
		for i, t := range c.toks {
			w := c.low[i]
			st := stem(w)
			// "co-led" shares the work: its own claim, more than "helped
			// with" and less than "led".
			owns := inSet(ownershipStems, st)
			if rest, joint := strings.CutPrefix(w, "co-"); joint && inSet(ownershipStems, stem(rest)) {
				st, owns = "co-"+stem(rest), true
			}
			cl := claim{stem: st, span: t.Span, plain: !owns}
			denied := false
			switch {
			case inSpans(quoted, t.Span) || inSet(" nothing none no ", c.word(i+1)):
				continue
			case !owns:
				if !didSomething(c, i, w) {
					continue
				}
			case verbPosition(c, i, inSentence):
				inSentence = true
			case inSentence && assisted(c, i):
				// "I helped lead the rollout" claims less than "I led it" and
				// more than "I helped with it", so the pair is its own claim.
				cl.stem = "help " + st
			case c.word(i-1) == "not" || inSet(doing, c.word(i-1)):
				denied = true
			default:
				continue
			}
			cl.subject, cl.offer, cl.object = subjectOf(c, i), offered(c, i), c.after(i, 4)
			if denied {
				if cl.subject != subjectI {
					continue
				}
				cl.subject = subjectOther // "I did not lead it" leaves it to someone else
			}
			cl.pronoun = inSet(" it them this that these those ", c.word(i+1))
			if h := c.head(i, 4); len(h) > 0 {
				cl.thing = h[len(h)-1]
			}
			out = append(out, cl)
		}
	}
	return out
}

// didSomething reports an everyday verb in a past form right after "I" or a
// name: "Omar joined 15 minutes late".
func didSomething(c clause, i int, w string) bool {
	if i == 0 || !inflected(w) || strings.HasSuffix(w, "s") || strings.HasSuffix(w, "ing") || !isContent(w) {
		return false
	}
	prev := c.toks[i-1].Text
	aside := i >= 2 && !c.joined(i-1) && !c.joined(i-2) // "the interviewer, Omar, joined late"
	return isI(c.word(i-1)) || capitalised(prev) && isContent(c.word(i-1)) && (c.joined(i-1) || aside)
}

// offered reports a verb that proposes work: "I'll build it", "I can write
// one", and "I'd build", but not "I'd built".
func offered(c clause, i int) bool {
	for j := i - 1; j >= 0 && j >= i-3; j-- {
		w := c.word(j)
		switch {
		case inSet(offers, w):
			return true
		case w == "i'd" || w == "we'd":
			_, past := lookup(irregular, c.word(i))
			return !past && !strings.HasSuffix(c.word(i), "ed")
		case isI(w):
			return false
		}
	}
	return false
}

// shares reports that two claims are about the same work.
func (c *claim) shares(d *claim) bool {
	if c.pronoun || d.pronoun || len(c.object) == 0 && len(d.object) == 0 {
		return true
	}
	return slices.ContainsFunc(c.object, func(w string) bool {
		return slices.ContainsFunc(d.object, func(x string) bool { return sameWord(w, x) })
	})
}

// assisted reports a verb that follows "helped" or "helped to".
func assisted(c clause, i int) bool {
	j := i - 1
	if j > 0 && c.word(j) == "to" {
		j--
	}
	return stem(c.word(j)) == "help"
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
func verbPosition(c clause, i int, earlierClaim bool) bool {
	j := i - 1
	for j >= 0 && inSet(claimAdverbs, c.word(j)) {
		j--
	}
	if j < 0 {
		return true
	}
	w := c.word(j)
	switch {
	case isI(w), inSet(otherPronouns, w), inSet(subjectNouns, w):
		return true
	case capitalised(c.toks[j].Text) && j == i-1:
		return true
	}
	// "I supported the rollout and built the checks": a verb after "and"
	// belongs to the subject named earlier in the sentence.
	return (w == "and" || w == "then") && (earlierClaim || subjectOf(c, j) != subjectNone)
}

// subjectOf finds who the verb at i belongs to. A noun or name counts only
// right before the verb, so "I deployed the Go service and wrote tests"
// still gives "wrote" to the writer.
func subjectOf(c clause, i int) int {
	for j := i - 1; j >= 0; j-- {
		w := c.word(j)
		switch {
		case isI(w):
			return subjectI
		case inSet(otherPronouns, w):
			return subjectOther
		case j == i-1 && (inSet(subjectNouns, w) || capitalised(c.toks[j].Text)):
			return subjectOther
		}
	}
	return subjectNone
}

// ledger files claims by their verb, those of the writer or of no one, as in
// notes, apart from those of others, and by the words of their object.
type ledger struct {
	mine, others map[string][]*claim
	about        map[string][]*claim
}

func fileClaims(cs []claim) ledger {
	l := ledger{mine: map[string][]*claim{}, others: map[string][]*claim{}, about: map[string][]*claim{}}
	for i := range cs {
		c := &cs[i]
		if c.subject == subjectOther {
			l.others[c.stem] = append(l.others[c.stem], c)
		} else {
			l.mine[c.stem] = append(l.mine[c.stem], c)
		}
		if !c.plain {
			for _, w := range c.object {
				l.about[wordKey(w)] = append(l.about[wordKey(w)], c)
			}
		}
	}
	return l
}

// compareClaims reports ownership the candidate gives the writer that the
// source does not, and ownership the source gives the writer that the
// candidate moves to someone else.
func compareClaims(src, cand []claim) []protocol.Finding {
	var out []protocol.Finding
	report := func(c *claim, hint string) {
		out = append(out, *review("actor_changed", protocol.SideCandidate, c.span, hint))
	}
	notes, text := fileClaims(src), fileClaims(cand)
	for i := range cand {
		if c := &cand[i]; c.subject == subjectI {
			if hint := overclaim(notes, c); hint != "" {
				report(c, hint)
			}
		}
	}
	for i := range src {
		s := &src[i]
		if s.subject != subjectI || s.plain && s.pronoun || len(text.mine[s.stem]) > 0 {
			continue
		}
		others := text.others[s.stem]
		if i := slices.IndexFunc(others, s.shares); i >= 0 {
			report(others[i], "The source says the writer did this. Do not hand their work to someone else.")
		}
	}
	return out
}

// overclaim says what is wrong with a claim of the writer's, or "".
func overclaim(notes ledger, c *claim) string {
	mine, others := notes.mine[c.stem], notes.others[c.stem]
	switch {
	case c.plain:
		if len(mine) == 0 && slices.ContainsFunc(others, c.shares) {
			return "The source says someone else did this. Restore who did it."
		}
	case len(mine) == 0 && len(others) > 0,
		len(others) > 0 && slices.ContainsFunc(others, c.shares) && !slices.ContainsFunc(mine, c.shares):
		return "The source gives this action to someone else. Restore who did it."
	case c.offer:
		return "" // an offer claims nothing yet
	case len(mine) == 0:
		return "The source has no matching action by the writer. Do not claim more than the notes support."
	case claimsOthersWork(notes, c):
		return "The source gives this work to someone else. Restore who did it."
	case inflates(mine, c):
		return "The source says the writer did this to a part of it, or to something else about it. Name what they did it to."
	}
	return ""
}

// claimsOthersWork reports a claim to a thing the source ties to others and
// never to the writer, whatever the verb: "I owned the billing rewrite" where
// Nadia led it and the writer owned one part.
func claimsOthersWork(notes ledger, c *claim) bool {
	theirs := false
	for _, s := range notes.about[wordKey(c.thing)] {
		if !slices.ContainsFunc(s.object, func(w string) bool { return sameWord(w, c.thing) }) {
			continue
		}
		if s.subject != subjectOther {
			return false
		}
		theirs = true
	}
	return theirs
}

// inflates reports a claim whose object the source only mentions beside what
// the writer really did: "I wrote the tests for our service" becoming "I
// wrote our service".
func inflates(mine []*claim, c *claim) bool {
	if c.thing == "" {
		return false
	}
	beside := false
	for _, s := range mine {
		if s.thing == "" || sameWord(s.thing, c.thing) {
			return false
		}
		beside = beside || slices.ContainsFunc(s.object, func(w string) bool { return sameWord(w, c.thing) })
	}
	return beside
}
