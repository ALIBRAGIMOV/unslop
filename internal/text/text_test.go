package text

import (
	"slices"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestFindFold(t *testing.T) {
	cases := []struct {
		s, pat string
		want   []Span
	}{
		{"Ping ACME and acme.", "Acme", []Span{{5, 9}, {14, 18}}},
		{"200 \u212A", "k", []Span{{4, 7}}}, // Kelvin sign folds to k
		{"aaa", "aa", []Span{{0, 2}}},
		{"none", "x", nil},
		{"x", "", nil},
		{"Straße STRASSE", "straße", []Span{{0, 7}}}, // simple folding only
	}
	for _, c := range cases {
		if got := FindFold(c.s, c.pat); !slices.Equal(got, c.want) {
			t.Errorf("FindFold(%q, %q) = %v, want %v", c.s, c.pat, got, c.want)
		}
	}
}

func FuzzFindFold(f *testing.F) {
	f.Add("Ping ACME and acme.", "Acme")
	f.Add("ǅemal ǆ", "Ǆ")
	f.Fuzz(func(t *testing.T, s, pat string) {
		if !utf8.ValidString(s) || !utf8.ValidString(pat) {
			return
		}
		last := 0
		for _, sp := range FindFold(s, pat) {
			if sp.Start < last || sp.End > len(s) || !strings.EqualFold(s[sp.Start:sp.End], pat) {
				t.Fatalf("FindFold(%q, %q) span %v = %q, not an ordered case-insensitive match", s, pat, sp, s[sp.Start:sp.End])
			}
			last = sp.End
		}
	})
}

func TestFindTerm(t *testing.T) {
	cases := []struct {
		s, term string
		want    []Span
	}{
		{"I use Go.", "Go", []Span{{6, 8}}},
		{"I use Google.", "Go", nil},
		{"Go_lang Go", "Go", []Span{{8, 10}}},
		{"C++20 and C++", "C++", []Span{{10, 13}}},
		{"éGo Go", "Go", []Span{{5, 7}}},
		{"go Go", "Go", []Span{{3, 5}}},
		{"x", "", nil},
	}
	for _, c := range cases {
		if got := FindTerm(c.s, c.term); !slices.Equal(got, c.want) {
			t.Errorf("FindTerm(%q, %q) = %v, want %v", c.s, c.term, got, c.want)
		}
	}
}

func TestWordStarts(t *testing.T) {
	if got, want := WordStarts("  Can we\ttalk?\n"), []int{2, 6, 9}; !slices.Equal(got, want) {
		t.Errorf("WordStarts = %v, want %v", got, want)
	}
	if got := WordStarts(" \n"); len(got) != 0 {
		t.Errorf("WordStarts(blank) = %v, want none", got)
	}
}

func TestQuotes(t *testing.T) {
	s := "She said \"yes\" and “no way”.\nAn open \"mark\nends with its line."
	var got []string
	for _, sp := range Quotes(s) {
		got = append(got, s[sp.Start:sp.End])
	}
	if want := []string{"yes", "no way"}; !slices.Equal(got, want) {
		t.Errorf("Quotes = %q, want %q", got, want)
	}
}

func TestSpan(t *testing.T) {
	a := Span{2, 6}
	if !a.Contains(Span{2, 6}) || !a.Contains(Span{3, 4}) || a.Contains(Span{1, 3}) || a.Contains(Span{5, 7}) {
		t.Error("Contains gives wrong answers for Span{2,6}")
	}
	if !a.Overlaps(Span{5, 9}) || a.Overlaps(Span{6, 9}) || a.Overlaps(Span{0, 2}) {
		t.Error("Overlaps gives wrong answers for Span{2,6}")
	}
}

func TestSentences(t *testing.T) {
	s := "Version 1.5 shipped. Edit go.mod now! Is it done?\nNext line; then \"quoted.\" A wrapped\nline goes on\nThanks,\nAli"
	var got []string
	for _, sp := range Sentences(s) {
		got = append(got, s[sp.Start:sp.End])
	}
	want := []string{"Version 1.5 shipped.", "Edit go.mod now!", "Is it done?", "Next line;", "then \"quoted.\"", "A wrapped\nline goes on", "Thanks,", "Ali"}
	if !slices.Equal(got, want) {
		t.Errorf("Sentences = %q, want %q", got, want)
	}
}

func TestSentencesKeepShortForms(t *testing.T) {
	cases := []struct {
		s    string
		want []string
	}{
		{"Mr. Petrov called. He asked.", []string{"Mr. Petrov called.", "He asked."}},
		{"Take fruit, e.g. pears. Wash it.", []string{"Take fruit, e.g. pears.", "Wash it."}},
		{"See No. 7 today. The answer is no. We wait.", []string{"See No. 7 today.", "The answer is no.", "We wait."}},
		{"It took 180 ms. Ms. Lee timed it.", []string{"It took 180 ms.", "Ms. Lee timed it."}},
		{"| Day | Price |", []string{"Day", "Price"}},
		{"a|b holds", []string{"a|b holds"}},
	}
	for _, c := range cases {
		var got []string
		for _, sp := range Sentences(c.s) {
			got = append(got, c.s[sp.Start:sp.End])
		}
		if !slices.Equal(got, c.want) {
			t.Errorf("Sentences(%q) = %q, want %q", c.s, got, c.want)
		}
	}
}

// A list item is its own sentence even without a capital or a period.
func TestMarkdownBlocksEndSentences(t *testing.T) {
	d := Parse("Open today:\n\n- boiler room, not checked\n- roof, checked\n\n## Next steps\n\ncall Ana", true)
	var got []string
	for _, sp := range Sentences(d.Prose) {
		got = append(got, d.Prose[sp.Start:sp.End])
	}
	if want := []string{"Open today:", "boiler room, not checked", "roof, checked", "Next steps", "call Ana"}; !slices.Equal(got, want) {
		t.Errorf("Sentences = %q, want %q", got, want)
	}
}

func TestParseFences(t *testing.T) {
	letter := "Hi Lena, could we move the visit to Friday at 14:00? The leak is under the sink.\n"
	cases := []struct {
		name, lang, body string
		prose            bool
	}{
		{"a message", "", letter, true},
		{"a message marked as text", "text", letter, true},
		{"a language", "sh", letter, false},
		{"too short to tell", "", "Hi Lena, see you.\n", false},
		{"output", "", "total=12 failed=0 path=/tmp/a skipped=3 and the run is done with {ok: true} in it. Yes.\n", false},
	}
	for _, c := range cases {
		d := Parse("Here it is:\n\n```"+c.lang+"\n"+c.body+"```\n", true)
		if got := len(d.Code) == 0 && strings.Contains(d.Prose, strings.TrimSpace(c.body)); got != c.prose {
			t.Errorf("%s: read as prose = %v, want %v", c.name, got, c.prose)
		}
	}
}

func TestTokens(t *testing.T) {
	s := "I don't think today’s co-op build—failed -x"
	var got []string
	for _, tok := range Tokens(s, Span{0, len(s)}) {
		if s[tok.Span.Start:tok.Span.End] != tok.Text {
			t.Errorf("token %q does not match its span %v", tok.Text, tok.Span)
		}
		got = append(got, tok.Text)
	}
	want := []string{"I", "don't", "think", "today’s", "co-op", "build", "failed", "x"}
	if !slices.Equal(got, want) {
		t.Errorf("Tokens = %q, want %q", got, want)
	}
}

func TestParsePlain(t *testing.T) {
	s := "See https://ex.org/a_(b). Mail ana@ex.org, or www.ex.org!"
	d := Parse(s, false)
	var dests []string
	for _, l := range d.Links {
		dests = append(dests, l.Dest)
		if s[l.Span.Start:l.Span.End] != l.Dest {
			t.Errorf("link %q has span %v", l.Dest, l.Span)
		}
	}
	slices.Sort(dests)
	if want := []string{"ana@ex.org", "https://ex.org/a_(b)", "www.ex.org"}; !slices.Equal(dests, want) {
		t.Errorf("plain links = %q, want %q", dests, want)
	}
	if len(d.Prose) != len(s) || strings.Contains(d.Prose, "ex.org") || !strings.HasPrefix(d.Prose, "See ") {
		t.Errorf("plain prose = %q, want addresses blanked and length kept", d.Prose)
	}
}

func TestParseMarkdown(t *testing.T) {
	s := "# Title\n\nRun `go test` and see [the guide](../g.md \"Guide\").\n\n" +
		"`[not](a.link)` \\[nor](this). Ref [docs][d] and <https://ex.org/x> and https://ex.org/y.\n\n" +
		"```sh\nmake\n```\n\n<div>raw</div>\n\n[d]: https://ex.org/docs\n"
	d := Parse(s, true)
	var code []string
	for _, c := range d.Code {
		code = append(code, c.Text)
		if s[c.Span.Start:c.Span.End] != c.Text {
			t.Errorf("code %q has span %v", c.Text, c.Span)
		}
	}
	if want := []string{"go test", "[not](a.link)", "make\n"}; !slices.Equal(code, want) {
		t.Errorf("code = %q, want %q", code, want)
	}
	var links []string
	for _, l := range d.Links {
		links = append(links, l.Label+" -> "+l.Dest)
	}
	want := []string{"the guide -> ../g.md", "docs -> https://ex.org/docs", "https://ex.org/x -> https://ex.org/x", "https://ex.org/y -> https://ex.org/y"}
	if !slices.Equal(links, want) {
		t.Errorf("links = %q, want %q", links, want)
	}
	if len(d.HTML) != 1 || !strings.Contains(s[d.HTML[0].Start:d.HTML[0].End], "<div>") {
		t.Errorf("HTML = %v, want the div block", d.HTML)
	}
	if len(d.Prose) != len(s) || strings.Count(d.Prose, "\n") != strings.Count(s, "\n") {
		t.Fatal("prose must keep the length and every line break")
	}
	for _, kept := range []string{"Title", "Run", "the guide", "Ref", "docs"} {
		if !strings.Contains(d.Prose, kept) {
			t.Errorf("prose lost %q: %q", kept, d.Prose)
		}
	}
	for _, gone := range []string{"go test", "../g.md", "https://", "make", "<div>", "#"} {
		if strings.Contains(d.Prose, gone) {
			t.Errorf("prose kept %q: %q", gone, d.Prose)
		}
	}
}

func TestInvisibleAndBenign(t *testing.T) {
	for _, r := range []rune{0x200B, 0x200C, 0x200D, 0x00AD, 0xFEFF, 0x202E, 0x2060, 0x034F, 0xE0067} {
		if !Invisible(r) {
			t.Errorf("Invisible(%s) = false, want true", Codepoint(r))
		}
	}
	for _, r := range []rune{'a', ' ', 0x00A0, 0xFE0F, 0x0301} {
		if Invisible(r) {
			t.Errorf("Invisible(%s) = true, want false", Codepoint(r))
		}
	}
	cases := []struct {
		s    string
		mark string
		want bool
	}{
		{"👩\u200d💻", "\u200d", true},
		{"❤️\u200d🔥", "\u200d", true},
		{"a\u200db", "\u200d", false},
		{"می\u200cروم", "\u200c", true},
		{"ภาษา\u200bไทย", "\u200b", true},
		{"to\u200bmorrow", "\u200b", false},
		{"ไทย\u200bthai", "\u200b", false},
		{"🏴\U000E0067\U000E0062\U000E007F", "\U000E0062", true},
		{"x\U000E0062", "\U000E0062", false},
		{"a\u202eb", "\u202e", false},
	}
	for _, c := range cases {
		if got := Benign(c.s, strings.Index(c.s, c.mark)); got != c.want {
			t.Errorf("Benign(%q at %s) = %v, want %v", c.s, Codepoint([]rune(c.mark)[0]), got, c.want)
		}
	}
}

func TestNeighboursSkipInvisible(t *testing.T) {
	s := "a\u200b\u200bb"
	prev, next := Neighbours(s, Span{1, 4})
	if prev != 'a' || next != 'b' {
		t.Errorf("Neighbours = %q, %q; want a, b", prev, next)
	}
	prev, next = Neighbours("\u200b", Span{0, 3})
	if prev != -1 || next != -1 {
		t.Errorf("Neighbours at both edges = %d, %d; want -1, -1", prev, next)
	}
}

func TestScript(t *testing.T) {
	cases := map[rune]string{'a': "Latin", 'é': "Latin", 'ج': "Arabic", 'ก': "Thai", '漢': "Han", '1': "", ' ': "", 'ᚠ': "Other"}
	for r, want := range cases {
		if got := Script(r); got != want {
			t.Errorf("Script(%q) = %q, want %q", r, got, want)
		}
	}
}

func TestFindFolded(t *testing.T) {
	f := Fold("Hello, hello.")
	if got, want := f.FindFolded("HELLO"), []Span{{0, 5}, {7, 12}}; !slices.Equal(got, want) {
		t.Errorf("FindFolded(HELLO) = %v, want %v", got, want)
	}
	if got := f.FindFolded("hello"); got != nil {
		t.Errorf("FindFolded(hello) = %v, want nil: the pattern must already be folded", got)
	}
	if got := f.FindFolded(""); got != nil {
		t.Errorf("FindFolded(\"\") = %v, want nil", got)
	}
}
