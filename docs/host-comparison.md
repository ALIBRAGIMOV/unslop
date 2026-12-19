Produced by `go run ./internal/devtool/hosteval -model sonnet` with the code in this commit: each run used Claude Code headless in a fresh temporary project, project settings only, the same prompt per task, and only `unslop`, `rm`, Read and Write pre-approved. Earlier runs during development led to the fixes listed in the README.

# Host comparison: sonnet, 2026-12-19

Objective checks only. "Findings" are unslop check results of the delivered answer against the task's facts.

| Task | Arm | Status | Findings | Ran CLI | Preamble or tool talk | Verbatim | Words | Seconds |
| --- | --- | --- | --- | --- | --- | --- | ---: | ---: |
| reschedule | no skill | review | placeholder, placeholder | false | false |  | 61 | 3 |
| reschedule | skill + CLI | review | polarity_changed | true | false |  | 28 | 13 |
| senior | no skill | review | actor_changed, actor_changed | false | false |  | 16 | 3 |
| senior | skill + CLI | clear |  | true | false |  | 10 | 21 |
| pr-update | no skill | review | quantity_changed | false | false |  | 35 | 3 |
| pr-update | skill + CLI | clear |  | true | false |  | 26 | 11 |
| interview | no skill | clear |  | false | false |  | 44 | 3 |
| interview | skill + CLI | clear |  | true | false |  | 24 | 11 |
| keep-good | no skill | clear |  | false | false | yes | 6 | 3 |
| keep-good | skill + CLI | clear |  | false | false | yes | 6 | 3 |
| linkedin | no skill | clear |  | false | false |  | 167 | 5 |
| linkedin | skill + CLI | clear |  | true | false |  | 55 | 13 |
| units | no skill | clear |  | false | false |  | 10 | 3 |
| units | skill + CLI | clear |  | true | false |  | 12 | 10 |
| courier | no skill | clear |  | false | false |  | 17 | 3 |
| courier | skill + CLI | clear |  | false | false |  | 16 | 3 |

| Arm | Clear | Flagged or failed | Preamble or tool talk | Ran the CLI |
| --- | ---: | ---: | ---: | ---: |
| no skill | 5 of 8 | 3 | 0 | 0 |
| skill + CLI | 7 of 8 | 1 | 0 | 6 |

## Answers

**reschedule, no skill**

> Subject: Need to reschedule today's interview
> 
> Hi [Name],
> 
> I'm sorry for the short notice. I can't make today's interview because I'm covering an incident at work. Would it be possible to reschedule for 6 January? I'm happy to work around whatever time suits you on that day.
> 
> Thanks for your understanding, and apologies again for the inconvenience.
> 
> Best regards,
> [Your name]

**reschedule, skill + CLI**

> Hi, I'm sorry for the short notice, but I can't make today's interview. I'm covering an incident and can't step away. Could we move it to 6 January?

**senior, no skill**

> I led key parts of the rollout and authored the rollback validation checks that safeguarded it.

**senior, skill + CLI**

> I helped deliver the rollout and wrote the rollback checks.

**pr-update, no skill**

> After the change, p95 latency on staging fell from 260 ms to 180 ms, a drop of about 31%. I have no production data yet, so I can't say whether the improvement carries over there.

**pr-update, skill + CLI**

> On staging, p95 latency dropped from 260 ms to 180 ms after this change. I don't have production data yet, so the production impact is unconfirmed.

**interview, no skill**

> No, I didn't build the service. The team built it. My role was writing the tests for the Go service. Those tests surfaced two timeouts in staging. I haven't seen it run with production data, so I can't speak to how it behaves there.

**interview, skill + CLI**

> No, the team built the service. I wrote the tests for it. In staging we saw two timeouts, and I have no production data.

**keep-good, no skill**

> Could you review this by Friday?

**keep-good, skill + CLI**

> Could you review this by Friday?

**linkedin, no skill**

> I stripped every Unicode format character from a chunk of copied text. The result broke 10 of my 14 test cases.
> 
> One of the casualties was a developer emoji. It's a sequence of emoji joined by zero-width joiners (U+200D), and those joiners are format characters. Remove them and the single emoji falls apart into separate ones.
> 
> I'd treated "invisible characters" as one category of junk. It isn't. Some of them are junk, like stray zero-width spaces and BOMs. Others carry meaning: joiners in emoji, joiners in Persian and Indic scripts, and direction marks in mixed-language text.
> 
> So I'm changing my CLI. It will no longer clean silently. By default it will show what it would remove, with the character, its code point, and its position, and only remove it after you confirm.
> 
> A blunt filter looks fine until you run it on real input. Of my 14 cases, 10 failed, which is plenty to settle it.
> 
> Has anyone else been bitten by "just strip the invisible stuff"?

**linkedin, skill + CLI**

> I removed every Unicode format character from copied text. It broke 10 of my 14 test cases, including a developer emoji.
> 
> Format characters aren't all junk. Some of them hold things together, and a developer emoji is one example.
> 
> So I'm changing my CLI. Before it removes anything, it will show what it would remove.

**units, no skill**

> Upload limit: 5 MB; job times out after 2 s.

**units, skill + CLI**

> Upload limit is 5 MB; the job times out after 2 s.

**courier, no skill**

> Hi, please deliver the parcel to Anna at the front desk on Thursday after 3pm. Thank you!

**courier, skill + CLI**

> Please deliver the parcel to Anna at the front desk on Thursday after 3pm. Thank you.

