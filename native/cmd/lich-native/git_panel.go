package main

// Changes: the screen that takes the stage for the repository of the active
// session, opened from its line counts or its branch. It shows one job at a
// time: Changes, what was touched and what to commit, or History, what was.
// The branch in its header opens the branches.

import (
	"context"
	"image"
	"image/color"
	"log"
	"math"
	"strconv"
	"strings"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

	driver "github.com/lichdotdev/gio-driver"
	"github.com/lichdotdev/godemirror"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

const (
	gitChangesWidthKey = "lich.git.changes.width"
	gitLogWidthKey     = "lich.git.log.width"
	// gitFilesFloorRem is what a message growing leaves the files over it.
	gitFilesFloorRem = 5
	// gitDiffFloorRem is what dragging the left column leaves the diff.
	gitDiffFloorRem = 18
)

// gitColumnGap is the space between a narrow island's two columns.
const gitColumnGap = gutter

// gitBranchMax is how much of the branch's name the header shows.
var gitBranchMax = unit.Dp(280)

// gitTab is the panel's tab, the index the strip keeps.
type gitTab int

const (
	gitTabChanges gitTab = iota
	gitTabHistory
)

// gitColumn is a side column whose width is dragged and kept.
type gitColumn struct {
	key                 string
	rem, minRem, maxRem float64
	// floor is what the column's header needs, over minRem.
	floor unit.Dp
	// fit is the floor the way back's whole name asks for, over the kept width.
	fit    unit.Dp
	resize ui.ResizeHandle
}

// width is the column's width in a body with room to spare for it, reading the
// frame's drag; released says the drag ended.
func (c *gitColumn) width(gtx C, room unit.Dp) (px int, released bool) {
	lo := max(unit.Dp(c.minRem*remDp), c.floor, c.fit)
	ceiling := max(min(room, unit.Dp(c.maxRem*remDp)), lo)
	got, released := c.resize.Update(gtx, max(unit.Dp(c.rem*remDp), c.fit), lo, ceiling)
	got = min(max(got, lo), ceiling)
	// What only a long name on the way back asks for is not kept: the next
	// session's may be short.
	if released || got > c.fit {
		c.rem = float64(got) / remDp
	}
	return gtx.Dp(got), released
}

// reviewTab is the Review as the Changes tab holds it:
//
//	layoutBody(gtx, th, in)  the diff of every changed file
//	layoutStrip(gtx, th, in) the merge in progress, over the diff
//	reading()                which file the diff's top stands in, of how many
//	layoutActions(gtx, th)   split or unified, collapse all, for the header
//	reveal(path)             bring path's card up, open
//	hidden()                 off screen: stop polling
//	holdsKeys(gtx)           a field of its own has focus
//	resolverShown(in)        a conflict is open over the screen
type reviewTab interface {
	layoutBody(gtx C, th *ui.Theme, in dockInput) error
	layoutStrip(gtx C, th *ui.Theme, in dockInput) D
	layoutActions(gtx C, th *ui.Theme) D
	reading() (at, total int)
	reveal(path string)
	hidden()
	holdsKeys(gtx C) bool
	resolverShown(in dockInput) bool
}

// gitPanelInput is what the panel reads of the window each frame. sessions
// are the project's, by the branch they are on.
type gitPanelInput struct {
	path     string
	sessions map[string]sessionView
	// here is the session working in path, nil for none: a checkout there
	// changes the branch under its agent.
	here *sessionView
	code godemirror.Theme
	// cur is path's status; status reads any checkout's, the one a merged
	// branch is checked out in included.
	cur    backend.DiffStats
	status func(path string) (backend.DiffStats, bool)
	// newKind is the provider a new session would start with, the switched
	// off ones left out: it writes the commit message when no session works
	// in path.
	newKind string
	// branchPR is the branch's pull request and prRead whether the forge
	// answered for it; base is where the checkout stands against the default
	// branch, forge its remote's.
	branchPR *backend.PullRequest
	prRead   bool
	base     *backend.BaseStatus
	forge    string
	// back names the session the screen was opened over, and review is what
	// the Review reads of it.
	back   string
	review dockInput
}

// gitUnder is what the screen stands on: a change of any of it means the
// person went somewhere else, and the screen closes.
type gitUnder struct {
	session, console, editor          string
	settings, pulls, usage, extension bool
}

// gitRowState is a list row's clickable and its menus.
type gitRowState struct {
	click         ui.Clickable
	moreTip       ui.Tooltip
	more          ui.Clickable
	menu, context ui.MenuState
}

type gitPanel struct {
	root   *ui.Root
	store  *gitStore
	family string
	size   unit.Sp

	open bool
	// standing is that open has been seen by a frame, which under was taken on.
	standing bool
	under    gitUnder
	back     ui.Clickable
	// review is the Changes tab's right side: every changed file's diff.
	review reviewTab
	// tour is the window's guided tour, which points at the Review.
	tour *driver.Tour
	path string
	// changesCol is the files of Changes; logCol the log once a commit is open
	// beside it.
	changesCol, logCol gitColumn
	// single is a screen too narrow for two islands: its one holds the files or
	// their diffs, not both, and diffOpen which of them it is on then.
	single, diffOpen bool
	filesBack        ui.Clickable

	tabs                  ui.TabsState
	filter                gitLogFilter
	filterRef             string // the name of filter.ref
	query, file           widget.Editor
	typedQuery, typedFile string
	typedAt               time.Time
	sinceDays             int
	// filtering is whether the filters' line was asked for; it also shows while
	// one of them is set.
	filtering            bool
	filters              ui.IconActionState
	dropRef              ui.Clickable
	authorMenu, dateMenu ui.MenuState
	author, date         ui.Clickable

	log  widget.List
	rows map[string]*gitRowState
	// selected is the commit open beside the log, "" for none.
	selected string

	detail gitDetailPane
	form   gitCommitForm
	pr     gitPR
	// width is the screen's, in px; showPR opens a pull request.
	width  int
	showPR func(number int, url string)
	picker gitPicker
	// shown is whether the panel was on screen last frame: opening it picks
	// the tab.
	shown bool
	branchOps
}

func newGitPanel(ctx context.Context, client *backend.Client, root *ui.Root, invalidate func(), notify func(ui.Toast), family string, size unit.Sp) *gitPanel {
	g := &gitPanel{root: root, family: family, size: size,
		notify: notify, invalidate: invalidate,
		changesCol: gitColumn{key: gitChangesWidthKey, rem: 19.5, minRem: 14, maxRem: 40, resize: ui.ResizeHandle{Edge: ui.PanelEdgeRight}},
		logCol:     gitColumn{key: gitLogWidthKey, rem: 31.25, minRem: 16, maxRem: 60, resize: ui.ResizeHandle{Edge: ui.PanelEdgeRight}},
		store:      &gitStore{ctx: ctx, client: client, invalidate: invalidate},
		rows:       map[string]*gitRowState{},
	}
	g.log.Axis = layout.Vertical
	g.detail.init()
	g.form.init()
	g.picker.init()
	return g
}

// hidden stops the reads of a screen nobody is looking at.
func (g *gitPanel) hidden() {
	g.store.close()
	g.hideReview()
	g.pr.panel.Close()
	g.shown = false
}

func (g *gitPanel) hideReview() {
	if g.review != nil {
		g.review.hidden()
	}
}

func (g *gitPanel) holdsKeys(gtx C) bool {
	if !g.open {
		return false
	}
	return gtx.Focused(&g.query) || gtx.Focused(&g.file) || gtx.Focused(&g.form.message) ||
		g.picker.panel.Opened() || g.pr.panel.Opened() || g.authorMenu.Opened() || g.dateMenu.Opened() ||
		g.editing != nil || g.menuOpen ||
		g.tab() == gitTabChanges && g.review != nil && g.review.holdsKeys(gtx)
}

// act runs the back button before the window reads whether the screen is up.
func (g *gitPanel) act(gtx C) {
	for g.back.Clicked(gtx) {
		g.open = false
	}
}

// reveal opens the screen on Changes.
func (g *gitPanel) reveal() {
	g.open, g.shown = true, true
	g.show(gitTabChanges)
}

// layout draws the panel in gtx.Constraints.Max.
func (g *gitPanel) layout(gtx C, th *ui.Theme, in gitPanelInput) {
	if in.path != g.path {
		g.path, g.selected = in.path, ""
		g.filter.ref, g.filterRef = "", ""
		g.detail.closeFile()
		g.diffOpen = false
		// Drops a file picked and not yet loaded, which the new checkout may
		// also have.
		g.hideReview()
	}
	g.applyTyped(gtx)
	g.store.follow(in.path, g.filter)
	view := g.store.snapshot()
	g.openOnWork(in)

	size := gtx.Constraints.Max
	g.width = size.X
	g.single = size.X < gtx.Dp(pullsSingleWidth)
	fit := unit.Dp(0)
	if !g.single {
		fit = g.backFit(gtx, th, in, gtx.Metric.PxToDp(size.X)-unit.Dp(gitDiffFloorRem*remDp))
	}
	g.changesCol.fit, g.logCol.fit = fit, fit
	gtx.Constraints = layout.Exact(size)
	// Ahead of the layout: how many islands there are hangs on the tab.
	g.tabs.Update(gtx)
	conflict := g.conflictShown(in)
	// The status answers a folder with no repository in it with nothing.
	noRepository := in.review.isGit && in.review.git.Branch == "" && in.review.git.Head == ""
	var read gitLoaded[backend.GitChanges]
	if !conflict && !noRepository && g.tab() == gitTabChanges {
		g.form.settle(gtx)
		read = g.store.changesOf(in.path, in.cur)
	}
	switch {
	case conflict:
		gitIsland(gtx, th, image.Point{}, size, func(gtx C, th *ui.Theme) { g.reviewBody(gtx, th, in) })
	case !g.single && !noRepository && (g.tab() == gitTabHistory && g.selected != "" || read.err == "" && len(read.val.Files) > 0):
		g.twoIslands(gtx, th, view, in, read.val.Files)
	default:
		gitIsland(gtx, th, image.Point{}, size, func(gtx C, th *ui.Theme) {
			header := append(g.leadingControls(th, in), g.endControls(th, view, in)...)
			underHeader(gtx, th, header, func(gtx C) D {
				gtx.Constraints.Min = gtx.Constraints.Max
				switch {
				case noRepository:
					g.hideReview()
					return gitNotice(gtx, th, i18n.T("diff.reviewPanel.notRepository"))
				case g.tab() == gitTabChanges:
					return g.changesTab(gtx, th, in, read)
				}
				return g.historyTab(gtx, th, view, in)
			})
		})
	}
	// A click inside this frame opens or closes a conflict after the screen
	// was chosen.
	if conflict != g.conflictShown(in) {
		gtx.Execute(op.InvalidateCmd{})
	}
}

// conflictShown is whether a conflict open on Changes has the whole screen.
func (g *gitPanel) conflictShown(in gitPanelInput) bool {
	return g.tab() == gitTabChanges && g.review != nil && g.review.resolverShown(in.review)
}

// openOnWork picks the tab as the panel opens: Changes when there is something
// to commit, else History.
func (g *gitPanel) openOnWork(in gitPanelInput) {
	if g.shown {
		return
	}
	g.shown = true
	g.show(gitTabHistory)
	if in.cur.Files > 0 {
		g.show(gitTabChanges)
	}
}

func (g *gitPanel) tab() gitTab { return gitTab(g.tabs.Selected) }

func (g *gitPanel) show(t gitTab) { g.tabs.Selected = int(t) }

func (g *gitPanel) backButton(gtx C, th *ui.Theme, in gitPanelInput) D {
	gtx.Constraints.Min = image.Point{}
	gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, g.backMax(gtx, th, in.cur.Files))
	return g.backStyle(th, in).Layout(gtx)
}

func (g *gitPanel) backStyle(th *ui.Theme, in gitPanelInput) ui.ButtonStyle {
	b := th.Button(&g.back, gitCleanLine(in.back))
	b.Variant, b.Icon = ui.VariantSecondary, icGitBack
	return b
}

func (g *gitPanel) tabStrip(gtx C, th *ui.Theme, in gitPanelInput) D {
	gtx.Constraints.Min = image.Point{}
	tabs := g.tabsOf(th, in.cur.Files)
	gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, tabs.NaturalWidth(gtx))
	return tabs.Layout(gtx)
}

// historyTab is the log in one island. Only a narrow one holds the open commit
// beside it.
func (g *gitPanel) historyTab(gtx C, th *ui.Theme, view gitLogView, in gitPanelInput) D {
	g.hideReview()
	if g.selected == "" {
		return g.history(gtx, th, view)
	}
	return g.columns(gtx, &g.logCol,
		func(gtx C) D { return g.history(gtx, th, view) },
		func(gtx C) D {
			return layout.Inset{Right: ui.Space(2), Bottom: ui.Space(2)}.Layout(gtx, func(gtx C) D { return g.commitWell(gtx, th, in) })
		})
}

// columns lays left, as wide as it was dragged, and right, a gutter apart with
// no rule; the handle is that gutter.
func (g *gitPanel) columns(gtx C, c *gitColumn, left, right layout.Widget) D {
	size := gtx.Constraints.Max
	space := gtx.Dp(gitColumnGap)
	width, released := c.width(gtx, gtx.Metric.PxToDp(size.X)-unit.Dp(gitDiffFloorRem*remDp))
	if released {
		g.saveColumn(*c)
	}
	func() {
		defer op.Offset(image.Pt(width+space, 0)).Push(gtx.Ops).Pop()
		pane := gtx
		pane.Constraints = layout.Exact(image.Pt(max(size.X-width-space, 0), size.Y))
		defer clip.Rect{Max: pane.Constraints.Max}.Push(gtx.Ops).Pop()
		right(pane)
	}()
	pane := gtx
	pane.Constraints = layout.Exact(image.Pt(width, size.Y))
	left(pane)
	c.resize.LayoutGap(pane, space)
	return D{Size: size}
}

func (g *gitPanel) saveColumn(c gitColumn) {
	rem := strconv.FormatFloat(c.rem, 'f', -1, 64)
	go func() {
		if err := g.store.client.SetSetting(g.store.ctx, c.key, "", rem); err != nil {
			log.Printf("git panel width: %v", err)
		}
	}()
}

// loadColumns reads the stored widths; an unset or unreadable one keeps the
// default.
func (g *gitPanel) loadColumns(ctx context.Context, c *backend.Client) error {
	for _, col := range []*gitColumn{&g.changesCol, &g.logCol} {
		raw, err := c.GetSetting(ctx, col.key, "")
		if err != nil {
			return err
		}
		col.rem = parseGitRem(raw, col.rem, col.minRem, col.maxRem)
	}
	return nil
}

// gitNotice is the quiet line a pane shows instead of its content, on the
// rows' 14px edge.
func gitNotice(gtx C, th *ui.Theme, text string) D {
	return th.PanelNotice(text, ui.Space(4)).Layout(gtx)
}

// rowFill paints a row's selection or hover, the window's lists' language.
func rowFill(gtx C, th *ui.Theme, selected, hovered bool) {
	if selected || hovered {
		ui.Fill(gtx, rowGround(th, selected, hovered), ui.RadiusLG)
	}
}

// rowGround is what a row stands on: its selection, its hover, or the
// surface itself.
func rowGround(th *ui.Theme, selected, hovered bool) color.NRGBA {
	switch {
	case selected:
		return th.Over(th.Accent)
	case hovered:
		return th.Over(ui.Alpha(th.Accent, hoverFill))
	}
	return th.Over(color.NRGBA{})
}

// gitScroll is a panel list with its bar over the rows.
func gitScroll(th *ui.Theme, state *widget.List) ui.ListStyle {
	list := th.ScrollArea(state)
	list.AnchorStrategy = material.Overlay
	return list
}

func gitRow(rows map[string]*gitRowState, key string) *gitRowState {
	r, ok := rows[key]
	if !ok {
		r = new(gitRowState)
		rows[key] = r
	}
	return r
}

// gitCleanLine is text from a commit made fit for one label: the fonts have no
// glyph for a tab, and a stray newline would grow the row.
func gitCleanLine(s string) string {
	return strings.NewReplacer("\t", "    ", "\n", " ", "\r", "").Replace(s)
}

// parseGitRem is a stored size within its bounds: garbage, negatives and an
// unset value fall back to the default.
func parseGitRem(raw string, fallback, lo, hi float64) float64 {
	rem, err := strconv.ParseFloat(strings.TrimSpace(raw), 64)
	if err != nil || math.IsInf(rem, 0) || math.IsNaN(rem) || rem <= 0 {
		return fallback
	}
	return min(hi, max(lo, rem))
}
