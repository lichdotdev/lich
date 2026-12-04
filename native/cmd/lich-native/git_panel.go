package main

// The Git panel: the region at the stage's foot, opened from the branch's
// balloon, on the repository of the active session. It shows one job at a
// time: Changes, what to commit, or History, what was. The branch in its
// header opens the branches.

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

	"github.com/lichdotdev/godemirror"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

// The panel's height key, a backend setting, and its bounds in rem. The floor
// keeps a few rows of the log; gitStageFloorRem is what it leaves the stage.
const (
	gitHeightKey     = "lich.git.height"
	gitMinRem        = 12
	gitMaxRem        = 60
	gitDefaultRem    = 20.5
	gitStageFloorRem = 10

	gitChangesWidthKey = "lich.git.changes.width"
	gitLogWidthKey     = "lich.git.log.width"
	// gitFilesFloorRem is what a message growing leaves the files over it.
	gitFilesFloorRem = 5
	// gitDiffFloorRem is what dragging the left column leaves the diff.
	gitDiffFloorRem = 18
)

// gitColumnGap is the space between the panel's two columns, the window's
// gutter between islands.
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
	resize              ui.ResizeHandle
}

// width is the column's width in a body with room to spare for it, reading the
// frame's drag; released says the drag ended.
func (c *gitColumn) width(gtx C, room unit.Dp) (px int, released bool) {
	ceiling := max(min(float64(room), c.maxRem*remDp), c.minRem*remDp)
	got, released := c.resize.Update(gtx, unit.Dp(c.rem*remDp), unit.Dp(c.minRem*remDp), unit.Dp(ceiling))
	c.rem = min(float64(got), ceiling) / remDp
	return gtx.Dp(unit.Dp(c.rem * remDp)), released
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

	open      bool
	heightRem float64
	resize    ui.ResizeHandle
	close     ui.IconActionState
	full      ui.IconActionState
	expanded  bool
	// slide opens the panel and grow expands it, each on the dock's curve.
	slide, grow dockSlide
	// covers is a frame where the panel has finished expanding and takes the
	// stage's place; pendingPx is the height the stage has yet to give it.
	covers    bool
	pendingPx int
	path      string
	// changesCol is the files of Changes; logCol the log once a commit is open
	// beside it.
	changesCol, logCol gitColumn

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
	picker gitPicker
	// shown is whether the panel was on screen last frame: opening it picks
	// the tab.
	shown bool
	branchOps
}

func newGitPanel(ctx context.Context, client *backend.Client, root *ui.Root, invalidate func(), notify func(ui.Toast), family string, size unit.Sp) *gitPanel {
	g := &gitPanel{root: root, family: family, size: size, heightRem: gitDefaultRem,
		notify: notify, invalidate: invalidate,
		resize:     ui.ResizeHandle{Edge: ui.PanelEdgeTop},
		changesCol: gitColumn{key: gitChangesWidthKey, rem: 21.25, minRem: 14, maxRem: 40, resize: ui.ResizeHandle{Edge: ui.PanelEdgeRight}},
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

// moved is whether this frame began or ended a slide, when the terminal takes
// its new size at once. A window built without the panel has none.
func (g *gitPanel) moved() bool {
	return g != nil && (g.slide.began || g.slide.landed || g.grow.began || g.grow.landed)
}

// pending is the height the stage has yet to give the panel, 0 without one.
func (g *gitPanel) pending() int {
	if g == nil {
		return 0
	}
	return g.pendingPx
}

// hidden stops the reads of a panel off the screen.
func (g *gitPanel) hidden() {
	g.store.close()
	g.shown = false
}

func (g *gitPanel) holdsKeys(gtx C) bool {
	if !g.open {
		return false
	}
	return gtx.Focused(&g.query) || gtx.Focused(&g.file) || gtx.Focused(&g.form.message) ||
		g.picker.panel.Opened() || g.authorMenu.Opened() || g.dateMenu.Opened() ||
		g.editing != nil || g.menuOpen
}

// height is what the panel takes of a column maxY tall, reading the frame's
// drag; released says the drag ended, the moment to store it.
func (g *gitPanel) height(gtx C, maxY int) (h int, released bool) {
	ceiling := min(float32(gitMaxRem*remDp), float32(gtx.Metric.PxToDp(maxY))-gitStageFloorRem*remDp)
	floor := float32(gitMinRem * remDp)
	ceiling = max(ceiling, floor)
	got, released := g.resize.Update(gtx, unit.Dp(g.heightRem*remDp), unit.Dp(floor), unit.Dp(ceiling))
	g.heightRem = min(float64(got)/remDp, float64(ceiling)/remDp)
	return gtx.Dp(unit.Dp(g.heightRem * remDp)), released
}

// act runs the header's clicks before the window reads whether the panel is
// open and how much it covers, so the frame shows their outcome.
func (g *gitPanel) act(gtx C) {
	for g.close.Click.Clicked(gtx) {
		g.open = false
	}
	for g.full.Click.Clicked(gtx) {
		g.expanded = !g.expanded
	}
}

// layout draws the panel in gtx.Constraints.Max.
func (g *gitPanel) layout(gtx C, th *ui.Theme, in gitPanelInput) {
	if in.path != g.path {
		g.path, g.selected = in.path, ""
		g.filter.ref, g.filterRef = "", ""
		g.detail.closeFile()
	}
	g.applyTyped(gtx)
	g.store.follow(in.path, g.filter)
	view := g.store.snapshot()
	g.openOnWork(in)

	size := gtx.Constraints.Max
	gtx.Constraints = layout.Exact(size)
	defer clip.UniformRRect(image.Rectangle{Max: size}, gtx.Dp(ui.RadiusLG)).Push(gtx.Ops).Pop()
	ui.Fill(gtx, th.Sidebar, 0)
	on := th.On(th.Sidebar)
	defer ui.InsetBorder(gtx, size, gtx.Dp(ui.RadiusLG), on.Over(on.Border))
	layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx C) D { return g.header(gtx, on, view, in) }),
		layout.Flexed(1, func(gtx C) D { return g.body(gtx, on, view, in) }),
	)
	if !g.expanded {
		g.resize.Layout(gtx, on)
	}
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

// header is the panel's one line: its tabs, then the branch, the push or pull
// it calls for and the panel's own actions at the right.
func (g *gitPanel) header(gtx C, th *ui.Theme, view gitLogView, in gitPanelInput) D {
	gtx.Constraints = layout.Exact(image.Pt(gtx.Constraints.Max.X, gtx.Dp(dockHeaderHeight)))
	return layout.Inset{Left: ui.Space(2), Right: ui.Space(2)}.Layout(gtx, func(gtx C) D {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx C) D { return g.tabStrip(gtx, th, in) }),
			layout.Flexed(1, func(gtx C) D {
				return layout.E.Layout(gtx, func(gtx C) D { return g.branchButton(gtx, th, view, in) })
			}),
			layout.Rigid(func(gtx C) D { return g.syncActions(gtx, th, in) }),
			ui.Gap(2),
			layout.Rigid(func(gtx C) D {
				ic, label := icDockMaximize, i18n.T("dock.rightDock.fullScreen")
				if g.expanded {
					ic, label = icDockMinimize, i18n.T("dock.rightDock.exitFullScreen")
				}
				return th.IconAction(g.root, &g.full, ic, label, false).Layout(gtx)
			}),
			ui.Gap(1),
			layout.Rigid(func(gtx C) D {
				return th.IconAction(g.root, &g.close, icDockClose, i18n.T("git.panel.close"), false).Layout(gtx)
			}),
		)
	})
}

func (g *gitPanel) tabStrip(gtx C, th *ui.Theme, in gitPanelInput) D {
	gtx.Constraints.Min = image.Point{}
	changes := ui.TabsTrigger{Text: i18n.T("git.commit.changes")}
	if n := in.cur.Files; n > 0 {
		changes.Trailing = th.Text(ui.TextXS, strconv.Itoa(n)).Muted().Layout
	}
	tabs := th.Tabs(&g.tabs, changes, ui.TabsTrigger{Text: i18n.T("git.panel.history")})
	tabs.Variant = ui.TabsVariantGhost
	return tabs.Layout(gtx)
}

func (g *gitPanel) body(gtx C, th *ui.Theme, view gitLogView, in gitPanelInput) D {
	gtx.Constraints.Min = gtx.Constraints.Max
	switch {
	case g.tab() == gitTabChanges:
		return g.changesTab(gtx, th, in)
	case g.selected == "":
		return g.history(gtx, th, view, true)
	}
	return g.columns(gtx, &g.logCol,
		func(gtx C) D { return g.history(gtx, th, view, false) },
		func(gtx C) D { return g.commitPane(gtx, th, in) })
}

// columns lays left, as wide as it was dragged, and right, a gap apart with
// no rule; the handle takes the gap.
func (g *gitPanel) columns(gtx C, c *gitColumn, left, right layout.Widget) D {
	size := gtx.Constraints.Max
	width, released := c.width(gtx, gtx.Metric.PxToDp(size.X)-unit.Dp(gitDiffFloorRem*remDp))
	if released {
		g.saveColumn(*c)
	}
	gap := gtx.Dp(gitColumnGap)
	pane := gtx
	pane.Constraints = layout.Exact(image.Pt(width, size.Y))
	left(pane)
	c.resize.LayoutGap(pane, gap)
	defer op.Offset(image.Pt(width+gap, 0)).Push(gtx.Ops).Pop()
	pane.Constraints = layout.Exact(image.Pt(max(size.X-width-gap, 0), size.Y))
	defer clip.Rect{Max: pane.Constraints.Max}.Push(gtx.Ops).Pop()
	right(pane)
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
	return th.PanelNotice(text, ui.Space(3.5)).Layout(gtx)
}

// rowFill paints a row's selection or hover, the window's lists' language.
func rowFill(gtx C, th *ui.Theme, selected, hovered bool) {
	if selected || hovered {
		ui.Fill(gtx, rowGround(th, selected, hovered), ui.RadiusMD)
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
func gitScroll(th *ui.Theme, state *widget.List) material.ListStyle {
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

func parseGitHeight(raw string) float64 {
	return parseGitRem(raw, gitDefaultRem, gitMinRem, gitMaxRem)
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

func loadGitHeight(ctx context.Context, c *backend.Client) (float64, error) {
	raw, err := c.GetSetting(ctx, gitHeightKey, "")
	return parseGitHeight(raw), err
}

func saveGitHeight(ctx context.Context, c *backend.Client, rem float64) error {
	return c.SetSetting(ctx, gitHeightKey, "", strconv.FormatFloat(rem, 'f', -1, 64))
}
