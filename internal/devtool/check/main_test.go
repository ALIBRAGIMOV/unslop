package main

import "testing"

func TestGofmtStepIsCleanOnlyWithoutOutput(t *testing.T) {
	gofmt := steps()[0]
	if gofmt.name != "gofmt" || !gofmt.clean("") || !gofmt.clean(" \n") || gofmt.clean("internal/x.go\n") {
		t.Error("the gofmt step must pass on empty output and fail when files are listed")
	}
	for _, s := range steps()[1:] {
		if s.clean != nil {
			t.Errorf("step %s must rely on its exit code", s.name)
		}
	}
	if eval := steps()[3]; eval.stdin != "acceptance/testdata/eval.jsonl" {
		t.Errorf("eval step reads %q, want the fixtures", eval.stdin)
	}
}

func TestIndent(t *testing.T) {
	if got := indent("a\nb\n"); got != "    a\n    b" {
		t.Errorf("indent = %q", got)
	}
	if got := indent(""); got != "    (no output)" {
		t.Errorf("indent(empty) = %q", got)
	}
}
