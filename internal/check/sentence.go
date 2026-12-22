package check

import (
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/ALIBRAGIMOV/unslop/internal/text"
)

// sentence holds the cues that can change meaning while every content word
// stays: negation, conditions, qualifiers, certainty, strength, scope and
// recipients.
type sentence struct {
	span      text.Span
	clause    clause // its words
	content   map[string]bool
	stems     []string     // every content stem in order, cue words included
	negs      []mark       // negation words
	conds     []mark       // condition words
	open      []mark       // words that say something is not known: "reason unknown"
	order     []string     // "after" or "before", which only count when swapped
	quals     []mark       // qualifier words
	hedges    []mark       // words that mark a claim as uncertain
	soft      bool         // it says the claim is uncertain in another way: "my estimate"
	strong    []string     // stems of words that raise a claim's strength
	scope     []mark       // environment, metric and quantifier words
	recips    []text.Token // names something is sent, said or copied to
	hailed    []text.Token // names in a greeting
	definite  []string     // stems of plurals it treats as a known whole: "the tests"
	general   []string     // stems of nouns it speaks about in general: "any outage"
	todo      []string     // stems of verbs it asks for: "Test it", "then rebase"
	byOther   []string     // stems of verbs it gives to someone other than the writer
	numbers   []string     // the numbers in it, as written
	negative  []string     // stems of words that deny by themselves: "untested", "failed"
	limited   bool         // it restricts something: "only", "except"
	certain   []string     // stems of verbs after "will"
	able      []mark       // what someone can do, which is not yet a promise to do it
	stated    []string     // stems of verbs in a form that states something: "tested"
	linked    int          // words that are the text of a link
	names     []text.Token // capitalised content words inside a clause
	lower     int          // content words after the first that are not capitalised
	ask       bool         // the sentence is a question
	framed    bool         // it opens with "until"
	modals    []string     // "should", "could" and "would", as it uses them
	elided    bool         // it ends on an auxiliary, as in "Your rival is."
	asked     []string     // stems of the question right before it: "Short of time? Skip part 1."
	posed     *[]mark      // the conditions in the message this text answers: "if it rains"
	whole     []string     // every scope word in the whole text, with repeats
	allQuals  *[]mark      // every qualifier in the whole text
	strongAll []string     // every strong stem in the whole text
}

// mark is one cue word and its focus: the stems of the words it is about. A
// cue has changed only if what it is about is still there. Otherwise the
// writer left the whole point out, or made a new one, and neither turns a
// statement into its opposite.
type mark struct {
	word     string
	focus    []string
	clause   []string // for a negation, the content words around it in its clause
	contrast bool     // a negation that sets one thing against another: ", not the team"
	verb     bool     // it denies a verb or an adjective: "is not green"
	did      bool     // it denies an action: "did not test", "haven't asked"
	done     bool     // a negated verb in a past form: "not tested"
	self     bool     // the writer denies doing it: "I did not lead"
	vague    bool     // it denies something no word names: "it won't be there"
}

// about reports that two marks share a focus word.
func (m mark) about(n mark) bool {
	return slices.ContainsFunc(m.focus, func(w string) bool {
		return slices.ContainsFunc(n.focus, func(x string) bool { return sameWord(w, x) })
	})
}

// in reports whether list has a form of the first word m is about.
func (m mark) in(list []string) bool {
	return len(m.focus) > 0 && slices.ContainsFunc(list, func(x string) bool { return sameWord(m.focus[0], x) })
}

// has reports whether the sentence uses a form of the stem w.
func (s *sentence) has(w string) bool {
	return slices.ContainsFunc(s.stems, func(x string) bool { return sameWord(x, w) })
}

// covers reports whether s still speaks about m: it has at least half of the
// focus. A cue with no focus, as in "We did not.", is about the sentence.
func (s *sentence) covers(m mark) bool {
	hits := 0
	for _, w := range m.focus {
		if s.has(w) {
			hits++
		}
	}
	return 2*hits >= len(m.focus)
}

// sameWord matches two stems of one word: "approv" and "approval", but not
// "check" and "checkout_test".
func sameWord(a, b string) bool {
	if len(a) > len(b) {
		a, b = b, a
	}
	return a == b || len(a) >= 4 && len(b)-len(a) <= maxSuffix && strings.HasPrefix(b, a) && !strings.ContainsRune(b, '_')
}

// maxSuffix is how much longer one stem of a word can be than another.
const maxSuffix = 5

// core returns the content words outside the condition of a conditional
// sentence, and nothing for any other.
func (s *sentence) core() []string {
	if len(s.conds) == 0 {
		return nil
	}
	var out []string
	for w := range s.content {
		if !slices.ContainsFunc(s.conds, func(m mark) bool { return slices.Contains(m.focus, w) }) {
			out = append(out, w)
		}
	}
	return out
}

func (s *sentence) hasAll(stems []string) bool {
	return !slices.ContainsFunc(stems, func(w string) bool { return !s.content[w] })
}

// wordKey is equal for any two stems that sameWord matches.
func wordKey(w string) string { return w[:min(4, len(w))] }

func words(ms []mark) []string {
	out := make([]string, len(ms))
	for i, m := range ms {
		out[i] = m.word
	}
	return out
}

// sentences reads every sentence of prose. Words inside the skip spans,
// such as link labels, are never taken for recipients.
func sentences(prose string, skip []text.Span) []sentence {
	var out []sentence
	none := new([]mark)
	var all, strong []string
	quals := new([]mark)
	for _, sp := range text.Sentences(prose) {
		s := readSentence(prose, sp, skip)
		s.posed = none
		if n := len(out); n > 0 && out[n-1].ask {
			s.asked = out[n-1].stems
		}
		all = append(all, words(s.scope)...)
		*quals = append(*quals, s.quals...)
		strong = append(strong, s.strong...)
		out = append(out, s)
	}
	for i := range out {
		out[i].whole, out[i].allQuals, out[i].strongAll = all, quals, strong
	}
	return out
}

// clause gives the cue readers a sentence's tokens and the text around them.
type clause struct {
	prose string
	toks  []text.Token
	low   []string // normWord of each token
}

func newClause(prose string, sp text.Span) clause {
	c := clause{prose: prose, toks: text.Tokens(prose, sp)}
	c.low = make([]string, len(c.toks))
	for i, t := range c.toks {
		c.low[i] = normWord(t.Text)
	}
	return c
}

func (c clause) word(i int) string {
	if i < 0 || i >= len(c.low) {
		return ""
	}
	return c.low[i]
}

// joined reports that nothing ends a clause between tokens i and i+1.
func (c clause) joined(i int) bool {
	return i >= 0 && i+1 < len(c.toks) &&
		!strings.ContainsAny(c.prose[c.toks[i].Span.End:c.toks[i+1].Span.Start], ",;:()|—–")
}

// after returns the stems of up to n content words that follow token i in its
// clause.
func (c clause) after(i, n int) []string {
	var out []string
	for ; len(out) < n && c.joined(i); i++ {
		w := c.word(i + 1)
		if len(out) > 0 && inSet(clauseWords, w) {
			break
		}
		if isContent(w) {
			out = append(out, stem(w))
		}
	}
	return out
}

// head returns the stems of the up to n content words that stand together
// right after token i, past "of" and determiners: "size limit" for "no size
// limit", "tests" for "some of the tests", and nothing for "all is well".
func (c clause) head(i, n int) []string {
	for c.joined(i) && inSet(determiners, c.word(i+1)) {
		i++
	}
	var out []string
	for ; len(out) < n && c.joined(i) && isContent(c.word(i+1)); i++ {
		out = append(out, stem(c.word(i+1)))
	}
	return out
}

// before returns the stems of up to n content words that precede token i in
// its clause, nearest first.
func (c clause) before(i, n int) []string {
	var out []string
	for ; len(out) < n && c.joined(i-1); i-- {
		w := c.word(i - 1)
		if inSet(clauseWords, w) {
			break
		}
		if isContent(w) {
			out = append(out, stem(w))
		}
	}
	return out
}

// around returns the content words on both sides of token i in its clause.
func (c clause) around(i int) []string { return append(c.before(i, 3), c.after(i, 4)...) }

// near returns the content word after token i, or else the one before it:
// "only affects", "abstracts only".
func (c clause) near(i int) []string {
	if out := c.after(i, 1); len(out) > 0 {
		return out
	}
	return c.before(i, 1)
}

func readSentence(prose string, sp text.Span, skip []text.Span) sentence {
	c := newClause(prose, sp)
	s := sentence{span: sp, clause: c, stems: make([]string, 0, len(c.toks)), content: map[string]bool{}}
	s.recips, s.hailed = recipients(c, skip)
	s.ask = strings.HasSuffix(strings.TrimRight(prose[sp.Start:sp.End], "\"')]’”*_ "), "?")
	s.framed = c.word(0) == "until"
	s.elided = inSet(auxiliaries, c.word(len(c.toks)-1))
	for i, t := range c.toks {
		w, st := c.low[i], ""
		if isContent(w) {
			st = stem(w)
			s.readUse(c, i, w, st)
		}
		s.readMood(c, i, w)
		if negativeWord(w, st) {
			s.negative = append(s.negative, st)
		}
		if inSpans(skip, t.Span) {
			s.linked++
		}
		if !s.readCue(c, i, w) && st != "" {
			s.readContent(c, i, w, st)
			s.readName(c, i, skip)
		}
	}
	s.order = unique(s.order)
	return s
}

// readUse files the content word at i, given with its stem, by the way the
// sentence uses it: a known whole, any one of a kind, a request, a fact, or
// something that others did.
func (s *sentence) readUse(c clause, i int, w, st string) {
	s.stems = append(s.stems, st)
	s.soft = s.soft || inSet(softStems, st)
	if inSet(" any every all each ", c.word(i-1)) {
		s.general = append(s.general, st)
	}
	if strings.HasSuffix(w, "s") && inSet(" the these those my our your their ", c.word(i-1)) {
		s.definite = append(s.definite, st)
	}
	if inflected(w) {
		s.stated = append(s.stated, st)
	} else if asksFor(c, i) {
		s.todo = append(s.todo, st)
	}
	if inSet(ownershipStems, st) && (c.word(i+1) == "by" || subjectOf(c, i) == subjectOther) {
		s.byOther = append(s.byOther, st)
	}
}

// readMood files the words that say how far the sentence commits itself, and
// its numbers.
func (s *sentence) readMood(c clause, i int, w string) {
	switch w {
	case "can":
		s.soft = true
		s.able = append(s.able, mark{word: w, focus: c.after(i, 1), clause: c.around(i)})
	case "will", "i'll", "we'll", "it'll":
		if !c.hoped(i) {
			s.certain = append(s.certain, c.after(i, 1)...)
		}
	case "should", "could", "would":
		s.modals = append(s.modals, w)
	}
	s.limited = s.limited || inSet(restrictions, w)
	if isNumber(w) {
		s.numbers = append(s.numbers, w)
	}
}

// readName files the content word at i as a name or as an ordinary word. The
// first word of a sentence, a recipient and a link's text are neither.
func (s *sentence) readName(c clause, i int, skip []text.Span) {
	t := c.toks[i]
	switch {
	case i == 0 || isRecipient(s.recips, t) || isRecipient(s.hailed, t) || inSpans(skip, t.Span):
	case properNoun(c.prose, c.toks, i):
		s.names = append(s.names, t)
	case !isName(t.Text):
		s.lower++
	}
}

// readCue files the word at i if it is a cue, and reports whether it was.
func (s *sentence) readCue(c clause, i int, w string) bool {
	switch {
	case negates(c, i, w):
		s.negs = append(s.negs, negation(c, i, w))
	case inSet(openWords, w):
		s.open = append(s.open, mark{word: w, focus: c.before(i, 1), clause: c.around(i), did: true})
		return false
	case (w == "after" || w == "before") && !beforeNumber(c, i):
		s.order = append(s.order, w)
	case conditional(c, i, w):
		m := mark{word: sameSense(w), focus: c.after(i, 3)}
		if w == "until" && c.word(i+1) == "then" {
			m.vague, m.focus = true, c.near(i) // "sold online until then" is about the sale
		}
		s.conds = append(s.conds, m)
	case inSet(" should could would ", w) && c.word(i+1) == "have":
		// "We should have asked" says that no one did.
		s.negs = append(s.negs, mark{word: w, focus: c.after(i+1, 1), clause: c.around(i + 1), contrast: true})
	case hedges(c, i, w):
		s.hedges = append(s.hedges, mark{word: w, focus: c.after(i, 2), clause: c.around(i)})
	case inSet(qualifierWords, w) && !beforeNumber(c, i) && !inSet(" if when ", c.word(i+1)) && c.word(i-1) != "not":
		s.quals = append(s.quals, mark{word: sameSense(w), focus: c.near(i), clause: c.around(i)})
	case envAt(c, i, w):
		s.scope = append(s.scope, mark{word: w})
	case metricAt(c, i):
		s.scope = append(s.scope, mark{word: sameSense(w), focus: c.near(i)})
	case quantifies(c, i, w):
		s.scope = append(s.scope, mark{word: sameSense(w), focus: c.head(i, 2)})
	default:
		return false
	}
	return true
}

// readContent files a content word, given with its stem: an evidence verb
// hedges the sentence, a strong word raises its claim, and any other word is
// content for alignment.
func (s *sentence) readContent(c clause, i int, w, st string) {
	switch {
	case evidential(c, i, st):
		s.hedges = append(s.hedges, mark{word: w, focus: c.after(i, 2)})
	case inSet(strongStems, st) && (!inSet(strongNouns, w) || !inSet(determiners, c.word(i-1))):
		s.strong = append(s.strong, st)
	case !isRecipient(s.recips, c.toks[i]) && !isRecipient(s.hailed, c.toks[i]) && !inSet(cueWords, w):
		s.content[st] = true
	}
}

// sameSense maps a cue word to one name for its sense, so that "each test"
// becoming "every test" is not a change.
func sameSense(w string) string {
	if v, ok := lookup(senses, w); ok {
		return v
	}
	return w
}

// denials returns the negations that can turn a statement around. A contrast
// such as "instead of" answers a "not" on the other side, but swapping one in
// is not a reversal.
func (s *sentence) denials() []mark {
	return slices.DeleteFunc(slices.Clone(s.negs), func(m mark) bool { return m.contrast || m.vague })
}

// asksFor reports a verb in its base form where a request or a next step
// stands: "Test it", "Yes, invite Dana", "then rebase", "we need to test".
func asksFor(c clause, i int) bool {
	return i == 0 || !c.joined(i-1) || inSet(" then and or so to should must please will can ", c.word(i-1))
}

// hoped reports that a softer word governs the "will" at i, as in "we hope it
// will fix this", but not in "it is expected next week and will fix this".
func (c clause) hoped(i int) bool {
	for j := i - 1; j >= 0; j-- {
		if inSet(clauseWords, c.word(j)) || !c.joined(j) {
			return false
		}
		if inSet(softStems, stem(c.word(j))) {
			return true
		}
	}
	return false
}

// inflected reports a verb form that states something: "tested", "tests".
func inflected(w string) bool {
	_, past := lookup(irregular, w)
	return past || strings.HasSuffix(w, "ed") || strings.HasSuffix(w, "s") || strings.HasSuffix(w, "ing")
}

// negates reports a negation word, or "instead of" and "rather than". A
// leading "No," answers a question instead.
func negates(c clause, i int, w string) bool {
	switch w {
	case "instead":
		return c.word(i+1) == "of"
	case "rather":
		return c.word(i+1) == "than"
	}
	return inSet(negators, w) && !answerParticle(c, i)
}

// negation reads what the negation at token i is about: the verb or adjective
// after "not" and "didn't", or the noun after "no", "without" and "not a".
func negation(c clause, i int, w string) mark {
	next := c.word(i + 1)
	m := mark{word: w, clause: c.around(i)}
	switch {
	case w == "nothing" || w == "nobody" || w == "none":
		m.focus = c.near(i)
	case w == "not" && inSet(" only just merely simply ", next):
		m.contrast = true // "not only the name" denies nothing
	case w == "not" && next == "to" && c.joined(i-1):
		m.verb, m.focus = true, c.after(i+1, 1) // "the policy is not to tell them"
	case w == "instead" || w == "rather" || inSet(determiners, next) || inSet(nounPreps, next):
		m.contrast = w == "instead" || w == "rather" || w == "not" && !c.joined(i-1)
		if inSet(nounPreps, next) {
			i++
		}
		m.focus = c.after(i, 3)
	case w == "no" || w == "without":
		m.focus = c.after(i, 3)
	default:
		m.denyVerb(c, i)
	}
	return m
}

// denyVerb fills in m for a negation at i that denies the verb or adjective
// after it.
func (m *mark) denyVerb(c clause, i int) {
	m.verb = true
	m.did = inSet(doing, m.word) || inSet(" did do does have has had ", c.word(i-1))
	m.self = c.word(i-1) == "i" || c.word(i-2) == "i"
	m.done = c.deniesDone(i)
	m.focus = c.after(i, 1)
	if len(m.focus) == 0 && isNumber(c.word(i+1)) {
		m.focus = c.before(i, 2) // "the average is not 78%" denies the average
	}
	if len(m.focus) == 0 {
		// "Outside if it is dry, inside if not" names the other case.
		m.contrast = slices.Contains(c.low[max(0, i-3):i], "if")
		m.vague = inSet(" there here ", c.word(i+1)) || inSet(" there here ", c.word(i+2))
	}
}

// deniesDone reports that the first content word after the negation at i is a
// verb in a past form: "not tested".
func (c clause) deniesDone(i int) bool {
	for j := i + 1; j < len(c.low) && j <= i+3; j++ {
		if isContent(c.low[j]) {
			return inflected(c.low[j])
		}
	}
	return false
}

// hedges reports a word that leaves a claim open. "Plan", "hope" and the like
// do so as verbs, "we plan to ship", and not as nouns, "the plan".
func hedges(c clause, i int, w string) bool {
	if !inSet(hedgeWords, w) || c.toks[i].Text == "May" {
		return false
	}
	if !inSet(hedgeVerbs, w) {
		return true
	}
	next, prev := c.word(i+1), c.word(i-1)
	return next == "to" || inSet(proposers, prev) && c.word(i-2) != "what" && w != "hope" ||
		strings.HasSuffix(w, "s") && inSet(determiners, next) && !inSet(determiners, prev)
}

// quantifies reports a quantifier. "The most common" is a superlative, and
// "all 8" only repeats an amount, which compareQuantities checks.
func quantifies(c clause, i int, w string) bool {
	if !inSet(quantifierWords, w) || beforeNumber(c, i) && inSet(" all every each ", w) {
		return false
	}
	return w != "most" || !inSet(" the a its their our my your his her ", c.word(i-1)) && !strings.HasSuffix(c.word(i+1), "ly")
}

// envAt reports an environment. "Local", "preview" and "development" are
// everyday words too, so they need a machine or "in" beside them.
func envAt(c clause, i int, w string) bool {
	if !inSet(envWords, w) {
		return false
	}
	if !inSet(everydayEnvs, w) {
		return true
	}
	return inSet(machines, c.word(i+1)) || w != "local" && inSet(" in on to ", c.word(i-1)) && len(c.head(i, 1)) == 0
}

// metricAt reports a metric word at token i. "Mean" after a subject or an
// auxiliary is the verb, as in "what I mean", and "min" after a number is
// minutes.
func metricAt(c clause, i int) bool {
	w := c.word(i)
	if !isMetric(w) {
		return false
	}
	switch {
	case i == 0:
		return true
	case w == "mean":
		return !inSet(meanSubjects, c.word(i-1))
	case w == "min":
		return !isNumber(c.word(i - 1))
	}
	return true
}

// conditional reports a word that sets a condition. "What if" opens a
// suggestion, "after 2 s" belongs to its amount, and "once" is often only a
// count: "I ran it once", "at once", "once a day".
func conditional(c clause, i int, w string) bool {
	if !inSet(conditionWords, w) || w == "after" || w == "before" || beforeNumber(c, i) {
		return false
	}
	switch w {
	case "if":
		return c.word(i-1) != "what"
	case "once":
		return c.joined(i) && !inSet(onceAfter, c.word(i+1)) && !inSet(onceBefore, c.word(i-1)) && !narrates(c, i)
	case "when", "whenever":
		return !narrates(c, i)
	}
	return true
}

// narrates reports a clause that tells when something happened: "when they
// ran at once". "Deploy when approved" still sets a condition.
func narrates(c clause, i int) bool {
	for j := i + 1; j <= i+4 && c.joined(j-1); j++ {
		w := c.word(j)
		_, past := lookup(irregular, w)
		if past || strings.HasSuffix(w, "ed") || w == "was" || w == "were" || w == "did" || w == "had" {
			return j > i+1
		}
	}
	return false
}

// evidential reports a verb, given by its stem, that marks its claim as
// inferred, as in "the data suggests" or "it appears that". After a person the same verb is a
// proposal ("I suggest Tuesday"), and "the dialog appears" is literal.
func evidential(c clause, i int, st string) bool {
	if i == 0 || !inSet(evidenceStems, st) {
		return false
	}
	if st == "appear" {
		return c.word(i-1) == "it" || inSet(" to that ", c.word(i+1))
	}
	for k := i - 1; k >= 0 && k >= i-2; k-- {
		if inSet(proposers, c.word(k)) {
			return false
		}
	}
	return true
}

func unique(words []string) []string {
	slices.Sort(words)
	return slices.Compact(words)
}

// answerParticle reports a leading "No," that answers a question rather
// than negating the clause: "No, the team built it."
func answerParticle(c clause, i int) bool {
	return i == 0 && strings.HasPrefix(c.prose[c.toks[0].Span.End:], ",")
}

func isContent(w string) bool {
	if w == "" || inSet(stopWords, w) || inSet(timeWords, w) || inSet(greetings, w) {
		return false
	}
	return !isUnit(w) && !isNumber(w)
}

// isNumber reports a spelled-out number or a word that starts with a digit.
func isNumber(w string) bool {
	if _, ok := numberWord(w); ok {
		return true
	}
	r, _ := utf8.DecodeRuneInString(w)
	return unicode.IsDigit(r)
}

// beforeNumber reports a word that belongs to the amount after it, as in
// "about 40%" or "after 2 s"; compareQuantities checks those.
func beforeNumber(c clause, i int) bool {
	for k := i; k < i+2 && c.joined(k); k++ {
		if isNumber(c.word(k + 1)) {
			return true
		}
	}
	return false
}

// recipients finds the names a message is addressed to: after a greeting such
// as "Hi" or "Dear", after "cc", and after "to" when something is sent or
// said. The names of a greeting come back apart. A capitalised word followed
// by an ordinary word, as in "to Go service", is a modifier, not a name.
func recipients(c clause, skip []text.Span) (sent, hailed []text.Token) {
	prose, toks := c.prose, c.toks
	sends := false
	for i := 0; i+1 < len(toks); i++ {
		w := c.word(i)
		sends = sends || inSet(sendingStems, stem(w))
		if !inSet(recipientPreps, w) || w == "to" && !sends {
			continue
		}
		j := i + 1
		for j < len(toks) && isName(toks[j].Text) && !bracketed(prose, toks[j].Span) && !inSpans(skip, toks[j].Span) &&
			(j == i+1 || strings.TrimSpace(prose[toks[j-1].Span.End:toks[j].Span.Start]) == "") {
			j++
		}
		if j == i+1 || (j < len(toks) && isContent(c.word(j)) && !isName(toks[j].Text)) {
			continue
		}
		sp := text.Span{Start: toks[i+1].Span.Start, End: toks[j-1].Span.End}
		if name := (text.Token{Text: prose[sp.Start:sp.End], Span: sp}); inSet(greetings, w) {
			hailed = append(hailed, name)
		} else {
			sent = append(sent, name)
		}
		i = j - 1
	}
	return sent, hailed
}

// bracketed reports a word that opens a template slot such as [Name].
func bracketed(prose string, sp text.Span) bool {
	return sp.Start > 0 && strings.ContainsRune("[<{", rune(prose[sp.Start-1]))
}

func inSpans(spans []text.Span, sp text.Span) bool {
	for _, s := range spans {
		if s.Overlaps(sp) {
			return true
		}
	}
	return false
}

func isName(tok string) bool {
	r, _ := utf8.DecodeRuneInString(tok)
	return unicode.IsUpper(r) && tok != "I" && !inSet(timeWords, normWord(tok))
}

func isRecipient(recips []text.Token, t text.Token) bool {
	for _, r := range recips {
		if r.Span.Contains(t.Span) {
			return true
		}
	}
	return false
}
