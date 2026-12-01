package main

import (
	"context"
	"image"
	"image/color"
	"path"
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

// gitWorkTree is what g.selected holds while the Uncommitted changes row is
// chosen; no commit hash can spell it.
const gitWorkTree = "\x00worktree"

var (
	icGitWrite = icons.Lucide("sparkles")

	gitCommitActions = ui.Space(10) // the row under the message: a SizeSM button and its gap
	gitStateWidth    = ui.Space(2)  // the state letter's column, as the Code tab's tree
	gitWriteSide     = ui.Space(6)  // IconAction's box
)

// gitCommitForm is the Uncommitted changes row's detail: the files, each
// checked while the index holds it, over the message and Commit.
type gitCommitForm struct {
	list         widget.List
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

// gitChangesTotal sums the lines of every uncommitted file.
func gitChangesTotal(files []backend.GitChange) (added, deleted int) {
	for _, c := range files {
		added += c.Added
		deleted += c.Deleted
	}
	return added, deleted
}

// commitForm is the detail column while Uncommitted changes is selected.
func (g *gitPanel) commitForm(gtx C, th *ui.Theme, in gitPanelInput) D {
	f := &g.form
	f.settle(gtx)
	read := g.store.changesOf(in.path, in.cur)
	switch {
	case !read.loaded && !read.prev:
		return layout.UniformInset(ui.Space(3)).Layout(gtx, th.SkeletonText(ui.TextSM, unit.Dp(180)).Layout)
	case read.err != "":
		return gitNotice(gtx, th, i18n.T("git.commit.readFailed", i18n.Args{"error": read.err}))
	}
	files, st := read.val.Files, f.state()
	size := gtx.Constraints.Max
	spare := gtx.Metric.PxToDp(size.Y) - unit.Dp(gitFilesFloorRem*remDp)
	formHeight, released := g.messageCol.width(gtx, spare)
	if released {
		g.saveColumn(g.messageCol)
	}
	seam := gtx.Dp(1)
	filesHeight := max(size.Y-formHeight-seam, 0)
	pane := func(height int, w layout.Widget) layout.FlexChild {
		return layout.Rigid(func(gtx C) D {
			gtx.Constraints = layout.Exact(image.Pt(size.X, height))
			return w(gtx)
		})
	}
	layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		pane(filesHeight, func(gtx C) D { return g.changeFiles(gtx, th, in.path, files, st) }),
		layout.Rigid(func(gtx C) D { return D{Size: image.Pt(0, seam)} }),
		pane(formHeight, func(gtx C) D { return g.messageForm(gtx, th, in, files, st) }),
	)
	defer op.Offset(image.Pt(0, filesHeight+seam)).Push(gtx.Ops).Pop()
	handle := gtx
	handle.Constraints = layout.Exact(image.Pt(size.X, formHeight))
	g.messageCol.resize.Layout(handle, th)
	return D{Size: size}
}

func (g *gitPanel) changeFiles(gtx C, th *ui.Theme, repo string, files []backend.GitChange, st gitFormState) D {
	f := &g.form
	staged := gitStagedFiles(files)
	f.all.Value = len(files) > 0 && staged == len(files)
	if f.all.Update(gtx) && !st.staging {
		paths := make([]string, len(files))
		for i, c := range files {
			paths[i] = c.Path
		}
		g.stage(repo, paths, f.all.Value)
	}
	added, deleted := gitChangesTotal(files)
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx C) D {
			gtx.Constraints = layout.Exact(image.Pt(gtx.Constraints.Max.X, gtx.Dp(ui.Space(7))))
			return layout.Inset{Left: ui.Space(2.5), Right: ui.Space(2.5)}.Layout(gtx, func(gtx C) D {
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx C) D {
						box := th.Checkbox(&f.all)
						box.Disabled = st.staging || st.committing
						return box.Layout(gtx)
					}),
					ui.Gap(2),
					layout.Rigid(func(gtx C) D {
						gtx.Constraints.Min = image.Point{}
						return layout.Flex{Alignment: layout.Baseline}.Layout(gtx,
							layout.Rigid(th.Text(ui.Text2XS, strings.ToUpper(i18n.T("git.commit.changes"))).Muted().Weight(font.SemiBold).Layout),
							ui.Gap(1.5),
							layout.Rigid(th.Text(ui.TextXS, i18n.T("git.commit.checked", i18n.Args{"checked": staged, "count": len(files)})).Mono().Muted().Layout),
						)
					}),
					layout.Flexed(1, func(gtx C) D { return D{Size: image.Pt(gtx.Constraints.Min.X, 0)} }),
					layout.Rigid(func(gtx C) D {
						gtx.Constraints.Min = image.Point{}
						return th.DiffStat(added, deleted).Layout(gtx)
					}),
				)
			})
		}),
		layout.Flexed(1, func(gtx C) D {
			list := gitScroll(th, &f.list)
			return list.Layout(gtx, len(files), func(gtx C, i int) D { return g.changeFile(gtx, th, repo, files[i], st) })
		}),
	)
}

// gitChangeLook is a file's state as the Code tab's tree draws it: its letter
// and the tone its name and letter take. A deleted file, which the tree never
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
// it out, the rest of the row opens its diff in the log's place.
func (g *gitPanel) changeFile(gtx C, th *ui.Theme, repo string, c backend.GitChange, st gitFormState) D {
	f := &g.form
	box := mapItem(f.boxes, c.Path)
	box.Value = c.Staged != ""
	if box.Update(gtx) && !st.staging {
		g.stage(repo, []string{c.Path}, box.Value)
	}
	click := mapItem(f.files, c.Path)
	for click.Clicked(gtx) {
		g.detail.open = &gitDiffKey{file: c.Path, oldFile: c.OldPath}
	}
	conflict := c.State == api.FileConflict
	return layout.Inset{Left: ui.Space(1), Right: ui.Space(1)}.Layout(gtx, func(gtx C) D {
		size := image.Pt(gtx.Constraints.Max.X, gtx.Dp(gitRowHeight))
		gtx.Constraints = layout.Exact(size)
		open := g.detail.open != nil && g.detail.open.hash == "" && g.detail.open.file == c.Path
		rowFill(gtx, th, open, click.Hovered())
		return layout.Inset{Left: ui.Space(1.5), Right: ui.Space(1.5)}.Layout(gtx, func(gtx C) D {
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

// gitChangeLine is a file's name in its state's tone, its folder, its lines
// and git's letter for its state.
func gitChangeLine(gtx C, th *ui.Theme, c backend.GitChange) D {
	letter, tone := gitChangeLook(th, c.State)
	dir, name := path.Split(c.Path)
	return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(th.Text(ui.TextXS, gitCleanLine(name)).Mono().In(tone).Layout),
		ui.Gap(1.5),
		layout.Flexed(1, func(gtx C) D {
			return th.Text(ui.TextXS, gitCleanLine(strings.TrimSuffix(dir, "/"))).Muted().Truncated().Layout(gtx)
		}),
		ui.Gap(1.5),
		layout.Rigid(func(gtx C) D {
			if c.Binary {
				return D{}
			}
			gtx.Constraints.Min = image.Point{}
			return th.DiffStat(c.Added, c.Deleted).Layout(gtx)
		}),
		ui.Gap(2),
		layout.Rigid(func(gtx C) D {
			gtx.Constraints.Min.X = gtx.Dp(gitStateWidth)
			return layout.E.Layout(gtx, th.Text(ui.TextXS, letter).Mono().Weight(font.SemiBold).In(tone).Layout)
		}),
	)
}

// messageForm is the message, the sparkle that has an agent write it, and
// Commit, which stands last and filled.
func (g *gitPanel) messageForm(gtx C, th *ui.Theme, in gitPanelInput, files []backend.GitChange, st gitFormState) D {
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
	return layout.Inset{Left: ui.Space(2.5), Right: ui.Space(2.5), Top: ui.Space(2), Bottom: ui.Space(2)}.Layout(gtx, func(gtx C) D {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Flexed(1, func(gtx C) D { return g.messageField(gtx, th, st, staged > 0) }),
			layout.Rigid(func(gtx C) D {
				gtx.Constraints.Min.Y = gtx.Dp(gitCommitActions)
				return layout.S.Layout(gtx, func(gtx C) D { return g.commitRow(gtx, th, st, why, ready) })
			}),
		)
	})
}

// messageField is the textarea with the sparkle in its top right corner, the
// text wrapping short of it; while the agent writes, the field is read only
// and the sparkle is the spinner that cancels it.
func (g *gitPanel) messageField(gtx C, th *ui.Theme, st gitFormState, staged bool) D {
	f := &g.form
	gtx.Constraints.Min = gtx.Constraints.Max
	placeholder := i18n.T("git.commit.placeholder")
	if st.writing {
		placeholder = i18n.T("git.commit.writing")
	}
	ta := th.Textarea(&f.message, placeholder)
	ta.History, ta.Disabled = &f.history, st.writing || st.committing
	ta.MinHeight = gtx.Metric.PxToDp(gtx.Constraints.Max.Y)
	ta.PadX = ui.Space(2.5)
	inset := ui.Space(1)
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
				ui.Fill(gtx, th.Accent, ui.RadiusMD)
			}
			return layout.Center.Layout(gtx, func(gtx C) D { return th.Spinner(gtx, ui.Space(3.5), th.MutedForeground) })
		})
	})
	return D{Size: full}
}

// commitRow is the last failure's first line or what the agent was not shown,
// then Commit.
func (g *gitPanel) commitRow(gtx C, th *ui.Theme, st gitFormState, why string, ready bool) D {
	f := &g.form
	commit := th.Button(&f.commit, i18n.T("git.commit.commit"))
	commit.Keys, commit.Disabled, commit.Busy = ctrlEnterCap(), !ready && !st.committing, st.committing
	return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
		layout.Flexed(1, func(gtx C) D {
			switch {
			case st.err != "":
				first, _, _ := strings.Cut(st.err, "\n")
				l := th.Text(ui.TextXS, gitCleanLine(first)).In(th.Destructive).Truncated()
				return th.Tooltip(g.root, &f.errTip, st.err).Layout(gtx, l.Layout)
			case st.read.Read < st.read.Total:
				return th.Text(ui.TextXS, i18n.T("git.commit.readPart", i18n.Args{"read": strconv.Itoa(st.read.Read), "total": strconv.Itoa(st.read.Total)})).Muted().Truncated().Layout(gtx)
			}
			return D{Size: image.Pt(gtx.Constraints.Min.X, 0)}
		}),
		ui.Gap(2),
		layout.Rigid(func(gtx C) D {
			if why == "" || st.committing {
				return commit.Layout(gtx)
			}
			return th.Tooltip(g.root, &f.tip, why).Layout(gtx, commit.Layout)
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
