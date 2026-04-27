# Project Context

This repo is a **read-only Go CLI for Confluence Cloud** plus a Claude skill for page review. Two modes of work happen here:

1. **Reviewing Confluence work** — using the CLI and skill to read, summarize, and save pages (often into an Obsidian vault)
2. **Developing the CLI itself** — adding features, fixing bugs, extending the skill

## When the user asks about Confluence content

- Invoke the `confluence-review` skill (at `skills/confluence-review/SKILL.md`)
- Check `spaces/<KEY>.md` for space-specific context before assessing pages — different spaces host different content types (RFCs, runbooks, meeting notes, onboarding) with different refinement lenses
- Create per-space files from `spaces/EXAMPLE.md` when you learn enough about a space's conventions to codify them
- Use the CLI to fetch data: `./confluence spaces`, `./confluence pages --space KEY`, `./confluence search '<CQL>'`, `./confluence get <id-or-url>`, `./confluence save <id-or-url> <dir>`
- All list commands support `--json` for structured output
- `get` prints markdown (with YAML front-matter) to stdout; `save` writes it to disk (plus attachments). Use `save` when the user wants files in a vault or project; `get` when they want to read right now or pipe the output

## When the user asks to modify the CLI

- Follow the `building-a-cli-tool` skill for project conventions
- TDD is required for any new logic in `internal/` packages (config, client, output, storage)
- Storage-format → markdown changes need a fixture pair under `internal/storage/testdata/` (`*.xhtml` + `*.md`) — the test runner auto-enumerates them, so adding a new rule means adding a fixture, not test code
- TDD ceremony can be skipped for trivial Cobra wiring (new subcommand that delegates to already-tested packages)
- Run `make test` before committing; run `make build` to confirm the binary compiles
- When adding list commands that return pages, use `addPageListFlags(cmd)` and map `client.Page` → `output.Page` via the existing `clientPagesToOutput` helper in `cmd/pages.go`

## Safety rails

- **The tool is read-only.** All API calls are GETs. Do not add POST/PUT/DELETE operations without an explicit brainstorm (`superpowers:brainstorming`) — that's a blast-radius change, not a routine add
- **Never commit `.env`, credentials, or `~/.confluence/config.yaml` contents.** The `.gitignore` covers `.env*` but be mindful of anything pasted into chat or temp files
- **Don't edit files in `docs/plans/`** — they're historical design/implementation snapshots. If plans change, write new ones

## Obsidian integration

- `obsidian_wikilinks: true` in `~/.confluence/config.yaml` (or `CONFLUENCE_OBSIDIAN_WIKILINKS=true`) switches page/image references to `[[Page Title]]` and `![[filename.png]]` syntax
- `save --attachments <path>` redirects attachment downloads to a shared vault resources folder (e.g. `~/vault/_res/`). Without the flag, attachments go to `<save-dir>/attachments/`
- `save` defaults to `.md` + attachments only. `--preserve-source` adds the raw `.xhtml` and `.metadata.json` for archival or re-conversion

## Key files

- `README.md` — user-facing usage docs
- `skills/confluence-review/SKILL.md` — the review workflow skill
- `spaces/` — per-space context files (purpose, content types, refinement lens). Only `README.md` + `EXAMPLE.md` template so far
- `cmd/` — Cobra subcommands (`spaces`, `pages`, `search`, `get`, `save`, `man`)
- `internal/{config,client,output,storage}/` — config loading, API client, formatters, storage-format → markdown converter
- `Makefile` — build, test, man, completions, install
- `docs/plans/` — historical design + implementation docs (don't edit)

## Config

Confluence credentials at `~/.confluence/config.yaml` (with `CONFLUENCE_BASE_URL`, `CONFLUENCE_EMAIL`, `CONFLUENCE_API_TOKEN` env vars as overrides). Base URL must include `/wiki` (e.g. `https://yourcompany.atlassian.net/wiki`). All three credentials are required for commands that hit the API; `help`, `man`, and `completion` work without them.
