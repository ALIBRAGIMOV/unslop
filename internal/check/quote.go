package check

import (
	"strings"

	"github.com/ALIBRAGIMOV/unslop/internal/protocol"
	"github.com/ALIBRAGIMOV/unslop/internal/text"
)

// minQuoteWords separates a quotation from a quoted label or term.
const minQuoteWords = 3

// reportingWords attribute a quotation to someone. "Say" and "answer" are
// left out: they introduce a line for the reader to use.
const reportingWords = " said says told wrote writes asked asks replied replies answered noted notes added explained put reads" +
	" quoted stated states warned promised claimed reported announced commented argued argues insisted admitted called calls "

// quotes reports a passage the candidate quotes from someone that the source
// does not contain word for word. A quotation may be shortened, but once its
// words change it puts new words in someone's mouth. Quotation marks also
// hold examples and lines to say, which quote nobody, so a passage counts
// only when it is attributed or nearly repeats a quotation of the source. The
// spans come from prose, so marks inside code do not open a quotation.
func quotes(source, candidate, candProse string) []protocol.Finding {
	var out []protocol.Finding
	src := ""
	for _, sp := range text.Quotes(candProse) {
		q := squash(candidate[sp.Start:sp.End])
		if len(strings.Fields(q)) < minQuoteWords || wholeText(candProse, sp) {
			continue
		}
		if src == "" {
			src = squash(source) // only texts with a quotation pay for this
		}
		if strings.Contains(src, q) || !attributed(candProse, sp) && !nearQuote(source, q) {
			continue
		}
		out = append(out, *review("quote_changed", protocol.SideCandidate, sp,
			"This quotation is not in the source word for word. Quote exactly, or paraphrase without quotation marks."))
	}
	return out
}

// attributed reports a quotation with a reporting verb or a name beside it on
// its line: 'she said, "..."', '"...," the note reads'.
func attributed(prose string, sp text.Span) bool {
	before := prose[strings.LastIndexByte(prose[:sp.Start], '\n')+1 : sp.Start]
	after, _, _ := strings.Cut(prose[sp.End:], "\n")
	toks := text.Tokens(before, text.Span{End: len(before)})
	for _, t := range toks[max(0, len(toks)-4):] {
		if inSet(reportingWords, normWord(t.Text)) {
			return true
		}
	}
	toks = text.Tokens(after, text.Span{End: len(after)})
	for _, t := range toks[:min(3, len(toks))] {
		if inSet(reportingWords, normWord(t.Text)) {
			return true
		}
	}
	return false
}

// nearQuote reports that q shares most of its words with one quotation in the
// source, so it is that quotation, changed.
func nearQuote(source, q string) bool {
	words := strings.Fields(q)
	for _, sp := range text.Quotes(source) {
		have := " " + strings.Join(strings.Fields(squash(source[sp.Start:sp.End])), " ") + " "
		hits := 0
		for _, w := range words {
			if strings.Contains(have, " "+strings.Trim(w, ".,;:!?")+" ") {
				hits++
			}
		}
		if 3*hits >= 2*len(words) {
			return true
		}
	}
	return false
}

// wholeText reports a text that is one quotation from end to end: a line
// offered for someone to say, which quotes nobody.
func wholeText(prose string, sp text.Span) bool {
	before, after := strings.TrimSpace(prose[:sp.Start]), strings.TrimSpace(prose[sp.End:])
	return (before == `"` || before == "“") && (after == `"` || after == "”")
}

// squash folds case, straightens apostrophes, collapses white space and
// drops the punctuation at both ends, so only a quotation's words count.
func squash(s string) string {
	s = strings.ToLower(strings.ReplaceAll(s, "’", "'"))
	return strings.Trim(strings.Join(strings.Fields(s), " "), ".,;:!?…-–— ")
}
