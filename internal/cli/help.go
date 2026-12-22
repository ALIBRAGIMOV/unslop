package cli

const usage = `unslop checks text a model wrote against the source it was written from.

Usage:
  unslop check [--offset N]                 compare a candidate with its source
  unslop clean [--offset N]                 preview invisible marks cleanup can remove
  unslop clean --apply                      apply selected cleanup edits
  unslop brief                              get the channel guide before writing
  unslop eval                               score JSONL fixtures
  unslop setup claude|codex [--project DIR] install the skill for a host
  unslop version                            build, protocols and capabilities

check, clean, brief and eval read JSON on stdin and write one JSON object on
stdout. Run "unslop COMMAND --help" for the fields and exit codes.
`

const checkHelp = `Usage: unslop check [--offset N] < request.json

Compares "candidate" with the immutable "source" and returns located findings.
It compares who did what, amounts and units, dates and times, negation,
conditions, qualifiers, the strength of a claim, quotations, recipients,
links, code and the locks below, and whether a date or an amount now belongs
to something else. It reviews what the candidate adds: a name the source never
gives, and a sentence whose content is mostly not in the source.

Notes never change the status. They mark an amount the text worked out itself
(quantity_derived) and what is hard to follow: a stock phrase, a chain of
labels such as "plan -> draft -> check", a third caveat. With "ask", they also
mark a yes-or-no question that the first sentence leaves open (answer_late)
and names the reader never used (name_unknown).

Example request:
{"version":2,"mode":"edit","channel":"technical","format":"plain","source":"Upload 5 MB.","candidate":"Upload 5 MB."}

Fields:
  version    2 (required)
  mode       draft, edit, summary or clean (required)
  channel    message, interview, linkedin or technical (required)
  format     plain or markdown (required)
  source     the notes or original text, at most 64 KiB (required)
  candidate  the text you intend to deliver, at most 64 KiB (required)
  ask        the reader's message that the text answers, at most 64 KiB; what
             they said themselves then counts as known
  keep       substrings that must survive, case-sensitive
  terms      whole terms that must survive exactly; "Go" never matches "Google"
  exclude    substrings that must not appear, case-insensitive
  max_words  word limit for the delivered text, 1 to 65536
  edits      mode clean only: the edits clean --apply accepted

Each finding has code, level (note, review or block), side (source or
candidate), start and end (half-open UTF-8 byte offsets into that side), text
(the passage there, shortened when long) and a hint. source_text, when present,
is the source passage that the candidate was compared with. A response holds at most 24 findings; when "truncated" is true, run
again with --offset 24, --offset 48 and so on.

Exit codes:
  0  clear   nothing to review; still read the text against the source
  1  review  compare each finding with the evidence; a harmless equivalent may stand
  2  block   do not deliver this text
  3  error   no usable check; stdout holds {"status":"error","error":"..."}
`

const cleanHelp = `Usage: unslop clean [--offset N] < request.json

Previews invisible characters in "source": which can be removed, with
ready-to-send edits, and which are protected, with the reason. The source is
never changed. Then send the chosen edits to "unslop clean --apply".

Example request:
{"version":2,"mode":"clean","channel":"message","format":"plain","source":"See you to\u200bmorrow."}

Fields: version, mode (must be clean), channel, format and source are
required. Optional: footer (an exact final line to remove, such as an export
footer), keep, terms, exclude and max_words.

Removable: a leading U+FEFF, U+00AD inside a word, U+200B in prose (delete,
or replace with one space), and the named footer line. Protected: emoji
joiners, joiners between letters of other scripts, Thai word breaks, URLs,
code, quotes, identifiers and locked text. No check can prove text is free
of statistical watermarks.

Exit codes:
  0  the preview completed ("removable" counts the marks that can go)
  3  error   invalid request; stdout holds {"status":"error","error":"..."}
`

const applyHelp = `Usage: unslop clean --apply < request.json

Applies the selected edits from a preview to the original source and returns
the exact cleaned "candidate". Each edit must match a removable mark exactly.

Example request:
{"version":2,"mode":"clean","channel":"message","format":"plain","source":"See you to\u200bmorrow.","edits":[{"start":10,"end":13,"before":"\u200b","after":""}]}

Edits are byte ranges in the original source, in order, without overlap.
"before" must equal the source bytes, and "after" is "" or, for U+200B, " ".
At most 64 edits. Locks and the word limit are enforced on the result.

Exit codes:
  0  clear   the edits were applied; "candidate" holds the result
  2  block   an edit was rejected or a lock broke; nothing was applied
  3  error   invalid request; stdout holds {"status":"error","error":"..."}
`

const briefHelp = `Usage: unslop brief < request.json

Returns the guide for the channel, warnings about the source, and a minimal
check request in the same mode, channel and format. Call it before writing
when a guide would help; a routine message does not need it.

Example request:
{"version":2,"mode":"draft","channel":"message","format":"plain","source":"Boiler service is booked for Tuesday at 9am. Ask for Thursday after 2pm."}

Fields: the check fields without "candidate".

Exit codes:
  0  the guide was returned
  3  error   invalid request; stdout holds {"status":"error","error":"..."}
`

const evalHelp = `Usage: unslop eval < fixtures.jsonl

Scores the checker. Each line is one case:
{"id":"unit-01","request":{"version":2,"mode":"edit","channel":"technical","format":"plain","source":"Upload 5 MB."},"good":"Upload 5 MB.","bad":"Upload 5 Mb.","want":[{"code":"unit_case","level":"review","side":"candidate","start":9,"end":11}]}

"good" must produce no findings except those listed in "good_want". "bad"
must produce every finding in "want", with the same code, level, side and
byte range: a finding with the wrong reason or place is a miss. A row with
"semantic":true has no automated expectation; it is counted, not scored.
At most 10,000 cases and 16 MiB.

Exit codes:
  0  every scored case passed
  1  a case failed, or no case was scored
  3  error   invalid or duplicate fixtures; nothing was scored
`

const setupHelp = `Usage: unslop setup claude|codex [--project DIR]

Installs the unslop skill that is built into this binary:
  claude  ~/.claude/skills/unslop/SKILL.md   (Claude Code)
  codex   ~/.agents/skills/unslop/SKILL.md   (Codex)
With --project DIR, installs under DIR instead of your home directory.

Setup first checks that "unslop" is on your PATH and speaks protocol 2,
because the skill runs it. It never overwrites an existing skill named
unslop: an identical copy is left as it is, and a different one is reported
and left in place.

Exit codes:
  0  installed, or already installed
  3  not installed; the reason is on stderr
`
