# 03: Git Status 显示真实文件名

**What to build:** The Status list and the file preview use the literal path for every filename, including non-ASCII names, names that contain ` -> `, and renames.

**Blocked by:** None (can start immediately).

**Status:** ready-for-agent

- [ ] A Chinese-named file appears with its real name and opens its actual content preview.
- [ ] A file whose name contains ` -> ` is not truncated and opens its actual content preview.
- [ ] A rename shows the new path and opens the correct diff.
- [ ] The full suite stays green.
