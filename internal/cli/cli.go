// Package cli implements the unslop command: one JSON request on stdin, one
// JSON response on stdout, and an exit code that says whether the text may
// be delivered. It never reads files other than its own skill target, never
// uses the network, and never echoes the caller's text in errors.
package cli

import (
	"context"
	"encoding/json/v2"
	"errors"
	"flag"
	"fmt"
	"io"
	"runtime/debug"
	"strings"

	"github.com/ALIBRAGIMOV/unslop/internal/check"
	"github.com/ALIBRAGIMOV/unslop/internal/clean"
	"github.com/ALIBRAGIMOV/unslop/internal/eval"
	"github.com/ALIBRAGIMOV/unslop/internal/guide"
	"github.com/ALIBRAGIMOV/unslop/internal/protocol"
	"github.com/ALIBRAGIMOV/unslop/internal/text"
)

// release is this build's version. The wire protocol is protocol.Version.
const release = "1.0.0"

const exitError = 3

// cli carries the streams one invocation uses.
type cli struct {
	stdin  io.Reader
	stdout io.Writer
	stderr io.Writer
}

// Run executes one command line and returns the exit code.
func Run(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	c := cli{stdin: stdin, stdout: stdout, stderr: stderr}
	if len(args) == 0 {
		return emit(stderr, usage, exitError)
	}
	cmd, rest := args[0], args[1:]
	switch cmd {
	case "version":
		return c.version()
	case "check":
		return c.check(rest)
	case "clean":
		return c.clean(rest)
	case "brief":
		return c.brief(rest)
	case "eval":
		return c.eval(ctx, rest)
	case "setup":
		return c.setup(ctx, rest)
	case "help", "-h", "-help", "--help":
		return emit(stdout, usage, 0)
	}
	return emit(stderr, fmt.Sprintf("unslop: unknown command %q\n\n%s", truncate(cmd), usage), exitError)
}

// emit writes s and returns code, or exitError when the write fails.
func emit(w io.Writer, s string, code int) int {
	if _, err := io.WriteString(w, s); err != nil {
		return exitError
	}
	return code
}

// flags parses a subcommand's flags. It reports whether to continue and,
// when not, the exit code: 0 after --help, 3 after a bad flag.
func (c cli) flags(fs *flag.FlagSet, args []string, help func() string) (bool, int) {
	fs.SetOutput(io.Discard)
	err := fs.Parse(args)
	switch {
	case errors.Is(err, flag.ErrHelp):
		return false, emit(c.stdout, help(), 0)
	case err != nil:
		return false, c.fail(err)
	case fs.NArg() > 0:
		return false, c.fail(fmt.Errorf("unexpected argument %q; send the request as JSON on stdin", truncate(fs.Arg(0))))
	}
	return true, 0
}

func (c cli) read(limit int) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(c.stdin, int64(limit)+1))
	if err != nil {
		return nil, fmt.Errorf("reading stdin: %w", err)
	}
	if len(data) > limit {
		return nil, fmt.Errorf("input exceeds %d bytes", limit)
	}
	return data, nil
}

func (c cli) request(op protocol.Op) (protocol.Request, error) {
	data, err := c.read(protocol.MaxInput)
	if err != nil {
		return protocol.Request{}, err
	}
	return protocol.Decode(data, op)
}

// write emits one JSON object and a newline.
func (c cli) write(v any) error {
	if err := json.MarshalWrite(c.stdout, v); err != nil {
		return fmt.Errorf("writing response: %w", err)
	}
	_, err := io.WriteString(c.stdout, "\n")
	return err
}

// fail reports an unusable request as JSON on stdout and one line on
// stderr, and returns exit code 3. Messages never contain the caller's text.
func (c cli) fail(err error) int {
	if emit(c.stderr, "unslop: "+err.Error()+"\n", 0) != 0 {
		return exitError // stderr is gone; the exit code still says it failed
	}
	return c.respond(protocol.ErrorResponse{Version: protocol.Version, Status: protocol.StatusError, Error: err.Error()}, exitError)
}

func (c cli) respond(v any, code int) int {
	if err := c.write(v); err != nil {
		return emit(c.stderr, "unslop: "+err.Error()+"\n", exitError)
	}
	return code
}

func offsetFlag(fs *flag.FlagSet) *int {
	return fs.Int("offset", 0, "index of the first finding to return")
}

func (c cli) check(args []string) int {
	fs := flag.NewFlagSet("check", flag.ContinueOnError)
	offset := offsetFlag(fs)
	if ok, code := c.flags(fs, args, func() string { return checkHelp }); !ok {
		return code
	}
	if *offset < 0 {
		return c.fail(errors.New("--offset must not be negative"))
	}
	r, err := c.request(protocol.OpCheck)
	if err != nil {
		return c.fail(err)
	}
	findings := check.Check(r)
	page, truncated := protocol.Page(findings, *offset)
	protocol.Quote(page, r.Source, r.Candidate)
	status := protocol.StatusOf(findings)
	return c.respond(protocol.CheckResponse{
		Version: protocol.Version, Status: status, Channel: r.Channel, Words: len(text.WordStarts(r.Candidate)),
		Findings: page, Total: len(findings), Truncated: truncated, Offset: *offset,
	}, status.Exit())
}

func (c cli) clean(args []string) int {
	fs := flag.NewFlagSet("clean", flag.ContinueOnError)
	apply := fs.Bool("apply", false, "apply the selected edits")
	offset := offsetFlag(fs)
	help := func() string {
		if *apply {
			return applyHelp
		}
		return cleanHelp
	}
	if ok, code := c.flags(fs, args, help); !ok {
		return code
	}
	if *offset < 0 {
		return c.fail(errors.New("--offset must not be negative"))
	}
	if *apply {
		return c.applyEdits()
	}
	r, err := c.request(protocol.OpPreview)
	if err != nil {
		return c.fail(err)
	}
	findings := clean.Preview(r)
	protocol.Sort(findings)
	page, truncated := protocol.Page(findings, *offset)
	removable := clean.Removable(findings)
	status := protocol.StatusClear
	if removable > 0 {
		status = protocol.StatusReview
	}
	return c.respond(protocol.PreviewResponse{
		Version: protocol.Version, Status: status, Removable: removable,
		Findings: page, Total: len(findings), Truncated: truncated, Offset: *offset,
	}, 0)
}

func (c cli) applyEdits() int {
	r, err := c.request(protocol.OpApply)
	if err != nil {
		return c.fail(err)
	}
	out, findings := clean.Apply(r)
	if len(findings) > 0 {
		protocol.Sort(findings)
		page, truncated := protocol.Page(findings, 0)
		return c.respond(protocol.ApplyResponse{
			Version: protocol.Version, Status: protocol.StatusBlock, Findings: page, Total: len(findings), Truncated: truncated,
		}, protocol.StatusBlock.Exit())
	}
	return c.respond(protocol.ApplyResponse{
		Version: protocol.Version, Status: protocol.StatusClear, Candidate: out, Edits: r.Edits,
		Words: len(text.WordStarts(out)), Findings: []protocol.Finding{},
	}, 0)
}

func (c cli) brief(args []string) int {
	fs := flag.NewFlagSet("brief", flag.ContinueOnError)
	if ok, code := c.flags(fs, args, func() string { return briefHelp }); !ok {
		return code
	}
	r, err := c.request(protocol.OpBrief)
	if err != nil {
		return c.fail(err)
	}
	g, err := guide.For(r.Channel)
	if err != nil {
		return c.fail(err)
	}
	return c.respond(protocol.BriefResponse{
		Version: protocol.Version, Mode: r.Mode, Channel: r.Channel, Format: r.Format,
		Guide: g, Warnings: warnings(r), Example: guide.Example(r),
	}, 0)
}

// warnings tells the writer, before drafting, about marks in the source
// that cleanup could remove and markup that check cannot protect.
func warnings(r protocol.Request) []protocol.Finding {
	out := []protocol.Finding{}
	for _, f := range clean.Preview(r) {
		if len(f.Actions) > 0 {
			f.Level, f.Actions = protocol.LevelNote, nil
			f.Hint = "The source contains an invisible mark. Run unslop clean if the user wants it removed."
			out = append(out, f)
		}
	}
	if r.Format == protocol.FormatMarkdown {
		for _, h := range text.Parse(r.Source, true).HTML {
			out = append(out, protocol.Finding{Code: "unsupported_format", Level: protocol.LevelNote, Side: protocol.SideSource,
				Start: h.Start, End: h.End, Hint: "Raw HTML in the source will block check. Remove it or use format plain."})
		}
	}
	protocol.Sort(out)
	return out
}

func (c cli) eval(ctx context.Context, args []string) int {
	fs := flag.NewFlagSet("eval", flag.ContinueOnError)
	if ok, code := c.flags(fs, args, func() string { return evalHelp }); !ok {
		return code
	}
	data, err := c.read(eval.MaxInput)
	if err != nil {
		return c.fail(err)
	}
	rows, err := eval.Parse(data)
	if err != nil {
		return c.fail(err)
	}
	rep, err := eval.Run(ctx, rows, eval.Workers(len(rows)))
	if err != nil {
		return c.fail(err)
	}
	code := 0
	if rep.Failed > 0 || rep.Scored == 0 {
		code = 1
	}
	return c.respond(rep, code)
}

// versionInfo is the response of unslop version.
type versionInfo struct {
	Version      int      `json:"version"`
	Name         string   `json:"name"`
	Release      string   `json:"release"`
	Build        string   `json:"build"`
	Protocols    []int    `json:"protocols"`
	Capabilities []string `json:"capabilities"`
}

func (c cli) version() int {
	return c.respond(versionInfo{
		Version: protocol.Version, Name: "unslop", Release: release, Build: build(), Protocols: []int{protocol.Version},
		Capabilities: []string{"brief", "check", "clean", "clean-apply", "eval", "markdown", "paging", "setup"},
	}, 0)
}

// build identifies the binary: the module version for go install, else the
// VCS revision recorded at build time.
func build() string {
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return "unknown"
	}
	if v := info.Main.Version; v != "" && v != "(devel)" {
		return v
	}
	rev, dirty := "", ""
	for _, s := range info.Settings {
		switch {
		case s.Key == "vcs.revision" && len(s.Value) >= 12:
			rev = s.Value[:12]
		case s.Key == "vcs.modified" && s.Value == "true":
			dirty = "-dirty"
		}
	}
	if rev == "" {
		return "devel"
	}
	return rev + dirty
}

// truncate shortens an argument before it appears in a message.
func truncate(s string) string {
	const limit = 32
	if len(s) <= limit {
		return s
	}
	return strings.ToValidUTF8(s[:limit], "") + "…"
}
