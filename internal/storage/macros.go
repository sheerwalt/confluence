package storage

import (
	"fmt"
	"io"
	"strings"

	"github.com/JohannesKaufmann/html-to-markdown/v2/converter"
	"golang.org/x/net/html"
)

// macroPlugin registers render rules for Confluence's ac:structured-macro
// elements and their surrounding tag types. It is registered in ToMarkdown
// via converter.WithPlugins alongside the stock commonmark/table plugins.
//
// Library API used (discovered under
// github.com/JohannesKaufmann/html-to-markdown/v2@v2.5.0):
//
//   - converter.Plugin is an interface with Name() string and
//     Init(c *converter.Converter) error. Init is where you register
//     rule callbacks on the converter's Register field.
//   - c.Register.Renderer(fn, priority) adds a HandleRenderFunc that is
//     consulted for every element. The function returns RenderSuccess to
//     claim the node or RenderTryNext to defer to lower-priority handlers.
//   - c.Register.TagType(name, TagTypeBlock|Inline|Remove, priority) teaches
//     the library how to spacing-wise treat an unknown tag. Confluence
//     namespaced tags (ac:structured-macro, ac:parameter, ac:plain-text-body,
//     ac:rich-text-body) are unknown to the default dom tables; without
//     a TagType they are treated as neither block nor inline and spacing
//     can be wrong.
//   - The HandleRenderFunc receives a converter.Writer and a *html.Node.
//     ctx.RenderChildNodes(ctx, w, n) recurses into children so that nested
//     markup (bold, links, etc.) inside a macro's rich-text body still
//     gets converted.
//
// A working reference is plugin/strikethrough/strikethrough.go in the library
// source tree.
type macroPlugin struct {
	opts Options
}

// newMacroPlugin returns a converter.Plugin that renders Confluence
// macros. It is called from ToMarkdown.
func newMacroPlugin(opts Options) converter.Plugin {
	return &macroPlugin{opts: opts}
}

func (p *macroPlugin) Name() string { return "confluence-macros" }

func (p *macroPlugin) Init(c *converter.Converter) error {
	// Teach the library how Confluence's namespaced tags fit into its
	// block/inline model. Without this the converter's whitespace logic
	// around these tags is unpredictable.
	//
	// Note: ac:structured-macro is registered as *inline* because many
	// macros (status, jira) are authored mid-paragraph. The macro renderer
	// itself decides whether to emit a block (code, info/note/warning/tip)
	// or inline (status, jira) output. Marking the tag as block would make
	// the library's whitespace/newline logic strip the spaces on either
	// side of inline macros.
	c.Register.TagType("ac:structured-macro", converter.TagTypeInline, converter.PriorityStandard)
	c.Register.TagType("ac:parameter", converter.TagTypeInline, converter.PriorityStandard)
	c.Register.TagType("ac:plain-text-body", converter.TagTypeInline, converter.PriorityStandard)
	c.Register.TagType("ac:rich-text-body", converter.TagTypeBlock, converter.PriorityStandard)

	// Before the base plugin's whitespace-collapse pass runs (it is a
	// PreRenderer at PriorityLate), grab the verbatim text out of every
	// <ac:plain-text-body> and stash it on the parent macro as an
	// attribute. Otherwise newlines inside a code-macro body get
	// collapsed to spaces and the fenced block ends up one long line.
	c.Register.PreRenderer(preservePlainTextBodies, converter.PriorityEarly)

	c.Register.Renderer(func(ctx converter.Context, w converter.Writer, n *html.Node) converter.RenderStatus {
		if n.Type != html.ElementNode {
			return converter.RenderTryNext
		}
		switch n.Data {
		case "ac:structured-macro":
			return p.renderMacro(ctx, w, n)
		case "ac:parameter", "ac:plain-text-body", "ac:rich-text-body":
			// These are structural children of ac:structured-macro.
			// The macro renderer pulls them out directly; if one
			// appears orphaned, swallow it so it does not produce
			// stray text in the output.
			return converter.RenderSuccess
		}
		return converter.RenderTryNext
	}, converter.PriorityStandard)

	return nil
}

// renderMacro dispatches on the macro's ac:name attribute. Unknown macros
// emit a visible [macro: NAME] placeholder so future gaps are obvious.
func (p *macroPlugin) renderMacro(ctx converter.Context, w converter.Writer, n *html.Node) converter.RenderStatus {
	name := attrNS(n, "ac", "name")
	if name == "" {
		return converter.RenderSuccess
	}

	switch name {
	case "code":
		p.renderCodeMacro(ctx, w, n)
	case "info":
		p.renderAdmonition(ctx, w, n, "Info")
	case "note":
		p.renderAdmonition(ctx, w, n, "Note")
	case "warning":
		p.renderAdmonition(ctx, w, n, "Warning")
	case "tip":
		p.renderAdmonition(ctx, w, n, "Tip")
	case "status":
		p.renderStatusMacro(w, n)
	case "jira":
		p.renderJiraMacro(w, n)
	case "expand":
		p.renderExpandMacro(ctx, w, n)
	default:
		fmt.Fprintf(w, "[macro: %s]", name)
	}

	return converter.RenderSuccess
}

// renderCodeMacro emits a fenced code block. The language comes from the
// <ac:parameter ac:name="language"> child and the body from the
// <ac:plain-text-body> child. Both are optional.
func (p *macroPlugin) renderCodeMacro(ctx converter.Context, w converter.Writer, n *html.Node) {
	language := macroParam(n, "language")
	body := plainTextBody(n)
	body = strings.TrimRight(body, "\n")

	w.WriteString("```")
	w.WriteString(language)
	w.WriteByte('\n')
	w.WriteString(body)
	w.WriteByte('\n')
	w.WriteString("```")
}

// renderAdmonition renders info/note/warning/tip macros as a single-line
// blockquote: "> **Label:** body". Nested inline markup inside the body is
// preserved by recursing via ctx.RenderChildNodes on the rich-text body.
func (p *macroPlugin) renderAdmonition(ctx converter.Context, w converter.Writer, n *html.Node, label string) {
	body := richTextBody(ctx, n)
	body = collapseBlockquoteBody(body)

	fmt.Fprintf(w, "> **%s:** %s", label, body)
}

// renderStatusMacro renders an inline [TITLE] tag. The title parameter is
// upper-cased to match Confluence's visual status-lozenge convention.
func (p *macroPlugin) renderStatusMacro(w converter.Writer, n *html.Node) {
	title := macroParam(n, "title")
	fmt.Fprintf(w, "[%s]", strings.ToUpper(strings.TrimSpace(title)))
}

// renderJiraMacro renders a Jira issue reference. If Options.JiraBaseURL is
// configured, the output is a markdown link [KEY](BASE/browse/KEY). Otherwise
// it falls back to a visible placeholder [JIRA: KEY].
func (p *macroPlugin) renderJiraMacro(w converter.Writer, n *html.Node) {
	key := macroParam(n, "key")
	if p.opts.JiraBaseURL != "" {
		base := strings.TrimRight(p.opts.JiraBaseURL, "/")
		fmt.Fprintf(w, "[%s](%s/browse/%s)", key, base, key)
		return
	}
	fmt.Fprintf(w, "[JIRA: %s]", key)
}

// renderExpandMacro flattens the macro's rich-text body into the output
// with no collapse affordance. Terminal markdown has no native fold, so
// showing the content unconditionally is the most useful thing we can do.
func (p *macroPlugin) renderExpandMacro(ctx converter.Context, w converter.Writer, n *html.Node) {
	body := richTextBody(ctx, n)
	w.WriteString(strings.TrimSpace(body))
}

// - - - helper functions - - -

// attrNS returns the value of a namespaced attribute such as ac:name.
// golang.org/x/net/html keeps the full "ac:name" string as the attribute
// Key (not split into Namespace + Key), so we match on the combined form.
func attrNS(n *html.Node, ns, local string) string {
	full := ns + ":" + local
	for _, a := range n.Attr {
		if a.Key == full {
			return a.Val
		}
	}
	return ""
}

// macroParam reads <ac:parameter ac:name="paramName">TEXT</ac:parameter>
// from the immediate children of a macro node.
func macroParam(macro *html.Node, paramName string) string {
	for c := macro.FirstChild; c != nil; c = c.NextSibling {
		if c.Type != html.ElementNode || c.Data != "ac:parameter" {
			continue
		}
		if attrNS(c, "ac", "name") != paramName {
			continue
		}
		return textContent(c)
	}
	return ""
}

// plainTextBody returns the unescaped text inside the first
// <ac:plain-text-body> child of a macro. Newlines are preserved because
// preservePlainTextBodies (a PreRenderer) has stashed the raw body text
// on the macro node itself before the base plugin's whitespace-collapse
// pass could destroy the formatting.
func plainTextBody(macro *html.Node) string {
	for _, a := range macro.Attr {
		if a.Key == internalAttrPlainTextBody {
			return a.Val
		}
	}
	// Fallback for macros that were somehow not caught by
	// preservePlainTextBodies (for example, a callsite that bypasses
	// ToMarkdown).
	for c := macro.FirstChild; c != nil; c = c.NextSibling {
		if c.Type == html.ElementNode && c.Data == "ac:plain-text-body" {
			return textContent(c)
		}
	}
	return ""
}

// internalAttrPlainTextBody is an attribute key we stash on
// ac:structured-macro nodes in a PreRenderer so that the raw text of
// ac:plain-text-body (including newlines) survives the library's
// whitespace collapse. It is prefixed with "data-" purely to avoid
// accidental collision with any real Confluence attribute.
const internalAttrPlainTextBody = "data-confluence-plain-text-body"

// preservePlainTextBodies walks the document tree before the whitespace
// collapse runs. For every <ac:structured-macro> that has an
// <ac:plain-text-body> child, it copies the child's raw text onto the
// macro as an attribute, then removes the child node entirely so
// collapse cannot mangle it.
func preservePlainTextBodies(ctx converter.Context, doc *html.Node) {
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.ElementNode && n.Data == "ac:structured-macro" {
			var ptb *html.Node
			for c := n.FirstChild; c != nil; c = c.NextSibling {
				if c.Type == html.ElementNode && c.Data == "ac:plain-text-body" {
					ptb = c
					break
				}
			}
			if ptb != nil {
				text := textContent(ptb)
				n.Attr = append(n.Attr, html.Attribute{
					Key: internalAttrPlainTextBody,
					Val: text,
				})
				n.RemoveChild(ptb)
			}
		}
		// Collect children first so RemoveChild inside recursion does
		// not invalidate sibling iteration.
		var children []*html.Node
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			children = append(children, c)
		}
		for _, c := range children {
			walk(c)
		}
	}
	walk(doc)
}

// richTextBody renders the first <ac:rich-text-body> child of a macro as
// markdown, delegating to the converter so nested markup (bold, links,
// lists, etc.) is preserved. If the macro has no rich-text-body (for
// example an info macro authored inline) all non-parameter children are
// rendered instead.
func richTextBody(ctx converter.Context, macro *html.Node) string {
	var sb strings.Builder
	for c := macro.FirstChild; c != nil; c = c.NextSibling {
		if c.Type == html.ElementNode && c.Data == "ac:rich-text-body" {
			ctx.RenderChildNodes(ctx, writerAdapter{&sb}, c)
			return strings.TrimSpace(sb.String())
		}
	}
	// Fallback: some pages embed body content directly inside the macro
	// without an explicit rich-text-body wrapper.
	for c := macro.FirstChild; c != nil; c = c.NextSibling {
		if c.Type == html.ElementNode && c.Data == "ac:parameter" {
			continue
		}
		ctx.RenderNodes(ctx, writerAdapter{&sb}, c)
	}
	return strings.TrimSpace(sb.String())
}

// textContent returns the concatenated text of all descendant text nodes.
func textContent(n *html.Node) string {
	var sb strings.Builder
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.TextNode {
			sb.WriteString(n.Data)
			return
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(n)
	return sb.String()
}

// collapseBlockquoteBody flattens multi-line body content onto a single
// line so the "> **Label:** ..." blockquote stays a single logical line.
// Internal newlines are replaced with a space; runs of whitespace are then
// collapsed.
func collapseBlockquoteBody(s string) string {
	s = strings.ReplaceAll(s, "\n", " ")
	// Collapse runs of whitespace so "a  b" -> "a b".
	fields := strings.Fields(s)
	return strings.Join(fields, " ")
}

// writerAdapter bridges strings.Builder (which satisfies io.Writer but not
// the library's converter.Writer interface) to converter.Writer.
type writerAdapter struct {
	sb *strings.Builder
}

var _ converter.Writer = writerAdapter{}

func (w writerAdapter) Write(p []byte) (int, error)       { return w.sb.Write(p) }
func (w writerAdapter) WriteByte(c byte) error            { return w.sb.WriteByte(c) }
func (w writerAdapter) WriteRune(r rune) (int, error)     { return w.sb.WriteRune(r) }
func (w writerAdapter) WriteString(s string) (int, error) { return w.sb.WriteString(s) }

// Compile-time check that writerAdapter also satisfies io.Writer so tests
// and helpers can pass it to functions expecting the standard interface.
var _ io.Writer = writerAdapter{}
