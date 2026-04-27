# Confluence Tool Implementation Plan

> **For Claude:** REQUIRED SUB-SKILL: Use superpowers:executing-plans to implement this plan task-by-task.

**Goal:** Build a read-only Go CLI `confluence` (with companion review skill) that lists/searches/reads/downloads Confluence Cloud pages.

**Architecture:** Cobra CLI. Config loads from `~/.confluence/config.yaml` with env var overrides. HTTP client uses basic auth with Atlassian API tokens. Confluence v2 API preferred; v1 used for attachments and CQL search. Storage-format → markdown conversion is a separate package built on `html-to-markdown/v2` with custom rules for Confluence macros. Sister tool to `~/projects/jira/` and mirrors its patterns closely.

**Tech Stack:** Go 1.26+, `github.com/spf13/cobra`, `gopkg.in/yaml.v3`, `github.com/JohannesKaufmann/html-to-markdown/v2`, `golang.org/x/net/html` (indirect).

**Reference design doc:** `docs/plans/2026-04-21-confluence-tool-design.md` — read first if anything here is ambiguous.

**Sister tool reference:** `~/projects/jira/` — mirror its package layout, config pattern, client pattern, output pattern, and man page approach exactly unless this plan calls for something different.

**TDD discipline:** Follow @superpowers:test-driven-development. Every task is: write failing test → run it → implement → run test → commit. Skip TDD only for trivial Cobra wiring that delegates to a tested package (explicitly called out per-task).

**Commit cadence:** One commit per task. Commit message format: `<scope>: <what>` — e.g. `config: load yaml with env overrides`, `storage: convert code macro to fenced block`.

---

## Task 1: Repo scaffold

**Files:**
- Create: `go.mod`, `main.go`, `.gitignore`, `cmd/root.go`

**Step 1: Initialize module**

Run:
```bash
cd /Users/Walt.Norblad/projects/confluence
go mod init github.com/sheerwally/confluence
go get github.com/spf13/cobra@latest
go get gopkg.in/yaml.v3
```

**Step 2: Create `main.go`**

```go
package main

import "github.com/sheerwally/confluence/cmd"

func main() {
	cmd.Execute()
}
```

**Step 3: Create minimal `cmd/root.go`**

Mirror `~/projects/jira/cmd/root.go` — same structure, substitute:
- `jira` → `confluence` in binary name, long description, import paths
- `JIRA_*` env vars → `CONFLUENCE_*`
- `~/.jira/config.yaml` → `~/.confluence/config.yaml`
- Long description reflects read-only Confluence access

`var confluenceClient *client.Client` declared at package level (will be wired up in Task 6).

For now, stub `PersistentPreRunE` as `return nil` — we'll wire in config loading in Task 2.

**Step 4: Create `.gitignore`**

```
confluence
confluence.1
/man/
/completions/
```

**Step 5: Verify it builds and runs**

Run:
```bash
go build -o confluence . && ./confluence --help
```

Expected: usage text prints, exit code 0.

**Step 6: Commit**

```bash
git add go.mod go.sum main.go cmd/root.go .gitignore
git commit -m "scaffold: repo skeleton with cobra root command"
```

---

## Task 2: Config package

**Files:**
- Create: `internal/config/config.go`
- Test: `internal/config/config_test.go`

**Step 1: Write the failing test file**

Mirror `~/projects/jira/internal/config/config_test.go` exactly. Substitute env var names and field names as needed. Required test cases:
- `TestLoadFromFile_YAML` — writes a tempfile with yaml, loads, asserts fields
- `TestLoadFromFile_EnvOverrides` — yaml sets base_url, env `CONFLUENCE_BASE_URL` overrides it, assert env wins
- `TestLoadFromFile_EnvOnly` — only env vars set (no yaml), loads successfully
- `TestValidate_MissingBaseURL` — err mentions `CONFLUENCE_BASE_URL` AND `base_url`
- `TestValidate_MissingEmail` — err mentions `CONFLUENCE_EMAIL` AND `email`
- `TestValidate_MissingToken` — err mentions `CONFLUENCE_API_TOKEN` AND `api_token`

Use `t.Setenv` for env var manipulation (auto-reverts).

**Step 2: Run and confirm fail**

```bash
go test ./internal/config/...
```

Expected: FAIL — package doesn't compile.

**Step 3: Implement `internal/config/config.go`**

Mirror `~/projects/jira/internal/config/config.go`. Substitute `JIRA_*` → `CONFLUENCE_*`, `.jira` → `.confluence`.

**Step 4: Run until pass**

```bash
go test ./internal/config/...
```

Expected: PASS.

**Step 5: Wire into `cmd/root.go`**

Change `PersistentPreRunE` to load config and build client. Skip for `man`, `help`, `completion`, `bash`, `zsh`, `fish`, `powershell` — same skip list as jira. `confluenceClient` remains nil until Task 6 defines the Client type; for this task you can comment out the `client.New(cfg)` line and leave a TODO, or define a minimal `client.Client` stub in Task 6.

**Step 6: Commit**

```bash
git add internal/config cmd/root.go
git commit -m "config: load yaml with env overrides"
```

---

## Task 3: Output package — sort

**Files:**
- Create: `internal/output/sort.go`
- Test: `internal/output/sort_test.go`

Mirror `~/projects/jira/internal/output/sort.go` and `sort_test.go`. Change the valid sort fields to match Confluence page fields.

**Valid sort fields (exposed as `ValidSortFields`):**
`title`, `updated`, `created`, `space`, `author`, `id`, `url`.

Default sort: `updated` desc.

**Tests required:**
- Sort by each valid field, ascending
- Reverse flag inverts
- Unknown field returns error that names the field and lists valid options

**Step 1–5:** Standard TDD. Run `go test ./internal/output/...` to verify.

**Step 6: Commit**

```bash
git add internal/output/sort.go internal/output/sort_test.go
git commit -m "output: page sort with validation"
```

---

## Task 4: Output package — columns

**Files:**
- Create: `internal/output/columns.go`
- Test: `internal/output/columns_test.go`

Mirror `~/projects/jira/internal/output/columns.go` structure.

**Valid columns:**
`id`, `title`, `space`, `updated`, `created`, `author`, `url`, `age` (computed, relative to `now`), `labels` (comma-joined).

(Confluence pages are identified by numeric `id`; they have no `key` concept — only spaces have keys.)

**Default columns for `pages`/`search`:**
`id`, `title`, `space`, `updated`, `author`.

**Default columns for `spaces`:**
`key`, `name`, `type`, `id`.

Export `DefaultPageColumns`, `DefaultSpaceColumns`, `ValidPageColumns`, `ValidSpaceColumns` so commands and help text stay in sync.

**Tests required:**
- Each column renders correctly for a sample page struct
- `age` computes relative time from a fixed `now`
- Unknown column returns error naming the column and listing valid options
- Custom column list respected

**Step 6: Commit**

```bash
git add internal/output/columns.go internal/output/columns_test.go
git commit -m "output: page and space column definitions"
```

---

## Task 5: Output package — text + JSON formatter

**Files:**
- Create: `internal/output/formatter.go`
- Test: `internal/output/formatter_test.go`

Mirror `~/projects/jira/internal/output/formatter.go`. Functions to produce:
- Tabular text output given a list of rows + column definitions (tab-aligned, header row)
- JSON output given any struct (pretty-printed, 2-space indent)
- Labeled-line output for single-item details (e.g., `get` command header)

**Tests required:**
- JSON formatter round-trips a struct to parseable JSON
- Tabular formatter aligns columns, header row present
- Labeled-line formatter produces `Key: Value` pairs

**Step 6: Commit**

```bash
git add internal/output/formatter.go internal/output/formatter_test.go
git commit -m "output: text and JSON formatters"
```

---

## Task 6: Client base — construction, auth, GET

**Files:**
- Create: `internal/client/client.go`, `internal/client/types.go`
- Test: `internal/client/client_test.go`

Mirror `~/projects/jira/internal/client/client.go` closely. One difference: Confluence API errors should be `"confluence API error (HTTP %d): %s"` in the message.

**`types.go` initial content (populate more as we add endpoints):**

```go
package client

import "time"

type Space struct {
	ID   string `json:"id"`
	Key  string `json:"key"`
	Name string `json:"name"`
	Type string `json:"type"`
}

type Page struct {
	ID        string    `json:"id"`
	Title     string    `json:"title"`
	SpaceID   string    `json:"spaceId"`
	SpaceKey  string    `json:"-"` // resolved by caller
	ParentID  string    `json:"parentId,omitempty"`
	AuthorID  string    `json:"authorId,omitempty"`
	CreatedAt time.Time `json:"createdAt"`
	Version   struct {
		Number    int       `json:"number"`
		CreatedAt time.Time `json:"createdAt"`
		AuthorID  string    `json:"authorId"`
	} `json:"version"`
	Body struct {
		Storage struct {
			Value          string `json:"value"`
			Representation string `json:"representation"`
		} `json:"storage"`
	} `json:"body"`
	Labels []string `json:"-"` // populated separately from /labels endpoint
	Links  struct {
		WebUI string `json:"webui"`
	} `json:"_links"`
}
```

**Tests required (using `httptest.NewServer`):**
- Basic auth header is `Basic <base64(email:token)>`
- Accept header is `application/json`
- Non-2xx returns an error containing the status code and body
- 2xx parses JSON into the result struct

**Step 5: Wire into `cmd/root.go`**

Uncomment or add `confluenceClient = client.New(cfg)` in `PersistentPreRunE`.

**Step 6: Commit**

```bash
git add internal/client/ cmd/root.go
git commit -m "client: base HTTP client with basic auth"
```

---

## Task 7: Client — list spaces

**Files:**
- Create: `internal/client/spaces.go`
- Test: `internal/client/spaces_test.go`

API: v2 `GET /api/v2/spaces?type=global&limit=250`. Pagination via `_links.next`.

**Method signature:**

```go
func (c *Client) ListSpaces(includePersonal bool) ([]Space, error)
```

Follow `_links.next` URLs through all pages, building a flat list. If `includePersonal` is false, pass `type=global`; otherwise omit the `type` param.

**Tests required (`httptest`):**
- Single-page response returns all spaces
- Multi-page response follows `_links.next` and aggregates
- `includePersonal=false` sends `type=global`; `includePersonal=true` omits it
- Non-2xx returns error

**Step 6: Commit**

```bash
git add internal/client/spaces.go internal/client/spaces_test.go
git commit -m "client: list spaces with pagination"
```

---

## Task 8: Client — list pages

**Files:**
- Create: `internal/client/pages.go`
- Test: `internal/client/pages_test.go`

API: v2 `GET /api/v2/pages` with query params. Supports filters: `space-id` (repeatable), `limit`, `sort`. For filters the v2 API doesn't support directly (label, parent, updated-since, author, title-contains), add a local post-fetch filter layer. Document in code which filters hit the API vs. which filter locally.

**Method signature:**

```go
type PageListOpts struct {
	SpaceKeys      []string // converted to space IDs by resolving via ListSpaces
	Labels         []string
	ParentID       string
	UpdatedSince   time.Time
	AuthorEmail    string
	TitleContains  string
	Limit          int // 0 = unlimited
}

func (c *Client) ListPages(opts PageListOpts) ([]Page, error)
```

Implementation sketch:
1. If `SpaceKeys` given, call `ListSpaces` once to build a key→id map, then pass space IDs to the API.
2. Paginate v2 `/pages` until `Limit` rows collected (or all).
3. For each page, if labels requested, enrich with `GET /api/v2/pages/{id}/labels` (can parallelize with a worker pool, cap at 8 concurrent).
4. For `ParentID`, use `GET /api/v2/pages/{parent}/children` if given — it's a different endpoint, cleaner than post-filtering.
5. Apply local filters (label intersection, updated-since, author, title-contains) before returning.

**Tests required:**
- API path includes expected `space-id` params when spaces given
- Pagination follows `_links.next`
- Local label filter intersects correctly (page has all required labels → kept)
- `UpdatedSince` filters out older pages
- `TitleContains` is case-insensitive substring
- `Limit=0` returns all pages, `Limit=N` caps at N

**Step 6: Commit**

```bash
git add internal/client/pages.go internal/client/pages_test.go
git commit -m "client: list pages with filter options"
```

---

## Task 9: Client — fetch single page

**Files:**
- Modify: `internal/client/pages.go`
- Test: add cases to `internal/client/pages_test.go`

API: v2 `GET /api/v2/pages/{id}?body-format=storage`.

**Method:**

```go
func (c *Client) GetPage(id string) (*Page, error)
```

The response includes `body.storage.value` — the storage format XHTML.

Also fetch labels via `GET /api/v2/pages/{id}/labels` and populate `Page.Labels`.

Also resolve `SpaceKey` by looking up `SpaceID` in a cached key→id map (create helper `spaceKeyByID(id string) (string, error)`).

**Tests required:**
- Correct path and `body-format=storage` param
- Returns fully-populated page (body, labels, space key resolved)
- 404 returns a clear error naming the page ID

**Step 6: Commit**

```bash
git add internal/client/pages.go internal/client/pages_test.go
git commit -m "client: fetch page with body and labels"
```

---

## Task 10: Client — CQL search

**Files:**
- Create: `internal/client/search.go`
- Test: `internal/client/search_test.go`

API: v1 `GET /rest/api/content/search?cql=<encoded>&limit=25`. Paginates via `start` + `limit` — no `_links.next`, just `start+limit < totalSize`.

**Method:**

```go
func (c *Client) Search(cql string, limit int) ([]Page, error)
```

v1 returns a slightly different page shape — map it into the shared `Page` type in `types.go`. Use `expand=body.storage,version,space` to get enough data back that the result is equivalent to a v2 page fetch.

**Tests required:**
- CQL string URL-encoded into `cql` query param
- Pagination via `start` respected
- Limit respected (0 = unlimited)
- Response mapped to `Page` struct correctly (v1 field names differ)

**Step 6: Commit**

```bash
git add internal/client/search.go internal/client/search_test.go
git commit -m "client: CQL search via v1 API"
```

---

## Task 11: Client — attachments list + download

**Files:**
- Create: `internal/client/attachments.go`
- Test: `internal/client/attachments_test.go`

API: v2 `GET /api/v2/pages/{id}/attachments` lists; download via the `downloadLink` from each attachment (typically `/wiki/download/attachments/...`). The download endpoint returns raw bytes with the original content-type; our client needs to handle non-JSON responses here.

**Methods:**

```go
type Attachment struct {
	ID           string `json:"id"`
	Title        string `json:"title"`
	MediaType    string `json:"mediaType"`
	FileSize     int64  `json:"fileSize"`
	DownloadPath string `json:"-"` // from _links.download
}

func (c *Client) ListAttachments(pageID string) ([]Attachment, error)
func (c *Client) DownloadAttachment(a Attachment, w io.Writer) error
```

`DownloadAttachment` needs to bypass the JSON decoding in the shared `Get` helper — add a `getRaw(path string, w io.Writer) error` helper on `Client` that streams to a writer instead.

**Tests required:**
- ListAttachments paginates via `_links.next`
- DownloadAttachment writes raw bytes matching server response
- DownloadAttachment uses auth header (test server checks it)
- 404 on download returns a clear error

**Step 6: Commit**

```bash
git add internal/client/attachments.go internal/client/attachments_test.go internal/client/client.go
git commit -m "client: list and download attachments"
```

---

## Task 12: Page identifier resolver — offline forms

**Files:**
- Create: `internal/client/resolve.go`
- Test: `internal/client/resolve_test.go`

Resolve input strings to page IDs. This task handles the forms that don't require a network call for the resolution itself (numeric, URL-parsing). Title-based lookups DO hit the API — include those here. Tiny URL redirects come in Task 13.

**Input forms handled here:**
- Numeric ID (`^\d+$`)
- `SPACEKEY:Page Title` shorthand → v2 `GET /api/v2/pages?space-id=<X>&title=<Y>`
- Modern URL: `.../wiki/spaces/<KEY>/pages/<ID>[/Title]` → regex extract ID
- Short URL: `.../wiki/spaces/<KEY>/pages/<ID>` → same regex
- Classic URL: `.../wiki/pages/viewpage.action?pageId=<ID>` → url.ParseQuery
- Display URL: `.../wiki/display/<KEY>/<Title>` → url-decode title, v2 search

**Method:**

```go
func (c *Client) ResolvePageID(input string) (string, error)
```

Order the dispatch cleanly: try each pattern in order; first match wins. On unknown format, error names the expected forms.

**Tests required (table-driven):**
- Each input form produces the expected page ID
- Title-based lookups make the right API call (test with httptest)
- Unknown format errors clearly

**Step 6: Commit**

```bash
git add internal/client/resolve.go internal/client/resolve_test.go
git commit -m "client: resolve page id from numeric/url/title forms"
```

---

## Task 13: Page identifier resolver — tiny URL redirect

**Files:**
- Modify: `internal/client/resolve.go`
- Test: add cases to `internal/client/resolve_test.go`

Tiny URL form: `.../wiki/x/<token>` — Atlassian returns a 3xx redirect to the canonical page URL. Issue a `HEAD` with redirects disabled; read `Location` header; recurse through `ResolvePageID` on the location.

Protect against redirect loops: cap at 5 hops.

**Tests required:**
- Tiny URL followed to a modern URL, ID extracted
- Chained redirects resolve
- Redirect loop returns a clear error after cap

**Step 6: Commit**

```bash
git add internal/client/resolve.go internal/client/resolve_test.go
git commit -m "client: resolve tiny urls via redirect"
```

---

## Task 14: Storage preprocessor

**Files:**
- Create: `internal/storage/preprocess.go`
- Test: `internal/storage/preprocess_test.go`

Strip XML prolog and unwrap CDATA sections so `html-to-markdown` (underlying `golang.org/x/net/html`) parses cleanly.

```go
package storage

import (
	"regexp"
	"strings"
)

var (
	xmlDeclRE = regexp.MustCompile(`(?i)<\?xml[^>]*\?>`)
	cdataRE   = regexp.MustCompile(`(?s)<!\[CDATA\[(.*?)\]\]>`)
)

// Preprocess strips XML declarations and unwraps CDATA so standard HTML
// parsers handle Confluence storage format.
func Preprocess(s string) string {
	s = xmlDeclRE.ReplaceAllString(s, "")
	s = cdataRE.ReplaceAllStringFunc(s, func(m string) string {
		inner := cdataRE.FindStringSubmatch(m)[1]
		return strings.ReplaceAll(strings.ReplaceAll(inner, "&", "&amp;"), "<", "&lt;")
	})
	return s
}
```

**Tests required:**
- XML decl stripped
- CDATA unwrapped and content HTML-escaped
- No-op for strings without either
- Multiple CDATA blocks all unwrapped

**Step 6: Commit**

```bash
git add internal/storage/preprocess.go internal/storage/preprocess_test.go
git commit -m "storage: preprocess xml decl and cdata"
```

---

## Task 15: Storage converter — base setup with html-to-markdown

**Files:**
- Create: `internal/storage/convert.go`
- Test: `internal/storage/convert_test.go`
- Create: `internal/storage/testdata/` with initial fixtures

**Step 1: Add dependency**

```bash
go get github.com/JohannesKaufmann/html-to-markdown/v2
```

**Step 2: Write `ToMarkdown` entry point with only library defaults + our preprocessor**

```go
package storage

import (
	mdconv "github.com/JohannesKaufmann/html-to-markdown/v2/converter"
	"github.com/JohannesKaufmann/html-to-markdown/v2/plugin/base"
	"github.com/JohannesKaufmann/html-to-markdown/v2/plugin/commonmark"
	"github.com/JohannesKaufmann/html-to-markdown/v2/plugin/table"
)

type Options struct {
	PageURLFor       func(pageID string) string   // optional
	AttachmentPath   func(filename string) string // e.g. func(f string) string { return "attachments/" + f }
	UserDisplayName  func(accountID string) string
}

func ToMarkdown(storageXHTML string, opts Options) (string, error) {
	pre := Preprocess(storageXHTML)
	c := mdconv.NewConverter(
		mdconv.WithPlugins(
			base.NewBasePlugin(),
			commonmark.NewCommonmarkPlugin(),
			table.NewTablePlugin(),
		),
	)
	// Custom rules registered in later tasks
	return c.ConvertString(pre)
}
```

**Step 3: First fixtures**

Create `testdata/heading.xhtml`:
```xml
<h1>Title</h1><p>Body.</p>
```
And `testdata/heading.md`:
```
# Title

Body.
```

Write a test that runs `ToMarkdown` against each pair and asserts equality (trim trailing whitespace).

**Step 4: Run, implement, iterate**

Add fixtures for: paragraph with inline bold/italic, nested unordered list, nested ordered list, simple link, simple table (GFM), code block (plain, no macro), horizontal rule.

Each fixture pair is one commit. Run `go test ./internal/storage/...` after each.

**Step 5: Final commit**

```bash
git add internal/storage/convert.go internal/storage/convert_test.go internal/storage/testdata/
git commit -m "storage: base converter with tier-1 elements"
```

---

## Task 16: Storage converter — Confluence macros

**Files:**
- Modify: `internal/storage/convert.go` (add custom rules)
- Test: add fixtures to `internal/storage/testdata/`

Add a rules plugin that matches `ac:structured-macro` and dispatches by `@name`. The `html-to-markdown/v2` library uses a `Rule` function that takes the HTML node and renders to a `StringBuilder`.

**Macros to handle:**

| Name | Output |
|---|---|
| `code` | Fenced block; language from `<ac:parameter ac:name="language">…</ac:parameter>`; body from `<ac:plain-text-body>` |
| `info` | `> **Info:** <body>` |
| `note` | `> **Note:** <body>` |
| `warning` | `> **Warning:** <body>` |
| `tip` | `> **Tip:** <body>` |
| `status` | Inline `[STATUS]` using title from `<ac:parameter ac:name="title">` |
| `jira` | `[JIRA: KEY]` with a link to the issue if `base_url` for jira is resolvable; just the tag if not |
| `expand` | Children rendered inline; no fold marker |
| unknown | `[macro: <name>]` placeholder |

For the `jira` macro's link resolution: accept an optional `JiraBaseURL` field in `Options`. If set, render `[KEY](<jira-base>/browse/KEY)`; otherwise render plain `[JIRA: KEY]`.

**Testing:** one fixture pair per macro. Plus one unknown-macro fixture asserting the `[macro: <name>]` placeholder.

**Step 6: Commit**

```bash
git add internal/storage/convert.go internal/storage/convert_test.go internal/storage/testdata/
git commit -m "storage: convert confluence macros"
```

---

## Task 17: Storage converter — `ri:*` references

**Files:**
- Modify: `internal/storage/convert.go`
- Test: more fixtures

Add rules for:

| Element | Output |
|---|---|
| `<ac:link><ri:page ri:space-key="X" ri:content-title="Y"/></ac:link>` | `[Y](<PageURLFor(resolved-id-or-title)>)` — fall back to `[Y]` if `Options.PageURLFor` not set |
| `<ac:image><ri:attachment ri:filename="f.png"/></ac:image>` | `![](AttachmentPath("f.png"))` — fall back to `![](f.png)` |
| `<ac:link><ri:user ri:account-id="abc"/></ac:link>` | `@<UserDisplayName("abc")>` — fall back to `@abc` |
| `<ac:task-list><ac:task>...</ac:task></ac:task-list>` | `- [ ]` or `- [x]` per `<ac:task-status>` |

**Testing:** fixture pair per reference type, with both with-resolver and without-resolver variants.

**Step 6: Commit**

```bash
git add internal/storage/convert.go internal/storage/convert_test.go internal/storage/testdata/
git commit -m "storage: convert ri references and task lists"
```

---

## Task 18: Storage converter — `ToPlainText` entry point

**Files:**
- Modify: `internal/storage/convert.go`
- Test: `internal/storage/convert_test.go`

`ToPlainText(storageXHTML string, opts Options) (string, error)` uses the same walker but with rules that drop markdown markers: headings render as plain lines (optionally with trailing `:`), bold/italic drop to plain text, tables flatten to `key: value` lines, links render as `text (url)`.

Implement by registering a stripped-down rule set instead of `commonmark`. Or post-process the markdown output to strip markers — whichever is less code. Start with post-processing (lower risk) and refactor if it gets ugly.

**Tests:** reuse a few fixtures as `_plain.txt` pairs. Specifically test:
- Bold/italic markers stripped
- Headings become plain lines
- Tables flatten to key/value
- Code blocks preserved as indented text (not fenced)
- Links render as `text (url)`

**Step 6: Commit**

```bash
git add internal/storage/convert.go internal/storage/convert_test.go internal/storage/testdata/
git commit -m "storage: ToPlainText entry point"
```

---

## Task 19: Shared page-list flags helper

**Files:**
- Create: `cmd/pagelistflags.go`

Mirror `~/projects/jira/cmd/issuelistflags.go`. Registers `--sort`, `--reverse`, `--columns` on a given cobra.Command with validation against `output.ValidPageColumns` / `ValidSortFields`.

No tests required — trivial wiring that delegates to `internal/output`.

**Commit:**

```bash
git add cmd/pagelistflags.go
git commit -m "cmd: shared page-list flags helper"
```

---

## Task 20: `spaces` command

**Files:**
- Create: `cmd/spaces.go`

Cobra command that:
- Calls `confluenceClient.ListSpaces(allFlag)`
- Formats via `output.RenderTable` or `output.RenderJSON` depending on `jsonOutput`
- Uses `output.DefaultSpaceColumns` by default

Flags: `--all` (include personal spaces), shared page-list flags via helper (sort applies, columns list different — restrict to `ValidSpaceColumns`).

No TDD for the command itself — logic is in tested packages. Smoke test manually.

**Commit:**

```bash
git add cmd/spaces.go
git commit -m "cmd: spaces list command"
```

---

## Task 21: `pages` command

**Files:**
- Create: `cmd/pages.go`

Cobra command with all filter flags from the design doc:
- `--space` (repeatable), `--label` (repeatable), `--parent`, `--updated-since`, `--author`, `--title-contains`, `--limit`
- Shared page-list flags

`--updated-since` parses as absolute date (`2006-01-02`) OR duration-ago (`30d`, `6h`, `2w`). Write a small helper `parseSinceFlag(s string) (time.Time, error)`; test it with a quick unit test in the same file (`pages_test.go` in `cmd/`).

**Commit:**

```bash
git add cmd/pages.go cmd/pages_test.go
git commit -m "cmd: pages list command with filters"
```

---

## Task 22: `search` command

**Files:**
- Create: `cmd/search.go`

Cobra command: one positional argument `<CQL>`, flags `--limit` and shared list flags. Calls `confluenceClient.Search(cql, limit)`.

**Commit:**

```bash
git add cmd/search.go
git commit -m "cmd: CQL search command"
```

---

## Task 23: `get` command

**Files:**
- Create: `cmd/get.go`

Cobra command: one positional arg (page id / key / url), flags `--raw`.

Flow:
1. `id, err := confluenceClient.ResolvePageID(arg)`
2. `page, err := confluenceClient.GetPage(id)`
3. Print header (title, space, url, updated, author, labels) via `output.RenderLabeledLines`
4. If `--raw`, print `page.Body.Storage.Value` verbatim
5. Else, print `storage.ToPlainText(page.Body.Storage.Value, opts)` where `opts.PageURLFor` / `opts.AttachmentPath` / `opts.UserDisplayName` fall back to the defaults defined in Task 17

If `--json`, emit the full `Page` struct as JSON (ignores `--raw`).

**Commit:**

```bash
git add cmd/get.go
git commit -m "cmd: get command with text/raw/json output"
```

---

## Task 24: `download` command

**Files:**
- Create: `cmd/download.go`
- Test: `cmd/download_test.go` (for the slugifier helper)

Cobra command: positional args `<page-id-or-url> [dir]`. Flags `--no-attachments`, `--force`.

**Slugifier helper** (unit-tested):
```go
func slugify(title string) string
```
Lowercases, replaces non-alphanumeric with `-`, collapses dashes, trims leading/trailing dashes. Test table-driven: `"My Page"`→`"my-page"`, `"Q3 RFC / Auth"`→`"q3-rfc-auth"`, etc.

**Flow:**
1. Resolve ID
2. Fetch page
3. Determine output dir (arg or `./<slug>`)
4. If dir exists and not `--force`, error
5. `os.MkdirAll(dir, 0755)`
6. Write `page.xhtml` (raw storage), `page.md` (converted), `metadata.json`
7. Unless `--no-attachments`: list attachments; for each, download into `<dir>/attachments/<filename>`, rewrite page.md image refs to `attachments/<filename>` via `Options.AttachmentPath`
8. Print summary: `Saved <N> pages and <M> attachments to <dir>`

Test only the slugifier. The rest is tested via the already-tested client + storage packages, and verified in the live smoke test.

**Commit:**

```bash
git add cmd/download.go cmd/download_test.go
git commit -m "cmd: download command with attachments"
```

---

## Task 25: Man page

**Files:**
- Create: `cmd/man.go`

Mirror `~/projects/jira/cmd/man.go`. Hand-write the troff source as a Go string constant. Sections: NAME, SYNOPSIS, DESCRIPTION, CONFIGURATION, GLOBAL FLAGS, COMMANDS (one `.SS` per command), FILES, SAFETY.

The SAFETY section explicitly states: "This tool is read-only. All API calls are HTTP GET requests."

`confluence man [dir]` writes `confluence.1` to the given directory (default `./man/`).

**Commit:**

```bash
git add cmd/man.go
git commit -m "cmd: hand-crafted man page"
```

---

## Task 26: Makefile

**Files:**
- Create: `Makefile`

Mirror `~/projects/jira/Makefile`. Targets:
- `build` — `go build -o confluence .`
- `test` — `go test ./...`
- `man` — `./confluence man ./man`
- `completions` — runs `./confluence completion <shell>` for bash/zsh/fish, writes to `./completions/`
- `install` — copies binary, man page, completions to `$(PREFIX)` (default `/usr/local`)
- `uninstall` — reverse
- `clean` — removes build artifacts

`PREFIX` variable defaulting to `/usr/local`, overrideable for `~/.local`.

**Commit:**

```bash
git add Makefile
git commit -m "build: Makefile with install/uninstall/man/completions"
```

---

## Task 27: README

**Files:**
- Create: `README.md`

Sections: overview (read-only, Atlassian Cloud), setup (token, config file / env vars, build), commands (one section per command with example), safety note, where the design doc lives.

**Commit:**

```bash
git add README.md
git commit -m "docs: README with setup and command reference"
```

---

## Task 28: `confluence-review` skill

**Files:**
- Create: `skills/confluence-review/SKILL.md`

Follow `superpowers:writing-skills` if the skill has been invoked in this session; otherwise mirror the structure of the jira-review skill if one exists in `~/projects/jira/skills/`, and adapt content to Confluence.

Frontmatter:
```yaml
---
name: confluence-review
description: Use when reviewing Confluence pages, docs, RFCs, or ADRs for quality, staleness, or refinement — or when pulling down a specific page. Triggered by "review confluence", "review this page", "review the X space", "pull down this confluence page", or Confluence URLs pasted in chat.
---
```

Body: gather → distill → summarize → converse workflow. Read `spaces/<KEY>.md` when present. Default architecture-doc lens when no context file.

Explicit safety: never suggest creating/editing/deleting pages. The tool is read-only.

**Commit:**

```bash
git add skills/
git commit -m "skill: confluence-review workflow"
```

---

## Task 29: First per-space context file + auto-memory

**Files:**
- Create: `spaces/README.md` (explains the per-space file pattern)
- Create: `spaces/EXAMPLE.md` (stub template — labeled as a template, not a real space)
- Update: `/Users/Walt.Norblad/.claude/projects/-Users-Walt-Norblad-projects-confluence/memory/project_confluence_tool.md`
- Update: `.../memory/MEMORY.md` (add index entry)

**`spaces/README.md`:**
Brief: "Per-space context files apply a reviewer's lens. Copy `EXAMPLE.md` to `<SPACEKEY>.md` and fill in the sections. The review skill reads these at the start of a review. Commit them to this repo so they're portable."

**`spaces/EXAMPLE.md`:** the template from the design doc section 5.

**Memory entry `project_confluence_tool.md`:**

```markdown
---
name: Confluence review tool project
description: Go CLI + Claude skill for architectural review of Confluence Cloud pages
type: project
---

Building two deliverables in /Users/Walt.Norblad/projects/confluence:
1. Go CLI (`confluence`) — Cobra-based, wraps Confluence Cloud v2 + v1 APIs, read-only
2. Claude skill (`confluence-review`) — guides page review workflow using the CLI

**Why:** Walt needs to efficiently review Confluence docs (primarily architecture-related: RFCs, ADRs, design docs) from an architect's perspective, with Claude assisting conversationally. The tool is also general-purpose for listing/searching/downloading any Confluence page.

**How to apply:** Design doc at docs/plans/2026-04-21-confluence-tool-design.md. Same Atlassian Cloud instance as jira tool (reuse API token). Module path github.com/sheerwally/confluence.
```

Add a line to MEMORY.md:
```
- [Confluence review tool](project_confluence_tool.md) — Go CLI + Claude skill for review of Confluence pages
```

**Commit:**

```bash
git add spaces/ 
git commit -m "docs: per-space context file pattern with template"
```

(Memory files are outside the repo so no git changes.)

---

## Task 30: Live smoke test

No new files. Run:

```bash
go build -o confluence .
./confluence --help
./confluence spaces
./confluence pages --limit 5
./confluence get <some-page-id>
./confluence download <some-page-id> /tmp/test-page
ls -la /tmp/test-page
```

Verify: auth works, spaces list, pages list, page body renders as readable text, download produces expected directory layout with attachments.

Fix any issues uncovered. Each fix is its own commit.

If everything works: `make install` and test the installed binary + man page + completions.

---

## Appendix A: References for the executor

- @superpowers:test-driven-development — discipline for every task except trivial Cobra wiring
- @superpowers:executing-plans — meta-skill for running this plan
- Design doc — `docs/plans/2026-04-21-confluence-tool-design.md`
- Sister tool — `~/projects/jira/` — mirror patterns unless this plan deviates
- Confluence Cloud REST API v2: https://developer.atlassian.com/cloud/confluence/rest/v2/
- Confluence Cloud REST API v1 (for CQL, attachments): https://developer.atlassian.com/cloud/confluence/rest/v1/
- `html-to-markdown/v2`: https://github.com/JohannesKaufmann/html-to-markdown

## Appendix B: What not to do

- Don't add write operations — brainstorm first if ever needed
- Don't auto-generate the man page via `cobra/doc`
- Don't extract a shared `tools-core` library with jira
- Don't skip the per-space context file pattern
- Don't silently drop unknown macros — use the `[macro: <name>]` placeholder so they're visible
