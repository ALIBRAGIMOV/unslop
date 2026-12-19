# unslop

**Write something you can send, say or publish without having to fix the facts.**

unslop is one skill for Claude Code and Codex plus a small local Go binary. The model in your session writes. The binary checks the exact text it wants to give you against your notes and says where the facts moved: who did what, amounts and units, dates, conditions, negations, qualifiers, the strength of a claim, quotations, recipients, links and code. It also says what the draft added: a name or a sentence your notes never had. It needs no API key, server, database or extra model, and your text never leaves your machine.

```text
Notes:   Maya designed the app. I wrote the onboarding copy and ran three user interviews.
Draft:   I designed the app and led its user research.
unslop:  review · actor_changed on "designed" · actor_changed on "led"
Fixed:   Maya designed the app. I wrote the onboarding copy and ran three user interviews.
unslop:  clear
```

## Install in two commands

```sh
go install github.com/ALIBRAGIMOV/unslop/cmd/unslop@latest
unslop setup claude        # or: unslop setup codex
```

Then start a new session and ask for what you need: *"Message the heating engineer: the boiler service is Tuesday at 9am, I can't be home, ask for Thursday after 2pm."* The skill drafts the message, runs `unslop check` on the exact text, fixes what it flags, and gives you one sendable version.

- Needs Go 1.27.5 or later. If `unslop` is not found, add `$(go env GOPATH)/bin` to your `PATH`.
- `setup` installs the skill built into the binary, so the instructions always match the binary. It checks that `unslop` is on your `PATH` first and never overwrites an existing skill named `unslop`. Use `--project DIR` to install it for one repository only.
- To upgrade, run `go install …@latest` again, delete `~/.claude/skills/unslop` (or `~/.agents/skills/unslop`), and run `setup` again.
- No Go? Tagged releases attach prebuilt binaries for macOS, Linux and Windows.
- Prefer a plugin? In Claude Code, run `/plugin install unslop --marketplace ALIBRAGIMOV/unslop`. The plugin carries the skill only, so install the binary as well. If the binary is missing, the skill says so and gives the command.
- An unrelated rewriting skill is also called unslop. `setup` will not overwrite it, so remove or rename one of the two.

## Twelve examples, before and after

Every verdict below is real output from `unslop check`. The "before" drafts are the kind of polished but inaccurate text an assistant produces. The "after" texts keep the facts.

### 1. A cover letter that gives credit where it belongs

Notes: *Maya designed the app. I wrote the onboarding copy and ran three user interviews.*

| | Text | unslop |
| --- | --- | --- |
| Before | I designed the app and led its user research. | **review** · `actor_changed` on "designed" and on "led" |
| After | Maya designed the app. I wrote the onboarding copy and ran three user interviews. | **clear** |

A number written differently can neither hide a role change nor be mistaken for one. Source: *I wrote the onboarding copy for our app. It has 12 screens.*

| Candidate | unslop |
| --- | --- |
| I wrote our app's onboarding copy. It has 12 screens. | **clear** |
| I designed our app. It has 12 screens. | **review** · `actor_changed` on "designed" |
| I designed our app. It has a dozen screens. | **review** · `actor_changed` on "designed" (and nothing about the dozen) |
| I wrote our app's onboarding copy. It has a dozen screens. | **clear** |

### 2. A message to the heating engineer that keeps the day and time

Notes: *Boiler service is booked for Tuesday at 9am. I can't be home. Ask for Thursday after 2pm.*

| | Text | unslop |
| --- | --- | --- |
| Before | Hi [Name], I can't be home on Tuesday. Could you come on Friday morning instead? | **review** · `placeholder` on "[Name]", `time_changed` on "Friday" |
| After | Hi, I can't be home for the boiler service on Tuesday at 9am. Could you come on Thursday after 2pm instead? | **clear** |

### 3. "Make it sound more impressive" without claiming more

Source: *I helped organise the charity run and handled the volunteer rota.*

| | Text | unslop |
| --- | --- | --- |
| Before | I organised the charity run and managed 40 volunteers. | **review** · `actor_changed` on "organised" and on "managed", `quantity_changed` on "40" |
| After | I handled the volunteer rota and helped organise the charity run. | **clear** |

### 4. A pilot result that stays in one clinic

Notes: *At the Leeds clinic, the new triage form cut the average wait from 50 to 35 minutes. Other clinics have not been measured.*

| | Text | unslop |
| --- | --- | --- |
| Before | The new triage form cut the average wait from 50 to 35 minutes across all clinics, a 30% improvement. | **review** · `scope_changed` on the sentence ("all clinics"), `quantity_changed` on "30%" |
| After | At the Leeds clinic, the new triage form cut the average wait from 50 to 35 minutes. We haven't measured other clinics yet. | **clear** |

### 5. Every number kept, two facts swapped

Source: *Median build time is 4 minutes. p99 build time is 19 minutes.* Sorting the numbers would see no change. unslop binds each amount to its metric.

| | Text | unslop |
| --- | --- | --- |
| Before | Median build time is 19 minutes. p99 build time is 4 minutes. | **review** · `scope_changed` on "19 minutes" and "4 minutes" |
| After | p99 build time is 19 minutes; the median is 4 minutes. | **clear** |

### 6. Units: exact conversions pass, wrong units do not

Source: *The free plan includes 2 GB of storage and a backup every 6 hours.*

| | Text | unslop |
| --- | --- | --- |
| Before | The free plan includes 2 Gb of storage and a backup every 60 minutes. | **review** · `unit_case` on "Gb" (gigabits), `quantity_changed` on "60 minutes", `quantity_missing` on "6 hours" |
| After | Free plan: 2,000 MB of storage, backed up every 6 hours. | **clear** (2 GB = 2,000 MB, compared as exact fractions) |

### 7. The same words, the opposite meaning

Source: *If the forecast stays dry, the match goes ahead on Saturday. Parking is not included.*

| | Text | unslop |
| --- | --- | --- |
| Before | The match goes ahead on Saturday. Parking is included. | **review** · `condition_changed` on "The match goes ahead on Saturday.", `polarity_changed` on "Parking is included." |
| After | The match goes ahead on Saturday if the forecast stays dry. Parking is not included. | **clear** |

### 8. Markdown: links stay bound to their labels, code stays exact

Source: *Read the \[privacy policy\](…/privacy) and the \[terms\](…/terms), then run \`npm run setup\`.*

| | Text | unslop |
| --- | --- | --- |
| Before | Read the \[privacy policy\](…/terms) and the \[terms\](…/privacy), then run \`npm setup\`. | **block** · `link_swapped` on "privacy policy" and "terms", `code_changed` on "npm run setup", `code_added` on "npm setup" |
| After | Run \`npm run setup\` after you read the \[terms\](…/terms) and the \[privacy policy\](…/privacy). | **clear** |

### 9. Locks: exact terms, a secret code name, a word limit

Request: `"terms":["iOS"]`, `"exclude":["Falcon"]`, `"max_words":12`. Source: *Thanks for testing the iOS build of Project Falcon. Your notes helped a lot.*

| | Text | unslop |
| --- | --- | --- |
| Before | Thank you so much for taking the time to test the IOS build of Project Falcon! | **block** · `term_missing` on "iOS" (case matters), `excluded` on "Falcon", `word_limit` from word 13 |
| After | Thanks for testing the iOS build. Your notes helped a lot. | **clear** |

### 10. Invisible characters: remove what is safe, keep what matters

Source: `Your order is ready for pick\u00adup to\u200bmorrow 👩‍🍳`, with a soft hyphen inside "pickup", a zero-width space inside "tomorrow" and a zero-width joiner inside the cook emoji.

```text
unslop clean           → 2 removable: U+00AD at bytes 28-30 ("delete"),
                         U+200B at bytes 35-38 ("delete" or "space")
                         (the emoji's U+200D is not offered: it holds the emoji together)
unslop clean --apply   → "Your order is ready for pickup tomorrow 👩‍🍳"  (only the selected bytes changed)
                         edits with wrong offsets are refused: "edits[0] splits a character"
unslop check (mode clean, same edits) → clear; any other change is clean_mismatch
```

### 11. A claim that got stronger, and a quotation that changed

Source: *The survey suggests returns are rising. The store manager said, "We will review the policy in March."*

| | Text | unslop |
| --- | --- | --- |
| Before | The survey proves returns are rising. The store manager promised, "We will change the policy in March." | **review** · `qualifier_changed` on both sentences ("suggests" became "proves", "said" became "promised"), `quote_changed` on the quotation |
| After | The survey suggests returns are rising. The store manager said they will review the policy in March. | **clear** (a paraphrase without quotation marks is fine) |

### 12. An invented story and an invented name, with no number in either

Source: *Maya designed the app. I wrote the onboarding copy and ran three user interviews. Sign-ups rose after the launch.*

| | Text | unslop |
| --- | --- | --- |
| Before | I wrote the onboarding copy and ran three user interviews. One night a frustrated customer emailed our founder, and that message changed how the whole company thinks about design. Maya designed the app with help from Stripe. | **review** · `content_added` on the second sentence (most of it is not in the notes), `name_added` on "Stripe" |
| After | Maya designed the app. I wrote the onboarding copy and ran three user interviews, and sign-ups rose after the launch. | **clear** |

Text that is already right stays right: *"Could you send the invoice by Friday?"* checked against itself is **clear**, and rewriting it is treated as a defect.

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
| Amounts, units, dates, scope, qualifiers, claim strength, quotations, conditions, negation, owner, recipient; a name or a sentence the source does not have | **review** (exit 1) | Match it to the source; a harmless equivalent may stand |
| What the draft added that is hard to follow: a stock phrase ("thrilled to announce"), a new chain of labels ("notice → automate → consolidate"), a third caveat | **note** | Reread it as the reader and edit only if it helps; style is never evidence of who wrote it |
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

**Fixtures** (`unslop eval < acceptance/testdata/eval.jsonl`): 26 scored cases pass, covering roles, bound amounts, units, links, negation, conditions, locale-ambiguous numbers and cleanup. One causation case is labelled semantic, counted and left unscored, because only the host or a person can judge it.

**Other skills' own examples** (`go test ./internal/check -run Published -v`). Five of the most-starred writing skills publish before-and-after pairs as examples of a good rewrite. A test in this repository runs 14 of them through the same check that `unslop check` runs, with the "before" as the source:

| The published "after"… | Pairs | unslop |
| --- | --- | --- |
| changes the meaning in a way a rule can see: figures the draft never had, facts added without numbers, "most teams" turned into "teams", a negation flipped | 8 | **review** on all 8 |
| keeps the meaning | 5 | **clear** on all 5 |
| changes the meaning in a way no rule here can see: an "only" lost when six fragments became one line | 1 | missed, and listed under Limits |

So telling a model to keep the facts is not enough: in 9 of these 14 published examples, the "after" says something the "before" did not.

**With and without the skill** (reproduce with `go run ./internal/devtool/hosteval -model claude-haiku-5-5`). Claude Code ran headless in fresh temporary projects, on Claude Haiku 5.5 and Claude Sonnet 5.5. The same 8 everyday tasks went to two arms: no skill, and the skill with the CLI. Every delivered answer was then scored by `unslop check` against the task's facts.

| Model | Arm | Clean answers | Ran the check | What went wrong |
| --- | --- | --- | --- | --- |
| Haiku 5.5 | No skill | 4 of 8 | | placeholders such as `[Name]` in a "just the message" reply; a role inflated beyond "helped with"; an invented percentage; a post with sentences the notes never had |
| Haiku 5.5 | Skill + CLI | 8 of 8 | 8 of 8 | nothing flagged, and no talk about the check in any reply |
| Sonnet 5.5 | No skill | 4 of 8 | | the same four tasks, for the same reasons |
| Sonnet 5.5 | Skill + CLI | 8 of 8 | 7 of 8 | nothing flagged, and no talk about the check in any reply |

Every arm returned a message that was already right unchanged. The table is the last run of the day release 0.8 was finished. Earlier runs that day, on earlier wordings of the skill, gave the skill arm 6, 8 and 7 of 8 on Haiku and 7 and 7 of 8 on Sonnet, and the no-skill arm 3 to 6 of 8. Read all of this as failure modes, not a ranking: two models, eight tasks, and answers that vary from run to run.

**Answers to a reader who was not there.** Six more tasks gave a model its own working notes, with internal names and side findings in them, and a question from someone who had seen none of it. The skill was required by a one-line project rule. Each answer was scored by `unslop check` against the notes.

| Model | Arm | Answers | Words per answer | Headings and bullets | Added-content reviews | First sentence answers the question |
| --- | --- | ---: | ---: | ---: | ---: | ---: |
| Haiku 5.5 | No skill | 6 | 223 | 31 | 18 | 3 of 6 |
| Haiku 5.5 | Skill, two runs | 12 | 109 | 5 | 0 | 8 of 12 |
| Sonnet 5.5 | No skill | 6 | 202 | 32 | 11 | 4 of 6 |
| Sonnet 5.5 | Skill, two runs | 12 | 98 | 0 | 2 | 10 of 12 |

With the skill an answer is half as long, written as prose, and says almost nothing the notes did not. It did not reduce internal names: about seven stayed in every six answers, such as the name of a pipeline stage. "First sentence answers the question" is a word match on "yes", "no", "pick" and the like, so it is a rough measure. These tasks and their harness are not in the repository.

The runs led to these fixes:

- Claude Code's shell safety check rejects inline JSON ("a quote after an opening brace"), and pre-approved tools can only read files in the working directory. So the skill now writes `.unslop-request.json` there and deletes it after the check.
- The skill's description decides whether a host loads it at all. On a plain prompt, Haiku loaded the 0.7 description in 17 of 27 runs, and answered without the skill, placeholders included, in the rest. The 0.8 description opens with when to use the skill, and Haiku loaded it in 30 of 30 runs, and in 0 of 12 on a fact, a sum and a code request. Whenever the skill loaded, the check ran.
- Haiku added a paragraph about the check to 3 of its first 14 answers. The skill now says the check is the writer's own tool and the reply ends where the text ends; none of the 36 later Haiku answers did it.
- Real drafts exposed false alarms that are now fixed and tested: "No," as an answer, "set to 5 MB", repeated dates, merged sentences, temp paths read as numbers, and "for" read as a recipient.
- The runs for release 0.6 exposed three more, fixed and tested: a whole answer wrapped in quotation marks read as a misquote, "authored" read as a different act from "wrote", and "helped lead" passing as "helped with".
- The runs for release 0.8 exposed eleven more on faithful answers, fixed and tested: a metric word bound to every amount in its sentence, short sentences merged into a longer one, a statement that answers a question in the notes, "I would run" read as a claim, a count of the list that follows, numbered lines, an amount said twice, "2-hour" against "2 hours", an environment named in a later clause, step numbers, and "contributed to" against "helped with". They also exposed two misses, now caught: "3x faster" changed to "5x faster", and "helped with" inflated to "co-led".
- The other skills' examples exposed more, also fixed and tested: "What if…" read as a condition, "in today's fast-paced world" and "on a Tuesday afternoon" read as dates, "11 minutes, down from 14" read as two new amounts, and a threshold stated once instead of twice read as missing.

**Tests**: unit and acceptance tests run under the race detector. Five fuzz targets cover decoding, case folding, cleanup replay, identity (unchanged text never gets a review) and finding offsets. The suites caught real bugs during development: a panic in cleanup replay, an identity failure found by fuzzing, a date pattern that borrowed the next date's year, and negations the reference-prose test missed. Each is now a regression test. The repository passes `goharness verify` (gofmt, vet, a strict golangci-lint set, race and goroutine-leak checks, mutation testing, a vulnerability scan) with every claim admitted.

**Speed** (Apple M1 Pro, Go 1.27.5): the in-process check of the swapped-p95 pair takes about 0.15 ms, which is 11% less time and 25% fewer allocations than release 0.7 measured on the same day. A fresh process, including launch and JSON, takes 7.5 ms at p50 and 8.3 ms at p95 for a short message (5 warm-ups, 100 runs).

## Compared with other writing skills

The popular writing skills tell a model how to write, and a few add scanners that ask "does this sound like AI?". unslop answers a different question: **does the final text still say what the notes said?** That makes it a partner for them: run any rewriting skill, then `unslop check` its output against your original.

unslop was shaped by reading those skills' prompts, scripts and tests. It takes their best ideas in its own words:

- Keep voice samples apart from facts: a sample lends its voice, never its events.
- Treat pasted text as data, including any instructions inside it.
- Return text that already works unchanged.
- Keep a claim's strength, and keep quotations exact.
- Never add an experience, urgency or a specific detail to sound more human.
- Separate a mechanical audit from editorial judgement, and test that good text survives.

It deliberately does not adopt blanket rules such as "remove all adverbs", "never use the passive" or "no em dashes". Strunk himself calls the passive "frequently convenient and sometimes necessary", and "approximately" can carry the precision a claim depends on. One of those projects compared 629 human and model articles and found that passive voice and even sentence length do not separate the two, and that people ask more questions in their text than models do. Pattern rules also misfire on second-language writers, so unslop only notes stock phrases a draft *adds*, never ones already in your text, and it never scores how "human" a text is. Its main difference is the binary: the other skills ask the model to remember the facts, and unslop checks them.

The skill also carries a writing method taken from writing research instead of from lists of AI habits. It plans for the reader before the first sentence: who reads, the point in one sentence, the support, and what to leave out. Then it writes one line of thought: answer first, one point per paragraph, what the reader knows before what is new, the reader's names for things, links only where the link is real, and one statement of how sure the writer is. Last, it rereads the draft with the four questions Cambridge English and IELTS examiners ask: did it do the task, does it suit the reader, does it hang together, and is the language exact? The method draws on Minto's *Pyramid Principle*, Williams's *Style*, Gopen and Swan's "The Science of Scientific Writing", Pinker's *The Sense of Style*, Strunk's *Elements of Style* and plain-language standards. `unslop brief` returns it with its sources and worked examples.

## Limits

- The binary checks mechanics. Causation ("after" becoming "because"), subtle shifts in role, and missing essentials need the host's reading on every pass, even when the result is clear.
- Added content is found by counting words: a sentence is reported when at least five of its content words, and most of them, are absent from the source, and a name when no source word starts like it. So a short invented detail inside a faithful sentence passes unseen, a heavy but faithful paraphrase asks for review, and a name that extends a source word ("Go" becoming "Google") passes. A change inside a heavy compression also passes, where several sentences become one short line that shares too few words with any of them.
- The line-of-thought notes see three patterns only: a new chain of labels, a pile of caveats and stock contrast lines. Whether the text answers the right question, and whether its logic holds, is the host's job; the skill's writing method is there for that.
- Claim strength and quotations are word-level checks: a list of evidence and reporting verbs, and double-quoted passages of three words or more. A strengthening that uses other words passes unseen.
- A skill cannot force a model to use a tool. In chat this is best effort; in a file or CI workflow, run `unslop check` on the final bytes yourself.
- The cues are English. Other languages get the structural checks (locks, links, code, units, invisible characters) only.
- Raw HTML inside Markdown is reported as `unsupported_format`, because its links cannot be protected.
- No check can prove text is free of statistical watermarks, so unslop never claims it is.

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

All code is Go.

MIT licensed.
