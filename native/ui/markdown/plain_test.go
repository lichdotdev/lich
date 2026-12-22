package markdown

import "testing"

func TestFirstLineReadsWithoutItsMarks(t *testing.T) {
	for src, want := range map[string]string{
		"**Done**: fixed `a.go`\nmore":       "Done: fixed a.go",
		"\n## Summary\n\n- one":              "Summary",
		"- [the PR](https://x.dev) is ready": "the PR is ready",
		"```\ngo test\nok\n```":              "go test",
		"":                                   "",
		`snake\_case &amp; &#35;1`:           "snake_case & #1",
		"run `a\\_b &amp;`":                  `run a\_b &amp;`,
	} {
		if got := FirstLine(src); got != want {
			t.Errorf("FirstLine(%q) = %q, want %q", src, got, want)
		}
	}
}
