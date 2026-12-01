# Matt Pocock Project Manager

A read-only desktop inspector for local repositories configured with Matt Pocock's engineering skills, focused on **Effort** progress, **Ticket** dependency status, and **Domain Doc** browsing.

## Language

**Project**:
A local code repository registered or discovered in the manager that uses Matt Pocock's engineering skills conventions.
_Avoid_: Workspace, Repo

**Effort**:
A named workstream directory inside a **Project** that groups related **Ticket**s together with its optional map and specification **Domain Doc**s.
_Avoid_: Feature, Initiative, Folder

**Ticket**:
A single decision or implementation work item within an **Effort**, carrying a status, optional type, acceptance checklist, and blocking dependencies on other **Ticket**s.
_Avoid_: Issue, Task, Card

**Frontier**:
The set of open, unclaimed **Ticket**s in an **Effort** whose blocking **Ticket**s are all resolved, representing work that can start immediately.
_Avoid_: Ready queue, Actionable

**Domain Doc**:
An architectural or planning Markdown document belonging to a **Project** or **Effort**—specifically its glossary, ADRs, wayfinder map, or specification.
_Avoid_: Reference doc, Notes
