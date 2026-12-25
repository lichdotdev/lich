package main

import (
	"context"
	"fmt"
	"image"
	"log"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"github.com/lichdotdev/godemirror"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
	"github.com/lichdotdev/lich/native/ui/codeview"
	"github.com/lichdotdev/lich/native/ui/diffview"
	"github.com/lichdotdev/lich/native/ui/filetree"
)

// The file tree's width in rem, its default and the bounds its handle drags
// between, kept under treeWidthKey. The default is the drawing's 240: wider,
// and a 1440 window's diff falls short of reviewSplitMinWidth.
const (
	treeDefaultRem = 15
	treeMinRem     = 12
	treeMaxRem     = 40
	treeWidthKey   = "lich.pulls.tree.width"
)

// diffMinWidth is the least the diff keeps beside the tree before the tree
// starts hidden.
var diffMinWidth = unit.Dp(480)

// parseTreeWidth is the stored width, the default for garbage or nothing.
func parseTreeWidth(raw string) float64 {
	rem, err := strconv.ParseFloat(strings.TrimSpace(raw), 64)
	if err != nil || math.IsInf(rem, 0) || math.IsNaN(rem) || rem <= 0 {
		return treeDefaultRem
	}
	return min(treeMaxRem, max(treeMinRem, rem))
}

func loadTreeWidth(ctx context.Context, c *backend.Client) (float64, error) {
	raw, err := c.GetSetting(ctx, treeWidthKey, "")
	return parseTreeWidth(raw), err
}

// filesTree is the Files tab's file tree: the PR's paths nested, folders open
// until folded, a file's click scrolling its card into view.
type filesTree struct {
	rows   filetree.Rows
	closed map[string]bool
	hidden bool
	// chosen is whether the person set hidden on the pull request in view; until
	// then the room decides.
	chosen bool
	toggle ui.IconActionState
	// widthRem is the tree's width, dragged by resize.
	widthRem float64
	resize   ui.ResizeHandle
	laidOut  int // px, the width the tree was last laid out at
	// builtFor is the file order the tree was built from.
	builtFor string
	active   string
	// clicked is the file picked in the tree, marked while the diff cannot
	// bring it to its top.
	clicked string
}

// width is the tree's, in rem.
func (t *filesTree) width() float64 {
	if t.widthRem == 0 {
		return treeDefaultRem
	}
	return t.widthRem
}

// fit hides the tree where it would leave the diff under diffMinWidth.
func (t *filesTree) fit(gtx C) {
	if !t.chosen {
		t.hidden = gtx.Constraints.Max.X-gtx.Dp(unit.Dp(t.width()*remDp))-gtx.Dp(1) < gtx.Dp(diffMinWidth)
	}
}

// filesInput is what the Files tab needs from the window this frame: the
// active session, and how to inject into and submit to a session, bound to
// the PR's own (reviewSession).
type filesInput struct {
	activeID  string
	injector  func(id string) func(string) bool
	submitter func(id string) func(api.RequestOptions, func(error)) bool
	code      godemirror.Theme
}

// viewedTick is the card's Viewed checkbox; ticking folds the file away.
func (c *fileCard) viewedTick(gtx C, th *ui.Theme, p *reviewPanel) D {
	f := p.pr
	tick, ok := f.ticks[c.git.path]
	if !ok {
		tick = new(ui.Bool)
		f.ticks[c.git.path] = tick
	}
	tick.Value = f.isViewed(c)
	return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(th.Checkbox(tick).Layout),
		ui.Gap(1.5),
		layout.Rigid(th.Text(ui.TextXS, i18n.T("diff.fileDiff.viewed")).Muted().Layout),
	)
}

// takeTicks carries out the cards' Viewed ticks before the toolbar counts
// them and the cards are drawn.
func (p *reviewPanel) takeTicks(gtx C) {
	f := p.pr
	for _, path := range p.order {
		c, tick := p.cards[path], f.ticks[path]
		if tick == nil {
			continue
		}
		tick.Value = f.isViewed(c)
		if !tick.Update(gtx) {
			continue
		}
		if tick.Value {
			p.markViewed(c)
			p.saveViewed(c)
		} else {
			delete(f.viewed.files, c.git.path)
			p.saveUnviewed(c)
		}
	}
}

// filesTab is PullsFiles: the toolbar over the PR's diff, one card per file
// with the comment batch at the foot, the dock's Review cards read-only.
func (v *pullView) filesTab(gtx C, th *ui.Theme, p *pullsScreen, d backend.PRDetail, act *pullsAction) D {
	files := v.files
	if files == nil {
		return D{}
	}
	v.tree.fit(gtx)
	viewed, ok := v.viewed[d.URL]
	if !ok {
		viewed = &viewedTicks{}
		v.viewed[d.URL] = viewed
		v.loadViewed(d.URL, viewed)
	}
	files.pr.viewed, files.pr.url, files.pr.number, files.pr.forge = viewed, d.URL, d.Number, v.forge
	review := v.pendingOf(d.URL)
	files.pr.toReview, files.pr.own = review.add, v.ownPR(p, d)
	if v.forge == api.ForgeGitLab {
		files.pr.toReview = nil
	}
	v.talkClicks(gtx, review)
	v.inline = inlineFrame{th: th, p: p, d: d, act: act, now: gtx.Now}
	files.pr.blocks = v.diffBlocks
	if len(d.Commits) > 0 {
		files.pr.head = d.Commits[len(d.Commits)-1].OID
	}
	read, key := v.filesRead(p, d)
	if files.pr.base != "" {
		files.pr.toReview, files.pr.blocks = nil, nil
	}
	in := p.files
	session, target := p.reviewSession(d)
	if target != d.URL {
		files.comments.move(d.URL, target)
	}
	// The cards' code sits in wells; their headers put the island back.
	well := th.On(th.Background)
	files.th, files.code, files.target, files.checkout = well, codeview.OnSurface(well, in.code), target, p.prCheckout(d)
	files.inject, files.submit = in.injector(session), in.submitter(session)
	switch {
	// The cards fold by their ticks when first read, so they wait for them.
	case !read.loaded, !viewed.loaded:
		return v.skeletonFiles(gtx, th)
	case read.err != "":
		notice := func(gtx C) D {
			return pullsNote(gtx, th, i18n.T("pulls.pullsFiles.loadFailed", i18n.Args{"error": read.err}))
		}
		if key == d.URL {
			return notice(gtx)
		}
		// The picker stays, to go back to every commit.
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx C) D { return v.filesToolbar(gtx, th, p, d) }),
			layout.Rigid(notice),
		)
	}
	files.takeRead(key, &diffRead{text: read.val})
	files.takeAnswers()
	files.takeTicks(gtx)
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx C) D { return v.filesToolbar(gtx, th, p, d) }),
		layout.Flexed(1, func(gtx C) D { return v.filesBody(gtx, th) }),
	)
}

// filesRead is the diff the Files tab shows, the whole pull request's or the
// picked commits', and the key its cards are kept under. It sets the cards'
// head and base to the commits'.
func (v *pullView) filesRead(p *pullsScreen, d backend.PRDetail) (pullsRead[string], string) {
	v.files.pr.base = ""
	from, to, ok := v.pick.span(d.URL, d.Commits)
	if !ok {
		return p.store.diff(p.project.Path, d.Number), d.URL
	}
	first, last := d.Commits[from].OID, d.Commits[to].OID
	r := p.store.commitRange(p.project.Path, first, last)
	v.files.pr.head, v.files.pr.base = last, r.val.Base
	return pullsRead[string]{val: r.val.Diff, err: r.err, loaded: r.loaded}, d.URL + "\x00" + first + ".." + last
}

// filesCount is the Files tab's count: the pull request's, or the picked
// commits' once their files are read.
func (v *pullView) filesCount(d backend.PRDetail) int {
	if _, _, ok := v.pick.span(d.URL, d.Commits); !ok {
		return d.ChangedFiles
	}
	if v.files == nil || v.files.pr.base == "" {
		return 0
	}
	return len(v.files.order)
}

// filesBody is the tree, when shown, beside the cards.
func (v *pullView) filesBody(gtx C, th *ui.Theme) D {
	gtx.Constraints.Min = gtx.Constraints.Max
	dims := layout.Flex{}.Layout(gtx,
		layout.Rigid(func(gtx C) D {
			if v.tree.hidden {
				return D{}
			}
			return v.resizableTree(gtx, th)
		}),
		layout.Rigid(func(gtx C) D {
			if v.tree.hidden {
				return D{}
			}
			// The room treeHandle starts after.
			return D{Size: image.Pt(gtx.Dp(1), gtx.Constraints.Max.Y)}
		}),
		layout.Flexed(1, func(gtx C) D {
			gtx.Constraints.Min = gtx.Constraints.Max
			if err := v.files.bodyWithBatch(gtx, th); err != nil {
				return th.Notice(err.Error()).Layout(gtx)
			}
			return D{Size: gtx.Constraints.Max}
		}),
	)
	v.markFile(gtx)
	if !v.tree.hidden {
		v.treeHandle(gtx, th)
	}
	return dims
}

// treeHandle lays the tree's resize handle out past the tree, over the
// cards' margin: on the tree's own edge its lit strip would cover the
// tree's scrollbar. Its box starts at the tree's left edge, which a drag
// leaves in place, so the handle reads the drag as a right-edge panel's.
func (v *pullView) treeHandle(gtx C, th *ui.Theme) {
	gtx.Constraints = layout.Exact(image.Pt(v.tree.laidOut+gtx.Dp(1)+gtx.Dp(ui.ResizeWidth), gtx.Constraints.Max.Y))
	v.tree.resize.Layout(gtx, th)
}

// resizableTree is the tree at its width; a drag of the handle (treeHandle)
// that ends stores the width.
func (v *pullView) resizableTree(gtx C, th *ui.Theme) D {
	t := &v.tree
	t.widthRem = t.width()
	w, released := t.resize.Update(gtx, unit.Dp(t.widthRem*remDp), treeMinRem*remDp, treeMaxRem*remDp)
	t.widthRem = float64(w) / remDp
	// Or the room would hide the tree under the hand that widens it.
	t.chosen = t.chosen || released || t.resize.Dragging()
	if released {
		rem, store := t.widthRem, v.files.client
		go func() {
			if err := store.SetSetting(context.Background(), treeWidthKey, "", strconv.FormatFloat(rem, 'f', -1, 64)); err != nil {
				log.Printf("tree width: %v", err)
			}
		}()
	}
	t.laidOut = gtx.Dp(w)
	gtx.Constraints = layout.Exact(image.Pt(t.laidOut, gtx.Constraints.Max.Y))
	return v.treeLayout(gtx, th)
}

// treeLayout is the tree over the PR's files; a click on a file scrolls the
// cards to it.
func (v *pullView) treeLayout(gtx C, th *ui.Theme) D {
	t, files := &v.tree, v.files
	if key := strings.Join(files.order, "\x00"); key != t.builtFor {
		t.builtFor = key
		t.rows.Tree = filetree.Build(files.order)
		stats := map[string]filetree.Delta{}
		for path, c := range files.cards {
			stats[path] = filetree.Delta{Added: c.patch.Added, Deleted: c.patch.Deleted}
		}
		t.rows.Stats, t.rows.NonZero = filetree.WithDirStats(t.rows.Tree, stats), true
	}
	for _, node := range t.rows.Clicked(gtx) {
		if node.Dir {
			t.closed[node.Path] = !t.closed[node.Path]
			continue
		}
		t.active, t.clicked = node.Path, node.Path
		files.scrollToFile(node.Path)
	}
	rows := filetree.VisibleRows(t.rows.Tree, func(path string) bool { return !t.closed[path] })
	return layout.Inset{Left: ui.Space(2)}.Layout(gtx, func(gtx C) D {
		return t.rows.LayoutList(gtx, th, rows, t.active)
	})
}

// markedFile is the file the tree marks: the one the diff's top stands in, or
// the clicked one while the diff, at its end, shows it but cannot lift it
// there.
func markedFile(order []string, pos layout.Position, clicked string) string {
	if i := slices.Index(order, clicked); !pos.BeforeEnd && i >= pos.First && i < pos.First+pos.Count {
		return clicked
	}
	if pos.First < len(order) {
		return order[pos.First]
	}
	return ""
}

// markFile marks the tree after the diff was laid out, which is when a scroll
// moves it: the tree, drawn first, needs another frame.
func (v *pullView) markFile(gtx C) {
	t := &v.tree
	active := markedFile(v.files.order, v.files.list.Position, t.clicked)
	if active != t.clicked {
		t.clicked = ""
	}
	if active != t.active {
		t.active = active
		gtx.Execute(op.InvalidateCmd{})
	}
}

// filesToolbar is the tree's toggle, the commit picker, the files changed
// since the review and "N of M viewed" (or, for picked commits, which ones
// and that they take no comment or tick), and the dock's split and
// collapse-all toggles.
func (v *pullView) filesToolbar(gtx C, th *ui.Theme, p *pullsScreen, d backend.PRDetail) D {
	files := v.files
	if v.tree.toggle.Click.Clicked(gtx) {
		v.tree.hidden, v.tree.chosen = !v.tree.hidden, true
	}
	treeIcon, treeLabel := icPullHide, i18n.T("pulls.pullsFiles.hideTree")
	if v.tree.hidden {
		treeIcon, treeLabel = icPullShow, i18n.T("pulls.pullsFiles.showTree")
	}
	return layout.Inset{Left: pullsToolbarPad, Right: pullsToolbarPad, Bottom: ui.Space(1)}.Layout(gtx, func(gtx C) D {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx C) D { return th.IconAction(v.root, &v.tree.toggle, treeIcon, treeLabel, false).Layout(gtx) }),
			ui.Gap(1),
			layout.Rigid(func(gtx C) D { return v.commitPicker(gtx, th, p, d) }),
			ui.Gap(1),
			layout.Flexed(1, ui.Spanning(func(gtx C) D { return v.filesProgress(gtx, th) })),
			layout.Rigid(func(gtx C) D { return files.layoutActions(gtx, th) }),
		)
	})
}

// filesProgress is "N of M viewed", the files changed since the review once
// any did, or for picked commits that they take no comment or tick.
func (v *pullView) filesProgress(gtx C, th *ui.Theme) D {
	files := v.files
	note := func(text string) D { return th.Text(ui.TextXS, text).Muted().Layout(gtx) }
	if files.pr.base != "" {
		return note(i18n.T("pulls.pullsFiles.rangeNote"))
	}
	if n, at := files.pr.viewed.changedSince(files.order, func(path string) string { return files.cards[path].gitHash }); n > 0 {
		return note(i18n.T("pulls.pullsFiles.filesChangedSinceReview", i18n.Args{"count": n, "date": reviewDay(at, gtx.Now)}))
	}
	viewed := 0
	for _, path := range files.order {
		if files.pr.isViewed(files.cards[path]) {
			viewed++
		}
	}
	return note(i18n.T("pulls.pullsFiles.viewed", i18n.Args{"viewed": viewed, "total": len(files.order)}))
}

// inlineFrame is what the threads hung in the diff are drawn with this
// frame: the view lays its blocks out inside the Files tab's own layout.
type inlineFrame struct {
	th  *ui.Theme
	p   *pullsScreen
	d   backend.PRDetail
	act *pullsAction
	now time.Time
}

// diffBlocks are path's review threads still anchored to a line (an outdated
// one lives in the Conversation tab alone) and its pending comments, each
// under its line.
func (v *pullView) diffBlocks(path string) []diffview.Block {
	f := v.inline
	var out []diffview.Block
	if conv := f.p.store.conversation(f.p.project.Path, f.d.Number).val; conv != nil {
		for _, t := range conv.Threads {
			if t.Path != path || t.IsOutdated || t.Line == 0 {
				continue
			}
			id := t.ID
			out = append(out, diffview.Block{Key: "thread:" + id, At: lineRef(t.Side, t.Line), Widget: func(gtx C) D { return v.inlineThread(gtx, id) }})
		}
	}
	for i, c := range v.pendingOf(f.d.URL).snapshot() {
		if c.Path != path {
			continue
		}
		key := fmt.Sprint("pending:", i, ":", c.Body)
		index, comment := i, c
		out = append(out, diffview.Block{Key: key, At: lineRef(c.Side, c.Line), Widget: func(gtx C) D { return v.inlinePending(gtx, index, comment) }})
	}
	return out
}

// lineRef is GitHub's side of a line as the diff names it.
func lineRef(side string, line int) godemirror.LineRef {
	if side == "LEFT" {
		return godemirror.LineRef{Side: godemirror.OldSide, Line: line}
	}
	return godemirror.LineRef{Side: godemirror.NewSide, Line: line}
}

// inlineThread is the thread's card under its line, read fresh each frame so
// a reply or a resolve shows once the conversation is read again.
func (v *pullView) inlineThread(gtx C, id string) D {
	f := v.inline
	conv := f.p.store.conversation(f.p.project.Path, f.d.Number).val
	if conv == nil {
		return D{}
	}
	for _, t := range conv.Threads {
		if t.ID != id {
			continue
		}
		// The diff shows the lines GitHub's hunk would repeat.
		t.Comments = slices.Clone(t.Comments)
		if len(t.Comments) > 0 {
			t.Comments[0].DiffHunk = ""
		}
		return inlineCard(gtx, f.th, func(gtx C, th *ui.Theme) D { return v.threadInline(gtx, th, t) })
	}
	return D{}
}

// inlineCard is a card between the diff's lines, at the conversation's width.
func inlineCard(gtx C, th *ui.Theme, w func(gtx C, th *ui.Theme) D) D {
	return layout.UniformInset(ui.Space(2)).Layout(gtx, func(gtx C) D {
		gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(pullsProseWidth))
		card := *th
		fill, edge := th.CodeCard()
		card.Card = fill
		dims := talkCard(gtx, &card, w)
		ui.InsetBorder(gtx, dims.Size, gtx.Dp(ui.RadiusXL), edge)
		return dims
	})
}

// threadInline is a thread's card in the diff: what was said, under the line
// that folds it once it is resolved or folded.
func (v *pullView) threadInline(gtx C, th *ui.Theme, t backend.PRReviewThread) D {
	f := v.inline
	open := v.threadOpen(gtx, t)
	talk := func(gtx C) D { return v.threadTalk(gtx, th, f.p, f.d, t, f.act, f.now) }
	if open && !t.IsResolved {
		return cardInset.Layout(gtx, talk)
	}
	ends := layout.Inset{Top: cardPad, Bottom: cardPad}
	fact := threadFact(f.p, t, open)
	if t.IsResolved {
		fact = i18n.T("pulls.reviewThread.resolved")
	}
	return ends.Layout(gtx, func(gtx C) D {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx C) D {
				return th.NavRow(gtx, v.talk.foldClicks[t.ID], false, cardHeadHeight, cardPad, func(gtx C, th *ui.Theme) D {
					return threadHead(gtx, th, t, open, fact, false)
				})
			}),
			layout.Rigid(func(gtx C) D {
				if !open {
					return D{}
				}
				return layout.Inset{Left: cardPad, Right: cardPad, Top: ui.Space(1)}.Layout(gtx, talk)
			}),
		)
	})
}

// inlinePending is a comment waiting for the review to be submitted, with
// the Conversation tab's Edit and Discard: talkClicks carries them out.
func (v *pullView) inlinePending(gtx C, i int, c backend.ReviewComment) D {
	return inlineCard(gtx, v.inline.th, func(gtx C, th *ui.Theme) D {
		return cardInset.Layout(gtx, func(gtx C) D { return v.pendingEntry(gtx, th, v.inline.p, i, c) })
	})
}
