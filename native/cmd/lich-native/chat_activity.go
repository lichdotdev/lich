package main

import (
	"image"

	"gioui.org/font"
	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"

	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

// What runs for a chat stands in one tray over the composer's box, only what
// is there, in one order: the usage limit, the merged pull request, the tasks,
// the native subagents, the shells, the sessions this one opened and the queue,
// which stays next to the box. A turn blocked on other sessions' answers says on whom in place of
// the tasks, subagents and sessions (chat_awaiting.go).

// outsideReach is how far past the panel a press is read: the whole window.
const outsideReach = 1 << 15

var (
	// trayPad is the room between the tray's edge and its rows, trayRowPad a
	// row's at its ends, and trayGap the room between the tray and the box.
	trayPad    = ui.Space(1)
	trayRowPad = ui.Space(2)
	trayGap    = ui.Space(2)
)

// chatTray draws the tray and the room under it; nothing while it has no row.
func (u *window) chatTray(gtx C, th *ui.Theme, p *chatPane, sv sessionView, working bool) D {
	return trayBox(gtx, th, func(gtx C, on *ui.Theme) D { return u.trayRows(gtx, on, p, sv, working) })
}

// trayBox draws content on the tray over a composer, and the room under it;
// nothing while content is empty.
func trayBox(gtx C, th *ui.Theme, content func(gtx C, on *ui.Theme) D) D {
	fill := th.Raised()
	pad := gtx.Dp(trayPad)
	g := gtx
	g.Constraints.Min = image.Point{}
	g.Constraints.Max.X = max(gtx.Constraints.Max.X-2*pad, 0)
	g.Constraints.Min.X = g.Constraints.Max.X
	m := op.Record(gtx.Ops)
	rows := content(g, th.On(fill))
	call := m.Stop()
	if rows.Size.Y == 0 {
		return D{}
	}
	size := image.Pt(gtx.Constraints.Max.X, rows.Size.Y+2*pad)
	radius := gtx.Dp(ui.RadiusXL)
	paint.FillShape(gtx.Ops, fill, clip.UniformRRect(image.Rectangle{Max: size}, radius).Op(gtx.Ops))
	ui.InsetBorder(gtx, size, radius, th.Over(th.Border))
	t := op.Offset(image.Pt(pad, pad)).Push(gtx.Ops)
	call.Add(gtx.Ops)
	t.Pop()
	return D{Size: image.Pt(size.X, size.Y+gtx.Dp(trayGap))}
}

func (u *window) trayRows(gtx C, th *ui.Theme, p *chatPane, sv sessionView, working bool) D {
	p.openOnEnter = nil
	var awaited []sessionView
	if working {
		awaited = u.model.awaitedOf(sv, gtx.Now)
	}
	if len(awaited) > 0 && awaited[0].status == statusWaiting {
		p.openOnEnter = &awaited[0]
	}
	p.children.hidden = len(awaited) > 0
	// while the turn waits on sessions, its line stands for what else runs
	alone := func(w layout.Widget) layout.FlexChild {
		return layout.Rigid(func(gtx C) D {
			if len(awaited) > 0 {
				return D{}
			}
			return w(gtx)
		})
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx C) D { return u.composerLogin(gtx, th, p, sv) }),
		layout.Rigid(func(gtx C) D { return u.composerLimit(gtx, th, p, sv) }),
		layout.Rigid(func(gtx C) D { return u.composerMerged(gtx, th, p, sv) }),
		layout.Rigid(func(gtx C) D {
			if len(awaited) == 0 {
				return D{}
			}
			return u.awaitLine(gtx, th, p, sv, awaited)
		}),
		alone(func(gtx C) D { return u.chatPlan(gtx, th, p, sv.ID, working) }),
		alone(func(gtx C) D { return u.subagentsRow(gtx, th, p, sv) }),
		layout.Rigid(func(gtx C) D { return u.composerShells(gtx, th, p, sv) }),
		alone(func(gtx C) D { return u.childGroup(gtx, th, p, sv) }),
		layout.Rigid(func(gtx C) D { return u.chatQueue(gtx, th, p, sv.ID) }),
	)
}

// panelLift is how far over the box a panel stands: over the tray.
func (p *chatPane) panelLift() int { return p.trayH }

// trayRow is a row of the tray, filled under the pointer or while lit.
func trayRow(gtx C, th *ui.Theme, click *ui.Clickable, lit bool, content func(gtx C, th *ui.Theme) D) D {
	return trayRowEnding(gtx, th, click, lit, trayRowPad, content)
}

// trayRowEnding is trayRow with end between its content and its right edge.
func trayRowEnding(gtx C, th *ui.Theme, click *ui.Clickable, lit bool, end unit.Dp, content func(gtx C, th *ui.Theme) D) D {
	gtx.Constraints.Min.X = gtx.Constraints.Max.X
	return click.Layout(gtx, func(gtx C) D {
		on := th
		return layout.Background{}.Layout(gtx,
			func(gtx C) D {
				if !lit && !click.Hovered() {
					return D{Size: gtx.Constraints.Min}
				}
				on = th.On(th.Accent)
				return ui.Fill(gtx, th.Accent, ui.InnerRadius(ui.RadiusXL, trayPad))
			},
			func(gtx C) D {
				gtx.Constraints.Min.Y = gtx.Dp(ui.RowHeight)
				return layout.Inset{Left: trayRowPad, Right: end}.Layout(gtx, func(gtx C) D {
					gtx.Constraints.Min.Y = gtx.Dp(ui.RowHeight)
					return layout.W.Layout(gtx, func(gtx C) D {
						gtx.Constraints.Min.X = gtx.Constraints.Max.X
						return content(gtx, on)
					})
				})
			},
		)
	})
}

// watchOutside reads presses around the open panel, size big from where it
// was drawn, to the window's edges: four bands that never lie under the
// panel, passing each press on to what is under it.
func (t *chatTools) watchOutside(gtx C, size image.Point) {
	const r = outsideReach
	bands := [len(t.outside)]image.Rectangle{
		image.Rect(-r, -r, r, 0),
		image.Rect(-r, size.Y, r, r),
		image.Rect(-r, 0, 0, size.Y),
		image.Rect(size.X, 0, r, size.Y),
	}
	defer pointer.PassOp{}.Push(gtx.Ops).Pop()
	for i, b := range bands {
		area := clip.Rect(b).Push(gtx.Ops)
		event.Op(gtx.Ops, &t.outside[i])
		area.Pop()
	}
}

// outsideActs shuts the panel on a press outside it, as one outside a
// popover does, but not on the tray's row that opened it: its click shuts it.
func (u *window) outsideActs(gtx C, p *chatPane) {
	t := &p.tools
	for i := range t.outside {
		for {
			ev, ok := gtx.Event(pointer.Filter{Target: &t.outside[i], Kinds: pointer.Press})
			if !ok {
				break
			}
			if _, isPointer := ev.(pointer.Event); !isPointer || !t.opened() {
				continue
			}
			if p.plan.toggle.Hovered() || p.subagentsChip.click.Hovered() {
				continue
			}
			t.shut()
		}
	}
}

// subagentsRow counts the subagents running under the provider's mark, lit
// while their panel is open; none while none runs.
func (u *window) subagentsRow(gtx C, th *ui.Theme, p *chatPane, sv sessionView) D {
	n := runningSubagents(u.model.chat.subagentsOf(sv.ID))
	if n == 0 {
		return D{}
	}
	open := p.tools.kind == chatSubagentsPanel
	return trayRow(gtx, th, &p.subagentsChip.click, open, func(gtx C, th *ui.Theme) D {
		chevron := icChatClosed
		if open {
			chevron = icChatOpen
		}
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx C) D { return providerGlyph(gtx, th, sv.Kind, ui.Space(3.5), markPixel) }),
			ui.Gap(2),
			layout.Flexed(1, th.Text(ui.TextSM, i18n.T("chat.subagents.count", i18n.Args{"count": n})).Weight(font.Medium).Truncated().Layout),
			layout.Rigid(func(gtx C) D { return chevron.Layout(gtx, ui.Space(3.5), th.MutedForeground) }),
		)
	})
}
