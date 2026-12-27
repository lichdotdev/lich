package main

import (
	"image"
	"image/color"
	"slices"
	"strings"

	"gioui.org/font"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
	"github.com/lichdotdev/lich/native/ui/icons"
)

var (
	icEffort = icons.Lucide("brain")
	icMode   = icons.Lucide("shield-check")
	icManual = icons.Lucide("hand")
	icEdits  = icons.Lucide("file-pen")
	icPlan   = icons.Lucide("list-checks")
	icDenied = icons.Lucide("lock")
	icDanger = icons.Lucide("zap")
)

// The chips at the box's left are the attach "+" and the provider's: the model
// with its effort, the mode. A slot with one of these ids is drawn by
// chatChips.
const (
	chipAttach = "chat:attach"
	chipModel  = "option:model"
	chipMode   = "option:mode"
)

// chipYield is the order the composer's chips are left out in for room. The
// mode goes last, saying what the agent may do unasked; a file still comes in
// pasted or dropped without the "+".
var chipYield = []string{chipModel, chipAttach, chipMode}

var (
	// chatFootPad is the room right of and under the composer's tools, where
	// Send stands concentric in the box; their left is the text's.
	chatFootPad = ui.Space(2)
	// chatCrumbsPad is the room over the line, between the box and it, and
	// under it, over the composer's own pad. chatCrumbGlyph sizes the line's glyphs, a step
	// under the footer's, on a TextXS line.
	chatCrumbsPad  = ui.Space(1.5)
	chatCrumbGlyph = ui.Space(3)
	// chatAsideGap is the room between Send and what stands before it.
	chatAsideGap = ui.Space(2.5)
	// chatChangesPadX and chatChangesPadY are the room the changes item's hover
	// fill keeps round its text: a ghost button's, which the line's left side has
	// none of to follow. The fill grows outward; the text does not move.
	chatChangesPadX = ui.Space(1.5)
	chatChangesPadY = ui.Space(1)
)

// chatCrumbGap is the room between the line's items: the project, the
// branch, its changes and its pull request, one rhythm along the line.
const chatCrumbGap = 3

// optionSlots are the chips of the options session id's provider offers: the
// model's, which also holds the effort, and the mode's. A category it does not
// offer has none.
func (c *chatStore) optionSlots(id string) []footerSlot {
	var out []footerSlot
	_, model := c.optionOf(id, api.OptionModel)
	_, effort := c.optionOf(id, api.OptionEffort)
	if model || effort {
		out = append(out, footerSlot{ID: chipModel})
	}
	if _, ok := c.optionOf(id, api.OptionMode); ok {
		out = append(out, footerSlot{ID: chipMode})
	}
	return out
}

// chatFooter is the footer's items a chat shows of the user's layout: the
// context ring inside the box, the checkout and the changes under it. The rest
// of the footer is not drawn in a chat.
type chatFooter struct {
	changes, checkout, context *footerSlot
}

func chatFootSlots(l footerLayout, in footerInput) chatFooter {
	var f chatFooter
	for _, s := range footerSlots(append(slices.Clone(l.Left), l.Right...), in) {
		switch s.ID {
		case "changes":
			f.changes = &s
		case "checkout":
			f.checkout = &s
		case "context":
			f.context = &s
		}
	}
	return f
}

// chatChips is the foot of the composer's box: the attach "+", then the
// provider's chips, on one line, and at the right the context ring and Send or
// Stop. A chip that does not fit whole is left out.
func (u *window) chatChips(th *ui.Theme, p *chatPane, sv sessionView, working bool, ft chatFooter) func(gtx C) D {
	f, in := u.footer, u.footer.shown
	chips := append([]footerSlot{{ID: chipAttach}}, u.model.chat.optionSlots(sv.ID)...)
	return func(gtx C) D {
		pad, left, gap, itemH := gtx.Dp(chatFootPad), gtx.Dp(chatComposerPadX), gtx.Dp(balloonGap), gtx.Dp(balloonItemHeight)
		width := gtx.Constraints.Max.X
		gtx.Constraints.Min = image.Point{}
		_, shell := p.shellLine(sv.Kind)
		m := op.Record(gtx.Ops)
		action := u.chatAction(gtx, th, p, working, shell)
		actionCall := m.Stop()
		draw := func(gtx C, s footerSlot) D {
			switch s.ID {
			case chipAttach:
				b := th.Button(&p.attachPick, "")
				b.Icon, b.Variant, b.Size = icPlus, ui.VariantGhost, ui.SizeIconXS
				return th.Tooltip(&u.root, &p.attachTip, i18n.T("chat.attach.add")).Layout(gtx, b.Layout)
			case chipModel:
				return u.modelChip(gtx, th, p, sv, working)
			case chipMode:
				return u.modeChip(gtx, th, p, sv, working)
			}
			return f.slot(gtx, th, s, in)
		}
		// before the action stands the context ring, or what a file dragged
		// over the session does
		var aside D
		var asideCall op.CallOp
		if lead := u.chatLead(th, p, shell); p.dragging || lead == nil && ft.context != nil {
			m = op.Record(gtx.Ops)
			if p.dragging {
				aside = th.Text(ui.TextXS, i18n.T("chat.attach.drop")).Weight(font.Medium).Layout(gtx)
			} else {
				aside = f.slot(gtx, th, *ft.context, in)
			}
			asideCall = m.Stop()
		}
		if aside.Size.X > 0 {
			aside.Size.X += gtx.Dp(chatAsideGap)
		}
		room := width - left - pad - action.Size.X - gap
		// the action sets the row (Send as far from foot as side); chips center on it
		h := action.Size.Y
		lead := u.chatLead(th, p, shell)
		if lead != nil {
			w := max(room-aside.Size.X, 0)
			g := gtx
			g.Constraints = layout.Constraints{Min: image.Pt(w, 0), Max: image.Pt(w, h)}
			m = op.Record(gtx.Ops)
			line := lead(g)
			call := m.Stop()
			t := op.Offset(image.Pt(left, (h-line.Size.Y)/2)).Push(gtx.Ops)
			call.Add(gtx.Ops)
			t.Pop()
			chips = nil
		}
		items, asideFits := f.fitWhole(gtx, chips, chipYield, room, aside.Size.X, gap, itemH, draw)
		for _, it := range items {
			t := op.Offset(it.at.Add(image.Pt(left, (h-itemH)/2))).Push(gtx.Ops)
			it.call.Add(gtx.Ops)
			t.Pop()
		}
		t := op.Offset(image.Pt(width-pad-action.Size.X, (h-action.Size.Y)/2)).Push(gtx.Ops)
		actionCall.Add(gtx.Ops)
		t.Pop()
		if aside.Size.X > 0 && asideFits {
			t = op.Offset(image.Pt(width-pad-action.Size.X-aside.Size.X, (h-aside.Size.Y)/2)).Push(gtx.Ops)
			asideCall.Add(gtx.Ops)
			t.Pop()
		}
		return D{Size: image.Pt(width, h+pad)}
	}
}

// chatLead is what takes the chips' place, nil for the chips themselves: while
// Ctrl+R searches its field, and in shell mode, where the chips do not apply
// to a command, the mode's name.
func (u *window) chatLead(th *ui.Theme, p *chatPane, shell bool) func(gtx C) D {
	switch {
	case p.search.open:
		return func(gtx C) D { return chatSearchLine(gtx, th, &p.search) }
	case shell:
		return th.Text(ui.TextXS, i18n.T("chat.composer.shell")).In(th.ToneWait).Truncated().Layout
	}
	return nil
}

// composerSendIcon is Send's and Stop's glyph.
var composerSendIcon = ui.Space(3.5)

// composerSendRadius is Send's corner, concentric in the composer's box.
var composerSendRadius = ui.InnerRadius(ui.RadiusXL, chatFootPad)

// chatAction is Send, or Stop while the agent works: an icon under a tooltip
// that names it. In shell mode Send wears Enter's glyph, the key that runs the
// command.
func (u *window) chatAction(gtx C, th *ui.Theme, p *chatPane, working, shell bool) D {
	if working {
		b := th.Button(&p.stop, "")
		b.Variant, b.Size, b.Icon, b.Radius = ui.VariantOutline, ui.SizeIconSM, icChatStop, composerSendRadius
		b.IconSize = composerSendIcon
		return th.Tooltip(&u.root, &p.stopTip, i18n.T("chat.composer.stop")).Layout(gtx, b.Layout)
	}
	b := th.Button(&p.send, "")
	b.Size, b.Icon, b.Variant, b.Radius = ui.SizeIconSM, icChatSend, ui.VariantPrimary, composerSendRadius
	b.IconSize = composerSendIcon
	if shell {
		b.Icon = icChatRun
	}
	return th.Tooltip(&u.root, &p.sendTip, i18n.T("chat.composer.send")).Layout(gtx, b.Layout)
}

// chatCrumbs is the line under the composer's box, with no fill: at the left
// the project, a slash and the branch, which opens the Git panel as its
// balloon does, then the changes item, which opens Changes, and the branch's
// pull request.
func (u *window) chatCrumbs(gtx C, th *ui.Theme, sv sessionView, in footerInput, ft chatFooter, size unit.Sp) D {
	f := u.footer
	// The changes are there when there are some.
	if in.git.Files == 0 {
		ft.changes = nil
	}
	// A pull request waits for its checkout's forge, so no wrong logo flashes.
	if ft.checkout == nil && ft.changes == nil && (sv.pr == nil || sv.prForge() == "") {
		return D{}
	}
	// The footer's clicks (the Git panel, Changes, the pull request) act on the
	// session it follows. Another pane's items are the same text under widgets
	// of their own, which take no click, so that pane cannot open the other's.
	followed := sv.ID == f.shown.sessionID
	suffix := ""
	if !followed {
		suffix = "@" + sv.ID
		for _, s := range []*footerSlot{ft.checkout, ft.changes} {
			if s != nil {
				s.Pane = suffix
			}
		}
		// nor may they look as if they did: no hover fill, no tooltip
		gtx = gtx.Disabled()
	}
	tail, reserve := u.crumbsTail(gtx, th, sv, in, ft, followed, size)
	var left []layout.FlexChild
	if ft.checkout != nil {
		names, _ := u.model.projectNamesAndPaths()
		if name := names[sv.projectID]; name != "" {
			left = append(left, layout.Rigid(func(gtx C) D { return crumbText(gtx, th, icFolder, name, size) }), ui.Gap(chatCrumbGap))
		}
		ic := icFolder
		if in.git.Branch != "" {
			ic = icBranch
		}
		link := followed && f.git != nil && in.inRepository()
		left = append(left, layout.Rigid(func(gtx C) D {
			// the branch truncates first, so what follows it is never cut
			gtx.Constraints.Max.X = max(0, gtx.Constraints.Max.X-reserve)
			return f.crumb(gtx, th, "checkout"+suffix, ic, *ft.checkout, link, size)
		}))
	}
	left = append(left, tail...)
	return layout.Inset{Top: chatCrumbsPad, Bottom: chatCrumbsPad, Left: chatComposerPadX, Right: chatComposerPadX}.Layout(gtx, func(gtx C) D {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx, left...)
	})
}

// crumbsTail is what follows the branch, the changes item and the pull
// request, laid out ahead of it, and the room they take with their gaps.
func (u *window) crumbsTail(gtx C, th *ui.Theme, sv sessionView, in footerInput, ft chatFooter, followed bool, size unit.Sp) ([]layout.FlexChild, int) {
	var items []layout.Widget
	if ft.changes != nil {
		items = append(items, func(gtx C) D { return u.footer.crumbChanges(gtx, th, *ft.changes, in.git, followed, size) })
	}
	if sv.pr != nil && sv.prForge() != "" {
		items = append(items, func(gtx C) D { return u.chatPRBadge(gtx, th, sv, followed, size) })
	}
	gtx.Constraints.Min = image.Point{}
	var tail []layout.FlexChild
	room := 0
	for i, item := range items {
		m := op.Record(gtx.Ops)
		d := item(gtx)
		call := m.Stop()
		if i > 0 || ft.checkout != nil {
			tail, room = append(tail, ui.Gap(chatCrumbGap)), room+gtx.Dp(ui.Space(chatCrumbGap))
		}
		tail, room = append(tail, layout.Rigid(func(gtx C) D { call.Add(gtx.Ops); return d })), room+d.Size.X
	}
	return tail, room
}

// chatPRBadge is the session's pull request on the composer's line: a click
// opens it where its row's menu does, under a tooltip of its title. Another
// pane's takes no click.
func (u *window) chatPRBadge(gtx C, th *ui.Theme, sv sessionView, followed bool, size unit.Sp) D {
	w := u.footer.w("pr@" + sv.ID)
	logo := th.MutedForeground
	badge := func(gtx C) D { return prBadge(gtx, th, &sv, logo, size) }
	if followed {
		if w.click.Clicked(gtx) {
			u.openPR(sv.prTarget())
		}
		if w.click.Hovered() {
			logo = th.Foreground
		}
		draw := badge
		badge = func(gtx C) D { return w.click.Layout(gtx, draw) }
	}
	tip := sv.prTip()
	if tip == "" {
		return badge(gtx)
	}
	return th.Tooltip(u.footer.root, &w.tip, tip).Layout(gtx, badge)
}

// crumb is a footer item drawn as a line of text under a tooltip, muted and
// lit on hover when it is a link.
func (f *footer) crumb(gtx C, th *ui.Theme, id string, ic icons.Glyph, s footerSlot, link bool, size unit.Sp) D {
	w := f.w(id)
	body := func(gtx C) D {
		fg := th.MutedForeground
		if link && w.click.Hovered() {
			fg = th.Foreground
		}
		gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(checkoutMaxWidth))
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx C) D { return ic.Layout(gtx, chatCrumbGlyph, fg) }),
			ui.Gap(1.5),
			layout.Rigid(func(gtx C) D {
				name := th.Text(size, s.Text).In(fg).Truncated().Layout
				if s.Sync == "" {
					return name(gtx)
				}
				return nameThenTail(gtx, name, th.Text(size, s.Sync).Mono().Muted().Layout)
			}),
		)
	}
	if !link {
		return th.Tooltip(f.root, &w.tip, s.Hint).Layout(gtx, body)
	}
	return f.tour.Anchor(gtx, worktreesBranch, func(gtx C) D {
		return th.Tooltip(f.root, &w.tip, s.Hint).Layout(gtx, func(gtx C) D { return w.click.Layout(gtx, body) })
	})
}

// crumbChanges is the changes after the branch: the conflicts while there are
// any, else the line counts in size, with no fill at rest and the kit's hover
// fill under the pointer. Its click opens Changes, for the session the footer
// follows. It is never drawn pressed, as the Changes button of the footer is
// while Changes is on the stage: on this line a lit item reads as a button
// switched on for no reason.
func (f *footer) crumbChanges(gtx C, th *ui.Theme, s footerSlot, git backend.DiffStats, followed bool, size unit.Sp) D {
	w := f.w(s.ID + s.Pane)
	chip := func(gtx C) D {
		return th.Tooltip(f.root, &w.tip, i18n.T("shell.footerBar.reviewChanges")).Layout(gtx, func(gtx C) D {
			// The hover fill grows outward from the text: the item takes the room
			// of its text alone, so the text stands where the left side's does,
			// chatFootPad in from the box's edge.
			padX, padY := gtx.Dp(chatChangesPadX), gtx.Dp(chatChangesPadY)
			m := op.Record(gtx.Ops)
			out := op.Offset(image.Pt(-padX, -padY)).Push(gtx.Ops)
			d := w.click.Layout(gtx, func(gtx C) D {
				var bg color.NRGBA
				if w.click.Hovered() {
					bg = th.Over(ui.Alpha(th.Accent, ui.GhostHoverFill))
				}
				return layout.Background{}.Layout(gtx,
					func(gtx C) D {
						if followed {
							area := clip.Rect{Max: gtx.Constraints.Min}.Push(gtx.Ops)
							pointer.CursorPointer.Add(gtx.Ops)
							area.Pop()
						}
						return ui.FillIf(gtx, bg, ui.RadiusLG)
					},
					func(gtx C) D {
						return layout.Inset{Left: chatChangesPadX, Right: chatChangesPadX, Top: chatChangesPadY, Bottom: chatChangesPadY}.Layout(gtx, func(gtx C) D {
							if len(git.Conflicted) > 0 {
								return changesBadge(th, git)(gtx)
							}
							stat := th.DiffStat(git.Added, git.Deleted)
							stat.Size = size
							return stat.Layout(gtx)
						})
					},
				)
			})
			out.Pop()
			call := m.Stop()
			call.Add(gtx.Ops)
			return D{Size: image.Pt(d.Size.X-2*padX, d.Size.Y-2*padY), Baseline: d.Baseline - padY}
		})
	}
	if !followed {
		return chip(gtx)
	}
	return f.tour.Anchor(gtx, tourReviewChip, chip)
}

// crumbText is an icon and a name in muted text, with no action.
func crumbText(gtx C, th *ui.Theme, ic icons.Glyph, text string, size unit.Sp) D {
	return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(func(gtx C) D { return ic.Layout(gtx, chatCrumbGlyph, th.MutedForeground) }),
		ui.Gap(1.5),
		layout.Rigid(th.Text(size, text).Muted().Layout),
	)
}

// modelChip is the chip of the model and its effort: the two choices in
// force, and the panel that sets either (chat_picker.go). While the agent
// works it takes no click and says why.
func (u *window) modelChip(gtx C, th *ui.Theme, p *chatPane, sv sessionView, working bool) D {
	var opts chatPicks
	if o, ok := u.model.chat.optionOf(sv.ID, api.OptionModel); ok {
		opts.model = &o
	}
	if o, ok := u.model.chat.optionOf(sv.ID, api.OptionEffort); ok {
		opts.effort = &o
	}
	pick := func(optionID, value string) { u.setChatOption(sv.ID, optionID, value) }
	return u.picksChip(gtx, th, p, sv.Kind, opts, pick, working)
}

// chatPicks is the model and the effort on offer, nil for one that is not.
type chatPicks struct{ model, effort *backend.ChatOption }

// picksChip is modelChip over opts, pick taking what is chosen in its panel.
func (u *window) picksChip(gtx C, th *ui.Theme, p *chatPane, kind string, picks chatPicks, pick func(optionID, value string), working bool) D {
	var opts []backend.ChatOption
	var names []string
	for _, o := range []*backend.ChatOption{picks.model, picks.effort} {
		if o == nil {
			continue
		}
		opts = append(opts, *o)
		if cur, ok := currentChoice(*o); ok {
			names = append(names, choiceLabel(cur))
		}
	}
	if len(opts) == 0 {
		return D{}
	}
	// Nothing picked and nothing preferred: the provider's own default.
	if len(names) == 0 {
		names = []string{i18n.T("chat.start.defaultModel")}
	}
	var glyph icons.Glyph = icEffort
	title := optionTitle(opts[0])
	if opts[0].Category == api.OptionModel {
		glyph = nil
	}
	if len(opts) == 2 {
		title = i18n.T("chat.option.modelEffort")
	}
	content := optionContent(glyph, strings.Join(names, " · "))
	w := u.footer.w(chipModel)
	if working {
		// an open panel nothing draws would reopen as the turn ends
		p.picker.panel.Close()
		return th.Tooltip(&u.root, &w.tip, i18n.T("chat.option.busy")).Layout(gtx, func(gtx C) D {
			return buttonFace(gtx, th, true, false, true, content)
		})
	}
	pk := &p.picker
	if !pk.panel.Opened() {
		pk.fresh = true
	}
	width := pickerModelW + pickerEffortW + pickerChrome
	if len(opts) == 1 && opts[0].Category == api.OptionEffort {
		width = pickerEffortW + pickerChrome - 1
	}
	panel := th.DropdownPanel(&u.root, &pk.panel, width, func(gtx C, pth *ui.Theme) D { return u.modelPanel(gtx, pth, p, kind, picks, pick) })
	panel.MaxHeight = pickerMaxH
	panel = panel.OverBox(&p.boxTop)
	return th.Tooltip(&u.root, &w.tip, title).Layout(gtx, func(gtx C) D {
		return panel.Layout(gtx, func(gtx C) D { return buttonFace(gtx, th, true, pk.panel.Opened(), false, content) })
	})
}

// modeChip is the chip of the mode in force, under lich's name for the
// option, with a bolt and its name in the rainbow while it is a dangerous one.
func (u *window) modeChip(gtx C, th *ui.Theme, p *chatPane, sv sessionView, working bool) D {
	opt, ok := u.model.chat.optionOf(sv.ID, api.OptionMode)
	if !ok {
		return D{}
	}
	cur, _ := currentChoice(opt)
	content := optionContent(modeIcon(sv.Kind, cur), modeLabel(sv.Kind, cur))
	if cur.Danger {
		content = rainbowContent(modeLabel(sv.Kind, cur))
	}
	return u.optionChip(gtx, th, p, chipMode, i18n.T("chat.option.mode"), working, content, func() []ui.MenuEntry {
		return u.modeEntries(sv, opt, p.optionMenu(chipMode))
	})
}

// optionChip draws content as a chip under a tooltip naming it, opening a menu
// of entries on a click; disabled, with the reason as its tooltip, while the
// agent works.
func (u *window) optionChip(gtx C, th *ui.Theme, p *chatPane, id, title string, working bool, content footerContent, entries func() []ui.MenuEntry) D {
	w := u.footer.w(id)
	if working {
		p.optionMenu(id).Close()
		return th.Tooltip(&u.root, &w.tip, i18n.T("chat.option.busy")).Layout(gtx, func(gtx C) D {
			return buttonFace(gtx, th, true, false, true, content)
		})
	}
	menu := p.optionMenu(id)
	return th.Tooltip(&u.root, &w.tip, title).Layout(gtx, func(gtx C) D {
		return th.DropdownMenu(&u.root, menu, entries()).OverBox(&p.boxTop).Layout(gtx, func(gtx C) D {
			return buttonFace(gtx, th, true, menu.Opened(), false, content)
		})
	})
}

// modeEntries is the mode's menu: each choice with its glyph and what it does
// there, the one in force checked, a dangerous one in the rainbow. menu is
// closed by a choice, which a radio item otherwise keeps open.
func (u *window) modeEntries(sv sessionView, opt backend.ChatOption, menu *ui.MenuState) []ui.MenuEntry {
	entries := make([]ui.MenuEntry, len(opt.Choices))
	for i, c := range opt.Choices {
		e := ui.MenuEntry{Kind: ui.MenuRadioItem, Label: modeLabel(sv.Kind, c), Detail: modeDetail(sv.Kind, c), Checked: c.ID == opt.Current, Rainbow: c.Danger, OnClick: func() {
			menu.Close()
			u.setChatOption(sv.ID, opt.ID, c.ID)
		}}
		if c.Danger {
			e.Lead = rainbowBolt(u.theme)
		} else {
			e.Icon = modeIcon(sv.Kind, c)
		}
		entries[i] = e
	}
	return entries
}

func (u *window) setChatOption(id, optionID, value string) {
	go func() { u.chatFailed(u.client.For(id).ChatSetOption(u.ctx, id, optionID, value)) }()
}

// optionContent is a glyph, when there is one, the choice's name cut at
// modelMaxWidth and a chevron.
func optionContent(glyph icons.Glyph, text string) footerContent {
	return func(gtx C, th *ui.Theme, fg color.NRGBA) D {
		var mark layout.Widget
		if glyph != nil {
			mark = func(gtx C) D { return glyph.Layout(gtx, footerGlyph, fg) }
		}
		return chipFace(gtx, fg, mark, th.Text(ui.TextXS, text).In(fg))
	}
}

// chipFace lays out a choice's chip: glyph, name cut at modelMaxWidth and a
// chevron in fg.
func chipFace(gtx C, fg color.NRGBA, glyph layout.Widget, name ui.LabelStyle) D {
	gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(modelMaxWidth))
	lead := []layout.FlexChild{}
	if glyph != nil {
		lead = append(lead, layout.Rigid(glyph), ui.Gap(1.5))
	}
	return layout.Flex{Alignment: layout.Middle}.Layout(gtx, append(lead,
		// flexed, so the name is cut short of the chevron
		layout.Flexed(1, func(gtx C) D {
			gtx.Constraints.Min.X = 0
			return name.Truncated().Layout(gtx)
		}),
		ui.Gap(1),
		layout.Rigid(func(gtx C) D { return icPullDown.Layout(gtx, chatCrumbGlyph, fg) }),
	)...)
}

// currentChoice is the choice of opt in force; with none listed under that
// id, one named by the id alone.
func currentChoice(opt backend.ChatOption) (backend.ChatChoice, bool) {
	if i := slices.IndexFunc(opt.Choices, func(c backend.ChatChoice) bool { return c.ID == opt.Current }); i >= 0 {
		return opt.Choices[i], true
	}
	return backend.ChatChoice{ID: opt.Current}, false
}

// choiceLabel is the provider's name for a choice, or for one it sends by id
// alone the name lich gives the ids it knows.
func choiceLabel(c backend.ChatChoice) string {
	if c.Label != "" {
		return c.Label
	}
	switch strings.ToLower(c.ID) {
	case "default", "manual":
		return i18n.T("chat.choice.manual")
	case "acceptedits":
		return i18n.T("chat.choice.acceptEdits")
	case "dontask":
		return i18n.T("chat.choice.preApproved")
	case "plan":
		return i18n.T("chat.choice.plan")
	case "auto":
		return i18n.T("chat.choice.auto")
	case "bypasspermissions", "yolo", ":danger-full-access":
		return i18n.T("chat.choice.yolo")
	case ":read-only":
		return i18n.T("chat.choice.readOnly")
	case ":workspace":
		return i18n.T("chat.choice.workspace")
	}
	return c.ID
}

// optionTitle is the chip's tooltip: the provider's name for the option, or
// the category's.
func optionTitle(opt backend.ChatOption) string {
	if opt.Label != "" {
		return opt.Label
	}
	switch opt.Category {
	case api.OptionModel:
		return i18n.T("chat.option.model")
	case api.OptionEffort:
		return i18n.T("chat.option.effort")
	}
	return i18n.T("chat.option.mode")
}
