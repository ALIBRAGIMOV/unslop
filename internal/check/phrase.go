package check

import (
	"regexp"
	"strings"
	"unicode"

	"github.com/ALIBRAGIMOV/unslop/internal/protocol"
	"github.com/ALIBRAGIMOV/unslop/internal/text"
)

// Stock phrases are notes, never reviews: a familiar phrase is a prompt to
// reread the passage, not evidence of who wrote it. Only phrases the
// candidate adds are reported.
const (
	stockOpenings = "certainly!|absolutely!|sure!|of course!|great question|here's a polished version|" +
		"here is a polished version|here's a revised version|here is a revised version|here's the revised|" +
		"here's a rewritten|i hope this message finds you well|i hope this email finds you well|" +
		"i hope you're doing well|i hope you are doing well"
	stockPhrases = "in today's fast-paced world|delve into|game-changer|game changer|game-changing|" +
		"thrilled to announce|excited to announce|thrilled to share|excited to share|let's dive in|" +
		"it's important to note|it is important to note|a testament to|navigate the complexities|" +
		"rich tapestry|embark on a journey|unlock the power|cutting-edge|world-class|seamlessly|synergy|" +
		"incredible journey|humbled and honored|without further ado|at the end of the day"
)

func stock(src, cand text.Folded, candProse string) []protocol.Finding {
	var out []protocol.Finding
	start := len(candProse) - len(strings.TrimLeft(candProse, " \t\r\n\"'“"))
	for p := range strings.SplitSeq(stockOpenings, "|") {
		for _, sp := range findPhrase(cand, p) {
			if sp.Start == start && len(findPhrase(src, p)) == 0 {
				out = append(out, note("stock_opening", sp,
					"A stock opening. Start with the point unless this line does real work here."))
			}
		}
	}
	for p := range strings.SplitSeq(stockPhrases, "|") {
		if len(findPhrase(src, p)) > 0 {
			continue
		}
		for _, sp := range findPhrase(cand, p) {
			out = append(out, note("stock_phrase", sp,
				"A stock phrase. Keep it only if it says something specific here."))
		}
	}
	if !contrastCue(cand) {
		return out
	}
	for _, m := range stockContrast.FindAllStringIndex(candProse, -1) {
		if len(src.Find(candProse[m[0]:m[1]])) > 0 {
			continue
		}
		out = append(out, note("stock_phrase", text.Span{Start: m[0], End: m[1]},
			"A stock contrast line. Say the point plainly unless the contrast does real work here."))
	}
	return out
}

// contrastCue reports whether s holds a word that every stock contrast line
// needs, so the slower pattern runs only where it can match.
func contrastCue(s text.Folded) bool {
	for _, w := range []string{"JUST", "NOT", "N'T", "N’T", "LIKE"} {
		if len(s.FindFolded(w)) > 0 {
			return true
		}
	}
	return false
}

// stockContrast matches contrast lines that sound like insight and say
// little: "not just X, but Y", "it isn't X, it's Y", "feels like X, but it's Y".
var stockContrast = regexp.MustCompile(`(?i)\bnot just\b[^.!?\n]{1,60}?,?\s+(?:but|it['’]s|it is)\b|` +
	`\b(?:it|this|that)\s+(?:isn['’]t|is not|wasn['’]t|was not)\b[^.,;!?\n]{1,40}[,;]\s*(?:it['’]s|it is|it was)\b|` +
	`\bfeels?\s+like\b[^.!?\n]{1,40},\s*but\s+(?:it['’]s|it is)\b`)

// findPhrase matches case-insensitively, with either apostrophe.
func findPhrase(s text.Folded, phrase string) []text.Span {
	out := s.Find(phrase)
	if curly := strings.ReplaceAll(phrase, "'", "’"); curly != phrase {
		out = append(out, s.Find(curly)...)
	}
	return out
}

func note(code string, sp text.Span, hint string) protocol.Finding {
	return protocol.Finding{Code: code, Level: protocol.LevelNote, Side: protocol.SideCandidate, Start: sp.Start, End: sp.End, Hint: hint}
}

var placeholderPattern = regexp.MustCompile(`\[[^\[\]\n]{1,40}\]|<[A-Za-z][A-Za-z _-]{1,30}>|\{[A-Za-z][A-Za-z _-]{1,30}\}`)

// placeholders reports template slots such as [Name] or <date> that the
// candidate adds: a message that still has one cannot be sent as it is.
func placeholders(source, candProse string) []protocol.Finding {
	var out []protocol.Finding
	for _, m := range placeholderPattern.FindAllStringIndex(candProse, -1) {
		slot := candProse[m[0]:m[1]]
		if !strings.ContainsFunc(slot, unicode.IsLetter) || strings.Contains(source, slot) {
			continue
		}
		out = append(out, *review("placeholder", protocol.SideCandidate, text.Span{Start: m[0], End: m[1]},
			"A placeholder is left in the text. Fill it from the source or ask the user; it cannot be sent as it is."))
	}
	return out
}
