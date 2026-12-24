package main

import (
	"image"
	"time"

	"gioui.org/gesture"
	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"
	driver "github.com/lichdotdev/gio-driver"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/ui"
	"github.com/lichdotdev/lich/native/ui/icons"
)

// remDp is one rem in dp.
const remDp = 16

type sidebar struct {
	root *ui.Root // where tooltips and menus float
	// tour is the window's guided tour, which points at New Session and the
	// active card.
	tour *driver.Tour
	// The session cards, keyed by session id.
	tips  map[string]*ui.Tooltip
	menus map[string]*ui.MenuState
	// splitShown is the layout whose own list was drawn last frame, "" for
	// none: a row new to that list came in now and moves in.
	splitShown string
	renames    map[string]*ui.InlineEdit
	// renamed is the label a rename committed during this frame's layout.
	renamed sessionRename
	cards   map[string]*ui.Clickable
	// selection is the cards picked with the shortcut modifier, which their
	// menu acts on together.
	selection cardSelection
	// moreClicks and moreMenus are the … of each card's corner and its menu.
	moreClicks map[string]*ui.Clickable
	moreMenus  map[string]*ui.MenuState
	// checkoutRows are the browser and editor rows under a session, lit under
	// the pointer.
	checkoutRows map[string]*ui.Clickable
	// mothers are the chevrons that fold a mother's children.
	mothers map[string]*ui.Clickable
	// lookHovers are the pointer over each bot's row, which its look follows.
	lookHovers map[string]*lookHover
	icPin      *icons.Icon
	icShield   *icons.Icon
	started    time.Time

	// The panel: its persisted layout and the resize strip on its edge.
	widthRem float64
	open     bool
	resize   ui.ResizeHandle
	list     widget.List
	hints    map[string]*ui.Tooltip
	header   sidebarHeader
	sort     ui.Sortable // the blocks, by their headers
	carry    ui.SortCarry
	blocks   map[string]*blockState
	corners  map[string]*corner
	motion   blockPresence
	naming   folderNaming
	schedule scheduleDialog
	linkPR   linkPRPanel
	rail     sidebarRail
	morph    sidebarMorph
	peek     sidebarPeek
	// away is how far a full screen has slid the sidebar out.
	away    dockSlide
	profile profileFooter
	// listHover is the pointer over the Bots list, held its order as last
	// drawn and holding that it may not move (botsList). botsSettled is the
	// project whose Bots list was drawn last frame.
	listHover   gesture.Hover
	held        []string
	holding     bool
	botsSettled string
	// launchProviders is this frame's m.launchProviders(), what every launch
	// menu lists.
	launchProviders []launchProvider
	// defaultKind is this frame's m.newSessionKind(), what a click on a
	// launch menu's session opens.
	defaultKind string
}

func newSidebar(root *ui.Root) *sidebar {
	s := &sidebar{
		root:         root,
		tour:         new(driver.Tour),
		cards:        map[string]*ui.Clickable{},
		moreClicks:   map[string]*ui.Clickable{},
		moreMenus:    map[string]*ui.MenuState{},
		checkoutRows: map[string]*ui.Clickable{},
		mothers:      map[string]*ui.Clickable{},
		lookHovers:   map[string]*lookHover{},
		tips:         map[string]*ui.Tooltip{},
		menus:        map[string]*ui.MenuState{},
		renames:      map[string]*ui.InlineEdit{},
		icPin:        icons.Lucide("pin"),
		icShield:     icons.Lucide("shield"),
		started:      time.Now(),
		widthRem:     sidebarDefaultRem,
		open:         true,
		hints:        map[string]*ui.Tooltip{},
		blocks:       map[string]*blockState{},
		corners:      map[string]*corner{},
	}
	s.header.phases = map[sessionPhase]bool{}
	s.list.Axis = layout.Vertical
	s.rail.list.Axis = layout.Vertical
	return s
}

// holdsKeys reports whether the sidebar wants the keyboard the terminal
// otherwise takes: the filter field holds focus, a card or a folder is being
// renamed, a menu is open, or the new folder dialog is up.
func (s *sidebar) holdsKeys() bool {
	if s.header.searchFocused || s.naming.open || s.schedule.open || s.linkPR.panel.Opened() {
		return true
	}
	for _, r := range s.renames {
		if r.Active() {
			return true
		}
	}
	for _, m := range s.menus {
		if m.Opened() {
			return true
		}
	}
	if s.header.newMenu.Opened() || s.profile.panel.Opened() || s.rail.holdsKeys() {
		return true
	}
	for _, b := range s.blocks {
		if b.rename.Active() || b.options.Opened() || b.context.Opened() {
			return true
		}
	}
	return false
}

// sidebarAction is what a frame's clicks asked for.
type sidebarAction struct {
	activate string   // session id
	close    string   // session id
	closeAll []string // every session of a block, or the cards selected
	pin      string   // session id
	pinTo    bool     // the pin the click asked for
	openPR   int      // a pull request to show on the Pulls screen
	// openPRURL is a pull request to open in the browser instead (prTarget).
	openPRURL string
	launch    launchRequest
	// Open in, from the card menu: a directory for a shell session, the
	// editor or the file manager. browser is the session whose Chromium to show.
	terminalAt, editorAt, folderAt, browser string
	// From a browser row's menu, each the session whose browser it is.
	browserMinimize, browserWindow, browserClose string
	// From an editor row, the file to show, to close, or to keep while the
	// checkout's other files close.
	editor, editorClose, editorCloseOthers editorRef
	unsplit                                string // the session to take out of its split
	rename                                 sessionRename
	color, colorTo                         string // session id, and its new tint ("" for the theme)
	continueIn                             continueRequest
	profilePick                            profilePick
	useReset                               resetRequest
	worktree                               bool // the + menu asked for a worktree session
	// The session to fork, in its own checkout or into a new worktree.
	forkHere, forkWorktree string
	resume                 string                 // the session whose Continue was picked
	schedule               string                 // the session whose Schedule prompt… was picked
	bot                    string                 // the session whose Bot tab was picked
	channel                string                 // the channel row picked
	channelDelete          string                 // the channel whose Delete was picked
	channelEdit            api.EditChannelOptions // a channel renamed in its row, ID "" for none
	newChannel             bool                   // New › Channel
	newBot                 bool                   // New › Bot
	linkPR                 string                 // the session whose Link pull request… was picked
	unlinkPR               prUnlink
	service                serviceRequest
	copyText               string // text the card menu asked to put on the clipboard
	sidebarWrites
}

// sidebarWrites are the block-level writes, carried out off the frame by
// writeSidebar.
type sidebarWrites struct {
	fold       string // block key to fold or unfold
	file       fileRequest
	paint      paintRequest
	folder     folderRename
	blockOrder []string // every movable block's key, in the dragged order
	cardOrder  blockReorder
	saveWidth  bool // the resize ended: store the panel's width
	saveOpen   bool // the panel opened or closed: store it
}

// launchRequest is a new session: kind "" for none, dir "" for the project's
// own checkout, folder the folder it is filed under.
type launchRequest struct{ kind, dir, folder, label string }

// fileRequest files ids under folder, "" to take them out; nil ids for none.
type fileRequest struct {
	ids    []string
	folder string
}

// paintRequest tints every card of a folder at once; nil ids for none.
type paintRequest struct {
	ids   []string
	color string
}

// folderRename renames a folder, or ungroups it for an empty to; from "" for
// none.
type folderRename struct{ from, to string }

// blockReorder is one block's cards in their dragged order; key "" for none.
type blockReorder struct {
	key string
	ids []string
}

// prUnlink hides the pull request at url from session id; id "" for none.
type prUnlink struct{ id, url string }

// sessionRename is a label typed into a card.
type sessionRename struct{ id, label string }

// takeCard keeps what one card's clicks asked for, leaving the block-level
// writes of the frame alone.
func (a *sidebarAction) takeCard(c sidebarAction) {
	pick := func(dst *string, src string) {
		if src != "" {
			*dst = src
		}
	}
	if c.launch.kind != "" {
		a.launch = c.launch
	}
	pick(&a.activate, c.activate)
	pick(&a.close, c.close)
	if c.openPR != 0 {
		a.openPR = c.openPR
	}
	pick(&a.openPRURL, c.openPRURL)
	pick(&a.terminalAt, c.terminalAt)
	pick(&a.editorAt, c.editorAt)
	pick(&a.folderAt, c.folderAt)
	pick(&a.browser, c.browser)
	pick(&a.unsplit, c.unsplit)
	pick(&a.forkHere, c.forkHere)
	pick(&a.forkWorktree, c.forkWorktree)
	pick(&a.schedule, c.schedule)
	pick(&a.bot, c.bot)
	pick(&a.linkPR, c.linkPR)
	if c.unlinkPR.id != "" {
		a.unlinkPR = c.unlinkPR
	}
	pick(&a.fold, c.fold)
	pick(&a.copyText, c.copyText)
	if c.pin != "" {
		a.pin, a.pinTo = c.pin, c.pinTo
	}
	if c.color != "" {
		a.color, a.colorTo = c.color, c.colorTo
	}
	if c.rename.id != "" {
		a.rename = c.rename
	}
	if c.file.ids != nil {
		a.file = c.file
	}
	if c.closeAll != nil {
		a.closeAll = c.closeAll
	}
	if c.continueIn.id != "" {
		a.continueIn = c.continueIn
	}
}

// layout draws the open sidebar, or its rail, or the morph between them, in
// the sidebar's column. Floating over the stage, it is drawn later
// (peekLayout), and the column keeps the rail's room and its hover area.
func (s *sidebar) layout(gtx C, th *ui.Theme, m *model, active string) (D, sidebarAction) {
	s.peekDecide(gtx)
	if s.floats() {
		size := image.Pt(s.boxWidth(gtx, false), gtx.Constraints.Max.Y)
		s.watchRail(gtx, size)
		return D{Size: size}, sidebarAction{}
	}
	return s.draw(gtx, th, m, active)
}

func (s *sidebar) draw(gtx C, th *ui.Theme, m *model, active string) (D, sidebarAction) {
	if s.morph.active() {
		return s.morphing(gtx, th, m, active)
	}
	return s.shape(gtx, th, m, active, s.wide())
}

func (s *sidebar) shape(gtx C, th *ui.Theme, m *model, active string, open bool) (D, sidebarAction) {
	if !open {
		// The rail holds nothing still: its order is the one the list has now.
		s.holding, s.held = false, nil
		return s.rail.layout(gtx, th, s, m, active)
	}
	s.rail.forget()
	return s.panel(gtx, th, m, active)
}

// setOpen switches the sidebar, stores the choice and morphs to it. Out
// from the rail, it is already where it opens, and stays there.
func (s *sidebar) setOpen(gtx C, open bool, act *sidebarAction) {
	if open && s.peek.out {
		s.pinPeek(gtx, act)
		return
	}
	s.open, act.saveOpen, s.peek.morph = open, true, false
	s.morph.begin(gtx)
}

// panel is the open sidebar: the header row, the filter when open, the blocks,
// and the resize strip (resizeHandle).
func (s *sidebar) panel(gtx C, th *ui.Theme, m *model, active string) (D, sidebarAction) {
	var act sidebarAction
	width, released := s.resize.Update(gtx, unit.Dp(s.widthRem*remDp), sidebarMinRem*remDp, sidebarMaxRem*remDp)
	s.widthRem, act.saveWidth = float64(width)/remDp, released
	size := image.Pt(gtx.Dp(width), gtx.Constraints.Max.Y)
	gtx.Constraints = layout.Exact(size)
	ui.Fill(gtx, th.Sidebar, ui.RadiusIsland)
	on := th.On(th.Sidebar)
	defer on.IslandEdge(gtx, size, th.Sidebar)
	s.header.leaveField(gtx)
	s.header.clicks(gtx)
	view := m.sidebarBlocks(s.header.filter())
	live, _ := m.storedSessions()
	s.selection.keep(live)
	s.launchProviders, s.defaultKind = m.launchProviders(), m.newSessionKind()
	splitID, splitName, groups, split := m.splitSidebar(gtx.Now)
	if !split {
		s.splitShown = ""
	}
	layout.UniformInset(ui.Space(2)).Layout(gtx, func(gtx C) D {
		children := []layout.FlexChild{
			layout.Rigid(func(gtx C) D {
				if split {
					return s.splitHeader(gtx, on, splitName, &act)
				}
				return s.headerRow(gtx, on, m, &act)
			}),
		}
		children = append(children, ui.VGap(1))
		if s.header.open && !split {
			children = append(children, layout.Rigid(func(gtx C) D { return s.filterRow(gtx, on, view) }), ui.VGap(2))
		}
		children = append(children, layout.Flexed(1, func(gtx C) D {
			// The scroll column reaches into the padding up to the resize
			// strip, so its scrollbar sits clear of the strip, and the rows
			// inside it end on the island's edge (blockList).
			gtx.Constraints.Max.X += gtx.Dp(ui.Space(2)) - gtx.Dp(ui.ResizeWidth)
			if split {
				return s.splitList(gtx, on, splitID, groups, active, &act)
			}
			return s.blockList(gtx, on, view, active, &act)
		}))
		if _, ok := m.project(); ok {
			children = append(children, ui.VGap(2), layout.Rigid(func(gtx C) D { return s.foot(gtx, on, m, &act) }))
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	})
	s.resizeHandle(gtx, size)
	watchPresses(gtx, &s.header.panelPress, size)
	return D{Size: size}, act
}

// foot is the panel's last line, the account's row, with its panel as wide
// as the line; nothing while there is no account to show.
func (s *sidebar) foot(gtx C, th *ui.Theme, m *model, act *sidebarAction) D {
	a, ok := s.profile.account(m)
	if !ok {
		return D{}
	}
	return s.profile.layout(gtx, th, s.root, m, a, act, gtx.Metric.PxToDp(gtx.Constraints.Max.X))
}

// resizeHandle lays the resize strip out in the gap between the panel and
// the stage.
func (s *sidebar) resizeHandle(gtx C, panel image.Point) {
	gtx.Constraints = layout.Exact(panel)
	s.resize.LayoutGap(gtx, gtx.Dp(gutter))
}

// hint is the Tooltip state of one Hint, keyed by what it labels.
func (s *sidebar) hint(key string) *ui.Tooltip {
	t, ok := s.hints[key]
	if !ok {
		t = new(ui.Tooltip)
		s.hints[key] = t
	}
	return t
}
