package markdown

import "testing"

func TestFirstLineReadsWithoutItsMarks(t *testing.T) {
	for src, want := range map[string]string{
		"**Done**: fixed `a.go`\nmore":       "Done: fixed a.go",
		"\n## Summary\n\n- one":              "Summary",
		"- [the PR](https://x.dev) is ready": "the PR is ready",
		"```\ngo test\nok\n```":              "go test",
		"":                                   "",
	} {
		if got := FirstLine(src); got != want {
			t.Errorf("FirstLine(%q) = %q, want %q", src, got, want)
		}
	}
}
