package text

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// Break is the byte Parse writes into Prose, over markup, where a list item or
// another block starts: "- first" and "- second" are two sentences even when
// neither has a capital or a period.
const Break = '\v'

func isBlank(c byte) bool { return c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == Break }

// Sentences splits s into trimmed sentence spans. A sentence ends at a
// semicolon; at '.', '!' or '?' followed by space, a closing quote or
// bracket, or the end of the text; and at a line break, unless the next line
// continues the sentence in lower case, as hard-wrapped prose does. The bar
// between two table cells and Break, which marks the start of a Markdown
// block, always end one. A period inside "1.5" or "go.mod" does not, nor does
// the one in "Mr. Petrov".
func Sentences(s string) []Span {
	var out []Span
	start := 0
	emit := func(end int) {
		if sp := trimSpan(s, Span{start, end}); sp.End > sp.Start {
			out = append(out, sp)
		}
	}
	for i := 0; i < len(s); i++ {
		switch c := s[i]; c {
		case '\n':
			if !continues(s[i+1:]) {
				emit(i + 1)
				start = i + 1
			}
		case ';':
			emit(i + 1)
			start = i + 1
		case Break:
			emit(i)
			start = i + 1
		case '|':
			if (i == 0 || isBlank(s[i-1])) && (i+1 == len(s) || isBlank(s[i+1])) {
				emit(i)
				start = i + 1
			}
		case '.', '!', '?':
			end := i + 1
			for end < len(s) && strings.IndexByte(`"')]’”`, s[end]) >= 0 {
				end++
			}
			if end == len(s) || isSpaceAt(s, end) && (c != '.' || !abbreviates(s, i)) {
				emit(end)
				start = end
				i = end - 1
			}
		}
	}
	emit(len(s))
	return out
}

// shortForms end in a period that does not end a sentence. Those in
// numberedForms do so only before a number: "No. 7", but "The answer is no."
const (
	shortForms    = " mr mrs ms dr prof st vs e.g i.e fig pos approx incl dept tel ext "
	numberedForms = " no nos vol p pp ch sec art item "
)

// abbreviates reports that the period at s[i] ends a short form: "Mr. Petrov".
func abbreviates(s string, i int) bool {
	start := i
	for start > 0 && !isBlank(s[start-1]) && s[start-1] != '(' {
		start--
	}
	if i == start || i-start > 6 {
		return false
	}
	if s[start:i] == "ms" {
		return false // "180 ms." is a time; the title is "Ms."
	}
	w := " " + strings.ToLower(s[start:i]) + " "
	if strings.Contains(shortForms, w) {
		return true
	}
	next := strings.TrimLeft(s[i+1:], " ")
	return strings.Contains(numberedForms, w) && next != "" && next[0] >= '0' && next[0] <= '9'
}

// continues reports whether the next line goes on with the same sentence.
func continues(next string) bool {
	line := strings.TrimLeft(next, " \t")
	r, _ := utf8.DecodeRuneInString(line)
	return unicode.IsLower(r)
}

func isSpaceAt(s string, i int) bool {
	r, _ := utf8.DecodeRuneInString(s[i:])
	return unicode.IsSpace(r)
}

func trimSpan(s string, sp Span) Span {
	for sp.Start < sp.End {
		r, n := utf8.DecodeRuneInString(s[sp.Start:sp.End])
		if !unicode.IsSpace(r) {
			break
		}
		sp.Start += n
	}
	for sp.End > sp.Start {
		r, n := utf8.DecodeLastRuneInString(s[sp.Start:sp.End])
		if !unicode.IsSpace(r) {
			break
		}
		sp.End -= n
	}
	return sp
}

// Token is one word with its location. Text keeps the original case.
type Token struct {
	Text string
	Span Span
}

// Tokens returns the words inside sp. A word is a run of letters, marks,
// digits and underscores; an apostrophe or hyphen between two such runes
// stays inside it, so "don't", "today’s" and "co-wrote" are single words.
func Tokens(s string, sp Span) []Token {
	out := make([]Token, 0, (sp.End-sp.Start)/5+1) // English words average five letters with the space
	start := -1
	for i := sp.Start; i < sp.End; {
		r, n := utf8.DecodeRuneInString(s[i:sp.End])
		word := IsWordRune(r) || (start >= 0 && isJoiner(r) && i+n < sp.End && nextIsWord(s[i+n:sp.End]))
		switch {
		case word && start < 0:
			start = i
		case !word && start >= 0:
			out = append(out, Token{Text: s[start:i], Span: Span{start, i}})
			start = -1
		}
		i += n
	}
	if start >= 0 {
		out = append(out, Token{Text: s[start:sp.End], Span: Span{start, sp.End}})
	}
	return out
}

func isJoiner(r rune) bool { return r == '\'' || r == '’' || r == '-' }

func nextIsWord(s string) bool {
	r, _ := utf8.DecodeRuneInString(s)
	return IsWordRune(r)
}
