package markdown

import (
	"cmp"
	"strings"

	"github.com/yuin/goldmark/ast"
	extast "github.com/yuin/goldmark/extension/ast"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
)

// FirstLine is src's first line of text as it reads rendered, without its
// marks, for a row that previews a message.
func FirstLine(src string) string {
	source := []byte(src)
	var line strings.Builder
	_ = ast.Walk(markdownParser.Parse(text.NewReader(source)), func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			if n.Type() == ast.TypeBlock && line.Len() > 0 {
				return ast.WalkStop, nil
			}
			return ast.WalkContinue, nil
		}
		switch n := n.(type) {
		case *ast.Text:
			line.Write(plainText(n, source))
			if n.SoftLineBreak() || n.HardLineBreak() {
				return ast.WalkStop, nil
			}
		case *ast.String:
			line.Write(n.Value)
		case *ast.AutoLink:
			line.Write(n.Label(source))
		case *ast.FencedCodeBlock, *ast.CodeBlock:
			first, _, _ := strings.Cut(strings.TrimSpace(rawCode(source, n)), "\n")
			line.WriteString(first)
		}
		return ast.WalkContinue, nil
	})
	return line.String()
}

// PlainLine is src as it reads rendered, on one line, for a preview that wraps
// and cuts it itself. It starts at the first paragraph or list item and leaves
// headings and tables out; with no such text it is the first heading, or else
// the code.
func PlainLine(src string) string {
	source := []byte(src)
	var body, heading, code strings.Builder
	out, started := &body, false
	_ = ast.Walk(markdownParser.Parse(text.NewReader(source)), func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			// A block never runs into the next one.
			if n.Type() == ast.TypeBlock {
				out.WriteByte(' ')
			}
			if n.Kind() == ast.KindHeading {
				out = &body
			}
			return ast.WalkContinue, nil
		}
		switch n := n.(type) {
		case *ast.Heading:
			if heading.Len() > 0 {
				return ast.WalkSkipChildren, nil
			}
			out = &heading
		case *extast.Table:
			return ast.WalkSkipChildren, nil
		case *ast.Paragraph, *ast.TextBlock, *ast.ListItem:
			started = true
		case *ast.Text:
			out.Write(plainText(n, source))
			if n.SoftLineBreak() || n.HardLineBreak() {
				out.WriteByte(' ')
			}
		case *ast.String:
			out.Write(n.Value)
		case *ast.AutoLink:
			out.Write(n.Label(source))
		case *ast.FencedCodeBlock, *ast.CodeBlock:
			dst := &code
			if started {
				dst = &body
			}
			dst.WriteString(rawCode(source, n) + " ")
		}
		return ast.WalkContinue, nil
	})
	return cmp.Or(oneLine(body.String()), oneLine(heading.String()), oneLine(code.String()))
}

func oneLine(s string) string { return strings.Join(strings.Fields(s), " ") }

// plainText is n's text as it reads: its escapes and entities resolved, unless
// it is code.
func plainText(n *ast.Text, source []byte) []byte {
	content := n.Segment.Value(source)
	if n.IsRaw() {
		return content
	}
	return util.ResolveEntityNames(util.ResolveNumericReferences(util.UnescapePunctuations(content)))
}
