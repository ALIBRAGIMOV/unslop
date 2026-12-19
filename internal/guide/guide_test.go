package guide

import (
	"encoding/json/v2"
	"strings"
	"testing"

	"github.com/ALIBRAGIMOV/unslop/internal/check"
	"github.com/ALIBRAGIMOV/unslop/internal/protocol"
)

func TestEveryChannelHasAGuideWithContrastPairs(t *testing.T) {
	for _, ch := range []protocol.Channel{protocol.ChannelMessage, protocol.ChannelInterview, protocol.ChannelLinkedIn, protocol.ChannelTechnical} {
		g, err := For(ch)
		if err != nil {
			t.Errorf("For(%s) = %v", ch, err)
			continue
		}
		if !strings.Contains(g, "| Keep | Correct |") || strings.Count(g, "\n| ") < 4 {
			t.Errorf("guide %s has no keep/correct table with at least three rows", ch)
		}
		if !strings.Contains(g, "## Line of thought") {
			t.Errorf("guide %s lacks the shared line-of-thought guide", ch)
		}
	}
	if _, err := For("email"); err == nil {
		t.Error("For(email) = nil error, want an error")
	}
}

// The example brief returns must be a request check accepts and clears.
func TestExampleIsAValidClearRequest(t *testing.T) {
	for _, mode := range []protocol.Mode{protocol.ModeDraft, protocol.ModeEdit, protocol.ModeSummary, protocol.ModeClean} {
		ex := Example(protocol.Request{Mode: mode, Channel: protocol.ChannelTechnical, Format: protocol.FormatMarkdown})
		data, err := json.Marshal(ex)
		if err != nil {
			t.Fatal(err)
		}
		r, err := protocol.Decode(data, protocol.OpCheck)
		if err != nil {
			t.Errorf("example for %s is rejected: %v\n%s", mode, err, data)
			continue
		}
		if fs := check.Check(r); protocol.StatusOf(fs) != protocol.StatusClear || r.Mode != mode || r.Format != protocol.FormatMarkdown {
			t.Errorf("example for %s = %+v, findings %v; want a clear request in the same mode and format", mode, r, fs)
		}
	}
}
