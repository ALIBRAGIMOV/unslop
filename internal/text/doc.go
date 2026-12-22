package text

import (
	"regexp"
	"strings"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	gmtext "github.com/yuin/goldmark/text"
)

// Doc is a parsed source or candidate. Prose has the same length as the
// original: bytes that are not editable prose (markup, code, link
// destinations, raw HTML, bare URLs and e-mail addresses) are replaced by
// spaces, or by Break in front of a block, and line breaks are kept, so every
// offset found in Prose is an offset in the original.
type Doc struct {
	Prose string
	Code  []Item // inline code spans and code blocks (Markdown only)
	Links []Link // links, images, autolinks, bare URLs and e-mail addresses
	HTML  []Span // raw HTML, whose links this package cannot protect
}

// Item is a protected literal and where it sits.
type Item struct {
	Span Span
	Text string
}

// Link binds a visible label to its destination. Span locates the label,
// or the address itself when the link has no separate label.
type Link struct {
	Label string
	Dest  string
	Span  Span
}

var (
	urlPattern   = regexp.MustCompile(`(?i)\b(?:https?://|www\.)[^\s<>"'` + "`" + `]+`)
	emailPattern = regexp.MustCompile(`[A-Za-z0-9._%+\-]+@[A-Za-z0-9\-]+(?:\.[A-Za-z0-9\-]+)*\.[A-Za-z]{2,}`)
)

// Parse indexes s as Markdown or as plain text.
func Parse(s string, markdown bool) Doc {
	if markdown {
		return parseMarkdown(s)
	}
	return parsePlain(s)
}

func parsePlain(s string) Doc {
	prose := []byte(s)
	var links []Link
	for _, sp := range Addresses(s) {
		links = append(links, Link{Dest: s[sp.Start:sp.End], Span: sp})
		blank(prose, sp)
	}
	return Doc{Prose: string(prose), Links: links}
}

// Addresses locates bare URLs and e-mail addresses in plain text. Trailing
// sentence punctuation and an unbalanced closing bracket stay outside.
func Addresses(s string) []Span {
	var out []Span
	for _, m := range urlPattern.FindAllStringIndex(s, -1) {
		out = append(out, Span{m[0], m[0] + trimURL(s[m[0]:m[1]])})
	}
	for _, m := range emailPattern.FindAllStringIndex(s, -1) {
		sp := Span{m[0], m[1]}
		if !overlapsAny(out, sp) {
			out = append(out, sp)
		}
	}
	return out
}

func trimURL(u string) int {
	for len(u) > 0 {
		last := u[len(u)-1]
		switch {
		case strings.IndexByte(".,;:!?'\"", last) >= 0:
			u = u[:len(u)-1]
		case last == ')' && strings.Count(u, "(") < strings.Count(u, ")"):
			u = u[:len(u)-1]
		case last == ']' && strings.Count(u, "[") < strings.Count(u, "]"):
			u = u[:len(u)-1]
		default:
			return len(u)
		}
	}
	return 0
}

func overlapsAny(spans []Span, sp Span) bool {
	for _, o := range spans {
		if o.Overlaps(sp) {
			return true
		}
	}
	return false
}

// blank replaces the bytes of sp with spaces, keeping line breaks.
func blank(b []byte, sp Span) {
	for i := sp.Start; i < sp.End; i++ {
		if b[i] != '\n' && b[i] != '\r' {
			b[i] = ' '
		}
	}
}

// markdownDoc collects a Doc while walking a goldmark tree.
type markdownDoc struct {
	src    string
	keep   []bool // bytes that are prose
	blocks []int  // where the text of each block starts
	cursor int    // end of the last located node, for address lookups
	doc    Doc
}

func parseMarkdown(s string) Doc {
	src := []byte(s)
	root := goldmark.New(goldmark.WithExtensions(extension.Linkify)).Parser().Parse(gmtext.NewReader(src))
	m := &markdownDoc{src: s, keep: make([]bool, len(s))}
	m.walk(root)
	prose := []byte(s)
	for i, k := range m.keep {
		if !k {
			blank(prose, Span{i, i + 1})
		}
	}
	for _, at := range m.blocks {
		if at > 0 && !m.keep[at-1] && prose[at-1] == ' ' {
			prose[at-1] = Break
		}
	}
	m.doc.Prose = string(prose)
	return m.doc
}

func (m *markdownDoc) walk(n ast.Node) {
	if !m.visit(n) {
		return
	}
	for c := n.FirstChild(); c != nil; c = c.NextSibling() {
		m.walk(c)
	}
}

// visit records n and reports whether its children are prose to visit.
func (m *markdownDoc) visit(n ast.Node) bool {
	switch n := n.(type) {
	case *ast.Paragraph, *ast.TextBlock, *ast.Heading:
		if n.Lines().Len() > 0 {
			m.blocks = append(m.blocks, n.Lines().At(0).Start)
		}
	case *ast.Text:
		m.keepSpan(Span{n.Segment.Start, n.Segment.Stop})
	case *ast.CodeSpan:
		m.addCode(textSpan(n))
		return false
	case *ast.FencedCodeBlock:
		if sp := linesSpan(n.Lines()); proseFence(string(n.Language([]byte(m.src))), m.src[sp.Start:sp.End]) {
			m.keepSpan(sp)
		} else {
			m.addCode(sp)
		}
		return false
	case *ast.CodeBlock:
		m.addCode(linesSpan(n.Lines()))
		return false
	case *ast.HTMLBlock:
		sp := linesSpan(n.Lines())
		if n.HasClosure() {
			sp.End = max(sp.End, n.ClosureLine.Stop)
		}
		m.addHTML(sp)
		return false
	case *ast.RawHTML:
		m.addHTML(linesSpan(n.Segments))
		return false
	case *ast.AutoLink:
		label := string(n.Label([]byte(m.src)))
		m.doc.Links = append(m.doc.Links, Link{Label: label, Dest: label, Span: m.locate(label)})
		return false
	case *ast.Link:
		m.addLink(n, string(n.Destination))
	case *ast.Image:
		m.addLink(n, string(n.Destination))
	}
	return true
}

// proseFence reports a fenced block that holds a message and not code: hosts
// often fence a text so the user can copy it, and its facts need the same
// check as any other. It must have no language, or a text one, read as
// sentences, and hold almost nothing but words.
func proseFence(lang, s string) bool {
	switch strings.ToLower(lang) {
	case "", "text", "txt", "markdown", "md", "email", "plain", "plaintext":
	default:
		return false
	}
	words, odd, ended := len(strings.Fields(s)), 0, false
	for i, r := range s {
		switch {
		case strings.ContainsRune("{}<>=|\\$;~^`_/*+", r):
			odd++
		case strings.ContainsRune(".!?", r) && (i+1 == len(s) || isBlank(s[i+1])):
			ended = true
		}
	}
	return ended && words >= minProseWords && odd*minProseWords <= words
}

// minProseWords is the length from which a fenced block can be a message, and
// the number of words it needs for each sign that belongs to code.
const minProseWords = 12

func (m *markdownDoc) keepSpan(sp Span) {
	for i := sp.Start; i < sp.End && i < len(m.keep); i++ {
		m.keep[i] = true
	}
	m.cursor = max(m.cursor, sp.End)
}

func (m *markdownDoc) addCode(sp Span) {
	if sp.End <= sp.Start {
		return
	}
	m.doc.Code = append(m.doc.Code, Item{Span: sp, Text: m.src[sp.Start:sp.End]})
	m.cursor = max(m.cursor, sp.End)
}

func (m *markdownDoc) addHTML(sp Span) {
	if sp.End <= sp.Start {
		return
	}
	m.doc.HTML = append(m.doc.HTML, sp)
	m.cursor = max(m.cursor, sp.End)
}

func (m *markdownDoc) addLink(n ast.Node, dest string) {
	sp := textSpan(n)
	if sp.End <= sp.Start {
		sp = m.locate(dest)
	}
	m.doc.Links = append(m.doc.Links, Link{Label: m.src[sp.Start:sp.End], Dest: dest, Span: sp})
}

// locate finds the next occurrence of s after the last located node. The
// walk visits nodes in document order, so the next occurrence is this one.
func (m *markdownDoc) locate(s string) Span {
	if i := strings.Index(m.src[m.cursor:], s); i >= 0 && s != "" {
		sp := Span{m.cursor + i, m.cursor + i + len(s)}
		m.cursor = sp.End
		return sp
	}
	return Span{m.cursor, m.cursor}
}

// textSpan covers the text segments under n.
func textSpan(n ast.Node) Span {
	sp := Span{-1, -1}
	var visit func(ast.Node)
	visit = func(c ast.Node) {
		if t, ok := c.(*ast.Text); ok {
			if sp.Start < 0 {
				sp.Start = t.Segment.Start
			}
			sp.End = t.Segment.Stop
		}
		for k := c.FirstChild(); k != nil; k = k.NextSibling() {
			visit(k)
		}
	}
	visit(n)
	if sp.Start < 0 {
		return Span{}
	}
	return sp
}

func linesSpan(lines *gmtext.Segments) Span {
	if lines == nil || lines.Len() == 0 {
		return Span{}
	}
	return Span{lines.At(0).Start, lines.At(lines.Len() - 1).Stop}
}
