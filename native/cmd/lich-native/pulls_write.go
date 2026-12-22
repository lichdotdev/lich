package main

import (
	"cmp"
	"image/color"
	"strings"

	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

var (
	writeBoxPadX = ui.Space(3)
	writeBoxPadY = ui.Space(3)
	// writeBoxMax is how tall the text grows before it scrolls.
	writeBoxMax = unit.Dp(320)
)

// writeBox is where anything is written on a pull request: the text on a
// filled box with no field in it, growing as it is written, then Cancel and
// the action with Ctrl+Enter inside. The caller carries the clicks out.
type writeBox struct {
	editor       *widget.Editor
	placeholder  string
	note         string // muted, beside the buttons
	action       string
	send, cancel *ui.Clickable
	busy         bool
	keys         string // the action's key, Ctrl+Enter when ""
	// resting is the box before it is written in: one line and no buttons.
	resting bool
	// plain is a box that is all its card holds: the card is its fill.
	plain bool
}

func (b writeBox) layout(gtx C, th *ui.Theme) D {
	gtx.Constraints.Min.X = gtx.Constraints.Max.X
	on := th.On(b.ground(th))
	ta := on.Textarea(b.editor, b.placeholder)
	ta.Bare, ta.Disabled = true, b.busy
	ta.PadX, ta.PadY, ta.MaxHeight = writeBoxPadX, writeBoxPadY, writeBoxMax
	children := []layout.FlexChild{layout.Rigid(ta.Layout)}
	if !b.resting {
		children = append(children, layout.Rigid(func(gtx C) D { return b.buttons(gtx, on) }))
	}
	return layout.Background{}.Layout(gtx,
		func(gtx C) D { return ui.Fill(gtx, on.Surface, ui.RadiusLG) },
		func(gtx C) D { return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...) },
	)
}

// ground is what the box is filled with, always what it does not stand on: a
// card's fill on the screen, the island's inside a card.
func (b writeBox) ground(th *ui.Theme) color.NRGBA {
	switch {
	case b.plain:
		return th.Surface
	case th.Surface != th.Sidebar:
		return th.Sidebar
	case th.Card == th.Surface:
		// A light card inside a well is the island's white, Card with it.
		return th.Background
	}
	return th.Card
}

func (b writeBox) buttons(gtx C, th *ui.Theme) D {
	cancel := th.Button(b.cancel, i18n.T("common.action.cancel"))
	cancel.Variant, cancel.Size = ui.VariantGhost, ui.SizeXS
	send := th.Button(b.send, b.action)
	send.Size, send.Keys = ui.SizeXS, cmp.Or(b.keys, ctrlEnterCap())
	send.Disabled = b.busy || strings.TrimSpace(b.editor.Text()) == ""
	return layout.Inset{Left: writeBoxPadX, Right: writeBoxPadX, Bottom: writeBoxPadY}.Layout(gtx, func(gtx C) D {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Flexed(1, ui.Spanning(th.Text(ui.TextXS, b.note).Muted().Layout)),
			layout.Rigid(cancel.Layout),
			ui.Gap(1),
			layout.Rigid(send.Layout),
		)
	})
}
