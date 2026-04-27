package cmd

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"
)

const manPage = `.TH CONFLUENCE 1 "April 2026" "confluence CLI" "User Commands"
.SH NAME
confluence \- read-only CLI for querying Confluence Cloud
.SH SYNOPSIS
.B confluence
.I command
.RI [ flags ]
.SH DESCRIPTION
A read-only command-line tool for querying Confluence Cloud, built to
support architectural content review. Provides fast access to spaces,
pages, search, and page content from the terminal.
.PP
All API calls are HTTP GET requests. This tool cannot create, modify,
or delete anything in Confluence.
.SH CONFIGURATION
Credentials can be set via environment variables or a config file.
Environment variables take precedence.
.SS Environment Variables
.TP
.B CONFLUENCE_BASE_URL
Confluence Cloud base URL, including the /wiki suffix
(e.g., https://yourcompany.atlassian.net/wiki)
.TP
.B CONFLUENCE_EMAIL
Email address associated with your Atlassian account
.TP
.B CONFLUENCE_API_TOKEN
API token generated at
https://id.atlassian.com/manage-profile/security/api-tokens
.TP
.B CONFLUENCE_OBSIDIAN_WIKILINKS
Set to "1", "true", or "yes" to emit Obsidian-style wikilinks
([[Page Title]]) and attachment embeds (![[file.png]]) in markdown
output. Any other value disables the mode. Env always wins over the
yaml equivalent.
.SS Config File
.B ~/.confluence/config.yaml
.PP
.nf
base_url: https://yourcompany.atlassian.net/wiki
email: you@example.com
api_token: your-token
obsidian_wikilinks: true
.fi
.TP
.B obsidian_wikilinks
(optional) When true, makes markdown output use Obsidian wikilinks for
cross-page references and attachment embeds. Overridden by
CONFLUENCE_OBSIDIAN_WIKILINKS if set.
.SH GLOBAL FLAGS
.TP
.B \-\-json
Output as JSON instead of human-readable text. Available on all
commands that produce output.
.SH COMMANDS
.SS confluence spaces
List Confluence spaces. By default, personal spaces are excluded.
.PP
.B confluence spaces
.RI [ flags ]
.TP
.B \-\-all
Include personal spaces in the listing.
.TP
.B \-\-sort \fICOLUMN\fR
Sort by a column (e.g., key, name, type).
.TP
.B \-\-reverse
Reverse the sort order.
.TP
.B \-\-columns \fILIST\fR
Comma-separated list of columns to display.
.PP
Examples:
.nf
  confluence spaces
  confluence spaces \-\-all
  confluence spaces \-\-sort name \-\-reverse
.fi
.SS confluence pages
List pages matching filters. Filters combine with AND semantics.
.PP
.B confluence pages
.RI [ flags ]
.TP
.B \-\-space \fIKEY\fR
Filter by space key. Repeatable.
.TP
.B \-\-label \fILABEL\fR
Filter by label. Repeatable.
.TP
.B \-\-parent \fIID\fR
Filter by parent page ID.
.TP
.B \-\-updated-since \fIDATE\fR
Filter by last-updated date (YYYY-MM-DD or relative like "7d").
.TP
.B \-\-author \fINAME\fR
Filter by author display name.
.TP
.B \-\-title-contains \fISUBSTRING\fR
Filter by substring in page title.
.TP
.B \-\-limit \fIN\fR
Maximum number of results to return.
.TP
.B \-\-sort \fICOLUMN\fR
Sort by a column.
.TP
.B \-\-reverse
Reverse the sort order.
.TP
.B \-\-columns \fILIST\fR
Comma-separated list of columns to display.
.PP
Examples:
.nf
  confluence pages \-\-space ENG
  confluence pages \-\-label architecture \-\-updated-since 30d
  confluence pages \-\-space ENG \-\-title-contains "RFC"
.fi
.SS confluence search
Run a raw CQL (Confluence Query Language) search.
.PP
.B confluence search
.I CQL
.RI [ flags ]
.TP
.B \-\-limit \fIN\fR
Maximum number of results to return.
.PP
Examples:
.nf
  confluence search 'type = page AND space = ENG'
  confluence search 'label = "architecture" AND lastModified > now("-7d")'
.fi
.SS confluence get
Fetch a single page by ID or URL. Renders the page body as markdown
with a YAML front-matter header by default.
.PP
.B confluence get
.I ID-OR-URL
.RI [ flags ]
.TP
.B \-\-raw
Print the raw storage-format XHTML verbatim. No front-matter header
is emitted because the XHTML is meant to be consumed programmatically.
.TP
.B \-\-attachments \fIPATH\fR
Download each attachment into \fIPATH\fR and rewrite image refs in
the markdown body accordingly. Without this flag, image refs use
absolute Confluence download URLs (standard mode) or
![[filename]] wikilinks (Obsidian mode).
.PP
Examples:
.nf
  confluence get 123456789
  confluence get https://yourcompany.atlassian.net/wiki/spaces/ENG/pages/123456789
  confluence get 123456789 \-\-raw
  confluence get 123456789 \-\-attachments ./images
.fi
.SS confluence save
Save a page and its attachments into a directory. Files are written
flat under the target — there is no per-page subdirectory.
.PP
.B confluence save
.I ID-OR-URL
.I DIR
.RI [ flags ]
.PP
Files written by default:
.nf
  <DIR>/<Title>.md              markdown + YAML front-matter
  <DIR>/attachments/*           one file per attachment
.fi
.PP
With \fB\-\-preserve-source\fR, two additional files are written for
archival or re-conversion:
.nf
  <DIR>/<Title>.xhtml           raw storage-format XHTML
  <DIR>/<Title>.metadata.json   full page struct as JSON
.fi
.PP
\fI<Title>\fR is the page title with filesystem-reserved characters
(/ \\ : * ? \" < > |) and control chars stripped, whitespace runs
collapsed, and leading/trailing whitespace and dots trimmed. Empty
sanitized titles fall back to the page ID.
.TP
.B \-\-no-attachments
Skip downloading attachments.
.TP
.B \-\-force
Overwrite \fI<Title>.md\fR if it already exists in the target dir.
.TP
.B \-\-attachments \fIPATH\fR
Write attachments into \fIPATH\fR instead of the default
<DIR>/attachments. Affects the image refs inside <Title>.md: they are
rewritten to a path relative to the markdown file when possible, or
to an absolute path when \fIPATH\fR is outside the target.
.TP
.B \-\-preserve-source
Also save the page's raw XHTML and metadata JSON alongside the
markdown file (for archival or re-conversion). Off by default, so the
vault-friendly layout is just <Title>.md plus attachments.
.PP
Examples:
.nf
  confluence save 123456789 ~/vault/Confluence/
  confluence save 123456789 ./archive \-\-no-attachments
  confluence save 123456789 ./archive \-\-force
  confluence save 123456789 ./archive \-\-attachments ./assets
  confluence save 123456789 ./archive \-\-preserve-source
.fi
.SS confluence man
Generate this man page to a directory (default: ./man/).
.PP
.B confluence man
.RI [ output-dir ]
.SH FILES
.TP
.B ~/.confluence/config.yaml
Configuration file for Confluence credentials.
.SH SAFETY
This tool is read-only. All API calls are HTTP GET requests. It cannot
create, modify, or delete pages, comments, labels, or any other
Confluence content.
.SH SEE ALSO
https://developer.atlassian.com/cloud/confluence/rest/
`

var manCmd = &cobra.Command{
	Use:   "man [output-dir]",
	Short: "Generate man page",
	Args:  cobra.MaximumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		dir := "./man"
		if len(args) > 0 {
			dir = args[0]
		}

		if err := os.MkdirAll(dir, 0755); err != nil {
			return fmt.Errorf("creating output directory: %w", err)
		}

		path := filepath.Join(dir, "confluence.1")
		if err := os.WriteFile(path, []byte(manPage), 0644); err != nil {
			return fmt.Errorf("writing man page: %w", err)
		}

		fmt.Printf("Man page generated at %s\n", path)
		return nil
	},
}

func init() {
	rootCmd.AddCommand(manCmd)
}
