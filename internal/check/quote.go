package check

import (
	"strings"

	"github.com/ALIBRAGIMOV/unslop/internal/protocol"
	"github.com/ALIBRAGIMOV/unslop/internal/text"
)

// minQuoteWords separates a quotation from a quoted label or term.
const minQuoteWords = 3

// quotes reports a quoted passage in the candidate that the source does not
// contain word for word. A quotation may be shortened, but once its words
// change it puts new words in someone's mouth. The spans come from prose, so
// marks inside code do not open a quotation.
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
		if strings.Contains(src, q) {
			continue
		}
		out = append(out, *review("quote_changed", protocol.SideCandidate, sp,
			"This quotation is not in the source word for word. Quote exactly, or paraphrase without quotation marks."))
	}
	return out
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
