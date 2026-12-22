package cli

import (
	"bytes"
	"encoding/json/v2"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ALIBRAGIMOV/unslop/skills"
)

func runCLI(t *testing.T, stdin string, args ...string) (int, string, string) {
	t.Helper()
	var out, errOut bytes.Buffer
	code := Run(t.Context(), args, strings.NewReader(stdin), &out, &errOut)
	return code, out.String(), errOut.String()
}

func TestCommandsAndExitCodes(t *testing.T) {
	check := `{"version":2,"mode":"edit","channel":"message","format":"plain","source":"Meet Friday.","candidate":"%s"}`
	cases := []struct {
		name  string
		args  []string
		stdin string
		code  int
		out   string
	}{
		{"no args", nil, "", 3, ""},
		{"help", []string{"--help"}, "", 0, "Usage:"},
		{"unknown", []string{"rewrite"}, "", 3, ""},
		{"clear", []string{"check"}, strings.Replace(check, "%s", "Meet Friday.", 1), 0, `"status":"clear"`},
		{"review", []string{"check"}, strings.Replace(check, "%s", "Meet Monday.", 1), 1, `"status":"review"`},
		{"passages", []string{"check"}, strings.Replace(check, "%s", "Meet Monday.", 1), 1, `"text":"Monday"`},
		{"ask", []string{"check"}, `{"version":2,"mode":"draft","channel":"message","format":"plain","source":"Two tests shared a folder. The fix is in.","ask":"Can I merge?","candidate":"Two tests shared a folder. The fix is in."}`, 0, `"code":"answer_late"`},
		{"block", []string{"check"}, strings.Replace(check, `"%s"}`, `"Meet Friday.","max_words":1}`, 1), 2, `"status":"block"`},
		{"error", []string{"check"}, `{}`, 3, `"status":"error"`},
		{"stray argument", []string{"check", "text"}, "", 3, "unexpected argument"},
		{"bad flag", []string{"check", "--fast"}, "", 3, `"status":"error"`},
		{"negative offset", []string{"check", "--offset", "-1"}, "", 3, "must not be negative"},
		{"negative clean offset", []string{"clean", "--offset", "-1"}, "", 3, "must not be negative"},
		{"too large", []string{"check"}, strings.Repeat(" ", 1<<20+1), 3, "exceeds"},
		{"version", []string{"version"}, "", 0, `"protocols":[2]`},
		{"preview clear", []string{"clean"}, `{"version":2,"mode":"clean","channel":"message","format":"plain","source":"Fine."}`, 0, `"status":"clear","removable":0`},
		{"preview review", []string{"clean"}, `{"version":2,"mode":"clean","channel":"message","format":"plain","source":"to\u200bmorrow"}`, 0, `"status":"review","removable":1`},
		{"apply", []string{"clean", "--apply"}, `{"version":2,"mode":"clean","channel":"message","format":"plain","source":"to\u200bmorrow","edits":[{"start":2,"end":5,"before":"\u200b","after":""}]}`, 0, `"candidate":"tomorrow"`},
		{"apply rejected", []string{"clean", "--apply"}, `{"version":2,"mode":"clean","channel":"message","format":"plain","source":"tomorrow","edits":[{"start":0,"end":1,"before":"t","after":""}]}`, 2, `"edit_not_allowed"`},
		{"brief", []string{"brief"}, `{"version":2,"mode":"draft","channel":"technical","format":"markdown","source":"See <b>x</b> to\u200bday."}`, 0, `"unsupported_format"`},
		{"brief warns", []string{"brief"}, `{"version":2,"mode":"draft","channel":"message","format":"plain","source":"to\u200bday"}`, 0, `invisible mark`},
		{"brief error", []string{"brief"}, `{"version":2}`, 3, `"status":"error"`},
		{"eval invalid", []string{"eval"}, `{`, 3, `"status":"error"`},
		{"eval empty", []string{"eval"}, ``, 1, `"scored":0`},
	}
	for _, c := range cases {
		code, out, _ := runCLI(t, c.stdin, c.args...)
		if code != c.code || !strings.Contains(out, c.out) {
			t.Errorf("%s: unslop %v = exit %d\n%s\nwant exit %d containing %q", c.name, c.args, code, out, c.code, c.out)
		}
	}
}

func TestHelpForEveryCommand(t *testing.T) {
	for _, args := range [][]string{{"check"}, {"clean"}, {"clean", "--apply"}, {"brief"}, {"eval"}, {"setup"}} {
		code, out, _ := runCLI(t, "", append(args, "-h")...)
		if code != 0 || !strings.Contains(out, "Usage: unslop "+args[0]) || !strings.Contains(out, "Exit codes") {
			t.Errorf("%v -h = exit %d\n%s", args, code, out)
		}
	}
	_, applyHelp, _ := runCLI(t, "", "clean", "--apply", "--help")
	if !strings.Contains(applyHelp, `"edits":[`) {
		t.Errorf("clean --apply --help must show an apply example:\n%s", applyHelp)
	}
}

func TestErrorsGoToBothStreams(t *testing.T) {
	code, out, errOut := runCLI(t, `{"version":3}`, "check")
	var resp struct {
		Status string `json:"status"`
		Error  string `json:"error"`
	}
	if err := json.Unmarshal([]byte(out), &resp); err != nil || code != 3 || resp.Status != "error" || !strings.Contains(errOut, resp.Error) {
		t.Errorf("exit %d stdout %q stderr %q; want exit 3, a JSON error, and the same message on stderr", code, out, errOut)
	}
}

func TestBuildIdentifiesTheBinary(t *testing.T) {
	if b := build(); b == "" {
		t.Error("build() is empty")
	}
	if got := truncate(strings.Repeat("é", 40)); len(got) > 40 || !strings.HasSuffix(got, "…") {
		t.Errorf("truncate = %q, want a short valid prefix", got)
	}
	if got := truncate("short"); got != "short" {
		t.Errorf("truncate(short) = %q", got)
	}
}

// pathWithUnslop builds the real binary into a directory and makes it the
// whole PATH, so setup's probe runs the code under test.
func pathWithUnslop(t *testing.T) {
	t.Helper()
	dir := t.TempDir()
	cmd := exec.CommandContext(t.Context(), "go", "build", "-o", filepath.Join(dir, "unslop"), "github.com/ALIBRAGIMOV/unslop/cmd/unslop")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	t.Setenv("PATH", dir)
}

func TestSetup(t *testing.T) {
	pathWithUnslop(t)
	home := t.TempDir()
	t.Setenv("HOME", home)
	skill := filepath.Join(home, ".claude", "skills", "unslop", "SKILL.md")

	if code, out, errOut := runCLI(t, "", "setup", "claude"); code != 0 || !strings.Contains(out, "Installed") {
		t.Fatalf("setup claude = exit %d %q %q", code, out, errOut)
	}
	got, err := os.ReadFile(skill)
	if err != nil || string(got) != skills.Unslop {
		t.Fatalf("installed skill = %v, want the embedded SKILL.md", err)
	}
	if code, out, _ := runCLI(t, "", "setup", "claude"); code != 0 || !strings.Contains(out, "already installed") {
		t.Errorf("second setup = exit %d %q, want already installed", code, out)
	}
	if err := os.WriteFile(skill, []byte("---\nname: unslop\n---\nsomeone else's skill\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if code, _, errOut := runCLI(t, "", "setup", "claude"); code != 3 || !strings.Contains(errOut, "left in place") {
		t.Errorf("setup over a different skill = exit %d %q, want a refusal", code, errOut)
	}
	if got, err := os.ReadFile(skill); err != nil || !strings.Contains(string(got), "someone else's skill") {
		t.Errorf("setup overwrote an existing skill: %v", err)
	}

	project := t.TempDir()
	if code, out, errOut := runCLI(t, "", "setup", "--project", project, "codex"); code != 0 || !strings.Contains(out, "Codex") {
		t.Fatalf("setup codex --project = exit %d %q %q", code, out, errOut)
	}
	if _, err := os.Stat(filepath.Join(project, ".agents", "skills", "unslop", "SKILL.md")); err != nil {
		t.Errorf("codex skill missing: %v", err)
	}
	if err := os.MkdirAll(filepath.Join(project, ".claude", "skills", "unslop"), 0o750); err != nil {
		t.Fatal(err)
	}
	if code, _, errOut := runCLI(t, "", "setup", "claude", "--project", project); code != 3 || !strings.Contains(errOut, "without a SKILL.md") {
		t.Errorf("setup into an existing folder = exit %d %q, want a refusal", code, errOut)
	}
}

func TestSetupRefusals(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("PATH", t.TempDir())
	cases := map[string][]string{
		"no host":      {"setup"},
		"bad host":     {"setup", "vim"},
		"extra":        {"setup", "claude", "more"},
		"bad flag":     {"setup", "--force", "claude"},
		"not on PATH":  {"setup", "claude"},
		"missing root": {"setup", "codex", "--project", filepath.Join(t.TempDir(), "absent")},
	}
	for name, args := range cases {
		if code, _, errOut := runCLI(t, "", args...); code != 3 || errOut == "" {
			t.Errorf("%s: unslop %v = exit %d, stderr %q; want exit 3 with a reason", name, args, code, errOut)
		}
	}
	if _, err := os.Stat(filepath.Join(os.Getenv("HOME"), ".claude")); err == nil {
		t.Error("a refused setup must not create anything")
	}
}

// The plugin manifest carries its own version field, which must not drift
// from the binary's release.
func TestPluginManifestMatchesRelease(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("..", "..", ".claude-plugin", "plugin.json"))
	if err != nil {
		t.Fatal(err)
	}
	var manifest struct {
		Version string `json:"version"`
	}
	if err := json.Unmarshal(b, &manifest); err != nil || manifest.Version != release {
		t.Errorf("plugin.json version = %q, %v; want the release %q", manifest.Version, err, release)
	}
}
