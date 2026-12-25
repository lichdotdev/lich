package main

import (
	"cmp"
	"context"
	"image"
	"image/color"
	"log"
	"path"
	"slices"
	"strconv"
	"strings"
	"sync"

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

var (
	icGitWrite = icons.Lucide("sparkles")

	gitWriteSide    = ui.Space(6)  // IconAction's box
	gitMessageLines = ui.Space(18) // the message at rest, its padding in
	gitFileIconSide = ui.Space(3.5)
)

// gitCommitForm is the Changes tab's left column: the box of every file, then
// the files by folder, each checked while the index holds it, over the message
// and Commit.
type gitCommitForm struct {
	list widget.List
	// open is the file lit in the list, the first one until another is picked
	// or it is no longer changed.
	open         string
	all          ui.Bool
	boxes        map[string]*ui.Bool
	files        map[string]*ui.Clickable
	conflictTips map[string]*ui.Tooltip

	message widget.Editor
	history ui.EditHistory
	write   ui.IconActionState
	commit  ui.Clickable
	tip     ui.Tooltip
	errTip  ui.Tooltip

	mu         sync.Mutex
	staging    bool
	committing bool
	cancel     context.CancelFunc // a write running, nil for none
	written    *backend.GitWrittenMessage
	committed  bool
	err        string
	read       backend.GitWrittenMessage // the last write's line counts
}

func (f *gitCommitForm) init() {
	f.list.Axis = layout.Vertical
	f.boxes, f.files, f.conflictTips = map[string]*ui.Bool{}, map[string]*ui.Clickable{}, map[string]*ui.Tooltip{}
}

// gitFormState is one frame's copy of what the goroutines wrote.
type gitFormState struct {
	staging, committing, writing bool
	err                          string
	read                         backend.GitWrittenMessage
}

func (f *gitCommitForm) state() gitFormState {
	f.mu.Lock()
	defer f.mu.Unlock()
	return gitFormState{staging: f.staging, committing: f.committing, writing: f.cancel != nil, err: f.err, read: f.read}
}

// settle takes into the editor what a write or a commit left for the UI
// goroutine, the only one that may touch it.
func (f *gitCommitForm) settle(gtx C) {
	f.mu.Lock()
	written, committed := f.written, f.committed
	f.written, f.committed = nil, false
	f.mu.Unlock()
	switch {
	case committed:
		f.message.SetText("")
	case written != nil:
		f.message.SetText(written.Message)
		gtx.Execute(keyFocus(&f.message))
	}
}

func (f *gitCommitForm) fail(err string) {
	f.mu.Lock()
	f.err = err
	f.mu.Unlock()
}

// gitStagedFiles is how many files the index holds something of.
func gitStagedFiles(files []backend.GitChange) int {
	n := 0
	for _, c := range files {
		if c.Staged != "" {
			n++
		}
	}
	return n
}

// gitStageable is every file whose box can be checked: staging a conflicted
// one would mark it resolved.
func gitStageable(files []backend.GitChange) []string {
	var paths []string
	for _, c := range files {
		if c.State != api.FileConflict {
			paths = append(paths, c.Path)
		}
	}
	return paths
}

// openFile is the file of files lit in the list.
func (f *gitCommitForm) openFile(files []backend.GitChange) backend.GitChange {
	if i := slices.IndexFunc(files, func(c backend.GitChange) bool { return c.Path == f.open }); i >= 0 {
		return files[i]
	}
	return files[0]
}

// changesTab is the files and the commit message at the left, and at the right
// the Review of every one of them, under the strip of a merge in progress. On
// an island too narrow for both it is one or the other. With nothing to commit
// the Review has the whole screen, since it says so itself.
func (g *gitPanel) changesTab(gtx C, th *ui.Theme, in gitPanelInput) D {
	f := &g.form
	f.settle(gtx)
	read := g.store.changesOf(in.path, in.cur)
	switch {
	case !read.loaded && !read.prev:
		g.hideReview()
		return layout.UniformInset(ui.Space(4)).Layout(gtx, th.SkeletonText(ui.TextSM, unit.Dp(180)).Layout)
	case read.err != "":
		g.hideReview()
		return gitNotice(gtx, th, i18n.T("git.commit.readFailed", i18n.Args{"error": read.err}))
	}
	files, st := read.val.Files, f.state()
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx C) D {
			if g.review == nil {
				return D{}
			}
			return g.review.layoutStrip(gtx, th, in.review)
		}),
		layout.Flexed(1, func(gtx C) D {
			gtx.Constraints.Min = gtx.Constraints.Max
			switch {
			case len(files) == 0:
				return g.reviewBody(gtx, th, in)
			case g.single && g.diffOpen:
				return g.singleDiff(gtx, th, in)
			case g.single:
				g.hideReview()
				gtx.Constraints.Max.X = max(gtx.Constraints.Max.X-gtx.Dp(botMargin), 0)
				gtx.Constraints.Min = gtx.Constraints.Max
				return g.filesColumn(gtx, th, in, files, st)
			}
			// The cards' own margin parts them from the list.
			return g.columns(gtx, &g.changesCol, 0,
				func(gtx C) D { return g.filesColumn(gtx, th, in, files, st) },
				func(gtx C) D { return g.reviewBody(gtx, th, in) })
		}),
	)
}

// singleDiff is the Review alone on a narrow island, under the way back to
// the files.
func (g *gitPanel) singleDiff(gtx C, th *ui.Theme, in gitPanelInput) D {
	for g.filesBack.Clicked(gtx) {
		g.diffOpen = false
		gtx.Execute(op.InvalidateCmd{})
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx C) D {
			if g.review == nil {
				return D{}
			}
			return layout.Inset{Left: ui.Space(2), Right: ui.Space(2)}.Layout(gtx, func(gtx C) D {
				back := th.Button(&g.filesBack, i18n.T("git.commit.files"))
				back.Icon, back.Variant, back.Size = icPullBack, ui.VariantGhost, ui.SizeXS
				at, total := g.review.reading()
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(back.Layout),
					ui.Gap(2),
					layout.Flexed(1, ui.Spanning(th.Text(ui.TextXS, i18n.T("git.commit.fileOf", i18n.Args{"n": strconv.Itoa(at), "total": strconv.Itoa(total)})).Muted().Layout)),
					layout.Rigid(func(gtx C) D { return g.review.layoutActions(gtx, th) }),
				)
			})
		}),
		layout.Flexed(1, func(gtx C) D { return g.reviewBody(gtx, th, in) }),
	)
}

// filesColumn is the list over the commit's card, which a merge in progress
// takes away: Commit merge ends it, and the message typed stays for later.
func (g *gitPanel) filesColumn(gtx C, th *ui.Theme, in gitPanelInput, files []backend.GitChange, st gitFormState) D {
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Flexed(1, func(gtx C) D {
			gtx.Constraints.Min = gtx.Constraints.Max
			return layout.Inset{Left: ui.Space(2)}.Layout(gtx, func(gtx C) D {
				return scrolled(gtx, th, &g.form.list, g.fileRows(th, in.path, files, st))
			})
		}),
		layout.Rigid(func(gtx C) D {
			if in.review.git.Merging != "" {
				return D{}
			}
			gtx.Constraints.Max.Y = max(gtx.Constraints.Max.Y-gtx.Dp(unit.Dp(gitFilesFloorRem*remDp)), 0)
			return layout.Inset{Left: ui.Space(2), Top: ui.Space(2), Bottom: ui.Space(2)}.Layout(gtx, func(gtx C) D {
				return g.messageBox(gtx, th, in, files, st)
			})
		}),
	)
}

// fileRows are the box of every file, then the folders' names and their files.
func (g *gitPanel) fileRows(th *ui.Theme, repo string, files []backend.GitChange, st gitFormState) []layout.Widget {
	lines := []layout.Widget{func(gtx C) D { return g.allFiles(gtx, th, repo, files, st) }}
	for n, row := range gitChangeRows(files) {
		lines = append(lines, func(gtx C) D {
			if row.file >= 0 {
				return g.changeFile(gtx, th, repo, files, row.file, st)
			}
			top := ui.Space(3)
			if n == 0 {
				top = ui.Space(2)
			}
			return gitFolderRow(gtx, th, cmp.Or(row.folder, baseName(repo)), top)
		})
	}
	return lines
}

// allFiles is the first row: the box of every file but the conflicted ones,
// and the lines of them all.
func (g *gitPanel) allFiles(gtx C, th *ui.Theme, repo string, files []backend.GitChange, st gitFormState) D {
	f := &g.form
	free, staged := gitStageable(files), gitStagedFiles(files)
	f.all.Value = len(free) > 0 && staged >= len(free)
	if f.all.Update(gtx) && !st.staging {
		g.stage(repo, free, f.all.Value)
	}
	added, deleted := 0, 0
	for _, c := range files {
		added, deleted = added+c.Added, deleted+c.Deleted
	}
	box := th.Checkbox(&f.all)
	box.Mixed = staged > 0 && !f.all.Value
	box.Disabled = len(free) == 0 || st.staging || st.committing
	return gitListRow(gtx, th, false, false, box.Layout, func(gtx C) D {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Flexed(1, th.Text(ui.TextXS, i18n.T("git.commit.allFiles")).Muted().Truncated().Layout),
			ui.Gap(2),
			layout.Rigid(changeCounts(th, added, deleted).Layout),
		)
	})
}

// changeCounts is the lines of a row of the list: a zero is not said.
func changeCounts(th *ui.Theme, added, deleted int) ui.DiffStatStyle {
	s := th.DiffStat(added, deleted)
	s.NonZero = true
	return s
}

// gitListRow is a row of the list: a box, then its line.
func gitListRow(gtx C, th *ui.Theme, lit, hovered bool, box, line layout.Widget) D {
	gtx.Constraints = layout.Exact(image.Pt(gtx.Constraints.Max.X, gtx.Dp(gitRowHeight)))
	rowFill(gtx, th, lit, hovered)
	return layout.Inset{Left: ui.Space(2), Right: ui.Space(2)}.Layout(gtx, func(gtx C) D {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(box),
			ui.Gap(2),
			layout.Flexed(1, line),
		)
	})
}

// reviewBody is the Review in gtx, the whole of it.
func (g *gitPanel) reviewBody(gtx C, th *ui.Theme, in gitPanelInput) D {
	gtx.Constraints.Min = gtx.Constraints.Max
	if g.review != nil {
		if err := g.anchor(gtx, func(gtx C) error { return g.review.layoutBody(gtx, th, in.review) }); err != nil {
			log.Printf("review: %v", err)
		}
	}
	return D{Size: gtx.Constraints.Max}
}

// anchor lets the Review changes guide point at the Review.
func (g *gitPanel) anchor(gtx C, w func(C) error) (err error) {
	if g.tour == nil {
		return w(gtx)
	}
	g.tour.Anchor(gtx, tourReviewPanel, func(gtx C) D {
		err = w(gtx)
		return D{Size: gtx.Constraints.Max}
	})
	return err
}

// gitChangeRow is a line of the list: a folder's name, or the file at files[file].
type gitChangeRow struct {
	folder string
	file   int
}

// gitChangeRows is files in changeOrder, under their folders' names.
func gitChangeRows(files []backend.GitChange) []gitChangeRow {
	order := make([]int, len(files))
	for i := range order {
		order[i] = i
	}
	dir := func(i int) string {
		d, _ := path.Split(files[i].Path)
		return strings.TrimSuffix(d, "/")
	}
	changeOrder(order, func(i int) string { return files[i].Path }, func(i int) bool { return files[i].State == api.FileConflict })
	var rows []gitChangeRow
	for n, i := range order {
		if n == 0 || dir(i) != dir(order[n-1]) {
			rows = append(rows, gitChangeRow{folder: dir(i), file: -1})
		}
		rows = append(rows, gitChangeRow{file: i})
	}
	return rows
}

// gitFolderRow is a folder's name over its files, on the rows' text edge.
func gitFolderRow(gtx C, th *ui.Theme, name string, top unit.Dp) D {
	return layout.Inset{Left: ui.Space(2), Right: ui.Space(2), Top: top, Bottom: ui.Space(1)}.Layout(gtx,
		th.Text(ui.TextXS, gitCleanLine(name)).Muted().Truncated().Layout)
}

// gitChangeLook is the word a file's state is said with and its tone. A
// modified file says none: most are.
func gitChangeLook(th *ui.Theme, state string) (word string, tone color.NRGBA) {
	switch state {
	case api.FileConflict:
		return i18n.T("git.merge.inConflict"), th.ToneWait
	case api.FileDeleted:
		return i18n.T("git.commit.deletedFile"), th.Destructive
	case api.FileModified:
		return "", color.NRGBA{}
	case api.FileRenamed:
		return i18n.T("git.commit.renamedFile"), th.TonePass
	}
	return i18n.T("git.commit.newFile"), th.TonePass
}

// changeFile is one uncommitted file: its box puts it in the index or takes
// it out, the rest of the row shows its diff.
func (g *gitPanel) changeFile(gtx C, th *ui.Theme, repo string, files []backend.GitChange, i int, st gitFormState) D {
	f, c := &g.form, files[i]
	box := mapItem(f.boxes, c.Path)
	box.Value = c.Staged != ""
	if box.Update(gtx) && !st.staging {
		g.stage(repo, []string{c.Path}, box.Value)
	}
	click := mapItem(f.files, c.Path)
	for click.Clicked(gtx) {
		f.open, g.diffOpen = c.Path, true
		if g.review != nil {
			g.review.reveal(c.Path)
		}
		gtx.Execute(op.InvalidateCmd{})
	}
	conflict := c.State == api.FileConflict
	cb := th.Checkbox(box)
	cb.Disabled = conflict || st.staging || st.committing
	check := cb.Layout
	if conflict {
		check = func(gtx C) D {
			return th.Tooltip(g.root, mapItem(f.conflictTips, c.Path), i18n.T("git.commit.resolveFirst")).Layout(gtx, cb.Layout)
		}
	}
	lit := !g.single && f.openFile(files).Path == c.Path
	return gitListRow(gtx, th, lit, click.Hovered(), check, func(gtx C) D {
		return click.Layout(gtx, func(gtx C) D {
			gtx.Constraints.Min = gtx.Constraints.Max
			return gitChangeLine(gtx, th, c)
		})
	})
}

// gitChangeLine is a file's icon, name, what became of it and its lines. A
// conflicted one says that where the lines stand.
func gitChangeLine(gtx C, th *ui.Theme, c backend.GitChange) D {
	word, tone := gitChangeLook(th, c.State)
	said := func(gtx C) D {
		if word == "" {
			return D{}
		}
		return th.Text(ui.TextXS, word).In(th.Ink(tone)).Layout(gtx)
	}
	end := changeCounts(th, c.Added, c.Deleted).Layout
	if c.State == api.FileConflict {
		end, said = said, func(C) D { return D{} }
	}
	return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(th.FileIcon(c.Path, gitFileIconSide).Layout),
		ui.Gap(2),
		// Their own width, so the word sits right after the name.
		layout.Flexed(1, func(gtx C) D {
			// The row's height is not the text's, which would stand at its top.
			gtx.Constraints.Min = image.Point{}
			d := layout.Flex{Alignment: layout.Baseline}.Layout(gtx,
				layout.Flexed(1, func(gtx C) D {
					gtx.Constraints.Min.X = 0
					return th.Text(ui.TextXS, gitCleanLine(path.Base(c.Path))).Weight(font.Medium).Truncated().Layout(gtx)
				}),
				ui.Gap(2),
				layout.Rigid(said),
			)
			// The whole slot, so the counts stand at the row's end.
			d.Size.X = gtx.Constraints.Max.X
			return d
		}),
		ui.Gap(2),
		layout.Rigid(end),
	)
}

// messageBox is the commit's card, in the composer's shape: the message
// growing with its text, then the sparkle that has an agent write it, what
// went wrong, and Commit.
func (g *gitPanel) messageBox(gtx C, th *ui.Theme, in gitPanelInput, files []backend.GitChange, st gitFormState) D {
	f := &g.form
	text := strings.TrimSpace(f.message.Text())
	staged := gitStagedFiles(files)
	why := ""
	switch {
	case staged == 0:
		why = i18n.T("git.commit.checkFile")
	case text == "":
		why = i18n.T("git.commit.writeMessage")
	}
	ready := why == "" && !st.writing && !st.committing && !st.staging
	if (f.commit.Clicked(gtx) || ctrlEnter(gtx, &f.message)) && ready {
		g.commitNow(in.path, f.message.Text())
	}
	for f.write.Click.Clicked(gtx) {
		if staged > 0 || st.writing {
			g.writeMessage(in, st.writing)
		}
	}
	on := th.On(th.Card)
	gtx.Constraints.Min = image.Pt(gtx.Constraints.Max.X, 0)
	return layout.Background{}.Layout(gtx,
		func(gtx C) D { return ui.Fill(gtx, on.Surface, ui.RadiusIsland) },
		func(gtx C) D {
			foot := op.Record(gtx.Ops)
			fgtx := gtx
			fgtx.Constraints.Min.Y = 0
			fd := layout.Inset{Left: ui.Space(3), Right: ui.Space(2), Bottom: ui.Space(2)}.Layout(fgtx, func(gtx C) D {
				return g.commitRow(gtx, on, st, gitCommitAsk{why: why, ready: ready, staged: staged})
			})
			footCall := foot.Stop()
			gtx.Constraints.Max.Y = max(gtx.Constraints.Max.Y-fd.Size.Y, gtx.Dp(gitMessageLines))
			md := g.messageField(gtx, on, st)
			defer op.Offset(image.Pt(0, md.Size.Y)).Push(gtx.Ops).Pop()
			footCall.Add(gtx.Ops)
			return D{Size: image.Pt(gtx.Constraints.Max.X, md.Size.Y+fd.Size.Y)}
		},
	)
}

// messageField is the textarea, read only while the agent writes into it.
func (g *gitPanel) messageField(gtx C, th *ui.Theme, st gitFormState) D {
	f := &g.form
	gtx.Constraints.Min.Y = 0
	placeholder := i18n.T("git.commit.placeholder")
	if st.writing {
		placeholder = i18n.T("git.commit.writing")
	}
	ta := th.Textarea(&f.message, placeholder)
	ta.History, ta.Disabled = &f.history, st.writing || st.committing
	ta.Bare, ta.MinHeight = true, gitMessageLines
	ta.PadX, ta.PadY = writeBoxPadX, writeBoxPadX
	return ta.Layout(gtx)
}

// writeButton is the sparkle, and while the agent writes the kit's spinner,
// which cancels.
func (g *gitPanel) writeButton(gtx C, th *ui.Theme, st gitFormState, staged bool) D {
	f := &g.form
	label := i18n.T("git.commit.write")
	switch {
	case !staged && !st.writing:
		// The agent reads what the index holds; with nothing in it there is
		// nothing to write about.
		label = i18n.T("git.commit.checkFile")
	case st.writing:
		label = i18n.T("git.commit.cancelWrite")
	case strings.TrimSpace(f.message.Text()) != "":
		label = i18n.T("git.commit.writeAgain")
	}
	if !st.writing {
		return th.IconAction(g.root, &f.write, icGitWrite, label, false).Layout(gtx)
	}
	// IconAction's box with the kit's spinner in its glyph's place: a click
	// on it cancels.
	return th.Tooltip(g.root, &f.write.Tip, label).Layout(gtx, func(gtx C) D {
		return f.write.Click.Layout(gtx, func(gtx C) D {
			gtx.Constraints = layout.Exact(image.Pt(gtx.Dp(gitWriteSide), gtx.Dp(gitWriteSide)))
			if f.write.Click.Hovered() {
				ui.Fill(gtx, th.Accent, ui.RadiusLG)
			}
			return layout.Center.Layout(gtx, func(gtx C) D { return th.Spinner(gtx, ui.Space(3.5), th.MutedForeground) })
		})
	})
}

// gitCommitAsk is what Commit stands on: how many files it would take, and why
// it cannot run, "" when it can.
type gitCommitAsk struct {
	why    string
	ready  bool
	staged int
}

// commitRow is the sparkle, the last failure's first line or what the agent
// was not shown, then Commit, which counts its files.
func (g *gitPanel) commitRow(gtx C, th *ui.Theme, st gitFormState, ask gitCommitAsk) D {
	f := &g.form
	label := i18n.T("git.commit.commit")
	if ask.staged > 0 {
		label = i18n.T("git.commit.commitFiles", i18n.Args{"count": ask.staged})
	}
	commit := th.Button(&f.commit, label)
	commit.Radius = ui.InnerRadius(ui.RadiusIsland, ui.Space(2))
	commit.Keys, commit.Disabled, commit.Busy = ctrlEnterCap(), !ask.ready && !st.committing, st.committing
	return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(func(gtx C) D { return g.writeButton(gtx, th, st, ask.staged > 0) }),
		ui.Gap(2),
		layout.Flexed(1, func(gtx C) D {
			switch {
			case st.err != "":
				first, _, _ := strings.Cut(st.err, "\n")
				l := th.Text(ui.TextXS, gitCleanLine(first)).In(th.Ink(th.Destructive)).Truncated()
				return th.Tooltip(g.root, &f.errTip, st.err).Layout(gtx, l.Layout)
			case st.read.Read < st.read.Total:
				return th.Text(ui.TextXS, i18n.T("git.commit.readPart", i18n.Args{"read": strconv.Itoa(st.read.Read), "total": strconv.Itoa(st.read.Total)})).Muted().Truncated().Layout(gtx)
			}
			return D{Size: image.Pt(gtx.Constraints.Min.X, 0)}
		}),
		ui.Gap(2),
		layout.Rigid(func(gtx C) D {
			if ask.why == "" || st.committing {
				return commit.Layout(gtx)
			}
			return th.Tooltip(g.root, &f.tip, ask.why).Layout(gtx, commit.Layout)
		}),
	)
}

// stage puts files in the index, or takes them out, then reads them again.
func (g *gitPanel) stage(repo string, files []string, in bool) {
	f := &g.form
	f.mu.Lock()
	f.staging, f.err = true, ""
	f.mu.Unlock()
	go func() {
		var err error
		if in {
			err = g.store.client.For(repo).GitStage(g.store.ctx, repo, files)
		} else {
			err = g.store.client.For(repo).GitUnstage(g.store.ctx, repo, files)
		}
		f.mu.Lock()
		f.staging = false
		if err != nil {
			f.err = backend.ErrorText(err)
		}
		f.mu.Unlock()
		g.store.changed()
		g.invalidate()
	}()
}

// commitNow commits what the index holds. The message stays in the field
// until git took it.
func (g *gitPanel) commitNow(repo, message string) {
	f := &g.form
	f.mu.Lock()
	f.committing, f.err = true, ""
	f.mu.Unlock()
	go func() {
		_, err := g.store.client.For(repo).GitCreateCommit(g.store.ctx, repo, message)
		f.mu.Lock()
		f.committing = false
		if err != nil {
			f.err = backend.ErrorText(err)
		} else {
			f.committed, f.read = true, backend.GitWrittenMessage{}
		}
		f.mu.Unlock()
		g.store.changed()
		g.store.refresh()
		g.invalidate()
	}()
}

// writeMessage asks the agent of the session in the checkout for a message,
// or the provider a new session would start with when none works there, or
// cancels the one it is writing.
func (g *gitPanel) writeMessage(in gitPanelInput, writing bool) {
	f := &g.form
	f.mu.Lock()
	defer f.mu.Unlock()
	if writing {
		if f.cancel != nil {
			f.cancel()
			f.cancel = nil
		}
		return
	}
	opts := api.GitWriteMessageOptions{Path: in.path, Kind: in.newKind}
	if in.here != nil {
		opts.ProjectID, opts.SessionID = in.here.projectID, in.here.ID
	}
	ctx, cancel := context.WithCancel(g.store.ctx)
	f.cancel, f.err = cancel, ""
	go func() {
		got, err := g.store.client.For(opts.Path).GitWriteMessage(ctx, opts)
		f.mu.Lock()
		defer g.invalidate()
		defer f.mu.Unlock()
		if ctx.Err() != nil {
			return
		}
		f.cancel = nil
		cancel()
		if err != nil {
			f.err = i18n.T("git.commit.writeFailed", i18n.Args{"error": backend.ErrorText(err)})
			return
		}
		f.written, f.read = &got, got
	}()
}

// mapItem is m's value for key, made on first use.
func mapItem[T any](m map[string]*T, key string) *T {
	v, ok := m[key]
	if !ok {
		v = new(T)
		m[key] = v
	}
	return v
}
