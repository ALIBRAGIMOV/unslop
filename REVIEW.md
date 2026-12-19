# Review instructions

Failure in this repo means a user delivers text that says something the
source does not, while unslop reported it clear: a changed amount, date,
owner, recipient, condition, link or code; a lock that did not hold; or a
cleanup that changed bytes nobody selected. Leaking user text into an error,
a log or anything outside stdout is the same severity. That is always
Important.

- A claim about behaviour needs a file and a line as evidence.
- A new rule needs a positive example and a counterexample in tests, and the
  reference-prose suite in acceptance/quality_test.go must stay green.
- If a bug is part of a pattern, say so, so every case gets fixed.
- When internal/protocol changes, check that the skill, --help and the
  acceptance tests still agree, and that no message echoes request text.
- When internal/clean changes, check that only the documented operations can
  ever change a byte.
- Skip go.sum, testdata/fuzz corpora, and anything CI already checks.
- Style and naming are a Nit. Report five of those at most.
