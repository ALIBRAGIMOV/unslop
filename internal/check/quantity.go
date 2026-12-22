package check

import (
	"math/big"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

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
	tag      bool      // a bare number right after a noun, which may name a thing: "package 3"
	spelled  bool      // written as a word: "two"
	noun     string    // stem of the noun a spelled-out count counts
	scope    string    // environment and metric words
	env      string    // the environment word in scope
	metric   string    // the metric word in scope
	beside   []string  // metric words bound to amounts of the same kind in its sentence
	capped   bool      // its sentence calls it a limit
	sentence int       // which sentence of the text it stands in
	carried  string    // the environment named just before its sentence, as in a heading
	keys     [3]string // identity with scope and quals, without quals, without scope
}

var (
	thousands = regexp.MustCompile(`^\d{1,3}(?:,\d{3})+(?:\.\d+)?$`)
	decimal   = regexp.MustCompile(`^\d+(?:\.\d+)?$`)
	europe    = regexp.MustCompile(`^\d{1,3}\.\d{3}$`)
)

// size is the comparable form of the amount itself, without its context.
func (q quantity) size() string {
	if q.value != nil {
		return q.dim + "|" + q.value.RatString()
	}
	return q.dim + "|literal:" + q.literal + q.unit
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
	size, bound := q.size(), q.bound()
	scoped := size + "|" + q.scope
	q.keys = [3]string{scoped + "|" + bound, scoped, size + "|" + bound}
	return q
}

// findQuantities reads every amount in prose. Times must already be
// masked, so that "6 January" is not also the number 6. raw is the text
// prose was made from, with the same offsets; it still shows list markers.
func findQuantities(prose, raw string) []quantity {
	var out []quantity
	carried, since := "", 0
	for n, sent := range text.Sentences(prose) {
		c := newClause(prose, sent)
		first := len(out)
		read := append(digitQuantities(prose, sent), wordQuantities(c)...)
		slices.SortFunc(read, func(a, b quantity) int { return a.span.Start - b.span.Start })
		shareUnits(prose, read)
		var items int64
		if len(read) > 0 {
			items = listAfter(raw, sent)
		}
		for _, q := range read {
			if items > 0 && q.dim == "count" && q.value != nil {
				if q.value.Cmp(big.NewRat(items, 1)) == 0 {
					continue // "Three gaps:" before three bullets is the writer's structure
				}
				q.noun = "" // and a count that disagrees with its list is an error
			}
			q.tag = q.open && follows(c, q)
			if numbersAThing(c, out[first:], q) {
				q.dim = "label" // "step 4" names a step: it has no qualifier and no environment
			} else {
				q.quals, q.role = qualifiersBefore(c, q.span.Start)
			}
			out = append(out, q)
		}
		bindScopes(c, out[first:])
		for i := first; i < len(out); i++ {
			out[i].carried, out[i].sentence = carried, n
		}
		if env, i := nearestWord(c, 0, func(i int) bool { return envAt(c, i, c.word(i)) }); i >= 0 {
			carried, since = env, 0
		} else if since++; since > 2 {
			carried = ""
		}
	}
	return out
}

// bindScopes ties every amount of one sentence to its environment and metric.
func bindScopes(c clause, qs []quantity) {
	if len(qs) == 0 {
		return
	}
	for i := range qs {
		if qs[i].dim != "label" {
			qs[i].env, qs[i].metric = bindScope(c, qs, i)
			qs[i].metric = sameSense(qs[i].metric)
		}
		if qs[i].env != "" || qs[i].metric != "" {
			qs[i].scope = qs[i].env + "," + qs[i].metric
		}
	}
	capped := slices.ContainsFunc(c.low, func(w string) bool { return inSet(limitStems, stem(w)) })
	for i := range qs {
		qs[i].capped = capped
		for j, q := range qs {
			if i != j && q.dim == qs[i].dim && q.metric != "" {
				qs[i].beside = append(qs[i].beside, q.metric)
			}
		}
		qs[i] = qs[i].keyed()
	}
}

// shareUnits gives the first amount of a range the unit of the second: in
// "95-98%" and "10 to 13 seconds" both ends are written once.
func shareUnits(prose string, qs []quantity) {
	for i := 0; i+1 < len(qs); i++ {
		a, b := &qs[i], qs[i+1]
		if !a.open && !a.spelled || a.unit != "" || b.unit == "" || b.span.Start < a.span.End {
			continue
		}
		sep := strings.TrimSpace(prose[a.span.End:b.span.Start])
		if sep != "to" && sep != "-" && sep != "–" {
			continue
		}
		if before := strings.TrimRight(prose[:a.span.Start], " "); strings.HasSuffix(before, "from") {
			continue // "from 14 to 11 minutes" is a change; borrows pairs it
		}
		if a.value != nil {
			_, factor, _ := unitOf(b.unit)
			a.dim, a.open, a.value = b.dim, false, factor.Mul(factor, a.value)
		}
	}
}

// labelWords come before a number that names a thing instead of counting.
const labelWords = " step steps phase phases stage stages option options part parts item items figure figures table tables" +
	" section sections chapter chapters page pages line lines rule rules version versions task tasks point points "

// numbersAThing reports a bare number that names something: "step 4", or
// the end of "steps 1 to 4". earlier holds the sentence's amounts so far.
func numbersAThing(c clause, earlier []quantity, q quantity) bool {
	toks := c.toks
	if q.dim != "count" || q.unit != "" {
		return false
	}
	i := 0
	for i < len(toks) && toks[i].Span.End <= q.span.Start {
		i++
	}
	if i == 0 {
		return false
	}
	prev := c.word(i - 1)
	if inSet(labelWords, prev) && strings.TrimSpace(c.prose[toks[i-1].Span.End:q.span.Start]) == "" {
		return true // but "smaller items: 3 disks" counts disks
	}
	n := len(earlier)
	return n > 0 && earlier[n-1].dim == "label" && inSet(" to and or through ", prev) &&
		i >= 2 && toks[i-2].Span.End >= earlier[n-1].span.End && toks[i-2].Span.Start <= earlier[n-1].span.Start
}

// follows reports an amount that stands right after a noun.
func follows(c clause, q quantity) bool {
	i := slices.IndexFunc(c.toks, func(t text.Token) bool { return t.Span.End > q.span.Start })
	return i > 0 && isContent(c.word(i-1)) && strings.Trim(c.prose[c.toks[i-1].Span.End:q.span.Start], " .") == ""
}

// listAfter returns how many items the list right after sent has, when sent
// introduces it, as "Three gaps:" or a heading "Three gaps" does.
func listAfter(raw string, sent text.Span) int64 {
	if strings.HasSuffix(strings.TrimRight(raw[:sent.End], " \t*_"), ".") {
		return 0
	}
	items := int64(0)
	for line := range strings.SplitSeq(raw[sent.End:], "\n") {
		line = strings.TrimLeft(line, " \t>")
		if strings.Trim(line, "*_") == "" {
			continue
		}
		if !listItem(line) {
			break
		}
		items++
	}
	return items
}

// listItem reports a line that opens with a bullet, or a number and a stop.
func listItem(line string) bool {
	if strings.HasPrefix(line, "- ") || strings.HasPrefix(line, "* ") || strings.HasPrefix(line, "• ") {
		return true
	}
	n := 0
	for n < len(line) && isDigit(line[n]) {
		n++
	}
	return n > 0 && n+1 < len(line) && (line[n] == '.' || line[n] == ')') && line[n+1] == ' '
}

// bindScope ties the amount qs[k] to the nearest environment word and the
// nearest metric word in its sentence, preferring the earlier word on a tie,
// so in "two timeouts in staging, but no production data" the count belongs
// to staging. An environment named after the amount counts only inside the
// amount's own clause. A metric word describes the amount it stands next to: one
// before the amount binds unless another amount that is not part of the same
// change stands between them, and one after it binds within three words, so
// in "maximum size 256 KB, setup about 2 days" the days are not a maximum.
func bindScope(c clause, qs []quantity, k int) (env, metric string) {
	at, toks := qs[k].span.Start, c.toks
	pos := len(toks)
	for i, t := range toks {
		if t.Span.End > at {
			pos = i
			break
		}
	}
	env, _ = nearestWord(c, pos, func(i int) bool {
		return envAt(c, i, c.word(i)) &&
			(i <= pos || !strings.ContainsAny(c.prose[qs[k].span.End:toks[i].Span.Start], ",;:—–"))
	})
	metric, m := nearestMetric(c, pos)
	if metric != "" && !describes(toks, qs, k, m, pos) {
		metric = ""
	}
	return env, metric
}

// nearestWord returns the word that match accepts nearest to token pos, and
// its index, preferring the earlier word on a tie.
func nearestWord(c clause, pos int, match func(i int) bool) (string, int) {
	best, where, dist := "", -1, len(c.toks)+1
	for i := range c.toks {
		if d := max(pos-i, i-pos); match(i) && (d < dist || d == dist && i < pos) {
			best, where, dist = c.word(i), i, d
		}
	}
	return best, where
}

func nearestMetric(c clause, pos int) (string, int) {
	return nearestWord(c, pos, func(i int) bool { return metricAt(c, i) })
}

// describes reports whether the metric word at token m belongs to qs[k],
// whose number is at token pos.
func describes(toks []text.Token, qs []quantity, k, m, pos int) bool {
	if m > pos {
		return m-pos <= 3
	}
	if qs[k].role != "" {
		return true // "p95 is 180 ms, down from 260 ms": both ends of one change
	}
	for j, q := range qs {
		if j != k && q.span.Start > toks[m].Span.Start && q.span.Start < qs[k].span.Start {
			return false
		}
	}
	return true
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
		if q, ok := readQuantity(s, sent, i, j); ok && !listMarker(s, i, j) {
			out = append(out, q)
		}
		i = j
	}
	return out
}

func isDigit(c byte) bool { return c >= '0' && c <= '9' }

// listMarker reports a number that only numbers a line: the first thing on
// its line, followed by a stop and a space, as in "2. Rerun the job".
func listMarker(s string, i, j int) bool {
	if j+1 >= len(s) || (s[j] != '.' && s[j] != ')') || s[j+1] != ' ' {
		return false
	}
	line := s[strings.LastIndexByte(s[:i], '\n')+1 : i]
	return strings.TrimSpace(line) == ""
}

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
	sign, n := utf8.DecodeLastRuneInString(s[:i])
	if name, money := lookup(currencySigns, string(sign)); money {
		q.dim = "currency:" + name
		q.span.Start -= n
	}
	scale, end := magnitude(s, sent, j, q.dim != "count")
	if end > j && num != nil {
		num.Mul(num, new(big.Rat).SetInt64(scale))
		j, q.span.End = end, end
	}
	unit, us, ok := unitAfter(s, sent, j)
	if !ok {
		return quantity{}, false
	}
	factor := big.NewRat(1, 1)
	if unit != "" {
		if dim, f, known := unitOf(unit); known && q.dim == "count" && (dim != "times" || multiplies(s, sent, us)) {
			q.dim, factor = dim, f
			q.unit, q.unitSpan, q.span.End = unit, us, us.End
		}
	}
	if num != nil {
		q.value = new(big.Rat).Mul(num, factor)
	}
	q.open = q.dim == "count" && !isContent(strings.ToLower(unit))
	return q, true
}

// multiplies tells "3 times faster" and "3x" from "pressed it 24 times", which
// is a plain count.
func multiplies(s string, sent, unit text.Span) bool {
	if s[unit.Start:unit.End] != "times" {
		return true
	}
	toks := text.Tokens(s, text.Span{Start: unit.End, End: sent.End})
	if len(toks) == 0 {
		return false
	}
	next := normWord(toks[0].Text)
	return inSet(" as more less the ", next) || strings.HasSuffix(next, "er")
}

// unitAfter reads the word or sign right after a number. A word glued to
// the number that is not a unit, such as 4xx, 2FA or 3rd, means this is not
// an amount at all.
func unitAfter(s string, sent text.Span, j int) (string, text.Span, bool) {
	if j < sent.End && s[j] == '%' {
		return "%", text.Span{Start: j, End: j + 1}, true
	}
	if strings.HasPrefix(s[j:sent.End], "×") {
		return "×", text.Span{Start: j, End: j + len("×")}, true
	}
	if k := j + len(s[j:sent.End]) - len(strings.TrimLeft(s[j:sent.End], " ")); k <= j+1 && k < sent.End {
		// "32 €" is "€32", but in "from 5 $10 notes" the sign belongs to the 10.
		sign, n := utf8.DecodeRuneInString(s[k:sent.End])
		if _, money := lookup(currencySigns, string(sign)); money && (k+n == sent.End || !isDigit(s[k+n])) {
			return string(sign), text.Span{Start: k, End: k + n}, true
		}
	}
	if u, sp, ok := hyphenUnit(s, sent, j); ok {
		return u, sp, true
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
		known := isUnit(u)
		if (u == "x" || u == "X") && k < sent.End && isDigit(s[k]) {
			known = false // 1920x1080 is a size, not a multiplier
		}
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

// hyphenUnit reads the unit of a compound such as "2-hour test" or "90-day
// rotation", which states the same amount as "2 hours" or "90 days".
func hyphenUnit(s string, sent text.Span, j int) (string, text.Span, bool) {
	if j >= sent.End || s[j] != '-' {
		return "", text.Span{}, false
	}
	k := j + 1
	for k < sent.End && (s[k] >= 'a' && s[k] <= 'z' || s[k] >= 'A' && s[k] <= 'Z') {
		k++
	}
	u := s[j+1 : k]
	if !isUnit(u) {
		return "", text.Span{}, false
	}
	return u, text.Span{Start: j + 1, End: k}, true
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
func wordQuantities(c clause) []quantity {
	var out []quantity
	toks := c.toks
	for i, t := range toks {
		w := c.low[i]
		n, ok := numberWord(w)
		if !ok && w == "one" && i+1 < len(toks) {
			if timeUnit(toks[i+1].Text) > 0 {
				n, ok = 1, true
			}
		}
		if !ok {
			continue
		}
		q := quantity{span: t.Span, literal: w, dim: "count", spelled: true}
		if h := c.head(i, 3); len(h) > 0 {
			q.noun = h[len(h)-1]
			if k := slices.IndexFunc(h, func(w string) bool { return inSet(outlineStems, w) }); k >= 0 {
				q.noun = h[k]
			}
		}
		if w == "dozen" && i > 0 && c.word(i-1) == "a" {
			q.span.Start = toks[i-1].Span.Start
		}
		factor := big.NewRat(1, 1)
		if i+1 < len(toks) {
			next := toks[i+1]
			sent := text.Span{Start: toks[0].Span.Start, End: toks[len(toks)-1].Span.End}
			if dim, f, known := unitOf(next.Text); known && (dim != "times" || multiplies(c.prose, sent, next.Span)) {
				q.dim, factor, q.unit, q.unitSpan = dim, f, next.Text, next.Span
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
func qualifiersBefore(c clause, at int) (string, string) {
	s := c.prose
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
	for i, t := range c.toks {
		if t.Span.End <= at {
			before = c.low[: i+1 : i+1]
		} else if c.low[i] == "to" {
			toAfter = true
		}
	}
	if n := len(before); n > 0 && before[n-1] == "a" && strings.HasSuffix(strings.TrimRight(s[:at], " "), "a") {
		before = before[:n-1] // "a dozen", "about a dozen", but not "A's 256 KB"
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
