# unslop

**Text your reader understands the first time, with every fact still true to your notes.**

unslop is one skill for Claude Code and Codex, plus a small local program written in Go. The model in your session writes. The skill tells it what a reader needs, and the program compares the finished text with your notes and says where the facts moved. It needs no API key, server or second model, and your text never leaves your machine.

It is for two problems that AI writing has.

**The text is true but hard to follow.** Someone asks, *"Will the exhibition open on Friday?"* The model has a page of notes, so it reports them:

> The labels are the main issue. 3 of 40 were reprinted after proof B was approved by mistake. New ones arrive on Thursday at noon. Lighting passed checklist L2. The Room 4 humidity sensor was replaced. The catalogue is late.

The skill asks for a text that answers the reader:

> Yes, we open on Friday. Three labels came out in the wrong colour, so we had them reprinted. They arrive on Thursday at noon and take two hours to hang, and if they are late, we open with paper ones. The catalogue won't be there: it is a week late, so we will sell it online until then.

**The text reads well but a fact moved.** The program catches that:

```text
Notes:   Maya designed the app. I wrote the onboarding copy and ran three user interviews.
Draft:   I designed the app and led its user research.
unslop:  review · actor_changed on "designed" · actor_changed on "led"
Fixed:   Maya designed the app. I wrote the onboarding copy and ran three user interviews.
unslop:  clear
```

## Install

```sh
go install github.com/ALIBRAGIMOV/unslop/cmd/unslop@latest
unslop setup claude        # or: unslop setup codex
```

Start a new session and ask for what you need: *"Message the heating engineer: the boiler service is Tuesday at 9am, I can't be home, ask for Thursday after 2pm."* You get one message, ready to send.

- You need Go 1.27.5 or later. If `unslop` is not found, add `$(go env GOPATH)/bin` to your `PATH`. Tagged releases also attach binaries for macOS, Linux and Windows.
- To upgrade, run `go install …@latest` again, delete `~/.claude/skills/unslop` (or `~/.agents/skills/unslop`), and run `setup` again. `setup` never overwrites a skill that is already there, because an unrelated rewriting skill has the same name.
- To install it for one repository only, add `--project DIR`.
- As a Claude Code plugin: `/plugin install unslop --marketplace ALIBRAGIMOV/unslop`. The plugin holds the skill only, so install the program as well.

Claude Code asks before it writes the request file and before it runs the check. To approve both for good, add this to `~/.claude/settings.json`:

```json
{
  "permissions": {
    "allow": [
      "Bash(unslop *)",
      "Bash(rm .unslop-request.json)",
      "Bash(rm -f .unslop-request.json)",
      "Edit(**/.unslop-request.json)"
    ]
  }
}
```

## What the check catches

Every verdict here is real output of `unslop check`.

| Notes | Draft | unslop |
| --- | --- | --- |
| I helped organise the charity run and handled the volunteer rota. | I organised the charity run and managed 40 volunteers. | **review**: `actor_changed` on "organised" and "managed", `quantity_changed` on "40" |
| Ask for Thursday after 2pm. | Hi [Name], could you come on Friday morning instead? | **review**: `placeholder` on "[Name]", `time_changed` on "Friday" |
| The new motor arrives on Thursday, then there is an inspection on Friday morning. | The new motor arrives on Friday. | **review**: `time_changed` on "Friday", a day the notes give to something else |
| Median build time is 4 minutes. p99 build time is 19 minutes. | Median build time is 19 minutes. p99 build time is 4 minutes. | **review**: `scope_changed` on both amounts |
| Version 5 may fix the alerts. | Version 5 will fix the alerts. | **review**: `qualifier_changed` |
| If the forecast stays dry, the match goes ahead on Saturday. Parking is not included. | The match goes ahead on Saturday. Parking is included. | **review**: `condition_changed`, `polarity_changed` |
| At the Leeds clinic, the wait fell from 50 to 35 minutes. | The wait fell from 50 to 35 minutes across all clinics, a 30% improvement. | **review**: `scope_changed`, `quantity_changed` on "30%" |
| Sign-ups rose after the launch. | One night a frustrated customer emailed our founder, and that message changed how the whole company thinks about design. | **review**: `content_added`, because the notes have no such story |
| The manager said, "We will review the policy in March." | The manager promised, "We will change the policy in March." | **review**: `quote_changed` |

It also has to leave faithful text alone, and that is most of the work:

| Notes | Text | unslop |
| --- | --- | --- |
| It has 12 screens. | It has a dozen screens. | **clear** |
| The free plan includes 2 GB and a backup every 6 hours. | Free plan: 2,000 MB, backed up every 6 hours. | **clear**, compared as exact fractions |
| I wrote the tests. Team built it. | No, I didn't build it. The team built it, and I wrote the tests. | **clear** |
| The site was down from 23:10 to 23:52. | The site was down for 42 minutes. | **clear** |
| The cake was 65 euros. For 30 people it is 90 euros. | For 30 people it is 90 euros, so you pay 25 euros more. | **clear**, with a note that shows the sum: 90 - 65 |

You can also lock parts of a text. `terms` must survive exactly ("iOS", not "IOS"), `exclude` must not appear (a code name), and `max_words` is a limit. A broken lock is a **block**, as are a changed link or changed code in Markdown.

`unslop clean` finds invisible characters in pasted text, removes only the ones you choose, and protects those that hold an emoji or a script together. It never guesses who wrote a text.

## How it works

```mermaid
flowchart LR
    A["Your request and notes"] --> B["The model writes one text"]
    B --> C["unslop check: the text against the notes"]
    C -->|clear| D["Read once more for causes and gaps, then delivered"]
    C -->|review| E["The model compares both passages and fixes what moved"]
    E --> C
    C -->|block| F["Not delivered until it is fixed"]
```

| Level | Meaning |
| --- | --- |
| **block** (exit 2) | A lock, a link or code broke. Do not deliver. |
| **review** (exit 1) | A fact may have moved, or the notes do not have it. Compare the two passages. If they say the same thing, the text may stay. |
| **note** (exit 0) | A hint about the reader: a yes-or-no question answered late, an inside name they never used, a sum the text worked out, a stock phrase. It never changes the status. |

The program decides only what a rule can decide. Whether the text answers the right question, and whether a "because" is true, stays with the model and with you.

## Use it from a script

Requests are one JSON object on stdin, never text in arguments:

```json
{"version":2,"mode":"edit","channel":"technical","format":"plain","source":"Upload 5 MB.","candidate":"Upload 5 Mb."}
```

```json
{"version":2,"status":"review","channel":"technical","words":3,"findings":[{"code":"unit_case","level":"review","side":"candidate","start":9,"end":11,"text":"Mb","hint":"The unit's case changed. Check bytes against bits, or milli against mega, in the source."}],"total":1,"truncated":false}
```

| Command | What it does |
| --- | --- |
| `unslop check` | Compares `candidate` with `source` and returns located findings |
| `unslop clean`, `clean --apply` | Previews invisible characters, then applies the edits you selected |
| `unslop brief` | Returns the writing guide for a channel, and warnings about the source |
| `unslop eval` | Scores JSONL fixtures by code, level, side and byte range |
| `unslop setup claude\|codex` | Installs the skill |
| `unslop version` | Release, build, protocols and capabilities |

Each finding repeats the passage in `text` and, where there is one, the notes it was compared with in `source_text`. Offsets are half-open UTF-8 byte ranges. A response holds up to 24 findings; `--offset` gives the rest.

Give the reader's own message in `ask`, and what they said counts as known: their dates, names and numbers are not reported as invented. The two notes about the reader need it too. The other optional fields are `keep`, `terms`, `exclude` and `max_words`, and for cleanup `edits` and `footer`. `unslop COMMAND --help` documents each command with an example you can run.

Decoding is strict, and error messages name fields and offsets but never repeat your text.

## How well it works

**The skill.** 22 made-up tasks gave a model its own working notes, full of inside names and side findings, and a question from someone who had seen none of it. All texts were scored by the same rules. The inside names, side facts and essentials of each task were listed by hand.

| Average per reply | Haiku 5.5, no skill | Release 0.8 | **1.0** | Sonnet 5.5, no skill | Release 0.8 | **1.0** |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| Replies | 44 | 58 | 58 | 8 | 8 | 8 |
| Reviews by `unslop check` 1.0 | 5.6 | 0.2 | **0.2** | 2.3 | 0.5 | **0.1** |
| Words | 210 | 113 | **113** | 184 | 97 | **100** |
| Bullets and headings | 5.1 | 1.3 | **0.1** | 6.2 | 0 | **0** |
| Inside names left in | 2.2 | 2.0 | **1.2** | 2.0 | 1.0 | **0.3** |
| Side facts left in | 2.5 | 2.6 | **1.8** | 2.6 | 1.1 | **0.6** |
| First sentence answers the question | 81% | 85% | **98%** | 7 of 8 | 7 of 8 | **8 of 8** |
| Essentials present | 94% | 100% | **100%** | 100% | 100% | **100%** |
| Seconds | 6 | 26 | **15** | 6 | 18 | **13** |

Sonnet saw 8 of the 22 tasks, once each. The skill was tuned on these tasks, so read the table as progress between releases and not as a forecast for your own texts. The tasks are not in the repository.

**Everyday requests** (`go run ./internal/devtool/hosteval -model claude-haiku-5-5`). Eight short jobs, such as rescheduling an interview or a post without a sales pitch. In the last run, all 8 answers were clean with the skill on both Haiku and Sonnet, and 4 of 8 without it. The run before gave 7 and 8 with the skill, and 4 and 3 without. Its one flag with the skill was a false alarm, now fixed: "I didn't build it" where the notes say "Team built it".

**The checker.** One defect at a time was put into replies like those above, 2,425 in all, and the checker had to name it:

| Defect | 0.8 | **1.0** |
| --- | ---: | ---: |
| A number or a unit changed | 99% | **98%** |
| Someone else's action claimed as "I" | 27% | **100%** |
| A weekday changed | 76% | **91%** |
| Two weekdays swapped | 16% | **80%** |
| A name replaced | 64% | **82%** |
| Two amounts swapped | 45% | **62%** |
| "about" dropped | 80% | **79%** |
| "not" added or dropped | 61% | **63%** |
| "may" turned into "will" | 48% | **51%** |
| A condition dropped | 36% | **36%** |
| All 2,425 | 75% | **78%** |

Three rarer kinds got slightly worse: "some" turned into "all" (56% to 52%), "if" into "unless" (54% to 50%) and staging into production (94% to 89%).

False alarms fell far more. On the 58 Haiku replies written with release 0.8, that release asked for 1.1 reviews per reply, and 1.0 asks for 0.2.

**Reference prose** (`go test ./acceptance -run 'Reference|Expert|Injected' -v`). Unchanged texts by Lincoln, Shakespeare and Strunk get no finding. Of Strunk's own 18 before-and-after edits, 17 are clear and one asks for review. Of 67 injected defects, 66 are caught. The one missed is a "not" added to "shall" in a sonnet.

**Other skills' own examples** (`go test ./internal/check -run Published -v`). Five popular writing skills publish before-and-after pairs. In 9 of 14 of them the "after" says something the "before" did not, such as a figure nobody gave. unslop flags 8 of those 9 and passes all 5 faithful ones. Telling a model to keep the facts is not enough.

**Speed.** A check takes about 6 ms, launch included, on an Apple M1 Pro.

## Limits

- About one injected defect in five passes unseen. A dropped condition and a "not" in a rewritten sentence are the weakest spots. **clear** means that no rule found a problem, so read an important text yourself.
- The program cannot judge a cause ("after" becoming "because"), a missing essential, or whether the logic holds.
- A sentence counts as added when most of its content words, and at least five, are not in the notes. A short invented detail inside a faithful sentence passes, and a free paraphrase asks for review.
- The cues are English. In other languages only the locks, links, code, units and invisible characters are checked.
- A skill cannot force a model to use a tool. In a script or in CI, run `unslop check` on the final text yourself.
- Raw HTML inside Markdown is reported as `unsupported_format`, because its links cannot be protected.
- No check can prove that a text is free of statistical watermarks, so unslop never claims it.

## Where the method comes from

The popular writing skills hand a model a list of AI habits to avoid. unslop starts from the reader instead: answer first, choose what helps them decide, link each sentence to the one before, and say things in words they know. That comes from Minto's *Pyramid Principle*, Williams's *Style*, Gopen and Swan's "The Science of Scientific Writing", Pinker's *The Sense of Style*, Strunk and the plain-language standards. `unslop brief` returns it with sources and worked examples.

It has no blanket rules such as "no adverbs" or "never use the passive", and no list of forbidden words. Difficult words are not the problem; a text that does not follow is. It also never scores how "human" a text sounds, because such patterns misfire on people who write in a second language.

You can use it next to any other writing skill: let that one rewrite, then run `unslop check` on the result.

## Development

```sh
go run ./internal/devtool/check      # gofmt, vet, race tests, fixtures: what CI runs
goharness verify --agent             # the full admission gate for this repository
go run ./internal/devtool/hosteval   # real host runs, with and without the skill (spends tokens)
```

`CLAUDE.md` holds what the code cannot show, `REVIEW.md` says what a review must look for, and `.claude/skills/verify` explains how to try a change for real. `.claude/settings.json` denies irreversible commands and edits to the files that decide what passes. CI also fuzzes the decoder, the checker and the cleanup. All code is Go.

MIT licensed.
