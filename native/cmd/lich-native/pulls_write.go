package main

import (
	"cmp"
	"strings"

	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

var (
	writeBoxPadX = cardPad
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
	ground := th.Sidebar
	if th.Surface == th.Sidebar && !b.plain {
		ground = th.Background
	}
	on := th.On(ground)
	ta := on.Textarea(b.editor, b.placeholder)
	ta.Bare, ta.Disabled = true, b.busy
	ta.PadX, ta.PadY, ta.MaxHeight = writeBoxPadX, writeBoxPadY, writeBoxMax
	radius := ui.RadiusLG
	if ground == th.Background {
		radius = ui.RadiusMD
	}
	children := []layout.FlexChild{layout.Rigid(ta.Layout)}
	if !b.resting {
		children = append(children, layout.Rigid(func(gtx C) D { return b.buttons(gtx, on) }))
	}
	return layout.Background{}.Layout(gtx,
		func(gtx C) D { return ui.Fill(gtx, on.Surface, radius) },
		func(gtx C) D { return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...) },
	)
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
