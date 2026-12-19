// Package eval scores the checker against JSONL fixtures. Each row pairs a
// valid control with a harmful variant and names the findings, by code,
// level, side and byte range, that the variant must produce. A finding with
// the wrong reason or location earns nothing.
package eval

import (
	"bytes"
	"context"
	"encoding/json/jsontext"
	"fmt"
	"runtime"
	"slices"
	"strings"
	"sync"

	"github.com/ALIBRAGIMOV/unslop/internal/check"
	"github.com/ALIBRAGIMOV/unslop/internal/protocol"
)

// Limits on one evaluation.
const (
	MaxInput   = 16 << 20
	MaxCases   = 10000
	maxWorkers = 8
	rowDepth   = 4 // row, request, edits, edit
)

// Want is one finding a fixture requires.
type Want struct {
	Code  string         `json:"code"`
	Level protocol.Level `json:"level"`
	Side  protocol.Side  `json:"side"`
	Start int            `json:"start"`
	End   int            `json:"end"`
}

func (w Want) matches(f protocol.Finding) bool {
	return f.Code == w.Code && f.Level == w.Level && f.Side == w.Side && f.Start == w.Start && f.End == w.End
}

// Row is one validated fixture.
type Row struct {
	ID       string
	Semantic bool // judged by people or the host suite, never scored here
	Good     protocol.Request
	Bad      protocol.Request
	Want     []Want
	GoodWant []Want
}

type wireRow struct {
	ID       *string        `json:"id"`
	Semantic bool           `json:"semantic"`
	Request  jsontext.Value `json:"request"`
	Good     *string        `json:"good"`
	Bad      *string        `json:"bad"`
	Want     []wireWant     `json:"want"`
	GoodWant []wireWant     `json:"good_want"`
}

type wireWant struct {
	Code  *string         `json:"code"`
	Level *protocol.Level `json:"level"`
	Side  *protocol.Side  `json:"side"`
	Start *int            `json:"start"`
	End   *int            `json:"end"`
}

func rowFields() []string {
	return append(protocol.RequestFields(), "id", "semantic", "request", "good", "bad", "want", "good_want",
		"code", "level", "side")
}

// Parse validates every row before anything runs: a duplicate ID, an
// invalid request or an impossible expectation rejects the whole file.
func Parse(data []byte) ([]Row, error) {
	if len(data) > MaxInput {
		return nil, fmt.Errorf("input exceeds %d bytes", MaxInput)
	}
	var rows []Row
	ids := map[string]int{}
	n := 0
	for line := range bytes.Lines(data) {
		n++
		if len(bytes.TrimSpace(line)) == 0 {
			continue
		}
		if len(rows) == MaxCases {
			return nil, fmt.Errorf("more than %d cases", MaxCases)
		}
		row, err := parseRow(line)
		if err != nil {
			return nil, fmt.Errorf("line %d: %w", n, err)
		}
		if first, dup := ids[row.ID]; dup {
			return nil, fmt.Errorf("line %d: duplicate id, first used on line %d", n, first)
		}
		ids[row.ID] = n
		rows = append(rows, row)
	}
	return rows, nil
}

func parseRow(line []byte) (Row, error) {
	var w wireRow
	if err := protocol.Strict(bytes.TrimSpace(line), &w, rowDepth, rowFields()...); err != nil {
		return Row{}, err
	}
	switch {
	case w.ID == nil || strings.TrimSpace(*w.ID) == "":
		return Row{}, fmt.Errorf("field \"id\" is required")
	case w.Request == nil || w.Good == nil || w.Bad == nil:
		return Row{}, fmt.Errorf("fields \"request\", \"good\" and \"bad\" are required")
	case w.Semantic && (len(w.Want) > 0 || len(w.GoodWant) > 0):
		return Row{}, fmt.Errorf("a semantic row carries no automated expectations")
	case !w.Semantic && len(w.Want) == 0:
		return Row{}, fmt.Errorf("field \"want\" needs at least one finding, or mark the row semantic")
	}
	tmpl, err := protocol.Decode(w.Request, protocol.OpTemplate)
	if err != nil {
		return Row{}, fmt.Errorf("request: %w", err)
	}
	row := Row{ID: *w.ID, Semantic: w.Semantic}
	if row.Good, err = tmpl.WithCandidate(*w.Good); err != nil {
		return Row{}, fmt.Errorf("good: %w", err)
	}
	if row.Bad, err = tmpl.WithCandidate(*w.Bad); err != nil {
		return Row{}, fmt.Errorf("bad: %w", err)
	}
	if row.Want, err = wants(w.Want); err != nil {
		return Row{}, fmt.Errorf("want: %w", err)
	}
	if row.GoodWant, err = wants(w.GoodWant); err != nil {
		return Row{}, fmt.Errorf("good_want: %w", err)
	}
	return row, nil
}

func wants(in []wireWant) ([]Want, error) {
	out := make([]Want, 0, len(in))
	for i, w := range in {
		if w.Code == nil || w.Level == nil || w.Side == nil || w.Start == nil || w.End == nil {
			return nil, fmt.Errorf("item %d needs code, level, side, start and end", i)
		}
		if !slices.Contains([]protocol.Level{protocol.LevelNote, protocol.LevelReview, protocol.LevelBlock}, *w.Level) ||
			(*w.Side != protocol.SideSource && *w.Side != protocol.SideCandidate) ||
			*w.Start < 0 || *w.End < *w.Start {
			return nil, fmt.Errorf("item %d has an invalid level, side or range", i)
		}
		out = append(out, Want{Code: *w.Code, Level: *w.Level, Side: *w.Side, Start: *w.Start, End: *w.End})
	}
	return out, nil
}

// Result explains one failed row.
type Result struct {
	ID          string             `json:"id"`
	Missing     []Want             `json:"missing,omitzero"`      // required on bad, not produced
	Unexpected  []protocol.Finding `json:"unexpected,omitzero"`   // produced on good, not labelled
	GoodMissing []Want             `json:"good_missing,omitzero"` // labelled on good, not produced
}

func (r Result) failed() bool {
	return len(r.Missing)+len(r.Unexpected)+len(r.GoodMissing) > 0
}

// Report is the outcome of one evaluation.
type Report struct {
	Version     int      `json:"version"`
	Cases       int      `json:"cases"`
	Scored      int      `json:"scored"`
	Ungraded    int      `json:"ungraded"`
	UngradedIDs []string `json:"ungraded_ids,omitzero"`
	Passed      int      `json:"passed"`
	Failed      int      `json:"failed"`
	Failures    []Result `json:"failures"`
}

// Workers is min(8, GOMAXPROCS, cases).
func Workers(cases int) int {
	return max(1, min(maxWorkers, runtime.GOMAXPROCS(0), cases))
}

// Run scores the rows on a fixed pool of workers. Results are stored by
// input index, so the report is identical for any worker count. A
// cancelled context yields an error and no partial score.
func Run(ctx context.Context, rows []Row, workers int) (Report, error) {
	rep := Report{Version: protocol.Version, Cases: len(rows), Failures: []Result{}}
	var scored []Row
	for _, r := range rows {
		if r.Semantic {
			rep.Ungraded++
			rep.UngradedIDs = append(rep.UngradedIDs, r.ID)
			continue
		}
		scored = append(scored, r)
	}
	results := make([]Result, len(scored))
	jobs := make(chan int)
	var wg sync.WaitGroup
	for range max(1, workers) {
		wg.Go(func() {
			for i := range jobs {
				results[i] = score(scored[i])
			}
		})
	}
feed:
	for i := range scored {
		select {
		case jobs <- i:
		case <-ctx.Done():
			break feed
		}
	}
	close(jobs)
	wg.Wait()
	if err := ctx.Err(); err != nil {
		return Report{}, fmt.Errorf("evaluation cancelled: %w", err)
	}
	rep.Scored = len(scored)
	for _, r := range results {
		if r.failed() {
			rep.Failures = append(rep.Failures, r)
		}
	}
	rep.Failed = len(rep.Failures)
	rep.Passed = rep.Scored - rep.Failed
	return rep, nil
}

func score(row Row) Result {
	res := Result{ID: row.ID}
	good := check.Check(row.Good)
	for _, f := range good {
		if !slices.ContainsFunc(row.GoodWant, func(w Want) bool { return w.matches(f) }) {
			res.Unexpected = append(res.Unexpected, f)
		}
	}
	res.GoodMissing = missing(row.GoodWant, good)
	res.Missing = missing(row.Want, check.Check(row.Bad))
	return res
}

func missing(want []Want, got []protocol.Finding) []Want {
	var out []Want
	for _, w := range want {
		if !slices.ContainsFunc(got, w.matches) {
			out = append(out, w)
		}
	}
	return out
}
