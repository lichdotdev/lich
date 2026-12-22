package markdown

import (
	"strings"

	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/text"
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
			line.Write(n.Segment.Value(source))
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
