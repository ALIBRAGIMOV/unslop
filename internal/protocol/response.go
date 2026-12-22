package protocol

import (
	"cmp"
	"slices"
	"unicode/utf8"
)

// PageSize is how many findings one response carries.
const PageSize = 24

// Level is how much a finding matters.
type Level string

// The levels, weakest first.
const (
	LevelNote   Level = "note"   // style; never changes the status
	LevelReview Level = "review" // compare with the evidence
	LevelBlock  Level = "block"  // forbids delivery
)

func (l Level) rank() int {
	switch l {
	case LevelBlock:
		return 2
	case LevelReview:
		return 1
	}
	return 0
}

// Side says which text a finding's offsets index.
type Side string

// The sides.
const (
	SideSource    Side = "source"
	SideCandidate Side = "candidate"
)

// Status summarises a check.
type Status string

// The statuses and their exit codes.
const (
	StatusClear  Status = "clear"  // 0
	StatusReview Status = "review" // 1
	StatusBlock  Status = "block"  // 2
	StatusError  Status = "error"  // 3
)

// Exit returns the process exit code for s.
func (s Status) Exit() int {
	switch s {
	case StatusClear:
		return 0
	case StatusReview:
		return 1
	case StatusBlock:
		return 2
	}
	return 3
}

// Action is one change a cleanup preview allows, ready to send as an edit.
type Action struct {
	Name string `json:"name"`
	Edit Edit   `json:"edit"`
}

// Finding is one located observation. Start and End are a half-open UTF-8
// byte range in the decoded field that Side names. Text repeats the passage
// they locate, because a host reads words better than it counts bytes, and
// SourceText the source passage it was compared with, when there is one.
type Finding struct {
	Code       string   `json:"code"`
	Level      Level    `json:"level"`
	Side       Side     `json:"side"`
	Start      int      `json:"start"`
	End        int      `json:"end"`
	Text       string   `json:"text,omitzero"`
	SourceText string   `json:"source_text,omitzero"`
	Hint       string   `json:"hint"`
	Codepoint  string   `json:"codepoint,omitzero"`
	Reason     string   `json:"reason,omitzero"`
	Actions    []Action `json:"actions,omitzero"`

	// SourceStart and SourceEnd locate the source passage a candidate
	// finding was compared with; both are zero when there is none.
	SourceStart, SourceEnd int `json:"-"`
}

// maxQuote bounds a repeated passage: enough to recognise it by.
const maxQuote = 160

// Quote fills in the passages that fs locate in source and candidate.
func Quote(fs []Finding, source, candidate string) {
	for i := range fs {
		f := &fs[i]
		s := candidate
		if f.Side == SideSource {
			s = source
		}
		f.Text = shorten(s[f.Start:f.End])
		if f.SourceEnd > f.SourceStart {
			f.SourceText = shorten(source[f.SourceStart:f.SourceEnd])
		}
	}
}

// shorten keeps the start and the end of a long passage.
func shorten(s string) string {
	if len(s) <= maxQuote {
		return s
	}
	const half = maxQuote/2 - 2
	head, tail := half, len(s)-half
	for !utf8.RuneStart(s[head]) {
		head--
	}
	for !utf8.RuneStart(s[tail]) {
		tail++
	}
	return s[:head] + " … " + s[tail:]
}

// StatusOf reports the strongest level across all findings. Notes never
// change a clear status.
func StatusOf(fs []Finding) Status {
	best := 0
	for _, f := range fs {
		best = max(best, f.Level.rank())
	}
	return []Status{StatusClear, StatusReview, StatusBlock}[best]
}

// Sort orders findings by severity, then side (source first), offset and
// code, so pages are stable across runs.
func Sort(fs []Finding) {
	sideRank := func(s Side) int {
		if s == SideSource {
			return 0
		}
		return 1
	}
	slices.SortStableFunc(fs, func(a, b Finding) int {
		return cmp.Or(
			cmp.Compare(b.Level.rank(), a.Level.rank()),
			cmp.Compare(sideRank(a.Side), sideRank(b.Side)),
			cmp.Compare(a.Start, b.Start),
			cmp.Compare(a.End, b.End),
			cmp.Compare(a.Code, b.Code),
		)
	})
}

// Page returns the findings from offset on, at most PageSize of them, and
// whether more remain.
func Page(fs []Finding, offset int) ([]Finding, bool) {
	if offset >= len(fs) {
		return []Finding{}, false
	}
	end := min(offset+PageSize, len(fs))
	return fs[offset:end], end < len(fs)
}

// CheckResponse is the result of check.
type CheckResponse struct {
	Version   int       `json:"version"`
	Status    Status    `json:"status"`
	Channel   Channel   `json:"channel"`
	Words     int       `json:"words"`
	Findings  []Finding `json:"findings"`
	Total     int       `json:"total"`
	Truncated bool      `json:"truncated"`
	Offset    int       `json:"offset,omitzero"`
}

// PreviewResponse is the result of clean without --apply.
type PreviewResponse struct {
	Version   int       `json:"version"`
	Status    Status    `json:"status"`
	Removable int       `json:"removable"`
	Findings  []Finding `json:"findings"`
	Total     int       `json:"total"`
	Truncated bool      `json:"truncated"`
	Offset    int       `json:"offset,omitzero"`
}

// ApplyResponse is the result of clean --apply. Candidate and Edits are set
// only when the edits were accepted.
type ApplyResponse struct {
	Version   int       `json:"version"`
	Status    Status    `json:"status"`
	Candidate string    `json:"candidate,omitzero"`
	Edits     []Edit    `json:"edits,omitzero"`
	Words     int       `json:"words"`
	Findings  []Finding `json:"findings"`
	Total     int       `json:"total"`
	Truncated bool      `json:"truncated"`
}

// BriefResponse is the result of brief.
type BriefResponse struct {
	Version  int       `json:"version"`
	Mode     Mode      `json:"mode"`
	Channel  Channel   `json:"channel"`
	Format   Format    `json:"format"`
	Guide    string    `json:"guide"`
	Warnings []Finding `json:"warnings"`
	Example  Example   `json:"example"`
}

// Example is a minimal check request for the caller's mode, channel and
// format.
type Example struct {
	Version   int     `json:"version"`
	Mode      Mode    `json:"mode"`
	Channel   Channel `json:"channel"`
	Format    Format  `json:"format"`
	Source    string  `json:"source"`
	Candidate string  `json:"candidate"`
	Edits     []Edit  `json:"edits,omitzero"`
}

// ErrorResponse reports that no usable result exists.
type ErrorResponse struct {
	Version int    `json:"version"`
	Status  Status `json:"status"`
	Error   string `json:"error"`
}
