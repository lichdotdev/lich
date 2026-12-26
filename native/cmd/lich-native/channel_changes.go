package main

import (
	"image"
	"maps"
	"path"
	"strconv"
	"strings"
	"sync"
	"time"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/gioterm"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

// The files a member's turn changed hang under its last message, or under its
// worked line when it sent none, on the balloons' column: the chat's card, shut until asked, for in a conversation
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
	mu   sync.Mutex
	read map[channelFileKey]api.ChannelDiff
	// landed are reads not drawn yet, taken in at the start of a frame so the
	// thread can be held before one grows a row.
	landed map[channelFileKey]api.ChannelDiff
	// asked is every read started, true once it failed
	asked map[channelFileKey]bool
}

// take moves in the reads that landed, and reports whether any did.
func (d *channelDiffs) take() bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	took := len(d.landed) > 0
	maps.Copy(d.read, d.landed)
	clear(d.landed)
	return took
}

// retry lets the next frame that wants k ask again for a read that failed.
func (d *channelDiffs) retry(k channelFileKey) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.asked[k] {
		delete(d.asked, k)
	}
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
	if _, asked := d.asked[k]; asked {
		return
	}
	d.asked[k] = false
	client := u.client.For(k.channel)
	go func() {
		diff, err := client.ChannelDiff(u.ctx, api.ChannelDiffOptions{ID: k.channel, MessageID: k.message, Path: k.path})
		d.mu.Lock()
		if err != nil {
			d.asked[k] = true
		} else {
			d.landed[k] = diff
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
	opener := u.changesSession(c, worked.Author)
	// open, a lone file's line takes its own click, and its arrow's
	if !(one && card.open) && card.click.Clicked(gtx) {
		if one && u.terms.linkKeyHeld {
			u.followCodeRef(opener, gioterm.CodeRef{Path: worked.Changes[0].Path})
		} else {
			p.turnFold(gtx, card)
		}
	}
	return layout.Inset{Top: bubbleRunGap, Left: bubbleColumn, Right: bubbleRoom}.Layout(gtx, func(gtx C) D {
		if !card.open {
			// Drawn shut, so opening animates: it starts at the shut card's
			// height, and the thread is held before the rows grow.
			card.body.Layout(gtx, false, chatNothing)
			return channelChangesShut(gtx, th, card, worked.Changes)
		}
		return chatFilesCard(gtx, th, chatRow{cardTop: true, cardEnd: true}, func(gtx C, th *ui.Theme) D {
			if one {
				return u.channelFile(gtx, th, c, p, card, opener, worked.ID, worked.Changes[0])
			}
			return u.channelFilesOpen(gtx, th, c, p, card, opener, worked)
		})
	})
}

// changesSession is the session a turn's files open as: the member, so the open
// file hangs under its row. The sidebar lists no seat, and would hang it under
// whichever bot of that checkout comes first. The seat only where its checkout
// is another, which the paths are relative to.
func (u *window) changesSession(c api.Channel, member string) string {
	seat := seatOf(c, member)
	own, listed := u.model.sessionViewOf(member)
	if at, seated := u.model.sessionViewOf(seat); listed && (!seated || own.path == at.path) {
		return member
	}
	return seat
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
func (u *window) channelFilesOpen(gtx C, th *ui.Theme, c api.Channel, p *chatPane, card *chatFold, opener string, worked *api.ChannelMessage) D {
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
			out = append(out, layout.Rigid(func(gtx C) D { return u.channelFile(gtx, th, c, p, f, opener, worked.ID, ch) }))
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
	files := rows(0, shown)
	if hidden := len(changes) - shown; hidden > 0 {
		run := "changed-rest:" + strconv.FormatInt(worked.ID, 10)
		rest := p.fold(run)
		files = append(files,
			layout.Rigid(func(gtx C) D {
				return rest.body.Layout(gtx, rest.open, func(gtx C) D {
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows(shown, len(changes))...)
				})
			}),
			layout.Rigid(func(gtx C) D { return chatFilesRest(gtx, th, p, chatRow{run: run, count: hidden}) }),
		)
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, head, layout.Rigid(func(gtx C) D {
		return card.body.Layout(gtx, true, func(gtx C) D { return layout.Flex{Axis: layout.Vertical}.Layout(gtx, files...) })
	}))
}

// channelFile is one file's row, the chat's: a click opens its diff, the arrow
// or a Ctrl+click the file as session opener. A lone file's click is the
// card's, taken before it gets here.
func (u *window) channelFile(gtx C, th *ui.Theme, c api.Channel, p *chatPane, f *chatFold, opener string, message int64, ch api.ChannelChange) D {
	k := channelFileKey{c.ID, message, ch.Path}
	arrow := f.arrow.Clicked(gtx)
	clicked := f.click.Clicked(gtx) && !arrow
	if arrow || clicked && u.terms.linkKeyHeld {
		u.followCodeRef(opener, gioterm.CodeRef{Path: ch.Path})
	} else if clicked {
		u.channels.diffs.retry(k)
		p.turnFold(gtx, f)
	}
	if f.open {
		u.readChannelDiff(k)
	}
	line := chatFileLine{tool: &backend.ChatToolCall{}, file: ch.Path, added: ch.Added, deleted: ch.Removed, diff: true}
	return u.chatFileRow(gtx, th, f, line, func(gtx C) D { return u.channelDiff(gtx, th, p, f, k) })
}

// holdOpening keeps the thread where it stands while a card or a row opens at
// its end, or its diff lands, so it opens under the line clicked instead of
// pushing it up.
func (s *channelsScreen) holdOpening(gtx C, p *chatPane) {
	if took := s.diffs.take(); p.refold || took {
		p.refold, s.holdUntil = false, gtx.Now.Add(ui.CollapseDuration)
	}
	if p.held && !s.holdUntil.IsZero() {
		p.list.Position.BeforeEnd = true
		// held through the first frame past it, the one the fold lands on
		if !gtx.Now.Before(s.holdUntil) {
			s.holdUntil = time.Time{}
		}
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
			return chatCardWell(gtx, th, func(gtx C, well *ui.Theme) D {
				return u.chatEditDiff(gtx, well, p, f, joinDiffs(edits), body, d.Unplaced)
			})
		}),
		layout.Rigid(func(gtx C) D {
			if !d.Cut {
				return D{}
			}
			return layout.Inset{Top: chatEditPadY, Bottom: chatEditPadY}.Layout(gtx, th.Text(ui.TextXS, i18n.T("bots.channels.diffCut")).Muted().Layout)
		}),
	)
}
