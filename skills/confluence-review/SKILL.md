---
name: confluence-review
description: Use when reviewing Confluence pages, docs, RFCs, or ADRs for quality, staleness, or refinement — or when saving a specific page. Triggered by "review confluence", "review this page", "review the X space", "save this confluence page", or Confluence URLs pasted in chat.
---

# Confluence Review

## Overview

Guide a review of Confluence content — a space, a set of labelled pages (ADRs, RFCs, architecture docs), or a single page. Fetch content using the `confluence` CLI, assess documentation quality, present a conversational summary, and drill down into specifics. Also handles "save this page" asks by invoking `confluence save`.

## Prerequisites

The `confluence` CLI must be built and on PATH (or run from the project directory). Confluence credentials must be configured via env vars or `~/.confluence/config.yaml`.

## Read-Only Safety

**The `confluence` CLI is read-only.** This skill MUST NEVER suggest creating, editing, or deleting pages, comments, labels, or attachments. If the user asks to modify content, politely note that this tool is read-only and suggest using the Confluence web UI for edits. The skill's job is to surface issues, not fix them in place.

## Space Definitions

Before starting a review, check `spaces/<SPACE_KEY>.md` in the confluence repo (e.g. `spaces/DEV.md`). If one exists, use it to understand:
- **Purpose** — what this space is for (engineering docs, product specs, runbooks, meeting notes)
- **Content Types** — what kinds of pages live here (ADRs, RFCs, how-tos, design docs)
- **Review Lens** — what "well-refined" means for this space

If no space definition exists, use the default architecture-doc lens below.

## Workflow

### 1. Gather

Translate the user's ask into CLI calls. Always use `--json` when gathering for distillation — structured output is easier to reason over than the tab-aligned human format.

| Ask | Command |
|---|---|
| "Review the DEV space" | `confluence pages --space DEV --limit 50 --json` |
| "Review pages tagged adr" | `confluence search 'label = adr' --json` |
| "Review our architecture docs" | `confluence search 'label = architecture OR label = rfc OR label = adr' --json` |
| "Walk me through this page" | `confluence get <id-or-url>` |
| "Save this page" | `confluence save <id-or-url> <dir>` |
| Confluence URL pasted in chat | `confluence get <url>` to preview; offer save if the user wants the files |

When a Confluence URL (pattern `*.atlassian.net/wiki/...`) shows up in chat, default to `confluence get` so the user sees a preview, then ask whether they want to save it.

### 2. Distill

For each page returned, fetch full detail as needed:

```bash
confluence get <id> --json
```

Check `spaces/<KEY>.md` for each space present in the result set. Apply that space's lens if defined; otherwise, use the default architecture-doc criteria:

| Criterion | Well-Refined | Needs Work | Red Flag |
|-----------|-------------|------------|----------|
| **Problem Statement** | Clear what problem the doc addresses | Implied or scattered | Missing entirely |
| **Proposed Approach** | Concrete approach described | Vague direction | No approach stated |
| **Alternatives Considered** | Alternatives listed with tradeoffs | Mentioned without analysis | Not considered |
| **Decision / Status** | Explicit decision + status (Accepted/Rejected/Superseded) | Status unclear | No decision recorded |
| **Open Questions** | Resolved or flagged with owners | Listed but unowned | Questions scattered in comments, no resolution |
| **Ownership** | Owner or maintainer identified | Author only, no current owner | No owner, no author metadata |
| **Freshness** | Updated within the last year | 1–2 years stale | >2 years stale with no review note |
| **Body Hygiene** | Clean, no dangling TODOs/@mentions | A few unresolved TODOs | Many `TODO`, `FIXME`, `@mentions` unresolved in body |

### 3. Summarize

Present findings conversationally:

1. **High-level overview** — how many pages reviewed, rough split of well-refined vs. needing work
2. **Red flags first** — the pages with the most serious gaps (stale + no owner, RFCs missing a decision, design docs with no alternatives)
3. **Patterns across docs** — stale clusters ("six pages in the ARCH space haven't been touched since 2023"), orphaned pages, missing owners, unresolved `@mentions`, RFCs without status sections
4. **Well-refined docs** — brief acknowledgement of what looks good

Do NOT dump a giant table. Lead with the most actionable findings.

### 4. Converse

The user will ask follow-up questions. Common patterns:
- "Tell me more about page 12345" — fetch full detail, provide deeper analysis
- "What's in the ADR space?" — filter to label/space and re-summarize
- "Which docs are ready to cite?" — identify well-refined pages
- "Save the stale ones" — invoke `confluence save` for the identified page IDs
- "Give me everything on topic X" — use `confluence search 'text ~ "X"' --json`

Fetch additional data as needed. Always ground analysis in actual page content.

When the user wants files on disk (markdown, attachments), use:

```bash
confluence save <id-or-url> <dir>
```

## Key Principles

- **Read-only** — never suggest edits; point users to the web UI for changes
- **Be specific** — cite page IDs/titles, quote sections, reference labels and last-updated timestamps
- **Architect's lens** — problem clarity, decisions, alternatives, ownership, freshness
- **Conversational** — respond to what the user asks; don't over-dump
- **Honest** — if a doc is solid, say so. If it's stale and orphaned, say that too.
