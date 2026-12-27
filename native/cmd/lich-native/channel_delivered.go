package main

import (
	"image"
	"slices"

	"gioui.org/layout"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

// deliveredShown is how many deliveries stand before Show more.
const deliveredShown = 5

// delivered is what c delivered, less what an open session still shows: its
// own, and another's on the same pull request.
func (u *window) delivered(c api.Channel, groups [workGroups][]channelSession) []api.ChannelDelivery {
	shown := map[string]bool{}
	for _, list := range groups {
		for _, w := range list {
			if w.sv.pr != nil {
				shown[w.sv.pr.URL] = true
			}
		}
	}
	return slices.DeleteFunc(u.model.deliveries.of(c.ID), func(d api.ChannelDelivery) bool {
		return shown[d.URL] || u.model.hasSession(d.SessionID)
	})
}

// hasSession is whether session id is open.
func (m *model) hasSession(id string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	p, _ := m.sessionAt(id)
	return p != nil
}

// deliveredItems is the Delivered group of the Work panel, spaced under a
// group before it, or nothing while the channel delivered nothing.
func (u *window) deliveredItems(gtx C, th *ui.Theme, list []api.ChannelDelivery, spaced bool) []layout.Widget {
	if len(list) == 0 {
		return nil
	}
	r := &u.channels.rail
	if r.moreClick.Clicked(gtx) {
		r.allDelivered = true
	}
	more := !r.allDelivered && len(list) > deliveredShown
	items := []layout.Widget{workGroup(th, i18n.T("bots.channels.delivered"), len(list), spaced)}
	shown := list
	if more {
		shown = list[:deliveredShown]
	}
	for _, d := range shown {
		items = append(items, func(gtx C) D { return u.deliveredRow(gtx, th, d) })
	}
	if more {
		label := i18n.T("bots.channels.showMore", i18n.Args{"count": len(list) - deliveredShown})
		items = append(items, func(gtx C) D { return showMoreRow(gtx, th, &r.moreClick, label) })
	}
	return items
}

// deliveredRow is a merged pull request: the member's face, the session's
// title, the number and the merged glyph. A click opens it in Pulls, or in the
// browser where it is another repository's.
func (u *window) deliveredRow(gtx C, th *ui.Theme, d api.ChannelDelivery) D {
	open := clickable(u.channels.opens, "delivered:"+d.URL)
	if open.Clicked(gtx) {
		if d.Here {
			u.channels.shutRail()
			u.openPR(d.Number, "")
		} else {
			u.openPR(0, d.URL)
		}
	}
	member := u.model.authorView(d.MemberID)
	return th.NavRow(gtx, open, false, ui.RowHeight, rowInset, func(gtx C, th *ui.Theme) D {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx C) D { return deliveredFace(gtx, th, member, d.MemberLabel) }),
			ui.Gap(2),
			layout.Flexed(1, func(gtx C) D {
				tip := mapItem(u.channels.tips, "delivered:"+d.URL)
				return cutTip(gtx, th, &u.root, tip, d.SessionTitle, th.Text(ui.TextSM, d.SessionTitle).In(th.Soft()))
			}),
			ui.Gap(2),
			layout.Rigid(th.Text(ui.TextXS, changeRef(d.Forge, d.Number)).Mono().Muted().Layout),
			ui.Gap(2),
			layout.Rigid(func(gtx C) D {
				gtx.Constraints = layout.Exact(image.Pt(gtx.Dp(ui.Space(3.5)), gtx.Dp(ui.Space(3.5))))
				return layout.Center.Layout(gtx, func(gtx C) D { return icPRMerged.Layout(gtx, ui.Space(3.5), th.ToneMerged) })
			}),
		)
	})
}

// deliveredFace is the member's face, or its initial once neither its bot nor
// its chat is there to draw it from.
func deliveredFace(gtx C, th *ui.Theme, member sessionView, label string) D {
	if member.look != "" || sessionKind(&member) != "" {
		return smallFace(gtx, th, member)
	}
	side := gtx.Dp(workFaceSize)
	gtx.Constraints = layout.Exact(image.Pt(side, side))
	return layout.Center.Layout(gtx, th.Text(ui.Text2XS, profileInitial(label)).Muted().Layout)
}

// showMoreRow is the row under a cut list, its label on the titles' column.
func showMoreRow(gtx C, th *ui.Theme, click *ui.Clickable, label string) D {
	return th.NavRow(gtx, click, false, ui.RowHeight, rowInset, func(gtx C, th *ui.Theme) D {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		return layout.Inset{Left: workFaceSize + ui.Space(2)}.Layout(gtx, th.Text(ui.TextXS, label).Muted().Layout)
	})
}
