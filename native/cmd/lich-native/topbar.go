package main

import (
	"image"

	"gioui.org/io/system"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	driver "github.com/lichdotdev/gio-driver"

	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/ui"
	"github.com/lichdotdev/lich/native/ui/icons"
)

const brandName = "lich"

// The strip's geometry, from the approved topbar mockup (option E3).
var (
	topbarHeight = ui.Space(9)
	brandHeight  = ui.Space(8)
	brandIcon    = ui.Space(4)
	barGap       = ui.Space(1)
	// mainMenuMinWidth is the context menu's min-w-44: two short labels in
	// the dropdown's min-w-32 read cramped.
	mainMenuMinWidth = ui.Space(44)
)

var (
	icLichMark     = icons.LichMark()
	icBell         = icons.Lucide("bell")
	icInbox        = icons.Lucide("inbox")
	icPullRequests = icons.Lucide("git-pull-request-arrow")
	icSettings     = icons.Lucide("settings")
	icWelcome      = icons.Lucide("book-open")
)

// topbar is the native window's top strip, the brand over the app rail and the
// project tabs from the stage's edge, and the app rail itself (rail.go). The native window has no Home tab.
type topbar struct {
	root  *ui.Root
	brand ui.Clickable
	sort  ui.Sortable
	list  layout.List
	// laid is where each tab was drawn, in window pixels.
	laid []laidTab
	// hostless is the remote tabs drawn without their host this frame.
	hostless map[string]bool
	tabs     map[string]*tabState
	open     openMenu
	bell     bellMenu
	hints    map[string]*ui.Tooltip
	menu     ui.MenuState
	menuOpen ui.Clickable
	// tour is the window's guided tour, which points at the menu.
	tour     *driver.Tour
	confirm  closeConfirm
	controls captionControls

	// arrange is the app rail's order, its drag and its menus
	// (rail_arrange.go).
	arrange railArrange
}

func newTopbar(root *ui.Root) *topbar {
	return &topbar{root: root, list: layout.List{Axis: layout.Horizontal},
		tabs: map[string]*tabState{}, hints: map[string]*ui.Tooltip{}, tour: new(driver.Tour)}
}

// topbarAction is what a frame's clicks on the strip asked for.
type topbarAction struct {
	home       bool
	show       string // project id
	close      string // project id, past any confirmation
	ask        string // project id whose close needs confirming
	pinProject string
	pin        bool
	drop       ui.SortDrop
	notify     *notification
	dismiss    string // session id
	pick       bool   // the directory picker
	reopen     *backend.RecentProject
	server     string // a server's row: open a folder there
	addServer  bool
	agents     bool // back to the stage from whatever screen covers it
	sessions   bool // the rail's Sessions
	bots       bool // the rail's Bots
	extensions bool // the rail's Extensions
	// settings is the rail's Settings; projectSettings a tab's "Project
	// settings…", by project id. tour is the menu's Basics guide.
	settings        bool
	welcome         bool   // the menu's Welcome
	tour            string // a guide's id
	projectSettings string
	pulls           bool // the Pull requests button
	usage           bool // the Usage button
	services        bool // the Services button
	// extension is the extension surface button clicked, zero for none.
	extension extensionKey
	// renamed is a layout tab's new name, committed this frame.
	renamed layoutRename
	// caption is a window button clicked, when captionClicked.
	caption        captionButton
	captionClicked bool
}

// layoutRename is a layout's new name.
type layoutRename struct{ id, name string }

// topbarFrame is what the window measured for the strip this frame.
type topbarFrame struct {
	stripX   int // the stage's left edge
	tabs     []projectTab
	active   string
	pending  []notification
	settings bool // the Settings screen is open
	guides   []guideItem
	pulls    bool   // the Pulls screen is open
	usage    bool   // the Usage screen is open
	forge    string // the active project's forge, which names the Pulls button
	// agents is that no screen covers the sessions, and bots that the list up
	// is Bots; sessionsWait and botsWait that someone in each waits on the
	// person, and sessionsNews and botsNews that a list out of sight holds
	// something not seen.
	bots, sessionsWait, botsWait bool
	sessionsNews, botsNews       bool
	// peeks is the sidebar collapsed, where the pointer on Sessions or Bots
	// brings its list out in place of the button's hint.
	peeks bool
	// extensionsOpen and marketUpdates are the rail's Marketplace button and its dot.
	agents, extensionsOpen, marketUpdates bool
	// project is whether a project is on screen, whose services the Services
	// button tallies; servicesOpen is whether their screen is.
	project       bool
	services      servicesTally
	servicesOpen  bool
	caption       captionLayout
	chrome        windowChrome
	windowButtons string // the window buttons setting

	// extensions is every extension, whose surfaces get a button each, and
	// extension the surface on screen, zero for none.
	extensions []backend.Extension
	// surfaceImages is the surfaces' own icons, drawn in place of the names.
	surfaceImages map[extensionKey]*icons.Bitmap
	extension     extensionKey
}

// layout draws the strip in a topbarHeight band at the top of gtx; th is on
// the window's canvas.
func (t *topbar) layout(gtx C, th *ui.Theme, f topbarFrame) topbarAction {
	var act topbarAction
	gtx.Constraints = layout.Exact(image.Pt(gtx.Constraints.Max.X, gtx.Dp(topbarHeight)))
	if t.brand.Clicked(gtx) {
		act.home = true
	}
	if f.chrome.drawn() {
		// The band's bare background drags the window, and a double click on
		// it maximizes, as a title bar does; what is laid over it keeps its
		// own presses.
		area := clip.Rect{Max: gtx.Constraints.Max}.Push(gtx.Ops)
		system.ActionInputOp(system.ActionMove).Add(gtx.Ops)
		area.Pop()
	}
	g := gtx.Dp(gutter)
	right := t.rightSide(gtx, th, f, &act)
	left := t.leftSide(gtx, th, f, &act)
	f.stripX = max(f.stripX, left+gtx.Dp(appRailWidth+barGap))
	t.place(gtx, image.Pt(left+g, 0), func(gtx C) D { return t.brandButton(gtx, th) })
	stripW := gtx.Constraints.Max.X - right - g - gtx.Dp(barGap) - f.stripX
	t.place(gtx, image.Pt(f.stripX, 0), func(gtx C) D {
		gtx.Constraints = layout.Exact(image.Pt(max(stripW, 0), gtx.Constraints.Max.Y))
		return t.strip(gtx, th, f, &act)
	})
	return act
}

// place lays w out at p.
func (t *topbar) place(gtx C, p image.Point, w layout.Widget) {
	defer op.Offset(p).Push(gtx.Ops).Pop()
	w(gtx)
}

// rightSide lays the window's buttons out flush right, centered in the band,
// and answers how wide they are.
func (t *topbar) rightSide(gtx C, th *ui.Theme, f topbarFrame, act *topbarAction) int {
	if !f.chrome.buttonsShown(f.windowButtons) || len(f.caption.right) == 0 {
		return 0
	}
	macro := op.Record(gtx.Ops)
	row := gtx
	row.Constraints.Min = image.Point{}
	pad := gtx.Dp(gutter)
	// Windows' buttons sit in the window's corner, as its own do.
	if f.caption.style == captionStyleWindows {
		pad = 0
	}
	d := layout.Flex{Alignment: layout.Middle}.Layout(row,
		layout.Rigid(func(gtx C) D { return th.CaptionDivider(gtx, gutter, captionSeparator) }),
		layout.Rigid(func(gtx C) D { return t.captionButtons(gtx, th, f, f.caption.right, act) }),
	)
	call := macro.Stop()
	x := gtx.Constraints.Max.X - pad - d.Size.X
	defer op.Offset(image.Pt(x, (gtx.Constraints.Max.Y-d.Size.Y)/2)).Push(gtx.Ops).Pop()
	call.Add(gtx.Ops)
	return d.Size.X
}

// leftSide draws the window's buttons the desktop puts on the left, or
// leaves room for the system's own, and answers how wide that is.
func (t *topbar) leftSide(gtx C, th *ui.Theme, f topbarFrame, act *topbarAction) int {
	if !f.chrome.buttonsShown(f.windowButtons) {
		return 0
	}
	if len(f.caption.left) == 0 {
		return gtx.Dp(f.caption.leftReserve)
	}
	macro := op.Record(gtx.Ops)
	row := gtx
	row.Constraints.Min = image.Point{}
	d := layout.Flex{Alignment: layout.Middle}.Layout(row,
		layout.Rigid(func(gtx C) D { return t.captionButtons(gtx, th, f, f.caption.left, act) }),
		layout.Rigid(func(gtx C) D { return th.CaptionDivider(gtx, gutter, captionSeparator) }),
	)
	call := macro.Stop()
	defer op.Offset(image.Pt(gtx.Dp(gutter), (gtx.Constraints.Max.Y-d.Size.Y)/2)).Push(gtx.Ops).Pop()
	call.Add(gtx.Ops)
	return d.Size.X
}

func (t *topbar) captionButtons(gtx C, th *ui.Theme, f topbarFrame, buttons []captionButton, act *topbarAction) D {
	d, b, ok := t.controls.layout(gtx, th, t.root, f.caption.style, buttons, f.chrome)
	if ok {
		act.caption, act.captionClicked = b, true
	}
	return d
}

// brandButton is the mark over the app rail's buttons, a button to Home.
func (t *topbar) brandButton(gtx C, th *ui.Theme) D {
	size := image.Pt(gtx.Dp(appRailButtonW), gtx.Dp(brandHeight))
	defer op.Offset(image.Pt(0, (gtx.Constraints.Max.Y-size.Y)/2)).Push(gtx.Ops).Pop()
	gtx.Constraints = layout.Exact(size)
	return t.brand.Layout(gtx, func(gtx C) D {
		if t.brand.Hovered() {
			ui.Fill(gtx, th.Over(ui.Alpha(th.Accent, ghostHoverFill)), ui.RadiusLG)
		}
		layout.Center.Layout(gtx, func(gtx C) D { return icLichMark.Layout(gtx, brandIcon, th.Foreground) })
		return D{Size: size}
	})
}

// guideEntries is the Guides submenu: a guide that cannot run now is
// disabled, its reason where a shortcut would sit.
func guideEntries(guides []guideItem, act *topbarAction) []ui.MenuEntry {
	entries := make([]ui.MenuEntry, len(guides))
	for i, g := range guides {
		entries[i] = ui.MenuEntry{Label: g.label, Disabled: g.unavailable != "", Shortcut: g.unavailable, OnClick: func() { act.tour = g.id }}
	}
	return entries
}

func (t *topbar) hint(key string) *ui.Tooltip {
	h, ok := t.hints[key]
	if !ok {
		h = new(ui.Tooltip)
		t.hints[key] = h
	}
	return h
}
