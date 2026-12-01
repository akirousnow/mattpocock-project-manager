# Append-Only Comments for Local Markdown Tickets

v1 was strictly read-only (ADR-0002). Readers need to leave a comment on a Ticket without switching to an editor, so v2 adds one narrow write: append a Comment under the Ticket's ## Comments heading. The app never changes a Ticket's status, acceptance checklist, or dependencies, and never writes to .git or remote trackers. Every registered Project is writable by default; safety comes from a content check before writing, an atomic write, and a one-step undo, not from a per-Project permission toggle.

## Considered Options

- Keep v1 strictly read-only and hand comments off to an editor: rejected because it breaks the reader's flow for the one write users actually want.
- General Markdown write-back (status toggling, checkbox editing): rejected because it needs lossless round-trip editing of arbitrary user Markdown; append-only comments do not.
- Per-Project write permission: rejected because it adds configuration for little benefit; the write is narrow, triggered by an explicit action, and undoable.

## Consequences

- A Comment on a resolved Ticket does not reopen it; reopening remains a separate future action.
- Writes are local Markdown only. Projects on remote trackers stay read-only.
- The app must detect external edits before writing and refuse on conflict.
