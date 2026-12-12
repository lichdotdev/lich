package main

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"gioui.org/font"
	"gioui.org/layout"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
	"github.com/lichdotdev/lich/native/ui/icons"
)

const sectionWorktrees = "worktrees"

// worktreesKey names the Worktrees row for the search; nothing is stored under
// it.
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
	icWorktrees       = icons.Lucide("folder-git-2")
)

// worktreeRemoval is a worktree the person picked, and its project.
type worktreeRemoval struct {
	project settingsProject
	facts   api.WorktreeFacts
}

// worktreesSettings is Settings › Worktrees: the worktrees of the scope's
// projects, the ones picked, and the question before they go.
type worktreesSettings struct {
	store *worktreesStore
	// inUse is whether something open runs in a checkout, which keeps it.
	inUse func(path string) bool
	// take removes one the person confirmed, or asks what its own state needs
	// asked; it runs off the frame.
	take func(worktreeRemoval)
	fail func(text string)

	picks  map[string]*ui.Bool
	tips   map[string]*ui.Tooltip
	remove ui.Clickable

	dialog          ui.DialogState
	cancel, confirm ui.Clickable

	// mu guards the question, which is built off the frame from a fresh read.
	mu      sync.Mutex
	reading bool
	asking  bool
	targets []worktreeRemoval
}

// worktreeProjects are the projects the page lists: the scope's own, or every
// open one of the machine whose Global is open; none while it is not on screen.
func (s *settingsScreen) worktreeProjects() []settingsProject {
	if !s.open || s.section != sectionWorktrees {
		return nil
	}
	server := backend.ServerOf(s.scope)
	return slices.DeleteFunc(slices.Clone(s.projects), func(p settingsProject) bool {
		if s.inProject() {
			return p.id != s.scope
		}
		return backend.ServerOf(p.id) != server
	})
}

// worktreeState is what a row says of wt, and whether it can be picked: one in
// use or one git could not read stays.
func worktreeState(wt api.WorktreeFacts, inUse bool, merged backend.PullRequest) (text string, pickable bool) {
	switch {
	case inUse:
		return i18n.T("settings.worktrees.sessionOpen"), false
	case wt.Error != "":
		return i18n.T("settings.worktrees.notChecked"), false
	case wt.Changes > 0:
		return i18n.T("settings.worktrees.changes", i18n.Args{"count": wt.Changes}), true
	case merged.Number != 0:
		return i18n.T("settings.worktrees.merged", i18n.Args{"number": merged.Number}), true
	case wt.Ahead > 0:
		return i18n.T("settings.worktrees.ahead", i18n.Args{"count": wt.Ahead, "base": strings.TrimPrefix(wt.Base, remoteBranchPrefix)}), true
	}
	return i18n.T("settings.worktrees.nothing", i18n.Args{"base": strings.TrimPrefix(wt.Base, remoteBranchPrefix)}), true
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

// worktreesPaneRows is the page: its title with Remove, then each project's
// worktrees, the last used first, under its name where there are several.
func (s *settingsScreen) worktreesPaneRows(th *ui.Theme, title string) []layout.Widget {
	p := &s.worktrees
	projects := s.worktreeProjects()
	seen := make([]worktreesSeen, len(projects))
	listed, loading := map[string]bool{}, false
	for i, proj := range projects {
		seen[i] = p.store.of(proj.path)
		loading = loading || !seen[i].loaded
		for _, wt := range seen[i].list {
			listed[wt.Path] = true
		}
	}
	for path := range p.picks {
		if !listed[path] {
			delete(p.picks, path)
		}
	}
	rows := []layout.Widget{func(gtx C) D { return s.worktreesTitle(gtx, th, title) }}
	first := true
	for i, proj := range projects {
		list := worktreeRows(th, s, seen[i])
		if len(list) == 0 {
			continue
		}
		if !s.inProject() {
			rows = append(rows, groupHeading(th, proj.name, first))
		}
		rows, first = append(rows, list...), false
	}
	if first && !loading {
		rows = append(rows, func(gtx C) D {
			return layout.Inset{Left: rowPadX}.Layout(gtx, th.Text(settingsDescSize, i18n.T("settings.worktrees.none")).Muted().Layout)
		})
	}
	return rows
}

// worktreeRows are one project's rows, skeletons until its first read.
func worktreeRows(th *ui.Theme, s *settingsScreen, seen worktreesSeen) []layout.Widget {
	var rows []layout.Widget
	if !seen.loaded {
		for range worktreeSkeletonRows {
			rows = append(rows, func(gtx C) D { return worktreeSkeleton(gtx, th) })
		}
		return rows
	}
	if seen.err != "" {
		return []layout.Widget{func(gtx C) D {
			return layout.Inset{Left: rowPadX}.Layout(gtx, th.Text(ui.TextXS, seen.err).In(th.Destructive).Wrapped().Layout)
		}}
	}
	list := slices.Clone(seen.list)
	slices.SortStableFunc(list, func(a, b api.WorktreeFacts) int { return int(b.UsedAt - a.UsedAt) })
	for _, wt := range list {
		size, measured := seen.sizes[wt.Path]
		merged := seen.merged[wt.Head]
		rows = append(rows, func(gtx C) D { return s.worktreeRow(gtx, th, wt, merged, size, measured) })
	}
	return rows
}

func (p *worktreesSettings) isReading() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.reading
}

func (s *settingsScreen) worktreesTitle(gtx C, th *ui.Theme, title string) D {
	p := &s.worktrees
	count := 0
	for _, b := range p.picks {
		// Taken here, ahead of the rows, so the count is the click's own frame's.
		b.Update(gtx)
		if b.Value {
			count++
		}
	}
	if p.remove.Clicked(gtx) && count > 0 && !p.isReading() {
		s.askWorktrees()
	}
	label := i18n.T("settings.worktrees.removeNone")
	if count > 0 {
		label = i18n.T("settings.worktrees.remove", i18n.Args{"count": count})
	}
	b := th.Button(&p.remove, label)
	b.Variant, b.Size, b.Disabled = ui.VariantDestructive, ui.SizeSM, count == 0 || p.isReading()
	return layout.Inset{Bottom: ui.Space(4)}.Layout(gtx, func(gtx C) D {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Flexed(1, th.Text(settingsTitle, title).Weight(font.SemiBold).Leading(32).Layout),
			layout.Rigid(b.Layout),
		)
	})
}

// worktreeRow is one worktree, a click that picks it: its folder's name, its
// state, its size once measured and the day it was last used.
func (s *settingsScreen) worktreeRow(gtx C, th *ui.Theme, wt api.WorktreeFacts, merged backend.PullRequest, size int64, measured bool) D {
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
	state, pickable := worktreeState(wt, inUse, merged)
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
	return th.TooltipCard(s.root, tip, func(gtx C) D { return worktreeTip(gtx, th.On(th.Popover), wt, day) }).Layout(gtx, func(gtx C) D {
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

// worktreeTip is what the row left off its line: the branch, the path, when it
// was last used and why git could not read it.
func worktreeTip(gtx C, th *ui.Theme, wt api.WorktreeFacts, day string) D {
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
	if wt.Error != "" {
		lines = append(lines, ui.VGap(0.5), layout.Rigid(th.Text(ui.TextXS, wt.Error).In(th.Destructive).Wrapped().Layout))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, lines...)
}
