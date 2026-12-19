# unslop

**Write something you can send, say or publish without having to fix the facts.**

unslop is one skill for Claude Code and Codex plus a small local Go binary. The model in your session writes. The binary checks the exact text it wants to give you against your notes and says where the facts moved: who did what, amounts and units, dates, conditions, negations, qualifiers, recipients, links and code. It needs no API key, server, database or extra model, and your text never leaves your machine.

```text
Notes:   I wrote tests for Go service. Team built it. Two timeouts in staging. No production data.
Draft:   I built a reliable Go service and reduced production timeouts.
unslop:  review · actor_changed on "built" · actor_changed on "reduced"
Fixed:   The team built the service. I wrote the tests. We saw two timeouts in staging.
         We don't have production data yet.
unslop:  clear
```

## Install in two commands

```sh
go install github.com/ALIBRAGIMOV/unslop/cmd/unslop@latest
unslop setup claude        # or: unslop setup codex
```

Then start a new session and ask for what you need: *"Reply to the recruiter: can't make today, covering an incident, ask for 6 January."* The skill drafts the message, runs `unslop check` on the exact text, fixes what it flags, and gives you one sendable version.

- Needs Go 1.27.5 or later. If `unslop` is not found, add `$(go env GOPATH)/bin` to your `PATH`.
- `setup` installs the skill built into the binary, so the instructions always match the binary. It checks that `unslop` is on your `PATH` first and never overwrites an existing skill named `unslop`. Use `--project DIR` to install it for one repository only.
- To upgrade, run `go install …@latest` again, delete `~/.claude/skills/unslop` (or `~/.agents/skills/unslop`), and run `setup` again.
- No Go? Tagged releases attach prebuilt binaries for macOS, Linux and Windows.

## Ten examples, before and after

Every verdict below is real output from `unslop check`. The "before" drafts are the kind of polished but inaccurate text an assistant produces. The "after" texts keep the facts.

### 1. An interview answer that gives credit where it belongs

Notes: *I wrote tests for Go service. Team built it. Two timeouts in staging. No production data.*

| | Text | unslop |
| --- | --- | --- |
| Before | I built a reliable Go service and reduced production timeouts. | **review** · `actor_changed` on "built" and on "reduced" |
| After | The team built the service. I wrote the tests. We saw two timeouts in staging. We don't have production data yet. | **clear** |

A number written differently can neither hide a role change nor be mistaken for one. Source: *I wrote the tests for our Go service. It has 12 packages.*

| Candidate | unslop |
| --- | --- |
| I wrote our Go service's tests. It has 12 packages. | **clear** |
| I built our Go service. It has 12 packages. | **review** · `actor_changed` on "built" |
| I built our Go service. It has a dozen packages. | **review** · `actor_changed` on "built" (and nothing about the dozen) |
| I wrote our Go service's tests. It has a dozen packages. | **clear** |

### 2. A reschedule message that keeps the date

Notes: *Can't make today's interview. Covering an incident. Ask for 6 January.*

| | Text | unslop |
| --- | --- | --- |
| Before | Hi [Name], I can't make today's interview. Let's move it to 7 January. | **review** · `placeholder` on "[Name]", `time_changed` on "7 January" |
| After | I'm sorry, I can't make today's interview. I'm covering an incident at work. Could we move it to 6 January? | **clear** |

### 3. "Make it sound more senior" without claiming more

Source: *I helped with the rollout and wrote the rollback checks.*

| | Text | unslop |
| --- | --- | --- |
| Before | I led the rollout and wrote the rollback checks. | **review** · `actor_changed` on "led" |
| After | I wrote the rollback checks and helped with the rollout. | **clear** |

### 4. A PR update that stays in staging

Notes: *Staging p95 fell from 260 ms to 180 ms after the change. No production data.*

| | Text | unslop |
| --- | --- | --- |
| Before | Production p95 fell from 260 ms to 180 ms, a 31% drop. | **review** · `scope_changed` on "260 ms" and "180 ms", `quantity_changed` on "31%" |
| After | Staging p95 fell from 260 ms to 180 ms after the change. We have no production data yet. | **clear** |

### 5. Every number kept, two facts swapped

Source: *Staging p95 is 180 ms. Production p95 is 260 ms.* Sorting the numbers would see no change. unslop binds each amount to its environment and metric.

| | Text | unslop |
| --- | --- | --- |
| Before | Staging p95 is 260 ms. Production p95 is 180 ms. | **review** · `scope_changed` on "260 ms" and "180 ms" |
| After | Production p95 is 260 ms; staging p95 is 180 ms. | **clear** |

### 6. Units: exact conversions pass, wrong units do not

Source: *Uploads are capped at 5 MB. Jobs time out after 2 s.*

| | Text | unslop |
| --- | --- | --- |
| Before | Uploads are capped at 5 Mb. Jobs time out after 20 ms. | **review** · `unit_case` on "Mb" (megabits), `quantity_changed` on "20 ms", `quantity_missing` on "2 s" |
| After | Uploads are capped at 5 MB, and jobs time out after 2000 ms. | **clear** (2 s = 2000 ms, compared as exact fractions) |

### 7. The same words, the opposite meaning

Source: *If QA approves, deploy on Monday. We did not ship billing.*

| | Text | unslop |
| --- | --- | --- |
| Before | Deploy on Monday. We shipped billing. | **review** · `condition_changed` on "Deploy on Monday.", `polarity_changed` on "We shipped billing." |
| After | Deploy on Monday if QA approves. We have not shipped billing. | **clear** |

### 8. Markdown: links stay bound to their labels, code stays exact

Source: *Download for \[Linux\](…/linux.tar.gz) or \[Mac\](…/mac.dmg), then run \`make install\`.*

| | Text | unslop |
| --- | --- | --- |
| Before | Download for \[Linux\](…/mac.dmg) or \[Mac\](…/linux.tar.gz), then run \`make\`. | **block** · `link_swapped` on "Linux" and "Mac", `code_changed` on "make install" |
| After | Run \`make install\` after you download for \[Mac\](…/mac.dmg) or \[Linux\](…/linux.tar.gz). | **clear** |

### 9. Locks: exact terms, private names, a word limit

Request: `"terms":["Go"]`, `"exclude":["Kestrel"]`, `"max_words":12`. Source: *Thanks for reviewing my Go code for Project Kestrel. It helped a lot.*

| | Text | unslop |
| --- | --- | --- |
| Before | Thank you so much for taking the time to review my Google code for Project Kestrel! | **block** · `term_missing` on "Go" ("Go" never matches "Google"), `excluded` on "Kestrel", `word_limit` from word 13 |
| After | Thanks for reviewing my Go code. It helped a lot. | **clear** |

### 10. Invisible characters: remove what is safe, keep what matters

Source: `See you to\u200bmorrow 👩‍💻`, with a zero-width space inside "tomorrow" and a zero-width joiner inside the emoji.

```text
unslop clean           → 1 removable: U+200B at bytes 10-13, actions "delete" or "space"
                         (the emoji's U+200D is not offered: it holds the emoji together)
unslop clean --apply   → "See you tomorrow 👩‍💻"  (only the selected bytes changed)
unslop check (mode clean, same edits) → clear; any other change is clean_mismatch
```

Text that is already right stays right: *"Could you review this by Friday?"* checked against itself is **clear**, and rewriting it is treated as a defect.

## How it works

```mermaid
flowchart LR
    A["Your request and notes"] --> B["Host model writes one candidate"]
    B --> C["unslop check: exact text vs notes"]
    C -->|clear| D["Host still reads it against the notes, then delivers"]
    C -->|review| E["Host compares each finding with the evidence and fixes the span"]
    E --> C
    C -->|block or error| F["Not delivered: host repairs once or says what is blocking"]
```

The model decides what reads well. The binary decides what can be checked by rule:

| What changes | unslop | Then |
| --- | --- | --- |
| A required term, an excluded string, the word limit, code or a link target | **block** (exit 2) | Restore it, or resolve the conflict with you |
| Amounts, units, dates, scope, qualifiers, conditions, negation, owner, recipient | **review** (exit 1) | Match it to the source; a harmless equivalent may stand |
| A stock phrase the draft added ("thrilled to announce") | **note** | Edit only if it helps; style is never evidence of who wrote it |
| A claim that looks accurate but draws an unsupported conclusion | not mechanical | The host checks causation, role and scope on every pass |

## Commands

| Command | What it does |
| --- | --- |
| `unslop check` | Compares `candidate` with the immutable `source` and returns located findings |
| `unslop clean` | Previews invisible characters: what can go, with ready edits, and what is protected, and why |
| `unslop clean --apply` | Applies selected edits and returns the exact cleaned text |
| `unslop brief` | Returns the guide for a channel (message, interview, linkedin, technical) and warnings about the source |
| `unslop eval` | Scores JSONL fixtures by finding code, level, side and byte range |
| `unslop setup claude\|codex` | Installs the skill |
| `unslop version` | Release, build, protocols and capabilities |

Requests are one JSON object on stdin, never text in arguments:

```json
{"version":2,"mode":"edit","channel":"technical","format":"plain","source":"Upload 5 MB.","candidate":"Upload 5 Mb."}
```

```json
{"version":2,"status":"review","channel":"technical","words":3,"findings":[{"code":"unit_case","level":"review","side":"candidate","start":9,"end":11,"hint":"The unit's case changed. Check bytes against bits, or milli against mega, in the source."}],"total":1,"truncated":false}
```

Exit codes: `0` clear, `1` review, `2` block, `3` error. Offsets are half-open UTF-8 byte ranges. A response holds up to 24 findings; use `--offset` for the rest. Optional fields are `keep` (case-sensitive substrings), `terms` (whole terms), `exclude` (case-insensitive), `max_words`, and in clean mode `edits` and `footer`. `unslop COMMAND --help` documents each command with a runnable example.

Decoding is strict: duplicate or case-aliased keys, unknown fields, nulls, trailing data, invalid UTF-8, unpaired surrogates, deep nesting and over-limit inputs are errors. Error messages name fields and offsets and never repeat your text.

## Evidence

All numbers below are reproducible with the commands shown.

**Reference prose** (`go test ./acceptance -run 'Reference|Expert|Injected' -v`). This is a CheckList-style test on public-domain prose: Lincoln's Gettysburg Address, Shakespeare's Sonnet 18 and Strunk's *The Elements of Style* (1918).

| Test | Result |
| --- | --- |
| Unchanged reference texts checked against themselves | 0 findings; cleanup proposes 0 removals |
| Strunk's own before-and-after edits (rules 10 to 13) | 16 of 18 clear; 2 ask for review, both rephrased negations ("not allowed" → "forbidden") that only a reader can confirm |
| One injected defect at a time, which must be named with the right code | 67 of 67: numbers 6/6, added negation 34/34, dropped negation 10/10, quantifiers 11/11, qualifiers 3/3, conditions 3/3 |

These cases are what the checker is built to catch, so they show it works, not that it writes well.

**Fixtures** (`unslop eval < acceptance/testdata/eval.jsonl`): 26 scored cases pass, including the role, binding, unit, link, polarity, condition, locale and cleanup cases from the design. One causation case is labelled semantic, counted and left unscored, because only the host or a person can judge it.

**With and without the skill** (`go run ./internal/devtool/hosteval -model sonnet`, full report in [`docs/host-comparison.md`](docs/host-comparison.md)). Claude Code ran headless in fresh temporary projects. The same 8 everyday tasks went to two arms: no skill, and the skill with the CLI. Every delivered answer was then scored by `unslop check` against the task's facts.

| Arm | Clean answers | What went wrong |
| --- | --- | --- |
| No skill | 5 of 8 | `[Name]` and `[Your name]` left in a "just the message" reply; "I led key parts of the rollout"; an invented "a drop of about 31%" |
| Skill + CLI | 7 of 8 | one review the host judged harmless ("can't step away", an added clause) |

Both arms returned the good original ("Could you review this by Friday?") unchanged. The skill ran the CLI in 6 of 8 tasks; the other two were one-line edits it got right anyway. Some flaws in the no-skill answers are invisible to any checker: a 167-word LinkedIn post that adds claims about Persian scripts and BOMs, and an interview answer saying the tests "surfaced" the timeouts, which the notes never say. Those stay with the host and with people. This is a small pilot with one model and one run per task, so it shows the failure modes, not a ranking.

The earlier runs paid for themselves:

- Claude Code's shell safety check rejects inline JSON ("a quote after an opening brace"), and pre-approved tools can only read files in the working directory. So the skill now writes `.unslop-request.json` there and deletes it after the check.
- A sharper skill description raised how often the skill ran from 3 of 8 tasks to 6 of 8.
- Real drafts exposed false alarms that are now fixed and tested: "No," as an answer, "set to 5 MB", repeated dates, merged sentences, temp paths read as numbers, and "for" read as a recipient.

**Tests**: unit and acceptance tests run under the race detector. Five fuzz targets cover decoding, case folding, cleanup replay, identity (unchanged text never gets a review) and finding offsets. The suites caught real bugs during development: a panic in cleanup replay, an identity failure found by fuzzing, a date pattern that borrowed the next date's year, and negations the reference-prose test missed. Each is now a regression test. The repository passes `goharness verify` (gofmt, vet, a strict golangci-lint set, race and goroutine-leak checks, mutation testing, a vulnerability scan) with every claim admitted.

**Speed** (Apple M1 Pro, Go 1.27.5): the in-process check of the swapped-p95 pair takes about 0.13 ms. A fresh process, including launch and JSON, takes 6.0 ms at p50 and 6.8 ms at p95 for a short message (5 warm-ups, 100 runs).

## Compared with other writing skills

The design reviewed twelve popular writing skills and three engineering references. unslop takes their best ideas in its own words:

- Keep voice samples apart from facts.
- Separate a mechanical audit from editorial judgement.
- Preserve timing, attribution and certainty.
- Test that good text survives unchanged.

It deliberately does not adopt blanket rules such as "remove all adverbs", "never use the passive" or "no em dashes". Strunk himself calls the passive "frequently convenient and sometimes necessary", and "approximately" can carry the precision a claim depends on. Pattern rules also misfire on second-language writers, so unslop only notes stock phrases a draft *adds*, never ones already in your text. Its main difference is the binary: the other skills ask the model to remember the facts, and unslop checks them.

## Limits

- The binary checks mechanics. Causation ("after" becoming "because"), subtle shifts in role, and missing essentials need the host's reading on every pass, even when the result is clear.
- A skill cannot force a model to use a tool. In chat this is best effort; in a file or CI workflow, run `unslop check` on the final bytes yourself.
- The cues are English. Other languages get the structural checks (locks, links, code, units, invisible characters) only.
- Raw HTML inside Markdown is reported as `unsupported_format`, because its links cannot be protected.
- No check can prove text is free of statistical watermarks, so unslop never claims it is.
- The v0.2 prototype's 48 historical fixtures are not in this repository. The cases the design describes are rebuilt from its text, and no old result is claimed.

## Development

```sh
go run ./internal/devtool/check      # gofmt, vet, race tests, fixture eval: what CI runs on every PR
goharness verify --agent             # the full admission gate used for this repository
go run ./internal/devtool/hosteval   # real host runs with and without the skill (spends tokens)
```

The repository is set up for long unattended sessions:

- `CLAUDE.md` holds only what the code cannot show.
- `.claude/settings.json` denies irreversible commands and edits to the files that decide what passes.
- A Go Stop hook (`internal/devtool/onstop`) runs the checks in cloud sessions.
- CI runs the same checks plus fuzzing and benchmarks.
- `CODEOWNERS` and `REVIEW.md` define what needs review.
- `.claude/skills/verify` explains how to try a change for real.

All code is Go. The design brief is [`unslop-system-design-opus.md`](unslop-system-design-opus.md).

MIT licensed.
