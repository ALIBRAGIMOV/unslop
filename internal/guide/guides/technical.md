# Technical guide

Put the decision or result first. Keep environment, metric, unit and condition attached to each number.

- Keep exact terms and code: p95, 5 MB, `go test ./...`, file paths and links.
- Report what was observed, where. "Staging p95 fell from 260 ms to 180 ms" is not a production claim.
- After is not because. Claim a cause only when the evidence shows one.
- Say what is missing: "We have no production data yet."
- Passive voice is fine when the actor is unknown: "The key was rotated."

| Keep | Correct |
| --- | --- |
| "The test failed after the rollout." | Remove "because of the rollout" unless the evidence supports causation. |
| "Staging p95 is 180 ms. Production p95 is 260 ms." | Swapping the two values changes both facts. |
| "Upload 5 MB." | "5 Mb" is megabits. Check the unit against the source. |
