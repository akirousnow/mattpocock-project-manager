# Read-Only Local Markdown Boundary for v1

> Superseded by [ADR-0003](0003-append-only-ticket-comments.md) for v2 append-only comments. The v1 boundary below remains the historical record.

In v1, the application is a strictly read-only inspector for local-markdown Matt Pocock skills projects (`.scratch/`, `docs/agents/`, `GLOSSARY.md`, `docs/adr/`). It never writes to, modifies, or creates files inside managed target repositories, and it never shells out to remote issue tracker CLIs (`gh` / `glab`).

## Considered Options

- **Interactive Markdown write-back (status toggling, checkbox editing, comments)**: Rejected for v1 because safely mutating arbitrary user Markdown requires lossless round-trip editing, conflict detection, and undo, and carries risk when inspecting live production repos.
- **GitHub/GitLab CLI integration (`gh` / `glab`)**: Rejected for v1 because it introduces network latency, authentication state, and external binary dependencies; projects configured for remote trackers are simply detected and labeled as non-local.

## Consequences

- Managed repositories (including live demo repos such as `/home/yee/work/self/mygo-app`) are guaranteed untouched by construction.
- The app only persists its own user configuration (registered project list, UI preferences) outside target repositories.
