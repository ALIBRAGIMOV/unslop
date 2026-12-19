// Command onstop is the Stop hook for cloud sessions, a Go port of the hook
// in "Rethinking Claude Code best practices" (claude.dev, December 2026).
// It runs the repository checks when Claude wants to stop: exit 0 lets it
// stop, exit 2 sends it back with the failure on stderr. After three failed
// tries it lets the session stop with a system message, so a check that can
// never pass cannot keep a session busy. Outside a cloud session it does
// nothing, because hooks run outside the sandbox.
package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

const maxTries = 3

func main() {
	os.Exit(run(context.Background(), os.Stdout, os.Stderr))
}

func run(ctx context.Context, stdout, stderr io.Writer) int {
	if os.Getenv("CLAUDE_CODE_REMOTE") != "true" {
		return 0
	}
	dir := os.Getenv("CLAUDE_PROJECT_DIR")
	if dir == "" {
		return report(stderr, 2, "CLAUDE_PROJECT_DIR is not set")
	}
	logPath := filepath.Join(os.TempDir(), "check.log")
	triesPath := filepath.Join(os.TempDir(), "check.tries")

	cmd := exec.CommandContext(ctx, "go", "run", "./internal/devtool/check")
	cmd.Dir = dir
	var log bytes.Buffer
	cmd.Stdout, cmd.Stderr = &log, &log
	checkErr := cmd.Run()
	// The log and the tries file only help the next run; failing to keep
	// them must not change what this run decides.
	var notes []error
	if err := os.WriteFile(logPath, log.Bytes(), 0o600); err != nil {
		notes = append(notes, fmt.Errorf("writing the check log: %w", err))
	}
	if checkErr == nil {
		notes = append(notes, forget(triesPath))
		return report(stderr, 0, joined(notes))
	}
	tries, err := recordTry(triesPath)
	notes = append(notes, err)
	if tries > maxTries {
		notes = append(notes, forget(triesPath))
		report(stdout, 0, `{"systemMessage": "the repository checks are still failing after three tries"}`)
		return report(stderr, 0, joined(notes))
	}
	report(stderr, 2, joined(notes),
		"go run ./internal/devtool/check failed:",
		tail(log.String(), 80, 8000),
		"If a check is wrong or you can't reach something, don't work around it. Say what's blocking you.")
	return report(stdout, 2, "Checks failed")
}

// report writes the non-empty lines and returns code. A failed write is
// reported through the exit code alone, which is all a hook has left.
func report(w io.Writer, code int, lines ...string) int {
	var b strings.Builder
	for _, l := range lines {
		if l != "" {
			b.WriteString(l + "\n")
		}
	}
	if _, err := io.WriteString(w, b.String()); err != nil && code == 0 {
		return 1
	}
	return code
}

func joined(errs []error) string {
	if err := errors.Join(errs...); err != nil {
		return err.Error()
	}
	return ""
}

// forget removes the tries file; a missing file is fine.
func forget(path string) error {
	if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("removing the tries file: %w", err)
	}
	return nil
}

// recordTry appends one line to the tries file and returns how many lines
// it now has.
func recordTry(path string) (int, error) {
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return 1, err
	}
	if _, err := f.WriteString("try\n"); err != nil {
		return 1, errors.Join(err, f.Close())
	}
	if err := f.Close(); err != nil {
		return 1, err
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return 1, err
	}
	return strings.Count(string(b), "\n"), nil
}

// tail keeps the last lines and then the last bytes, like tail -n | tail -c.
func tail(s string, lines, maxBytes int) string {
	parts := strings.Split(strings.TrimRight(s, "\n"), "\n")
	if len(parts) > lines {
		parts = parts[len(parts)-lines:]
	}
	out := strings.Join(parts, "\n")
	if len(out) > maxBytes {
		out = out[len(out)-maxBytes:]
	}
	return out
}
