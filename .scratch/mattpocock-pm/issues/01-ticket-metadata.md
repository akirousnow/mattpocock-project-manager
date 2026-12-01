# 01: Ticket 状态与依赖按上游文件计算

**What to build:** A Ticket written by `/to-tickets` or `/wayfinder` shows the correct Derived state, blockers, and acceptance progress in the list, the filters, and the detail pane. A blocking reference that carries a title resolves only to its leading number. Markdown bold written with underscores parses like asterisks. A custom triage label never overwrites the Wayfinder `claimed` or `resolved` lifecycle. Checkboxes under `## Comments` do not count as acceptance criteria.

**Blocked by:** None (can start immediately).

**Status:** resolved

- [x] `Blocked by: 01: Add OAuth 2.0` produces one blocker edge to 01. When 01 is resolved, the dependent Ticket appears in Frontier and no dangling 02 is reported.
- [x] A Ticket with `__Status:__ resolved` is Resolved in the list, the filter counts, and the detail pane.
- [x] When a custom triage label maps to `resolved`, a Wayfinder Ticket with `Status: resolved` still unblocks its dependents, and a Ticket with `Status: claimed` remains In Progress.
- [x] A completed acceptance checklist stays 1/1 after a `## Comments` section adds an unchecked box.
- [x] The full suite stays green.

## Comments

Resolved on `feat/reader-fidelity` by merge `f7f15a5` (work commit `cf3548a`), plus the code-review fix `a549a21`. Verification: `go test ./...`, `CGO_ENABLED=0 go build ./...`, and `go vet ./...` pass; the original review checks and the targeted regression tests pass.
