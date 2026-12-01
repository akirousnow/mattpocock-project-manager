# 02: Git 预览不越过只读边界

**What to build:** Viewing a commit or file diff in a partial clone never downloads missing objects or writes inside the managed Project's Git directory. When the content is unavailable locally, the Git detail pane says so and does not show a misleading empty diff.

**Blocked by:** None (can start immediately).

**Status:** ready-for-agent

- [ ] In a partial clone with a missing blob, opening the file diff leaves the Git object store unchanged.
- [ ] The same action shows a clear unavailable message instead of an empty diff.
- [ ] A repository with all objects present still renders the diff as before.
- [ ] The full suite stays green.
