package cli

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"

	"github.com/ALIBRAGIMOV/unslop/internal/protocol"
	"github.com/ALIBRAGIMOV/unslop/skills"
)

// hostDirs maps a host to where it discovers personal or project skills.
func hostDir(host string) (string, string, error) {
	switch host {
	case "claude":
		return "Claude Code", filepath.Join(".claude", "skills", "unslop"), nil
	case "codex":
		return "Codex", filepath.Join(".agents", "skills", "unslop"), nil
	}
	return "", "", fmt.Errorf("unknown host %q; use claude or codex", truncate(host))
}

func (c cli) setup(ctx context.Context, args []string) int {
	set := flag.NewFlagSet("setup", flag.ContinueOnError)
	set.SetOutput(io.Discard)
	project := set.String("project", "", "install under this directory instead of your home directory")
	host, err := parseSetup(set, args)
	if errors.Is(err, flag.ErrHelp) {
		return emit(c.stdout, setupHelp, 0)
	}
	if err == nil {
		err = c.install(ctx, host, *project)
	}
	if err != nil {
		return emit(c.stderr, "unslop setup: "+err.Error()+"\n", exitError)
	}
	return 0
}

// parseSetup accepts the host before or after the flags.
func parseSetup(set *flag.FlagSet, args []string) (string, error) {
	if err := set.Parse(args); err != nil {
		return "", err
	}
	if set.NArg() == 0 {
		return "", errors.New("name a host: unslop setup claude, or unslop setup codex")
	}
	host := set.Arg(0)
	if err := set.Parse(set.Args()[1:]); err != nil {
		return "", err
	}
	if set.NArg() > 0 {
		return "", fmt.Errorf("unexpected argument %q", truncate(set.Arg(0)))
	}
	return host, nil
}

func (c cli) install(ctx context.Context, host, project string) (err error) {
	name, rel, err := hostDir(host)
	if err != nil {
		return err
	}
	if err := probePath(ctx); err != nil {
		return err
	}
	base := project
	if base == "" {
		if base, err = os.UserHomeDir(); err != nil {
			return fmt.Errorf("finding your home directory: %w", err)
		}
	}
	root, err := os.OpenRoot(base)
	if err != nil {
		return fmt.Errorf("opening %s: %w", base, err)
	}
	defer func() { err = errors.Join(err, root.Close()) }()
	dest := filepath.Join(base, rel)
	done, err := existing(root, rel, dest)
	if err != nil {
		return err
	}
	msg := fmt.Sprintf("The unslop skill for %s is already installed at %s.\n", name, dest)
	if !done {
		if err := write(root, rel); err != nil {
			return err
		}
		msg = fmt.Sprintf("Installed the unslop skill for %s at %s.\nStart a new %s session, then ask it to write or check a message.\n", name, dest, name)
	}
	if _, err := io.WriteString(c.stdout, msg); err != nil {
		return fmt.Errorf("reporting the result: %w", err)
	}
	return nil
}

// probePath checks that the binary the skill will run is on PATH and
// speaks this protocol.
func probePath(ctx context.Context) error {
	path, err := exec.LookPath("unslop")
	if err != nil {
		return errors.New("unslop is not on your PATH, and the skill runs it; add the directory that holds it (for go install: $(go env GOPATH)/bin) to PATH, then run setup again")
	}
	out, err := exec.CommandContext(ctx, "unslop", "version").Output()
	if err != nil {
		return fmt.Errorf("running %s version: %w", path, err)
	}
	var v versionInfo
	if err := json.Unmarshal(bytes.TrimSpace(out), &v); err != nil || !slices.Contains(v.Protocols, protocol.Version) {
		return fmt.Errorf("the unslop at %s does not speak protocol %d; install this version on PATH first", path, protocol.Version)
	}
	return nil
}

// existing reports whether this exact skill is already installed. Any
// other skill named unslop is an error, and it is left untouched.
func existing(root *os.Root, rel, dest string) (bool, error) {
	got, err := root.ReadFile(filepath.Join(rel, "SKILL.md"))
	switch {
	case err == nil && string(got) == skills.Unslop:
		return true, nil
	case err == nil:
		return false, fmt.Errorf("a different skill named unslop already exists at %s and was left in place; if it is an older unslop, delete that folder and run setup again", dest)
	case !errors.Is(err, fs.ErrNotExist):
		return false, fmt.Errorf("reading %s: %w", dest, err)
	}
	if _, err := root.Stat(rel); err == nil {
		return false, fmt.Errorf("%s already exists without a SKILL.md and was left in place", dest)
	}
	return false, nil
}

func write(root *os.Root, rel string) error {
	if err := root.MkdirAll(rel, 0o750); err != nil {
		return fmt.Errorf("creating the skill folder: %w", err)
	}
	f, err := root.OpenFile(filepath.Join(rel, "SKILL.md"), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return fmt.Errorf("creating SKILL.md: %w", err)
	}
	if _, err := io.WriteString(f, skills.Unslop); err != nil {
		return errors.Join(fmt.Errorf("writing SKILL.md: %w", err), f.Close())
	}
	if err := f.Close(); err != nil {
		return fmt.Errorf("closing SKILL.md: %w", err)
	}
	return nil
}
