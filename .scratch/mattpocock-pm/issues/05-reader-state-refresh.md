# 05: 阅读交互与刷新保持一致

**What to build:** The reader keeps their place and sees current content. External edits to an open linked Markdown, an unstaged source file, or a nested branch ref are reflected by polling or focus. A selected side branch keeps its detail after refresh. The Ticket detail matches the filtered or searched list, or says it is showing a retained selection. Back returns to the previous document, including when a relative link opens a known Glossary or ADR.

**Blocked by:** None (can start immediately).

**Status:** ready-for-agent

- [ ] After an external edit to the open linked Markdown, the next poll or focus shows the new content.
- [ ] After an unstaged source edit, Git Status shows the file without pressing refresh.
- [ ] After a nested branch ref update, refresh reflects the new commit.
- [ ] With a side branch selected in Branches, refresh keeps both the highlight and that branch's commit detail.
- [ ] Searching or filtering to one Ticket makes the detail show that Ticket, or shows an explicit retained-selection state.
- [ ] From Spec, opening A then B and pressing Back returns to A.
- [ ] A relative link to a known Glossary or ADR shows Back and returns to its source.
- [ ] The full suite stays green.
