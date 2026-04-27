package storage

import (
	"fmt"
	"strings"

	"github.com/JohannesKaufmann/html-to-markdown/v2/converter"
	"golang.org/x/net/html"
)

// refsPlugin handles Confluence's ri:* references (<ri:page>, <ri:attachment>,
// <ri:user>) wrapped in <ac:link>/<ac:image>, plus <ac:task-list>/<ac:task>
// check lists. It is registered alongside the macro plugin in ToMarkdown.
//
// Design notes:
//
// Links/images are *not* handled by a pure Renderer. Instead this plugin's
// PreRenderer rewrites each <ac:link>/<ac:image> subtree into the equivalent
// plain HTML (<a href="URL">text</a>, <img src="..."/>, or a bare "@name"
// text node for user mentions) so that the library's stock commonmark
// handlers render them. This matters because the library's whitespace-
// collapse pass walks the DOM looking at element and text nodes: an inline
// element that carries no text children (our case: <ac:link> containing
// only a self-closing <ri:page>) causes the collapser to merge the adjacent
// " " from the following sibling text node into the previous text node's
// trailing space, eating the space we need between "[link]" and the
// following word. Rewriting to <a>text</a> gives the collapser real text to
// anchor on and avoids the whitespace-eating behavior.
//
// The exception is the "ri:page with no resolver" fallback. A bracketed
// "[title]" text node would be escaped by commonmark (to "\[title\]") and
// a plain <a>text</a> with no href renders as "[text]()". So the
// PreRenderer tags that particular anchor with attrUnresolvedPageLink and
// our dedicated Renderer emits exactly "[text]" for it, leaving all other
// <a> nodes to commonmark.
//
// Task lists, by contrast, are rendered by a Renderer: they have no native
// HTML analogue, so rewriting them to `<ul>` would lose the checkbox
// semantics and conflict with the commonmark list handler's indentation
// choices. Doing them with a dedicated renderer keeps the output stable.
type refsPlugin struct {
	opts Options
}

// newRefsPlugin returns a converter.Plugin that rewrites ri:* references and
// renders task lists. It is called from ToMarkdown.
func newRefsPlugin(opts Options) converter.Plugin {
	return &refsPlugin{opts: opts}
}

func (p *refsPlugin) Name() string { return "confluence-refs" }

func (p *refsPlugin) Init(c *converter.Converter) error {
	// Register tag types for the task-list family. Tasks are rendered by
	// our custom renderer, but TagType still matters for how the library's
	// whitespace logic treats the surrounding block.
	c.Register.TagType("ac:task-list", converter.TagTypeBlock, converter.PriorityStandard)
	c.Register.TagType("ac:task", converter.TagTypeBlock, converter.PriorityStandard)
	c.Register.TagType("ac:task-id", converter.TagTypeInline, converter.PriorityStandard)
	c.Register.TagType("ac:task-status", converter.TagTypeInline, converter.PriorityStandard)
	c.Register.TagType("ac:task-body", converter.TagTypeInline, converter.PriorityStandard)

	// Rewrite <ac:link>/<ac:image> subtrees into plain HTML before
	// rendering. PriorityEarly so we run before the base plugin's
	// whitespace collapse (PriorityLate) and before commonmark's own
	// pre-render passes.
	c.Register.PreRenderer(p.rewriteRefs, converter.PriorityEarly)

	c.Register.Renderer(func(ctx converter.Context, w converter.Writer, n *html.Node) converter.RenderStatus {
		if n.Type != html.ElementNode {
			return converter.RenderTryNext
		}
		switch n.Data {
		case "a":
			// Handle the "no resolver" flavor of ri:page link
			// that rewriteLink tagged with attrUnresolvedPageLink.
			// Any other anchor is left to commonmark.
			if attrValue(n, attrUnresolvedPageLink) != "" {
				fmt.Fprintf(w, "[%s]", textContent(n))
				return converter.RenderSuccess
			}
			// Obsidian wikilink flavor: rewriteLink tagged the
			// anchor with attrObsidianWikilink when
			// ObsidianWikilinks was enabled. The attribute value
			// is the target title; an override body renders as
			// [[Target|Body]].
			if target := attrValue(n, attrObsidianWikilink); target != "" {
				body := textContent(n)
				if body == "" || body == target {
					fmt.Fprintf(w, "[[%s]]", target)
				} else {
					fmt.Fprintf(w, "[[%s|%s]]", target, body)
				}
				return converter.RenderSuccess
			}
			return converter.RenderTryNext
		case "img":
			// Obsidian embed: rewriteImage tags <img> with
			// attrObsidianEmbed when ObsidianWikilinks was on. The
			// attribute value is the attachment filename.
			if target := attrValue(n, attrObsidianEmbed); target != "" {
				fmt.Fprintf(w, "![[%s]]", target)
				return converter.RenderSuccess
			}
			return converter.RenderTryNext
		case "ac:task-list":
			return p.renderTaskList(ctx, w, n)
		case "ac:task", "ac:task-id", "ac:task-status":
			// Consumed by the task-list renderer; claim silently so
			// children do not leak into the output if someone embeds
			// a task without a surrounding task-list.
			return converter.RenderSuccess
		case "ac:task-body":
			ctx.RenderChildNodes(ctx, w, n)
			return converter.RenderSuccess
		}
		return converter.RenderTryNext
	}, converter.PriorityEarly)

	return nil
}

// rewriteRefs walks the document tree and converts each <ac:link> or
// <ac:image> subtree into its nearest plain-HTML equivalent. This way the
// library's standard commonmark renderer handles the inline markdown output
// and whitespace collapse sees real text children for the anchor element,
// which preserves the spaces that surround it in the source.
func (p *refsPlugin) rewriteRefs(ctx converter.Context, doc *html.Node) {
	var nodes []*html.Node
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.ElementNode && (n.Data == "ac:link" || n.Data == "ac:image") {
			nodes = append(nodes, n)
			return
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(doc)

	for _, n := range nodes {
		switch n.Data {
		case "ac:link":
			p.rewriteLink(n)
		case "ac:image":
			p.rewriteImage(n)
		}
	}
}

// rewriteLink replaces <ac:link> with an <a> node whose href and text
// depend on the ri:* child type and the configured resolvers. For page
// links with no resolver we emit a bare "[title]" text node so there is
// no parenthesized empty URL in the output. User mentions always become
// a text node because markdown has no user-link primitive; attachment
// links become standard <a href="...">filename</a>.
func (p *refsPlugin) rewriteLink(link *html.Node) {
	ri := firstRIChild(link)
	if ri == nil {
		return
	}
	parent := link.Parent
	if parent == nil {
		return
	}
	switch ri.Data {
	case "ri:page":
		spaceKey := attrNS(ri, "ri", "space-key")
		title := attrNS(ri, "ri", "content-title")
		text := linkBodyText(link)
		if text == "" {
			text = title
		}
		replacement := newElement("a")
		switch {
		case p.opts.ObsidianWikilinks:
			// Obsidian wikilink. Tag the anchor with the target
			// title; the renderer emits [[Title]] or
			// [[Title|Override]] depending on whether the body
			// text matches the title.
			replacement.Attr = []html.Attribute{{Key: attrObsidianWikilink, Val: title}}
		case p.opts.PageURLFor == nil:
			// No resolver. Tag the anchor so our own renderer
			// recognizes it and emits "[title]" (brackets only, no
			// empty parens). Inserting a "[title]" text node would
			// be simpler but commonmark escapes `[` to `\[` in raw
			// text content, which we do not want.
			replacement.Attr = []html.Attribute{{Key: attrUnresolvedPageLink, Val: "1"}}
		default:
			replacement.Attr = []html.Attribute{{Key: "href", Val: p.opts.PageURLFor(spaceKey, title)}}
		}
		replacement.AppendChild(&html.Node{Type: html.TextNode, Data: text})
		parent.InsertBefore(replacement, link)
		parent.RemoveChild(link)
	case "ri:user":
		accountID := attrNS(ri, "ri", "account-id")
		name := accountID
		if p.opts.UserDisplayName != nil {
			name = p.opts.UserDisplayName(accountID)
		}
		text := &html.Node{Type: html.TextNode, Data: "@" + name}
		parent.InsertBefore(text, link)
		parent.RemoveChild(link)
	case "ri:attachment":
		filename := attrNS(ri, "ri", "filename")
		text := linkBodyText(link)
		if text == "" {
			text = filename
		}
		target := filename
		if p.opts.AttachmentPath != nil {
			target = p.opts.AttachmentPath(filename)
		}
		a := newElement("a")
		a.Attr = []html.Attribute{{Key: "href", Val: target}}
		a.AppendChild(&html.Node{Type: html.TextNode, Data: text})
		parent.InsertBefore(a, link)
		parent.RemoveChild(link)
	}
}

// rewriteImage replaces <ac:image><ri:attachment .../></ac:image> with an
// <img src="..."/> node. Alt text is left empty because ac:image rarely
// carries authored alternative text in practice.
func (p *refsPlugin) rewriteImage(img *html.Node) {
	ri := firstRIChild(img)
	if ri == nil || ri.Data != "ri:attachment" {
		return
	}
	parent := img.Parent
	if parent == nil {
		return
	}
	filename := attrNS(ri, "ri", "filename")
	replacement := newElement("img")
	if p.opts.ObsidianWikilinks {
		// Obsidian embed. Tag the <img> so our renderer emits
		// ![[filename]] — vault-wide lookup handles pathing.
		replacement.Attr = []html.Attribute{{Key: attrObsidianEmbed, Val: filename}}
		parent.InsertBefore(replacement, img)
		parent.RemoveChild(img)
		return
	}
	target := filename
	if p.opts.AttachmentPath != nil {
		target = p.opts.AttachmentPath(filename)
	}
	replacement.Attr = []html.Attribute{
		{Key: "src", Val: target},
		{Key: "alt", Val: ""},
	}
	parent.InsertBefore(replacement, img)
	parent.RemoveChild(img)
}

// newElement returns a minimally-configured html.Node that will be rendered
// as a standard HTML element. Setting DataAtom is unnecessary for the render
// pipeline we use; it walks on Type+Data.
func newElement(tag string) *html.Node {
	return &html.Node{Type: html.ElementNode, Data: tag}
}

// attrUnresolvedPageLink marks an <a> node that was synthesized from
// <ac:link><ri:page .../></ac:link> when Options.PageURLFor was nil. The
// renderer emits these as "[text]" rather than letting commonmark render
// them as "[text]()".
const attrUnresolvedPageLink = "data-confluence-unresolved-page-link"

// attrObsidianWikilink marks an <a> node that should render as an
// Obsidian wikilink ([[Title]] or [[Title|Override]]). The value stored
// in the attribute is the wikilink target (page title).
const attrObsidianWikilink = "data-confluence-obsidian-wikilink"

// attrObsidianEmbed marks an <img> node that should render as an
// Obsidian embed (![[filename]]). The value is the attachment filename.
const attrObsidianEmbed = "data-confluence-obsidian-embed"

// attrValue returns the value of a plain (non-namespaced) attribute, or
// "" if not present. Use attrNS for namespaced lookups like ri:*.
func attrValue(n *html.Node, key string) string {
	for _, a := range n.Attr {
		if a.Key == key {
			return a.Val
		}
	}
	return ""
}

// renderTaskList walks <ac:task> children in order and emits one
// "- [ ] body" or "- [x] body" line per task.
func (p *refsPlugin) renderTaskList(ctx converter.Context, w converter.Writer, n *html.Node) converter.RenderStatus {
	first := true
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if c.Type != html.ElementNode || c.Data != "ac:task" {
			continue
		}
		if !first {
			w.WriteByte('\n')
		}
		first = false
		marker := "[ ]"
		if taskStatus(c) == "complete" {
			marker = "[x]"
		}
		body := taskBodyMarkdown(ctx, c)
		fmt.Fprintf(w, "- %s %s", marker, body)
	}
	return converter.RenderSuccess
}

// taskStatus returns the text content of the first <ac:task-status> child
// of a task node. Confluence writes either "complete" or "incomplete"; any
// other value is treated as incomplete by the caller.
func taskStatus(task *html.Node) string {
	for c := task.FirstChild; c != nil; c = c.NextSibling {
		if c.Type == html.ElementNode && c.Data == "ac:task-status" {
			return strings.TrimSpace(textContent(c))
		}
	}
	return ""
}

// taskBodyMarkdown renders the <ac:task-body> child via the converter so
// nested markup (bold, links, ri:user mentions) is preserved. Line breaks
// inside a body are collapsed to spaces so the task stays a single list
// item line.
func taskBodyMarkdown(ctx converter.Context, task *html.Node) string {
	for c := task.FirstChild; c != nil; c = c.NextSibling {
		if c.Type != html.ElementNode || c.Data != "ac:task-body" {
			continue
		}
		var sb strings.Builder
		ctx.RenderChildNodes(ctx, writerAdapter{&sb}, c)
		return collapseBlockquoteBody(sb.String())
	}
	return ""
}

// firstRIChild returns the first ri:* element child of n, or nil if none.
func firstRIChild(n *html.Node) *html.Node {
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if c.Type != html.ElementNode {
			continue
		}
		if strings.HasPrefix(c.Data, "ri:") {
			return c
		}
	}
	return nil
}

// linkBodyText returns the text of the first <ac:plain-text-link-body> or
// <ac:link-body> child of an <ac:link> node, or "" if neither is present.
// The preprocess step converts CDATA to escaped text, so plain textContent
// is sufficient.
func linkBodyText(link *html.Node) string {
	for c := link.FirstChild; c != nil; c = c.NextSibling {
		if c.Type != html.ElementNode {
			continue
		}
		if c.Data == "ac:plain-text-link-body" || c.Data == "ac:link-body" {
			return strings.TrimSpace(textContent(c))
		}
	}
	return ""
}
