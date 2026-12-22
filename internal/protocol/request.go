// Package protocol defines and validates unslop's version 2 wire format.
package protocol

import (
	"fmt"
	"slices"
	"strings"

	"github.com/ALIBRAGIMOV/unslop/internal/text"
)

// Version is the only protocol version this build accepts.
const Version = 2

// Input limits from the protocol contract.
const (
	MaxInput       = 1 << 20  // bytes of one request
	MaxField       = 64 << 10 // bytes of source or candidate after decoding
	MaxConstraints = 64       // keep, terms and exclude together
	MaxConstraint  = 1024     // bytes of one constraint or footer
	MaxWords       = 65536
	MaxEdits       = 64
	requestDepth   = 3 // request, edits, edit
)

// Op is the operation a request is decoded for. Each accepts a different
// set of fields.
type Op int

// The operations.
const (
	OpCheck    Op = iota // check: candidate required
	OpBrief              // brief: no candidate, no edits
	OpPreview            // clean: clean mode, no candidate, no edits
	OpApply              // clean --apply: clean mode, edits, no candidate
	OpTemplate           // an eval request: like check without a candidate
)

// Mode is what the host was asked to do.
type Mode string

// The modes.
const (
	ModeDraft   Mode = "draft"
	ModeEdit    Mode = "edit"
	ModeSummary Mode = "summary"
	ModeClean   Mode = "clean"
)

// Channel is where the words will be used.
type Channel string

// The channels.
const (
	ChannelMessage   Channel = "message"
	ChannelInterview Channel = "interview"
	ChannelLinkedIn  Channel = "linkedin"
	ChannelTechnical Channel = "technical"
)

// Format says whether the text is plain or Markdown.
type Format string

// The formats.
const (
	FormatPlain    Format = "plain"
	FormatMarkdown Format = "markdown"
)

// Edit is one byte-range replacement against the original source.
type Edit struct {
	Start  int    `json:"start"`
	End    int    `json:"end"`
	Before string `json:"before"`
	After  string `json:"after"`
}

// Request is a validated protocol request.
type Request struct {
	Mode      Mode
	Channel   Channel
	Format    Format
	Source    string
	Ask       string // "" when absent: the reader's own message that the text answers
	Candidate string
	Keep      []string
	Terms     []string
	Exclude   []string
	MaxWords  int // 0 when absent
	Edits     []Edit
	Footer    string // "" when absent
}

// wireRequest mirrors the JSON object. Pointers record presence, so an
// absent field differs from an empty one.
type wireRequest struct {
	Version   *int        `json:"version"`
	Mode      *Mode       `json:"mode"`
	Channel   *Channel    `json:"channel"`
	Format    *Format     `json:"format"`
	Source    *string     `json:"source"`
	Ask       *string     `json:"ask"`
	Candidate *string     `json:"candidate"`
	Keep      []string    `json:"keep"`
	Terms     []string    `json:"terms"`
	Exclude   []string    `json:"exclude"`
	MaxWords  *int        `json:"max_words"`
	Edits     *[]wireEdit `json:"edits"`
	Footer    *string     `json:"footer"`
}

type wireEdit struct {
	Start  *int    `json:"start"`
	End    *int    `json:"end"`
	Before *string `json:"before"`
	After  *string `json:"after"`
}

// RequestFields lists every member name a request or edit may use.
func RequestFields() []string {
	return []string{"version", "mode", "channel", "format", "source", "ask", "candidate",
		"keep", "terms", "exclude", "max_words", "edits", "footer",
		"start", "end", "before", "after"}
}

// Decode parses and validates one request for op. Error messages name
// fields, indexes and byte offsets, and never contain the caller's text.
func Decode(data []byte, op Op) (Request, error) {
	if len(data) > MaxInput {
		return Request{}, fmt.Errorf("request exceeds %d bytes", MaxInput)
	}
	var w wireRequest
	if err := Strict(data, &w, requestDepth, RequestFields()...); err != nil {
		return Request{}, err
	}
	r, err := w.request()
	if err != nil {
		return Request{}, err
	}
	if err := r.validateShape(op, w); err != nil {
		return Request{}, err
	}
	if err := r.validateText(w); err != nil {
		return Request{}, err
	}
	return r, nil
}

func (w wireRequest) request() (Request, error) {
	switch {
	case w.Version == nil:
		return Request{}, fmt.Errorf("field \"version\" is required")
	case *w.Version != Version:
		return Request{}, fmt.Errorf("protocol version %d is not supported; this build supports %d", *w.Version, Version)
	case w.Mode == nil || !slices.Contains([]Mode{ModeDraft, ModeEdit, ModeSummary, ModeClean}, *w.Mode):
		return Request{}, fmt.Errorf("field \"mode\" must be draft, edit, summary or clean")
	case w.Channel == nil || !slices.Contains([]Channel{ChannelMessage, ChannelInterview, ChannelLinkedIn, ChannelTechnical}, *w.Channel):
		return Request{}, fmt.Errorf("field \"channel\" must be message, interview, linkedin or technical")
	case w.Format == nil || (*w.Format != FormatPlain && *w.Format != FormatMarkdown):
		return Request{}, fmt.Errorf("field \"format\" must be plain or markdown")
	case w.Source == nil:
		return Request{}, fmt.Errorf("field \"source\" is required")
	}
	r := Request{
		Mode: *w.Mode, Channel: *w.Channel, Format: *w.Format, Source: *w.Source,
		Keep: w.Keep, Terms: w.Terms, Exclude: w.Exclude,
	}
	if w.Ask != nil {
		r.Ask = *w.Ask
	}
	if w.Candidate != nil {
		r.Candidate = *w.Candidate
	}
	if w.MaxWords != nil {
		r.MaxWords = *w.MaxWords
	}
	if w.Footer != nil {
		r.Footer = *w.Footer
	}
	if w.Edits != nil {
		edits, err := decodeEdits(*w.Edits)
		if err != nil {
			return Request{}, err
		}
		r.Edits = edits
	}
	return r, nil
}

func decodeEdits(in []wireEdit) ([]Edit, error) {
	if len(in) > MaxEdits {
		return nil, fmt.Errorf("field \"edits\" has more than %d edits", MaxEdits)
	}
	out := make([]Edit, 0, len(in))
	for i, e := range in {
		if e.Start == nil || e.End == nil || e.Before == nil || e.After == nil {
			return nil, fmt.Errorf("edits[%d] needs start, end, before and after", i)
		}
		out = append(out, Edit{Start: *e.Start, End: *e.End, Before: *e.Before, After: *e.After})
	}
	return out, nil
}

// WithCandidate returns r with a candidate, validated as check validates one.
func (r Request) WithCandidate(candidate string) (Request, error) {
	if err := field("candidate", candidate); err != nil {
		return Request{}, err
	}
	r.Candidate = candidate
	return r, nil
}

func (r Request) validateShape(op Op, w wireRequest) error {
	clean := r.Mode == ModeClean
	hasEdits := w.Edits != nil
	switch {
	case (op == OpPreview || op == OpApply) && !clean:
		return fmt.Errorf("clean requires mode clean")
	case op == OpCheck && w.Candidate == nil:
		return fmt.Errorf("field \"candidate\" is required by check")
	case op != OpCheck && w.Candidate != nil:
		return fmt.Errorf("field \"candidate\" is only accepted by check")
	case w.Ask != nil && clean:
		return fmt.Errorf("field \"ask\" is not accepted in mode clean")
	case hasEdits && !clean:
		return fmt.Errorf("field \"edits\" is only accepted in mode clean")
	case w.Footer != nil && !clean:
		return fmt.Errorf("field \"footer\" is only accepted in mode clean")
	case hasEdits && (op == OpPreview || op == OpBrief):
		return fmt.Errorf("field \"edits\" is only accepted by check and clean --apply")
	case clean && !hasEdits && (op == OpApply || op == OpCheck || op == OpTemplate):
		return fmt.Errorf("field \"edits\" is required in mode clean")
	}
	return nil
}

func (r Request) validateText(w wireRequest) error {
	if err := field("source", r.Source); err != nil {
		return err
	}
	if w.Ask != nil {
		if err := field("ask", r.Ask); err != nil {
			return err
		}
	}
	if w.Candidate != nil {
		if err := field("candidate", r.Candidate); err != nil {
			return err
		}
	}
	if w.MaxWords != nil && (r.MaxWords < 1 || r.MaxWords > MaxWords) {
		return fmt.Errorf("field \"max_words\" must be between 1 and %d", MaxWords)
	}
	if w.Footer != nil {
		if err := footer(r.Footer); err != nil {
			return err
		}
	}
	return r.validateLocks()
}

func field(name, s string) error {
	if strings.TrimSpace(s) == "" {
		return fmt.Errorf("field %q is blank", name)
	}
	if len(s) > MaxField {
		return fmt.Errorf("field %q exceeds %d bytes", name, MaxField)
	}
	return nil
}

func footer(s string) error {
	switch {
	case strings.TrimSpace(s) == "":
		return fmt.Errorf("field \"footer\" is blank")
	case strings.ContainsAny(s, "\r\n"):
		return fmt.Errorf("field \"footer\" must be a single line")
	case len(s) > MaxConstraint:
		return fmt.Errorf("field \"footer\" exceeds %d bytes", MaxConstraint)
	}
	return nil
}

func (r Request) validateLocks() error {
	if n := len(r.Keep) + len(r.Terms) + len(r.Exclude); n > MaxConstraints {
		return fmt.Errorf("%d constraints exceed the limit of %d", n, MaxConstraints)
	}
	groups := []struct {
		name  string
		items []string
	}{{"keep", r.Keep}, {"terms", r.Terms}, {"exclude", r.Exclude}}
	for _, g := range groups {
		for i, s := range g.items {
			if strings.TrimSpace(s) == "" {
				return fmt.Errorf("%s[%d] is blank", g.name, i)
			}
			if len(s) > MaxConstraint {
				return fmt.Errorf("%s[%d] exceeds %d bytes", g.name, i, MaxConstraint)
			}
		}
	}
	for i, k := range r.Keep {
		if !strings.Contains(r.Source, k) {
			return fmt.Errorf("keep[%d] does not occur in source", i)
		}
	}
	for i, t := range r.Terms {
		if len(text.FindTerm(r.Source, t)) == 0 {
			return fmt.Errorf("terms[%d] does not occur in source as a whole term", i)
		}
	}
	return r.validateConflicts()
}

// validateConflicts rejects an exclusion that would forbid a locked string.
func (r Request) validateConflicts() error {
	for i, x := range r.Exclude {
		for j, k := range r.Keep {
			if len(text.FindFold(k, x)) > 0 {
				return fmt.Errorf("exclude[%d] conflicts with keep[%d]", i, j)
			}
		}
		for j, t := range r.Terms {
			if len(text.FindFold(t, x)) > 0 {
				return fmt.Errorf("exclude[%d] conflicts with terms[%d]", i, j)
			}
		}
	}
	return nil
}
