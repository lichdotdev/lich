package drop

import "testing"

// A path with a space or a quote is one quoted piece; a plain one stays as it
// is.
func TestQuotePath(t *testing.T) {
	for in, want := range map[string]string{
		"/a/b.md":    "/a/b.md",
		"/a/b c.md":  "'/a/b c.md'",
		"/a/it's.md": `'/a/it'\''s.md'`,
	} {
		if got := QuotePath(in); got != want {
			t.Errorf("QuotePath(%q) = %q, want %q", in, got, want)
		}
	}
}
