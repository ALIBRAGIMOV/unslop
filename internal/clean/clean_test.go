package clean

import (
	"slices"
	"strings"
	"testing"

	"github.com/ALIBRAGIMOV/unslop/internal/protocol"
)

func req(src string) protocol.Request {
	return protocol.Request{Mode: protocol.ModeClean, Channel: protocol.ChannelMessage, Format: protocol.FormatPlain, Source: src}
}

func actions(f protocol.Finding) []string {
	var names []string
	for _, a := range f.Actions {
		names = append(names, a.Name)
	}
	return names
}

func TestPreview(t *testing.T) {
	cases := []struct {
		name, src string
		format    protocol.Format
		code      string
		actions   []string
		reason    string
	}{
		{"word", "to\u200bmorrow", protocol.FormatPlain, "zero_width_space", []string{"delete", "space"}, ""},
		{"two words", "New\u200bYork", protocol.FormatPlain, "zero_width_space", []string{"delete", "space"}, ""},
		{"stray", "Hello\u200b world", protocol.FormatPlain, "zero_width_space", []string{"delete"}, ""},
		{"edge", "Edge\u200b", protocol.FormatPlain, "zero_width_space", []string{"delete"}, ""},
		{"soft hyphen", "co\u00adoperate", protocol.FormatPlain, "soft_hyphen", []string{"delete"}, ""},
		{"bom", "\ufeffHello", protocol.FormatPlain, "bom", []string{"delete"}, ""},
		{"interior bom", "a\ufeffb", protocol.FormatPlain, "invisible", nil, "joiner"},
		{"number", "1 \u200b2", protocol.FormatPlain, "zero_width_space", []string{"delete"}, ""},
		{"digits", "1\u200b2", protocol.FormatPlain, "zero_width_space", nil, "identifier"},
		{"identifier", "foo_\u200bbar", protocol.FormatPlain, "zero_width_space", nil, "identifier"},
		{"url", "Go to https://ex.org/to\u200bday now", protocol.FormatPlain, "zero_width_space", nil, "URL"},
		{"email", "ana\u200b@ex.org", protocol.FormatPlain, "zero_width_space", nil, "identifier"},
		{"quote", `She said "to` + "\u200b" + `morrow" twice`, protocol.FormatPlain, "zero_width_space", nil, "quoted"},
		{"curly quote", "She said “to\u200bmorrow” twice", protocol.FormatPlain, "zero_width_space", nil, "quoted"},
		{"blockquote", "> to\u200bmorrow", protocol.FormatPlain, "zero_width_space", nil, "quoted"},
		{"code span", "Run `to\u200bday` now", protocol.FormatMarkdown, "zero_width_space", nil, "Markdown"},
		{"other script", "ไทย\u200b x", protocol.FormatPlain, "zero_width_space", nil, "script"},
		{"soft hyphen alone", "a \u00ad b", protocol.FormatPlain, "soft_hyphen", nil, "soft hyphen"},
		{"bidi", "Hi\u202e there", protocol.FormatPlain, "invisible", nil, "bidirectional"},
		{"word joiner", "A\u2060B", protocol.FormatPlain, "invisible", nil, "joiner"},
	}
	for _, c := range cases {
		r := req(c.src)
		r.Format = c.format
		fs := Preview(r)
		if len(fs) != 1 {
			t.Errorf("%s: Preview(%q) = %v, want one finding", c.name, c.src, fs)
			continue
		}
		f := fs[0]
		if f.Code != c.code || !slices.Equal(actions(f), c.actions) || !strings.Contains(f.Reason, c.reason) {
			t.Errorf("%s: finding = %s %v reason %q; want %s %v reason containing %q", c.name, f.Code, actions(f), f.Reason, c.code, c.actions, c.reason)
		}
		wantLevel := protocol.LevelNote
		if len(c.actions) > 0 {
			wantLevel = protocol.LevelReview
		}
		if f.Level != wantLevel || f.Codepoint == "" || f.Hint == "" {
			t.Errorf("%s: level %s codepoint %q hint %q; want %s with codepoint and hint", c.name, f.Level, f.Codepoint, f.Hint, wantLevel)
		}
		for _, a := range f.Actions {
			if a.Edit.Start != f.Start || a.Edit.End != f.End || a.Edit.Before != c.src[f.Start:f.End] {
				t.Errorf("%s: action %+v does not edit the finding's span", c.name, a)
			}
		}
	}
}

func TestPreviewLeavesLegitimateMarksAlone(t *testing.T) {
	for _, src := range []string{"👩\u200d💻 pairing", "می\u200cروم", "ภาษา\u200bไทย", "plain text"} {
		if fs := Preview(req(src)); len(fs) != 0 {
			t.Errorf("Preview(%q) = %v, want nothing", src, fs)
		}
	}
	locked := req("Keep to\u200bmorrow and Go\u200bLang")
	locked.Keep = []string{"to\u200bmorrow"}
	for _, f := range Preview(locked) {
		if f.Start == 8 && (len(f.Actions) > 0 || !strings.Contains(f.Reason, "keep")) {
			t.Errorf("a keep lock must protect its marks: %+v", f)
		}
	}
	termLocked := req("I use Go\u200b Go")
	termLocked.Terms = []string{"Go"}
	if fs := Preview(termLocked); len(fs) != 1 || len(fs[0].Actions) != 1 {
		t.Errorf("a mark next to a term is still removable: %v", fs)
	}
}

func TestFooter(t *testing.T) {
	cases := []struct {
		src, footer, code string
		start, end        int
		removable         bool
	}{
		{"Hi\nSent from my phone", "Sent from my phone", "footer", 2, 21, true},
		{"Hi\r\nSent from my phone\r\n", "Sent from my phone", "footer", 2, 22, true},
		{"Sent from my phone", "Sent from my phone", "footer", 0, 18, false},
		{"Sent from my phone, he wrote.\nBye", "Sent from my phone", "footer_not_found", 0, 0, false},
	}
	for _, c := range cases {
		r := req(c.src)
		r.Footer = c.footer
		fs := Preview(r)
		f := fs[len(fs)-1]
		if f.Code != c.code || f.Start != c.start || f.End != c.end || (len(f.Actions) > 0) != c.removable {
			t.Errorf("footer in %q = %s [%d,%d) actions %v; want %s [%d,%d) removable %v", c.src, f.Code, f.Start, f.End, actions(f), c.code, c.start, c.end, c.removable)
		}
	}
}

func TestApply(t *testing.T) {
	src := "Thanks,\r\nSee you to\u200bmorrow in New\u200bYork.\r\nSent from my phone\r\n"
	r := req(src)
	r.Footer = "Sent from my phone"
	var edits []protocol.Edit
	for _, f := range Preview(r) {
		a := f.Actions[0]
		if f.Codepoint == "U+200B" && strings.HasPrefix(src[f.End:], "York") {
			a = f.Actions[1]
		}
		edits = append(edits, a.Edit)
	}
	slices.SortFunc(edits, func(a, b protocol.Edit) int { return a.Start - b.Start })
	r.Edits = edits
	got, fs := Apply(r)
	if want := "Thanks,\r\nSee you tomorrow in New York.\r\n"; got != want || len(fs) != 0 {
		t.Fatalf("Apply = %q, %v; want %q", got, fs, want)
	}
	again := req(got)
	if fs := Preview(again); len(fs) != 0 {
		t.Errorf("a second preview proposes %v, want nothing", fs)
	}
	r.Candidate = got
	if fs := Check(r); len(fs) != 0 {
		t.Errorf("Check of the applied result = %v, want nothing", fs)
	}
}

func TestApplyRejects(t *testing.T) {
	src := "a\u200bb c\u200bd 👩\u200d💻"
	zwj := strings.Index(src, "\u200d")
	cases := map[string]struct {
		edits []protocol.Edit
		code  string
	}{
		"empty range":   {[]protocol.Edit{{Start: 1, End: 1}}, "edit_range"},
		"past the end":  {[]protocol.Edit{{Start: 1, End: 999, Before: "x"}}, "edit_range"},
		"negative":      {[]protocol.Edit{{Start: -1, End: 1, Before: "a"}}, "edit_range"},
		"split rune":    {[]protocol.Edit{{Start: 2, End: 4, Before: "\x80\x8b"}}, "edit_range"},
		"out of order":  {[]protocol.Edit{{Start: 7, End: 10, Before: "\u200b", After: ""}, {Start: 1, End: 4, Before: "\u200b", After: ""}}, "edit_order"},
		"overlap":       {[]protocol.Edit{{Start: 1, End: 4, Before: "\u200b", After: ""}, {Start: 1, End: 4, Before: "\u200b", After: ""}}, "edit_order"},
		"stale":         {[]protocol.Edit{{Start: 1, End: 4, Before: "x", After: ""}}, "edit_stale"},
		"other text":    {[]protocol.Edit{{Start: 0, End: 1, Before: "a", After: ""}}, "edit_not_allowed"},
		"wrong after":   {[]protocol.Edit{{Start: 1, End: 4, Before: "\u200b", After: "-"}}, "edit_not_allowed"},
		"protected zwj": {[]protocol.Edit{{Start: zwj, End: zwj + 3, Before: "\u200d", After: ""}}, "edit_not_allowed"},
	}
	for name, c := range cases {
		r := req(src)
		r.Edits = c.edits
		got, fs := Apply(r)
		if got != "" || len(fs) == 0 || fs[len(fs)-1].Code != c.code || fs[len(fs)-1].Level != protocol.LevelBlock {
			t.Errorf("%s: Apply = %q, %v; want no text and %s", name, got, fs, c.code)
		}
	}
}

func TestApplyEnforcesLocksAndBlankResult(t *testing.T) {
	r := req("Acme\u200b")
	r.Exclude = []string{"acme"}
	r.Edits = []protocol.Edit{{Start: 4, End: 7, Before: "\u200b", After: ""}}
	if got, fs := Apply(r); got != "" || len(fs) != 1 || fs[0].Code != "excluded" {
		t.Errorf("Apply with an exclusion still present = %q, %v; want excluded", got, fs)
	}
	blank := req(" \u200b ")
	blank.Edits = []protocol.Edit{{Start: 1, End: 4, Before: "\u200b", After: ""}}
	if got, fs := Apply(blank); got != "" || len(fs) != 1 || fs[0].Code != "blank_result" {
		t.Errorf("Apply leaving only spaces = %q, %v; want blank_result", got, fs)
	}
}

func TestCheckMismatch(t *testing.T) {
	r := req("See you to\u200bmorrow.")
	r.Edits = []protocol.Edit{{Start: 10, End: 13, Before: "\u200b", After: ""}}
	cases := map[string][2]int{
		"See you tomorrow!":   {16, 17},
		"See you tomorrow":    {16, 16},
		"See you tomorrows.":  {16, 17},
		"See you tomorrow..":  {17, 18},
		"See you, tomorrow.":  {7, 8},
		"See you tomorrow ✓.": {16, 20},
	}
	for cand, want := range cases {
		r.Candidate = cand
		fs := Check(r)
		if len(fs) != 1 || fs[0].Code != "clean_mismatch" || fs[0].Start != want[0] || fs[0].End != want[1] {
			t.Errorf("Check(%q) = %v, want clean_mismatch [%d,%d)", cand, fs, want[0], want[1])
		}
	}
	r.Edits = []protocol.Edit{{Start: 0, End: 1, Before: "S", After: ""}}
	r.Candidate = "ee you to\u200bmorrow."
	if fs := Check(r); len(fs) != 1 || fs[0].Code != "edit_not_allowed" {
		t.Errorf("Check with an invalid edit = %v, want edit_not_allowed", fs)
	}
}

// FuzzApply: whatever edits are accepted, the result differs from the
// source only by the allowed operations.
func FuzzApply(f *testing.F) {
	f.Add("to\u200bmorrow and New\u200bYork", 2, 5, true)
	f.Add("\ufeffco\u00adoperate", 0, 3, false)
	f.Fuzz(func(t *testing.T, src string, start, end int, space bool) {
		if !strings.Contains(src, "\u200b") && !strings.Contains(src, "\u00ad") && !strings.HasPrefix(src, "\ufeff") {
			return
		}
		r := req(src)
		after := ""
		if space {
			after = " "
		}
		before := ""
		if start >= 0 && end <= len(src) && start <= end {
			before = src[start:end]
		}
		r.Edits = []protocol.Edit{{Start: start, End: end, Before: before, After: after}}
		got, fs := Apply(r)
		if len(fs) > 0 {
			return
		}
		removed := src[start:end]
		if removed != "\u200b" && removed != "\u00ad" && removed != "\ufeff" {
			t.Fatalf("Apply accepted removal of %q", removed)
		}
		if got != src[:start]+after+src[end:] {
			t.Fatalf("Apply = %q, want only [%d,%d) replaced", got, start, end)
		}
	})
}
