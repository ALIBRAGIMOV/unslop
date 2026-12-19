// Package text indexes immutable text: byte spans, protected regions,
// sentences, tokens and invisible characters. Every offset is a half-open
// UTF-8 byte range into the original string.
package text

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// Span is a half-open byte range [Start, End).
type Span struct {
	Start, End int
}

// Contains reports whether o lies inside s.
func (s Span) Contains(o Span) bool { return o.Start >= s.Start && o.End <= s.End }

// Overlaps reports whether s and o share at least one byte.
func (s Span) Overlaps(o Span) bool { return s.Start < o.End && o.Start < s.End }

// Folded is a case-folded copy of a string that remembers, for each folded
// byte, where its rune started in the original. Fold once, then Find many
// patterns.
type Folded struct {
	text   string
	origin []int // len(text)+1 entries
}

// foldRune maps r to the smallest rune of its simple case-folding orbit, so
// two runes fold together exactly when strings.EqualFold says they match.
func foldRune(r rune) rune {
	low := r
	for f := unicode.SimpleFold(r); f != r; f = unicode.SimpleFold(f) {
		low = min(low, f)
	}
	return low
}

// Fold prepares s for case-insensitive search.
func Fold(s string) Folded {
	var b strings.Builder
	b.Grow(len(s))
	origin := make([]int, 0, len(s)+1)
	for i, r := range s {
		n, _ := b.WriteRune(foldRune(r))
		for range n {
			origin = append(origin, i)
		}
	}
	origin = append(origin, len(s))
	return Folded{text: b.String(), origin: origin}
}

// FindFold returns the non-overlapping case-insensitive matches of pat in s,
// located in s. Matching follows strings.EqualFold, so offsets stay exact
// even where folding changes a rune's byte length.
func FindFold(s, pat string) []Span {
	return Fold(s).Find(pat)
}

// Find returns the non-overlapping case-insensitive matches of pat.
func (fs Folded) Find(pat string) []Span {
	if pat == "" {
		return nil
	}
	return fs.FindFolded(Fold(pat).text)
}

// FindFolded is Find for a pattern that is already folded as Fold folds it,
// which turns ASCII letters to upper case, so a constant pattern costs
// nothing to prepare.
func (fs Folded) FindFolded(fp string) []Span {
	if fp == "" {
		return nil
	}
	var out []Span
	for at := 0; ; {
		i := strings.Index(fs.text[at:], fp)
		if i < 0 {
			return out
		}
		start, end := at+i, at+i+len(fp)
		out = append(out, Span{fs.origin[start], fs.origin[end]})
		at = end
	}
}

// IsWordRune reports whether r continues a word for term boundaries:
// Unicode letters, marks, digits and the underscore.
func IsWordRune(r rune) bool {
	return r == '_' || unicode.IsLetter(r) || unicode.IsMark(r) || unicode.IsDigit(r)
}

// FindTerm returns the case-sensitive occurrences of term in s that are not
// directly preceded or followed by a word rune, so "Go" never matches
// inside "Google".
func FindTerm(s, term string) []Span {
	if term == "" {
		return nil
	}
	var out []Span
	for at := 0; ; {
		i := strings.Index(s[at:], term)
		if i < 0 {
			return out
		}
		start, end := at+i, at+i+len(term)
		before, _ := utf8.DecodeLastRuneInString(s[:start])
		after, _ := utf8.DecodeRuneInString(s[end:])
		if (start == 0 || !IsWordRune(before)) && (end == len(s) || !IsWordRune(after)) {
			out = append(out, Span{start, end})
		}
		_, size := utf8.DecodeRuneInString(s[start:])
		at = start + size
	}
}

// WordStarts returns the byte offset of each whitespace-separated word, as
// strings.Fields counts them.
func WordStarts(s string) []int {
	var starts []int
	inWord := false
	for i, r := range s {
		space := unicode.IsSpace(r)
		if !space && !inWord {
			starts = append(starts, i)
		}
		inWord = !space
	}
	return starts
}

// Quotes returns the text inside paired double quotes, straight or curly,
// that open and close on one line.
func Quotes(s string) []Span {
	var out []Span
	at := 0
	for line := range strings.Lines(s) {
		out = append(out, quotePairs(line, at, `"`, `"`)...)
		out = append(out, quotePairs(line, at, "“", "”")...)
		at += len(line)
	}
	return out
}

func quotePairs(line string, base int, open, closing string) []Span {
	var out []Span
	for at := 0; ; {
		i := strings.Index(line[at:], open)
		if i < 0 {
			return out
		}
		start := at + i + len(open)
		j := strings.Index(line[start:], closing)
		if j < 0 {
			return out
		}
		out = append(out, Span{Start: base + start, End: base + start + j})
		at = start + j + len(closing)
	}
}
