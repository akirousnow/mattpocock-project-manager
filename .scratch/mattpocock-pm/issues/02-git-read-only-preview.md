# 02: Git 预览不越过只读边界

**What to build:** Viewing a commit or file diff in a partial clone never downloads missing objects or writes inside the managed Project's Git directory. When the content is unavailable locally, the Git detail pane says so and does not show a misleading empty diff.

**Blocked by:** None (can start immediately).

**Status:** resolved

- [x] In a partial clone with a missing blob, opening the file diff leaves the Git object store unchanged.
- [x] The same action shows a clear unavailable message instead of an empty diff.
- [x] A repository with all objects present still renders the diff as before.
- [x] The full suite stays green.

## Comments

Resolved on `feat/reader-fidelity` by merge `ae356e7` (work commit `2045f28`), plus the code-review fix `a549a21`. Verification: `go test ./...`, `CGO_ENABLED=0 go build ./...`, and `go vet ./...` pass; the original review checks and the targeted regression tests pass.
