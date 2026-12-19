// Package guide holds the embedded channel guides that brief returns.
package guide

import (
	"embed"
	"fmt"

	"github.com/ALIBRAGIMOV/unslop/internal/protocol"
)

//go:embed guides/*.md
var guides embed.FS

// For returns the guide for a channel, followed by the line-of-thought
// guide every channel shares.
func For(ch protocol.Channel) (string, error) {
	b, err := guides.ReadFile("guides/" + string(ch) + ".md")
	if err != nil {
		return "", fmt.Errorf("no guide for channel %q: %w", ch, err)
	}
	shared, err := guides.ReadFile("guides/thought.md")
	if err != nil {
		return "", fmt.Errorf("reading the shared guide: %w", err)
	}
	return string(b) + "\n" + string(shared), nil
}

// Example returns a minimal request that passes check, in the caller's
// mode, channel and format.
func Example(r protocol.Request) protocol.Example {
	ex := protocol.Example{
		Version: protocol.Version, Mode: r.Mode, Channel: r.Channel, Format: r.Format,
		Source: "Can we talk today?", Candidate: "Can we talk today?",
	}
	if r.Mode == protocol.ModeClean {
		ex.Source = "See you to\u200bmorrow."
		ex.Candidate = "See you tomorrow."
		ex.Edits = []protocol.Edit{{Start: 10, End: 13, Before: "\u200b", After: ""}}
	}
	return ex
}
