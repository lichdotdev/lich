package main

import (
	"image"
	"log"
	"path"
	"slices"
	"strings"
	"time"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/lichdotdev/godemirror"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
	"github.com/lichdotdev/lich/native/ui/codeview"
	"github.com/lichdotdev/lich/native/ui/icons"
)

var icGitBack = icons.Lucide("arrow-left")

// gitDetailPane is the commit open beside the log, the one file of it whose
// diff stands in its place, and the diff view both tabs draw with.
type gitDetailPane struct {
	list  widget.List
	files map[string]*ui.Clickable

	open     *gitDiffKey
	back     ui.IconActionState
	split    bool
	splitBtn ui.IconActionState
	view     *godemirror.DiffView
	viewFail bool
	// patchFor is the answer patch was parsed from, and the file of it.
	patchFor string
	patch    godemirror.FilePatch
	binary   bool
	empty    bool
}

func (d *gitDetailPane) init() {
	d.list.Axis = layout.Vertical
	d.files = map[string]*ui.Clickable{}
}

func (d *gitDetailPane) closeFile() { d.open = nil }

// commitPane is the commit open beside the log, or the one file of it that was
// clicked.
func (g *gitPanel) commitPane(gtx C, th *ui.Theme, in gitPanelInput) D {
	for g.detail.back.Click.Clicked(gtx) {
		g.detail.closeFile()
	}
	if key := g.detail.open; key != nil {
		return g.diffPane(gtx, th, in, *key)
	}
	read := g.store.commit(in.path, g.selected)
	switch {
	case !read.loaded && !read.prev:
		return layout.UniformInset(ui.Space(3)).Layout(gtx, th.SkeletonText(ui.TextSM, unit.Dp(180)).Layout)
	case read.err != "":
		return gitNotice(gtx, th, i18n.T("git.panel.commitFailed", i18n.Args{"error": read.err}))
	}
	c := read.val
	list := gitScroll(th, &g.detail.list)
	return list.Layout(gtx, len(c.Files)+1, func(gtx C, i int) D {
		if i == 0 {
			return gitCommitHead(gtx, th, c)
		}
		return g.detailFile(gtx, th, c.Hash, c.Files[i-1])
	})
}

// gitCommitHead is the commit's subject, then who, when, its hash and every ref
// it carries on one line, then the rest of its message.
func gitCommitHead(gtx C, th *ui.Theme, c backend.GitCommitDetail) D {
	subject, body, _ := strings.Cut(c.Message, "\n")
	multi := func(l ui.LabelStyle) layout.Widget {
		l.MaxLines = 0
		return l.Layout
	}
	when := time.Unix(c.When, 0).In(gtx.Now.Location()).Format("Jan 2, 2006 15:04")
	facts := []string{gitCleanLine(c.Author), when, c.Hash[:min(len(c.Hash), shortHashLen)]}
	for _, r := range c.Refs {
		facts = append(facts, r.Name)
	}
	added, deleted := 0, 0
	for _, f := range c.Files {
		added, deleted = added+f.Added, deleted+f.Deleted
	}
	kids := []layout.FlexChild{
		layout.Rigid(multi(th.Text(ui.TextSM, gitCleanLine(subject)).Weight(font.SemiBold))),
		ui.VGap(1),
		layout.Rigid(func(gtx C) D {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Flexed(1, multi(th.Text(ui.TextXS, strings.Join(facts, " · ")).Muted())),
				ui.Gap(2),
				layout.Rigid(func(gtx C) D {
					if added == 0 && deleted == 0 {
						return D{}
					}
					gtx.Constraints.Min = image.Point{}
					return th.DiffStat(added, deleted).Layout(gtx)
				}),
			)
		}),
	}
	if body = strings.TrimSpace(body); body != "" {
		kids = append(kids, ui.VGap(2), layout.Rigid(multi(th.Text(ui.TextXS, strings.ReplaceAll(body, "\t", "    ")).Muted())))
	}
	return layout.Inset{Left: ui.Space(3), Right: ui.Space(3), Top: ui.Space(3), Bottom: ui.Space(2)}.Layout(gtx, func(gtx C) D {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, kids...)
	})
}

// detailFile is one file the commit changed; a click opens its diff.
func (g *gitPanel) detailFile(gtx C, th *ui.Theme, hash string, f backend.GitCommitFile) D {
	click := mapItem(g.detail.files, f.Path)
	for click.Clicked(gtx) {
		g.detail.open = &gitDiffKey{hash: hash, file: f.Path, oldFile: f.OldPath}
		// The pane chose what to draw before this row: draw it again.
		gtx.Execute(op.InvalidateCmd{})
	}
	return layout.Inset{Left: ui.Space(1), Right: ui.Space(1)}.Layout(gtx, func(gtx C) D {
		return click.Layout(gtx, func(gtx C) D {
			gtx.Constraints = layout.Exact(image.Pt(gtx.Constraints.Max.X, gtx.Dp(gitRowHeight)))
			rowFill(gtx, th, false, click.Hovered())
			return layout.Inset{Left: ui.Space(2), Right: ui.Space(2)}.Layout(gtx, func(gtx C) D {
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
					layout.Flexed(1, func(gtx C) D { return gitFileName(gtx, th, f.Path) }),
					ui.Gap(2),
					layout.Rigid(func(gtx C) D {
						if f.Binary {
							return D{}
						}
						// A baseline row under the row's Exact height would sit at its top.
						gtx.Constraints.Min = image.Point{}
						return th.DiffStat(f.Added, f.Deleted).Layout(gtx)
					}),
				)
			})
		})
	})
}

// gitFileName is a file's name and, muted after it, its folder, which is what
// gives way in a narrow row.
func gitFileName(gtx C, th *ui.Theme, file string) D {
	dir, name := path.Split(file)
	return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(th.Text(ui.TextXS, gitCleanLine(name)).Truncated().Layout),
		ui.Gap(2),
		layout.Flexed(1, th.Text(ui.TextXS, gitCleanLine(strings.TrimSuffix(dir, "/"))).Muted().Truncated().Layout),
	)
}

// diffPane is one of a commit's files' patch under its name, led by the way
// back to the commit.
func (g *gitPanel) diffPane(gtx C, th *ui.Theme, in gitPanelInput, key gitDiffKey) D {
	d := &g.detail
	for d.splitBtn.Click.Clicked(gtx) {
		d.split = !d.split
	}
	splitLabel := i18n.T("diff.dockReviewBody.split")
	if d.split {
		splitLabel = i18n.T("diff.dockReviewBody.unified")
	}
	left := ui.Space(1)
	kids := []layout.FlexChild{layout.Rigid(th.IconAction(g.root, &d.back, icGitBack, i18n.T("git.panel.back"), false).Layout), ui.Gap(1)}
	kids = append(kids,
		layout.Flexed(1, func(gtx C) D { return gitFileName(gtx, th, key.file) }),
		ui.Gap(2),
		layout.Rigid(th.IconAction(g.root, &d.splitBtn, icSplit, splitLabel, d.split).Layout),
	)
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx C) D {
			gtx.Constraints = layout.Exact(image.Pt(gtx.Constraints.Max.X, gtx.Dp(gitRowHeight)))
			return layout.Inset{Left: left, Right: ui.Space(1)}.Layout(gtx, func(gtx C) D {
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx, kids...)
			})
		}),
		layout.Flexed(1, func(gtx C) D {
			gtx.Constraints.Min = gtx.Constraints.Max
			return layout.Inset{Bottom: ui.Space(2)}.Layout(gtx, func(gtx C) D { return d.diffBody(gtx, th, g, in, key) })
		}),
	)
}

func (d *gitDetailPane) diffBody(gtx C, th *ui.Theme, g *gitPanel, in gitPanelInput, key gitDiffKey) D {
	read := g.store.fileDiff(in.path, key)
	switch {
	case !read.loaded && !read.prev:
		return gitLogSkeleton(gtx, th)
	case read.err != "":
		return gitNotice(gtx, th, i18n.T("git.panel.diffFailed", i18n.Args{"error": read.err}))
	}
	if read.loaded {
		d.takeDiff(read, key.file)
	}
	switch {
	case d.binary:
		return gitNotice(gtx, th, i18n.T("git.panel.binary"))
	case d.empty:
		return gitNotice(gtx, th, i18n.T("git.panel.noDiff"))
	}
	if d.view == nil && !d.viewFail {
		view, err := codeview.NewDiffEditor(g.family, g.size, godemirror.DiffOptions{HighlightChanges: true, StyleTags: codeview.StyleTags})
		if err != nil {
			d.viewFail = true
			log.Printf("git diff view: %v", err)
		}
		d.view = view
	}
	if d.view == nil {
		return gitNotice(gtx, th, i18n.T("git.panel.noDiff"))
	}
	t := in.code
	t.Background, t.GutterBackground = th.Surface, th.Surface
	d.view.SetTheme(t)
	d.view.Split = d.split && gtx.Constraints.Max.X >= gtx.Dp(splitMinWidth)
	d.view.SetPatch(d.patch)
	dims, err := d.view.Layout(gtx)
	if err != nil {
		log.Printf("git diff: %v", err)
	}
	return dims
}

// takeDiff parses an answer once. A commit's answer is the one file asked
// for; the work tree's holds every file, and file picks one.
func (d *gitDetailPane) takeDiff(read gitLoaded[string], file string) {
	key := read.key + "\x00" + file
	if d.patchFor == key {
		return
	}
	d.patchFor, d.binary, d.empty = key, false, false
	files, err := parsePatchFiles(read.val)
	if err != nil {
		log.Printf("git diff: %v", err)
	}
	if len(files) == 0 {
		d.empty = true
		return
	}
	// A rename's old side prints no header of its own, so in a commit's
	// answer the first file is the one asked for.
	at := slices.IndexFunc(files, func(f patchFile) bool { return f.path == file })
	if at < 0 {
		d.empty = true
		return
	}
	d.binary = files[at].binary
	if d.patch, err = files[at].filePatch(); err != nil {
		log.Printf("git diff: %v", err)
	}
	d.empty = !d.binary && len(files[at].hunks) == 0
}
