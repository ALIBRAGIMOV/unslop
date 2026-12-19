# unslop

The wire contract is protocol 2: `internal/protocol` is the source of truth,
and `unslop COMMAND --help` documents it for hosts. Cleanup may only make the
changes listed in `internal/clean`.

- Before you finish, run `go run ./internal/devtool/check` and then
  `goharness verify --agent`; work is done only when the report says
  `sufficientForCompletion: true`.
- Protocol 2 is a public contract that hosts parse. Change it only by
  adding optional fields, because existing skills and hosts must keep
  working; `skills/unslop/SKILL.md`, `--help` and `acceptance/` must agree.
- Error messages, stderr and panics must never contain request text,
  because users check private drafts. Name fields and offsets instead.
- Keep the host model the only writer. Do not add a model client, network
  call, background service or stored profile; the binary must stay local.
- `acceptance/` holds the tests and fixtures that decide what passes, and
  `internal/devtool/` the hook and check runner. Do not edit them to make a
  change pass; if one looks wrong, stop and say why.
- All code in this repository is Go.
