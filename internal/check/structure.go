package check

import (
	"strings"

	"github.com/ALIBRAGIMOV/unslop/internal/protocol"
	"github.com/ALIBRAGIMOV/unslop/internal/text"
)

// structure protects code and link destinations. An edit must keep every
// code span and destination of the source; any mode may drop optional
// links, but none may add a destination the source does not have or bind a
// label to another label's destination.
func structure(mode protocol.Mode, source string, src, cand text.Doc) []protocol.Finding {
	var out []protocol.Finding
	for _, h := range src.HTML {
		out = append(out, unsupported(protocol.SideSource, h))
	}
	for _, h := range cand.HTML {
		out = append(out, unsupported(protocol.SideCandidate, h))
	}
	out = append(out, compareCode(mode, source, src.Code, cand.Code)...)
	return append(out, compareLinks(mode, src.Links, cand.Links)...)
}

func unsupported(side protocol.Side, sp text.Span) protocol.Finding {
	return protocol.Finding{Code: "unsupported_format", Level: protocol.LevelBlock, Side: side, Start: sp.Start, End: sp.End,
		Hint: "Raw HTML can hide links this check cannot protect. Remove it or check the text with format plain."}
}

func compareCode(mode protocol.Mode, source string, src, cand []text.Item) []protocol.Finding {
	var out []protocol.Finding
	used := make([]bool, len(cand))
	for _, s := range src {
		matched := false
		for i, c := range cand {
			if !used[i] && c.Text == s.Text {
				used[i], matched = true, true
				break
			}
		}
		if !matched && mode == protocol.ModeEdit {
			out = append(out, protocol.Finding{Code: "code_changed", Level: protocol.LevelBlock, Side: protocol.SideSource,
				Start: s.Span.Start, End: s.Span.End, Hint: "This code is missing or changed. Restore it byte for byte."})
		}
	}
	for i, c := range cand {
		if !used[i] && !strings.Contains(source, c.Text) {
			out = append(out, *review("code_added", protocol.SideCandidate, c.Span,
				"This code does not appear in the source. Check that it is real."))
		}
	}
	return out
}

func compareLinks(mode protocol.Mode, src, cand []text.Link) []protocol.Finding {
	var out []protocol.Finding
	usedS := make([]bool, len(src))
	usedC := make([]bool, len(cand))
	for ci, c := range cand {
		for si, s := range src {
			if !usedS[si] && s.Dest == c.Dest && s.Label == c.Label {
				usedS[si], usedC[ci] = true, true
				break
			}
		}
	}
	for ci, c := range cand {
		if usedC[ci] {
			continue
		}
		out = append(out, unmatchedLink(mode, src, usedS, c)...)
	}
	if mode != protocol.ModeEdit {
		return out
	}
	for si, s := range src {
		if !usedS[si] {
			out = append(out, protocol.Finding{Code: "link_changed", Level: protocol.LevelBlock, Side: protocol.SideSource,
				Start: s.Span.Start, End: s.Span.End, Hint: "This destination is missing from the candidate. Keep the label and its target together."})
		}
	}
	return out
}

func unmatchedLink(mode protocol.Mode, src []text.Link, usedS []bool, c text.Link) []protocol.Finding {
	block := func(code, hint string) []protocol.Finding {
		return []protocol.Finding{{Code: code, Level: protocol.LevelBlock, Side: protocol.SideCandidate,
			Start: c.Span.Start, End: c.Span.End, Hint: hint}}
	}
	sameDest := -1
	for si, s := range src {
		if s.Dest == c.Dest && !usedS[si] {
			sameDest = si
			break
		}
	}
	if sameDest < 0 && !destKnown(src, c.Dest) {
		return block("link_added", "This destination is not in the source. Never invent or change a target.")
	}
	if sameDest >= 0 {
		usedS[sameDest] = true
	}
	for _, s := range src {
		if c.Label != "" && s.Label == c.Label && s.Dest != c.Dest {
			return block("link_swapped", "This label now points at another label's destination. Swap the targets back.")
		}
	}
	if mode == protocol.ModeEdit && sameDest >= 0 {
		return []protocol.Finding{*review("link_label_changed", protocol.SideCandidate, c.Span,
			"The link text changed while its destination stayed. Check the new label still describes the target.")}
	}
	return nil
}

func destKnown(src []text.Link, dest string) bool {
	for _, s := range src {
		if s.Dest == dest {
			return true
		}
	}
	return false
}
