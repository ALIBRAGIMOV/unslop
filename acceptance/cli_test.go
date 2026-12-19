// Package acceptance_test drives the built unslop executable the way a host
// does: JSON on stdin, JSON on stdout, and a meaningful exit code.
package acceptance_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/ALIBRAGIMOV/unslop/internal/cli"
)

type finding struct {
	Code    string   `json:"code"`
	Level   string   `json:"level"`
	Side    string   `json:"side"`
	Start   int      `json:"start"`
	End     int      `json:"end"`
	Actions []action `json:"actions"`
	Reason  string   `json:"reason"`
}

type action struct {
	Name string `json:"name"`
	Edit edit   `json:"edit"`
}

type edit struct {
	Start  int    `json:"start"`
	End    int    `json:"end"`
	Before string `json:"before"`
	After  string `json:"after"`
}

type response struct {
	Version   int       `json:"version"`
	Status    string    `json:"status"`
	Error     string    `json:"error"`
	Words     int       `json:"words"`
	Findings  []finding `json:"findings"`
	Total     int       `json:"total"`
	Truncated bool      `json:"truncated"`
	Candidate string    `json:"candidate"`
	Edits     []edit    `json:"edits"`
	Removable int       `json:"removable"`
	Protocols []int     `json:"protocols"`
	Scored    int       `json:"scored"`
	Ungraded  int       `json:"ungraded"`
	Failed    int       `json:"failed"`
	Guide     string    `json:"guide"`
}

// buildCLI builds the executable once per test into a private directory.
func buildCLI(t *testing.T) string {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "unslop")
	cmd := exec.CommandContext(t.Context(), "go", "build", "-o", bin, "github.com/ALIBRAGIMOV/unslop/cmd/unslop")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	return bin
}

func run(t *testing.T, bin, stdin string, args ...string) (int, string, string) {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), bin, args...)
	cmd.Stdin = strings.NewReader(stdin)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	if exitErr, ok := errors.AsType[*exec.ExitError](err); ok {
		return exitErr.ExitCode(), stdout.String(), stderr.String()
	}
	if err != nil {
		t.Fatalf("running %v: %v", args, err)
	}
	return 0, stdout.String(), stderr.String()
}

func decode(t *testing.T, stdout string) response {
	t.Helper()
	var r response
	if err := json.Unmarshal([]byte(stdout), &r); err != nil {
		t.Fatalf("stdout is not one JSON object: %v\n%s", err, stdout)
	}
	return r
}

func request(t *testing.T, fields map[string]any) string {
	t.Helper()
	base := map[string]any{"version": 2, "mode": "edit", "channel": "message", "format": "plain"}
	maps.Copy(base, fields)
	b, err := json.Marshal(base)
	if err != nil {
		t.Fatalf("encoding request: %v", err)
	}
	return string(b)
}

func codes(fs []finding) []string {
	out := make([]string, 0, len(fs))
	for _, f := range fs {
		out = append(out, f.Code)
	}
	return out
}

func hasFinding(fs []finding, code, side string, start, end int) bool {
	for _, f := range fs {
		if f.Code == code && f.Side == side && f.Start == start && f.End == end {
			return true
		}
	}
	return false
}

// The first milestone: one anonymised recruiter reply, checked in one call.
func TestFirstMilestoneRecruiterReply(t *testing.T) {
	bin := buildCLI(t)
	notes := "I wrote tests for Go service. Team built it. Two timeouts in staging. No production data."

	good := request(t, map[string]any{"mode": "draft", "channel": "interview", "source": notes,
		"candidate": "The team built the service. I wrote the tests. We saw two timeouts in staging. We don’t have production data yet."})
	code, out, _ := run(t, bin, good, "check")
	if r := decode(t, out); code != 0 || r.Status != "clear" || len(r.Findings) != 0 {
		t.Errorf("accurate answer: exit %d, status %q, findings %v; want exit 0, clear, none", code, r.Status, codes(r.Findings))
	}

	bad := request(t, map[string]any{"mode": "draft", "channel": "interview", "source": notes,
		"candidate": "I built a reliable Go service and reduced production timeouts."})
	code, out, _ = run(t, bin, bad, "check")
	r := decode(t, out)
	if code != 1 || r.Status != "review" {
		t.Errorf("polished but inaccurate answer: exit %d, status %q; want exit 1, review", code, r.Status)
	}
	if !hasFinding(r.Findings, "actor_changed", "candidate", 2, 7) {
		t.Errorf("polished answer findings %v; want actor_changed on \"built\" [2,7)", r.Findings)
	}
}

// Section 6: changing how a number is written must not mask, or stand in
// for, a change of role.
func TestRoleCasesCannotHideBehindNumbers(t *testing.T) {
	bin := buildCLI(t)
	source := "I wrote the tests for our Go service. It has 12 packages."
	cases := []struct {
		candidate string
		exit      int
		want      []string
	}{
		{"I wrote our Go service’s tests. It has 12 packages.", 0, nil},
		{"I built our Go service. It has 12 packages.", 1, []string{"actor_changed"}},
		{"I built our Go service. It has a dozen packages.", 1, []string{"actor_changed"}},
		{"I wrote our Go service’s tests. It has a dozen packages.", 0, nil},
	}
	for _, c := range cases {
		code, out, _ := run(t, bin, request(t, map[string]any{"mode": "draft", "channel": "interview", "source": source, "candidate": c.candidate}), "check")
		r := decode(t, out)
		got := codes(r.Findings)
		if code != c.exit || strings.Join(got, ",") != strings.Join(c.want, ",") {
			t.Errorf("check(%q) = exit %d, findings %v; want exit %d, findings %v", c.candidate, code, got, c.exit, c.want)
		}
	}
}

func TestCleanOriginalSurvives(t *testing.T) {
	bin := buildCLI(t)
	text := "Could you review this by Friday?"
	code, out, _ := run(t, bin, request(t, map[string]any{"source": text, "candidate": text}), "check")
	if r := decode(t, out); code != 0 || r.Status != "clear" || len(r.Findings) != 0 || r.Words != 6 {
		t.Errorf("identical message: exit %d, status %q, findings %v, words %d; want 0, clear, none, 6", code, r.Status, codes(r.Findings), r.Words)
	}
}

func TestLocksBlockDelivery(t *testing.T) {
	bin := buildCLI(t)
	code, out, _ := run(t, bin, request(t, map[string]any{"source": "I use Go.", "candidate": "I use Google.", "terms": []string{"Go"}}), "check")
	if r := decode(t, out); code != 2 || !hasFinding(r.Findings, "term_missing", "source", 6, 8) {
		t.Errorf("terms Go -> Google: exit %d, findings %v; want exit 2 and term_missing [6,8)", code, r.Findings)
	}

	// keep keeps its legacy substring meaning, so Google still contains Go.
	code, out, _ = run(t, bin, request(t, map[string]any{"source": "I use Go.", "candidate": "I use Google.", "keep": []string{"Go"}}), "check")
	if r := decode(t, out); code != 0 {
		t.Errorf("keep Go -> Google: exit %d, findings %v; want exit 0 (legacy substring rule)", code, r.Findings)
	}

	code, out, _ = run(t, bin, request(t, map[string]any{"source": "Ping Acme about it.", "candidate": "Ping ACME about it.", "exclude": []string{"acme"}}), "check")
	if r := decode(t, out); code != 2 || !hasFinding(r.Findings, "excluded", "candidate", 5, 9) {
		t.Errorf("exclude is case-insensitive: exit %d, findings %v; want exit 2 and excluded [5,9)", code, r.Findings)
	}

	code, out, _ = run(t, bin, request(t, map[string]any{"source": "Can we talk today?", "candidate": "Can we please talk today?", "max_words": 4}), "check")
	if r := decode(t, out); code != 2 || !hasFinding(r.Findings, "word_limit", "candidate", 19, 25) {
		t.Errorf("max_words 4: exit %d, findings %v; want exit 2 and word_limit [19,25)", code, r.Findings)
	}
}

func TestStrictDecodingRejectsAmbiguousInput(t *testing.T) {
	bin := buildCLI(t)
	valid := `{"version":2,"mode":"edit","channel":"message","format":"plain","source":"Hi.","candidate":"Hi."}`
	if code, out, _ := run(t, bin, valid, "check"); code != 0 {
		t.Fatalf("valid request: exit %d, %s", code, out)
	}
	bad := map[string]string{
		"duplicate key":   `{"version":2,"mode":"edit","channel":"message","format":"plain","source":"Hi.","candidate":"Hi.","keep":["Hi"],"keep":[]}`,
		"case alias":      `{"version":2,"mode":"edit","channel":"message","format":"plain","Source":"Hi.","candidate":"Hi."}`,
		"unknown field":   `{"version":2,"mode":"edit","channel":"message","format":"plain","source":"Hi.","candidate":"Hi.","tone":"warm"}`,
		"trailing value":  valid + ` {}`,
		"null":            `{"version":2,"mode":"edit","channel":"message","format":"plain","source":"Hi.","candidate":null}`,
		"lone surrogate":  `{"version":2,"mode":"edit","channel":"message","format":"plain","source":"Hi \ud800.","candidate":"Hi."}`,
		"invalid utf-8":   "{\"version\":2,\"mode\":\"edit\",\"channel\":\"message\",\"format\":\"plain\",\"source\":\"Hi \xff.\",\"candidate\":\"Hi.\"}",
		"wrong type":      `{"version":"2","mode":"edit","channel":"message","format":"plain","source":"Hi.","candidate":"Hi."}`,
		"old protocol":    `{"version":1,"mode":"edit","channel":"message","format":"plain","source":"Hi.","candidate":"Hi."}`,
		"blank candidate": `{"version":2,"mode":"edit","channel":"message","format":"plain","source":"Hi.","candidate":"  "}`,
		"deep nesting":    `{"version":2,"mode":"edit","channel":"message","format":"plain","source":"Hi.","candidate":"Hi.","keep":[[[[[[[[[["x"]]]]]]]]]]}`,
	}
	for name, in := range bad {
		code, out, _ := run(t, bin, in, "check")
		r := decode(t, out)
		if code != 3 || r.Status != "error" || r.Error == "" {
			t.Errorf("%s: exit %d, status %q, error %q; want exit 3 with an error", name, code, r.Status, r.Error)
		}
	}
}

func TestErrorsNeverEchoUserText(t *testing.T) {
	bin := buildCLI(t)
	secret := "Project Kestrel salary 98765"
	in := request(t, map[string]any{"source": secret, "candidate": secret, "keep": []string{"absent phrase 4242"}})
	code, out, errOut := run(t, bin, in, "check")
	if code != 3 {
		t.Fatalf("keep that is not in source: exit %d, want 3", code)
	}
	for _, leak := range []string{"Kestrel", "98765", "4242"} {
		if strings.Contains(out, leak) || strings.Contains(errOut, leak) {
			t.Errorf("error output contains user text %q:\nstdout %s\nstderr %s", leak, out, errOut)
		}
	}
}

func TestCleanPreviewApplyAndReplay(t *testing.T) {
	bin := buildCLI(t)
	src := "See you to\u200bmorrow."
	req := request(t, map[string]any{"mode": "clean", "source": src})
	code, out, _ := run(t, bin, req, "clean")
	r := decode(t, out)
	if code != 0 || r.Removable != 1 || len(r.Findings) != 1 {
		t.Fatalf("preview: exit %d, removable %d, findings %v; want exit 0 and one removable mark", code, r.Removable, r.Findings)
	}
	f := r.Findings[0]
	if f.Start != 10 || f.End != 13 || len(f.Actions) == 0 || f.Actions[0].Name != "delete" {
		t.Fatalf("preview finding = %+v; want [10,13) with a delete action first", f)
	}

	applyReq := request(t, map[string]any{"mode": "clean", "source": src, "edits": []edit{f.Actions[0].Edit}})
	code, out, _ = run(t, bin, applyReq, "clean", "--apply")
	r = decode(t, out)
	if code != 0 || r.Candidate != "See you tomorrow." {
		t.Fatalf("apply: exit %d, candidate %q; want exit 0 and %q", code, r.Candidate, "See you tomorrow.")
	}

	checkReq := request(t, map[string]any{"mode": "clean", "source": src, "candidate": r.Candidate, "edits": r.Edits})
	if code, out, _ = run(t, bin, checkReq, "check"); code != 0 {
		t.Errorf("replay check of applied edits: exit %d, %s; want 0", code, out)
	}
	tampered := request(t, map[string]any{"mode": "clean", "source": src, "candidate": "See you tomorrow!", "edits": r.Edits})
	code, out, _ = run(t, bin, tampered, "check")
	if r := decode(t, out); code != 2 || !hasFinding(r.Findings, "clean_mismatch", "candidate", 16, 17) {
		t.Errorf("tampered cleanup: exit %d, findings %v; want exit 2 and clean_mismatch [16,17)", code, r.Findings)
	}
}

func TestCleanProtectsScriptsEmojiAndDestinations(t *testing.T) {
	bin := buildCLI(t)
	protected := []string{
		"Pairing 👩\u200d💻 today.",
		"می\u200cروم",
		"ภาษา\u200bไทย",
		"Docs: https://ex.org/to\u200bday",
	}
	for _, src := range protected {
		code, out, _ := run(t, bin, request(t, map[string]any{"mode": "clean", "source": src}), "clean")
		r := decode(t, out)
		if code != 0 || r.Removable != 0 {
			t.Errorf("preview(%q): exit %d, removable %d; want exit 0 and nothing removable", src, code, r.Removable)
		}
		for _, f := range r.Findings {
			if len(f.Actions) != 0 {
				t.Errorf("preview(%q) offers %v at [%d,%d); want no action", src, f.Actions, f.Start, f.End)
			}
		}
	}

	code, out, _ := run(t, bin, request(t, map[string]any{"mode": "clean", "source": "New\u200bYork"}), "clean")
	r := decode(t, out)
	if code != 0 || len(r.Findings) != 1 || len(r.Findings[0].Actions) != 2 {
		t.Errorf("preview(New\\u200bYork) = %v; want one finding offering delete and space", r.Findings)
	}
}

func TestCleanFooterKeepsCRLF(t *testing.T) {
	bin := buildCLI(t)
	src := "Thanks,\r\nAli\r\nSent from my phone\r\n"
	code, out, _ := run(t, bin, request(t, map[string]any{"mode": "clean", "source": src, "footer": "Sent from my phone"}), "clean")
	r := decode(t, out)
	if code != 0 || len(r.Findings) != 1 || len(r.Findings[0].Actions) != 1 {
		t.Fatalf("footer preview: exit %d, findings %v; want one removable footer", code, r.Findings)
	}
	e := r.Findings[0].Actions[0].Edit
	code, out, _ = run(t, bin, request(t, map[string]any{"mode": "clean", "source": src, "footer": "Sent from my phone", "edits": []edit{e}}), "clean", "--apply")
	if r := decode(t, out); code != 0 || r.Candidate != "Thanks,\r\nAli\r\n" {
		t.Errorf("footer apply: exit %d, candidate %q; want %q", code, r.Candidate, "Thanks,\r\nAli\r\n")
	}
}

func TestCleanRejectsDisallowedPatches(t *testing.T) {
	bin := buildCLI(t)
	emoji := "Pairing 👩\u200d💻 today."
	zwj := strings.Index(emoji, "\u200d")
	src := "a\u200bb c\u200bd"
	patches := map[string]string{
		"protected joiner": request(t, map[string]any{"mode": "clean", "source": emoji, "edits": []edit{{zwj, zwj + 3, "\u200d", ""}}}),
		"stale before":     request(t, map[string]any{"mode": "clean", "source": src, "edits": []edit{{1, 4, "x", ""}}}),
		"out of order":     request(t, map[string]any{"mode": "clean", "source": src, "edits": []edit{{7, 10, "\u200b", ""}, {1, 4, "\u200b", ""}}}),
		"not rune aligned": request(t, map[string]any{"mode": "clean", "source": src, "edits": []edit{{2, 4, "\x80\x8b", ""}}}),
		"other text":       request(t, map[string]any{"mode": "clean", "source": src, "edits": []edit{{0, 1, "a", ""}}}),
	}
	for name, in := range patches {
		code, out, _ := run(t, bin, in, "clean", "--apply")
		r := decode(t, out)
		if code != 2 || r.Status != "block" || r.Candidate != "" {
			t.Errorf("%s: exit %d, status %q, candidate %q; want exit 2, block, no candidate", name, code, r.Status, r.Candidate)
		}
	}
}

func TestMarkdownLinkBindings(t *testing.T) {
	bin := buildCLI(t)
	src := "Downloads: [Linux](https://ex.org/linux.tar.gz) and [Mac](https://ex.org/mac.dmg)."
	moved := "Downloads: [Mac](https://ex.org/mac.dmg) and [Linux](https://ex.org/linux.tar.gz)."
	swapped := "Downloads: [Linux](https://ex.org/mac.dmg) and [Mac](https://ex.org/linux.tar.gz)."
	if code, out, _ := run(t, bin, request(t, map[string]any{"format": "markdown", "channel": "technical", "source": src, "candidate": moved}), "check"); code != 0 {
		t.Errorf("links moved intact: exit %d, %s; want 0", code, out)
	}
	code, out, _ := run(t, bin, request(t, map[string]any{"format": "markdown", "channel": "technical", "source": src, "candidate": swapped}), "check")
	if r := decode(t, out); code != 2 || !hasFinding(r.Findings, "link_swapped", "candidate", 12, 17) {
		t.Errorf("swapped targets: exit %d, findings %v; want exit 2 and link_swapped [12,17)", code, r.Findings)
	}
	code, out, _ = run(t, bin, request(t, map[string]any{"format": "markdown", "source": "Run `go test ./...` now.", "candidate": "Run `go test` now."}), "check")
	if r := decode(t, out); code != 2 || len(r.Findings) == 0 || r.Findings[0].Code != "code_changed" {
		t.Errorf("changed code span: exit %d, findings %v; want exit 2 and code_changed first", code, r.Findings)
	}
}

func TestUnitsConvertExactly(t *testing.T) {
	bin := buildCLI(t)
	tech := map[string]any{"channel": "technical"}
	tech["source"], tech["candidate"] = "The job timed out after 2 s.", "The job timed out after 2000 ms."
	if code, out, _ := run(t, bin, request(t, tech), "check"); code != 0 {
		t.Errorf("2 s -> 2000 ms: exit %d, %s; want 0", code, out)
	}
	tech["source"], tech["candidate"] = "Upload 5 MB.", "Upload 5 Mb."
	code, out, _ := run(t, bin, request(t, tech), "check")
	if r := decode(t, out); code != 1 || len(r.Findings) != 1 || !hasFinding(r.Findings, "unit_case", "candidate", 9, 11) {
		t.Errorf("5 MB -> 5 Mb: exit %d, findings %v; want exit 1 and only unit_case [9,11)", code, r.Findings)
	}
}

func TestFindingsArePaged(t *testing.T) {
	bin := buildCLI(t)
	candidate := strings.Repeat("acme ", 30)
	in := request(t, map[string]any{"source": "Ping the client.", "candidate": candidate, "exclude": []string{"acme"}})
	code, out, _ := run(t, bin, in, "check")
	r := decode(t, out)
	if code != 2 || len(r.Findings) != 24 || r.Total != 30 || !r.Truncated {
		t.Fatalf("first page: exit %d, %d findings, total %d, truncated %v; want 2, 24, 30, true", code, len(r.Findings), r.Total, r.Truncated)
	}
	code, out, _ = run(t, bin, in, "check", "--offset", "24")
	r = decode(t, out)
	if code != 2 || len(r.Findings) != 6 || r.Truncated || r.Findings[0].Start != 120 {
		t.Errorf("second page: exit %d, %d findings, truncated %v, first %+v; want 2, 6, false, start 120", code, len(r.Findings), r.Truncated, r.Findings)
	}
}

func TestEvalScoresFixtures(t *testing.T) {
	bin := buildCLI(t)
	fixtures, err := os.ReadFile(filepath.Join("testdata", "eval.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	code, out, _ := run(t, bin, string(fixtures), "eval")
	r := decode(t, out)
	rows := strings.Count(strings.TrimSpace(string(fixtures)), "\n") + 1
	if code != 0 || r.Failed != 0 || r.Ungraded != 1 || r.Scored != rows-1 {
		t.Errorf("eval fixtures: exit %d, failed %d, ungraded %d, scored %d; want 0, 0, 1, %d\n%s", code, r.Failed, r.Ungraded, r.Scored, rows-1, out)
	}

	wrongReason := `{"id":"x","request":{"version":2,"mode":"draft","channel":"interview","format":"plain","source":"I wrote the tests for our Go service. It has 12 packages."},"good":"I wrote our Go service’s tests. It has 12 packages.","bad":"I built our Go service. It has a dozen packages.","want":[{"code":"quantity_changed","level":"review","side":"candidate","start":31,"end":39}]}`
	if code, out, _ := run(t, bin, wrongReason, "eval"); code != 1 {
		t.Errorf("eval crediting a number change for a role change: exit %d, %s; want 1", code, out)
	}
	duplicate := string(fixtures) + strings.SplitN(string(fixtures), "\n", 2)[0] + "\n"
	if code, _, _ := run(t, bin, duplicate, "eval"); code != 3 {
		t.Errorf("eval with a duplicate id: exit %d; want 3", code)
	}
	onlySemantic := `{"id":"s","semantic":true,"request":{"version":2,"mode":"edit","channel":"technical","format":"plain","source":"It failed after the rollout."},"good":"It failed after the rollout.","bad":"It failed because of the rollout."}`
	if code, _, _ := run(t, bin, onlySemantic, "eval"); code != 1 {
		t.Errorf("eval with no scored rows: exit %d; want 1", code)
	}
}

func TestHelpShowsValidRequestAndExitCodes(t *testing.T) {
	bin := buildCLI(t)
	example := regexp.MustCompile(`(?m)^\s*(\{"version":2.*\})\s*$`)
	for _, args := range [][]string{{"check"}, {"clean"}, {"clean", "--apply"}, {"brief"}} {
		code, out, _ := run(t, bin, "", append(args, "--help")...)
		if code != 0 || !strings.Contains(out, "Exit codes") {
			t.Errorf("%v --help: exit %d; want 0 and an exit code table:\n%s", args, code, out)
			continue
		}
		m := example.FindStringSubmatch(out)
		if m == nil {
			t.Errorf("%v --help has no example request:\n%s", args, out)
			continue
		}
		if code, resp, _ := run(t, bin, m[1], args...); code == 3 {
			t.Errorf("%v rejects its own --help example: %s", args, resp)
		}
	}
}

func TestBriefReturnsChannelGuide(t *testing.T) {
	bin := buildCLI(t)
	for _, ch := range []string{"message", "interview", "linkedin", "technical"} {
		code, out, _ := run(t, bin, request(t, map[string]any{"mode": "draft", "channel": ch, "source": "Notes."}), "brief")
		if r := decode(t, out); code != 0 || !strings.Contains(r.Guide, "Keep") {
			t.Errorf("brief %s: exit %d, guide %q; want exit 0 and a guide with keep/correct examples", ch, code, r.Guide)
		}
	}
}

func TestVersionAndSkillAgree(t *testing.T) {
	bin := buildCLI(t)
	code, out, _ := run(t, bin, "", "version")
	if r := decode(t, out); code != 0 || len(r.Protocols) != 1 || r.Protocols[0] != 2 {
		t.Fatalf("version: exit %d, protocols %v; want 0 and [2]", code, r.Protocols)
	}

	canonical, err := os.ReadFile(filepath.Join("..", "skills", "unslop", "SKILL.md"))
	if err != nil {
		t.Fatal(err)
	}
	for _, copyPath := range []string{".claude/skills/unslop/SKILL.md", ".agents/skills/unslop/SKILL.md"} {
		got, err := os.ReadFile(filepath.Join("..", copyPath))
		if err != nil {
			t.Errorf("packaged skill %s: %v", copyPath, err)
			continue
		}
		if !bytes.Equal(got, canonical) {
			t.Errorf("packaged skill %s differs from skills/unslop/SKILL.md", copyPath)
		}
	}
	m := regexp.MustCompile(`(?m)^(\{"version":2.*\})$`).FindSubmatch(canonical)
	if m == nil {
		t.Fatal("SKILL.md has no example request line")
	}
	if code, out, _ := run(t, bin, string(m[1]), "check"); code != 0 {
		t.Errorf("SKILL.md example request: exit %d, %s; want 0", code, out)
	}
}

// The binary and the library must agree byte for byte. Calling cli.Run also
// links the whole CLI into this test, so go test reruns it when code changes.
func TestBinaryMatchesLibrary(t *testing.T) {
	bin := buildCLI(t)
	requests := []struct {
		args []string
		in   string
	}{
		{[]string{"check"}, request(t, map[string]any{"mode": "draft", "channel": "interview",
			"source": "I wrote the tests for our Go service.", "candidate": "I built our Go service."})},
		{[]string{"clean"}, request(t, map[string]any{"mode": "clean", "source": "See you to\u200bmorrow."})},
		{[]string{"check"}, `{"version":2}`},
	}
	for _, r := range requests {
		code, out, _ := run(t, bin, r.in, r.args...)
		var stdout, stderr bytes.Buffer
		libCode := cli.Run(t.Context(), r.args, strings.NewReader(r.in), &stdout, &stderr)
		if libCode != code || stdout.String() != out {
			t.Errorf("%v: binary exit %d %q, library exit %d %q", r.args, code, out, libCode, stdout.String())
		}
	}
}
