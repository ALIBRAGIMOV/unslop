package check

import (
	"math/big"
	"slices"
	"strings"

	"github.com/ALIBRAGIMOV/unslop/internal/protocol"
)

// compareQuantities pairs amounts in passes, from exact matches to single
// changes, so each difference is reported once with its reason.
func compareQuantities(mode protocol.Mode, src, cand []quantity, also otherNumbers) []protocol.Finding {
	usedS := make([]bool, len(src))
	usedC := make([]bool, len(cand))
	var out []protocol.Finding
	pair := func(match func(s, c quantity) bool, report func(s, c quantity) *protocol.Finding) {
		for ci, c := range cand {
			if usedC[ci] {
				continue
			}
			for si, s := range src {
				if !usedS[si] && match(s, c) {
					usedS[si], usedC[ci] = true, true
					if f := report(s, c); f != nil {
						out = append(out, *f)
					}
					break
				}
			}
		}
	}
	// Amounts in the same role pair first, so one amount that is the new
	// value of one change and the old value of the next keeps both partners.
	pair(func(s, c quantity) bool { return s.keys[0] == c.keys[0] && s.role == c.role }, flipped)
	pair(func(s, c quantity) bool { return s.keys[0] == c.keys[0] }, flipped)
	pair(func(s, c quantity) bool {
		return s.literal == c.literal && s.unit != c.unit && s.unit != "" && strings.EqualFold(s.unit, c.unit)
	}, func(_, c quantity) *protocol.Finding {
		return review("unit_case", protocol.SideCandidate, c.unitSpan, "The unit's case changed. Check bytes against bits, or milli against mega, in the source.")
	})
	pair(func(s, c quantity) bool { return s.keys[1] == c.keys[1] }, requalified)
	pair(func(s, c quantity) bool { return s.keys[2] == c.keys[2] && sameScope(s, c) }, flipped)
	pair(func(s, c quantity) bool { return s.keys[2] == c.keys[2] },
		func(s, c quantity) *protocol.Finding {
			return review("scope_changed", protocol.SideCandidate, c.span, "This amount now belongs to a different environment or metric."+
				changedWords(missing([]string{c.env, c.metric}, []string{s.env, s.metric, ""}), missing([]string{s.env, s.metric}, []string{c.env, c.metric, ""})))
		})
	pair(rounds, flipped)
	pair(func(s, c quantity) bool { return borrows(s, c, src) || borrows(c, s, cand) }, flipped)
	for ci, c := range cand {
		if usedC[ci] || repeats(src, c) || also.has(c) || named(src, c) || outlines(src, c) {
			continue
		}
		// An edit works nothing out, so a number that changed there is an error.
		if sum := derives(src, inKind(cand, c)); sum != "" && mode != protocol.ModeEdit {
			out = append(out, note("quantity_derived", c.span, "Not in the source, but "+sum+" gives it. Check that this is what the text means."))
		} else {
			out = append(out, *review("quantity_changed", protocol.SideCandidate, c.span, "This amount has no match in the source."))
		}
	}
	if mode == protocol.ModeEdit {
		for si, s := range src {
			if !usedS[si] && !repeats(cand, s) {
				out = append(out, *review("quantity_missing", protocol.SideSource, s.span, "This amount from the source is missing or changed."))
			}
		}
	}
	return out
}

// flipped reports a matched amount whose role in a change reversed: the
// old value became the new one.
func flipped(s, c quantity) *protocol.Finding {
	if s.role == "" || c.role == "" || s.role == c.role {
		return nil
	}
	return review("qualifier_changed", protocol.SideCandidate, c.span, "The direction of this change reversed (from one amount to another). Match the source.")
}

// borrows reports that bare is full's number without its unit, in a text
// that gives that kind of unit to an amount in the same or the next sentence,
// so a reader supplies it: "from 14 to 11 minutes", or "It took 14 minutes.
// Now it takes 11."
func borrows(bare, full quantity, side []quantity) bool {
	if !bare.open || full.unit == "" || bare.scope != full.scope || bare.bound() != full.bound() {
		return false
	}
	a, b := parseNumber(bare.literal), parseNumber(full.literal)
	return a != nil && b != nil && a.Cmp(b) == 0 &&
		slices.ContainsFunc(side, func(q quantity) bool {
			return q.unit != "" && q.dim == full.dim && max(q.sentence-bare.sentence, bare.sentence-q.sentence) <= 1
		})
}

// repeats reports an amount the other side also has, with the same value
// and environment: saying it twice, or once instead of twice, is not a
// change, even when the second mention drops an "about".
func repeats(other []quantity, q quantity) bool {
	for _, o := range other {
		if o.keys[1] == q.keys[1] {
			return true
		}
	}
	return false
}

// inKind gives a bare amount the kind of the amounts beside it, as a reader
// does: "from 65 to 90 euros, so you pay the other 25".
func inKind(cand []quantity, c quantity) quantity {
	if c.dim != "count" || !c.open || c.spelled {
		return c
	}
	for _, q := range cand {
		if q.sentence == c.sentence && strings.HasPrefix(q.dim, "currency:") {
			c.dim = q.dim
			break
		}
	}
	return c
}

// maxTerms bounds how many amounts of one kind derives tries in pairs. With
// more of them, some sum fits almost any number and proves nothing.
const maxTerms = 12

// derives returns the sum or difference of two source amounts that gives c,
// as "90 - 65", or "". A plain count is not tried: it is the kind of number a
// writer invents, and small counts fit by chance.
func derives(src []quantity, c quantity) string {
	if c.value == nil || c.dim == "count" || c.dim == "label" || c.dim == "times" {
		return ""
	}
	var terms []quantity
	for _, s := range src {
		if s.dim == c.dim && s.value != nil && !slices.ContainsFunc(terms, func(t quantity) bool { return t.value.Cmp(s.value) == 0 }) {
			terms = append(terms, s)
		}
	}
	if len(terms) > maxTerms {
		return ""
	}
	for i, a := range terms {
		for j, b := range terms {
			switch {
			case i == j:
			case new(big.Rat).Sub(a.value, b.value).Cmp(c.value) == 0:
				return a.literal + " - " + b.literal
			case i < j && new(big.Rat).Add(a.value, b.value).Cmp(c.value) == 0:
				return a.literal + " + " + b.literal
			}
		}
	}
	return ""
}

// requalified reports a matched amount whose qualifier changed. Adding
// "about" to an exact amount only weakens it, which is not a false claim.
func requalified(s, c quantity) *protocol.Finding {
	was, is := strings.Split(s.bound(), ","), strings.Split(c.bound(), ",")
	gained, lost := missing(is, append(was, "")), missing(was, append(is, ""))
	if len(lost) == 0 && len(gained) == 1 && gained[0] == "about" {
		return flipped(s, c)
	}
	return review("qualifier_changed", protocol.SideCandidate, c.span, "Same amount, different qualifier. Restore the source's wording."+changedWords(gained, lost))
}

// sameScope reports amounts that measure the same thing although their scope
// words differ: the candidate named the environment just before, left out
// "median" or "average", or repeated the metric that the source names once
// for several amounts of one kind.
func sameScope(s, c quantity) bool {
	if s.env != c.env && (c.env != "" || c.carried != s.env) {
		return false
	}
	return s.metric == c.metric || c.metric == "" && (inSet(centreWords, s.metric) || c.capped && s.metric == "maximum") ||
		s.metric == "" && slices.Contains(s.beside, c.metric)
}

// rounds reports an amount the candidate rounds and says so: "about 6 ms" for
// "5.8 ms". It must round correctly, and stay within a twentieth.
func rounds(s, c quantity) bool {
	if s.value == nil || c.value == nil || s.dim != c.dim || !sameScope(s, c) || !strings.Contains(c.quals, "about") {
		return false
	}
	num := parseNumber(c.literal)
	if num == nil || num.Sign() == 0 {
		return false
	}
	step := big.NewRat(1, 1)
	if _, frac, ok := strings.Cut(c.literal, "."); ok {
		step.SetFrac64(1, pow10(len(frac)))
	} else {
		digits := strings.ReplaceAll(c.literal, ",", "")
		step.SetInt64(pow10(len(digits) - len(strings.TrimRight(digits, "0"))))
	}
	step.Mul(step, new(big.Rat).Quo(c.value, num)) // in the base unit
	diff := new(big.Rat).Sub(s.value, c.value)
	diff.Abs(diff)
	return diff.Cmp(step.Quo(step, big.NewRat(2, 1))) <= 0 &&
		diff.Cmp(new(big.Rat).Quo(new(big.Rat).Abs(s.value), big.NewRat(20, 1))) <= 0
}

func pow10(n int) int64 {
	p := int64(1)
	for range min(n, 18) {
		p *= 10
	}
	return p
}

// named reports a bare number that the source uses as a name: "wait for
// 5.0.1" after "version 5.0.1". A plain number needs to stand alone too, so
// "step 1" does not vouch for "1 mismatch".
func named(src []quantity, c quantity) bool {
	return c.unit == "" && (c.open || c.dim == "label" || strings.Contains(c.literal, ".")) && slices.ContainsFunc(src, func(s quantity) bool {
		return s.unit == "" && s.literal == c.literal && (s.dim == "label" || c.dim == "label" && s.tag)
	})
}

// outlines reports a small spelled-out count of the writer's own points, as
// in "two things matter". It is structure and not a fact, unless the source
// counts the same thing: "three problems" becoming "two problems".
func outlines(src []quantity, c quantity) bool {
	return c.spelled && c.dim == "count" && inSet(outlineStems, c.noun) && c.value.Cmp(big.NewRat(10, 1)) <= 0 &&
		!slices.ContainsFunc(src, func(s quantity) bool { return s.noun == c.noun })
}

// otherNumbers are the numbers a source gives without stating them as
// amounts. An amount the candidate takes from one of them is not new.
type otherNumbers struct {
	stray map[string]bool // the 1.2 of "build-1.2", the second 8 of "8/8", the 4 of "4) Rerun it"
	inTag map[string]bool // any other number inside a name: the 3 of "WP3"
	spans []int64         // seconds between neighbouring clock times
	asked []quantity      // the amounts of the reader's message
	pair  bool            // it says "both", so "two" is not new
}

func (o otherNumbers) has(c quantity) bool {
	if repeats(o.asked, c) || o.pair && c.spelled && c.unit == "" && c.value.Cmp(big.NewRat(2, 1)) == 0 {
		return true
	}
	if c.unit == "" {
		return o.stray[c.literal] || (c.tag || c.dim == "label") && o.inTag[c.literal]
	}
	return c.dim == "time" && c.value != nil &&
		slices.ContainsFunc(o.spans, func(d int64) bool { return d > 0 && c.value.Cmp(big.NewRat(d, 1)) == 0 })
}

// readOtherNumbers finds the numbers in source that lie outside every amount
// and time, and the spans between its clock times.
func readOtherNumbers(source string, qs []quantity, ts []timeExpr, asked []quantity) otherNumbers {
	b := []byte(maskTimes(source, ts))
	for _, q := range qs {
		for i := q.span.Start; i < q.span.End; i++ {
			b[i] = ' '
		}
	}
	o := otherNumbers{stray: map[string]bool{}, inTag: map[string]bool{}, spans: spans(ts), asked: asked, pair: wordIn(strings.ToLower(source), "both")}
	for i := 0; i < len(b); i++ {
		j := i
		for j < len(b) && (isDigit(b[j]) || j > i && j+1 < len(b) && (b[j] == '.' || b[j] == ',') && isDigit(b[j+1])) {
			j++
		}
		if j > i {
			ratio := i > 0 && b[i-1] == '/' || j < len(b) && (b[j] == '/' || b[j] == ')')
			if n := string(b[i:j]); ratio || strings.Contains(n, ".") {
				o.stray[n] = true
			} else {
				o.inTag[n] = true
			}
			i = j
		}
	}
	return o
}
