# 03: Git Status 显示真实文件名

**What to build:** The Status list and the file preview use the literal path for every filename, including non-ASCII names, names that contain ` -> `, and renames.

**Blocked by:** None (can start immediately).

**Status:** resolved

- [x] A Chinese-named file appears with its real name and opens its actual content preview.
- [x] A file whose name contains ` -> ` is not truncated and opens its actual content preview.
- [x] A rename shows the new path and opens the correct diff.
- [x] The full suite stays green.

## Comments

Resolved on `feat/reader-fidelity` by merge `bda03fc` (work commit `2d0d502`), plus the code-review fix `a549a21`. Verification: `go test ./...`, `CGO_ENABLED=0 go build ./...`, and `go vet ./...` pass; the original review checks and the targeted regression tests pass.
