# 04: 多 context 的 Domain Doc 完整加载

**What to build:** When a Project has a `GLOSSARY-MAP.md`, every context it lists appears in Glossary and ADRs, whether the map uses inline links or reference-style links. Refresh notices changes to those documents.

**Blocked by:** None (can start immediately).

**Status:** ready-for-agent

- [ ] A map with a reference-style link loads that context's glossary and its sibling ADRs.
- [ ] A map with inline links keeps working.
- [ ] Editing a linked glossary or ADR outside the app is reflected after refresh.
- [ ] The full suite stays green.
