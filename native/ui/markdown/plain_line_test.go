package markdown

import "testing"

func TestPlainLineReadsAsRenderedOnOneLine(t *testing.T) {
	for src, want := range map[string]string{
		"":                                          "",
		"## Title\n\n**bold** and `code`\nnext":     "Title bold and code next",
		"- one\n- [x] two\n\n> quoted ~~gone~~":     "one two quoted gone",
		"| a | b |\n|---|---|\n| c | d |":           "a b c d",
		"```go\nfunc a() {\n}\n```\nafter":          "func a() { } after",
		"[link](https://x.dev) <https://y.dev> \\*": "link https://y.dev *",
		"<div>\n\nin</div>":                         "in",
	} {
		if got := PlainLine(src); got != want {
			t.Errorf("PlainLine(%q) = %q, want %q", src, got, want)
		}
	}
}
