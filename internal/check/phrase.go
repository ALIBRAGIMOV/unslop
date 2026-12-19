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
// candidate adds are reported. The lists are written folded, in upper case,
// as text.Fold spells them, so no phrase is prepared at run time.
const (
	stockOpenings = "CERTAINLY!|ABSOLUTELY!|SURE!|OF COURSE!|GREAT QUESTION|HERE'S A POLISHED VERSION|" +
		"HERE IS A POLISHED VERSION|HERE'S A REVISED VERSION|HERE IS A REVISED VERSION|HERE'S THE REVISED|" +
		"HERE'S A REWRITTEN|I HOPE THIS MESSAGE FINDS YOU WELL|I HOPE THIS EMAIL FINDS YOU WELL|" +
		"I HOPE YOU'RE DOING WELL|I HOPE YOU ARE DOING WELL"
	stockPhrases = "IN TODAY'S FAST-PACED WORLD|DELVE INTO|GAME-CHANGER|GAME CHANGER|GAME-CHANGING|" +
		"THRILLED TO ANNOUNCE|EXCITED TO ANNOUNCE|THRILLED TO SHARE|EXCITED TO SHARE|LET'S DIVE IN|" +
		"IT'S IMPORTANT TO NOTE|IT IS IMPORTANT TO NOTE|A TESTAMENT TO|NAVIGATE THE COMPLEXITIES|" +
		"RICH TAPESTRY|EMBARK ON A JOURNEY|UNLOCK THE POWER|CUTTING-EDGE|WORLD-CLASS|SEAMLESSLY|SYNERGY|" +
		"INCREDIBLE JOURNEY|HUMBLED AND HONORED|WITHOUT FURTHER ADO|AT THE END OF THE DAY|" +
		"HERE'S THE THING|LET THAT SINK IN|THE UNCOMFORTABLE TRUTH|IT'S WORTH NOTING|IT IS WORTH NOTING|" +
		"PLAYS A CRUCIAL ROLE|PLAYS A PIVOTAL ROLE|IN TODAY'S DIGITAL AGE|EVER-EVOLVING|I HOPE THIS HELPS|" +
		"LET ME KNOW IF YOU'D LIKE"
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

// findPhrase matches a folded phrase case-insensitively, with either
// apostrophe.
func findPhrase(s text.Folded, phrase string) []text.Span {
	out := s.FindFolded(phrase)
	if strings.Contains(phrase, "'") {
		out = append(out, s.FindFolded(strings.ReplaceAll(phrase, "'", "’"))...)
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
