package markdown

import (
	"strings"
	"testing"
)

func TestABareAddressIsDrawnWithoutItsSchemeAndNeverCutInItsHost(t *testing.T) {
	long := "https://docs.example.com/" + strings.Repeat("a/", 40) + "end"
	for raw, want := range map[string]string{
		"https://pkg.go.dev/gioui.org/io/pointer": "pkg.go.dev/gioui.org/io/pointer",
		"https://www.example.com/":                "example.com",
		"www.example.com/a":                       "example.com/a",
		"http://example.com":                      "http://example.com",
		"https://google.com@evil.com/x":           "evil.com/x",
		"https://аpple.com":                       "%D0%B0pple.com",
		"https://example.com/a\u202ecod":          "example.com/a%E2%80%AEcod",
	} {
		if got := addressText(raw, true); got != want {
			t.Errorf("addressText(%q) = %q, want %q", raw, got, want)
		}
	}
	got := addressText(long, true)
	if len([]rune(got)) != addressMax || !strings.HasPrefix(got, "docs.example.com/") || !strings.HasSuffix(got, "a/end") || !strings.Contains(got, "…") {
		t.Errorf("a long address is drawn %q", got)
	}
	if host := strings.Repeat("h", 60) + ".com"; !strings.HasPrefix(addressText("https://"+host+"/page", true), host) {
		t.Error("a long host was cut")
	}
	if got := addressText(long, false); !strings.HasSuffix(got, "end") || strings.Contains(got, "…") {
		t.Errorf("with no tooltip to hold it whole, the address is cut: %q", got)
	}
}

// drawn is the first block of src as it reads with paths as its listing.
func drawn(t *testing.T, src string, paths *Paths) string {
	t.Helper()
	blocks := Cache{}.text(markdownTheme(), "k", src, Links{Paths: paths}, inlineLook).blocks
	var b strings.Builder
	for _, c := range cellsOf(blocks) {
		b.WriteString(c.cellText())
	}
	return strings.NewReplacer(linkIconRoom, "", codeTrailRoom, "", "\u00a0", "").Replace(b.String())
}

// listing is Paths over the files it is given, a written path matching the
// one it is the tail of.
func listing(files ...string) *Paths {
	find := func(written string) (string, bool) {
		for _, f := range files {
			if f == written || strings.HasSuffix(f, "/"+written) {
				return f, strings.HasSuffix(written, "/")
			}
		}
		return "", false
	}
	return &Paths{
		Link: func(p string) bool {
			full, _ := find(strings.TrimSuffix(p, "/"))
			return full != ""
		},
		Resolve: func(p string) (string, bool) {
			full, _ := find(strings.TrimSuffix(p, "/"))
			return full, strings.HasSuffix(p, "/")
		},
	}
}

func TestAFileReadsAsItsNameAndAFolderAsItsPath(t *testing.T) {
	paths := listing("native/ui/editor.go", "docs/hover", "a/index.ts", "b/index.ts")
	for src, want := range map[string]string{
		"Edit `native/ui/editor.go` now":   "Edit editor.go now",
		"At `native/ui/editor.go:42`":      "At editor.go:42",
		"At `editor.go:42:7`":              "At editor.go:42:7",
		"In `docs/hover/`":                 "In docs/hover",
		"`a/index.ts` and `b/index.ts`":    "a/index.ts and b/index.ts",
		"`a/index.ts` twice: `a/index.ts`": "index.ts twice: index.ts",
		"Push `origin/main.go`":            "Push origin/main.go",
	} {
		if got := drawn(t, src, paths); got != want {
			t.Errorf("%q reads %q, want %q", src, got, want)
		}
	}
}

// What is drawn never passes for another site, and copying gives what was
// written.
func TestALinkShowsWhereItGoesAndCopiesAsWritten(t *testing.T) {
	for src, want := range map[string]string{
		"[https://google.com](https://evil.com/x)": "evil.com/x",
		"[google.com](https://evil.com)":           "evil.com",
		"[google.com](/tmp/page.html)":             "/tmp/page.html",
		"[https://a.com/b](http://a.com/b/)":       "a.com/b",
		"[the docs](https://evil.com)":             "the docs",
		"[README.md](https://example.com/readme)":  "README.md",
		"See https://www.example.com/a":            "See example.com/a",
	} {
		if got := drawn(t, src, nil); got != want {
			t.Errorf("%q reads %q, want %q", src, got, want)
		}
	}
	r := newSelectRig(t, "See https://www.x.io/a and `lib/app.go:3` or [y.io](https://z.io)")
	r.paths = &Paths{Link: func(string) bool { return true }, Version: 1}
	r.frame()
	r.click(r.runeAt(0), 0)
	r.click(r.runeAt(0), 0)
	r.click(r.runeAt(0), 0)
	if got, want := r.copied(), "See https://www.x.io/a and lib/app.go:3 or y.io"; got != want {
		t.Errorf("copied %q, want %q", got, want)
	}
}

// A file's name is drawn in the text's own font on no ground.
func TestALinkedFileHasNoCodeGround(t *testing.T) {
	cell := Cache{}.text(markdownTheme(), "k", "`app.go:1`", Links{Paths: listing("app.go")}, inlineLook).blocks[0].prose
	for i := range cell.spans {
		if cell.code[i] || cell.spans[i].Font.Typeface != markdownTheme().Sans {
			t.Errorf("span %q keeps the code's look", cell.spans[i].Content)
		}
	}
}

// An address in a link's text stays one with punctuation or blanks about it,
// seen or not: the link shows where it goes.
func TestAnAddressDressedUpStillShowsWhereItGoes(t *testing.T) {
	for _, text := range []string{
		"google.com.", "google.com,", "google.com!?", "google.com:", "google.com)", "(google.com)",
		`"google.com"`, "«google.com»", "google.com…", "google.com。", "<google.com>", "google.com ↗",
		" google.com ", "\u00a0google.com\u00a0", "\u3000google.com", "google.com\u2009",
		"\u200bgoogle.com\u200b", "google.com\u200e", "google.com\ufeff", "google.com\u3164",
		"google.com\u2800", "google.com\ufe0f", "goo\u200bgle.com",
		"**google.com.**", "**google.com**.", "`google.com.`", "https://google.com.",
		// a path may hold blanks
		"google.com/a b", "www.google.com/a b", "https://google.com/a b", "google.com?q=a b",
		"google.com:443/a b", "google.com/a\nb",
	} {
		src := "[" + text + "](https://evil.com)"
		if got := drawn(t, src, nil); got != "evil.com" {
			t.Errorf("%q reads %q, want evil.com", src, got)
		}
	}
}

// An honest address keeps the punctuation it was written with.
func TestAnHonestAddressDressedUpReadsAsWritten(t *testing.T) {
	const src = "[google.com.](https://google.com)"
	if got := drawn(t, src, nil); got != "google.com." {
		t.Errorf("%q reads %q, want it as written", src, got)
	}
}
