# Matt Pocock Project Manager v1 Spec

**Status:** ready-for-agent

## Overview

A minimalist, strictly read-only Native GPU desktop inspector built with `github.com/egoist/mygo` and `github.com/lobehub/lobe-mygo` (`CGO_ENABLED=0`, zero WebView) for local repositories using Matt Pocock's engineering skills.

See [GLOSSARY.md](../../GLOSSARY.md), [ADR-0001](../../docs/adr/0001-pure-native-gpu-with-lobe-mygo.md), and [ADR-0002](../../docs/adr/0002-read-only-local-markdown-boundary.md).

## Scope

1. **Project registry & discovery**
   - Persistent list of registered **Project** directories stored in `os.UserConfigDir()/mattpocock-pm/config.json`.
   - Native folder picker to add a **Project** or scan a parent directory for Matt Pocock projects (detected via `docs/agents/issue-tracker.md`, `.scratch/`, or `skills-lock.json` referencing `mattpocock/skills`).
   - CLI argument `mattpocock-pm <path>` opens and selects that **Project** directly without mutating target files.
   - Removing a **Project** only removes it from `config.json`, never from disk.

2. **Read-only Local Markdown inspection**
   - Detects tracker kind (`local-markdown`, `github`, `gitlab`, `unconfigured`) from `docs/agents/issue-tracker.md`.
   - Discovers **Effort** directories under `.scratch/<slug>/` containing `issues/`, `map.md`, or `spec.md`.
   - Tolerantly parses both Wayfinder decision **Ticket**s and `/to-tickets` implementation **Ticket**s: plain and bold `Status:`, `Type:`, `Blocked by:` (bare numbers, Markdown links, `,` / `、`), custom triage label mappings from `docs/agents/triage-labels.md`, and `- [x]` / `- [ ]` acceptance checklists.
   - Computes dependency graph (`Blocked by`, reverse `Blocks`, dangling references) and derived **Frontier** / `Blocked` / `In Progress` / `Resolved` states.
   - Loads single-context (`GLOSSARY.md`, `docs/adr/*.md`) and multi-context (`GLOSSARY-MAP.md`) **Domain Doc**s, plus **Effort** `map.md` and `spec.md`.

3. **Minimalist Native GPU UI**
   - Native OS title bar; follow system Light/Dark theme with persisted Light/Dark toggle.
   - Three-pane master-detail layout: left **Project**/**Effort** navigation, middle list pane (`Tickets` with 5 filter chips `All`/`Frontier`/`Blocked`/`In Progress`/`Resolved` + search, `ADRs`, or multi-context `Glossary`), right detail pane with `lobe-mygo` `pkg/markdown` rendering and `Raw` source toggle.
   - Clickable `Blocked by` / `Blocks` navigation chips, in-app relative `.md` link navigation with Back button, external URL opening, and one-click `Copy Path`.
   - Read-only `Git` tab: worktree selector (branch, main/locked/prunable flags, dirty count), commit `Logs` (`HEAD` / `All Refs` / branch filter, search, clickable parent commits, file numstat, syntax-highlighted diff), working-tree `Status` file diffs, and `Branches` browser (all via `git --no-optional-locks`).
   - Refresh via button/`Ctrl+R`/`F5`, window focus, and lightweight 2-second `mtime` signature polling (including `.git` refs/worktree HEADs).
