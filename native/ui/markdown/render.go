package markdown

// Markdown to richtext, one block per top-level node, so a long file lays
// out only the blocks on screen. gioui.org/x/markdown renders a whole source
// to one flat run of spans and drops soft line breaks, gluing the words on
// either side of one.

import (
	"bytes"
	"fmt"
	"image/color"
	"strings"
	"unicode/utf8"

	"gioui.org/font"
	"gioui.org/x/richtext"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	extast "github.com/yuin/goldmark/extension/ast"
	"github.com/yuin/goldmark/text"

	"github.com/lichdotdev/lich/native/ui"
	"github.com/lichdotdev/lich/native/ui/icons"
)

var markdownParser = goldmark.New(goldmark.WithExtensions(extension.Table, extension.Linkify, extension.TaskList)).Parser()

// renderBlocks is renderLook for Markdown inside a screen.
func renderBlocks(th *ui.Theme, src string) []markdownBlock {
	return renderLook(th, src, inlineLook)
}

// renderLook parses src once, so a reference link resolves wherever its
// definition sits, and renders each top-level node as its own block, its
// headings at lk's sizes.
func renderLook(th *ui.Theme, src string, lk look) []markdownBlock {
	var out []markdownBlock
	if lk.frontmatter {
		var props []property
		if props, src = splitFrontmatter(src); props != nil {
			out = append(out, markdownBlock{props: props})
		}
	}
	source := []byte(src)
	doc := markdownParser.Parse(text.NewReader(source))
	for n := doc.FirstChild(); n != nil; n = n.NextSibling() {
		block, ok := renderBlock(th, source, n, markdownProseColor(th))
		if !ok {
			continue
		}
		if lk.text > 0 && block.prose != nil {
			block.prose.resize(lk.text)
		}
		if h, isHeading := n.(*ast.Heading); isHeading {
			block.prose.resize(lk.headingSize(h.Level))
		}
		out = append(out, block)
	}
	return out
}

// renderBlock renders n with its text in fg.
func renderBlock(th *ui.Theme, source []byte, n ast.Node, fg color.NRGBA) (markdownBlock, bool) {
	switch n := n.(type) {
	case *extast.Table:
		return markdownBlock{table: renderTable(th, source, n)}, true
	case *ast.List:
		return markdownBlock{list: renderList(th, source, n, fg)}, true
	case *ast.Heading:
		cell := renderNode(th, source, n, fg)
		cell.lineHeight = markdownHeadingLineHeightScale
		return markdownBlock{prose: cell, heading: true}, len(cell.spans) > 0
	case *ast.Blockquote:
		return renderQuote(th, source, n)
	case *ast.ThematicBreak:
		return markdownBlock{rule: true}, true
	case *ast.FencedCodeBlock, *ast.CodeBlock:
		tones := diffTones(source, n)
		var cell *markdownCell
		if tones != nil {
			cell = diffCell(th, source, n, tones, fg)
		} else if cell = highlightCode(th, source, n); cell == nil {
			cell = renderNode(th, source, n, fg)
		}
		cell.lineHeight = markdownCodeLineHeightScale
		return markdownBlock{prose: cell, panel: true, code: rawCode(source, n), copy: new(codePanel), diff: tones}, len(cell.spans) > 0
	default:
		cell := renderNode(th, source, n, fg)
		return markdownBlock{prose: cell}, len(cell.spans) > 0
	}
}

// renderQuote keeps a quote of paragraphs as one run of text, and gives one
// holding anything else, a code block or a list, a block per child.
func renderQuote(th *ui.Theme, source []byte, n *ast.Blockquote) (markdownBlock, bool) {
	if alert := takeAlert(source, n); alert != noAlert {
		return markdownBlock{blocks: renderChildren(th, source, n, markdownProseColor(th)), quote: true, alert: alert}, true
	}
	paragraphs := true
	for child := n.FirstChild(); child != nil; child = child.NextSibling() {
		_, isParagraph := child.(*ast.Paragraph)
		paragraphs = paragraphs && isParagraph
	}
	if paragraphs {
		cell := renderNode(th, source, n, th.MutedForeground)
		return markdownBlock{prose: cell, quote: true}, len(cell.spans) > 0
	}
	blocks := renderChildren(th, source, n, th.MutedForeground)
	return markdownBlock{blocks: blocks, quote: true}, len(blocks) > 0
}

// renderChildren is a block per child of n, its text in fg.
func renderChildren(th *ui.Theme, source []byte, n ast.Node, fg color.NRGBA) []markdownBlock {
	var blocks []markdownBlock
	for child := n.FirstChild(); child != nil; child = child.NextSibling() {
		if block, ok := renderBlock(th, source, child, fg); ok {
			blocks = append(blocks, block)
		}
	}
	return blocks
}

// spanWriter walks a node into spans, preserving its inline formatting.
type spanWriter struct {
	th     *ui.Theme
	source []byte
	fg     color.NRGBA
	cur    richtext.SpanStyle
	spans  []richtext.SpanStyle
	code   []bool
	decor  []decoration
	// linkIcon is the mark the next span, the first of a link, takes.
	linkIcon *icons.Icon
	// url is the link being written, "" outside one, and targets counts the
	// links, paths and numbers written so far.
	url           string
	targets       int
	codeStart     int
	inlineCode    bool
	lists         []*ast.List
	index         []int
	headingWeight font.Weight
	// itemStart holds a list item's marker as the last span, so the item's
	// first paragraph opens on the marker's line.
	itemStart bool
}

func renderNode(th *ui.Theme, source []byte, n ast.Node, fg color.NRGBA) *markdownCell {
	w := &spanWriter{th: th, source: source, fg: fg}
	w.cur = richtext.SpanStyle{Font: font.Font{Typeface: th.Sans}, Size: BodySize, Color: fg}
	_ = ast.Walk(n, w.visit)
	if last := len(w.spans) - 1; last >= 0 {
		w.spans[last].Content = strings.TrimRight(w.spans[last].Content, "\n")
	}
	return &markdownCell{spans: w.spans, code: w.code, decor: w.decor}
}

func (w *spanWriter) emit(s string) {
	span := w.cur.DeepCopy()
	span.Content = s
	w.spans = append(w.spans, span)
	w.code = append(w.code, w.inlineCode)
	var d decoration
	if w.url != "" {
		d.url, d.target = w.url, w.targets
	}
	if w.linkIcon != nil {
		// The mark stands in a room of its own before the link's first words.
		w.spans[len(w.spans)-1].Content = linkIconRoom + w.spans[len(w.spans)-1].Content
		d.icon, d.tone, d.lead, w.linkIcon = w.linkIcon, iconLink, utf8.RuneCountInString(linkIconRoom), nil
	}
	w.decor = append(w.decor, d)
	w.itemStart = false
}

func (w *spanWriter) endsWith(suffix string) bool {
	return len(w.spans) == 0 || w.itemStart || strings.HasSuffix(w.spans[len(w.spans)-1].Content, suffix)
}

// newline ends the line the last span is on.
func (w *spanWriter) newline() {
	if !w.endsWith("\n") {
		w.spans[len(w.spans)-1].Content += "\n"
	}
}

// separate leaves a blank line between the last span and the next block.
func (w *spanWriter) separate() {
	if w.endsWith("\n\n") {
		return
	}
	w.newline()
	w.spans[len(w.spans)-1].Content += "\n"
}

func (w *spanWriter) visit(n ast.Node, entering bool) (ast.WalkStatus, error) {
	switch n := n.(type) {
	case *ast.Heading:
		w.heading(n, entering)
	case *ast.Paragraph:
		if entering {
			w.separate()
		}
	case *ast.List:
		w.list(n, entering)
	case *ast.ListItem:
		if entering {
			w.listItem()
		}
	case *ast.CodeBlock, *ast.FencedCodeBlock:
		if entering {
			w.codeBlock(n)
		}
		return ast.WalkSkipChildren, nil
	case *ast.RawHTML:
		// HTML is never rendered and is left out, as it always was; a tag
		// that is no HTML is text an agent wrote (<lich-notification>), shown
		// as written, as its own TUI does.
		if entering {
			for i := range n.Segments.Len() {
				seg := n.Segments.At(i)
				if raw := seg.Value(w.source); !isHTMLTag(raw) {
					w.emit(string(raw))
				}
			}
		}
		return ast.WalkSkipChildren, nil
	case *ast.HTMLBlock:
		if entering {
			w.htmlBlock(n)
		}
		return ast.WalkSkipChildren, nil
	case *ast.CodeSpan:
		w.codeSpan(entering)
		w.monospace(entering)
	case *ast.Emphasis:
		w.emphasis(n, entering)
	case *ast.Link:
		w.link(string(n.Destination), entering)
	case *ast.AutoLink:
		if entering {
			w.link(string(n.URL(w.source)), true)
			w.emit(string(n.Label(w.source)))
			w.link("", false)
		}
		return ast.WalkSkipChildren, nil
	case *ast.Text:
		if entering {
			w.text(n)
		}
	case *ast.String:
		if entering {
			w.emit(string(n.Value))
		}
	}
	return ast.WalkContinue, nil
}

func (w *spanWriter) codeSpan(entering bool) {
	if entering {
		w.codeStart = len(w.spans)
		w.inlineCode = true
		return
	}
	if w.codeStart < len(w.spans) {
		prefix := "\u00a0"
		var code strings.Builder
		for _, s := range w.spans[w.codeStart:] {
			code.WriteString(s.Content)
		}
		path, line := splitLine(code.String())
		if icon := pathIcon(path); icon != nil && w.url == "" {
			// A path wears the mark of a file or a folder in the room of two
			// of the mono face's cells.
			prefix = codeIconRoom
			w.targets++
			d := &w.decor[w.codeStart]
			d.icon, d.tone, d.path, d.line, d.target = icon, iconMuted, path, line, w.targets
		}
		w.spans[w.codeStart].Content = prefix + w.spans[w.codeStart].Content
		w.decor[w.codeStart].lead += utf8.RuneCountInString(prefix)
		last := len(w.spans) - 1
		w.spans[last].Content += codeTrailRoom
		w.decor[last].trail += utf8.RuneCountInString(codeTrailRoom)
	}
	w.inlineCode = false
}

func (w *spanWriter) heading(n *ast.Heading, entering bool) {
	if !entering {
		w.cur.Size = BodySize
		w.cur.Font.Weight = font.Normal
		w.cur.Color = w.fg
		w.headingWeight = font.Normal
		return
	}
	w.separate()
	w.headingWeight = font.Bold
	w.cur.Font.Weight = w.headingWeight
	w.cur.Color = w.th.Foreground
	w.cur.Size = inlineLook.headingSize(n.Level)
}

func (w *spanWriter) list(n *ast.List, entering bool) {
	if !entering {
		w.lists, w.index = w.lists[:len(w.lists)-1], w.index[:len(w.index)-1]
		return
	}
	if len(w.lists) == 0 {
		w.separate()
	}
	w.lists, w.index = append(w.lists, n), append(w.index, n.Start)
}

func (w *spanWriter) listItem() {
	w.newline()
	depth := len(w.lists) - 1
	marker := " • "
	if w.lists[depth].IsOrdered() {
		marker = fmt.Sprintf(" %d. ", w.index[depth])
		w.index[depth]++
	}
	w.emit(strings.Repeat("   ", depth) + marker)
	w.itemStart = true
}

func (w *spanWriter) codeBlock(n ast.Node) {
	w.separate()
	w.monospace(true)
	lines := n.Lines()
	for i := range lines.Len() {
		seg := lines.At(i)
		w.emit(expandTabs(string(seg.Value(w.source))))
	}
	w.monospace(false)
}

func (w *spanWriter) monospace(on bool) {
	w.cur.Font.Typeface = w.th.Sans
	if on {
		w.cur.Font.Typeface = w.th.Mono
	}
}

func (w *spanWriter) emphasis(n *ast.Emphasis, entering bool) {
	switch {
	case n.Level == 2 && entering:
		w.cur.Font.Weight = font.Bold
	case n.Level == 2:
		w.cur.Font.Weight = w.headingWeight
	case entering:
		w.cur.Font.Style = font.Italic
	default:
		w.cur.Font.Style = font.Regular
	}
}

func (w *spanWriter) link(url string, entering bool) {
	w.url = ""
	w.cur.Color = w.fg
	if w.headingWeight == font.Bold {
		w.cur.Color = w.th.Foreground
	}
	w.linkIcon = nil
	if entering {
		w.url = url
		w.targets++
		w.cur.Color = w.th.Link()
		w.linkIcon = linkMark(url)
	}
}

func (w *spanWriter) text(n *ast.Text) {
	content := plainText(n, w.source)
	switch {
	case n.HardLineBreak():
		w.emit(string(bytes.TrimRight(content, " ")) + "\n")
	case n.SoftLineBreak():
		w.emit(string(bytes.TrimRight(content, " ")) + " ")
	case w.inlineCode:
		w.emit(expandTabs(string(content)))
	default:
		w.refText(string(content))
	}
}

// codeTabSize is the code view's tab stop, godemirror's tabSize.
const codeTabSize = 4

// expandTabs is line with each tab as the spaces up to its next stop: the
// mono font has no glyph for a tab.
func expandTabs(line string) string {
	if !strings.Contains(line, "\t") {
		return line
	}
	var out strings.Builder
	column := 0
	for _, r := range line {
		if r != '\t' {
			out.WriteRune(r)
			column++
			continue
		}
		pad := codeTabSize - column%codeTabSize
		out.WriteString(strings.Repeat(" ", pad))
		column += pad
	}
	return out.String()
}

// htmlBlock leaves a block of HTML out, and draws one that opens on a tag
// no HTML has as the text it is, its closing line included.
func (w *spanWriter) htmlBlock(n *ast.HTMLBlock) {
	lines := n.Lines()
	if lines.Len() == 0 {
		return
	}
	if first := lines.At(0); isHTMLTag(first.Value(w.source)) {
		return
	}
	var b strings.Builder
	for i := range lines.Len() {
		seg := lines.At(i)
		b.Write(seg.Value(w.source))
	}
	if n.HasClosure() {
		b.Write(n.ClosureLine.Value(w.source))
	}
	w.emit(strings.TrimRight(b.String(), "\n"))
}
