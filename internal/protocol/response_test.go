package protocol

import (
	"slices"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestStatusOfAndExit(t *testing.T) {
	cases := []struct {
		levels []Level
		want   Status
		exit   int
	}{
		{nil, StatusClear, 0},
		{[]Level{LevelNote}, StatusClear, 0},
		{[]Level{LevelNote, LevelReview}, StatusReview, 1},
		{[]Level{LevelReview, LevelBlock, LevelNote}, StatusBlock, 2},
	}
	for _, c := range cases {
		var fs []Finding
		for _, l := range c.levels {
			fs = append(fs, Finding{Level: l})
		}
		if got := StatusOf(fs); got != c.want || got.Exit() != c.exit {
			t.Errorf("StatusOf(%v) = %s (exit %d), want %s (exit %d)", c.levels, got, got.Exit(), c.want, c.exit)
		}
	}
	if StatusError.Exit() != 3 {
		t.Errorf("StatusError.Exit() = %d, want 3", StatusError.Exit())
	}
}

func TestSortOrdersBySeveritySideOffsetCode(t *testing.T) {
	fs := []Finding{
		{Code: "b", Level: LevelNote, Side: SideCandidate, Start: 0},
		{Code: "z", Level: LevelReview, Side: SideCandidate, Start: 5},
		{Code: "a", Level: LevelReview, Side: SideCandidate, Start: 5},
		{Code: "c", Level: LevelReview, Side: SideSource, Start: 9},
		{Code: "d", Level: LevelBlock, Side: SideCandidate, Start: 1, End: 4},
		{Code: "d", Level: LevelBlock, Side: SideCandidate, Start: 1, End: 2},
	}
	Sort(fs)
	var got []string
	for _, f := range fs {
		got = append(got, f.Code+string(f.Side[0]))
	}
	want := []string{"dc", "dc", "cs", "ac", "zc", "bc"}
	if !slices.Equal(got, want) || fs[0].End != 2 {
		t.Errorf("Sort order = %v (first end %d), want %v (first end 2)", got, fs[0].End, want)
	}
}

func TestPage(t *testing.T) {
	fs := make([]Finding, 30)
	for i := range fs {
		fs[i].Start = i
	}
	cases := []struct {
		offset, n, first int
		more             bool
	}{
		{0, 24, 0, true},
		{6, 24, 6, false},
		{24, 6, 24, false},
		{30, 0, -1, false},
		{99, 0, -1, false},
	}
	for _, c := range cases {
		page, more := Page(fs, c.offset)
		if len(page) != c.n || more != c.more || (c.n > 0 && page[0].Start != c.first) {
			t.Errorf("Page(30, %d) = %d findings, more %v; want %d, more %v, first %d", c.offset, len(page), more, c.n, c.more, c.first)
		}
		if page == nil {
			t.Errorf("Page(30, %d) = nil, want an empty slice so JSON shows []", c.offset)
		}
	}
}

func TestQuote(t *testing.T) {
	source, candidate := "Some tests failed.", "All tests failed."
	fs := []Finding{
		{Side: SideCandidate, Start: 0, End: len(candidate), SourceStart: 0, SourceEnd: len(source)},
		{Side: SideSource, Start: 5, End: 10},
	}
	Quote(fs, source, candidate)
	if fs[0].Text != candidate || fs[0].SourceText != source {
		t.Errorf("Quote = %q against %q, want both whole sentences", fs[0].Text, fs[0].SourceText)
	}
	if fs[1].Text != "tests" || fs[1].SourceText != "" {
		t.Errorf("Quote of a source finding = %q against %q, want \"tests\" alone", fs[1].Text, fs[1].SourceText)
	}
}

func TestQuoteShortensLongPassages(t *testing.T) {
	// Three-byte characters, so a cut at a fixed byte would split one.
	long := "Start " + strings.Repeat("語", 200) + " end"
	fs := []Finding{{Side: SideCandidate, End: len(long)}}
	Quote(fs, "", long)
	got := fs[0].Text
	if len(got) > maxQuote+len(" … ") || !utf8.ValidString(got) || !strings.HasPrefix(got, "Start ") || !strings.HasSuffix(got, " end") {
		t.Errorf("Quote = %d bytes %q, want the start and the end within %d bytes", len(got), got, maxQuote)
	}
}
