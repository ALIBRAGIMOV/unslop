// Package clean previews, applies and replays character-level cleanup of
// pasted text. It only ever deletes a leading byte order mark, a soft
// hyphen or a zero width space, replaces a zero width space with one space,
// or removes a footer line the caller names. Every other byte, CRLF line
// endings included, stays as it was.
package clean

import (
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/ALIBRAGIMOV/unslop/internal/lock"
	"github.com/ALIBRAGIMOV/unslop/internal/protocol"
	"github.com/ALIBRAGIMOV/unslop/internal/text"
)

// The replacements an action may make.
const (
	deleteMark = ""
	spaceMark  = " "
)

// mark is one character or footer that a preview reports. A mark with no
// replacements is protected, and reason says why.
type mark struct {
	span   text.Span
	code   string
	r      rune // 0 for a footer
	afters []string
	hint   string
	reason string
}

func (m mark) allows(after string) bool { return slices.Contains(m.afters, after) }

// Preview returns a finding for every removable mark (level review, with
// ready-to-send actions) and every protected invisible character (level
// note, with the reason). The source is not changed.
func Preview(r protocol.Request) []protocol.Finding {
	marks := scan(r)
	out := make([]protocol.Finding, 0, len(marks))
	for _, m := range marks {
		out = append(out, m.finding(r.Source))
	}
	return out
}

// Removable counts the findings that offer an action.
func Removable(fs []protocol.Finding) int {
	n := 0
	for _, f := range fs {
		if len(f.Actions) > 0 {
			n++
		}
	}
	return n
}

func (m mark) finding(src string) protocol.Finding {
	f := protocol.Finding{
		Code: m.code, Level: protocol.LevelNote, Side: protocol.SideSource,
		Start: m.span.Start, End: m.span.End, Hint: m.hint, Reason: m.reason,
	}
	if m.r != 0 {
		f.Codepoint = text.Codepoint(m.r)
	}
	if len(m.afters) > 0 {
		f.Level = protocol.LevelReview
	}
	for _, after := range m.afters {
		name := "delete"
		if after == spaceMark {
			name = "space"
		}
		f.Actions = append(f.Actions, protocol.Action{Name: name, Edit: protocol.Edit{
			Start: m.span.Start, End: m.span.End, Before: src[m.span.Start:m.span.End], After: after,
		}})
	}
	return f
}

// Apply validates the request's edits against a fresh scan of the source
// and returns the cleaned text. Any rejected edit, a blank result or a
// broken lock returns no text and the blocking findings.
func Apply(r protocol.Request) (string, []protocol.Finding) {
	out, bad := replay(r)
	if len(bad) > 0 {
		return "", bad
	}
	if broken := lock.Check(r, out); len(broken) > 0 {
		return "", broken
	}
	return out, nil
}

// Check replays the edits and requires the candidate to equal the result
// byte for byte, so cleanup can never smuggle in a wording change.
func Check(r protocol.Request) []protocol.Finding {
	out, bad := replay(r)
	if len(bad) > 0 {
		return bad
	}
	var fs []protocol.Finding
	if out != r.Candidate {
		sp := difference(out, r.Candidate)
		fs = append(fs, protocol.Finding{
			Code: "clean_mismatch", Level: protocol.LevelBlock, Side: protocol.SideCandidate,
			Start: sp.Start, End: sp.End,
			Hint: "The candidate differs from the replayed edits. Cleanup may change only the selected marks.",
		})
	}
	return append(fs, lock.Check(r, r.Candidate)...)
}

// replay applies the edits in one forward pass after validating each one.
func replay(r protocol.Request) (string, []protocol.Finding) {
	src := r.Source
	marks := scan(r)
	var b strings.Builder
	var bad []protocol.Finding
	last := 0
	for i, e := range r.Edits {
		if f, ok := validate(src, e, i, last, marks); !ok {
			bad = append(bad, f)
			continue
		}
		b.WriteString(src[last:e.Start])
		b.WriteString(e.After)
		last = e.End
	}
	if len(bad) > 0 {
		return "", bad
	}
	b.WriteString(src[last:])
	out := b.String()
	if strings.TrimSpace(out) == "" {
		return "", []protocol.Finding{rejected("blank_result", text.Span{End: len(src)}, "The edits would leave no text.")}
	}
	return out, nil
}

func validate(src string, e protocol.Edit, i, prevEnd int, marks []mark) (protocol.Finding, bool) {
	clamped := text.Span{Start: min(max(e.Start, 0), len(src)), End: min(max(e.End, 0), len(src))}
	switch {
	case e.Start < 0 || e.End > len(src) || e.Start >= e.End:
		return rejected("edit_range", clamped, editHint(i, "is empty or outside the source")), false
	case !boundary(src, e.Start) || !boundary(src, e.End):
		return rejected("edit_range", clamped, editHint(i, "splits a character")), false
	case e.Start < prevEnd:
		return rejected("edit_order", clamped, editHint(i, "overlaps or comes before the previous edit")), false
	case src[e.Start:e.End] != e.Before:
		return rejected("edit_stale", clamped, editHint(i, "has a before value that does not match the source")), false
	}
	for _, m := range marks {
		if m.span == clamped {
			if m.allows(e.After) {
				return protocol.Finding{}, true
			}
			why := "is not an allowed replacement for this mark"
			if m.reason != "" {
				why = "touches a protected character: " + m.reason
			}
			return rejected("edit_not_allowed", clamped, editHint(i, why)), false
		}
	}
	return rejected("edit_not_allowed", clamped, editHint(i, "changes text that cleanup may not touch")), false
}

func editHint(i int, what string) string {
	return "edits[" + strconv.Itoa(i) + "] " + what + "."
}

func rejected(code string, sp text.Span, hint string) protocol.Finding {
	return protocol.Finding{Code: code, Level: protocol.LevelBlock, Side: protocol.SideSource, Start: sp.Start, End: sp.End, Hint: hint}
}

func boundary(s string, i int) bool {
	return i == len(s) || utf8.RuneStart(s[i])
}

// difference locates the first differing region of b against a, widened to
// whole runes.
func difference(a, b string) text.Span {
	p := 0
	for p < len(a) && p < len(b) && a[p] == b[p] {
		p++
	}
	s := 0
	for s < len(a)-p && s < len(b)-p && a[len(a)-1-s] == b[len(b)-1-s] {
		s++
	}
	start, end := p, len(b)-s
	for start > 0 && start < len(b) && !utf8.RuneStart(b[start]) {
		start--
	}
	for end < len(b) && !utf8.RuneStart(b[end]) {
		end++
	}
	return text.Span{Start: start, End: end}
}

func isLatinLetter(r rune) bool {
	return r >= 0 && unicode.IsLetter(r) && text.Script(r) == "Latin"
}
