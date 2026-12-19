// Command check runs the checks a change must pass before a pull request,
// from a fresh clone, in a few minutes: formatting, vet, the race-enabled
// test suite and the fixture evaluation. It runs every check, prints a
// short list of what failed, and exits 1 if anything did. CI also runs the
// slower fuzzing and benchmarks.
//
//	go run ./internal/devtool/check
package main

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"
)

func main() {
	os.Exit(run(context.Background()))
}

type step struct {
	name  string
	cmd   func(context.Context) *exec.Cmd
	stdin string // a file to send on stdin
	// clean reports success from the output when the exit code cannot.
	clean func(output string) bool
}

func steps() []step {
	return []step{
		{name: "gofmt", cmd: func(ctx context.Context) *exec.Cmd { return exec.CommandContext(ctx, "gofmt", "-l", ".") },
			clean: func(out string) bool { return strings.TrimSpace(out) == "" }},
		{name: "go vet", cmd: func(ctx context.Context) *exec.Cmd { return exec.CommandContext(ctx, "go", "vet", "./...") }},
		{name: "go test -race", cmd: func(ctx context.Context) *exec.Cmd {
			return exec.CommandContext(ctx, "go", "test", "-race", "-count=1", "./...")
		}},
		{name: "unslop eval", stdin: "acceptance/testdata/eval.jsonl", cmd: func(ctx context.Context) *exec.Cmd {
			return exec.CommandContext(ctx, "go", "run", "./cmd/unslop", "eval")
		}},
	}
}

func run(ctx context.Context) int {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()
	var failed []string
	for _, s := range steps() {
		start := time.Now()
		out, err := s.output(ctx)
		ok := err == nil && (s.clean == nil || s.clean(string(out)))
		status := "ok  "
		if !ok {
			status = "FAIL"
			failed = append(failed, s.name)
		}
		fmt.Printf("%s %-14s %5.1fs\n", status, s.name, time.Since(start).Seconds())
		if !ok {
			fmt.Println(indent(string(out)))
		}
	}
	if len(failed) > 0 {
		fmt.Printf("\nFailed: %s\n", strings.Join(failed, ", "))
		return 1
	}
	fmt.Println("\nAll checks passed.")
	return 0
}

// output runs the step with its stdin file, if any, and returns the combined
// output.
func (s step) output(ctx context.Context) ([]byte, error) {
	c := s.cmd(ctx)
	if s.stdin != "" {
		data, err := os.ReadFile(s.stdin)
		if err != nil {
			return nil, err
		}
		c.Stdin = bytes.NewReader(data)
	}
	return c.CombinedOutput()
}

func indent(s string) string {
	s = strings.TrimRight(s, "\n")
	if s == "" {
		return "    (no output)"
	}
	return "    " + strings.ReplaceAll(s, "\n", "\n    ")
}
