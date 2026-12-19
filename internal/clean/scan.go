package clean

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/ALIBRAGIMOV/unslop/internal/protocol"
	"github.com/ALIBRAGIMOV/unslop/internal/text"
)

// region is a stretch of source that cleanup must not touch.
type region struct {
	span   text.Span
	reason string
}

// scan finds every mark in the source, in order.
func scan(r protocol.Request) []mark {
	src := r.Source
	regions := protectedRegions(r)
	var marks []mark
	for i, c := range src {
		if !text.Invisible(c) {
			continue
		}
		sp := text.Span{Start: i, End: i + utf8.RuneLen(c)}
		switch {
		case c == 0xFEFF && i == 0:
			marks = append(marks, mark{span: sp, code: "bom", r: c, afters: []string{deleteMark},
				hint: "A byte order mark at the start of pasted text has no meaning here."})
		case text.Benign(src, i):
			// A joiner in an emoji or a break in Thai is doing its job.
		case c == 0x200B || c == 0x00AD:
			marks = append(marks, classify(src, sp, c, regions))
		default:
			marks = append(marks, mark{span: sp, code: "invisible", r: c, hint: "An invisible control character.",
				reason: controlReason(c)})
		}
	}
	if r.Footer != "" {
		marks = append(marks, footerMark(src, r.Footer))
	}
	return marks
}

// classify decides what may happen to a zero width space or soft hyphen.
func classify(src string, sp text.Span, c rune, regions []region) mark {
	m := mark{span: sp, code: "zero_width_space", r: c}
	if c == 0x00AD {
		m.code = "soft_hyphen"
	}
	if reason := protectedBy(regions, sp); reason != "" {
		m.reason = reason
		m.hint = "Protected, so it stays."
		return m
	}
	prev, next := text.Neighbours(src, sp)
	// Inside a token, a mark may split code or an address. Next to a space or
	// an edge, deleting it can never join two tokens.
	if interior(prev, next) && identifier(tokenCore(src, sp)) {
		m.reason = "inside an identifier"
		m.hint = "Protected, so it stays."
		return m
	}
	latin := isLatinLetter(prev) && isLatinLetter(next)
	switch {
	case latin && c == 0x00AD:
		m.afters = []string{deleteMark}
		m.hint = "A soft hyphen inside a word. Deleting it keeps the word."
	case latin && unicode.IsLower(prev) && unicode.IsUpper(next):
		m.afters = []string{deleteMark, spaceMark}
		m.hint = "Deleting it joins two words. If they are separate words, as in New York, replace it with a space."
	case latin:
		m.afters = []string{deleteMark, spaceMark}
		m.hint = "Deleting it restores the word."
	case c == 0x00AD:
		m.reason = "a soft hyphen outside a Latin word"
		m.hint = "Unusual position, so it stays. Check it by hand."
	case nonLatin(prev) || nonLatin(next):
		m.reason = "a word boundary in a script other than Latin"
		m.hint = "Some scripts use this character to mark word breaks, so it stays."
	case unicode.IsDigit(prev) && unicode.IsDigit(next):
		m.reason = "inside a number"
		m.hint = "Deleting it would join digits, so it stays."
	default:
		m.afters = []string{deleteMark}
		m.hint = "A stray zero width space next to a space, punctuation or an edge."
	}
	return m
}

// nonLatin reports a neighbour that is a letter or mark of another script.
// An absent neighbour is -1.
func nonLatin(r rune) bool {
	if r < 0 {
		return false
	}
	s := text.Script(r)
	return s != "" && s != "Latin"
}

func controlReason(c rune) string {
	switch {
	case c >= 0x202A && c <= 0x202E, c >= 0x2066 && c <= 0x2069, c == 0x200E, c == 0x200F, c == 0x061C:
		return "a bidirectional control can reorder what a reader sees; inspect it"
	case c == 0x200C || c == 0x200D || c == 0x2060 || c == 0xFEFF || c == 0x034F:
		return "a joiner or word joiner outside the place it normally belongs; inspect it"
	}
	return "an invisible format character; inspect it"
}

// protectedRegions covers addresses, code, markup, quotes, quoted lines and
// the caller's locks.
func protectedRegions(r protocol.Request) []region {
	src := r.Source
	var out []region
	doc := text.Parse(src, r.Format == protocol.FormatMarkdown)
	why := "inside a URL or e-mail address"
	if r.Format == protocol.FormatMarkdown {
		why = "inside Markdown syntax, code, a link destination or HTML"
	}
	for i := 0; i < len(src); i++ {
		if doc.Prose[i] != src[i] {
			j := i
			for j < len(src) && doc.Prose[j] != src[j] {
				j++
			}
			out = append(out, region{text.Span{Start: i, End: j}, why})
			i = j
		}
	}
	for _, sp := range quoted(src) {
		out = append(out, region{sp, "inside quoted material"})
	}
	for _, k := range r.Keep {
		for at := 0; ; {
			i := strings.Index(src[at:], k)
			if i < 0 {
				break
			}
			out = append(out, region{text.Span{Start: at + i, End: at + i + len(k)}, "inside a keep lock"})
			at += i + len(k)
		}
	}
	for _, t := range r.Terms {
		for _, sp := range text.FindTerm(src, t) {
			out = append(out, region{sp, "inside a term lock"})
		}
	}
	return out
}

func protectedBy(regions []region, sp text.Span) string {
	for _, g := range regions {
		if g.span.Overlaps(sp) {
			return g.reason
		}
	}
	return ""
}

// quoted finds text inside paired double quotes on one line, and whole
// lines that start with '>'.
func quoted(src string) []text.Span {
	var out []text.Span
	at := 0
	for line := range strings.Lines(src) {
		if strings.HasPrefix(strings.TrimLeft(line, " \t"), ">") {
			out = append(out, text.Span{Start: at, End: at + len(line)})
		}
		out = append(out, quotePairs(line, at, `"`, `"`)...)
		out = append(out, quotePairs(line, at, "“", "”")...)
		at += len(line)
	}
	return out
}

func quotePairs(line string, base int, open, closing string) []text.Span {
	var out []text.Span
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
		out = append(out, text.Span{Start: base + start, End: base + start + j})
		at = start + j + len(closing)
	}
}

// tokenCore is the whitespace-delimited token around sp without the
// punctuation that surrounds it.
func tokenCore(src string, sp text.Span) string {
	start, end := sp.Start, sp.End
	for start > 0 {
		r, n := utf8.DecodeLastRuneInString(src[:start])
		if unicode.IsSpace(r) {
			break
		}
		start -= n
	}
	for end < len(src) {
		r, n := utf8.DecodeRuneInString(src[end:])
		if unicode.IsSpace(r) {
			break
		}
		end += n
	}
	return strings.TrimFunc(src[start:end], func(r rune) bool {
		return unicode.IsPunct(r) && r != '_' || unicode.IsSymbol(r)
	})
}

func interior(prev, next rune) bool {
	return prev >= 0 && next >= 0 && !unicode.IsSpace(prev) && !unicode.IsSpace(next)
}

// identifier reports whether a token looks like code, a path or an address
// rather than a word.
func identifier(core string) bool {
	return strings.ContainsAny(core, "0123456789_/\\.:@#=&")
}

// footerMark removes the named footer when it is the final line, together
// with the line break before it.
func footerMark(src, footer string) mark {
	end := len(src)
	switch {
	case strings.HasSuffix(src, "\r\n"):
		end -= 2
	case strings.HasSuffix(src, "\n"):
		end--
	}
	lineStart := strings.LastIndexByte(src[:end], '\n') + 1
	m := mark{code: "footer", span: text.Span{Start: lineStart, End: end}}
	switch {
	case src[lineStart:end] != footer:
		m.code = "footer_not_found"
		m.span = text.Span{}
		m.reason = "the footer is not the final line"
		m.hint = "Only a footer that stands alone as the final line is removed. The text stays as it is."
	case lineStart == 0:
		m.reason = "the footer is the whole text"
		m.hint = "Removing it would leave nothing."
	default:
		m.span.Start = lineStart - 1
		if m.span.Start > 0 && src[m.span.Start-1] == '\r' {
			m.span.Start--
		}
		m.afters = []string{deleteMark}
		m.hint = "The named footer is the final line. Deleting it also removes the line break before it."
	}
	return m
}
