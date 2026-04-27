// Package storage converts Confluence storage format (an XHTML dialect with
// XML declarations, CDATA sections, ri: references, and ac: macro tags) into
// Markdown suitable for terminal review.
package storage

import (
	"regexp"
	"strings"
)

var (
	xmlDeclRE = regexp.MustCompile(`(?i)<\?xml[^>]*\?>`)
	// cdataRE is non-greedy so it matches up to the FIRST ]]>. Confluence
	// storage format does not nest CDATA sections, so this is safe in
	// practice; input like <![CDATA[<![CDATA[inner]]>]]> would leave a
	// trailing ]]> that callers would see as literal text.
	cdataRE = regexp.MustCompile(`(?s)<!\[CDATA\[(.*?)\]\]>`)
	// riVoidRE matches self-closing <ri:something ... /> elements. The
	// golang.org/x/net/html parser is an HTML5 parser and does not honor
	// XHTML-style self-closing on non-void tags (Confluence's ri:page,
	// ri:attachment, ri:user are all unknown to the HTML spec), so without
	// rewriting them to an explicit open+close pair the parser treats them
	// as open tags and nests subsequent siblings inside. That in turn
	// breaks <ac:link>'s plain-text-link-body sibling lookup.
	//
	// The capture group is the tag name (including the "ri:" prefix) so
	// the replacement can emit a matching close tag.
	riVoidRE = regexp.MustCompile(`<(ri:[a-zA-Z-]+)([^>]*?)/>`)
)

// Preprocess strips XML declarations, unwraps CDATA sections, and rewrites
// XHTML self-closing ri:* tags into open+close pairs so standard HTML
// parsers (such as golang.org/x/net/html, used by html-to-markdown) can
// handle Confluence storage format. CDATA content is HTML-escaped during
// unwrapping so characters like < and & do not confuse downstream parsers.
func Preprocess(s string) string {
	s = xmlDeclRE.ReplaceAllString(s, "")
	s = cdataRE.ReplaceAllStringFunc(s, func(m string) string {
		inner := cdataRE.FindStringSubmatch(m)[1]
		// Escape & first so we do not double-escape the & we introduce
		// when escaping <.
		inner = strings.ReplaceAll(inner, "&", "&amp;")
		inner = strings.ReplaceAll(inner, "<", "&lt;")
		return inner
	})
	s = riVoidRE.ReplaceAllString(s, `<$1$2></$1>`)
	return s
}
