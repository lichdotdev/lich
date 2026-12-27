package main

import (
	"image"
	"image/color"
	"strconv"

	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget/material"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
	"github.com/lichdotdev/lich/native/ui/icons"
)

// The groups of the Work panel.
const (
	workWaiting = iota
	workWorking
	workDone
	workGroups
)

// channelSession is a session a member opened from its seat in a channel.
type channelSession struct {
	member api.ChannelMember
	sv     sessionView
}

// channelWork is the open sessions c's members opened from their seats in c,
// by what each is at. A member without a seat has opened nothing from c.
func channelWork(c api.Channel, kids func(string) []sessionView) (groups [workGroups][]channelSession) {
	for _, m := range c.Members {
		if m.Seat == "" {
			continue
		}
		for _, k := range kids(m.Seat) {
			g := workDone
			switch {
			case k.status == statusWaiting:
				g = workWaiting
			case spins(k.status):
				g = workWorking
			}
			groups[g] = append(groups[g], channelSession{member: m, sv: k})
		}
	}
	return groups
}

// channelWorkBody is the Work panel: its header, then the sessions the members
// opened from this channel by what each is at, and what they delivered.
func (u *window) channelWorkBody(gtx C, th *ui.Theme, c api.Channel) D {
	now := gtx.Now
	groups := channelWork(c, func(seat string) []sessionView { return u.model.childrenOf(seat, now) })
	var items []layout.Widget
	count := 0
	for g, list := range groups {
		if len(list) == 0 {
			continue
		}
		label := [workGroups]string{
			i18n.T("sidebar.sessionStatusRung.waitingOnYou"), i18n.T("sidebar.sessionTooltip.working"), i18n.T("sidebar.sessionTooltip.done"),
		}[g]
		items = append(items, workGroup(th, label, len(list), count > 0))
		for _, w := range list {
			items = append(items, func(gtx C) D { return u.workRow(gtx, th, "work:", w) })
		}
		count += len(list)
	}
	delivered := u.delivered(c, groups)
	items = append(items, u.deliveredItems(gtx, th, delivered, count > 0)...)
	if count == 0 && len(delivered) == 0 {
		note := th.Text(ui.TextSM, i18n.T("bots.channels.noWork")).In(th.Dim())
		note.MaxLines = 0
		items = append(items, func(gtx C) D {
			return layout.Inset{Left: rowInset, Right: rowInset, Top: ui.Space(1)}.Layout(gtx, note.Layout)
		})
	}
	total := ""
	if count > 0 {
		total = strconv.Itoa(count)
	}
	header := func(gtx C) D {
		return th.ScreenHeader(gtx, i18n.T("bots.channels.work"), layout.Rigid(th.Text(ui.TextXS, total).Muted().Layout))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(header),
		layout.Rigid(func(gtx C) D {
			return layout.Inset{Left: ui.Space(2), Right: ui.Space(2), Bottom: ui.Space(2)}.Layout(gtx, func(gtx C) D {
				gtx.Constraints.Min.Y = 0
				body := &u.channels.rail.body
				list := th.ScrollArea(body)
				// a row ends in its state, which a bar laid over it hides
				list.AnchorStrategy = material.Overlay
				if overflows(body.Position, len(items)) {
					list.AnchorStrategy = material.Occupy
				}
				return list.Layout(gtx, len(items), func(gtx C, i int) D { return items[i](gtx) })
			})
		}),
	)
}

// workGroup is a group's label and count, 12 under the group before it.
func workGroup(th *ui.Theme, label string, count int, spaced bool) layout.Widget {
	return func(gtx C) D {
		top := unit.Dp(0)
		if spaced {
			top = ui.Space(3)
		}
		return layout.Inset{Top: top, Left: rowInset}.Layout(gtx, func(gtx C) D {
			gtx.Constraints.Min = image.Pt(gtx.Constraints.Max.X, gtx.Dp(channelGroupHeight))
			return layout.W.Layout(gtx, func(gtx C) D {
				gtx.Constraints.Min = image.Point{}
				// the count is smaller than its label: centred, it rides high
				return layout.Flex{Alignment: layout.Baseline}.Layout(gtx,
					layout.Rigid(th.SectionHeading(label).Layout),
					ui.Gap(1.5),
					layout.Rigid(th.Text(ui.Text2XS, strconv.Itoa(count)).Mono().In(th.Dim()).Layout),
				)
			})
		})
	}
}

// workRow is a session a member opened: the member's face, its title, and its
// pull request or else its state. A click opens it.
func (u *window) workRow(gtx C, th *ui.Theme, key string, w channelSession) D {
	k := w.sv
	open := clickable(u.channels.opens, key+k.ID)
	if open.Clicked(gtx) {
		u.channels.shutRail()
		u.openSession(k.projectID, k.ID)
	}
	owner, _ := u.model.sessionViewOf(w.member.SessionID)
	return th.NavRow(gtx, open, false, ui.RowHeight, rowInset, func(gtx C, th *ui.Theme) D {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		row := []layout.FlexChild{
			layout.Rigid(func(gtx C) D { return smallFace(gtx, th, owner) }),
			ui.Gap(2),
			layout.Flexed(1, func(gtx C) D {
				return cutTip(gtx, th, &u.root, mapItem(u.channels.tips, key+k.ID), k.Label, th.Text(ui.TextSM, k.Label).In(th.Soft()))
			}),
		}
		var glyph layout.Widget
		if k.pr != nil {
			row = append(row, ui.Gap(2), layout.Rigid(th.Text(ui.TextXS, changeRef(k.prForge(), k.pr.Number)).Mono().Muted().Layout))
			ic, tone := workPRGlyph(th, k.pr, k.prForge())
			glyph = func(gtx C) D { return ic.Layout(gtx, ui.Space(3.5), tone) }
		}
		switch {
		case k.status == statusWaiting:
			glyph = iconGlyph(icMemberWaits, th.ToneWait)
		case glyph != nil:
		case spins(k.status):
			glyph = func(gtx C) D {
				d, _ := u.sidebar.statusCorner(gtx, th, &k)
				return d
			}
		case k.status == statusDone || k.idled:
			glyph = iconGlyph(icPullCheck, th.Dim())
		}
		if glyph != nil {
			row = append(row, ui.Gap(2), layout.Rigid(func(gtx C) D {
				gtx.Constraints = layout.Exact(image.Pt(gtx.Dp(ui.Space(3.5)), gtx.Dp(ui.Space(3.5))))
				return layout.Center.Layout(gtx, glyph)
			}))
		}
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx, row...)
	})
}

// workPRGlyph is an open pull request's checks in the Pulls screen's glyphs and
// tones, else the badge's state glyph. A draft shows no checks there either.
func workPRGlyph(th *ui.Theme, pr *backend.PullRequest, forge string) (*icons.Icon, color.NRGBA) {
	if isOpenPR(pr) && !pr.IsDraft {
		if ic, _, tone, ok := checksStat(th, pr.Checks); ok {
			if ic == icPullRunning {
				ic = icChecksRunning
			}
			return ic, tone
		}
	}
	l := prLookOf(th, pr, forge)
	return l.glyph, l.tone
}

// smallFace is a member's look standing still, or its provider's mark, in an
// 18dp box.
func smallFace(gtx C, th *ui.Theme, sv sessionView) D {
	side := gtx.Dp(workFaceSize)
	gtx.Constraints = layout.Exact(image.Pt(side, side))
	return layout.Center.Layout(gtx, func(gtx C) D {
		if sv.look == "" {
			return providerGlyph(gtx, th, sessionKind(&sv), ui.Space(3.5), markPixel)
		}
		return drawLook(gtx, sv.look, botPose{name: poseIdle, still: true}, workFaceSize)
	})
}

// workFaceSize is the look of the bot heading its sessions in the Work panel.
var workFaceSize = 2 * sessionTreeRingR
