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

	gitStateWidth   = ui.Space(2)  // the state letter's column, as the Code tab's tree
	gitWriteSide    = ui.Space(6)  // IconAction's box
	gitMessageLines = ui.Space(16) // the message at rest: two lines and their padding
)

// gitCommitForm is the Changes tab's left column: the files by folder, each
// checked while the index holds it, over the message and Commit.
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
	allTip  ui.Tooltip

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
// the Review of every one of them. With nothing to commit the Review has the
// whole screen, since it says so itself.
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
	case len(read.val.Files) == 0:
		return g.reviewBody(gtx, th, in)
	}
	files, st := read.val.Files, f.state()
	rows := gitChangeRows(files)
	return g.columns(gtx, &g.changesCol,
		func(gtx C) D {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Flexed(1, func(gtx C) D {
					gtx.Constraints.Min = gtx.Constraints.Max
					list := gitScroll(th, &f.list)
					return list.Layout(gtx, len(rows), func(gtx C, i int) D {
						if r := rows[i]; r.file < 0 {
							return gitFolderRow(gtx, th, cmp.Or(r.folder, path.Base(in.path)))
						}
						return g.changeFile(gtx, th, in.path, files, rows[i].file, st)
					})
				}),
				layout.Rigid(func(gtx C) D {
					gtx.Constraints.Max.Y = max(gtx.Constraints.Max.Y-gtx.Dp(unit.Dp(gitFilesFloorRem*remDp)), 0)
					return layout.Inset{Left: ui.Space(2), Top: ui.Space(2), Bottom: ui.Space(2)}.Layout(gtx, func(gtx C) D {
						return g.messageBox(gtx, th, in, files, st)
					})
				}),
			)
		},
		func(gtx C) D { return g.reviewBody(gtx, th, in) })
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

// gitChangeRows is files under their folders, the root's first.
func gitChangeRows(files []backend.GitChange) []gitChangeRow {
	order := make([]int, len(files))
	for i := range order {
		order[i] = i
	}
	dir := func(i int) string {
		d, _ := path.Split(files[i].Path)
		return strings.TrimSuffix(d, "/")
	}
	slices.SortStableFunc(order, func(a, b int) int { return strings.Compare(dir(a), dir(b)) })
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
func gitFolderRow(gtx C, th *ui.Theme, name string) D {
	return layout.Inset{Left: ui.Space(4), Right: ui.Space(2), Top: ui.Space(3), Bottom: ui.Space(1)}.Layout(gtx,
		th.Text(ui.Text2XS, gitCleanLine(name)).Mono().Muted().Truncated().Layout)
}

// gitChangeLook is a file's state as the Code tab's tree draws it: its letter
// and the tone it takes. A deleted file, which the tree never
// lists, reads git's D in the removed lines' tone.
func gitChangeLook(th *ui.Theme, state string) (letter string, tone color.NRGBA) {
	switch state {
	case api.FileConflict:
		return "!", th.Destructive
	case api.FileDeleted:
		return "D", th.Destructive
	case api.FileModified:
		return "M", th.ToneWait
	case api.FileUntracked:
		return "U", th.TonePass
	case api.FileRenamed:
		return "R", th.TonePass
	}
	return "A", th.TonePass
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
		f.open = c.Path
		if g.review != nil {
			g.review.reveal(c.Path)
		}
		gtx.Execute(op.InvalidateCmd{})
	}
	conflict := c.State == api.FileConflict
	return layout.Inset{Left: ui.Space(2)}.Layout(gtx, func(gtx C) D {
		gtx.Constraints = layout.Exact(image.Pt(gtx.Constraints.Max.X, gtx.Dp(gitRowHeight)))
		rowFill(gtx, th, f.openFile(files).Path == c.Path, click.Hovered())
		return layout.Inset{Left: ui.Space(2), Right: ui.Space(2)}.Layout(gtx, func(gtx C) D {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx C) D {
					cb := th.Checkbox(box)
					cb.Disabled = conflict || st.staging || st.committing
					if !conflict {
						return cb.Layout(gtx)
					}
					return th.Tooltip(g.root, mapItem(f.conflictTips, c.Path), i18n.T("git.commit.resolveFirst")).Layout(gtx, cb.Layout)
				}),
				ui.Gap(1),
				layout.Flexed(1, func(gtx C) D {
					return click.Layout(gtx, func(gtx C) D {
						gtx.Constraints.Min = gtx.Constraints.Max
						return layout.Inset{Left: ui.Space(1)}.Layout(gtx, func(gtx C) D { return gitChangeLine(gtx, th, c) })
					})
				}),
			)
		})
	})
}

// gitChangeLine is a file's name, its lines and git's letter for its state,
// the one word of the row in a tone.
func gitChangeLine(gtx C, th *ui.Theme, c backend.GitChange) D {
	letter, tone := gitChangeLook(th, c.State)
	return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
		layout.Flexed(1, th.Text(ui.TextXS, gitCleanLine(path.Base(c.Path))).Truncated().Layout),
		ui.Gap(2),
		layout.Rigid(func(gtx C) D {
			// DiffStat is a Flex: the row's minimum height would stand its counts at the top.
			gtx.Constraints.Min.Y = 0
			return th.DiffStat(c.Added, c.Deleted).Layout(gtx)
		}),
		ui.Gap(2),
		layout.Rigid(func(gtx C) D {
			gtx.Constraints.Min.X = gtx.Dp(gitStateWidth)
			return layout.E.Layout(gtx, th.Text(ui.TextXS, letter).Mono().In(tone).Layout)
		}),
	)
}

// messageBox is the message on a filled box with no field in it, as a comment
// is written on Pulls: it grows with the text, the sparkle that has an agent
// write it in its corner, and Commit stands last, inside.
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
	free := gitStageable(files)
	f.all.Value = len(free) > 0 && gitStagedFiles(files) >= len(free)
	if f.all.Update(gtx) && !st.staging {
		g.stage(in.path, free, f.all.Value)
	}
	on := th.On(th.Background)
	return layout.Background{}.Layout(gtx,
		func(gtx C) D { return ui.Fill(gtx, on.Surface, ui.RadiusLG) },
		func(gtx C) D {
			foot := op.Record(gtx.Ops)
			fgtx := gtx
			fgtx.Constraints.Min.Y = 0
			fd := layout.Inset{Left: writeBoxPadX, Right: ui.Space(2), Bottom: ui.Space(2)}.Layout(fgtx, func(gtx C) D {
				return g.commitRow(gtx, on, st, gitCommitAsk{why: why, ready: ready, staged: staged, free: len(free)})
			})
			footCall := foot.Stop()
			gtx.Constraints.Max.Y = max(gtx.Constraints.Max.Y-fd.Size.Y, gtx.Dp(gitMessageLines))
			md := g.messageField(gtx, on, st, staged > 0)
			defer op.Offset(image.Pt(0, md.Size.Y)).Push(gtx.Ops).Pop()
			footCall.Add(gtx.Ops)
			return D{Size: image.Pt(gtx.Constraints.Max.X, md.Size.Y+fd.Size.Y)}
		},
	)
}

// messageField is the textarea with the sparkle in its top right corner, the
// text wrapping short of it; while the agent writes, the field is read only
// and the sparkle is the spinner that cancels it.
func (g *gitPanel) messageField(gtx C, th *ui.Theme, st gitFormState, staged bool) D {
	f := &g.form
	gtx.Constraints.Min.Y = 0
	placeholder := i18n.T("git.commit.placeholder")
	if st.writing {
		placeholder = i18n.T("git.commit.writing")
	}
	ta := th.Textarea(&f.message, placeholder)
	ta.History, ta.Disabled = &f.history, st.writing || st.committing
	ta.Bare, ta.MinHeight = true, gitMessageLines
	ta.PadX, ta.PadY = writeBoxPadX, writeBoxPadY
	inset := ui.Space(2)
	ta.PadRight = gitWriteSide + 2*inset
	d := ta.Layout(gtx)
	full := image.Pt(gtx.Constraints.Max.X, d.Size.Y)
	defer op.Offset(image.Pt(full.X-gtx.Dp(gitWriteSide)-gtx.Dp(inset), gtx.Dp(inset))).Push(gtx.Ops).Pop()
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
		th.IconAction(g.root, &f.write, icGitWrite, label, false).Layout(gtx)
		return D{Size: full}
	}
	// IconAction's box with the kit's spinner in its glyph's place: a click
	// on it cancels.
	th.Tooltip(g.root, &f.write.Tip, label).Layout(gtx, func(gtx C) D {
		return f.write.Click.Layout(gtx, func(gtx C) D {
			gtx.Constraints = layout.Exact(image.Pt(gtx.Dp(gitWriteSide), gtx.Dp(gitWriteSide)))
			if f.write.Click.Hovered() {
				ui.Fill(gtx, th.Accent, ui.RadiusLG)
			}
			return layout.Center.Layout(gtx, func(gtx C) D { return th.Spinner(gtx, ui.Space(3.5), th.MutedForeground) })
		})
	})
	return D{Size: full}
}

// gitCommitAsk is what Commit stands on: how many files it would take, and why
// it cannot run, "" when it can.
type gitCommitAsk struct {
	why          string
	ready        bool
	staged, free int // free is the files whose boxes can be checked
}

// commitRow is the box of every file, the last failure's first line or what
// the agent was not shown, then Commit, which counts its files.
func (g *gitPanel) commitRow(gtx C, th *ui.Theme, st gitFormState, ask gitCommitAsk) D {
	f := &g.form
	label := i18n.T("git.commit.commit")
	if ask.staged > 0 {
		label = i18n.T("git.commit.commitFiles", i18n.Args{"count": ask.staged})
	}
	commit := th.Button(&f.commit, label)
	commit.Size, commit.Keys, commit.Disabled, commit.Busy = ui.SizeXS, ctrlEnterCap(), !ask.ready && !st.committing, st.committing
	return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(func(gtx C) D {
			if ask.free < 2 {
				return D{}
			}
			box := th.Checkbox(&f.all)
			box.Disabled = st.staging || st.committing
			return layout.Inset{Right: ui.Space(1.5)}.Layout(gtx, func(gtx C) D {
				return th.Tooltip(g.root, &f.allTip, i18n.T("git.commit.allFiles")).Layout(gtx, box.Layout)
			})
		}),
		layout.Flexed(1, func(gtx C) D {
			switch {
			case st.err != "":
				first, _, _ := strings.Cut(st.err, "\n")
				l := th.Text(ui.TextXS, gitCleanLine(first)).In(th.Destructive).Truncated()
				return th.Tooltip(g.root, &f.errTip, st.err).Layout(gtx, l.Layout)
			case st.read.Read < st.read.Total:
				return th.Text(ui.TextXS, i18n.T("git.commit.readPart", i18n.Args{"read": strconv.Itoa(st.read.Read), "total": strconv.Itoa(st.read.Total)})).Muted().Truncated().Layout(gtx)
			case ask.free > 1:
				return th.Text(ui.TextXS, i18n.T("git.commit.all")).Muted().Layout(gtx)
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
