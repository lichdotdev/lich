package main

import "github.com/lichdotdev/lich/native/ui"

// cutTip is text on one line, with the whole of it in a tooltip while the
// room cuts it.
func cutTip(gtx C, th *ui.Theme, root *ui.Root, tip *ui.Tooltip, text string, l ui.LabelStyle) D {
	if naturalWidth(gtx, l.Layout) <= gtx.Constraints.Max.X {
		return l.Layout(gtx)
	}
	return th.Tooltip(root, tip, text).Layout(gtx, l.Truncated().Layout)
}
