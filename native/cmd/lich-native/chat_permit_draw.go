package main

import (
	"image"
	"strconv"
	"strings"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
	"github.com/lichdotdev/lich/native/ui/icons"
)

// chatPermitShare is how much of the pane's height what a permission asks
// about may take before it scrolls, so its answers stay in view.
const chatPermitShare = 0.4

// chatPermitEdge is how far the box's edge leans to ToneWait.
const chatPermitEdge = 0.4

// codexPermissionsTool names Codex's request to reach past its sandbox, which
// is no tool (internal/chat/codex_question.go).
const codexPermissionsTool = "request_permissions"

// chatPermitPad is the box's inner room, the composer's, so its text starts
// where the conversation's and the composer's do.
var chatPermitPad = chatComposerPadX

// chatPermitBar is how far into the box's padding its scrollbar reaches: the
// bar stands in the middle of it, clear of the text and of the amber edge.
var chatPermitBar = (chatPermitPad + ui.ThinScrollbarWidth) / 2

var icPermitDenied = icons.Lucide("ban")

// chatAskHeadH is the height of a waiting box's head line.
var chatAskHeadH = ui.Space(7)

// chatAskBox is a box that waits on the person, a permission's or a
// question's: raised, its edge leaning to ToneWait.
func chatAskBox(th *ui.Theme) layout.Widget {
	return func(gtx C) D {
		d := ui.Fill(gtx, th.Surface, ui.RadiusXL)
		ui.InsetBorder(gtx, d.Size, gtx.Dp(ui.RadiusXL), ui.MixOKLab(th.Surface, th.ToneWait, chatPermitEdge))
		return d
	}
}

// chatAskDotSize is the dot ui.StatusDot draws inside its box.
const chatAskDotSize unit.Dp = 7

// chatAskDot is a waiting box's dot, standing on the column of what is under
// it rather than in the middle of its own box.
func chatAskDot(gtx C, th *ui.Theme) D {
	size := gtx.Dp(chatAskDotSize)
	defer op.Offset(image.Pt(-(gtx.Dp(ui.StatusDotBox)-size)/2, 0)).Push(gtx.Ops).Pop()
	d := ui.StatusDot(gtx, th.ToneWait)
	d.Size.X = size
	return d
}

// chatAskHead is what differs between a waiting box in a chat and in a
// channel: the mark before its words, who asks, and a channel's tabs when
// several members wait, the plan asked about and the keys' own handling.
type chatAskHead struct {
	mark, tabs, plan func(C, *ui.Theme) D
	who              string
	keys             func(C)
}

// act runs keys where the box is drawn, so Tab reaches it in its place.
func (h chatAskHead) act(gtx C) {
	if h.keys != nil {
		h.keys(gtx)
	}
}

// top is what stands over the head's line.
func (h chatAskHead) top(th *ui.Theme) layout.FlexChild {
	return layout.Rigid(func(gtx C) D {
		h.act(gtx)
		if h.tabs == nil {
			return D{}
		}
		return layout.Inset{Bottom: ui.Space(2)}.Layout(gtx, func(gtx C) D { return h.tabs(gtx, th) })
	})
}

// chatPermitting is the waiting permission's box, over the composer, a gap
// under it; nothing while none waits or a question does.
func (u *window) chatPermitting(gtx C, th *ui.Theme, p *chatPane, sv sessionView) D {
	items := u.model.chat.of(sv.ID)
	it := permissionWaiting(items)
	if it == nil || questionWaiting(items) != nil {
		p.permit.motion.track(gtx.Now, false, "")
		return D{}
	}
	p.permit.motion.track(gtx.Now, true, "")
	m := op.Record(gtx.Ops)
	d := layout.Inset{Bottom: ui.Space(2)}.Layout(gtx, func(gtx C) D {
		return u.chatPermission(gtx, th, p, sv, *it, chatAskHead{mark: chatAskDot, who: u.providerName(sv)})
	})
	call := m.Stop()
	defer p.permit.motion.push(gtx, d.Size, 0)()
	call.Add(gtx.Ops)
	return d
}

// chatPermission is the box: who asks for what, what it would run or change,
// whole, and the answers under it.
func (u *window) chatPermission(gtx C, th *ui.Theme, p *chatPane, sv sessionView, it backend.ChatItem, head chatAskHead) D {
	box := th.On(th.Raised())
	files := permitFiles(&it.Permission.Tool)
	return layout.Background{}.Layout(gtx,
		chatAskBox(box),
		func(gtx C) D {
			gtx.Constraints.Min = image.Pt(gtx.Constraints.Max.X, 0)
			return layout.Inset{Top: ui.Space(2), Bottom: ui.Space(3), Left: chatPermitPad, Right: chatPermitPad}.Layout(gtx, func(gtx C) D {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					head.top(box),
					layout.Rigid(func(gtx C) D {
						gtx.Constraints.Min.Y = gtx.Dp(chatAskHeadH)
						words := layout.Flexed(1, box.Text(ui.TextSM, permitAsks(head.who, &it.Permission.Tool, len(files))).Weight(font.SemiBold).Wrapped().Layout)
						row := []layout.FlexChild{words}
						if head.mark != nil {
							row = []layout.FlexChild{layout.Rigid(func(gtx C) D { return head.mark(gtx, box) }), ui.Gap(2), words}
						}
						return layout.Flex{Alignment: layout.Middle}.Layout(gtx, row...)
					}),
					ui.VGap(1),
					layout.Rigid(func(gtx C) D { return u.chatPermitBody(gtx, box, p, sv, it, files) }),
					ui.VGap(3),
					layout.Rigid(func(gtx C) D { return chatPermitAnswers(gtx, box, p, it) }),
				)
			})
		})
}

// chatPermitBody is the files' diffs, or the command or target as it came,
// every line of it, behind a scroll past chatPermitShare of the pane.
func (u *window) chatPermitBody(gtx C, th *ui.Theme, p *chatPane, sv sessionView, it backend.ChatItem, files []string) D {
	if p.permit.scrolled != it.ID {
		p.permit.scrolled = it.ID
		p.permit.list.ScrollTo(0)
	}
	gtx.Constraints.Max.Y = min(gtx.Constraints.Max.Y, int(float32(p.slashRoom)*chatPermitShare))
	gtx.Constraints.Min.Y = 0
	return chatBoxScroll(gtx, th, &p.permit.list, max(len(files), 1), func(gtx C, i int) D {
		if len(files) == 0 {
			var lead *icons.Icon
			if kindOf(it.Permission.Tool.Name) == callRan {
				lead = icToolRun
			}
			return chatWell(gtx, th, lead, expandTabs(strings.TrimSpace(it.Permission.Tool.Title)))
		}
		fold := p.fold("permit:" + it.ID + "#" + strconv.Itoa(i))
		return u.chatPermitFile(gtx, th, p, sv, fold, files[i], it.Permission.Tool.Unplaced)
	})
}

// chatBoxScroll is a waiting box's body scrolling, its bar in the box's
// padding.
func chatBoxScroll(gtx C, th *ui.Theme, list *widget.List, n int, row layout.ListElement) D {
	gtx.Constraints.Max.X += gtx.Dp(chatPermitBar)
	list.Axis = layout.Vertical
	return th.ThinScrollArea(list).Layout(gtx, n, func(gtx C, i int) D {
		return layout.Inset{Right: chatPermitBar}.Layout(gtx, func(gtx C) D { return row(gtx, i) })
	})
}

// chatCardWell is w on a well inside a waiting box, th drawing on it.
func chatCardWell(gtx C, th *ui.Theme, w func(C, *ui.Theme) D) D {
	fill, edge := th.CardWell()
	d := w(gtx, th.On(fill))
	if edge.A != 0 {
		ui.InsetBorder(gtx, d.Size, gtx.Dp(ui.RadiusLG), edge)
	}
	return d
}

// chatWell is a command on a well, after lead's glyph when it has one.
func chatWell(gtx C, th *ui.Theme, lead *icons.Icon, command string) D {
	gtx.Constraints.Min.X = gtx.Constraints.Max.X
	return chatCardWell(gtx, th, func(gtx C, well *ui.Theme) D {
		return layout.Background{}.Layout(gtx, func(gtx C) D { return ui.Fill(gtx, well.Surface, ui.RadiusLG) }, func(gtx C) D {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return layout.Inset{Left: ui.Space(3), Right: ui.Space(3), Top: ui.Space(2), Bottom: ui.Space(2)}.Layout(gtx, func(gtx C) D {
				var row []layout.FlexChild
				if lead != nil {
					row = append(row, layout.Rigid(func(gtx C) D { return lead.Layout(gtx, ui.Space(3.5), well.MutedForeground) }), ui.Gap(2))
				}
				row = append(row, layout.Flexed(1, well.Text(ui.TextXS, command).Mono().Wrapped().Layout))
				return layout.Flex{}.Layout(gtx, row...)
			})
		})
	})
}

// chatPermitFile is one file of the ask, an edit's line over its whole diff.
func (u *window) chatPermitFile(gtx C, th *ui.Theme, p *chatPane, sv sessionView, f *chatFold, diff string, unplaced bool) D {
	if f.diff == nil {
		f.diff = &chatEditDiff{whole: true}
	}
	_, added, deleted, body := splitDiff(diff)
	t := &backend.ChatToolCall{Diff: diff}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx C) D {
			return layout.Inset{Top: chatEditPadY, Bottom: chatEditPadY}.Layout(gtx, func(gtx C) D {
				return chatEditLine(gtx, th, f, t, editPath(t, sv.path), false, added, deleted, false, nil)
			})
		}),
		layout.Rigid(func(gtx C) D {
			if len(body) == 0 {
				return D{}
			}
			return chatCardWell(gtx, th, func(gtx C, well *ui.Theme) D {
				return u.chatEditDiff(gtx, well, p, f, diff, body, unplaced)
			})
		}),
	)
}

// chatPermitAnswers are a button per answer the provider offers at the row's
// right, in the provider's order, each with the digit that takes it, the
// suggested one filled, and Esc in the one-time reject it takes.
func chatPermitAnswers(gtx C, th *ui.Theme, p *chatPane, it backend.ChatItem) D {
	perm := it.Permission
	primary := permitSuggested(perm)
	reject := permitOption(perm, api.PermitRejectOnce)
	buttons := []layout.FlexChild{layout.Flexed(1, func(gtx C) D { return D{Size: gtx.Constraints.Min} })}
	for i, o := range perm.Options {
		if i > 0 {
			buttons = append(buttons, ui.Gap(1.5))
		}
		b := th.Button(p.answer(it.ID, o.ID), permitLabel(o))
		if o.ID == reject {
			b.AlsoKeys = "Esc"
		}
		b.Size, b.Variant = ui.SizeSM, ui.VariantSecondary
		if i < permitDigits(perm) {
			b.Keys = strconv.Itoa(i + 1)
		}
		if p.permit.away {
			b.Keys, b.AlsoKeys = "", ""
		}
		if o.ID == primary {
			b.Variant = ui.VariantPrimary
		}
		buttons = append(buttons, layout.Rigid(b.Layout))
	}
	return layout.Flex{Alignment: layout.Middle}.Layout(gtx, buttons...)
}

// permitLabel is the provider's words for a permission's answer, or, for one
// it sends by kind alone (Claude Code, Codex), lich's.
func permitLabel(o api.ChatPermitOption) string {
	if o.Label != "" {
		return o.Label
	}
	switch o.Kind {
	case api.PermitAllowOnce:
		return i18n.T("chat.permit.allowOnce")
	case api.PermitAllowAlways:
		return i18n.T("chat.permit.allowAlways")
	case api.PermitRejectOnce:
		return i18n.T("chat.permit.rejectOnce")
	}
	return o.ID
}

// permitAsks is the box's head: provider and what it asks to do with t, which
// changes files files.
func permitAsks(provider string, t *backend.ChatToolCall, files int) string {
	switch {
	case files > 0 || kindOf(t.Name) == callEdited:
		return i18n.T("chat.permit.edit", i18n.Args{"provider": provider, "count": max(files, 1)})
	case kindOf(t.Name) == callRan:
		return i18n.T("chat.permit.run", i18n.Args{"provider": provider})
	case t.Name == codexPermissionsTool:
		return i18n.T("chat.permit.more", i18n.Args{"provider": provider})
	}
	return i18n.T("chat.permit.use", i18n.Args{"provider": provider, "tool": t.Name})
}

// permitFiles is t's diff cut where each file starts: Codex asks about all the
// files of a patch at once.
func permitFiles(t *backend.ChatToolCall) []string {
	if t.Diff == "" {
		return nil
	}
	const head = "diff --git "
	parts := strings.Split("\n"+gitPatch(t.Diff), "\n"+head)
	files := make([]string, 0, len(parts))
	for _, part := range parts[1:] {
		files = append(files, head+strings.TrimSuffix(part, "\n")+"\n")
	}
	if len(files) == 0 {
		return []string{t.Diff}
	}
	return files
}

// chatDenied is a call the person did not allow, in a call's line.
func chatDenied(gtx C, th *ui.Theme, t *backend.ChatToolCall, checkout string) D {
	target := cleanLine(t.Title)
	if t.Diff != "" {
		target = editPath(t, checkout)
	}
	if target == "" {
		target = t.Name
	}
	h := gtx.Dp(chatToolRow)
	gtx.Constraints.Min.Y, gtx.Constraints.Max.Y = h, h
	return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(func(gtx C) D { return icPermitDenied.Layout(gtx, unit.Dp(14), th.MutedForeground) }),
		ui.Gap(2),
		layout.Rigid(th.Text(ui.TextXS, i18n.T("chat.permit.denied")).Muted().Layout),
		ui.Gap(2),
		layout.Flexed(1, func(gtx C) D {
			if t.Diff == "" {
				return th.Text(ui.TextXS, target).Mono().Truncated().Layout(gtx)
			}
			return chatFileName(gtx, th, target, th.Text(ui.TextXS, "").Weight(font.Medium), th.Text(ui.TextXS, "").Muted())
		}),
	)
}
