package markdown

import "testing"

func TestPlainLineStartsAtTheFirstParagraphOrListItem(t *testing.T) {
	const table = "| a | b |\n|---|---|\n| c | d |"
	const code = "```go\nfunc a() {\n}\n```"
	for name, c := range map[string]struct{ src, want string }{
		"nothing":                  {"", ""},
		"inline marks":             {"**bold** and `code`\nnext", "bold and code next"},
		"title then paragraph":     {"## Done\n\nThe docs open.", "The docs open."},
		"title in the middle":      {"One.\n\n### Tests\n\nTwo.", "One. Two."},
		"table then paragraph":     {table + "\n\nAfter.", "After."},
		"paragraph then table":     {"Before.\n\n" + table, "Before."},
		"title only":               {"## Done", "Done"},
		"first of two titles":      {"# One\n\n## Two", "One"},
		"title and table":          {"## Report\n\n" + table + "\n\n## Next", "Report"},
		"table only":               {table, ""},
		"code first":               {code + "\n\nafter", "after"},
		"code after the paragraph": {"Run:\n\n" + code, "Run: func a() { }"},
		"code only":                {code, "func a() { }"},
		"title and code":           {"## Fix\n\n" + code, "Fix"},
		"table and code":           {table + "\n\n" + code, "func a() { }"},
		"list only":                {"- one\n- [x] two", "one two"},
		"nested list":              {"## Steps\n\n- one\n  - two\n    1. three", "one two three"},
		"quote":                    {"# Note\n\n> quoted ~~gone~~", "quoted gone"},
		"links and escapes":        {"[link](https://x.dev) <https://y.dev> \\*", "link https://y.dev *"},
		"html block":               {"<div>\n\nin</div>", "in"},
	} {
		if got := PlainLine(c.src); got != c.want {
			t.Errorf("%s: PlainLine(%q) = %q, want %q", name, c.src, got, c.want)
		}
	}
}
