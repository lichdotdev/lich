package main

// The right dock: the panel at the terminal's right, on its Code, its
// Artifacts or its Bot tab, and the tab it was last on when the window opens.
// It never closes: it stands beside the terminal or, collapsed or with no room
// there, comes out over it. It owns the chrome around the bodies: the drag-resizable
// width (one, persisted, for every tab) and the header: the tabs at its left,
// collapse and full screen at its right. iconAction is what both halves draw
// them with, and notice is the panels' quiet line.

import (
	"context"
	"github.com/lichdotdev/lich/api"
	"image"
	"math"
	"strconv"
	"strings"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"

	"github.com/lichdotdev/godemirror"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
	"github.com/lichdotdev/lich/native/ui/icons"
)

var (
	icDockCode     = icons.Lucide("folder-tree")
	icDockMaximize = icons.Lucide("maximize-2")
	icDockMinimize = icons.Lucide("minimize-2")
	icDockClose    = icons.Lucide("x")
	icDockCollapse = icons.Lucide("panel-right-close")
	icDockExpand   = icons.Lucide("panel-right")
	icDockOver     = icons.Lucide("panel-right-open")
)

// The dock's width key, a backend setting, and its bounds in rem: wide enough for a line of code at
// 12px, short of eating the terminal whole.
const (
	dockWidthKey = "lich.dock.width"
	// dockCollapsedKey stores whether the dock comes out from the window's
	// edge rather than standing beside the terminal.
	dockCollapsedKey = "lich.dock.collapsed"
	// dockTabKey stores the tab the dock opens on.
	dockTabKey     = "lich.dock.tab"
	dockMinRem     = 20
	dockMaxRem     = 60
	dockDefaultRem = 28
	// dockHeaderHeight is the strip the tabs and the actions sit in, 8dp from the top and
	// from the Separator under it, the inset the sidebar's header keeps.
	dockHeaderHeight = unit.Dp(44)
)

type dockTab uint8

// dockClosed is no tab, before the stored one is read. The dock itself never
// closes.
const (
	dockClosed dockTab = iota
	dockCode
	dockArtifacts
	// dockBot is the active session's role and routines.
	dockBot
	// dockExtension is an extension's dock surface, the one dock.ext names.
	dockExtension
)

// dockBuiltinTabs is how many tabs lich's own are, before the extensions'.
const dockBuiltinTabs = int(dockBot)

// dockHeaderSpare is what the header needs past its tabs and actions: its two
// insets and gaps, and a gap's room between the two.
var dockHeaderSpare = ui.Space(8)

// dockInput is what the dock reads of the active session each frame. checkout
// is where the session works now (useActiveSession's path), which is what the
// Code tab browses and the Review reads; git is its status, isGit false outside
// a repository.
type dockInput struct {
	sessionID string
	inject    func(string) bool
	submit    func(api.RequestOptions, func(error)) bool
	checkout  string
	git       backend.DiffStats
	isGit     bool
	// fileOpen is a file on the stage, whose editor has the comments' bar.
	fileOpen bool
	code     godemirror.Theme
	// placed is the extensions' dock surfaces, a tab each after lich's.
	placed []placedSurface
}

type dock struct {
	tab dockTab
	// shown is the tab the dock last opened on, which it keeps drawing while
	// it slides out.
	shown      dockTab
	slide      dockSlide
	widthRem   float64
	fullscreen bool
	resize     ui.ResizeHandle
	full       ui.IconActionState
	collapse   ui.IconActionState
	search     ui.IconActionState
	// collapsed is the dock off the stage, out over it from the window's
	// right edge (peek); saveCollapsed is a click on collapse to store.
	collapsed     bool
	saveCollapsed bool
	// saved is the tab last stored, which a change of tab is told from.
	saved dockTab
	peek  dockPeek
	// narrow is a window with no room for the dock beside a conversation kept
	// paneMinWidth wide: the dock is off the stage as a collapsed one is, the
	// person's choice untouched. limit is the most it takes beside the stage,
	// in px. floating is the dock being drawn out over the stage.
	narrow   bool
	limit    int
	floating bool
	// offer is whether the stage's header draws over, the button that brings
	// the dock off the stage out over it.
	offer     bool
	over      ui.IconActionState
	code      *codeTab
	artifacts *artifactsTab
	// bot is the Bot tab, set by the window after newDock.
	bot *botTab
	// ext is the extension surface of the dockExtension tab, drawn by
	// extensions; extAct is what its failed state asked for this frame.
	ext        extensionKey
	extensions *extensionScreen
	extAct     extensionAction
	// tabButtons are the tabs' buttons, one per tab; placed the extension
	// tabs they were drawn for, which actTabs picks from.
	tabButtons []*dockTabButton
	placed     []placedSurface
	// minRem is the width the header's tabs and actions need, as of the last
	// frame: the dock is never narrower, so every tab stays in reach.
	minRem float64
}

func newDock(code *codeTab, artifacts *artifactsTab, extensions *extensionScreen) *dock {
	return &dock{widthRem: dockDefaultRem, minRem: dockMinRem, resize: ui.ResizeHandle{Edge: ui.PanelEdgeLeft}, code: code, artifacts: artifacts, extensions: extensions}
}

// showsExtension is whether the dock is open on surface k.
func (d *dock) showsExtension(k extensionKey) bool { return d.tab == dockExtension && d.ext == k }

// showExtension opens the dock on surface k. A collapsed dock comes out.
func (d *dock) showExtension(k extensionKey) {
	d.tab, d.ext = dockExtension, k
	d.bringOut()
}

// showing is whether the dock is on screen on t.
func (d *dock) showing(t dockTab) bool { return d.tab == t && d.visible() }

// takeExtensionAction is what the extension tab's failed state asked for,
// once.
func (d *dock) takeExtensionAction() extensionAction {
	act := d.extAct
	d.extAct = extensionAction{}
	return act
}

// holdsKeys reports whether a field of the dock has focus. The terminal asks
// before the dock is laid out, so the Code tab answers from the focus as it
// stands rather than a flag its last layout left.
func (d *dock) holdsKeys(gtx C) bool {
	switch d.tab {
	case dockCode:
		return d.code.focused(gtx)
	case dockArtifacts:
		return d.artifacts.holdsKeys(gtx)
	case dockBot:
		return d.bot.holdsKeys(gtx)
	case dockExtension:
		return d.extensions.holdsKeys(gtx, d.ext)
	}
	return false
}

// width is the dock's width beside the terminal, open or not.
func (d *dock) width(gtx C) int {
	return gtx.Dp(unit.Dp(max(d.widthRem, d.minRem) * remDp))
}

// layout draws the dock in gtx.Constraints.Max: its column beside the
// terminal, or the whole row in full screen. It reports
// whether a drag of its width ended, the moment to persist it.
func (d *dock) layout(gtx C, th *ui.Theme, root *ui.Root, in dockInput) (saveWidth bool, err error) {
	if d.tab != dockCode {
		d.code.hidden()
	}
	if d.tab == dockExtension {
		if _, ok := findPlaced(in.placed, d.ext); !ok {
			d.tab = dockCode
		}
	}
	size := gtx.Constraints.Max
	resizes := d.resizes(gtx)
	if resizes {
		saveWidth = d.drag(gtx)
	}
	gtx.Constraints = layout.Exact(size)
	if resizes {
		// In the gap between the stage and the dock, outside the dock's own
		// clip.
		d.resize.LayoutGap(gtx, gtx.Dp(gutter))
	}
	defer clip.UniformRRect(image.Rectangle{Max: size}, gtx.Dp(ui.RadiusIsland)).Push(gtx.Ops).Pop()
	fill := th.Sidebar
	if d.floating {
		fill = th.Popover
	}
	ui.Fill(gtx, fill, 0)
	on := th.On(fill)
	defer on.IslandEdge(gtx, size, fill)
	layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx C) D { return d.header(gtx, on, root, in) }),
		layout.Flexed(1, func(gtx C) D {
			gtx.Constraints.Min = gtx.Constraints.Max
			err = d.body(gtx, on, root, in)
			return D{Size: gtx.Constraints.Max}
		}),
	)
	if d.openArtifact(in.sessionID) == nil {
		d.fitTabs(gtx, tabsNeed(gtx, len(d.tabButtons)))
	}
	return saveWidth, err
}

// resizes is whether the box the dock is laid in has an edge to drag: its own
// width, or what the conversation leaves beside the stage. A peek cut by a
// narrow stage has none: a drag would start from a width not on screen.
func (d *dock) resizes(gtx C) bool {
	w := gtx.Constraints.Max.X
	return !d.fullscreen && (w == d.width(gtx) || !d.off() && w == d.column(gtx))
}

// drag reads the edge's drag from the width on screen, and reports whether it
// ended. Only a drag that moves changes the person's width, so one on a dock
// shrunk for the conversation does not store the shrunk width by itself.
func (d *dock) drag(gtx C) (released bool) {
	shown := gtx.Metric.PxToDp(gtx.Constraints.Max.X)
	most := unit.Dp(dockMaxRem * remDp)
	if !d.off() && d.limit > 0 {
		most = min(most, gtx.Metric.PxToDp(d.limit))
	}
	if !d.resize.Dragging() {
		shown = unit.Dp(max(d.widthRem, d.minRem) * remDp)
	}
	w, released := d.resize.Update(gtx, shown, unit.Dp(d.minRem*remDp), most)
	if w != shown {
		d.widthRem = float64(w) / remDp
	}
	return released
}

func (d *dock) body(gtx C, th *ui.Theme, root *ui.Root, in dockInput) error {
	switch d.tab {
	case dockArtifacts:
		d.artifacts.layout(gtx, th, root, in.sessionID)
		return nil
	case dockBot:
		if d.bot != nil {
			d.bot.layout(gtx, th, root, in.sessionID)
		}
		return nil
	case dockExtension:
		d.extAct = d.extensions.placed(gtx, th, placeDock, d.ext)
		return nil
	}
	d.code.layout(gtx, th, in)
	return nil
}

// dockEmpty is a tab with nothing to show: why, in one line where its first
// row would start.
func dockEmpty(gtx C, th *ui.Theme, why string) D {
	gtx.Constraints.Min = image.Point{X: gtx.Constraints.Max.X}
	return th.PanelNotice(why, ui.Space(4)).Layout(gtx)
}

// header is the strip over the body: the tabs at its left, and at its right
// the Code tab's search, collapse and full screen.
func (d *dock) header(gtx C, th *ui.Theme, root *ui.Root, in dockInput) D {
	fullIcon, fullLabel := icDockMaximize, i18n.T("dock.rightDock.fullScreen")
	if d.fullscreen {
		fullIcon, fullLabel = icDockMinimize, i18n.T("dock.rightDock.exitFullScreen")
	}
	gtx.Constraints = layout.Exact(image.Pt(gtx.Constraints.Max.X, gtx.Dp(dockHeaderHeight)))
	return layout.Inset{Left: ui.Space(2), Right: ui.Space(2)}.Layout(gtx, func(gtx C) D {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Flexed(1, func(gtx C) D {
				width := gtx.Constraints.Max.X
				if v := d.openArtifact(in.sessionID); v != nil {
					return d.artifactHeader(gtx, th, root, v)
				}
				return D{Size: image.Pt(width, d.tabs(gtx, th, root, in).Size.Y)}
			}),
			layout.Rigid(func(gtx C) D {
				if d.tab != dockCode {
					return D{}
				}
				return th.IconAction(root, &d.search, icSearch, i18n.T("dock.filesPanel.search"), d.code.searching).Layout(gtx)
			}),
			ui.Gap(1),
			layout.Rigid(func(gtx C) D {
				if d.fullscreen {
					return D{}
				}
				icon, label := icDockCollapse, i18n.T("dock.rightDock.collapsePanel")
				if d.collapsed && !d.narrow {
					icon, label = icDockExpand, i18n.T("dock.rightDock.expandPanel")
				}
				return th.IconAction(root, &d.collapse, icon, label, false).Layout(gtx)
			}),
			ui.Gap(1),
			layout.Rigid(func(gtx C) D {
				return th.IconAction(root, &d.full, fullIcon, fullLabel, false).Layout(gtx)
			}),
		)
	})
}

// openArtifact is the artifact the Artifacts tab shows over its list, nil for
// none or for another tab.
func (d *dock) openArtifact(session string) *artifactView {
	if d.tab != dockArtifacts {
		return nil
	}
	return d.artifacts.viewing(session)
}

// showsPage is whether session's artifact page is what the dock draws. Unlike
// openArtifact it leaves the tab as it was.
func (d *dock) showsPage(session string) bool {
	if d.tab != dockArtifacts {
		return false
	}
	t := d.artifacts
	v := t.view
	return v != nil && v.editor == nil && v.active == session && t.indexOf(v) >= 0
}

// artifactHeader is the tabs' place with an artifact open: the file tree,
// which leaves it, and the artifact's own half.
func (d *dock) artifactHeader(gtx C, th *ui.Theme, root *ui.Root, v *artifactView) D {
	// The first tab's button, so a click on it is the one actTabs reads.
	d.tabButtons = d.tabButtons[:min(len(d.tabButtons), 1)]
	if len(d.tabButtons) == 0 {
		d.tabButtons = append(d.tabButtons, new(dockTabButton))
	}
	return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(func(gtx C) D {
			return dockTabButtonLayout(gtx, th, root, d.tabButtons[0], dockTabSpec{glyph: icDockCode, label: i18n.T("dock.rightDock.tabCode")})
		}),
		ui.Gap(1),
		layout.Flexed(1, func(gtx C) D { return d.artifacts.viewHeader(gtx, th, root, v) }),
	)
}

// fitTabs keeps the dock at least as wide as its header needs, px, and redraws
// when that changes.
func (d *dock) fitTabs(gtx C, px int) {
	need := max(dockMinRem, float64(gtx.Metric.PxToDp(px))/remDp)
	if need != d.minRem {
		d.minRem = need
		gtx.Execute(op.InvalidateCmd{})
	}
}

// selectedTab is the index of the tab on screen among lich's and then the
// extensions'.
func (d *dock) selectedTab(placed []placedSurface) int {
	if d.tab != dockExtension {
		return int(d.tab) - 1
	}
	for i, p := range placed {
		if p.key == d.ext {
			return dockBuiltinTabs + i
		}
	}
	return -1
}

// pickTab opens the tab at index, as selectedTab counts them.
func (d *dock) pickTab(index int, placed []placedSurface) {
	if index < dockBuiltinTabs {
		d.tab = dockTab(index + 1)
		return
	}
	if i := index - dockBuiltinTabs; i < len(placed) {
		d.tab, d.ext = dockExtension, placed[i].key
	}
}

// act runs the header's clicks before the stage row reads whether the dock is
// open and how wide, so the frame shows their outcome.
func (d *dock) act(gtx C) {
	d.actTabs(gtx)
	for d.search.Click.Clicked(gtx) {
		d.code.toggleSearch(gtx)
	}
	for d.full.Click.Clicked(gtx) {
		d.fullscreen = !d.fullscreen
	}
	for d.collapse.Click.Clicked(gtx) {
		d.toggle()
	}
	for d.over.Click.Clicked(gtx) {
		d.pin()
	}
}

// parseDockWidth parses a stored width within the dock's bounds: garbage,
// negatives and an unset value fall back to the default.
func parseDockWidth(raw string) float64 {
	rem, err := strconv.ParseFloat(strings.TrimSpace(raw), 64)
	if err != nil || math.IsInf(rem, 0) || math.IsNaN(rem) || rem <= 0 {
		return dockDefaultRem
	}
	return min(dockMaxRem, max(dockMinRem, rem))
}

func loadDockWidth(ctx context.Context, c *backend.Client) (float64, error) {
	raw, err := c.GetSetting(ctx, dockWidthKey, "")
	return parseDockWidth(raw), err
}

func saveDockWidth(ctx context.Context, c *backend.Client, rem float64) error {
	return c.SetSetting(ctx, dockWidthKey, "", strconv.FormatFloat(rem, 'f', -1, 64))
}

func loadDockCollapsed(ctx context.Context, c *backend.Client) (bool, error) {
	raw, err := c.GetSetting(ctx, dockCollapsedKey, "")
	return parseBoolSetting(raw, false), err
}

func saveDockCollapsed(ctx context.Context, c *backend.Client, collapsed bool) error {
	return c.SetSetting(ctx, dockCollapsedKey, "", strconv.FormatBool(collapsed))
}

// dockTabNames are the tabs stored by name. An extension's tab is not stored:
// its surface is placed only once the extensions report in, after the first
// frames, and a dock that fell back to Code meanwhile would store that.
var dockTabNames = map[dockTab]string{dockCode: "code", dockArtifacts: "artifacts", dockBot: "bot"}

// parseDockTab reads a stored tab; anything else, unset included, is Code. A
// stored "review" is such: the Review is on the stage now.
func parseDockTab(raw string) dockTab {
	for t, name := range dockTabNames {
		if name == raw {
			return t
		}
	}
	return dockCode
}

func loadDockTab(ctx context.Context, c *backend.Client) (dockTab, error) {
	raw, err := c.GetSetting(ctx, dockTabKey, "")
	return parseDockTab(raw), err
}

func saveDockTab(ctx context.Context, c *backend.Client, t dockTab) error {
	return c.SetSetting(ctx, dockTabKey, "", dockTabNames[t])
}

// restore opens the dock on t as the window starts, stored and seen by the
// peek already, so a collapsed dock stays at the edge.
func (d *dock) restore(t dockTab) {
	d.tab, d.saved, d.peek.tab = t, t, t
}

// tabToSave reports lich's tab on screen once it differs from the one stored,
// and takes it as stored.
func (d *dock) tabToSave() (dockTab, bool) {
	if dockTabNames[d.tab] == "" || d.tab == d.saved {
		return 0, false
	}
	d.saved = d.tab
	return d.tab, true
}
