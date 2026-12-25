package main

import (
	"image"
	"path"
	"strconv"
	"strings"
	"sync"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/gioterm"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

// The files a member's turn changed hang under its last message, on the
// balloons' column: the chat's card, shut until asked, for in a conversation
// of several bots the words lead. The thread carries paths and counts; a
// file's diff is read when its row first opens.

// channelFileKey is a file of one worked line. Message ids are a server's own, so
// the channel tells two apart.
type channelFileKey struct {
	channel string
	message int64
	path    string
}

// channelDiffs are the diffs read so far, by file. A kept diff never changes,
// so one read is for good; a failed read is asked again on the next click.
type channelDiffs struct {
	mu    sync.Mutex
	read  map[channelFileKey]api.ChannelDiff
	asked map[channelFileKey]bool
}

func (d *channelDiffs) get(k channelFileKey) (api.ChannelDiff, bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	diff, ok := d.read[k]
	return diff, ok
}

// readChannelDiff reads k's diff once, from its channel's backend.
func (u *window) readChannelDiff(k channelFileKey) {
	d := u.channels.diffs
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.asked[k] {
		return
	}
	d.asked[k] = true
	client := u.client.For(k.channel)
	go func() {
		diff, err := client.ChannelDiff(u.ctx, api.ChannelDiffOptions{ID: k.channel, MessageID: k.message, Path: k.path})
		d.mu.Lock()
		if err != nil {
			delete(d.asked, k)
		} else {
			d.read[k] = diff
		}
		d.mu.Unlock()
		if err != nil {
			u.toaster.Show(ui.Toast{ID: "bots.failed:" + backend.ErrorText(err), Variant: ui.ToastError, Title: i18n.T("bots.failed"), Description: backend.ErrorText(err)})
		}
		u.model.invalidate()
	}()
}

// channelChanges is the files of the turn worked ends, nothing for none: one
// file its own line, several behind a head that opens the card.
func (u *window) channelChanges(gtx C, th *ui.Theme, c api.Channel, p *chatPane, worked *api.ChannelMessage) D {
	if worked == nil || len(worked.Changes) == 0 {
		return D{}
	}
	id := strconv.FormatInt(worked.ID, 10)
	card := p.fold("changed:" + id)
	one := len(worked.Changes) == 1
	if one {
		card = p.fold("changed:" + id + "#" + worked.Changes[0].Path)
	}
	seat := seatOf(c, worked.Author)
	if card.click.Clicked(gtx) {
		if one && u.terms.linkKeyHeld {
			u.followCodeRef(seat, gioterm.CodeRef{Path: worked.Changes[0].Path})
		} else {
			p.turnFold(gtx, card)
		}
	}
	return layout.Inset{Top: bubbleRunGap, Left: bubbleColumn, Right: bubbleRoom}.Layout(gtx, func(gtx C) D {
		if !card.open {
			return channelChangesShut(gtx, th, card, worked.Changes)
		}
		return chatFilesCard(gtx, th, chatRow{cardTop: true, cardEnd: true}, func(gtx C, th *ui.Theme) D {
			if one {
				return u.channelFile(gtx, th, c, p, card, seat, worked.ID, worked.Changes[0])
			}
			return u.channelFilesOpen(gtx, th, c, p, card, seat, worked)
		})
	})
}

// channelChangesShut is the card shut, as wide as its words: a lone file's
// line, else how many files and their lines.
func channelChangesShut(gtx C, th *ui.Theme, card *chatFold, changes []api.ChannelChange) D {
	on := th.On(th.Raised())
	gtx.Constraints.Min = image.Point{}
	return card.click.Layout(gtx, func(gtx C) D {
		return layout.Background{}.Layout(gtx,
			func(gtx C) D { return ui.Fill(gtx, on.Surface, ui.RadiusXL) },
			func(gtx C) D {
				// the open card's row and its 4 around, so opening moves nothing over it
				pad := layout.Inset{Top: ui.Space(1) + chatEditPadY, Bottom: ui.Space(1) + chatEditPadY, Left: chatCardRowPad, Right: chatCardRowPad}
				return pad.Layout(gtx, func(gtx C) D { return channelChangesLine(gtx, on, changes) })
			})
	})
}

func channelChangesLine(gtx C, th *ui.Theme, changes []api.ChannelChange) D {
	added, deleted := channelChangeTotals(changes)
	chevron := layout.Rigid(func(gtx C) D { return icChatClosed.Layout(gtx, ui.Space(3), th.MutedForeground) })
	stat := layout.Rigid(th.DiffStat(added, deleted).Layout)
	if len(changes) > 1 {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(th.Text(ui.TextXS, chatFilesCount(len(changes))).Muted().Weight(font.SemiBold).Layout),
			ui.Gap(2), stat, ui.Gap(2), chevron)
	}
	dir, name := path.Split(changes[0].Path)
	return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(th.FileIcon(changes[0].Path, ui.Space(3.5)).Layout),
		ui.Gap(2),
		// flexed so a long path is cut before the counts; with no minimum it
		// still takes only its words
		layout.Flexed(1, func(gtx C) D {
			gtx.Constraints.Min.X = 0
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(th.Text(ui.TextXS, name).Weight(font.Medium).Truncated().Layout),
				ui.Gap(2),
				layout.Rigid(th.Text(ui.TextXS, strings.TrimSuffix(dir, "/")).Muted().Truncated().Layout),
			)
		}),
		ui.Gap(2), stat, ui.Gap(2), chevron)
}

func channelChangeTotals(changes []api.ChannelChange) (added, deleted int) {
	for _, c := range changes {
		added, deleted = added+c.Added, deleted+c.Removed
	}
	return added, deleted
}

// channelFilesOpen is the chat's card: its head, which shuts it, each file,
// and past chatFilesShown the line that shows the rest.
func (u *window) channelFilesOpen(gtx C, th *ui.Theme, c api.Channel, p *chatPane, card *chatFold, seat string, worked *api.ChannelMessage) D {
	changes := worked.Changes
	// One more is as tall as the line that would hide it.
	shown := len(changes)
	if shown > chatFilesShown+1 {
		shown = chatFilesShown
	}
	rows := func(from, to int) []layout.FlexChild {
		var out []layout.FlexChild
		for _, ch := range changes[from:to] {
			f := p.fold("changed:" + strconv.FormatInt(worked.ID, 10) + "#" + ch.Path)
			out = append(out, layout.Rigid(func(gtx C) D { return u.channelFile(gtx, th, c, p, f, seat, worked.ID, ch) }))
		}
		return out
	}
	head := layout.Rigid(func(gtx C) D {
		added, deleted := channelChangeTotals(changes)
		return chatBleedLine(gtx, th, &card.click, func(gtx C) D {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(th.Text(ui.TextXS, chatFilesCount(len(changes))).Muted().Weight(font.SemiBold).Layout),
				ui.Gap(1.5),
				layout.Rigid(func(gtx C) D { return icChatOpen.Layout(gtx, ui.Space(3.5), th.MutedForeground) }),
				ui.FlexSpace(),
				layout.Rigid(th.DiffStat(added, deleted).Layout),
			)
		})
	})
	all := append([]layout.FlexChild{head}, rows(0, shown)...)
	if hidden := len(changes) - shown; hidden > 0 {
		run := "changed-rest:" + strconv.FormatInt(worked.ID, 10)
		rest := p.fold(run)
		all = append(all,
			layout.Rigid(func(gtx C) D {
				return rest.body.Layout(gtx, rest.open, func(gtx C) D {
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows(shown, len(changes))...)
				})
			}),
			layout.Rigid(func(gtx C) D { return chatFilesRest(gtx, th, p, chatRow{run: run, count: hidden}) }),
		)
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, all...)
}

// channelFile is one file's row, the chat's: a click opens its diff, the arrow
// or a Ctrl+click the file in the seat's checkout. A lone file's click is the
// card's, taken before it gets here.
func (u *window) channelFile(gtx C, th *ui.Theme, c api.Channel, p *chatPane, f *chatFold, seat string, message int64, ch api.ChannelChange) D {
	k := channelFileKey{c.ID, message, ch.Path}
	arrow := f.arrow.Clicked(gtx)
	clicked := f.click.Clicked(gtx) && !arrow
	if arrow || clicked && u.terms.linkKeyHeld {
		u.followCodeRef(seat, gioterm.CodeRef{Path: ch.Path})
	} else if clicked {
		p.turnFold(gtx, f)
	}
	if f.open {
		u.readChannelDiff(k)
	}
	line := chatFileLine{tool: &backend.ChatToolCall{}, file: ch.Path, added: ch.Added, deleted: ch.Removed, diff: true}
	return u.chatFileRow(gtx, th, f, line, func(gtx C) D { return u.channelDiff(gtx, th, p, f, k) })
}

// holdOpening keeps the thread where it stands while a card or a row opens at
// its end, so it opens under the line clicked instead of pushing it up.
func (s *channelsScreen) holdOpening(gtx C, p *chatPane) {
	if p.refold {
		p.refold, s.holdUntil = false, gtx.Now.Add(ui.CollapseDuration)
	}
	if p.held && gtx.Now.Before(s.holdUntil) {
		p.list.Position.BeforeEnd = true
		gtx.Execute(op.InvalidateCmd{})
	}
}

// channelDiff is a file's kept diff once read, and a line saying so when lich
// kept only part of it.
func (u *window) channelDiff(gtx C, th *ui.Theme, p *chatPane, f *chatFold, k channelFileKey) D {
	d, ok := u.channels.diffs.get(k)
	if !ok {
		return D{}
	}
	var edits []backend.ChatItem
	var body []string
	for _, diff := range d.Diffs {
		edits = append(edits, backend.ChatItem{Tool: &backend.ChatToolCall{Diff: diff}})
		_, _, _, lines := splitDiff(diff)
		body = append(body, lines...)
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx C) D {
			if len(edits) == 0 {
				return D{}
			}
			return u.chatEditDiff(gtx, th.On(th.Background), p, f, joinDiffs(edits), body, d.Unplaced)
		}),
		layout.Rigid(func(gtx C) D {
			if !d.Cut {
				return D{}
			}
			return layout.Inset{Top: chatEditPadY, Bottom: chatEditPadY}.Layout(gtx, th.Text(ui.TextXS, i18n.T("bots.channels.diffCut")).Muted().Layout)
		}),
	)
}
