package main

import (
	"runtime"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/widget"

	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

const (
	// shortcutsBodyHeight is the share of the room the panel has left that the
	// list may take.
	shortcutsBodyHeight = 80
)

// shortcutsRowPadY makes a line a list row, ui.RowHeight, over its TextSM.
var shortcutsRowPadY = ui.Space(1)

// shortcutGroup is a titled run of listed shortcuts.
type shortcutGroup struct {
	title string
	rows  []shortcutRow
}

// shortcutGroupsOf is shortcutGroups: the actions of every group at the
// chords bound now, then the passed-through chords.
func shortcutGroupsOf(bound hotkeyBindings, goos string) []shortcutGroup {
	groups := make([]shortcutGroup, 0, len(hotkeyGroups)+1)
	for _, g := range hotkeyGroups {
		group := shortcutGroup{title: i18n.T(g.labelKey)}
		for _, a := range hotkeyActions {
			if a.group == g.id {
				group.rows = append(group.rows, shortcutRow{i18n.T(a.labelKey), formatCombo(shownCombo(bound[a.id], goos == "darwin"), goos == "darwin")})
			}
		}
		groups = append(groups, group)
	}
	return append(groups, shortcutGroup{title: i18n.T("hotkeys.shortcuts.passthroughTitle"), rows: passthroughRows(goos)})
}

// shortcutsOverlay is ShortcutsOverlay: what is bound, listed and not
// editable.
type shortcutsOverlay struct {
	open   bool
	dialog ui.DialogState
	list   widget.List
}

// layout draws the overlay over the window. Call it before the content under
// it, so it takes Escape ahead of any key filter there.
func (o *shortcutsOverlay) layout(gtx C, th *ui.Theme, bound hotkeyBindings) {
	if !o.open && !o.dialog.Animating(gtx) {
		return
	}
	on := th.On(th.Popover)
	dlg := th.Dialog(&o.dialog, o.open, i18n.T("shell.shortcutsOverlay.title"), i18n.T("shell.shortcutsOverlay.rebind"))
	dlg.MaxWidth = ui.DialogWidthXL
	dlg.Body = func(gtx C) D { return o.body(gtx, on, shortcutGroupsOf(bound, runtime.GOOS)) }
	if dlg.Layout(gtx) {
		o.open = false
	}
}

func (o *shortcutsOverlay) body(gtx C, th *ui.Theme, groups []shortcutGroup) D {
	var rows []layout.Widget
	for _, g := range groups {
		rows = append(rows, shortcutsHeading(th, g.title))
		for _, r := range g.rows {
			rows = append(rows, func(gtx C) D { return shortcutLine(gtx, th, r, shortcutsRowPadY) })
		}
	}
	o.list.Axis = layout.Vertical
	gtx.Constraints.Max.Y = gtx.Constraints.Max.Y * shortcutsBodyHeight / 100
	// The lines pad themselves: pulled out by that, their words start and
	// their keys end on the title's and the ×'s edges.
	return layout.Inset{Left: -hotkeyLinePadX, Right: -hotkeyLinePadX}.Layout(gtx, func(gtx C) D {
		return th.ThinScrollArea(&o.list).Layout(gtx, len(rows), func(gtx C, i int) D { return rows[i](gtx) })
	})
}

// shortcutsHeading is the group's px-3 pt-3 pb-1 uppercase label.
func shortcutsHeading(th *ui.Theme, title string) layout.Widget {
	h := th.SectionHeading(title)
	h.Size, h.Weight, h.Inset = ui.Text2XS, font.SemiBold, layout.Inset{Left: hotkeyLinePadX, Right: hotkeyLinePadX, Top: ui.Space(3), Bottom: ui.Space(1)}
	return h.Layout
}

// hotkeyShortcuts is the chord's toggle: the same one closes it again.
func (u *window) hotkeyShortcuts(C) {
	u.shortcuts.open = !u.shortcuts.open
}
