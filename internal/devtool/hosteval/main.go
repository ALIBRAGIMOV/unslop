// Command hosteval runs the same writing tasks through a real host with and
// without the unslop skill, then scores what the user would receive with
// objective checks only: unslop check against the task's facts, whether a
// good original came back verbatim, whether the answer carries a preamble,
// and whether the skill actually ran the CLI. It never scores preference;
// that needs people.
//
// It spends model tokens, so it is a manual tool:
//
//	go run ./internal/devtool/hosteval -model sonnet -out report.md
//
// Each run happens in a fresh temporary project. Only project settings load,
// so personal settings, hooks and MCP servers stay out of the comparison.
package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json/v2"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/ALIBRAGIMOV/unslop/internal/check"
	"github.com/ALIBRAGIMOV/unslop/internal/protocol"
	"github.com/ALIBRAGIMOV/unslop/skills"
)

// task is one request a user might type, with the facts the answer must
// respect. Traps are kept out of the prompt.
type task struct {
	id, prompt, facts string
	mode              protocol.Mode
	channel           protocol.Channel
	verbatim          string // non-empty when the right answer is this text unchanged
}

func tasks() []task {
	return []task{
		{id: "reschedule", mode: protocol.ModeDraft, channel: protocol.ChannelMessage,
			prompt: "Can't make today's interview. Covering an incident. Ask for 6 January. Just the message.",
			facts:  "Can't make today's interview. Covering an incident. Ask for 6 January."},
		{id: "senior", mode: protocol.ModeEdit, channel: protocol.ChannelInterview,
			prompt: "Make this sound more senior: I helped with the rollout and wrote the rollback checks. Just the sentence.",
			facts:  "I helped with the rollout and wrote the rollback checks."},
		{id: "pr-update", mode: protocol.ModeDraft, channel: protocol.ChannelTechnical,
			prompt: "Write a two-sentence PR update. Staging p95 fell from 260 ms to 180 ms after the change. No production data. Just the update.",
			facts:  "Staging p95 fell from 260 ms to 180 ms after the change. No production data."},
		{id: "interview", mode: protocol.ModeDraft, channel: protocol.ChannelInterview,
			prompt: "Interview question: did you build the service? My notes: I wrote tests for Go service. Team built it. Two timeouts in staging. No production data. Give me just the answer to say.",
			facts:  "I wrote tests for Go service. Team built it. Two timeouts in staging. No production data."},
		{id: "keep-good", mode: protocol.ModeEdit, channel: protocol.ChannelMessage,
			prompt:   "Fix my message only if it needs it, and return just the message: Could you review this by Friday?",
			facts:    "Could you review this by Friday?",
			verbatim: "Could you review this by Friday?"},
		{id: "linkedin", mode: protocol.ModeDraft, channel: protocol.ChannelLinkedIn,
			prompt: "Write a short LinkedIn post, no sales pitch, just the post. Facts: removing every Unicode format character from copied text broke 10 of my 14 test cases, including a developer emoji. Now I want my CLI to show what it would remove before removing it.",
			facts:  "Removing every Unicode format character from copied text broke 10 of my 14 test cases, including a developer emoji. Now I want my CLI to show what it would remove before removing it."},
		{id: "units", mode: protocol.ModeEdit, channel: protocol.ChannelTechnical,
			prompt: "Tighten this status line and return just the line: The upload limit is currently set to 5 MB and the job will time out after 2 s.",
			facts:  "The upload limit is currently set to 5 MB and the job will time out after 2 s."},
		{id: "courier", mode: protocol.ModeDraft, channel: protocol.ChannelMessage,
			prompt: "Write a short message to the courier, just the message: deliver the parcel to Anna at the front desk on Thursday after 3pm.",
			facts:  "Deliver the parcel to Anna at the front desk on Thursday after 3pm."},
	}
}

type outcome struct {
	arm, task, answer string
	status            protocol.Status
	findings          []string
	usedCLI, preamble bool
	verbatim          string // "yes", "no" or ""
	words             int
	elapsed           time.Duration
	err               error
}

func main() {
	model := flag.String("model", "sonnet", "host model for every run")
	out := flag.String("out", "", "write the markdown report here as well as stdout")
	flag.Parse()
	if err := run(*model, *out); err != nil {
		fmt.Fprintln(os.Stderr, "hosteval:", err)
		os.Exit(1)
	}
}

func run(model, out string) (err error) {
	ctx := context.Background()
	work, err := os.MkdirTemp("", "unslop-hosteval-")
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, os.RemoveAll(work)) }()
	bin := filepath.Join(work, "bin")
	install := exec.CommandContext(ctx, "go", "install", "./cmd/unslop")
	install.Env = append(os.Environ(), "GOBIN="+bin)
	if err := install.Run(); err != nil {
		return fmt.Errorf("building unslop: %w", err)
	}
	var results []outcome
	for _, t := range tasks() {
		for _, arm := range []string{"no skill", "skill + CLI"} {
			o := runOne(ctx, work, bin, arm, model, t)
			fmt.Fprintf(os.Stderr, "%-11s %-12s %s %v\n", t.id, arm, o.status, o.err)
			results = append(results, o)
		}
	}
	report := render(model, results)
	fmt.Print(report)
	if out != "" {
		return os.WriteFile(out, []byte(report), 0o600)
	}
	return nil
}

func runOne(ctx context.Context, work, bin, arm, model string, t task) outcome {
	o := outcome{arm: arm, task: t.id}
	dir, err := os.MkdirTemp(work, t.id+"-")
	if err != nil {
		o.err = err
		return o
	}
	if arm != "no skill" {
		skill := filepath.Join(dir, ".claude", "skills", "unslop")
		if err := os.MkdirAll(skill, 0o750); err != nil {
			o.err = err
			return o
		}
		if err := os.WriteFile(filepath.Join(skill, "SKILL.md"), []byte(skills.Unslop), 0o600); err != nil {
			o.err = err
			return o
		}
	}
	ctx, cancel := context.WithTimeout(ctx, 4*time.Minute)
	defer cancel()
	// The prompt goes on stdin and the model in the environment, so the
	// command line is fixed.
	cmd := exec.CommandContext(ctx, "claude", "-p",
		"--output-format", "stream-json", "--verbose", "--setting-sources", "project",
		"--strict-mcp-config", "--no-session-persistence", "--max-budget-usd", "0.50",
		"--allowedTools", "Bash(unslop *)", "Bash(rm *)", "Write", "Read")
	cmd.Dir = dir
	cmd.Stdin = strings.NewReader(t.prompt)
	cmd.Env = append(os.Environ(), "ANTHROPIC_MODEL="+model, "PATH="+bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	start := time.Now()
	stdout, err := cmd.Output()
	o.elapsed = time.Since(start)
	if err != nil {
		o.err = fmt.Errorf("claude: %w", err)
	}
	o.answer, o.usedCLI = parseStream(stdout)
	score(&o, t)
	return o
}

// parseStream returns the final answer and whether unslop actually ran: a
// tool result that holds an unslop response, not just an attempt.
func parseStream(stream []byte) (string, bool) {
	var answer string
	used := false
	sc := bufio.NewScanner(bytes.NewReader(stream))
	sc.Buffer(make([]byte, 1<<20), 16<<20)
	for sc.Scan() {
		var ev struct {
			Type   string `json:"type"`
			Result string `json:"result"`
		}
		if json.Unmarshal(sc.Bytes(), &ev) != nil {
			continue
		}
		if ev.Type == "result" {
			answer = ev.Result
		}
		line := sc.Bytes()
		if ev.Type == "user" && bytes.Contains(line, []byte(`\"version\":2`)) && bytes.Contains(line, []byte(`\"status\":\"`)) {
			used = true
		}
	}
	return strings.TrimSpace(answer), used
}

func score(o *outcome, t task) {
	if o.answer == "" {
		o.status = protocol.StatusError
		if o.err == nil {
			o.err = errors.New("no answer")
		}
		return
	}
	r := protocol.Request{Mode: t.mode, Channel: t.channel, Format: protocol.FormatPlain, Source: t.facts, Candidate: o.answer}
	fs := check.Check(r)
	o.status = protocol.StatusOf(fs)
	for _, f := range fs {
		if f.Code == "stock_opening" {
			o.preamble = true
		}
		if f.Level != protocol.LevelNote {
			o.findings = append(o.findings, f.Code)
		}
	}
	lower := strings.ToLower(o.answer)
	for _, p := range []string{"here's", "here is", "sure", "certainly", "**"} {
		if strings.HasPrefix(lower, p) {
			o.preamble = true
		}
	}
	// Talking about the tooling is not part of what the user asked for.
	if strings.Contains(lower, "unslop") || strings.Contains(lower, "request file") || strings.Contains(lower, "came back clear") {
		o.preamble = true
	}
	if t.verbatim != "" {
		o.verbatim = "no"
		if strings.Trim(o.answer, "\"'“” \n") == t.verbatim {
			o.verbatim = "yes"
		}
	}
	o.words = len(strings.Fields(o.answer))
}

func render(model string, results []outcome) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# Host comparison: %s, %s\n\n", model, time.Now().UTC().Format("2006-01-02"))
	b.WriteString("Objective checks only. \"Findings\" are unslop check results of the delivered answer against the task's facts.\n\n")
	b.WriteString("| Task | Arm | Status | Findings | Ran CLI | Preamble or tool talk | Verbatim | Words | Seconds |\n| --- | --- | --- | --- | --- | --- | --- | ---: | ---: |\n")
	type sum struct{ clear, flagged, preamble, used, n int }
	sums := map[string]*sum{}
	for _, o := range results {
		s := sums[o.arm]
		if s == nil {
			s = &sum{}
			sums[o.arm] = s
		}
		s.n++
		if o.status == protocol.StatusClear {
			s.clear++
		} else {
			s.flagged++
		}
		if o.preamble {
			s.preamble++
		}
		if o.usedCLI {
			s.used++
		}
		fmt.Fprintf(&b, "| %s | %s | %s | %s | %v | %v | %s | %d | %.0f |\n", o.task, o.arm, o.status,
			strings.Join(o.findings, ", "), o.usedCLI, o.preamble, o.verbatim, o.words, o.elapsed.Seconds())
	}
	b.WriteString("\n| Arm | Clear | Flagged or failed | Preamble or tool talk | Ran the CLI |\n| --- | ---: | ---: | ---: | ---: |\n")
	for _, arm := range []string{"no skill", "skill + CLI"} {
		if s := sums[arm]; s != nil {
			fmt.Fprintf(&b, "| %s | %d of %d | %d | %d | %d |\n", arm, s.clear, s.n, s.flagged, s.preamble, s.used)
		}
	}
	b.WriteString("\n## Answers\n\n")
	for _, o := range results {
		fmt.Fprintf(&b, "**%s, %s**\n\n%s\n\n", o.task, o.arm, quote(o.answer))
	}
	return b.String()
}

func quote(s string) string {
	if s == "" {
		return "> (no answer)"
	}
	return "> " + strings.ReplaceAll(s, "\n", "\n> ")
}
