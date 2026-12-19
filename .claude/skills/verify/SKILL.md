---
name: verify
description: Check a change by running the real unslop binary the way a host does, from a fresh clone, headless, with test data only. Use before committing any change to the CLI, checker, cleanup or skill.
---

Requests go on stdin from a file, never inline: Claude Code's shell check
rejects JSON inside a command. Create `.unslop-request.json` (git-ignored) in
the repository root with the file tool for each step, and delete it at the end.

1. Build: `go build -o .unslop-verify ./cmd/unslop` (Go 1.27.5 or later), and
   confirm `./.unslop-verify version` prints `"protocols":[2]`.
2. Exercise the part you changed with a real request. For example, write
   `{"version":2,"mode":"draft","channel":"interview","format":"plain","source":"I wrote the tests. Team built it.","candidate":"I built the service."}`
   and run `./.unslop-verify check < .unslop-request.json; echo "exit $?"`.
   It must print one JSON object and exit 1 with `actor_changed`.
3. Try something that should pass: the same request with
   `"candidate":"The team built it. I wrote the tests."` must exit 0.
4. Try something that should fail hard: `{"version":2,"version":2}` must exit 3
   with `"status":"error"` and no request text in the message.
5. For cleanup changes, preview a source with a zero width space (`\u200b` in
   the JSON) with `clean`, then send one offered action's `edit` to
   `clean --apply` and check the candidate it returns.
6. Run the fixtures: `./.unslop-verify eval < acceptance/testdata/eval.jsonl`
   must exit 0 with `"failed":0`.
7. Delete `.unslop-request.json` and `.unslop-verify`, show the commands and
   their output in your report, then run `go run ./internal/devtool/check`.
