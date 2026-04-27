package cmd

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/sheerwally/confluence/internal/output"
	"github.com/sheerwally/confluence/internal/storage"
	"github.com/spf13/cobra"
)

// getCmd fetches a single page and renders it to stdout. The positional
// argument is anything ResolvePageID accepts — numeric ID, modern/classic/
// display/tiny URL, or SPACEKEY:Page Title shorthand — so the user can paste
// whatever they have at hand.
//
// Output shape depends on flags:
//
//   - default: YAML front-matter header (title, space, id, url, updated,
//     author, labels) followed by a blank line and the body rendered as
//     markdown via storage.ToMarkdown.
//   - --raw: storage-format XHTML printed verbatim with no front-matter
//     header (the XHTML is meant to be consumed programmatically).
//   - --json: the full client.Page struct is emitted as JSON; no header.
//     --json takes precedence over --raw.
//
// --attachments <path> optionally downloads each attachment to <path>
// while still printing markdown to stdout. Absent flag means no
// download; image refs then use absolute Confluence URLs in standard
// mode or ![[filename]] wikilinks in Obsidian mode.
var getCmd = &cobra.Command{
	Use:   "get <page>",
	Short: "Fetch a single Confluence page",
	Long: `Fetch a single Confluence page by ID, URL, or SPACEKEY:Title shorthand.

The argument is resolved to a page ID via the same rules used elsewhere:
numeric IDs, modern/classic/display/tiny URLs, and SPACEKEY:Page Title
shorthand are all accepted.

By default the body is rendered as markdown with a YAML front-matter
header. Pass --raw to print the Confluence storage-format XHTML verbatim
(no front-matter — the XHTML is meant to be consumed programmatically),
or --json for the full page struct as JSON (which includes both the
storage body and all metadata). --json takes precedence over --raw.

Pass --attachments <path> to download each attachment to <path> while
still printing markdown to stdout. In Obsidian mode (obsidian_wikilinks
config) image refs always render as ![[filename]]. In standard mode
with --attachments, image refs point at files under <path> relative to
the current directory; without --attachments, image refs use absolute
Confluence download URLs.`,
	Args: cobra.ExactArgs(1),
	RunE: runGet,
}

func runGet(cmd *cobra.Command, args []string) error {
	raw, _ := cmd.Flags().GetBool("raw")
	attachmentsFlag, _ := cmd.Flags().GetString("attachments")

	id, err := confluenceClient.ResolvePageID(args[0])
	if err != nil {
		return err
	}

	page, err := confluenceClient.GetPage(id)
	if err != nil {
		return err
	}

	out := cmd.OutOrStdout()

	// --json wins over everything else. The struct already contains
	// body + metadata, so no header is emitted.
	if jsonOutput {
		return output.RenderJSON(page, out)
	}

	if raw {
		// Print storage-format XHTML verbatim. No front-matter.
		_, err := fmt.Fprintln(out, page.Body.Storage.Value)
		return err
	}

	updated := page.Version.CreatedAt
	if updated.IsZero() {
		updated = page.CreatedAt
	}
	author := page.Version.AuthorID
	if author == "" {
		author = page.AuthorID
	}
	pageURL := fmt.Sprintf("%s/spaces/%s/pages/%s", confluenceClient.BaseURL(), page.SpaceKey, page.ID)
	if err := writeFrontMatter(out, frontMatter{
		Title:   page.Title,
		Space:   page.SpaceKey,
		ID:      page.ID,
		URL:     pageURL,
		Updated: updated.Format(time.RFC3339),
		Author:  author,
		Labels:  page.Labels,
	}); err != nil {
		return err
	}

	// Markdown rendering.
	//
	// ObsidianWikilinks is pulled from config so yaml/env toggles
	// apply. In that mode AttachmentPath is unused because the image
	// renderer emits ![[filename]] directly from the storage walker.
	//
	// In standard mode, AttachmentPath depends on --attachments:
	//   - absent: use absolute Confluence download URLs so the
	//     rendered markdown remains usable without a companion
	//     attachments directory.
	//   - present: download each attachment now and return a path
	//     relative to the markdown (i.e. to CWD, since `get` writes
	//     to stdout — the user can redirect to a file in CWD), or
	//     an absolute path when --attachments points somewhere that
	//     is not reachable via a non-upward relative path.
	opts := storage.Options{
		ObsidianWikilinks: confluenceConfig.ObsidianWikilinks,
	}
	if !opts.ObsidianWikilinks {
		if attachmentsFlag == "" {
			opts.AttachmentPath = buildAbsoluteAttachmentResolver(page.ID)
		} else {
			absAttachDir, err := filepath.Abs(attachmentsFlag)
			if err != nil {
				return fmt.Errorf("resolving attachments dir: %w", err)
			}
			cwd, err := os.Getwd()
			if err != nil {
				return fmt.Errorf("resolving working dir: %w", err)
			}
			opts.AttachmentPath = func(filename string) string {
				return attachmentRefPath(cwd, absAttachDir, filename)
			}
		}
	}
	if attachmentsFlag != "" {
		if err := downloadAttachmentsTo(id, attachmentsFlag); err != nil {
			return err
		}
	}
	text, err := storage.ToMarkdown(page.Body.Storage.Value, opts)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintln(out, text)
	return err
}

// buildAbsoluteAttachmentResolver returns an AttachmentPath resolver
// that maps a filename to an absolute Confluence download URL:
//
//	<baseURL>/download/attachments/<pageID>/<urlescaped-filename>
//
// The URL is the standard Confluence download endpoint; it is the same
// shape as what _links.download returns for attachments on a page, so
// pasting this link into a browser (while logged into Confluence)
// fetches the file directly. Filenames are URL-escaped so spaces and
// unicode characters produce a valid URL.
func buildAbsoluteAttachmentResolver(pageID string) func(string) string {
	base := confluenceClient.BaseURL()
	return func(filename string) string {
		return fmt.Sprintf("%s/download/attachments/%s/%s", base, pageID, urlEscapePath(filename))
	}
}

// urlEscapePath is a minimal path-segment encoder that keeps common
// filename characters readable while escaping spaces and non-ASCII.
// Going through net/url.PathEscape would also escape '/'; we keep it
// as-is in case a filename genuinely contains one. In practice this is
// rare — Confluence attachment titles avoid slashes.
func urlEscapePath(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch {
		case r == ' ':
			b.WriteString("%20")
		case r < 0x80 && (r == '-' || r == '_' || r == '.' || r == '/' ||
			(r >= '0' && r <= '9') ||
			(r >= 'A' && r <= 'Z') ||
			(r >= 'a' && r <= 'z')):
			b.WriteRune(r)
		default:
			// Encode each UTF-8 byte of r. strings.Builder doesn't
			// expose a rune-to-bytes helper, so route through a
			// short buffer.
			var buf [4]byte
			n := copy(buf[:], string(r))
			for i := 0; i < n; i++ {
				fmt.Fprintf(&b, "%%%02X", buf[i])
			}
		}
	}
	return b.String()
}

// downloadAttachmentsTo lists the page's attachments and streams each
// into dir. Creates dir if it doesn't exist. Used by `get
// --attachments`; save has its own variant that wires into runSave's
// counter logic.
func downloadAttachmentsTo(pageID, dir string) error {
	attachments, err := confluenceClient.ListAttachments(pageID)
	if err != nil {
		return fmt.Errorf("listing attachments: %w", err)
	}
	if len(attachments) == 0 {
		return nil
	}
	absDir, err := filepath.Abs(dir)
	if err != nil {
		return fmt.Errorf("resolving attachments dir: %w", err)
	}
	if err := os.MkdirAll(absDir, 0o755); err != nil {
		return fmt.Errorf("creating %s: %w", absDir, err)
	}
	for _, a := range attachments {
		if err := downloadAttachmentToDir(absDir, a); err != nil {
			return err
		}
	}
	return nil
}

// frontMatter carries the fields rendered into the YAML header.
type frontMatter struct {
	Title   string
	Space   string
	ID      string
	URL     string
	Updated string
	Author  string
	Labels  []string
}

// writeFrontMatter emits a YAML front-matter block terminated by a blank
// line. Scalar fields are rendered with double-quote escaping so titles
// containing colons or quotes round-trip unambiguously; Labels uses the
// flow-sequence form (`[a, b, c]`) to match the agreed-upon output style.
func writeFrontMatter(w io.Writer, fm frontMatter) error {
	var b strings.Builder
	b.WriteString("---\n")
	b.WriteString("title: " + yamlQuote(fm.Title) + "\n")
	b.WriteString("space: " + yamlQuote(fm.Space) + "\n")
	b.WriteString("id: " + yamlQuote(fm.ID) + "\n")
	b.WriteString("url: " + yamlQuote(fm.URL) + "\n")
	b.WriteString("updated: " + yamlQuote(fm.Updated) + "\n")
	b.WriteString("author: " + yamlQuote(fm.Author) + "\n")
	b.WriteString("labels: " + yamlLabels(fm.Labels) + "\n")
	b.WriteString("---\n\n")
	_, err := io.WriteString(w, b.String())
	return err
}

// yamlQuote returns a YAML double-quoted scalar. Backslashes and double
// quotes inside are backslash-escaped; everything else passes through.
// Plain scalars are avoided entirely because page titles legitimately
// contain colons, brackets, and leading-special characters that would
// otherwise require per-value escaping heuristics.
func yamlQuote(s string) string {
	var b strings.Builder
	b.WriteByte('"')
	for _, r := range s {
		switch r {
		case '\\':
			b.WriteString(`\\`)
		case '"':
			b.WriteString(`\"`)
		case '\n':
			b.WriteString(`\n`)
		case '\r':
			b.WriteString(`\r`)
		case '\t':
			b.WriteString(`\t`)
		default:
			b.WriteRune(r)
		}
	}
	b.WriteByte('"')
	return b.String()
}

// yamlLabels renders a []string as a YAML flow sequence. Empty input
// becomes "[]"; otherwise each label is double-quoted and comma-space
// separated: `["a", "b", "c"]`.
func yamlLabels(labels []string) string {
	if len(labels) == 0 {
		return "[]"
	}
	parts := make([]string, len(labels))
	for i, l := range labels {
		parts[i] = yamlQuote(l)
	}
	return "[" + strings.Join(parts, ", ") + "]"
}

func init() {
	getCmd.Flags().Bool("raw", false, "Print the storage-format XHTML body verbatim (overridden by --json)")
	getCmd.Flags().String("attachments", "", "Download attachments into <path> and rewrite image refs accordingly")
	rootCmd.AddCommand(getCmd)
}
