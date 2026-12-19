package text

import (
	"fmt"
	"unicode"
	"unicode/utf8"
)

// Invisible reports whether r is a character a reader cannot see: a Unicode
// format character (category Cf, such as U+200B, U+00AD, U+FEFF or a
// bidirectional control) or U+034F COMBINING GRAPHEME JOINER.
func Invisible(r rune) bool {
	return r == 0x034F || unicode.Is(unicode.Cf, r)
}

// Codepoint formats r as U+XXXX.
func Codepoint(r rune) string { return fmt.Sprintf("U+%04X", r) }

// Benign reports whether the invisible rune at s[i] does a job a reader
// relies on: a joiner inside an emoji sequence, a joiner or non-joiner
// between letters of one non-Latin script (Persian, Devanagari), a zero
// width space between letters of a script written without spaces (Thai),
// or tag characters of a subdivision flag.
func Benign(s string, i int) bool {
	r, n := utf8.DecodeRuneInString(s[i:])
	prev, next := Neighbours(s, Span{i, i + n})
	switch {
	case r == 0x200D && isEmoji(prev) && isEmoji(next):
		return true
	case r == 0x200C || r == 0x200D || r == 0x200B:
		return sameNonLatinScript(prev, next)
	case r >= 0xE0020 && r <= 0xE007F:
		return prev == 0x1F3F4 || (prev >= 0xE0020 && prev <= 0xE007F)
	}
	return false
}

// Neighbours returns the visible runes on each side of sp, skipping other
// invisible runes, or -1 at either end of s.
func Neighbours(s string, sp Span) (rune, rune) {
	prev, next := rune(-1), rune(-1)
	for i := sp.Start; i > 0; {
		r, n := utf8.DecodeLastRuneInString(s[:i])
		if !Invisible(r) {
			prev = r
			break
		}
		i -= n
	}
	for i := sp.End; i < len(s); {
		r, n := utf8.DecodeRuneInString(s[i:])
		if !Invisible(r) {
			next = r
			break
		}
		i += n
	}
	return prev, next
}

// isEmoji is a conservative test for runes that compose emoji sequences:
// pictographs, dingbats, skin tones, keycaps and the emoji presentation
// selector.
func isEmoji(r rune) bool {
	switch {
	case r >= 0x1F000 && r <= 0x1FAFF, r >= 0x2600 && r <= 0x27BF, r >= 0x2B00 && r <= 0x2BFF:
		return true
	}
	return r == 0xFE0F || r == 0x20E3 || r == 0x2764
}

// Script names the writing system of a letter or mark, or "" for anything
// else. Only scripts that matter for invisible characters are named.
func Script(r rune) string {
	if !unicode.IsLetter(r) && !unicode.IsMark(r) {
		return ""
	}
	for _, name := range []string{"Latin", "Arabic", "Hebrew", "Syriac", "Devanagari", "Bengali",
		"Gurmukhi", "Gujarati", "Oriya", "Tamil", "Telugu", "Kannada", "Malayalam", "Sinhala",
		"Thai", "Lao", "Tibetan", "Myanmar", "Khmer", "Han", "Hiragana", "Katakana", "Hangul",
		"Cyrillic", "Greek", "Armenian", "Georgian", "Ethiopic"} {
		if unicode.Is(unicode.Scripts[name], r) {
			return name
		}
	}
	return "Other"
}

func sameNonLatinScript(a, b rune) bool {
	sa := Script(a)
	return sa != "" && sa != "Latin" && sa == Script(b)
}
