# confluence

A read-only CLI for querying Confluence Cloud, built to support architectural content review.

## Setup

### 1. Get an Atlassian API token

Generate one at https://id.atlassian.com/manage-profile/security/api-tokens

### 2. Configure credentials

**Option A: Environment variables**

```bash
export CONFLUENCE_BASE_URL=https://yourcompany.atlassian.net/wiki
export CONFLUENCE_EMAIL=you@example.com
export CONFLUENCE_API_TOKEN=your-token
```

**Option B: Config file** (`~/.confluence/config.yaml`)

```yaml
base_url: https://yourcompany.atlassian.net/wiki
email: you@example.com
api_token: your-token
obsidian_wikilinks: true   # optional; see "Obsidian mode" below
```

Environment variables take precedence over the config file.

Note: the base URL must include `/wiki` — Confluence Cloud uses that as the path prefix for all API endpoints.

### Obsidian mode

Set `obsidian_wikilinks: true` in the config file (or `CONFLUENCE_OBSIDIAN_WIKILINKS=true` in the env) to make the markdown output vault-friendly:

- Cross-page links render as `[[Page Title]]` (or `[[Page Title|label]]` when the source uses a body override).
- Embedded images render as `![[filename.png]]`.

Both `get` and `save` honor the flag; the YAML front-matter header is emitted regardless, so the files slot straight into Obsidian's Properties pane.

### 3. Build and install

```bash
make build           # produces ./confluence
make install         # installs to /usr/local — use PREFIX=~/.local for a user install
```

`make install` also generates and installs the man page and shell completions (bash, zsh, fish).

## Commands

### spaces

List Confluence spaces.

```bash
confluence spaces
confluence spaces --all                    # include personal spaces
confluence spaces --sort name --reverse
```

### pages

List pages with filters. Filters combine with AND.

```bash
confluence pages --space DEV
confluence pages --space DEV --label adr
confluence pages --updated-since 30d
confluence pages --space DEV --parent 123456
confluence pages --title-contains "design" --limit 100
```

### search

Run a CQL (Confluence Query Language) query.

```bash
confluence search 'space = "DEV" AND label = adr'
confluence search 'type = page AND lastModified > "2026-01-01"'
```

CQL reference: https://developer.atlassian.com/server/confluence/advanced-searching-using-cql/

### get

Fetch a single page. Accepts a numeric ID, a page URL (all common formats), or `SPACEKEY:Page Title`.

The default output is markdown with a YAML front-matter header (title, space, id, url, updated, author, labels).

```bash
confluence get 123456
confluence get https://yourcompany.atlassian.net/wiki/spaces/DEV/pages/123456/My+Page
confluence get "DEV:My Page Title"
confluence get 123456 --raw                         # storage-format XHTML, no front-matter
confluence get 123456 --json                        # full metadata + body as JSON
confluence get 123456 --attachments ./images        # also download attachments
```

Without `--attachments`, image refs in the markdown body point at absolute Confluence download URLs (or, in Obsidian mode, at `![[filename]]` wikilinks).

### save

Save a page and its attachments to a directory. The output is flat — no per-page subdirectory — so it drops directly into an Obsidian vault folder.

```bash
confluence save 123456 ~/vault/Confluence/                 # flat layout under the target
confluence save 123456 ./archive --no-attachments          # markdown only, no attachments
confluence save 123456 ./archive --force                   # overwrite an existing file
confluence save 123456 ./archive --attachments ./assets    # custom attachments dir
confluence save 123456 ./archive --preserve-source         # also keep xhtml + metadata.json
```

Default output layout (vault-friendly):

```
<target>/
├── <Title>.md              # markdown + YAML front-matter
└── attachments/            # or the --attachments path
    ├── diagram.png
    └── spec.pdf
```

Pass `--preserve-source` when you want the full archival bundle — the raw storage-format XHTML and full page metadata JSON alongside the markdown, useful for re-conversion or archival:

```
<target>/
├── <Title>.md              # markdown + YAML front-matter
├── <Title>.xhtml           # raw storage format (preservation copy)
├── <Title>.metadata.json   # full page metadata
└── attachments/
    └── ...
```

`<Title>` is the page title with filesystem-reserved characters stripped (`/ \ : * ? " < > |` plus control chars), whitespace runs collapsed to a single space, and leading/trailing whitespace and dots trimmed. Empty results fall back to the page ID.

`save` errors out if `<Title>.md` already exists in the target; pass `--force` to overwrite.

## Global flags

- `--json` — output as JSON (structured, machine-parseable).

## Safety

This tool is **read-only**. All API calls are HTTP GET requests. It cannot create, modify, or delete pages, comments, labels, or any other Confluence content. Every endpoint used is documented under `/rest/api/` or `/api/v2/` and uses only GET.

## Design / further reading

- `docs/plans/2026-04-21-confluence-tool-design.md` — design rationale.
- `docs/plans/2026-04-21-confluence-tool-implementation.md` — task-by-task implementation plan.

## License

(No license specified yet — this is a personal tool.)
