package main

import "github.com/lichdotdev/lich/native/ui"

// fittedButton is a header's button, or its icon alone where its words do not
// fit, still named by them. hint is the tooltip it has either way, "" for none
// while the words are on it; folded, the words lead it.
func fittedButton(gtx C, th *ui.Theme, root *ui.Root, tip *ui.Tooltip, b ui.ButtonStyle, hint string) D {
	whole := b
	// Measured only: a live button would take its events here.
	whole.Disabled = true
	draw := b.Layout
	if naturalWidth(gtx, whole.Layout) > gtx.Constraints.Max.X {
		name := b.Text
		if hint == "" {
			hint = name
		} else {
			hint = name + "\n" + hint
		}
		b.Text, b.Size, b.IconSize = "", ui.SizeIconSM, ui.Space(3.5)
		draw = func(gtx C) D { return labeledGlyph(gtx, name, b.Layout) }
	}
	if hint == "" {
		return draw(gtx)
	}
	return th.Tooltip(root, tip, hint).Layout(gtx, draw)
}
