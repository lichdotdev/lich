package markdown

import (
	"testing"

	"github.com/lichdotdev/lich/native/ui"
	"github.com/lichdotdev/lich/native/ui/icons"
)

// A link and a pull request's number read at text contrast on the light page.
func TestLightLinksAndRefsAreInked(t *testing.T) {
	th := markdownTheme()
	th.Palette = ui.Light
	refs := &Refs{Look: func(int) (RefMark, bool) {
		return RefMark{Icon: icons.Lucide("git-merge"), Color: th.TonePass}, true
	}, Version: 1}
	cache := Cache{}
	got := 0
	eachCell(cache.text(th, "k", "[a](https://github.com/a/b) and #12", Links{Refs: refs}, inlineLook).blocks, func(c *markdownCell) {
		for i, d := range c.decor {
			if d.icon == nil {
				continue
			}
			got++
			if contrast := ui.Contrast(c.spans[i].Color, th.Popover); contrast < 4.5 {
				t.Errorf("%q: %.2f:1", c.spans[i].Content, contrast)
			}
		}
	})
	if got != 2 {
		t.Fatalf("%d marked spans, want the link and the number", got)
	}
}
