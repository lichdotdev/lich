package main

import (
	"image"
	"image/color"

	"gioui.org/font"
	"gioui.org/layout"

	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

// bellWidth is the notifications' w-80.
var bellWidth = ui.Space(80)

// bellMenu is NotificationsButton: the cross-project queue of sessions
// waiting on the user or holding an unread finished turn.
type bellMenu struct {
	popover ui.DropdownPanelState
	trigger ui.Clickable
	rows    map[string]*ui.Clickable
	dismiss map[string]*ui.Clickable
}

func (t *topbar) bellButton(gtx C, th *ui.Theme, items []notification, act *topbarAction) D {
	b := &t.bell
	tip := th.Tooltip(t.root, t.hint("bell"), i18n.T("tabs.notificationsButton.title"))
	tip.Side = ui.SideRight
	on := th.On(th.Canvas)
	return tip.Layout(gtx, func(gtx C) D {
		return t.bellPopup(gtx, th, items, act, func(gtx C) D {
			return b.trigger.Layout(gtx, func(gtx C) D {
				e := railEntry{click: &b.trigger, icon: icBell, on: b.popover.Opened()}
				if len(items) > 0 {
					e.dot = on.ToneWait
				}
				return railFace(gtx, on, e)
			})
		})
	})
}

// bellPopup is the queue, opened from trigger, and what its rows asked for.
func (t *topbar) bellPopup(gtx C, th *ui.Theme, items []notification, act *topbarAction, trigger layout.Widget) D {
	b := &t.bell
	if b.rows == nil {
		b.rows, b.dismiss = map[string]*ui.Clickable{}, map[string]*ui.Clickable{}
	}
	for _, item := range items {
		dismissed := clickableOf(b.dismiss, item.ID).Clicked(gtx)
		chosen := clickableOf(b.rows, item.ID).Clicked(gtx)
		if dismissed {
			act.dismiss = item.ID
		} else if chosen {
			act.notify = &item
			b.popover.Close()
		}
	}
	pop := th.DropdownPanel(t.root, &b.popover, bellWidth, func(gtx C, th *ui.Theme) D { return b.content(gtx, th, items) }).Beside()
	return pop.Layout(gtx, trigger)
}

// bellHeader is the panel's title and how many sessions wait, in ToneWait,
// and how many finished, in TonePass.
func bellHeader(gtx C, th *ui.Theme, items []notification) D {
	waiting, done := 0, 0
	for _, it := range items {
		if it.Status == statusWaiting {
			waiting++
		} else {
			done++
		}
	}
	row := []layout.FlexChild{layout.Flexed(1, th.Text(ui.TextXS, i18n.T("tabs.notificationsButton.title")).Weight(font.SemiBold).Layout)}
	add := func(text string, ink color.NRGBA) {
		if len(row) > 1 {
			row = append(row, layout.Rigid(th.Text(ui.TextXS, " · ").Muted().Layout))
		}
		row = append(row, layout.Rigid(th.Text(ui.TextXS, text).In(ink).Layout))
	}
	if waiting > 0 {
		add(i18n.T("tabs.notificationsButton.waiting", i18n.Args{"count": waiting}), th.ToneWait)
	}
	if done > 0 {
		add(i18n.T("tabs.notificationsButton.done", i18n.Args{"count": done}), th.TonePass)
	}
	return layout.Inset{Left: ui.Space(2), Right: ui.Space(2), Top: ui.Space(1.5), Bottom: ui.Space(1.5)}.Layout(gtx, func(gtx C) D {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx, row...)
	})
}

func (b *bellMenu) content(gtx C, th *ui.Theme, items []notification) D {
	children := []layout.FlexChild{
		layout.Rigid(func(gtx C) D { return bellHeader(gtx, th, items) }),
	}
	if len(items) == 0 {
		children = append(children, layout.Rigid(func(gtx C) D {
			return layout.Inset{Top: ui.Space(6), Bottom: ui.Space(6)}.Layout(gtx, func(gtx C) D {
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
				empty := th.EmptyState(icInbox, i18n.T("tabs.notificationsButton.caughtUp"), "", nil)
				empty.IconSize, empty.IconGap = ui.Space(6), 2
				empty.TitleSize, empty.TitleLeading, empty.TitleWeight = ui.TextXS, 0, font.Normal
				return empty.Layout(gtx)
			})
		}))
	}
	for _, item := range items {
		children = append(children, layout.Rigid(func(gtx C) D { return b.row(gtx, th, item) }))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

// row is a queue row: the status glyph, the session over its project, and
// the × that dismisses it, shown while the row is highlighted.
func (b *bellMenu) row(gtx C, th *ui.Theme, item notification) D {
	click, x := b.rows[item.ID], b.dismiss[item.ID]
	return th.PopoverRow(click, func(gtx C, th *ui.Theme) D {
		ic, tone := icTabDone, th.TonePass
		if item.Status == statusWaiting {
			ic, tone = icTabWaiting, th.ToneWait
		}
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx C) D { return ic.Layout(gtx, ui.Space(4), tone) }),
			ui.Gap(2),
			layout.Flexed(1, th.TwoLines(item.sessionLabel, item.projectName).Layout),
			ui.Gap(2),
			layout.Rigid(func(gtx C) D {
				if item.host == "" {
					return D{}
				}
				return layout.Inset{Right: ui.Space(2)}.Layout(gtx, th.Text(ui.TextXS, item.host).Muted().Mono().Layout)
			}),
			layout.Rigid(func(gtx C) D {
				if !click.Hovered() && !x.Hovered() {
					return D{Size: image.Pt(gtx.Dp(16), gtx.Dp(16))}
				}
				return th.CornerButton(x, icTabClose, false).Layout(gtx)
			}),
		)
	}).Layout(gtx)
}

func clickableOf(m map[string]*ui.Clickable, id string) *ui.Clickable {
	c, ok := m[id]
	if !ok {
		c = new(ui.Clickable)
		m[id] = c
	}
	return c
}
