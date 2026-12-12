package main

import (
	"cmp"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	"gioui.org/font"
	"gioui.org/layout"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

// worktreesKey names the Worktrees group for the search; nothing is stored
// under it.
const worktreesKey = "worktrees.list"

// remoteBranchPrefix is cut off a base for its row: "origin/main" reads main.
const remoteBranchPrefix = "origin/"

const (
	bytesPerGB = 1000 * bytesPerMB
	// worktreeSkeletonRows stands for a list not read yet.
	worktreeSkeletonRows = 6
)

// A row's height, and its columns after the box: the name, the size and the
// date, the state taking the rest.
var (
	worktreeRowHeight = ui.Space(9)
	worktreeNameWidth = ui.Space(50)
	worktreeSizeWidth = ui.Space(16)
	worktreeDateWidth = ui.Space(22)
	worktreeBarWidth  = ui.Space(11)
)

// worktreeRemoval is a worktree the person picked, and its project.
type worktreeRemoval struct {
	project settingsProject
	facts   api.WorktreeFacts
}

// worktreesSettings is Version Control's Worktrees group: the project's
// worktrees, the ones picked, and the way to remove them.
type worktreesSettings struct {
	store *worktreesStore
	// inUse is whether something open runs in a checkout, which keeps it.
	inUse func(path string) bool
	// ask puts up the question about the picked worktrees, and fail says why
	// they could not be read for it; both run off the frame.
	ask  func([]worktreeRemoval)
	fail func(text string)

	picks  map[string]*ui.Bool
	tips   map[string]*ui.Tooltip
	remove ui.Clickable
	// reading is a fresh read running for the question.
	reading atomic.Bool
}

// worktreeProjects is the project whose worktrees are on screen, none while the
// group is not.
func (s *settingsScreen) worktreeProjects() []settingsProject {
	if !s.open || s.section != sectionVersionControl || !s.inProject() {
		return nil
	}
	if i := slices.IndexFunc(s.projects, func(p settingsProject) bool { return p.id == s.scope }); i >= 0 {
		return s.projects[i : i+1]
	}
	return nil
}

// worktreeState is what a row says of wt, and whether it can be picked. What
// stays is what a removal would lose or is not lich's to delete: a session at
// work, uncommitted files, commits on no branch and in no merged pull request,
// a worktree git could not read, and one lich did not create.
func worktreeState(wt api.WorktreeFacts, inUse bool, merged backend.PullRequest, forge string) (text string, pickable bool) {
	base := strings.TrimPrefix(wt.Base, remoteBranchPrefix)
	switch {
	case inUse:
		return i18n.T("settings.worktrees.sessionOpen"), false
	case wt.Changes > 0:
		return i18n.T("settings.worktrees.changes", i18n.Args{"count": wt.Changes}), false
	case wt.Error != "":
		return i18n.T("settings.worktrees.notChecked"), false
	case merged.Number != 0:
		return i18n.T("settings.worktrees.merged", i18n.Args{"number": changeRef(forge, merged.Number)}), !wt.Adopted
	case wt.Ahead > 0:
		return i18n.T("settings.worktrees.ahead", i18n.Args{"count": wt.Ahead, "base": base}), !wt.Adopted && wt.Branch != ""
	}
	return i18n.T("settings.worktrees.nothing", i18n.Args{"base": base}), !wt.Adopted
}

// sizeLabel is a worktree's size in the unit that keeps it short.
func sizeLabel(n int64) string {
	switch {
	case n >= bytesPerGB:
		return fmt.Sprintf("%.1f GB", float64(n)/bytesPerGB)
	case n >= bytesPerMB:
		return fmt.Sprintf("%d MB", wholeMegabytes(n))
	}
	return "<1 MB"
}

// worktreesPaneRows is the group: its heading with Remove, then the project's
// worktrees, the last used first.
func (s *settingsScreen) worktreesPaneRows(th *ui.Theme) []layout.Widget {
	p := &s.worktrees
	projects := s.worktreeProjects()
	if len(projects) == 0 || p.store == nil {
		return nil
	}
	path := projects[0].path
	seen := p.store.of(path)
	for picked := range p.picks {
		if !slices.ContainsFunc(seen.list, func(wt api.WorktreeFacts) bool { return wt.Path == picked }) {
			delete(p.picks, picked)
		}
	}
	rows := []layout.Widget{func(gtx C) D { return s.worktreesHeading(gtx, th) }}
	note := func(l ui.LabelStyle) layout.Widget {
		return func(gtx C) D { return layout.Inset{Left: rowPadX}.Layout(gtx, l.Wrapped().Layout) }
	}
	switch {
	case !seen.loaded:
		for range worktreeSkeletonRows {
			rows = append(rows, func(gtx C) D { return worktreeSkeleton(gtx, th) })
		}
		return rows
	case seen.err != "":
		return append(rows, note(th.Text(ui.TextXS, seen.err).In(th.Destructive)))
	case len(seen.list) == 0:
		return append(rows, note(th.Text(ui.TextXS, i18n.T("settings.worktrees.none")).Muted()))
	}
	list := slices.Clone(seen.list)
	slices.SortStableFunc(list, func(a, b api.WorktreeFacts) int { return cmp.Compare(b.UsedAt, a.UsedAt) })
	for _, wt := range list {
		size, measured := seen.sizes[wt.Path]
		merged := seen.merged[wt.Head]
		rows = append(rows, func(gtx C) D { return s.worktreeRow(gtx, th, wt, merged, p.store.forge(path), size, measured) })
	}
	return rows
}

func (s *settingsScreen) worktreesHeading(gtx C, th *ui.Theme) D {
	p := &s.worktrees
	count := 0
	for _, b := range p.picks {
		// Taken here, ahead of the rows, so the count is the click's own frame's.
		b.Update(gtx)
		if b.Value {
			count++
		}
	}
	label := i18n.T("settings.worktrees.removeNone")
	if count > 0 {
		label = i18n.T("settings.worktrees.remove", i18n.Args{"count": count})
	}
	if p.remove.Clicked(gtx) && count > 0 && !p.reading.Load() {
		s.askWorktrees()
	}
	b := th.Button(&p.remove, label)
	b.Variant, b.Size, b.Disabled = ui.VariantDestructive, ui.SizeSM, count == 0 || p.reading.Load()
	title := th.Text(ui.Text2XS, strings.ToUpper(i18n.T("settings.worktrees.title"))).Muted().Weight(font.SemiBold)
	return layout.Inset{Left: rowPadX, Top: groupGapAbove, Bottom: groupGapBelow}.Layout(gtx, func(gtx C) D {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx, layout.Flexed(1, title.Layout), layout.Rigid(b.Layout))
	})
}

// worktreeRow is one worktree, a click that picks it: its folder's name, its
// state, its size once measured and the day it was last used.
func (s *settingsScreen) worktreeRow(gtx C, th *ui.Theme, wt api.WorktreeFacts, merged backend.PullRequest, forge string, size int64, measured bool) D {
	p := &s.worktrees
	if p.picks == nil {
		p.picks, p.tips = map[string]*ui.Bool{}, map[string]*ui.Tooltip{}
	}
	pick, tip := p.picks[wt.Path], p.tips[wt.Path]
	if pick == nil {
		pick = new(ui.Bool)
		p.picks[wt.Path] = pick
	}
	if tip == nil {
		tip = new(ui.Tooltip)
		p.tips[wt.Path] = tip
	}
	inUse := p.inUse(wt.Path)
	state, pickable := worktreeState(wt, inUse, merged, forge)
	if !pickable {
		pick.Value = false
	}
	used := gtx.Now
	if !inUse {
		used = time.Unix(wt.UsedAt, 0).In(gtx.Now.Location())
	}
	day := dayLabel(used, gtx.Now)
	bar := layout.Widget(th.SkeletonText(ui.TextXS, worktreeBarWidth).Layout)
	if measured {
		bar = th.Text(ui.TextXS, sizeLabel(size)).Mono().Muted().Layout
	}
	box := th.Checkbox(pick)
	box.Disabled = !pickable
	row := func(gtx C) D {
		return worktreeColumns(gtx, box.Layout,
			th.Text(ui.TextSM, filepath.Base(wt.Path)).Weight(font.Medium).Truncated().Layout,
			th.Text(ui.TextXS, state).Muted().Truncated().Layout, bar,
			th.Text(ui.TextXS, day).Muted().Layout)
	}
	return th.TooltipCard(s.root, tip, func(gtx C) D { return worktreeTip(gtx, th.On(th.Popover), wt, merged.Number != 0, day) }).Layout(gtx, func(gtx C) D {
		if !pickable {
			return row(gtx)
		}
		return pick.Layout(gtx, row)
	})
}

// worktreeColumns lays a row's pieces out, loaded or not, so nothing moves when
// the list arrives.
func worktreeColumns(gtx C, box, name, state, size, date layout.Widget) D {
	h := gtx.Dp(worktreeRowHeight)
	gtx.Constraints.Min.X = gtx.Constraints.Max.X
	gtx.Constraints.Min.Y, gtx.Constraints.Max.Y = h, h
	return layout.Inset{Left: rowPadX, Right: rowPadX}.Layout(gtx, func(gtx C) D {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(box), ui.Gap(2.5),
			ui.FixedColumn(worktreeNameWidth, name),
			layout.Flexed(1, ui.Spanning(state)),
			ui.FixedColumn(worktreeSizeWidth, ui.AlignEnd(size)),
			ui.FixedColumn(worktreeDateWidth, ui.AlignEnd(date)),
		)
	})
}

func worktreeSkeleton(gtx C, th *ui.Theme) D {
	box := th.Checkbox(new(ui.Bool))
	box.Disabled = true
	return worktreeColumns(gtx, box.Layout, th.SkeletonText(ui.TextSM, ui.Space(24)).Layout, th.SkeletonText(ui.TextXS, ui.Space(32)).Layout,
		th.SkeletonText(ui.TextXS, worktreeBarWidth).Layout, th.SkeletonText(ui.TextXS, ui.Space(12)).Layout)
}

// worktreeStays is why wt cannot be picked, where its state does not say it.
func worktreeStays(wt api.WorktreeFacts, merged bool) []string {
	var reasons []string
	if wt.Error != "" {
		reasons = append(reasons, wt.Error)
	}
	if wt.Adopted {
		reasons = append(reasons, i18n.T("settings.worktrees.notCreated"))
	}
	if wt.Branch == "" && wt.Ahead > 0 && !merged {
		reasons = append(reasons, i18n.T("settings.worktrees.loose", i18n.Args{"count": wt.Ahead}))
	}
	return reasons
}

// worktreeTip is what the row left off its line: the branch, the path, when it
// was last used and why it stays where the state does not say it.
func worktreeTip(gtx C, th *ui.Theme, wt api.WorktreeFacts, merged bool, day string) D {
	branch := wt.Branch
	if branch == "" {
		branch = i18n.T("settings.worktrees.noBranch")
	}
	lines := []layout.FlexChild{
		layout.Rigid(th.Text(ui.TextXS, branch).Mono().Wrapped().Layout),
		ui.VGap(0.5),
		layout.Rigid(th.Text(ui.TextXS, displayPath(wt.Path)).Mono().Muted().Wrapped().Layout),
		ui.VGap(0.5),
		layout.Rigid(th.Text(ui.TextXS, i18n.T("settings.worktrees.lastUsed", i18n.Args{"day": day})).Muted().Layout),
	}
	for _, reason := range worktreeStays(wt, merged) {
		lines = append(lines, ui.VGap(0.5), layout.Rigid(th.Text(ui.TextXS, reason).Wrapped().Layout))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, lines...)
}
