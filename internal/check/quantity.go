package check

import (
	"math/big"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/ALIBRAGIMOV/unslop/internal/protocol"
	"github.com/ALIBRAGIMOV/unslop/internal/text"
)

// quantity is one amount bound to its context: the scope and metric words
// of its sentence and the qualifier words in front of it. Binding is what
// separates (staging, p95, 180 ms) from (production, p95, 180 ms).
type quantity struct {
	span     text.Span // the number with its currency sign and unit
	unitSpan text.Span
	unit     string
	literal  string    // the number as written
	value    *big.Rat  // exact value in the dimension's base unit; nil if ambiguous
	dim      string    // count, time, data, percent or currency:<sign>
	quals    string    // normalised qualifiers, sorted
	role     string    // "from" or "to" when that qualifier marks the old or new value of a change
	open     bool      // a bare number with no noun after it, which may borrow a neighbour's unit
	scope    string    // environment and metric words, sorted
	keys     [3]string // identity with scope and quals, without quals, without scope
}

var (
	thousands = regexp.MustCompile(`^\d{1,3}(?:,\d{3})+(?:\.\d+)?$`)
	decimal   = regexp.MustCompile(`^\d+(?:\.\d+)?$`)
	europe    = regexp.MustCompile(`^\d{1,3}\.\d{3}$`)
)

// identity is the comparable form of a quantity, with or without context.
func (q quantity) identity(scope, quals bool) string {
	id := q.dim + "|"
	if q.value != nil {
		id += q.value.RatString()
	} else {
		id += "literal:" + q.literal + q.unit
	}
	if scope {
		id += "|" + q.scope
	}
	if quals {
		id += "|" + q.bound()
	}
	return id
}

// bound is quals without the role word. "From 260 ms to 180 ms" and
// "180 ms, down from 260 ms" state the same two amounts, so a role only
// counts when it contradicts the source's.
func (q quantity) bound() string {
	if q.role == "" {
		return q.quals
	}
	parts := slices.DeleteFunc(strings.Split(q.quals, ","), func(p string) bool { return p == q.role })
	return strings.Join(parts, ",")
}

// keyed precomputes the identities compareQuantities matches on.
func (q quantity) keyed() quantity {
	q.keys = [3]string{q.identity(true, true), q.identity(true, false), q.identity(false, true)}
	return q
}

// findQuantities reads every amount in prose. Times must already be
// masked, so that "6 January" is not also the number 6.
func findQuantities(prose string) []quantity {
	var out []quantity
	for _, sent := range text.Sentences(prose) {
		toks := text.Tokens(prose, sent)
		for _, q := range append(digitQuantities(prose, sent), wordQuantities(toks)...) {
			q.quals, q.role = qualifiersBefore(prose, toks, q.span.Start)
			q.scope = bindScope(toks, q.span.Start)
			out = append(out, q.keyed())
		}
	}
	slices.SortFunc(out, func(a, b quantity) int { return a.span.Start - b.span.Start })
	return out
}

// bindScope ties an amount to the nearest environment word and the nearest
// metric word in its sentence, preferring the earlier word on a tie, so in
// "two timeouts in staging, but no production data" the count belongs to
// staging.
func bindScope(toks []text.Token, at int) string {
	pos := len(toks)
	for i, t := range toks {
		if t.Span.End > at {
			pos = i
			break
		}
	}
	nearest := func(match func(string) bool) string {
		best, dist := "", len(toks)+1
		for i, t := range toks {
			w := normWord(t.Text)
			if d := max(pos-i, i-pos); match(w) && (d < dist || d == dist && i < pos) {
				best, dist = w, d
			}
		}
		return best
	}
	env := nearest(func(w string) bool { return inSet(envWords, w) })
	metric := nearest(isMetric)
	if env == "" && metric == "" {
		return ""
	}
	return env + "," + metric
}

func digitQuantities(s string, sent text.Span) []quantity {
	var out []quantity
	for i := sent.Start; i < sent.End; i++ {
		if !isDigit(s[i]) || !numberBoundary(s, i) {
			continue
		}
		j := i
		for j < sent.End && (isDigit(s[j]) || (s[j] == '.' || s[j] == ',') && j+1 < sent.End && isDigit(s[j+1])) {
			j++
		}
		if q, ok := readQuantity(s, sent, i, j); ok {
			out = append(out, q)
		}
		i = j
	}
	return out
}

func isDigit(c byte) bool { return c >= '0' && c <= '9' }

// numberBoundary rejects digits that continue an identifier or path, as in
// p95, v2, x86_64, HTTP/2 or 10:30.
func numberBoundary(s string, i int) bool {
	if i == 0 {
		return true
	}
	r, n := utf8.DecodeLastRuneInString(s[:i])
	if r == '-' {
		// "SHA-256" and "build-42" are names; "10-20" is a range.
		before, _ := utf8.DecodeLastRuneInString(s[:i-n])
		return !unicode.IsLetter(before)
	}
	return !text.IsWordRune(r) && !strings.ContainsRune("./\\@#:", r)
}

func readQuantity(s string, sent text.Span, i, j int) (quantity, bool) {
	q := quantity{span: text.Span{Start: i, End: j}, literal: s[i:j], dim: "count"}
	num := parseNumber(q.literal)
	if sign, n := utf8.DecodeLastRuneInString(s[:i]); strings.ContainsRune("$€£¥", sign) {
		q.dim = "currency:" + string(sign)
		q.span.Start -= n
	}
	unit, us, ok := unitAfter(s, sent, j)
	if !ok {
		return quantity{}, false
	}
	factor := big.NewRat(1, 1)
	if unit != "" {
		if dim, f, known := unitOf(unit); known && q.dim == "count" {
			q.dim, factor = dim, f
			q.unit, q.unitSpan, q.span.End = unit, us, us.End
		}
	}
	if num != nil {
		q.value = new(big.Rat).Mul(num, factor)
	}
	q.open = q.dim == "count" && (unit == "" || inSet(" to and or vs versus ", strings.ToLower(unit)))
	return q, true
}

// unitAfter reads the word or sign right after a number. A word glued to
// the number that is not a unit, such as 4xx, 2FA or 3rd, means this is not
// an amount at all.
func unitAfter(s string, sent text.Span, j int) (string, text.Span, bool) {
	if j < sent.End && s[j] == '%' {
		return "%", text.Span{Start: j, End: j + 1}, true
	}
	k := j
	for k < sent.End {
		r, n := utf8.DecodeRuneInString(s[k:sent.End])
		if !unicode.IsLetter(r) {
			break
		}
		k += n
	}
	if k > j {
		u := s[j:k]
		_, _, known := unitOf(u)
		return u, text.Span{Start: j, End: k}, known
	}
	if j+1 < sent.End && s[j] == ' ' {
		if s[j+1] == '%' {
			return "%", text.Span{Start: j + 1, End: j + 2}, true
		}
		end := j + 1
		for end < sent.End {
			r, n := utf8.DecodeRuneInString(s[end:sent.End])
			if !unicode.IsLetter(r) {
				break
			}
			end += n
		}
		return s[j+1 : end], text.Span{Start: j + 1, End: end}, true
	}
	return "", text.Span{}, true
}

// parseNumber reads a number exactly, or returns nil when the separators
// are ambiguous: 1.000 is one in English and a thousand in German, and
// 1.27.5 is a version. Ambiguous numbers only match their own spelling.
func parseNumber(lit string) *big.Rat {
	switch {
	case thousands.MatchString(lit):
		lit = strings.ReplaceAll(lit, ",", "")
	case europe.MatchString(lit) || !decimal.MatchString(lit):
		return nil
	}
	r, ok := new(big.Rat).SetString(lit)
	if !ok {
		return nil
	}
	return r
}

// wordQuantities reads spelled-out numbers: "two timeouts", "a dozen".
func wordQuantities(toks []text.Token) []quantity {
	var out []quantity
	for i, t := range toks {
		w := normWord(t.Text)
		n, ok := numberWord(w)
		if !ok && w == "one" && i+1 < len(toks) {
			if dim, _, known := unitOf(toks[i+1].Text); known && dim == "time" {
				n, ok = 1, true
			}
		}
		if !ok {
			continue
		}
		q := quantity{span: t.Span, literal: w, dim: "count"}
		if w == "dozen" && i > 0 && normWord(toks[i-1].Text) == "a" {
			q.span.Start = toks[i-1].Span.Start
		}
		factor := big.NewRat(1, 1)
		if i+1 < len(toks) {
			if dim, f, known := unitOf(toks[i+1].Text); known {
				q.dim, factor, q.unit, q.unitSpan = dim, f, toks[i+1].Text, toks[i+1].Span
				q.span.End = q.unitSpan.End
			}
		}
		q.value = new(big.Rat).Mul(big.NewRat(int64(n), 1), factor)
		out = append(out, q)
	}
	return out
}

// qualifiersBefore collects the qualifier words and signs directly in front
// of an amount: "about", "up to", "from", "by", "~", "<". It also returns
// the amount's role in a change: "from" for the old value and "to" for the
// new one.
func qualifiersBefore(s string, toks []text.Token, at int) (string, string) {
	var quals []string
	role := ""
	if sign := strings.TrimRight(s[:at], " "); sign != "" {
		r, _ := utf8.DecodeLastRuneInString(sign)
		if v, ok := lookup(" ~=about ≈=about <=less >=more ≤=most ≥=least ", string(r)); ok {
			quals = append(quals, v)
		}
	}
	var before []string
	toAfter := false
	for _, t := range toks {
		if t.Span.End <= at {
			before = append(before, normWord(t.Text))
		} else if normWord(t.Text) == "to" {
			toAfter = true
		}
	}
	if n := len(before); n > 0 && before[n-1] == "a" {
		before = before[:n-1] // "a dozen", "about a dozen"
	}
	n := len(before)
	if n >= 2 {
		if v, ok := lookup(pairQualifiers, before[n-2]+"_"+before[n-1]); ok {
			quals = append(quals, v)
			n -= 2
		}
	}
	for k := n - 1; k >= 0 && k >= n-2; k-- {
		v, ok := lookup(quantityQualifiers, before[k])
		if !ok {
			break
		}
		// "to" marks the new value of a change ("from 260 ms to 180 ms"); on
		// its own, as in "set to 5 MB", it is only a preposition. "from" marks
		// the old value when "to" follows or "down" or "up" precedes it; on its
		// own, as in "plans from $5", it is a lower bound.
		switch {
		case v == "to" && !slices.Contains(before[:k], "from"):
			continue
		case v == "to", v == "from" && (toAfter || k > 0 && inSet(" down up ", before[k-1])):
			role = v
		}
		quals = append(quals, v)
	}
	slices.Sort(quals)
	return strings.Join(slices.Compact(quals), ","), role
}

// unitOf returns the dimension of a unit and its size in the base unit:
// seconds for time, bits for data. Case matters: MB is megabytes and Mb is
// megabits. The ambiguous "m" (minutes or metres) is not a unit here.
func unitOf(u string) (string, *big.Rat, bool) {
	if f, ok := timeUnit(u); ok {
		return "time", f, true
	}
	if f, ok := dataUnit(u); ok {
		return "data", f, true
	}
	switch u {
	case "%", "percent", "pct":
		return "percent", big.NewRat(1, 1), true
	case "USD", "EUR", "GBP":
		return "currency:" + u, big.NewRat(1, 1), true
	}
	return "", nil, false
}

// timeUnits gives each time unit's length in seconds.
const timeUnits = " ns=1/1000000000 nanosecond=1/1000000000 nanoseconds=1/1000000000 µs=1/1000000 μs=1/1000000" +
	" us=1/1000000 microsecond=1/1000000 microseconds=1/1000000 ms=1/1000 millisecond=1/1000 milliseconds=1/1000" +
	" s=1 sec=1 secs=1 second=1 seconds=1 min=60 mins=60 minute=60 minutes=60 h=3600 hr=3600 hrs=3600 hour=3600" +
	" hours=3600 day=86400 days=86400 week=604800 weeks=604800 "

func timeUnit(u string) (*big.Rat, bool) {
	v, ok := lookup(timeUnits, u)
	if !ok {
		return nil, false
	}
	return new(big.Rat).SetString(v)
}

// dataUnit reads B, b, bit, and SI or binary prefixes: kB, MB, MiB, Gb, Mbit.
func dataUnit(u string) (*big.Rat, bool) {
	switch u {
	case "b", "bit", "bits":
		return big.NewRat(1, 1), true
	case "B", "byte", "bytes":
		return big.NewRat(8, 1), true
	}
	var prefix string
	var bits int64
	switch {
	case strings.HasSuffix(u, "bit"):
		prefix, bits = strings.TrimSuffix(u, "bit"), 1
	case strings.HasSuffix(u, "B"):
		prefix, bits = strings.TrimSuffix(u, "B"), 8
	case strings.HasSuffix(u, "b"):
		prefix, bits = strings.TrimSuffix(u, "b"), 1
	default:
		return nil, false
	}
	base := int64(1000)
	if p, ok := strings.CutSuffix(prefix, "i"); ok {
		if p == "k" {
			return nil, false // IEC binary prefixes are Ki, Mi, Gi, Ti, Pi
		}
		prefix, base = p, 1024
	}
	if prefix == "K" {
		prefix = "k"
	}
	if len(prefix) != 1 || !strings.Contains("kMGTP", prefix) {
		return nil, false
	}
	size := new(big.Int).Exp(big.NewInt(base), big.NewInt(int64(strings.Index("kMGTP", prefix)+1)), nil)
	return new(big.Rat).SetInt(size.Mul(size, big.NewInt(bits))), true
}

// compareQuantities pairs amounts in passes, from exact matches to single
// changes, so each difference is reported once with its reason.
func compareQuantities(mode protocol.Mode, src, cand []quantity) []protocol.Finding {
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
	pair(func(s, c quantity) bool { return s.keys[1] == c.keys[1] },
		func(_, c quantity) *protocol.Finding {
			return review("qualifier_changed", protocol.SideCandidate, c.span, "Same amount, different qualifier (about, up to, from, to, by). Restore the source's wording.")
		})
	pair(func(s, c quantity) bool {
		return s.keys[2] == c.keys[2] && s.scope != c.scope
	}, func(_, c quantity) *protocol.Finding {
		return review("scope_changed", protocol.SideCandidate, c.span, "This amount now belongs to a different environment or metric. Match it to the source.")
	})
	pair(func(s, c quantity) bool { return borrows(s, c, src) || borrows(c, s, cand) }, flipped)
	for ci, c := range cand {
		if !usedC[ci] && !repeats(src, c) {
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
// that gives that kind of unit to another amount, so a reader supplies it:
// "from 14 to 11 minutes", or "11 minutes, down from 14".
func borrows(bare, full quantity, side []quantity) bool {
	if !bare.open || full.unit == "" || bare.scope != full.scope || bare.bound() != full.bound() {
		return false
	}
	a, b := parseNumber(bare.literal), parseNumber(full.literal)
	return a != nil && b != nil && a.Cmp(b) == 0 &&
		slices.ContainsFunc(side, func(q quantity) bool { return q.unit != "" && q.dim == full.dim })
}

// repeats reports an amount identical in value and context to one on the
// other side: saying it twice, or once instead of twice, is not a change.
func repeats(other []quantity, q quantity) bool {
	for _, o := range other {
		if o.keys[0] == q.keys[0] {
			return true
		}
	}
	return false
}

func review(code string, side protocol.Side, sp text.Span, hint string) *protocol.Finding {
	return &protocol.Finding{Code: code, Level: protocol.LevelReview, Side: side, Start: sp.Start, End: sp.End, Hint: hint}
}
