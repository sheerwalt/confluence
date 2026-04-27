package storage

import (
	"github.com/JohannesKaufmann/html-to-markdown/v2/converter"
	"github.com/JohannesKaufmann/html-to-markdown/v2/plugin/base"
	"github.com/JohannesKaufmann/html-to-markdown/v2/plugin/commonmark"
	"github.com/JohannesKaufmann/html-to-markdown/v2/plugin/table"
)

// Options configures the Confluence-to-Markdown conversion. The public API is
// declared in full now so callers remain stable, but only a subset of fields
// are consumed during T15; macros (T16) and ri:* references (T17) read
// the remaining fields.
type Options struct {
	// PageURLFor resolves a Confluence page reference (by space key and page
	// title, which is what the storage-format <ri:page> element carries) to
	// a viewable URL. It is used by the ri:page rule to link to other pages.
	// If nil, ri:page references render as plain text (T17).
	//
	// T15 originally declared this as func(pageID string) string, but the
	// storage format only exposes space key + content title on <ri:page>, not
	// a page ID. T17 retuned the signature to match what the walker actually
	// has at hand; callers (notably the get command in T23) construct the URL
	// from those two values directly or look up the ID internally before
	// wrapping into this function.
	PageURLFor func(spaceKey, title string) string

	// AttachmentPath resolves an attachment filename to a path the terminal
	// viewer can follow (for example, "attachments/diagram.png"). Consumed
	// by the ri:attachment rule (T17). If nil, the filename is used as-is.
	AttachmentPath func(filename string) string

	// UserDisplayName resolves a Confluence accountID to a human-readable
	// name for ri:user references (T17). If nil, the accountID is used.
	UserDisplayName func(accountID string) string

	// JiraBaseURL is the base URL for the linked Jira instance. The jira
	// macro rule (T16) uses it to render issue keys as inline links.
	JiraBaseURL string

	// ObsidianWikilinks, when true, switches the ri:page and ri:attachment
	// renderers into Obsidian's double-bracket syntax:
	//
	//   <ac:link><ri:page ri:content-title="Foo"/></ac:link>      -> [[Foo]]
	//   <ac:image><ri:attachment ri:filename="a.png"/></ac:image> -> ![[a.png]]
	//
	// When false (the default), those renderers use the standard markdown
	// forms honoring PageURLFor / AttachmentPath as before.
	ObsidianWikilinks bool
}

// ToMarkdown converts Confluence storage-format XHTML to Markdown. It first
// passes the input through Preprocess to strip XML declarations and unwrap
// CDATA, then hands the result to html-to-markdown with the library's default
// CommonMark + table plugins plus our Confluence macro plugin (T16) and
// ri:* reference plugin (T17).
func ToMarkdown(storageXHTML string, opts Options) (string, error) {
	pre := Preprocess(storageXHTML)
	c := converter.NewConverter(
		converter.WithPlugins(
			base.NewBasePlugin(),
			commonmark.NewCommonmarkPlugin(),
			table.NewTablePlugin(),
			newMacroPlugin(opts),
			newRefsPlugin(opts),
		),
	)
	return c.ConvertString(pre)
}
