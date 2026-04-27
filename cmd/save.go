package cmd

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode"

	"github.com/sheerwally/confluence/internal/client"
	"github.com/sheerwally/confluence/internal/storage"
	"github.com/spf13/cobra"
)

// saveCmd writes a Confluence page plus its attachments to a local
// directory, producing an Obsidian-friendly mirror suitable for
// archival, offline review, or direct vault ingestion.
//
// The positional argument is any form ResolvePageID accepts (numeric
// ID, any supported URL shape, SPACEKEY:Title shorthand). The second
// positional argument is the output directory — required, because save
// is explicit about where it writes.
//
// Flags:
//
//   - --no-attachments: skip listing and downloading attachments.
//   - --force: overwrite an existing <Title>.md in the target dir.
//     Without it, existing files are an error.
//   - --attachments <path>: directory to write attachments into. If
//     absent, defaults to "<target>/attachments". Relative paths are
//     resolved against the current working directory.
//   - --preserve-source: also write <Title>.xhtml and
//     <Title>.metadata.json alongside the markdown file. Off by
//     default so the vault-friendly layout is just .md + attachments.
//
// On-disk layout (flat; no per-page subdir):
//
//	<target>/<Title>.md
//	<target>/attachments/*        (or --attachments path)
//
// With --preserve-source, the raw archival bundle is also written:
//
//	<target>/<Title>.xhtml
//	<target>/<Title>.metadata.json
//
// <Title> is the page title run through sanitizeFilename — filesystem-
// reserved characters stripped, runs of whitespace collapsed, leading/
// trailing whitespace and dots trimmed. Unicode letters pass through.
var saveCmd = &cobra.Command{
	Use:   "save <page-id-or-url> <dir>",
	Short: "Save a Confluence page and its attachments into a directory",
	Long: `Save a Confluence page and its attachments into a directory on disk.

The first argument is anything the resolver accepts: a numeric page ID,
a modern/classic/display/tiny URL, or SPACEKEY:Page Title shorthand.
The second argument is the output directory — files are written
directly into it with no per-page subdirectory.

The output directory will contain:

  <Title>.md            the body converted to Markdown with a YAML
                        front-matter header; attachment refs are
                        rewritten to the configured attachments dir
  attachments/          one file per attachment (unless
                        --no-attachments or --attachments overrides
                        the location)

With --preserve-source, two additional files are written alongside the
markdown for archival or re-conversion:

  <Title>.xhtml         the raw Confluence storage-format XHTML body
  <Title>.metadata.json the full page struct (version, author,
                        labels, parent) as pretty-printed JSON

<Title> is sanitized: filesystem-reserved characters (/ \ : * ? " < > |
plus control chars) are stripped, whitespace runs collapse to a single
space, and leading/trailing whitespace and dots are trimmed. Empty
sanitized titles fall back to the page ID.

If <Title>.md already exists in the target directory, save errors out
unless --force is passed.`,
	Args: cobra.ExactArgs(2),
	RunE: runSave,
}

func runSave(cmd *cobra.Command, args []string) error {
	noAttachments, _ := cmd.Flags().GetBool("no-attachments")
	force, _ := cmd.Flags().GetBool("force")
	attachmentsFlag, _ := cmd.Flags().GetString("attachments")
	preserveSource, _ := cmd.Flags().GetBool("preserve-source")

	id, err := confluenceClient.ResolvePageID(args[0])
	if err != nil {
		return err
	}

	page, err := confluenceClient.GetPage(id)
	if err != nil {
		return err
	}

	target := args[1]
	if err := os.MkdirAll(target, 0o755); err != nil {
		return fmt.Errorf("creating %s: %w", target, err)
	}

	name := sanitizeFilename(page.Title)
	if name == "" {
		name = page.ID
	}
	mdPath := filepath.Join(target, name+".md")

	if _, err := os.Stat(mdPath); err == nil && !force {
		return fmt.Errorf("%s already exists (use --force to overwrite)", mdPath)
	}

	// Resolve attachments directory. An explicit --attachments path is
	// used verbatim; absent flag means "<target>/attachments". Either
	// way, absAttachDir is the absolute path used for downloading and
	// for relative-path math in the markdown body.
	var attachDir string
	if attachmentsFlag != "" {
		attachDir = attachmentsFlag
	} else {
		attachDir = filepath.Join(target, "attachments")
	}
	absAttachDir, err := filepath.Abs(attachDir)
	if err != nil {
		return fmt.Errorf("resolving attachments dir: %w", err)
	}
	absMDDir, err := filepath.Abs(target)
	if err != nil {
		return fmt.Errorf("resolving target dir: %w", err)
	}

	// Markdown body. AttachmentPath depends on mode:
	//   - Obsidian: leave nil; refs render as ![[filename]] via the
	//     ObsidianWikilinks path in storage.
	//   - Standard: compute a path relative to the markdown file when
	//     possible, falling back to an absolute path if --attachments
	//     points outside the save target.
	mdOpts := storage.Options{
		ObsidianWikilinks: confluenceConfig.ObsidianWikilinks,
	}
	if !mdOpts.ObsidianWikilinks {
		mdOpts.AttachmentPath = func(filename string) string {
			return attachmentRefPath(absMDDir, absAttachDir, filename)
		}
	}
	mdBody, err := storage.ToMarkdown(page.Body.Storage.Value, mdOpts)
	if err != nil {
		return fmt.Errorf("converting body to markdown: %w", err)
	}

	// Front-matter header: same shape as `get` so files pasted into
	// Obsidian surface the metadata in the Properties pane.
	updated := page.Version.CreatedAt
	if updated.IsZero() {
		updated = page.CreatedAt
	}
	author := page.Version.AuthorID
	if author == "" {
		author = page.AuthorID
	}
	pageURL := fmt.Sprintf("%s/spaces/%s/pages/%s", confluenceClient.BaseURL(), page.SpaceKey, page.ID)
	var mdBuf strings.Builder
	if err := writeFrontMatter(&mdBuf, frontMatter{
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
	mdBuf.WriteString(mdBody)
	if !strings.HasSuffix(mdBody, "\n") {
		mdBuf.WriteByte('\n')
	}
	if err := writeFile(mdPath, []byte(mdBuf.String())); err != nil {
		return err
	}

	// Raw storage XHTML and metadata JSON are only written when the
	// caller opts in via --preserve-source. The default output is
	// vault-friendly: just the markdown file and the attachments dir.
	if preserveSource {
		xhtmlPath := filepath.Join(target, name+".xhtml")
		metaPath := filepath.Join(target, name+".metadata.json")

		// Raw storage XHTML — written verbatim, trailing newline for POSIX.
		if err := writeFile(xhtmlPath, []byte(page.Body.Storage.Value+"\n")); err != nil {
			return err
		}

		// metadata.json — full page struct, 2-space indent, trailing newline.
		meta, err := json.MarshalIndent(page, "", "  ")
		if err != nil {
			return fmt.Errorf("encoding metadata: %w", err)
		}
		if err := writeFile(metaPath, append(meta, '\n')); err != nil {
			return err
		}
	}

	// Attachments — skip entirely when --no-attachments is set. This
	// avoids even listing them, saving one API round-trip.
	var downloaded int
	if !noAttachments {
		attachments, err := confluenceClient.ListAttachments(id)
		if err != nil {
			return fmt.Errorf("listing attachments: %w", err)
		}
		if len(attachments) > 0 {
			if err := os.MkdirAll(absAttachDir, 0o755); err != nil {
				return fmt.Errorf("creating %s: %w", absAttachDir, err)
			}
			for _, a := range attachments {
				if err := downloadAttachmentToDir(absAttachDir, a); err != nil {
					return err
				}
				downloaded++
			}
		}
	}

	out := cmd.OutOrStdout()
	if downloaded > 0 {
		_, err = fmt.Fprintf(out, "Saved page %q and %d attachments to %s\n", page.Title, downloaded, target)
	} else {
		_, err = fmt.Fprintf(out, "Saved page %q to %s\n", page.Title, target)
	}
	return err
}

// attachmentRefPath returns the path to write into a markdown image/
// attachment ref. It prefers a path relative to the markdown file's
// directory (forward slashes, stable across OSes), and falls back to
// an absolute path when the attachment dir is not reachable via a
// non-upward relative path — i.e. when --attachments points outside
// the save target.
func attachmentRefPath(absMDDir, absAttachDir, filename string) string {
	rel, err := filepath.Rel(absMDDir, absAttachDir)
	if err != nil {
		return filepath.Join(absAttachDir, filename)
	}
	if strings.HasPrefix(rel, "..") {
		return filepath.Join(absAttachDir, filename)
	}
	return filepath.ToSlash(filepath.Join(rel, filename))
}

// downloadAttachmentToDir streams a single attachment into attachDir,
// using the attachment's title as the filename. A dedicated helper
// keeps the RunE body straight-line and ensures the file handle is
// always closed (including on DownloadAttachment failure).
//
// Attachment titles with the same value collide silently — the later
// write overwrites the earlier. Real-world Confluence pages rarely
// have duplicate attachment titles.
func downloadAttachmentToDir(attachDir string, a client.Attachment) error {
	dest := filepath.Join(attachDir, a.Title)
	f, err := os.Create(dest)
	if err != nil {
		return fmt.Errorf("creating %s: %w", dest, err)
	}
	if err := confluenceClient.DownloadAttachment(a, f); err != nil {
		_ = f.Close()
		return fmt.Errorf("downloading %s: %w", a.Title, err)
	}
	if err := f.Close(); err != nil {
		return fmt.Errorf("closing %s: %w", dest, err)
	}
	return nil
}

// writeFile is a thin wrapper around os.WriteFile that keeps error
// messages consistent across the three metadata/body files.
func writeFile(path string, data []byte) error {
	if err := os.WriteFile(path, data, 0o644); err != nil {
		return fmt.Errorf("writing %s: %w", path, err)
	}
	return nil
}

// sanitizeFilename turns a page title into a safe cross-platform
// filename stem. Rules, applied in order:
//
//  1. Strip filesystem-reserved characters: / \ : * ? " < > | and any
//     Unicode control codepoints (category Cc).
//  2. Collapse runs of whitespace (space, tab, newline, etc.) into a
//     single ASCII space.
//  3. Trim leading/trailing whitespace and dots. Trailing dots in
//     particular are rejected by Windows and generally undesirable.
//
// Returns an empty string if nothing survives the passes — callers are
// expected to fall back to a stable identifier (e.g. the page ID) in
// that case.
//
// Unicode letters, digits, and most punctuation that isn't reserved
// are preserved so non-English titles round-trip cleanly.
func sanitizeFilename(title string) string {
	var b strings.Builder
	b.Grow(len(title))
	prevSpace := false
	for _, r := range title {
		if isReservedFilenameChar(r) {
			continue
		}
		// Whitespace is handled before the control-character strip so
		// \t and \n (which are technically control chars) collapse into
		// a single visible space rather than vanishing entirely.
		if unicode.IsSpace(r) {
			if !prevSpace {
				b.WriteByte(' ')
				prevSpace = true
			}
			continue
		}
		if unicode.IsControl(r) {
			continue
		}
		b.WriteRune(r)
		prevSpace = false
	}
	out := b.String()
	out = strings.TrimFunc(out, func(r rune) bool {
		return unicode.IsSpace(r) || r == '.'
	})
	return out
}

// isReservedFilenameChar returns true for runes that are illegal or
// problematic in filenames on Windows, macOS, or Linux. The set is
// the union of POSIX problem chars and Windows' reserved set.
func isReservedFilenameChar(r rune) bool {
	switch r {
	case '/', '\\', ':', '*', '?', '"', '<', '>', '|':
		return true
	}
	return false
}

func init() {
	saveCmd.Flags().Bool("no-attachments", false, "Skip downloading attachments")
	saveCmd.Flags().Bool("force", false, "Overwrite the markdown file if it already exists")
	saveCmd.Flags().String("attachments", "", "Directory to write attachments into (default: <target>/attachments)")
	saveCmd.Flags().Bool("preserve-source", false, "Also save the page's raw XHTML and metadata JSON alongside the markdown file (for archival or re-conversion)")
	rootCmd.AddCommand(saveCmd)
}
