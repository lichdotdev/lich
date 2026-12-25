package markdown

import (
	"image/color"
	"slices"
	"strings"
	"testing"

	"github.com/lichdotdev/lich/native/ui/icons"
)

func TestSplitRefsFindsNumbersStandingAsWords(t *testing.T) {
	for src, want := range map[string][]int{
		"See #1295 now":               {1295},
		"#12 and (#13), #14.":         {12, 13, 14},
		"C#1 is no ref":               nil,
		"a&#35; entity":               nil,
		"page/#1 and ##2":             nil,
		"#12abc and #0 and #01":       nil,
		"no number here":              nil,
		"#1234567 but not #123456789": {1234567},
	} {
		var got []int
		var text strings.Builder
		for _, p := range splitRefs(src) {
			text.WriteString(p.text)
			if p.number > 0 {
				got = append(got, p.number)
			}
		}
		if !slices.Equal(got, want) {
			t.Errorf("%q: numbers %v, want %v", src, got, want)
		}
		if text.String() != src {
			t.Errorf("%q: pieces join to %q", src, text.String())
		}
	}
}

// Only a #number in prose that Look answers wears a mark, in its color; one in
// code, in a link or that Look does not know stays as written.
func TestOnlyRefsLookAnswersWearAMark(t *testing.T) {
	icon := icons.Lucide("git-merge")
	purple := color.NRGBA{R: 0xa0, B: 0xf0, A: 0xff}
	known := map[int]bool{1296: true}
	refs := &Refs{Look: func(n int) (RefMark, bool) { return RefMark{Icon: icon, Color: purple}, known[n] }, Version: 1}
	for src, want := range map[string]bool{
		"Merged in #1296.":        true,
		"Unknown #1":              false,
		"In code `#1296`":         false,
		"[#1296](https://x.y/1)":  false,
		"```\n#1296\n```":         false,
		"| a |\n|---|\n| #1296 |": true,
		"- item #1296":            true,
	} {
		cache := Cache{}
		got := false
		eachCell(cache.text(markdownTheme(), "k", src, Links{Refs: refs}, inlineLook).blocks, func(c *markdownCell) {
			for i, d := range c.decor {
				if d.ref == 0 {
					continue
				}
				got = true
				if d.icon != icon || c.spans[i].Color != purple || d.lead == 0 || !strings.HasPrefix(c.spans[i].Content, strings.Repeat(linkIconRoom, d.lead)+"#") {
					t.Errorf("%q: span %d drawn as %+v %q", src, i, d, c.spans[i].Content)
				}
			}
		})
		if got != want {
			t.Errorf("%q: marked %v, want %v", src, got, want)
		}
	}
	// A Look that learns a number marks it again.
	cache := Cache{}
	cache.text(markdownTheme(), "k", "Unknown #1", Links{Refs: refs}, inlineLook)
	known[1] = true
	refs.Version = 2
	got := false
	eachCell(cache.text(markdownTheme(), "k", "Unknown #1", Links{Refs: refs}, inlineLook).blocks, func(c *markdownCell) {
		got = got || slices.ContainsFunc(c.decor, func(d decoration) bool { return d.ref == 1 })
	})
	if !got {
		t.Error("a number Look learned did not get its mark")
	}
}
