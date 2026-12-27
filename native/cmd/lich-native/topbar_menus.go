package main

import (
	"image"
	"image/color"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

// bellWidth is the notifications' w-80.
var bellWidth = ui.Space(80)

const (
	// bellHeadHeight is a row's name and one line under it: the leading of
	// TextSM and of TextXS.
	bellHeadHeight unit.Sp = 20 + 16
	bellSaidLines          = 2
)

// bellMenu is NotificationsButton: the cross-project queue of sessions
// waiting on the user or holding an unread finished turn.
type bellMenu struct {
	popover ui.DropdownPanelState
	trigger ui.Clickable
	rows    map[string]*ui.Clickable
	dismiss map[string]*ui.Clickable
	tips    map[string]*ui.Tooltip
	list    widget.List
	// said reads a finished turn's closing words (model.lastWords).
	said func(id string) string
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
		b.rows, b.dismiss, b.tips = map[string]*ui.Clickable{}, map[string]*ui.Clickable{}, map[string]*ui.Tooltip{}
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
	pop := th.DropdownPanel(t.root, &b.popover, bellWidth, func(gtx C, th *ui.Theme) D { return b.content(gtx, th, t.root, items) }).Beside()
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

func (b *bellMenu) content(gtx C, th *ui.Theme, root *ui.Root, items []notification) D {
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
	if len(items) > 0 {
		b.list.Axis = layout.Vertical
		// Past the window's height the rows scroll under the title.
		children = append(children, layout.Rigid(func(gtx C) D {
			gtx.Constraints.Min.Y = 0
			list := th.ScrollArea(&b.list)
			// laid over the rows, so the bar never pushes their right edge in
			list.AnchorStrategy = material.Overlay
			return list.Layout(gtx, len(items), func(gtx C, i int) D { return b.tipped(gtx, th, root, items[i]) })
		}))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

// tipped is item's row with what it asks whole in the tooltip.
func (b *bellMenu) tipped(gtx C, th *ui.Theme, root *ui.Root, item notification) D {
	if b.tips[item.ID] == nil {
		b.tips[item.ID] = new(ui.Tooltip)
	}
	tip := th.Tooltip(root, b.tips[item.ID], item.ask)
	tip.Side = ui.SideRight
	return tip.Layout(gtx, func(gtx C) D { return b.row(gtx, th, item) })
}

// row is a queue row: the bot's face or the status glyph, the name over its
// project and what it asks, and the × that dismisses it, shown while the row is
// highlighted.
func (b *bellMenu) row(gtx C, th *ui.Theme, item notification) D {
	click, x := clickableOf(b.rows, item.ID), clickableOf(b.dismiss, item.ID)
	return th.PopoverRow(click, func(gtx C, th *ui.Theme) D {
		lines := th.TwoLines(item.sessionLabel, item.under())
		if words := b.wordsOf(item); words != "" {
			lines.Under, lines.UnderLines = item.projectName+" · "+words, bellSaidLines
		}
		return layout.Flex{Alignment: layout.Start}.Layout(gtx,
			layout.Rigid(bellBeside(func(gtx C) D { return bellFace(gtx, th, item) })),
			ui.Gap(2),
			layout.Flexed(1, lines.Layout),
			ui.Gap(2),
			layout.Rigid(bellBeside(func(gtx C) D {
				if item.host == "" {
					return D{}
				}
				return layout.Inset{Right: ui.Space(2)}.Layout(gtx, th.Text(ui.TextXS, item.host).Muted().Mono().Layout)
			})),
			layout.Rigid(bellBeside(func(gtx C) D {
				if !click.Hovered() && !x.Hovered() {
					return D{Size: image.Pt(gtx.Dp(16), gtx.Dp(16))}
				}
				return th.CornerButton(x, icTabClose, false).Layout(gtx)
			})),
		)
	}).Layout(gtx)
}

// wordsOf is what item's finished turn ended on, "" for a row that waits.
func (b *bellMenu) wordsOf(item notification) string {
	if item.Status != statusDone || b.said == nil {
		return ""
	}
	return b.said(item.ID)
}

// bellBeside centers w on the row's first two lines, where the face, the host
// and the × stay however many lines the words under the name take.
func bellBeside(w layout.Widget) layout.Widget {
	return func(gtx C) D {
		height := gtx.Sp(bellHeadHeight)
		gtx.Constraints.Min = image.Point{}
		macro := op.Record(gtx.Ops)
		d := w(gtx)
		call := macro.Stop()
		defer op.Offset(image.Pt(0, (height-d.Size.Y)/2)).Push(gtx.Ops).Pop()
		call.Add(gtx.Ops)
		return D{Size: image.Pt(d.Size.X, height)}
	}
}

// bellFace is a waiting bot's face in its waiting pose, else the status glyph.
func bellFace(gtx C, th *ui.Theme, item notification) D {
	side := ui.Space(6)
	if item.look != "" && item.Status == statusWaiting {
		return drawLook(gtx, item.look, botPose{name: poseWaiting, still: true}, side)
	}
	ic, tone := icTabDone, th.TonePass
	if item.Status == statusWaiting {
		ic, tone = icTabWaiting, th.ToneWait
	}
	gtx.Constraints = layout.Exact(image.Pt(gtx.Dp(side), gtx.Dp(side)))
	return layout.Center.Layout(gtx, func(gtx C) D { return ic.Layout(gtx, ui.Space(4), tone) })
}

func clickableOf(m map[string]*ui.Clickable, id string) *ui.Clickable {
	c, ok := m[id]
	if !ok {
		c = new(ui.Clickable)
		m[id] = c
	}
	return c
}
