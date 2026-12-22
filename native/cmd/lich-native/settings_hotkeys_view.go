package main

import (
	"image"
	"runtime"
	"strings"

	"gioui.org/io/event"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"

	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
	"github.com/lichdotdev/lich/native/ui/icons"
)

var (
	icHotkeyConflict = icons.Lucide("triangle-alert")
	icHotkeyReset    = icons.Lucide("rotate-ccw")
	icHotkeyMore     = icons.Lucide("ellipsis")
)

// The row's measures: the capture button's minimum width, the row's gap, and
// what the shortcut lines and the terminal notes measure from them.
var (
	hotkeyCaptureMin = unit.Dp(144)
	hotkeyRowGap     = ui.Space(4)
	hotkeyRowPadY    = ui.Space(1.5)
	hotkeyLinePadX   = rowPadX
	hotkeyNoteGap    = ui.Space(2)
)

// hotkeyNoteCh is the note's max-w-prose, a ch taken as 0.6em as settingsDescCh
// is.
const hotkeyNoteCh = 65

// hotkeyHoverFill and hotkeyLitFill are the row's hover:bg-accent/50 and the
// search's bg-accent/60.
const (
	hotkeyHoverFill = 0.5
	hotkeyLitFill   = 0.6
)

// shortcutRow is one fixed line of the passed-through group.
type shortcutRow struct{ label, keys string }

// passthroughRows are spelled out rather than built from a combo: they are
// matched on Control, so the modifier is Ctrl on macOS too.
func passthroughRows(goos string) []shortcutRow {
	attach := "Ctrl+V"
	switch goos {
	case "windows":
		attach = "Alt+V"
	case "darwin":
		attach = "⌘V or Ctrl+V"
	}
	return []shortcutRow{
		{i18n.T("hotkeys.shortcuts.attachImage"), attach},
		{i18n.T("hotkeys.shortcuts.newline"), "Shift+Enter"},
		{i18n.T("hotkeys.shortcuts.eraseWord"), "Ctrl+Backspace"},
	}
}

// hotkeyPaneRows are the Hotkeys pane's list children: a group per part of
// the app, then the passed-through group under its note.
func (s *settingsScreen) hotkeyPaneRows(th *ui.Theme) []layout.Widget {
	var rows []layout.Widget
	bound := s.hotkeys.current()
	conflicts := hotkeyConflicts(bound)
	index := 0
	for g, group := range hotkeyGroups {
		rows = append(rows, groupHeading(th, hotkeyGroupText(group.id), g == 0))
		for _, a := range hotkeyActions {
			if a.group != group.id {
				continue
			}
			if index == s.scrollTo {
				s.pane.ScrollTo(len(rows))
			}
			index++
			rows = append(rows, func(gtx C) D { return s.hotkeyRow(gtx, th, a, conflicts[a.id]) })
		}
	}
	s.scrollTo = -1
	rows = append(rows, groupHeading(th, i18n.T("hotkeys.shortcuts.passthroughTitle"), false), hotkeyNote(th, i18n.T("settings.hotkeysSettings.passthroughNote")))
	for _, r := range passthroughRows(runtime.GOOS) {
		rows = append(rows, func(gtx C) D { return shortcutLine(gtx, th, r, hotkeyRowPadY) })
	}
	return rows
}

// hotkeyNote is a group's explanation: text-xs, muted, mb-2, max-w-prose,
// under the heading it explains.
func hotkeyNote(th *ui.Theme, text string) layout.Widget {
	return func(gtx C) D {
		return layout.Inset{Left: rowPadX, Bottom: hotkeyNoteGap}.Layout(gtx, func(gtx C) D {
			gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Sp(ui.TextXS)*hotkeyNoteCh*6/10)
			l := th.Text(ui.TextXS, text).Muted()
			l.MaxLines = 0
			return l.Layout(gtx)
		})
	}
}

// hotkeyRow is HotkeyRow: the action's name, the chord as a key cap that
// records a new one on a click, giving its place to the row's buttons.
func (s *settingsScreen) hotkeyRow(gtx C, th *ui.Theme, a hotkeyAction, conflicts []hotkeyID) D {
	h := &s.hotkeys
	r := h.row(a.id)
	if r.capture.Clicked(gtx) {
		h.startRecording(a.id)
	}
	if h.recording == a.id {
		s.capture(gtx, a.id, r)
	}
	recording := h.recording == a.id
	if r.reset.Clicked(gtx) {
		s.resetHotkey(a.id)
	}
	c := h.current()[a.id]
	lit := float32(0)
	if s.lit == hotkeyActionText(a.id) && gtx.Now.Before(s.litUntil) {
		lit = min(1, float32(s.litUntil.Sub(gtx.Now))/float32(settingsLitFadingFor))
		gtx.Execute(op.InvalidateCmd{})
	}
	return r.hover.Layout(gtx, func(gtx C) D {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		macro := op.Record(gtx.Ops)
		d := layout.Inset{Left: rowPadX, Right: rowPadX, Top: hotkeyRowPadY, Bottom: hotkeyRowPadY}.Layout(gtx, func(gtx C) D {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Flexed(1, func(gtx C) D {
					return hotkeyName(gtx, th, hotkeyActionText(a.id), hotkeyLabels(conflicts), inTerminalHint(c, runtime.GOOS))
				}),
				layout.Rigid(layout.Spacer{Width: hotkeyRowGap}.Layout),
				layout.Rigid(func(gtx C) D { return s.hotkeyEnd(gtx, th, a, r, c, recording, len(conflicts) > 0) }),
			)
		})
		call := macro.Stop()
		switch {
		case lit > 0:
			th.FillRow(gtx, d.Size, hotkeyLitFill*lit)
		case r.hover.Hovered():
			th.FillRow(gtx, d.Size, hotkeyHoverFill)
		}
		call.Add(gtx.Ops)
		return d
	})
}

// hotkeyEnd is the row's right edge: the chord, and under the pointer, the
// open menu or the keyboard, Reset and ⋯ in its place. Both stay laid out, so
// Tab walks them and the line never moves.
func (s *settingsScreen) hotkeyEnd(gtx C, th *ui.Theme, a hotkeyAction, r *hotkeyRow, c combo, recording, conflict bool) D {
	// Unseen over the recording box, a button would still take its clicks.
	if recording {
		return captureButton(gtx, th, r, c, true, conflict)
	}
	acting := r.hover.Hovered() || r.menu.Opened() || r.reset.Focused(gtx) || r.more.Focused(gtx)
	gtx.Constraints.Min = image.Point{}
	return layout.Stack{Alignment: layout.E}.Layout(gtx,
		layout.Stacked(func(gtx C) D {
			return revealed(gtx, !acting, func(gtx C) D { return captureButton(gtx, th, r, c, false, conflict) })
		}),
		layout.Stacked(func(gtx C) D {
			return revealed(gtx, acting, func(gtx C) D { return s.hotkeyButtons(gtx, th, a, r, c) })
		}),
	)
}

// hotkeyButtons is Reset, while the chord is not the default, and the row's ⋯,
// its menu holding record and unassign.
func (s *settingsScreen) hotkeyButtons(gtx C, th *ui.Theme, a hotkeyAction, r *hotkeyRow, c combo) D {
	entries := []ui.MenuEntry{
		{Label: i18n.T("settings.hotkeysSettings.record"), OnClick: func() { s.hotkeys.startRecording(a.id) }},
		{Label: i18n.T("settings.hotkeysSettings.unassign"), Disabled: c.Key == "", OnClick: func() { s.setHotkey(a.id, comboUnassigned) }},
	}
	hint := i18n.T("settings.hotkeysSettings.options", i18n.Args{"action": hotkeyActionText(a.id)})
	return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(func(gtx C) D {
			if c == defaultHotkeys()[a.id] {
				return D{}
			}
			return th.Tooltip(s.root, &r.resetTip, i18n.T("settings.hotkeysSettings.resetHint")).Layout(gtx, func(gtx C) D {
				return hotkeyIconButton(gtx, th, &r.reset, icHotkeyReset)
			})
		}),
		layout.Rigid(func(gtx C) D {
			return th.DropdownMenu(s.root, &r.menu, entries).Layout(gtx, func(gtx C) D {
				return th.Tooltip(s.root, &r.moreTip, hint).Layout(gtx, func(gtx C) D { return hotkeyIconButton(gtx, th, &r.more, icHotkeyMore) })
			})
		}),
	)
}

func hotkeyIconButton(gtx C, th *ui.Theme, click *ui.Clickable, ic *icons.Icon) D {
	b := th.Button(click, "")
	b.Icon, b.Variant, b.Size = ic, ui.VariantGhost, ui.SizeIconSM
	return b.Layout(gtx)
}

// hotkeySlot keeps an icon button's room on a row.
func hotkeySlot(gtx C) D {
	side := gtx.Dp(ui.SizeIconSM.Height())
	return D{Size: image.Pt(side, side)}
}

// hotkeyName is the row's left column: the action, the amber line naming who
// else holds its chord, and the chord a focused terminal takes for it.
func hotkeyName(gtx C, th *ui.Theme, label string, conflicts []string, note string) D {
	children := []layout.FlexChild{layout.Rigid(th.Text(ui.TextSM, label).Wrapped().Layout)}
	if len(conflicts) > 0 {
		line := th.Text(ui.TextXS, i18n.T("settings.hotkeysSettings.alsoBound", i18n.Args{"actions": strings.Join(conflicts, ", ")})).In(th.ToneWait)
		line.MaxLines = 0
		children = append(children, ui.VGap(0.5), layout.Rigid(func(gtx C) D {
			return layout.Flex{}.Layout(gtx,
				layout.Rigid(func(gtx C) D {
					return layout.Inset{Top: unit.Dp(2)}.Layout(gtx, func(gtx C) D { return icHotkeyConflict.Layout(gtx, ui.Space(3), th.ToneWait) })
				}),
				ui.Gap(1),
				layout.Flexed(1, line.Layout),
			)
		}))
	}
	if note != "" {
		line := th.Text(ui.TextXS, note).Muted()
		line.MaxLines = 0
		children = append(children, ui.VGap(0.5), layout.Rigid(line.Layout))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

// captureButton is the chord as a key cap, muted words for none; recording,
// it is a bordered box in the ring, amber at 60% for a chord another action
// holds.
func captureButton(gtx C, th *ui.Theme, r *hotkeyRow, c combo, recording, conflict bool) D {
	label, ink := formatCombo(c, runtime.GOOS == "darwin"), th.Foreground
	switch {
	case recording:
		label, ink = i18n.T("settings.hotkeysSettings.pressKeys"), th.MutedForeground
	case c.Key == "":
		ink = th.MutedForeground
	}
	if !recording {
		return r.capture.Layout(gtx, func(gtx C) D {
			gtx.Constraints.Min = image.Point{}
			var d D
			if c.Key == "" {
				d = th.Text(ui.TextXS, label).In(ink).Layout(gtx)
			} else {
				d = th.KeyCap(label).Layout(gtx)
			}
			defer clip.Rect{Max: d.Size}.Push(gtx.Ops).Pop()
			event.Op(gtx.Ops, &r.tag)
			ui.HandCursor(gtx)
			return d
		})
	}
	return r.capture.Layout(gtx, func(gtx C) D {
		macro := op.Record(gtx.Ops)
		gtx.Constraints.Min = image.Point{}
		d := layout.Inset{Left: ui.Space(3), Right: ui.Space(3), Top: ui.Space(1), Bottom: ui.Space(1)}.Layout(gtx, th.Text(ui.TextSM, label).In(ink).Layout)
		call := macro.Stop()
		size := image.Pt(max(d.Size.X, gtx.Dp(hotkeyCaptureMin)), d.Size.Y)
		border := th.Over(th.Border)
		switch {
		case recording:
			border = th.Ring
		case conflict:
			border = th.Over(ui.Alpha(th.ToneWait, 0.6))
		}
		ui.InsetBorder(gtx, size, gtx.Dp(ui.RadiusLG), border)
		call.Add(gtx.Ops)
		defer clip.Rect{Max: size}.Push(gtx.Ops).Pop()
		event.Op(gtx.Ops, &r.tag)
		ui.HandCursor(gtx)
		return D{Size: size}
	})
}

// shortcutLine is ShortcutLine: what it does on the left, the chord as a key
// cap on the right. An unassigned action has no chord to cap, and a cap
// would read as a key to press.
func shortcutLine(gtx C, th *ui.Theme, r shortcutRow, padY unit.Dp) D {
	return layout.Inset{Left: hotkeyLinePadX, Right: hotkeyLinePadX, Top: padY, Bottom: padY}.Layout(gtx, func(gtx C) D {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Flexed(1, th.Text(ui.TextSM, r.label).Layout),
			layout.Rigid(layout.Spacer{Width: hotkeyRowGap}.Layout),
			layout.Rigid(func(gtx C) D {
				if r.keys == hotkeyUnassigned {
					return th.Text(ui.TextXS, r.keys).Muted().Layout(gtx)
				}
				return th.KeyCap(r.keys).Layout(gtx)
			}),
		)
	})
}
