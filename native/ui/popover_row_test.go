package ui

import (
	"image"
	"testing"

	"gioui.org/io/input"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
)

// A row is RowHeight whatever its content is laid out with, and grows only for
// content taller than the insets leave.
func TestPopoverRowHeight(t *testing.T) {
	th := testTheme()
	var click Clickable
	box := func(h int) layout.Widget {
		return func(C) D { return D{Size: image.Pt(10, h)} }
	}
	for name, c := range map[string]struct {
		content layout.Widget
		want    unit.Dp
	}{
		"text": {th.Text(TextSM, "api").Layout, RowHeight},
		"flex": {func(gtx C) D {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx, layout.Rigid(box(16)))
		}, RowHeight},
		"taller": {func(gtx C) D {
			return layout.Flex{}.Layout(gtx, layout.Rigid(box(36)))
		}, 44},
	} {
		gtx := layout.Context{
			Ops: new(op.Ops), Source: new(input.Router).Source(),
			Metric:      unit.Metric{PxPerDp: 1, PxPerSp: 1},
			Constraints: layout.Constraints{Max: image.Pt(300, 200)},
		}
		got := th.PopoverRow(&click, func(gtx C, _ *Theme) D { return c.content(gtx) }).Layout(gtx).Size.Y
		if got != gtx.Dp(c.want) {
			t.Errorf("%s: row is %d tall, want %d", name, got, gtx.Dp(c.want))
		}
	}
}
