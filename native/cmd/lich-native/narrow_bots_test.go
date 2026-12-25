package main

import (
	"image"
	"testing"

	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

// The dock beside it used to leave the stage this narrow at 900; a layout or a
// wide sidebar still can.
func TestTheEmptyBotsDescriptionWrapsWhole(t *testing.T) {
	var click ui.Clickable
	r := newFrameRig(image.Pt(150, 600), func(gtx C, th *ui.Theme) { noBotsView(gtx, th, &click) })
	r.settle(t)
	button := r.at(t, i18n.T("bots.newBot.title"))
	for _, n := range r.nodes() {
		if n.Desc.Label != i18n.T("bots.empty.description") {
			continue
		}
		// two lines of TextXS end above this: the third is what "…" swallowed
		if lines := (int(button.Y) - n.Desc.Bounds.Min.Y) / 16; lines < 4 {
			t.Errorf("the description has room for %d lines over the button, want it wrapped whole", lines)
		}
		return
	}
	t.Fatalf("no description:\n%s", r.drawn())
}
