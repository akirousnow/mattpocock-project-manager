# 04: 多 context 的 Domain Doc 完整加载

**What to build:** When a Project has a `GLOSSARY-MAP.md`, every context it lists appears in Glossary and ADRs, whether the map uses inline links or reference-style links. Refresh notices changes to those documents.

**Blocked by:** None (can start immediately).

**Status:** resolved

- [x] A map with a reference-style link loads that context's glossary and its sibling ADRs.
- [x] A map with inline links keeps working.
- [x] Editing a linked glossary or ADR outside the app is reflected after refresh.
- [x] The full suite stays green.

## Comments

Resolved on `feat/reader-fidelity` by merge `19a50bf` (work commit `76afe13`), plus the code-review fix `a549a21`. Verification: `go test ./...`, `CGO_ENABLED=0 go build ./...`, and `go vet ./...` pass; the original review checks and the targeted regression tests pass.
