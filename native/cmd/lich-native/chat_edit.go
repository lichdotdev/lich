package main

import (
	"image"
	"path"
	"path/filepath"
	"strings"

	"gioui.org/font"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/gioterm"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

// diffNoFile is the side of a unified diff a file created or deleted lacks.
const diffNoFile = "/dev/null"

// chatEditPadY is the room over and under an edit's line, and chatEditBleed how
// far its hover fill runs past it, which starts and ends with the text.
var (
	chatEditPadY  = ui.Space(1.5)
	chatEditBleed = ui.Space(2)
)

// chatEdit is a call that changed a file, or a file a finished turn changed
// with all its edits: one line with the file's type, its path and its counts,
// the diff under it once clicked; a Ctrl+click opens the file instead. While
// the call runs its path shimmers; failed, it says so.
func (u *window) chatEdit(gtx C, th *ui.Theme, p *chatPane, sv sessionView, r chatRow) D {
	t := r.item.Tool
	if t == nil {
		return D{}
	}
	f := p.fold("edit:" + r.item.ID)
	file := editPath(t, sv.path)
	diff, body, added, deleted := t.Diff, []string(nil), 0, 0
	unplaced := t.Unplaced
	if len(r.edits) > 0 {
		diff = joinDiffs(r.edits)
		for _, it := range r.edits {
			unplaced = unplaced || it.Tool.Unplaced
			_, a, d, lines := splitDiff(it.Tool.Diff)
			added, deleted, body = added+a, deleted+d, append(body, lines...)
		}
	} else {
		_, added, deleted, body = splitDiff(diff)
	}
	// the arrow stands on the row, which hears its click too
	arrow := f.arrow.Clicked(gtx)
	if arrow {
		u.followCodeRef(sv.ID, gioterm.CodeRef{Path: file})
	}
	if f.click.Clicked(gtx) && !arrow {
		if p.paths != nil && u.terms.linkKeyHeld && p.paths.Link(file) {
			p.paths.Open(file)
		} else if len(body) > 0 {
			f.open, f.turned = !f.open, gtx.Now
		}
	}
	line := chatFileLine{tool: t, file: file, running: r.live && callRunning(r.item), added: added, deleted: deleted, diff: len(body) > 0}
	return u.chatFileRow(gtx, th, f, line, func(gtx C) D {
		draw := func(gtx C, well *ui.Theme) D { return u.chatEditDiff(gtx, well, p, f, diff, body, unplaced) }
		// one of a turn's files stands in their card, any other on the island
		if r.edits != nil {
			return chatCardWell(gtx, th, draw)
		}
		return draw(gtx, th.On(th.Background))
	})
}

// chatFileLine is what a changed file's line says.
type chatFileLine struct {
	tool           *backend.ChatToolCall
	file           string
	running, diff  bool
	added, deleted int
}

// chatFileRow is a changed file's line, the arrow on it under the pointer, and
// diff under it while f is open.
func (u *window) chatFileRow(gtx C, th *ui.Theme, f *chatFold, l chatFileLine, diff layout.Widget) D {
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx C) D {
			return chatBleedLine(gtx, th, &f.click, func(gtx C) D {
				var open layout.Widget
				if !l.running && (f.click.Hovered() || f.arrow.Hovered()) {
					open = func(gtx C) D { return u.chatEditArrow(gtx, th, f) }
				}
				return chatEditLine(gtx, th, f, l.tool, l.file, l.running, l.added, l.deleted, l.diff, open)
			})
		}),
		layout.Rigid(func(gtx C) D {
			if f.shut(gtx.Now) {
				return f.body.Layout(gtx, false, chatNothing)
			}
			return f.body.Layout(gtx, f.open, func(gtx C) D {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx, ui.VGap(1), layout.Rigid(diff))
			})
		}),
	)
}

// joinDiffs is the diffs of a file's edits one after the other, each with git's
// line, which tells where the next one starts.
func joinDiffs(edits []backend.ChatItem) string {
	if len(edits) == 1 {
		return edits[0].Tool.Diff
	}
	var b strings.Builder
	for _, it := range edits {
		b.WriteString(strings.TrimRight(gitPatch(it.Tool.Diff), "\n") + "\n")
	}
	return b.String()
}

// chatBleedLine is a line of the turn's files, w in the text's column and the
// fill under the pointer chatEditBleed past it each side.
func chatBleedLine(gtx C, th *ui.Theme, click *ui.Clickable, w layout.Widget) D {
	bleed := gtx.Dp(chatEditBleed)
	width := gtx.Constraints.Max.X
	gtx.Constraints.Max.X += 2 * bleed
	gtx.Constraints.Min.X = gtx.Constraints.Max.X
	defer op.Offset(image.Pt(-bleed, 0)).Push(gtx.Ops).Pop()
	d := click.Layout(gtx, func(gtx C) D {
		return layout.Background{}.Layout(gtx, chatEditHoverFill(th, click), func(gtx C) D {
			return layout.Inset{Left: chatEditBleed, Right: chatEditBleed, Top: chatEditPadY, Bottom: chatEditPadY}.Layout(gtx, w)
		})
	})
	return D{Size: image.Pt(width, d.Size.Y)}
}

// chatFilesHead heads the files a finished turn changed: how many, and all
// their lines in the tones; a click opens Changes, as the footer's changes item
// does.
func (u *window) chatFilesHead(gtx C, th *ui.Theme, p *chatPane, r chatRow) D {
	f := p.fold(chatRowKey(r))
	if f.click.Clicked(gtx) {
		u.git.reveal()
	}
	added, deleted := 0, 0
	for _, it := range r.edits {
		_, a, d, _ := splitDiff(it.Tool.Diff)
		added, deleted = added+a, deleted+d
	}
	return chatBleedLine(gtx, th, &f.click, func(gtx C) D {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Flexed(1, ui.Spanning(th.Text(ui.TextXS, chatFilesCount(r.count)).Muted().Weight(font.SemiBold).Layout)),
			ui.Gap(2),
			layout.Rigid(th.DiffStat(added, deleted).Layout),
		)
	})
}

// chatFilesCount is how many files a finished turn changed.
func chatFilesCount(files int) string {
	return i18n.T("chat.done.changed", i18n.Args{"count": files})
}

// chatFilesRest shows the files past chatFilesShown, or hides them again.
func chatFilesRest(gtx C, th *ui.Theme, p *chatPane, r chatRow) D {
	f := p.fold(r.run)
	if f.click.Clicked(gtx) {
		p.turnFold(gtx, f)
	}
	text := i18n.T("chat.done.moreFiles", i18n.Args{"count": r.count})
	if f.open {
		text = i18n.T("chat.view.shellLess")
	}
	return layout.Inset{Top: chatEditPadY, Bottom: chatEditPadY}.Layout(gtx, func(gtx C) D {
		return f.click.Layout(gtx, func(gtx C) D {
			fg := th.MutedForeground
			if f.click.Hovered() {
				fg = th.Foreground
			}
			return th.Text(ui.TextXS, text).In(fg).Layout(gtx)
		})
	})
}

// chatEditHover is how much of Accent the line takes under the pointer, the
// kit's hover fill.
const chatEditHover = 0.6

func chatEditHoverFill(th *ui.Theme, click *ui.Clickable) layout.Widget {
	return func(gtx C) D {
		if !click.Hovered() {
			return D{Size: gtx.Constraints.Min}
		}
		return ui.Fill(gtx, th.Over(ui.Alpha(th.Accent, chatEditHover)), ui.RadiusLG)
	}
}

// chatEditFailure is a failed edit's end: the failed glyph and the first line
// of what the tool answered, which says why, cut to the room left.
func chatEditFailure(gtx C, th *ui.Theme, t *backend.ChatToolCall) D {
	why := cleanLine(t.Output)
	if why == "" {
		why = i18n.T("chat.view.toolFailed")
	}
	gtx.Constraints.Max.X = int(float32(gtx.Constraints.Max.X) * chatEditWhyShare)
	return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(func(gtx C) D { return icToolsFailed.Layout(gtx, ui.Space(3.5), th.Destructive) }),
		ui.Gap(1.5),
		layout.Flexed(1, th.Text(ui.TextXS, why).Mono().In(th.Destructive).Truncated().Layout),
	)
}

// chatEditWhyShare is how much of the line's room a failure's reason may take,
// leaving the file's name in view.
const chatEditWhyShare = 0.5

// chatEditLine is the edit's line: the file's type, its name, its folder
// muted and cut first when the line is short, the chevron while there is a diff
// to show and the pointer is on it or it is open, and at the right the counts
// once done or why it failed. arrow, when set, is what opens the file, before
// the counts.
func chatEditLine(gtx C, th *ui.Theme, f *chatFold, t *backend.ChatToolCall, file string, running bool, added, deleted int, diff bool, arrow layout.Widget) D {
	dir, name := path.Split(file)
	base, folder := th.Text(ui.TextXS, name).Weight(font.Medium), th.Text(ui.TextXS, strings.TrimSuffix(dir, "/")).Muted()
	if running {
		folder, base = folder.Shimmer(), base.Muted().Shimmer()
	}
	return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(th.FileIcon(file, ui.Space(3.5)).Layout),
		ui.Gap(2),
		layout.Rigid(base.Layout),
		ui.Gap(2),
		layout.Flexed(1, func(gtx C) D {
			gtx.Constraints.Min.X = 0
			full, chevron := gtx.Constraints.Max.X, gtx.Dp(ui.Space(3.5))
			gtx.Constraints.Max.X = max(full-chevron-gtx.Dp(ui.Space(1.5)), 0)
			d := folder.Layout(gtx)
			if diff && (f.open || f.click.Hovered()) {
				ic, at := icChatClosed, 0
				if f.open {
					ic = icChatOpen
				}
				if d.Size.X > 0 {
					at = d.Size.X + gtx.Dp(ui.Space(1.5))
				}
				off := op.Offset(image.Pt(at, (d.Size.Y-chevron)/2)).Push(gtx.Ops)
				ic.Layout(gtx, ui.Space(3.5), th.MutedForeground)
				off.Pop()
			}
			d.Size.X = full
			return d
		}),
		ui.Gap(2),
		layout.Rigid(func(gtx C) D {
			if arrow == nil {
				return D{}
			}
			return layout.Inset{Right: ui.Space(2)}.Layout(gtx, arrow)
		}),
		layout.Rigid(func(gtx C) D {
			switch {
			case running:
				return D{}
			case t.State == api.ToolFailed:
				return chatEditFailure(gtx, th, t)
			}
			return th.DiffStat(added, deleted).Layout(gtx)
		}),
	)
}

// chatEditArrow opens a changed file's row in the editor.
func (u *window) chatEditArrow(gtx C, th *ui.Theme, f *chatFold) D {
	label := i18n.T("chat.links.open")
	return th.Tooltip(&u.root, &f.arrowTip, label).Layout(gtx, func(gtx C) D {
		return f.arrow.Layout(gtx, func(gtx C) D {
			semantic.LabelOp(label).Add(gtx.Ops)
			fg := th.MutedForeground
			if f.arrow.Hovered() {
				fg = th.Foreground
			}
			return icOpenCard.Layout(gtx, ui.Space(3.5), fg)
		})
	})
}

// chatEditDiff is the open edit's diff as the Review panel draws it, in the
// editors' code font; a diff it cannot read is its lines as they came.
func (u *window) chatEditDiff(gtx C, th *ui.Theme, p *chatPane, f *chatFold, diff string, body []string, unplaced bool) D {
	if f.diff == nil {
		f.diff = new(chatEditDiff)
	}
	f.diff.conversation, f.diff.unplaced = true, unplaced
	f.diff.build(diff, u.editors.family, chatDiffText)
	cell, err := p.diffCells.height(gtx, u.editors.family, chatDiffText)
	if err != nil || f.diff.fail {
		return chatDiffLines(gtx, th, body)
	}
	f.diff.cellW = p.diffCells.cells.CellW()
	return f.diff.layout(gtx, th, th.Code, cell)
}

// editPath is the file call t changed, as the chat names it: the diff's own
// path, or the call's target without one, made relative to the checkout when
// it lies inside it.
func editPath(t *backend.ChatToolCall, checkout string) string {
	file := diffPath(t.Diff)
	if file == "" {
		file = t.Title
	}
	if checkout != "" && filepath.IsAbs(file) {
		if rel, err := filepath.Rel(checkout, file); err == nil && !strings.HasPrefix(rel, "..") {
			return filepath.ToSlash(rel)
		}
	}
	return file
}

// diffPath is the file a unified diff changes: its new side, or its old one
// for a file it deletes, without git's a/ and b/; "" without a header.
func diffPath(diff string) string {
	from, to := "", ""
	for line := range strings.SplitSeq(diff, "\n") {
		switch {
		case strings.HasPrefix(line, "--- ") && from == "":
			from = strings.TrimSpace(line[4:])
		case strings.HasPrefix(line, "+++ ") && to == "":
			to = strings.TrimSpace(line[4:])
		case strings.HasPrefix(line, "@@"):
			return pickDiffSide(from, to)
		}
	}
	return pickDiffSide(from, to)
}

func pickDiffSide(from, to string) string {
	if to == "" || to == diffNoFile {
		to = from
	}
	if to == diffNoFile {
		return ""
	}
	if rest, ok := strings.CutPrefix(to, "b/"); ok {
		return rest
	}
	rest, _ := strings.CutPrefix(to, "a/")
	return rest
}

// chatFilesCard is row r's slice of the card of a turn's files: the Raised
// fill, rounded at the card's two ends, w inset so its text stands at 12.
func chatFilesCard(gtx C, th *ui.Theme, r chatRow, w func(gtx C, th *ui.Theme) D) D {
	on := th.On(th.Raised())
	inset := layout.Inset{Left: chatCardRowPad, Right: chatCardRowPad}
	radius := gtx.Dp(ui.RadiusXL)
	var top, end int
	if r.cardTop {
		inset.Top, top = ui.Space(1), radius
	}
	if r.cardEnd {
		inset.Bottom, end = ui.Space(1), radius
	}
	return layout.Background{}.Layout(gtx,
		func(gtx C) D {
			box := clip.RRect{Rect: image.Rectangle{Max: gtx.Constraints.Min}, NW: top, NE: top, SW: end, SE: end}
			paint.FillShape(gtx.Ops, on.Surface, box.Op(gtx.Ops))
			return D{Size: gtx.Constraints.Min}
		},
		func(gtx C) D {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return inset.Layout(gtx, func(gtx C) D { return w(gtx, on) })
		},
	)
}

// chatCardRowPad is a card row's inset: its hover fill bleeds back over all
// but 4 of it.
var chatCardRowPad = ui.Space(3)
