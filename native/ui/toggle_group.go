package ui

import (
	"image"

	"gioui.org/layout"
	"gioui.org/unit"

	"github.com/lichdotdev/lich/native/ui/icons"
)

// toggleTrackPad is the track's padding round a segmented control's items.
var toggleTrackPad = Space(0.5)

// ToggleGroupHeight is how tall a group of items itemHeight tall stands: the
// items and the track's padding around them.
func ToggleGroupHeight(itemHeight unit.Dp) unit.Dp {
	return itemHeight + 2*toggleTrackPad
}

// ToggleItem is one option of a ToggleGroup, a ToggleGroupItem.
type ToggleItem struct {
	Value    string
	Text     string
	Icon     *icons.Icon // leading, optional
	Disabled bool
}

// ToggleGroupStyle draws a shadcn ToggleGroup of one selected value around a
// caller-owned Enum, in the form lich uses it: the segmented control of
// DESIGN.md, the options side by side on a raised track. Pressing the chosen option again keeps it chosen.
type ToggleGroupStyle struct {
	Value   *Enum
	Items   []ToggleItem
	Variant ToggleVariant
	Size    ToggleSize
	// ItemHeight, ItemPadX, ItemText and ItemIcon are the h-*, px-*, text-*
	// and size-* that call sites put on each ToggleGroupItem; zero keeps the
	// size's own.
	ItemHeight unit.Dp
	ItemPadX   unit.Dp
	ItemText   unit.Sp
	ItemIcon   unit.Dp
	theme      *Theme
}

// ToggleGroup is a default-variant group of items; Value.Value is the chosen
// one.
func (th *Theme) ToggleGroup(value *Enum, items ...ToggleItem) ToggleGroupStyle {
	return ToggleGroupStyle{Value: value, Items: items, theme: th}
}

func (g ToggleGroupStyle) Layout(gtx C) D {
	// Every item reads the value before it is drawn, and Enum.Layout takes
	// the click only as it draws the clicked item: the items before it would
	// draw the old choice.
	g.Value.Update(gtx)
	gtx.Constraints.Min = image.Point{}
	return layout.Background{}.Layout(gtx,
		func(gtx C) D { return Fill(gtx, g.theme.Raised(), RadiusLG) },
		func(gtx C) D { return layout.UniformInset(toggleTrackPad).Layout(gtx, g.row) },
	)
}

func (g ToggleGroupStyle) row(gtx C) D {
	var children []layout.FlexChild
	for _, item := range g.Items {
		children = append(children, layout.Rigid(func(gtx C) D { return g.item(gtx, item) }))
	}
	return layout.Flex{Alignment: layout.Middle}.Layout(gtx, children...)
}

// item has no focus ring: Enum takes focus on a mouse press, so a ring
// drawn for focus would show after every click, which focus-visible does not.
func (g ToggleGroupStyle) item(gtx C, item ToggleItem) D {
	spec := toggleSpec{
		text:     item.Text,
		icon:     item.Icon,
		variant:  g.Variant,
		size:     g.Size,
		height:   g.ItemHeight,
		padX:     g.ItemPadX,
		textSize: g.ItemText,
		iconSize: g.ItemIcon,
		pressed:  g.Value.Value == item.Value,
		disabled: item.Disabled,
	}
	// The segmented control's own measure, unless a size was asked for.
	if g.Size == ToggleSizeDefault {
		if spec.height == 0 {
			spec.height = RowHeight - 2*toggleTrackPad
		}
		if spec.textSize == 0 {
			spec.textSize = TextXS
		}
	}
	if item.Disabled {
		return g.theme.toggleItem(gtx, spec)
	}
	return g.Value.Layout(gtx, item.Value, func(gtx C) D {
		hovered, ok := g.Value.Hovered()
		spec.hovered = ok && hovered == item.Value
		return g.theme.toggleItem(gtx, spec)
	})
}
