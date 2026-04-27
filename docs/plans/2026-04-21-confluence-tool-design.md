# Confluence Tool — Design

**Date:** 2026-04-21
**Author:** Walt Norblad
**Status:** Approved — ready for implementation plan

## Purpose

A read-only Go CLI (`confluence`) plus a Claude skill (`confluence-review`) for reviewing and downloading Confluence Cloud content. Primary use case is architectural doc review (RFCs, ADRs, design docs), but the tool itself is general-purpose: any page in Confluence can be listed, searched, read, or archived with its attachments.

Sister tool to `~/projects/jira/`. Same conventions (Go + Cobra, read-only, per-resource context files, review skill). Separate repo — no shared module until a third tool justifies extraction.

## Scope

**In scope:**
- Listing and searching pages across all accessible Confluence spaces
- Plain-text reading of a page's content (for quick review and for the skill to analyze)
- Downloading a page's content as markdown along with its attachments
- Listing spaces
- CQL passthrough as an escape hatch
- Review skill that applies per-space lenses when available, default architecture-doc lens otherwise

**Explicitly out of scope:**
- Any write operations (create/edit/delete pages, comments, labels). If ever needed, requires a brainstorming pass — it's a blast-radius change, not a routine add.
- Comments / discussion threads (first release)
- Whiteboards, databases, and other non-storage-format content types
- Caching, polling, watch modes — one-shot commands, compose with shell
- Recursive resolution of `excerpt-include` / `include-page` macros
- Merging with the `jira` tool into a super-CLI

## Architecture

```
~/projects/confluence/
├── cmd/                      # Cobra subcommands — one file each
│   ├── root.go               # config load, --json persistent flag, PersistentPreRunE
│   ├── man.go                # hand-crafted troff source + `confluence man [dir]`
│   ├── spaces.go
│   ├── pages.go
│   ├── search.go
│   ├── get.go
│   ├── download.go
│   └── pagelistflags.go      # shared --sort/--reverse/--columns for list commands
├── internal/
│   ├── config/               # ~/.confluence/config.yaml + env overrides
│   ├── client/               # REST client, types, page/space/search/attachment methods
│   ├── storage/              # Confluence storage-format → markdown conversion
│   └── output/               # text + JSON formatters, column/sort logic
├── spaces/                   # per-space context files (<SPACEKEY>.md)
├── skills/confluence-review/ # SKILL.md for the review workflow
├── docs/plans/               # design + implementation plans
├── main.go
├── go.mod                    # module: github.com/sheerwally/confluence
├── Makefile                  # build/test/man/completions/install/uninstall
├── README.md
└── .gitignore
```

Go module path: `github.com/sheerwally/confluence`.

## Config & auth

`~/.confluence/config.yaml`:

```yaml
base_url: https://sheerid.atlassian.net/wiki
email: walt.norblad@sheerid.com
api_token: <atlassian api token>
```

Env overrides (higher precedence): `CONFLUENCE_BASE_URL`, `CONFLUENCE_EMAIL`, `CONFLUENCE_API_TOKEN`.

Auth: HTTP Basic `email:api_token`, same as the `jira` tool. Confluence Cloud accepts the same Atlassian API tokens, so the existing token can be reused; issuing a dedicated token is fine too.

Base URL includes `/wiki` — the client appends API paths (`/rest/api/...` for v1, `/api/v2/...` for v2) without a leading slash.

API version policy: **v2 where available, v1 where v2 doesn't cover it.** Abstracted behind `internal/client` so command code doesn't care which version served a call. v1 still needed for attachment downloads.

`PersistentPreRunE` in `root.go` loads config and builds the client — skipped for `man`, `help`, and `completion` subcommands so `make install` works without credentials set.

Validation on load: all three fields required; error messages name both the env var and the yaml field (`CONFLUENCE_BASE_URL / base_url`).

## Commands

### `spaces`

Lists all spaces. Defaults to `type=global` (non-personal). `--all` includes personal spaces.

Columns: `key`, `name`, `type`, `id`. Supports `--json`, `--sort`, `--reverse`, `--columns`.

### `pages`

Lists pages with stacking filters:

| Flag | Meaning |
|---|---|
| `--space <KEY>` (repeatable) | Restrict to one or more spaces |
| `--label <label>` (repeatable) | Pages with ALL given labels |
| `--parent <page-id>` | Pages whose ancestor is this page |
| `--updated-since <date>` | Pages modified after date (`2026-01-01` or `30d`) |
| `--author <email>` | Last-modified-by |
| `--title-contains <str>` | Substring match on title |
| `--limit <n>` | Cap results (default 50, `0` = no cap, auto-paginates) |

Columns: `key`, `id`, `title`, `space`, `updated`, `author`, `url`. Default sort: `updated` desc.

### `search "<CQL>"`

Runs a raw CQL query against `/wiki/rest/api/content/search`. Escape hatch when `pages` flags don't express the need. Same output shape as `pages`; `--json`/`--columns` work identically.

### `get <page-id-or-key-or-url>`

Fetches one page and writes its plain-text body to stdout, preceded by a header (title, space, author, updated, url, labels). Composable: `confluence get 12345 > page.md` or pipe to `less`.

`--raw` emits the storage-format XHTML instead when fidelity matters.

### `download <page-id-or-key-or-url> [dir]`

Writes to a directory (default `./<slugified-title>/`):

```
<slugified-title>/
├── page.md              # best-effort markdown conversion
├── page.xhtml           # raw storage format (preservation copy)
├── metadata.json        # full page metadata
└── attachments/
    ├── diagram.png
    └── spec.pdf
```

Flags: `--no-attachments` skips attachment download; `--force` overwrites an existing directory.

### Page identifier resolver

`get` and `download` both accept:

| Input form | Example | Resolution |
|---|---|---|
| Numeric ID | `123456789` | Used directly |
| Space + title | `DEV:My Page Title` | v2 search by title within space |
| Modern page URL | `.../wiki/spaces/DEV/pages/123456789/My+Page` | Regex-extract `pageId` |
| Short page URL | `.../wiki/spaces/DEV/pages/123456789` | Same regex, title optional |
| Tiny URL | `.../wiki/x/ABCDEF` | HTTP HEAD, follow redirect, extract from final URL |
| Classic URL | `.../wiki/pages/viewpage.action?pageId=123456789` | Parse `pageId` query param |
| Display URL | `.../wiki/display/DEV/Page+Title` | URL-decode title, v2 search by title within space |

Implemented as `internal/client/resolve.go` with a single `ResolvePageID(input string) (string, error)` so the logic is tested once and both commands call it. Unknown formats produce a clear error naming what was expected, not a blind 404.

### Shared list-command flags

Via `addPageListFlags(cmd)`: `--sort`, `--reverse`, `--columns`. `ValidSortFields`, `ValidColumns`, `DefaultColumns` live in `internal/output` so help text and validation can't drift.

## Storage-format → Markdown conversion

Lives in `internal/storage`. Built on [`github.com/JohannesKaufmann/html-to-markdown/v2`](https://github.com/JohannesKaufmann/html-to-markdown), with custom rules layered on for Confluence-specific markup.

### What the library handles

Headings, paragraphs, bold/italic, lists (nested), links, tables (GFM), code blocks, blockquotes, horizontal rules.

### What we implement as custom rules

**Confluence macros (`ac:structured-macro`)** — dispatch by `@name`:

| Macro | Renders as |
|---|---|
| `code` | Fenced block with language from `ac:parameter[@name="language"]` |
| `info` / `note` / `warning` / `tip` | Blockquote with leading label (`> **Note:**`) |
| `status` | Inline `[STATUS]` tag |
| `jira` | `[JIRA: KEY]` with link if resolvable |
| `expand` | Children rendered inline (fold dropped, content kept) |
| `task-list` / `ac:task` | `- [ ]` / `- [x]` |
| Unknown | `[macro: <name>]` placeholder — visible, not silently dropped |

**Resource references (`ri:*`):**

| Element | Renders as |
|---|---|
| `ac:link` → `ri:page` | `[Page Title](<page-url>)` |
| `ac:image` → `ri:attachment` | `![](attachments/<filename>)` when downloaded, absolute URL otherwise |
| `ri:user` | `@username` (display name when available, else `@<account-id>`) |

### Two entry points

- `ToPlainText(storage string) string` — used by `get`. Drops markdown markers (no `#`, no `**`), flattens tables to `key: value` lines. Optimized for skill readability.
- `ToMarkdown(storage string) string` — used by `download`. Full rule set described above.

Both share the walker; the difference is which rule set is registered.

### Preprocessing

Strip `<?xml ... ?>` declarations and unwrap CDATA sections before feeding to the library (standard XHTML parser is stricter about these than Confluence's output).

### Fallback

If the library proves unworkable against real Confluence storage format (unlikely — Go's `x/net/html` is lenient), drop to `golang.org/x/net/html` directly and write a walker. Same coverage, more code.

## Per-space context files

`spaces/<KEY>.md` — same pattern as `jira`'s `boards/<KEY>.md`.

```markdown
# DEV — Development

## Purpose
What lives in this space, who owns it, what's it for.

## Content Types
Categories of docs here (RFCs, runbooks, meeting notes, onboarding, ADRs).

## Naming / Organization Conventions
Parent-page hubs, title prefixes, label conventions.

## Review Lens
What counts as well-refined vs. needing work vs. red flag for this space.
Runbooks have different staleness thresholds than meeting notes; ADRs need
status + decision + consequences; design docs need problem + approach.
```

The skill reads the matching file when reviewing pages from a space and adapts its lens. When no file exists, falls back to a default architecture-doc lens.

First file added once we identify the space with the most architecture content. More added over time as patterns emerge.

## The review skill

`skills/confluence-review/SKILL.md`. Same gather → distill → summarize → converse arc as `jira-review`.

**Gather** — CLI calls based on the ask:
- "Review the DEV space" → `confluence pages --space DEV --limit 50 --json`
- "Review pages tagged adr" → `confluence search "label = adr" --json`
- "Walk me through this page" → `confluence get <id-or-url>`
- "Pull this page down" → `confluence download <id-or-url>`

**Distill** — for each space in the gathered set, read `spaces/<KEY>.md` and apply its lens. No file → default architecture-doc lens (problem statement, approach, alternatives, decisions, open questions).

**Summarize** — conversational overview, red flags first, patterns across docs (stale clusters, orphaned pages, missing owners, unresolved @mentions in content), acknowledge well-refined docs.

**Converse** — drill into specific pages at user direction via `get`.

Skill description triggers on: "review confluence pages / docs / space / adrs / rfcs", "pull this confluence page down", Confluence URLs pasted in chat.

Safety line in description: underlying tool is read-only; skill never suggests creating/editing/deleting.

## Auto-memory

- `user_role.md` — reuses jira tool's framing (already established)
- `user_github.md` — already created (`sheerwally`)
- `project_confluence_tool.md` — what this tool is, why built, design doc location
- Per-space memory added opportunistically as specific spaces come up in conversation. Complements checked-in `spaces/<KEY>.md` — repo file portable, memory is local personalization.

## Testing discipline

Follow `superpowers:test-driven-development`:

- **`internal/storage`** — golden-file tests in `testdata/`: one fixture per tier-1 element, one per supported macro, one per `ri:*` reference type, plus 2–3 real captured pages. Both `ToPlainText` and `ToMarkdown` tested against each.
- **`internal/client`** — `httptest.Server`: auth header, v2 pages list with pagination, v1 attachment download, v2 search, CQL passthrough, 401/403/404/429 error surfaces, redirect following for tiny URLs. `ResolvePageID` tested against every input form in the resolver table.
- **`internal/output`** — sort per field, reverse, unknown-field errors; default columns, custom columns, computed columns, unknown-column errors; JSON snapshot per list command.
- **`internal/config`** — yaml load, env override precedence, missing-field errors naming both env var and yaml field.

Skip TDD ceremony for trivial Cobra wiring that delegates to a tested package.

## Starting order after design approval

1. Write implementation plan → `docs/plans/2026-04-21-confluence-tool-implementation.md` via the `writing-plans` skill. Decompose into independently-buildable chunks so execution can parallelize.
2. Execute via `subagent-driven-development` for independent chunks, straight TDD for sequential pieces.
3. Skill + first per-space context file as the final step, then `make install` and test live against the real API.
