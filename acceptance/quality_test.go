package acceptance_test

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/ALIBRAGIMOV/unslop/internal/check"
	"github.com/ALIBRAGIMOV/unslop/internal/clean"
	"github.com/ALIBRAGIMOV/unslop/internal/protocol"
	"github.com/ALIBRAGIMOV/unslop/internal/text"
)

// The quality suite follows CheckList (Ribeiro et al., ACL 2020): an
// invariance test (well-made prose and expert edits must stay quiet) and a
// minimum functionality test (one injected defect at a time must be caught
// with the right reason). The prose is public domain; see
// testdata/reference/PROVENANCE.md.

func references(t *testing.T) map[string]string {
	t.Helper()
	paths, err := filepath.Glob(filepath.Join("testdata", "reference", "*.txt"))
	if err != nil || len(paths) == 0 {
		t.Fatalf("no reference texts: %v", err)
	}
	out := map[string]string{}
	for _, p := range paths {
		b, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		out[filepath.Base(p)] = string(b)
	}
	return out
}

func editRequest(src, cand string) protocol.Request {
	return protocol.Request{Mode: protocol.ModeEdit, Channel: protocol.ChannelLinkedIn, Format: protocol.FormatPlain, Source: src, Candidate: cand}
}

// Unchanged masterpieces must produce nothing at all, and contain nothing a
// cleanup could remove.
func TestReferenceProseIsLeftAlone(t *testing.T) {
	for name, s := range references(t) {
		if fs := check.Check(editRequest(s, s)); len(fs) != 0 {
			t.Errorf("%s checked against itself: %v", name, fs)
		}
		r := protocol.Request{Mode: protocol.ModeClean, Format: protocol.FormatPlain, Source: s}
		if n := clean.Removable(clean.Preview(r)); n != 0 {
			t.Errorf("%s: cleanup proposes %d removals", name, n)
		}
	}
}

// strunkEdits are William Strunk Jr.'s own revisions from The Elements of
// Style (1918), rules 10 to 13. Every one keeps the meaning, so a review is
// a false alarm unless it marks a rephrased negation, which only a reader
// can confirm ("not honest" and "dishonest" share no words).
var strunkEdits = [][2]string{
	{"He was not very often on time.", "He usually came late."},
	{"He did not think that studying Latin was much use.", "He thought the study of Latin useless."},
	{"A period of unfavorable weather set in.", "It rained every day for a week."},
	{"He showed satisfaction as he took possession of his well-earned reward.", "He grinned as he pocketed the coin."},
	{"There is a general agreement among those who have enjoyed the experience that surf-riding is productive of great exhilaration.", "All who have tried surf-riding agree that it is most exhilarating."},
	{"My first visit to Boston will always be remembered by me.", "I shall always remember my first visit to Boston."},
	{"Gold was not allowed to be exported.", "It was forbidden to export gold."},
	{"The question as to whether he should go is open.", "Whether he should go is open."},
	{"There is no doubt but that he was right.", "No doubt he was right."},
	{"The wood is used for fuel purposes.", "The wood is used for fuel."},
	{"He is a man who works in a hasty manner.", "He works hastily."},
	{"This is a subject which needs care.", "This subject needs care."},
	{"His story is a strange one.", "His story is strange."},
	{"Owing to the fact that he was ill, he stayed home.", "Since he was ill, he stayed home."},
	{"In spite of the fact that it rained, we went out.", "Though it rained, we went out."},
	{"I was unaware of the fact that the shop was closed.", "I was unaware that the shop was closed."},
	{"His brother, who is a member of the same firm, agreed.", "His brother, a member of the same firm, agreed."},
	{"Trafalgar, which was Nelson's last battle, ended the threat.", "Trafalgar, Nelson's last battle, ended the threat."},
}

func TestExpertEditsStayQuiet(t *testing.T) {
	var flagged []string
	for _, e := range strunkEdits {
		r := editRequest(e[0], e[1])
		fs := check.Check(r)
		if protocol.StatusOf(fs) == protocol.StatusBlock {
			t.Errorf("Strunk's edit %q -> %q is blocked: %v", e[0], e[1], fs)
		}
		for _, f := range fs {
			if f.Level != protocol.LevelNote && f.Code != "polarity_changed" {
				t.Errorf("Strunk's edit %q -> %q got %s; only rephrased negations may ask for review", e[0], e[1], f.Code)
			}
		}
		if protocol.StatusOf(fs) != protocol.StatusClear {
			flagged = append(flagged, e[0])
		}
	}
	t.Logf("expert edits: %d of %d clear, %d asked for review (rephrased negation): %q",
		len(strunkEdits)-len(flagged), len(strunkEdits), len(flagged), flagged)
}

// mutation turns one word of a sentence into a defect the checker must
// name. Each returns the replacement and whether the word applies.
type mutation struct {
	name, code string
	apply      func(word string, next string) (string, bool)
}

func mutations() []mutation {
	swap := func(pairs ...string) func(string, string) (string, bool) {
		return func(w, _ string) (string, bool) {
			for i := 0; i < len(pairs); i += 2 {
				if strings.EqualFold(w, pairs[i]) {
					return matchCase(w, pairs[i+1]), true
				}
			}
			return "", false
		}
	}
	return []mutation{
		{"change a number", "quantity_changed", swap("three", "five", "four", "six", "seven", "eight", "nineteen", "nine", "twenty", "thirty")},
		{"drop a negation", "polarity_changed", swap("not", "", "never", "", "cannot", "can", "nor", "and")},
		{"add a negation", "polarity_changed", func(w, next string) (string, bool) {
			aux := []string{"is", "are", "was", "were", "shall", "will", "can", "may", "should", "have", "has", "had"}
			if slices.Contains(aux, strings.ToLower(w)) && !slices.Contains([]string{"not", "never", "no"}, strings.ToLower(next)) {
				return w + " not", true
			}
			return "", false
		}},
		{"change a quantifier", "scope_changed", swap("all", "some", "every", "some", "each", "some", "most", "few", "some", "all")},
		{"drop a qualifier", "qualifier_changed", swap("only", "", "nearly", "", "almost", "", "mostly", "", "partly", "")},
		{"flip a condition", "condition_changed", swap("if", "unless", "unless", "if", "when", "unless")},
	}
}

func matchCase(model, w string) string {
	if w != "" && model != "" && model[0] >= 'A' && model[0] <= 'Z' {
		return strings.ToUpper(w[:1]) + w[1:]
	}
	return w
}

// TestInjectedDefectsAreCaught applies every mutation to every word of the
// reference prose, one at a time, and requires the checker to report the
// mutation's own code.
func TestInjectedDefectsAreCaught(t *testing.T) {
	type tally struct{ caught, total int }
	results := map[string]*tally{}
	var misses []string
	for name, s := range references(t) {
		toks := text.Tokens(s, text.Span{End: len(s)})
		for i, tok := range toks {
			next := ""
			if i+1 < len(toks) {
				next = toks[i+1].Text
			}
			for _, m := range mutations() {
				repl, ok := m.apply(tok.Text, next)
				if !ok {
					continue
				}
				src, end := s, tok.Span.End
				if repl == "" && end < len(s) && s[end] == ' ' {
					end++ // drop the word and one space after it
				}
				cand := s[:tok.Span.Start] + repl + s[end:]
				res := results[m.name]
				if res == nil {
					res = &tally{}
					results[m.name] = res
				}
				res.total++
				if slices.ContainsFunc(check.Check(editRequest(src, cand)), func(f protocol.Finding) bool { return f.Code == m.code }) {
					res.caught++
				} else {
					misses = append(misses, fmt.Sprintf("%s: %s %q", name, m.name, tok.Text))
				}
			}
		}
	}
	names := make([]string, 0, len(results))
	for n := range results {
		names = append(names, n)
	}
	slices.Sort(names)
	for _, n := range names {
		r := results[n]
		t.Logf("%-20s caught %3d of %3d", n, r.caught, r.total)
		if r.caught*10 < r.total*9 {
			t.Errorf("%s: caught %d of %d, want at least 90%%", n, r.caught, r.total)
		}
	}
	if len(misses) > 0 {
		t.Logf("misses: %q", misses)
	}
}
