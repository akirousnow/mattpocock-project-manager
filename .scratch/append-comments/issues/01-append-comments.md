# 01: Append comments to local Markdown Tickets

Status: resolved
Type: task

## What to build

A Ticket detail pane can append a Comment to the Ticket's ## Comments section. The append is the only write the app performs. It never changes the Ticket's Status, acceptance checklist, or dependencies, and never writes to .git.

## Acceptance criteria

- [x] A Ticket detail pane offers an Add comment action and a multiline composer.
- [x] Submitting a non-empty comment appends it under ## Comments, creating the heading at EOF when missing.
- [x] The append preserves every existing byte, the file's line endings, and its mode; it does not touch the Status line or checklist.
- [x] A resolved or wontfix Ticket accepts a comment without changing its Derived state, status, or Frontier membership.
- [x] If the file changed on disk since it was read, the append is refused with a visible conflict message and no bytes are written.
- [x] The comment appears in the detail pane immediately after a successful append.
- [x] The last append can be undone once, and undo refuses if the file changed after the append.
- [x] Remote-tracker Projects remain read-only; no gh/glab calls.
- [x] go test ./..., CGO_ENABLED=0 go build ./..., and go vet ./... pass.

## Seams

- model.AppendTicketComment(projectRoot, ticketPath, body, expectedContent): append + conflict detection + atomic write; tests at the file boundary.
- model.UndoCommentAppend(projectRoot, append): restore the exact bytes of the last append, refusing if the file changed; tests at the file boundary.
- App comment composer: submit, refresh, conflict message, undo; tests at the headless render/automation boundary.

## Comments

Implemented in b850467 on feat/append-comments. go test -count=1 ./..., CGO_ENABLED=0 go build ./..., go vet ./..., and the original review checks pass. Native smoke: appended to an open Ticket, a resolved Ticket showed the no-status-change note, a conflict refused without writing, and undo restored the exact bytes.
