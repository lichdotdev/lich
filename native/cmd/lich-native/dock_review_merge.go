package main

// A merge in progress in the Review: the strip over the files that names what
// is coming in and ends the merge, and what a conflicted file offers instead
// of a revert.

import (
	"cmp"
	"context"
	"image"
	"path"
	"slices"
	"strings"

	"gioui.org/font"
	"gioui.org/layout"

	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

// mergeStripTint is how much of its tone the strip mixes into the background
// while it asks before aborting.
const mergeStripTint = 0.12

// mergeDot is the side of the dot before the merge's name.
var mergeDot = ui.Space(1.5)

type mergeStrip struct {
	commit, abort, keep, confirm ui.Clickable
	commitTip                    ui.Tooltip
	// asking is Abort pressed and waiting on its confirmation.
	asking bool
}

// reverts is whether rel offers a revert: never on a pull request, and never
// mid-merge, where going back to HEAD drops what the merge brought.
func (p *reviewPanel) reverts(rel string) bool {
	return p.pr == nil && p.git.Merging == "" && !slices.Contains(p.git.Conflicted, rel)
}

func (p *reviewPanel) conflicted(rel string) bool {
	return p.pr == nil && slices.Contains(p.git.Conflicted, rel)
}

// conflictsFirst puts a diff's files in the Changes list's order.
func conflictsFirst(order, conflicted []string) {
	changeOrder(order, func(p string) string { return p }, func(p string) bool { return slices.Contains(conflicted, p) })
}

// changeOrder is the order the Changes list and its diff share: the folders
// holding a conflict first, then the rest, the root's before the others, and in
// each folder the conflicted files before the files in git's order.
func changeOrder[T any](files []T, pathOf func(T) string, conflicted func(T) bool) {
	held := map[string]bool{}
	for _, f := range files {
		if conflicted(f) {
			held[path.Dir(pathOf(f))] = true
		}
	}
	first := func(is bool) int {
		if is {
			return 0
		}
		return 1
	}
	slices.SortStableFunc(files, func(a, b T) int {
		da, db := path.Dir(pathOf(a)), path.Dir(pathOf(b))
		return cmp.Or(first(held[da])-first(held[db]), strings.Compare(da, db), first(conflicted(a))-first(conflicted(b)))
	})
}

// hasConflictMarkers is whether a file's diff still adds git's markers.
func hasConflictMarkers(patch string) bool {
	for line := range strings.Lines(patch) {
		for _, marker := range []string{"+<<<<<<< ", "+=======\n", "+>>>>>>> "} {
			if strings.HasPrefix(line, marker) {
				return true
			}
		}
	}
	return false
}

func (p *reviewPanel) layoutMerge(gtx C, th *ui.Theme) D {
	m := &p.merge
	if p.pr != nil || p.git.Merging == "" {
		m.asking = false
		return D{}
	}
	left := len(p.git.Conflicted)
	if m.commit.Clicked(gtx) && left == 0 {
		p.endMerge(true)
	}
	if m.abort.Clicked(gtx) {
		m.asking = true
	}
	if m.keep.Clicked(gtx) {
		m.asking = false
	}
	if m.confirm.Clicked(gtx) {
		m.asking = false
		p.endMerge(false)
	}
	gtx.Constraints.Min.X = gtx.Constraints.Max.X
	fill := th.Card
	if m.asking {
		fill = ui.MixOKLab(th.Background, th.Destructive, mergeStripTint)
	}
	on := th.On(fill)
	return layout.Inset{Left: ui.Space(2), Right: ui.Space(2), Bottom: ui.Space(2)}.Layout(gtx, func(gtx C) D {
		return layout.Background{}.Layout(gtx,
			func(gtx C) D { return ui.Fill(gtx, fill, ui.RadiusLG) },
			func(gtx C) D {
				return layout.Inset{Left: ui.Space(3), Right: ui.Space(2), Top: ui.Space(1.5), Bottom: ui.Space(1.5)}.Layout(gtx, func(gtx C) D {
					return layout.Flex{Alignment: layout.Middle}.Layout(gtx, p.mergeRow(gtx, on, left)...)
				})
			})
	})
}

// layoutStrip is the merge's strip over the whole of Changes, list and diff.
func (p *reviewPanel) layoutStrip(gtx C, th *ui.Theme, in dockInput) D {
	p.git, p.target = in.git, in.checkout
	return p.layoutMerge(gtx, th)
}

// mergeRow is the strip's content: the buttons go under the text where the two
// do not fit on one line, or the text is squeezed into pieces of words.
func (p *reviewPanel) mergeRow(gtx C, th *ui.Theme, left int) []layout.FlexChild {
	text, buttons := p.mergeSides(th, left)
	if naturalWidth(gtx, text)+gtx.Dp(ui.Space(2))+naturalWidth(gtx, buttons) <= gtx.Constraints.Max.X {
		return []layout.FlexChild{layout.Flexed(1, text), ui.Gap(2), layout.Rigid(buttons)}
	}
	return []layout.FlexChild{layout.Flexed(1, func(gtx C) D {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(text), ui.VGap(1.5),
			layout.Rigid(func(gtx C) D {
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
				return layout.E.Layout(gtx, buttons)
			}),
		)
	})}
}

// mergeSides is what the strip says and its two buttons: the merge in
// progress, or the question before aborting it.
func (p *reviewPanel) mergeSides(th *ui.Theme, left int) (text, buttons layout.Widget) {
	m := &p.merge
	row := func(first, second layout.Widget) layout.Widget {
		return func(gtx C) D {
			return ui.Wrap{GapX: ui.Space(2), GapY: ui.Space(2), Justify: ui.JustifyEnd}.Layout(gtx, ui.WrapItem(first), ui.WrapItem(second))
		}
	}
	if m.asking {
		abort := th.Button(&m.confirm, i18n.T("git.merge.abort"))
		abort.Size, abort.Variant = ui.SizeSM, ui.VariantDestructive
		keep := th.Button(&m.keep, i18n.T("git.merge.keep"))
		keep.Size, keep.Variant = ui.SizeSM, ui.VariantGhost
		text = ui.Stack(0.5,
			para(th.Text(ui.TextSM, i18n.T("git.merge.abortAsk")).In(th.Ink(th.Destructive))).Layout,
			th.Text(ui.TextXS, "git merge --abort").Muted().Mono().Layout,
		)
		return text, row(keep.Layout, abort.Layout)
	}
	commit := th.Button(&m.commit, i18n.T("git.merge.commit"))
	commit.Size, commit.Disabled = ui.SizeSM, left > 0
	abort := th.Button(&m.abort, i18n.T("git.merge.abort"))
	abort.Size, abort.Variant = ui.SizeSM, ui.VariantGhost
	blocked := ""
	if left > 0 {
		blocked = i18n.T("git.merge.commitBlocked")
	}
	return p.mergeTitle(th, left), row(abort.Layout, func(gtx C) D {
		return th.Tooltip(p.root, &m.commitTip, blocked).Layout(gtx, commit.Layout)
	})
}

// mergeTitle is a dot, the merge in progress and how many files still keep it
// from being committed.
func (p *reviewPanel) mergeTitle(th *ui.Theme, left int) layout.Widget {
	tone := th.ToneWait
	if left == 0 {
		tone = th.TonePass
	}
	name := para(th.Text(ui.TextXS, mergingText(p.git)).Weight(font.SemiBold))
	return func(gtx C) D {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx C) D {
				side := gtx.Dp(mergeDot)
				gtx.Constraints = layout.Exact(image.Pt(side, side))
				return ui.Fill(gtx, tone, mergeDot/2)
			}),
			ui.Gap(2),
			layout.Flexed(1, func(gtx C) D {
				gtx.Constraints.Min.X = 0
				if left == 0 {
					return name.Layout(gtx)
				}
				return ui.Wrap{GapX: ui.Space(2), GapY: ui.Space(0.5)}.Layout(gtx, ui.WrapItem(name.Layout),
					ui.WrapItem(th.Text(ui.TextXS, i18n.T("git.merge.conflicts", i18n.Args{"count": left})).In(th.Ink(th.ToneWait)).Layout))
			}),
		)
	}
}

// endMerge commits the merge, or aborts it.
func (p *reviewPanel) endMerge(commit bool) {
	path, git := p.target, p.git
	go func() {
		defer p.written(path)
		if !commit {
			if err := p.client.For(path).GitMergeAbort(context.Background(), path); err != nil {
				p.notify(ui.Toast{ID: "git.merge.abortFailed:" + backend.ErrorText(err), Variant: ui.ToastError, Title: i18n.T("git.merge.abortFailed"), Description: backend.ErrorText(err)})
			}
			return
		}
		if err := p.client.For(path).GitMergeCommit(context.Background(), path); err != nil {
			p.notify(ui.Toast{ID: "git.merge.commitFailed:" + backend.ErrorText(err), Variant: ui.ToastError, Title: i18n.T("git.merge.commitFailed"), Description: backend.ErrorText(err)})
			return
		}
		branch := git.Branch
		if branch == "" {
			branch = "HEAD"
		}
		p.notify(ui.Toast{Title: i18n.T("git.merge.merged", i18n.Args{"source": git.Merging, "branch": branch})})
	}()
}

// markResolved stages a conflicted file as it stands.
func (p *reviewPanel) markResolved(rel string) {
	path := p.target
	_, name := splitPath(rel)
	go func() {
		defer p.written(path)
		if err := p.client.For(path).GitMarkResolved(context.Background(), path, rel); err != nil {
			p.notify(ui.Toast{Variant: ui.ToastError, Title: i18n.T("git.merge.markFailed", i18n.Args{"name": name}), Description: backend.ErrorText(err)})
		}
	}()
}

// conflictActions is a conflicted file's header: the state where the line
// counts stand, and Mark resolved where the revert stands, held back while
// the markers are still in. Where the state's words would cut the file's name,
// its glyph says them in a tooltip.
func (c *fileCard) conflictActions(gtx C, th *ui.Theme, p *reviewPanel) []layout.FlexChild {
	said := i18n.T("git.merge.inConflict")
	state := th.Text(ui.TextXS, said).In(th.Ink(th.ToneWait))
	label := i18n.T("git.merge.markResolved")
	if hasConflictMarkers(c.gitText) {
		label = i18n.T("git.resolve.open")
	}
	act := th.Button(&c.resolve, label)
	act.Size = ui.SizeXS
	actions := func(state layout.Widget) []layout.FlexChild {
		return []layout.FlexChild{ui.Gap(2), layout.Rigid(state), ui.Gap(2), layout.Rigid(act.Layout)}
	}
	whole := actions(state.Layout)
	// Attach counts whether or not it is there, or the words would come and go
	// with the pointer.
	taken := gtx.Dp(ui.Space(2)) + gtx.Dp(ui.Space(2)+ui.IconActionSize)
	if c.previewsMarkdown() {
		taken += gtx.Dp(ui.Space(2) + ui.IconActionSize)
	}
	full := append(c.name(th), whole...)
	if taken+naturalWidth(gtx, func(gtx C) D { return layout.Flex{}.Layout(gtx, full...) }) <= gtx.Constraints.Max.X {
		return whole
	}
	return actions(func(gtx C) D {
		return th.Tooltip(p.root, &c.conflictTip, said).Layout(gtx, func(gtx C) D {
			return icConflict.Layout(gtx, ui.Space(3), state.Color)
		})
	})
}
