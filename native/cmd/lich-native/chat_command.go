package main

import (
	"image"
	"strings"
	"time"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/op/paint"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

// chatCommandLines is how much of a shell command's output shows before the
// rest opens on a click.
const chatCommandLines = 20

// isCommand is whether it is a command the person ran after "!", in a chat
// whose provider runs it: a file attached makes the line a message.
func isCommand(it backend.ChatItem, runsShell bool) bool {
	return runsShell && it.Kind == api.ItemUser && strings.HasPrefix(it.Text, chatShellMark) && len(it.Files) == 0
}

// chatCommand is the person's own shell command, in their message's place: the
// command, what it printed under it, and how long it took by its time.
func (u *window) chatCommand(gtx C, th *ui.Theme, p *chatPane, c *chatCopy, r chatRow) D {
	text := commandText(r.item)
	return c.hover(gtx, func(gtx C, over bool) D {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx C) D {
				return chatBalloon(gtx, th, func(gtx C) D { return chatCommandBody(gtx, th.On(th.Accent), p, r, text) })
			}),
			ui.VGap(1),
			layout.Rigid(func(gtx C) D {
				return layout.E.Layout(gtx, func(gtx C) D {
					return u.chatStampRow(gtx, th, c, text, func(gtx C) D {
						return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
							layout.Rigid(func(gtx C) D { return chatCommandTook(gtx, th, r) }),
							layout.Rigid(func(gtx C) D { return u.chatDatedStamp(gtx, th, p, r.item) }),
						)
					}, over, true)
				})
			}),
		)
	})
}

// commandText is the command the person's message it ran, without its mark.
func commandText(it backend.ChatItem) string {
	return strings.TrimSpace(strings.TrimPrefix(it.Text, chatShellMark))
}

func chatCommandBody(gtx C, th *ui.Theme, p *chatPane, r chatRow, text string) D {
	failed := r.call != nil && r.call.State == api.ToolFailed
	ink := th.MutedForeground
	if failed {
		ink = th.Destructive
	}
	command := th.Text(ui.TextSM, expandTabs(text)).Mono().Weight(font.Medium).Wrapped()
	if r.live {
		// The band lights toward Foreground, so the command runs muted to show it.
		command = command.Muted().Shimmer()
	}
	rows := []layout.FlexChild{layout.Rigid(func(gtx C) D {
		return layout.Flex{}.Layout(gtx,
			layout.Rigid(func(gtx C) D {
				// The glyph stands on the first line of a command that wraps.
				return layout.Inset{Top: ui.Space(0.75)}.Layout(gtx, func(gtx C) D { return icToolRun.Layout(gtx, ui.Space(3.5), ink) })
			}),
			ui.Gap(2),
			layout.Rigid(command.Layout),
		)
	})}
	out := commandOutput(r.call)
	if out == "" {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
	}
	more := p.fold("out:" + r.item.ID)
	more.update(gtx)
	lines := strings.Split(out, "\n")
	hidden := len(lines) - chatCommandLines
	if hidden > 0 && !more.open {
		lines = lines[:chatCommandLines]
	}
	rows = append(rows, ui.VGap(2))
	for _, l := range lines {
		rows = append(rows, layout.Rigid(th.Text(ui.TextXS, expandTabs(l)).Mono().In(ink).Wrapped().Layout))
	}
	if hidden > 0 {
		rows = append(rows, layout.Rigid(func(gtx C) D { return chatCommandMore(gtx, th, more, hidden) }))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
}

// commandOutput is what call printed, whole; a failure that printed nothing
// says it failed.
func commandOutput(call *backend.ChatToolCall) string {
	if call == nil {
		return ""
	}
	out := strings.Trim(call.Output, "\n")
	if out == "" && call.State == api.ToolFailed {
		return i18n.T("chat.view.toolFailed")
	}
	return out
}

// chatCommandMore opens the lines of a command's output past the head, or
// shuts them again.
func chatCommandMore(gtx C, th *ui.Theme, more *chatFold, hidden int) D {
	text := i18n.T("chat.view.shellMore", i18n.Args{"count": hidden})
	if more.open {
		text = i18n.T("chat.view.shellLess")
	}
	return layout.Inset{Top: ui.Space(1.5)}.Layout(gtx, func(gtx C) D {
		return more.click.Layout(gtx, func(gtx C) D {
			fg := th.MutedForeground
			if more.click.Hovered() {
				fg = th.Foreground
			}
			return th.Text(ui.TextXS, text).In(fg).Layout(gtx)
		})
	})
}

// chatCommandTook is how long the command has run or ran, from the person's
// message: Claude Code tells of the call only once it ended. Nothing under a
// second, or where a time is missing.
func chatCommandTook(gtx C, th *ui.Theme, r chatRow) D {
	if r.item.At <= 0 {
		return D{}
	}
	start := time.UnixMilli(r.item.At)
	var took time.Duration
	switch {
	case r.live:
		chatTick(gtx, start)
		took = gtx.Now.Sub(start)
	case r.call != nil && r.call.Ended > 0:
		took = time.UnixMilli(r.call.Ended).Sub(start)
	}
	if took < time.Second {
		return D{}
	}
	return th.Text(ui.TextXS, chatElapsed(took)+" · ").Muted().Layout(gtx)
}

// chatBalloon is w on the person's balloon, against the column's right edge,
// its corner by that edge tighter than the others.
func chatBalloon(gtx C, th *ui.Theme, w layout.Widget) D {
	maxW := int(float32(gtx.Constraints.Max.X) * chatUserShare)
	return layout.E.Layout(gtx, func(gtx C) D {
		gtx.Constraints.Min = image.Point{}
		gtx.Constraints.Max.X = maxW
		return layout.Background{}.Layout(gtx,
			func(gtx C) D {
				r, tip := gtx.Dp(ui.RadiusXL), gtx.Dp(ui.RadiusSM)
				box := clip.RRect{Rect: image.Rectangle{Max: gtx.Constraints.Min}, NW: r, NE: r, SW: r, SE: tip}
				paint.FillShape(gtx.Ops, th.Accent, box.Op(gtx.Ops))
				return D{Size: gtx.Constraints.Min}
			},
			func(gtx C) D {
				return layout.Inset{Top: ui.Space(3), Bottom: ui.Space(3), Left: ui.Space(4), Right: ui.Space(4)}.Layout(gtx, w)
			})
	})
}
