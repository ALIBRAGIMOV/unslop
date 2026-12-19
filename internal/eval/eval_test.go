package eval

import (
	"context"
	"encoding/json/v2"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const (
	unitRow = `{"id":"unit-01","request":{"version":2,"mode":"edit","channel":"technical","format":"plain","source":"Upload 5 MB."},"good":"Upload 5 MB.","bad":"Upload 5 Mb.","want":[{"code":"unit_case","level":"review","side":"candidate","start":9,"end":11}]}`
	// The role is wrong and a number is rewritten. Crediting the number
	// change for the role change must fail.
	wrongReason  = `{"id":"role","request":{"version":2,"mode":"draft","channel":"interview","format":"plain","source":"I wrote the tests for our Go service. It has 12 packages."},"good":"I wrote our Go service’s tests. It has 12 packages.","bad":"I built our Go service. It has a dozen packages.","want":[{"code":"quantity_changed","level":"review","side":"candidate","start":31,"end":39}]}`
	rightReason  = `{"id":"role","request":{"version":2,"mode":"draft","channel":"interview","format":"plain","source":"I wrote the tests for our Go service. It has 12 packages."},"good":"I wrote our Go service’s tests. It has 12 packages.","bad":"I built our Go service. It has a dozen packages.","want":[{"code":"actor_changed","level":"review","side":"candidate","start":2,"end":7}]}`
	semanticRow  = `{"id":"cause","semantic":true,"request":{"version":2,"mode":"edit","channel":"technical","format":"plain","source":"It failed after the rollout."},"good":"It failed after the rollout.","bad":"It failed because of the rollout."}`
	noisyControl = `{"id":"noisy","request":{"version":2,"mode":"edit","channel":"message","format":"plain","source":"Meet Friday."},"good":"Meet Monday.","bad":"Meet Sunday.","want":[{"code":"time_changed","level":"review","side":"candidate","start":5,"end":11}]}`
	labelled     = `{"id":"labelled","request":{"version":2,"mode":"edit","channel":"message","format":"plain","source":"Meet Friday."},"good":"Meet Friday!","bad":"Meet Sunday.","want":[{"code":"time_changed","level":"review","side":"candidate","start":5,"end":11}],"good_want":[{"code":"time_changed","level":"review","side":"candidate","start":5,"end":11}]}`
)

func evaluate(t *testing.T, jsonl string, workers int) Report {
	t.Helper()
	rows, err := Parse([]byte(jsonl))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	rep, err := Run(t.Context(), rows, workers)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	return rep
}

func TestRunScoresByReasonAndLocation(t *testing.T) {
	cases := []struct {
		name                     string
		jsonl                    string
		scored, passed, ungraded int
	}{
		{"right reason", unitRow + "\n" + rightReason, 2, 2, 0},
		{"number cannot stand in for role", wrongReason, 1, 0, 0},
		{"semantic is counted, not scored", unitRow + "\n\n" + semanticRow + "\n", 1, 1, 1},
		{"noisy control fails", noisyControl, 1, 0, 0},
		{"labelled control must still show its label", labelled, 1, 0, 0},
	}
	for _, c := range cases {
		rep := evaluate(t, c.jsonl, 2)
		if rep.Scored != c.scored || rep.Passed != c.passed || rep.Ungraded != c.ungraded || rep.Failed != c.scored-c.passed {
			t.Errorf("%s: scored %d passed %d failed %d ungraded %d; want %d %d %d %d", c.name,
				rep.Scored, rep.Passed, rep.Failed, rep.Ungraded, c.scored, c.passed, c.scored-c.passed, c.ungraded)
		}
	}
	rep := evaluate(t, wrongReason, 1)
	if f := rep.Failures[0]; len(f.Missing) != 1 || f.Missing[0].Code != "quantity_changed" {
		t.Errorf("failure detail = %+v, want the missing quantity_changed", f)
	}
	rep = evaluate(t, noisyControl, 1)
	if f := rep.Failures[0]; len(f.Unexpected) == 0 {
		t.Errorf("failure detail = %+v, want unexpected findings on the control", f)
	}
}

func TestReportIsTheSameForAnyWorkerCount(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "..", "acceptance", "testdata", "eval.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	jsonl := string(data) + wrongReason + "\n" + noisyControl + "\n"
	want, err := json.Marshal(evaluate(t, jsonl, 1))
	if err != nil {
		t.Fatal(err)
	}
	for _, w := range []int{2, 8, 64} {
		got, err := json.Marshal(evaluate(t, jsonl, w))
		if err != nil {
			t.Fatal(err)
		}
		if string(got) != string(want) {
			t.Errorf("report with %d workers differs from 1 worker", w)
		}
	}
}

func TestRunCancelledGivesNoScore(t *testing.T) {
	rows, err := Parse([]byte(strings.Repeat(unitRow+"\n", 1)))
	if err != nil {
		t.Fatal(err)
	}
	for i := range 200 {
		r := rows[0]
		r.ID = r.ID + string(rune('a'+i%26)) + strings.Repeat("x", i/26)
		rows = append(rows, r)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if rep, err := Run(ctx, rows, 1); err == nil {
		t.Errorf("Run after cancel = %+v, nil; want an error and no report", rep)
	}
}

func TestParseRejects(t *testing.T) {
	cases := map[string]string{
		"duplicate id":      unitRow + "\n" + unitRow,
		"no id":             strings.Replace(unitRow, `"id":"unit-01",`, "", 1),
		"blank id":          strings.Replace(unitRow, `"id":"unit-01"`, `"id":" "`, 1),
		"no bad":            strings.Replace(unitRow, `"bad":"Upload 5 Mb.",`, "", 1),
		"no want":           strings.Replace(unitRow, `,"want":[{"code":"unit_case","level":"review","side":"candidate","start":9,"end":11}]`, "", 1),
		"semantic and want": strings.Replace(unitRow, `"id":"unit-01",`, `"id":"unit-01","semantic":true,`, 1),
		"candidate in req":  strings.Replace(unitRow, `"source":"Upload 5 MB."}`, `"source":"Upload 5 MB.","candidate":"x"}`, 1),
		"blank good":        strings.Replace(unitRow, `"good":"Upload 5 MB."`, `"good":" "`, 1),
		"blank bad":         strings.Replace(unitRow, `"bad":"Upload 5 Mb."`, `"bad":""`, 1),
		"bad level":         strings.Replace(unitRow, `"level":"review"`, `"level":"warn"`, 1),
		"bad side":          strings.Replace(unitRow, `"side":"candidate"`, `"side":"both"`, 1),
		"bad range":         strings.Replace(unitRow, `"start":9,"end":11`, `"start":11,"end":9`, 1),
		"incomplete want":   strings.Replace(unitRow, `"start":9,`, "", 1),
		"bad good_want":     strings.Replace(labelled, `"good_want":[{"code":"time_changed","level":"review"`, `"good_want":[{"code":"time_changed","level":"loud"`, 1),
		"unknown field":     strings.Replace(unitRow, `"id":"unit-01",`, `"id":"unit-01","note":"x",`, 1),
		"not json":          "{",
	}
	for name, in := range cases {
		if _, err := Parse([]byte(in)); err == nil {
			t.Errorf("%s: Parse = nil, want an error", name)
		}
	}
	if _, err := Parse([]byte(strings.Repeat(" ", MaxInput+1))); err == nil {
		t.Error("Parse of an oversized input = nil, want an error")
	}
}

func TestWorkers(t *testing.T) {
	if w := Workers(0); w != 1 {
		t.Errorf("Workers(0) = %d, want 1", w)
	}
	if w := Workers(1); w != 1 {
		t.Errorf("Workers(1) = %d, want 1", w)
	}
	if w := Workers(1000); w < 1 || w > 8 {
		t.Errorf("Workers(1000) = %d, want 1 to 8", w)
	}
}
