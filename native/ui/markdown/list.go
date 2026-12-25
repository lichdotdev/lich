package markdown

import (
	"fmt"
	"image"
	"image/color"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/x/richtext"
	"github.com/yuin/goldmark/ast"
	extast "github.com/yuin/goldmark/extension/ast"

	"github.com/lichdotdev/lich/native/ui"
)

type markdownList struct {
	items []markdownListItem
}

type markdownListItem struct {
	marker markdownCell
	// task is a task list item's box, drawn in the marker's place; nil
	// for any other item.
	task    *ui.Bool
	ordered bool
	blocks  []markdownBlock
}

// The column a list's marker takes, the room before the item's text included.
var (
	orderedColumn = ui.Space(6)
	bulletColumn  = ui.Space(4)
)

func renderList(th *ui.Theme, source []byte, list *ast.List, fg color.NRGBA) *markdownList {
	out := &markdownList{}
	index := list.Start
	for item := list.FirstChild(); item != nil; item = item.NextSibling() {
		marker := "•"
		if list.IsOrdered() {
			marker = fmt.Sprintf("%d.", index)
			index++
		}
		entry := markdownListItem{ordered: list.IsOrdered(), marker: markdownCell{spans: []richtext.SpanStyle{{
			Font: font.Font{Typeface: th.Sans}, Size: BodySize, Color: th.MutedForeground, Content: marker,
		}}}}
		if box := taskCheckBox(item); box != nil {
			entry.task = ui.BoolOf(box.IsChecked)
		}
		for child := item.FirstChild(); child != nil; child = child.NextSibling() {
			if block, ok := renderBlock(th, source, child, fg); ok {
				entry.blocks = append(entry.blocks, block)
			}
		}
		out.items = append(out.items, entry)
	}
	return out
}

// taskCheckBox is the [ ] or [x] that opens item's first line, if it opens
// with one.
func taskCheckBox(item ast.Node) *extast.TaskCheckBox {
	first := item.FirstChild()
	if first == nil {
		return nil
	}
	box, _ := first.FirstChild().(*extast.TaskCheckBox)
	return box
}

func (l *markdownList) layout(gtx C, th *ui.Theme, links Links) D {
	markerWidth := 0
	for i := range l.items {
		markerWidth = max(markerWidth, l.items[i].markerWidth(gtx, th))
	}
	children := make([]layout.FlexChild, 0, 2*len(l.items))
	for i := range l.items {
		item := &l.items[i]
		if i > 0 {
			children = append(children, ui.VGap(listItemGap))
		}
		children = append(children, layout.Rigid(func(gtx C) D {
			return item.layout(gtx, th, links, markerWidth)
		}))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

func (item *markdownListItem) layout(gtx C, th *ui.Theme, l Links, markerWidth int) D {
	// the text starts on the marker's column, a wider marker pushing it
	gap := gtx.Dp(ui.Space(2))
	switch {
	case item.task != nil:
	case item.ordered:
		gap = max(gap, gtx.Dp(orderedColumn)-markerWidth)
	default:
		gap = max(gap, gtx.Dp(bulletColumn)-markerWidth)
	}
	return layout.Flex{Alignment: layout.Start}.Layout(gtx,
		layout.Rigid(func(gtx C) D {
			gtx.Constraints.Min.X, gtx.Constraints.Max.X = markerWidth, markerWidth
			if item.task != nil {
				return item.layoutTask(gtx, th)
			}
			return layout.E.Layout(gtx, func(gtx C) D { return item.marker.layout(gtx, th, Links{}) })
		}),
		layout.Rigid(func(C) D { return D{Size: image.Pt(gap, 0)} }),
		layout.Flexed(1, func(gtx C) D { return item.layoutBody(gtx, th, l) }),
	)
}

// markerWidth is the width the item's marker, or its box, takes.
func (item *markdownListItem) markerWidth(gtx C, th *ui.Theme) int {
	if item.task == nil {
		return measureCell(gtx, th, &item.marker)
	}
	call := op.Record(gtx.Ops)
	gtx.Constraints.Min = image.Point{}
	dims := item.layoutTask(gtx, th)
	call.Stop()
	return dims.Size.X
}

// layoutTask is the item's box, read-only as GitHub draws it, centred on the
// first line.
func (item *markdownListItem) layoutTask(gtx C, th *ui.Theme) D {
	box := th.Checkbox(item.task)
	box.Disabled = true
	line := int(float32(gtx.Sp(BodySize)) * LineHeightScale)
	return layout.E.Layout(gtx, func(gtx C) D {
		call := op.Record(gtx.Ops)
		dims := box.Layout(gtx)
		c := call.Stop()
		defer op.Offset(image.Pt(0, (line-dims.Size.Y)/2)).Push(gtx.Ops).Pop()
		c.Add(gtx.Ops)
		return D{Size: image.Pt(dims.Size.X, line)}
	})
}

func (item *markdownListItem) layoutBody(gtx C, th *ui.Theme, l Links) D {
	children := make([]layout.FlexChild, 0, len(item.blocks)*2)
	for i, block := range item.blocks {
		if i > 0 {
			gap := float32(2)
			if block.list != nil {
				gap = listItemGap
			}
			children = append(children, ui.VGap(gap))
		}
		children = append(children, layout.Rigid(func(gtx C) D {
			gtx.Constraints.Min = image.Point{}
			return block.layout(gtx, th, l)
		}))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

// layoutBlocks stacks blocks, gap between them, as an item or a quote holds
// them.
func layoutBlocks(gtx C, th *ui.Theme, l Links, blocks []markdownBlock, gap float32) D {
	children := make([]layout.FlexChild, 0, len(blocks)*2)
	for i, block := range blocks {
		if i > 0 {
			children = append(children, ui.VGap(gap))
		}
		children = append(children, layout.Rigid(func(gtx C) D {
			gtx.Constraints.Min = image.Point{}
			return block.layout(gtx, th, l)
		}))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}
