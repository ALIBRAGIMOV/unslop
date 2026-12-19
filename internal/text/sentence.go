package text

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// Sentences splits s into trimmed sentence spans. A sentence ends at a
// semicolon; at '.', '!' or '?' followed by space, a closing quote or
// bracket, or the end of the text; and at a line break, unless the next line
// continues the sentence in lower case, as hard-wrapped prose does. A
// period inside "1.5" or "go.mod" does not end one.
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
		case '.', '!', '?':
			end := i + 1
			for end < len(s) && strings.IndexByte(`"')]’”`, s[end]) >= 0 {
				end++
			}
			if end == len(s) || isSpaceAt(s, end) {
				emit(end)
				start = end
				i = end - 1
			}
		}
	}
	emit(len(s))
	return out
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
	var out []Token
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
