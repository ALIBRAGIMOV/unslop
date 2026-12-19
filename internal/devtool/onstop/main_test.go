package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// project makes a throwaway module whose check passes or fails, so the hook
// runs end to end against something it does not own.
func project(t *testing.T, pass bool) string {
	t.Helper()
	dir := t.TempDir()
	code := "1"
	if pass {
		code = "0"
	}
	files := map[string]string{
		"go.mod":                         "module scratch\n\ngo 1.27\n",
		"internal/devtool/check/main.go": "package main\n\nimport (\n\t\"fmt\"\n\t\"os\"\n)\n\nfunc main() {\n\tfmt.Println(\"FAIL go test -race\")\n\tos.Exit(" + code + ")\n}\n",
	}
	for name, body := range files {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func hook(t *testing.T) (int, string, string) {
	t.Helper()
	var out, errOut bytes.Buffer
	code := run(t.Context(), &out, &errOut)
	return code, out.String(), errOut.String()
}

func TestOutsideTheCloudItDoesNothing(t *testing.T) {
	t.Setenv("CLAUDE_CODE_REMOTE", "")
	t.Setenv("CLAUDE_PROJECT_DIR", project(t, false))
	if code, out, errOut := hook(t); code != 0 || out != "" || errOut != "" {
		t.Errorf("local run = %d %q %q, want 0 and silence", code, out, errOut)
	}
}

func TestMissingProjectDirSendsClaudeBack(t *testing.T) {
	t.Setenv("CLAUDE_CODE_REMOTE", "true")
	t.Setenv("CLAUDE_PROJECT_DIR", "")
	if code, _, errOut := hook(t); code != 2 || !strings.Contains(errOut, "CLAUDE_PROJECT_DIR") {
		t.Errorf("run without a project = %d %q, want 2 and a reason", code, errOut)
	}
}

func TestPassingChecksLetClaudeStop(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("TMPDIR", tmp)
	t.Setenv("CLAUDE_CODE_REMOTE", "true")
	t.Setenv("CLAUDE_PROJECT_DIR", project(t, true))
	if err := os.WriteFile(filepath.Join(tmp, "check.tries"), []byte("try\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if code, out, errOut := hook(t); code != 0 || out != "" {
		t.Fatalf("passing checks = %d %q %q, want 0", code, out, errOut)
	}
	if _, err := os.Stat(filepath.Join(tmp, "check.tries")); err == nil {
		t.Error("a pass must reset the tries")
	}
}

func TestFailingChecksSendClaudeBackThreeTimes(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("TMPDIR", tmp)
	t.Setenv("CLAUDE_CODE_REMOTE", "true")
	t.Setenv("CLAUDE_PROJECT_DIR", project(t, false))
	for try := 1; try <= maxTries; try++ {
		code, out, errOut := hook(t)
		if code != 2 || out != "Checks failed\n" || !strings.Contains(errOut, "FAIL go test -race") || !strings.Contains(errOut, "don't work around it") {
			t.Fatalf("try %d = %d %q %q, want 2 with the failure on stderr", try, code, out, errOut)
		}
	}
	code, out, _ := hook(t)
	if code != 0 || !strings.Contains(out, "systemMessage") {
		t.Errorf("fourth failure = %d %q, want 0 with a system message", code, out)
	}
	if _, err := os.Stat(filepath.Join(tmp, "check.tries")); err == nil {
		t.Error("giving up must reset the tries")
	}
	if log, err := os.ReadFile(filepath.Join(tmp, "check.log")); err != nil || !strings.Contains(string(log), "FAIL") {
		t.Errorf("check.log = %q, %v; want the check output", log, err)
	}
}

func TestTail(t *testing.T) {
	s := "1\n2\n3\n4\n"
	if got := tail(s, 2, 100); got != "3\n4" {
		t.Errorf("tail(lines 2) = %q, want 3 and 4", got)
	}
	if got := tail(s, 10, 3); got != "3\n4" {
		t.Errorf("tail(bytes 3) = %q, want the last 3 bytes", got)
	}
}
