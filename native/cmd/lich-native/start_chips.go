package main

import (
	"image"

	"gioui.org/layout"
	"gioui.org/op"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

// startChips is the foot of the start screen's box, chatChips before a session
// exists: the attach "+", the agent, the model and effort where a chat of the
// agent ever listed them, and Send. No mode: the first message runs on the
// agent's default.
func (u *window) startChips(th *ui.Theme, p backend.Project, d *startDraft, pane *chatPane, v startShows) func(gtx C) D {
	const (
		attach = "attach"
		agent  = "agent"
		model  = "model"
	)
	chips := []footerSlot{{ID: attach}, {ID: agent}, {ID: model}}
	return func(gtx C) D {
		pad, left, gap, itemH := gtx.Dp(chatFootPad), gtx.Dp(chatComposerPadX), gtx.Dp(balloonGap), gtx.Dp(balloonItemHeight)
		width := gtx.Constraints.Max.X
		gtx.Constraints.Min = image.Point{}
		m := op.Record(gtx.Ops)
		action := u.startSendButton(gtx, th, d, pane)
		actionCall := m.Stop()
		draw := func(gtx C, s footerSlot) D {
			switch s.ID {
			case attach:
				b := th.Button(&pane.attachPick, "")
				b.Icon, b.Variant, b.Size = icPlus, ui.VariantGhost, ui.SizeIconXS
				return th.Tooltip(&u.root, &pane.attachTip, i18n.T("chat.attach.add")).Layout(gtx, b.Layout)
			case agent:
				return u.startAgentChip(gtx, th, p, d, pane, v.kind)
			}
			pick := func(option, value string) {
				if option == api.OptionModel {
					d.model = value
				} else {
					d.effort = value
				}
				u.model.invalidate()
			}
			return u.picksChip(gtx, th, pane, v.kind, d.picks(v.facts), pick, false)
		}
		h := action.Size.Y
		room := width - left - pad - action.Size.X - gap
		items, _ := u.footer.fitWhole(gtx, chips, chipYield, room, 0, gap, itemH, draw)
		for _, it := range items {
			t := op.Offset(it.at.Add(image.Pt(left, (h-itemH)/2))).Push(gtx.Ops)
			it.call.Add(gtx.Ops)
			t.Pop()
		}
		t := op.Offset(image.Pt(width-pad-action.Size.X, 0)).Push(gtx.Ops)
		actionCall.Add(gtx.Ops)
		t.Pop()
		return D{Size: image.Pt(width, h+pad)}
	}
}

// startSendButton is Send, off while the session is being opened.
func (u *window) startSendButton(gtx C, th *ui.Theme, d *startDraft, pane *chatPane) D {
	if d.birth() != "" {
		gtx = gtx.Disabled()
	}
	return u.chatAction(gtx, th, pane, false, false)
}

// startAgentChip picks the agent: a session never changes it, so only here.
func (u *window) startAgentChip(gtx C, th *ui.Theme, p backend.Project, d *startDraft, pane *chatPane, kind string) D {
	book := u.model.providersOn(backend.ServerOf(p.ID))
	menu := &u.start.agent
	face := optionContent(nil, book.snapshot().nameOf(kind))
	return th.DropdownMenu(&u.root, menu, u.startAgentEntries(p, d, kind)).OverBox(&pane.boxTop).Layout(gtx, func(gtx C) D {
		return layout.Flex{}.Layout(gtx, layout.Rigid(func(gtx C) D { return buttonFace(gtx, th, true, menu.Opened(), false, face) }))
	})
}

// startAgentEntries are the agents New offers, the default marked, then the
// way to set up more.
func (u *window) startAgentEntries(p backend.Project, d *startDraft, kind string) []ui.MenuEntry {
	server := backend.ServerOf(p.ID)
	fallback := u.model.sessionKindIn(p.ID)
	var entries []ui.MenuEntry
	for _, l := range u.model.providersOn(server).launchProviders() {
		e := ui.MenuEntry{Label: l.name, Checked: l.id == kind, Kind: ui.MenuCheckboxItem, OnClick: func() {
			if d.kind != l.id {
				d.kind, d.model, d.effort = l.id, "", ""
				u.model.invalidate()
			}
		}}
		if l.id == fallback {
			e.Detail = i18n.T("chat.start.agentDefault")
		}
		entries = append(entries, e)
	}
	setUp := func() {
		if server != "" {
			u.showServerProviders(server)
			return
		}
		u.reopenWelcome()
	}
	return append(entries, ui.MenuEntry{Kind: ui.MenuSeparator}, ui.MenuEntry{Label: i18n.T("chat.start.setUp"), OnClick: setUp})
}
