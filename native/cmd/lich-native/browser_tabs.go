package main

import (
	"context"
	"image"
	"image/color"
	"slices"
	"strconv"
	"time"

	"gioui.org/f32"
	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
	"github.com/lichdotdev/lich/native/ui/icons"
)

var (
	icTabNew    = icons.Lucide("plus")
	icTabNoIcon = icons.Lucide("globe")
	icTabsMore  = icons.Lucide("chevron-down")
)

// A browser's tabs in the bar's middle island: the front page a capsule with
// its title and address, every other its icon, then a new-tab button. Each
// keeps its place as pages come and go.

var (
	browserTabGap = ui.Space(1)
	// capsuleMin keeps the front page's title on screen: past it the other
	// pages go behind the counter. Under capsuleFull the capsule says its title
	// alone. Both from the design, "Browser · 5, a narrow pane".
	capsuleMin  = ui.Space(30)
	capsuleFull = ui.Space(60)
	// siteIcon is a page's icon in its capsule or tile, its corners clipped.
	siteIcon       = ui.Space(3.5)
	siteIconRadius = ui.RadiusSM
	loadingLine    = ui.Space(0.5)
	// counterWidth holds any count the same: a second digit moves nothing and
	// leaves the capsule its least width at both band limits.
	counterWidth = ui.Space(9)
)

const (
	// siteFill and siteEdge are how much of the page's color its capsule takes;
	// a field being typed in takes siteFocusEdge on its edge.
	siteFill      = 0.14
	siteEdge      = 0.30
	siteFocusEdge = 0.60
	// loadingLap is one run of the loading line across the capsule, and
	// loadingShare the part of it the line covers: it says nothing of how far.
	loadingLap   = time.Second
	loadingShare = 0.3
)

// browserTabsUI is one pane's tab widgets, by Chrome's tab id, and where each
// was last drawn, in the bar's coordinates, for the agent's cursor.
type browserTabsUI struct {
	pick, close map[string]*ui.Clickable
	newTab      ui.IconActionState
	closeTip    map[string]*ui.Tooltip
	// tileTip is a tab's behind the front one; pausedTip a DevTools tab's glyph
	// while its page is paused.
	tileTip, pausedTip map[string]*ui.Tooltip
	menu               map[string]*ui.MenuState
	// session and listed are what a tab's menu acts on, as of this frame.
	session     string
	listed      []api.BrowserTab
	at, closeAt map[string]image.Rectangle
	newAt       image.Rectangle
	front       string
	// more is the counter of the pages with no tile, list what it opens.
	more    ui.Clickable
	list    ui.DropdownPanelState
	moreTip ui.Tooltip
}

func (t *browserTabsUI) widgets(id string) (pick, closer *ui.Clickable, tip *ui.Tooltip) {
	if t.pick == nil {
		t.pick, t.close, t.closeTip = map[string]*ui.Clickable{}, map[string]*ui.Clickable{}, map[string]*ui.Tooltip{}
		t.tileTip, t.pausedTip = map[string]*ui.Tooltip{}, map[string]*ui.Tooltip{}
		t.at, t.closeAt = map[string]image.Rectangle{}, map[string]image.Rectangle{}
		t.menu = map[string]*ui.MenuState{}
	}
	if t.pick[id] == nil {
		t.pick[id], t.close[id], t.closeTip[id] = new(ui.Clickable), new(ui.Clickable), new(ui.Tooltip)
		t.tileTip[id], t.pausedTip[id] = new(ui.Tooltip), new(ui.Tooltip)
		t.menu[id] = new(ui.MenuState)
	}
	return t.pick[id], t.close[id], t.closeTip[id]
}

// browserTabShare is the capsule's width and how many of the n-1 pages behind
// the front one get a tile. Tiles keep side; once they do not all fit, the
// counter of the rest takes its room first.
func browserTabShare(width, side, gap, capMin, counter, n int) (capsule, tiles int) {
	tiles = max(n-1, 0)
	room := width - side - gap // the new-tab button
	if room-tiles*(side+gap) < capMin {
		room -= counter + gap
		tiles = max(room-capMin, 0) / (side + gap)
	}
	return max(room-tiles*(side+gap), 0), tiles
}

// browserTabs is the middle island: the front page's capsule and the tiles in
// their order, the counter of the pages with none, then the new-tab button, at
// origin in the bar.
func (u *window) browserTabs(gtx C, p *browserPaneUI, tabs []api.BrowserTab, origin image.Point, focused bool) D {
	th := u.theme.On(u.theme.Sidebar)
	t := &p.tabs
	size := gtx.Constraints.Max
	side, gap := size.Y, gtx.Dp(browserTabGap)
	counter := gtx.Dp(counterWidth)
	capW, tiles := browserTabShare(size.X, side, gap, gtx.Dp(capsuleMin), counter, len(tabs))
	var hidden []api.BrowserTab
	x := 0
	for _, tab := range tabs {
		if !tab.Front && tiles == 0 {
			hidden = append(hidden, tab)
			continue
		}
		w := side
		if tab.Front {
			w = capW
		} else {
			tiles--
		}
		at := image.Rect(x, 0, x+w, side)
		off := op.Offset(at.Min).Push(gtx.Ops)
		tgtx := gtx
		tgtx.Constraints = layout.Exact(at.Size())
		if tab.Front {
			u.frontCapsule(tgtx, p, tab, at.Add(origin), focused)
		} else {
			pick, _, _ := t.widgets(tab.ID)
			t.at[tab.ID], t.closeAt[tab.ID] = at.Add(origin), at.Add(origin)
			u.tabArea(tgtx, p, tab, func(gtx C) D { return u.tabTile(gtx, p, tab, pick) })
		}
		off.Pop()
		x += w + gap
	}
	if len(hidden) == 0 {
		t.list.Close()
	} else {
		x += u.placeCounter(gtx, p, hidden, image.Pt(x, 0), origin) + gap
	}
	t.newAt = image.Rect(x, 0, x+side, side).Add(origin)
	off := op.Offset(image.Pt(x, 0)).Push(gtx.Ops)
	u.chromeButton(gtx, &t.newTab, icTabNew, i18n.T("layouts.browser.newTab"), th.MutedForeground, p.tabFlash(gtx, "new"))
	off.Pop()
	return D{Size: size}
}

// placeCounter draws the counter of the hidden pages at at in the island and
// answers its width.
func (u *window) placeCounter(gtx C, p *browserPaneUI, hidden []api.BrowserTab, at, origin image.Point) int {
	size := image.Pt(gtx.Dp(counterWidth), gtx.Constraints.Max.Y)
	p.tabs.hide(hidden, image.Rectangle{Min: at, Max: at.Add(size)}.Add(origin))
	defer op.Offset(at).Push(gtx.Ops).Pop()
	gtx.Constraints = layout.Exact(size)
	u.tabCounter(gtx, p, hidden)
	return size.X
}

// browserFrontPage is the pages' island of the narrowest bar: the capsule
// alone, the other pages and the new tab in the menu whose button is at menu.
func (u *window) browserFrontPage(gtx C, p *browserPaneUI, tabs []api.BrowserTab, origin image.Point, menu image.Rectangle, focused bool) D {
	size := gtx.Constraints.Max
	p.tabs.list.Close()
	p.tabs.newAt = menu
	for _, tab := range tabs {
		if !tab.Front {
			p.tabs.hide([]api.BrowserTab{tab}, menu)
			continue
		}
		u.frontCapsule(gtx, p, tab, image.Rectangle{Max: size}.Add(origin), focused)
	}
	return D{Size: size}
}

// hide records where the cursor plays on pages that have no place of their
// own on the bar: the button that lists them.
func (t *browserTabsUI) hide(tabs []api.BrowserTab, at image.Rectangle) {
	for _, tab := range tabs {
		t.widgets(tab.ID)
		t.at[tab.ID], t.closeAt[tab.ID] = at, at
		// Its menu would come back with the tile.
		t.menu[tab.ID].Close()
	}
}

// frontCapsule draws the front tab's capsule, standing at in the bar.
func (u *window) frontCapsule(gtx C, p *browserPaneUI, tab api.BrowserTab, at image.Rectangle, focused bool) {
	t := &p.tabs
	pick, closer, closeTip := t.widgets(tab.ID)
	t.front = tab.ID
	t.at[tab.ID], t.closeAt[tab.ID] = at, at
	if closeAt := u.tabCapsule(gtx, p, tab, pick, closer, closeTip, focused); !closeAt.Empty() {
		t.closeAt[tab.ID] = closeAt.Add(at.Min)
	}
}

// tabTile draws a tab behind the front one: its icon over a raised square, its
// name in a tooltip.
func (u *window) tabTile(gtx C, p *browserPaneUI, tab api.BrowserTab, pick *ui.Clickable) D {
	th := u.theme.On(u.theme.Sidebar)
	label := tabLabel(tab)
	if tab.Paused {
		label = i18n.T("layouts.browser.paused")
	}
	return th.Tooltip(&u.root, p.tabs.tileTip[tab.ID], label).Layout(gtx, func(gtx C) D {
		bg := th.Raised()
		if pick.Hovered() || p.tabs.menu[tab.ID].Opened() || p.tabFlash(gtx, tab.ID) {
			bg = th.Accent
		}
		ui.Fill(gtx, bg, ui.RadiusLG)
		return pick.Layout(gtx, func(gtx C) D {
			return layout.Center.Layout(gtx, func(gtx C) D {
				if tab.Loading {
					return th.Spinner(gtx, siteIcon, th.MutedForeground)
				}
				return u.siteMark(gtx, th, tab)
			})
		})
	})
}

// siteMark is what stands for a tab: its page's icon, a globe for a page with
// none, or a DevTools tab's glyph, a pause while its page is paused.
func (u *window) siteMark(gtx C, th *ui.Theme, tab api.BrowserTab) D {
	switch {
	case tab.Paused:
		return icDevToolsPaused.Layout(gtx, siteIcon, th.ToneWait)
	case tab.DevTools:
		return icDevTools.Layout(gtx, siteIcon, th.MutedForeground)
	}
	if icon := u.model.tabIcon(tab.Icon); icon != nil {
		return tabIconMark(gtx, icon)
	}
	return icTabNoIcon.Layout(gtx, siteIcon, th.MutedForeground)
}

// tabCapsule draws the front tab over gtx's exact size: its icon, title and
// address on its page's color, or the address field while it is typed in. It
// returns its close button's box, empty while there is none.
func (u *window) tabCapsule(gtx C, p *browserPaneUI, tab api.BrowserTab, pick, closer *ui.Clickable, closeTip *ui.Tooltip, focused bool) image.Rectangle {
	th := u.theme.On(u.theme.Sidebar)
	size := gtx.Constraints.Max
	var icon *tabIcon
	if !tab.DevTools {
		icon = u.model.tabIcon(tab.Icon)
	}
	tone := siteTone(th, icon)
	base := th.Raised()
	radius := gtx.Dp(ui.RadiusLG)
	if p.typingAddress(gtx) {
		u.addressField(gtx, p, th.Over(ui.Alpha(tone, siteFocusEdge)))
		return image.Rectangle{}
	}
	var closeAt image.Rectangle
	draw := func(gtx C) D {
		bg := ui.Over(base, ui.Alpha(tone, siteFill))
		if p.tabFlash(gtx, tab.ID) {
			bg = th.Accent
		}
		shape := clip.UniformRRect(image.Rectangle{Max: size}, radius)
		paint.FillShape(gtx.Ops, bg, shape.Op(gtx.Ops))
		ui.InsetBorder(gtx, size, radius, ui.Over(base, ui.Alpha(tone, siteEdge)))
		pick.Layout(gtx, func(gtx C) D { return D{Size: size} })
		closeAt = u.capsuleLine(gtx, p, th.On(bg), tab, closer, closeTip, focused)
		if tab.Loading {
			defer shape.Push(gtx.Ops).Pop()
			paintLoading(gtx, th, ui.MixOKLab(tone, th.Foreground, 0.3))
		}
		return D{Size: size}
	}
	// A browser still opening lists no tab to close.
	if tab.ID == "" {
		draw(gtx)
	} else {
		u.tabArea(gtx, p, tab, draw)
	}
	return closeAt
}

// capsuleLine is the capsule's words, marks and × on one line.
func (u *window) capsuleLine(gtx C, p *browserPaneUI, th *ui.Theme, tab api.BrowserTab, closer *ui.Clickable, closeTip *ui.Tooltip, focused bool) image.Rectangle {
	size := gtx.Constraints.Max
	pad := ui.Space(2)
	// The title reads as the pane's focus.
	ink := th.Foreground
	if !focused {
		ink = th.MutedForeground
	}
	title, address := capsuleText(tab, p.url.Text())
	narrow := size.X < gtx.Dp(capsuleFull)
	// Without a title the address is all the capsule says, so it stays.
	if narrow && title != "" {
		address = ""
	}
	var children []layout.FlexChild
	if p.band != bandMenu {
		children = append(children, layout.Rigid(func(gtx C) D { return u.capsuleIcon(gtx, p, th, tab) }), ui.Gap(2))
	}
	most := size.X / 2
	children = append(children, layout.Flexed(1, func(gtx C) D { return capsuleWords(gtx, th, title, address, ink, most) }))
	if !narrow {
		children = append(children, u.capsuleMarks(p, th)...)
	}
	closeSide := gtx.Dp(ui.Space(4))
	children = append(children, ui.Gap(2), layout.Rigid(func(gtx C) D {
		if tab.ID == "" {
			return D{Size: image.Pt(closeSide, 0)}
		}
		tip := th.Tooltip(&u.root, closeTip, i18n.T("layouts.browser.closeTab"))
		return tip.Layout(gtx, th.CornerButton(closer, icTabClose, p.tabFlash(gtx, "close "+tab.ID)).Layout)
	}))
	layout.Inset{Left: pad, Right: pad}.Layout(gtx, func(gtx C) D {
		gtx.Constraints.Min = gtx.Constraints.Max
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx, children...)
	})
	if tab.ID == "" {
		return image.Rectangle{}
	}
	right := size.X - gtx.Dp(pad)
	return image.Rect(right-closeSide, (size.Y-closeSide)/2, right, (size.Y+closeSide)/2)
}

// capsuleIcon is the front page's mark, with why it is paused in a tooltip.
func (u *window) capsuleIcon(gtx C, p *browserPaneUI, th *ui.Theme, tab api.BrowserTab) D {
	if !tab.Paused {
		return u.siteMark(gtx, th, tab)
	}
	tip := th.Tooltip(&u.root, p.tabs.pausedTip[tab.ID], i18n.T("layouts.browser.paused"))
	return tip.Layout(gtx, func(gtx C) D { return u.siteMark(gtx, th, tab) })
}

// capsuleText is the capsule's title and address for a field reading typed: a
// blank page shows the field's placeholder alone.
func capsuleText(tab api.BrowserTab, typed string) (title, address string) {
	if typed == "" && !tab.DevTools && (tab.NewTab || tab.Title == "") {
		return "", i18n.T("layouts.browser.address")
	}
	if tab.Title == "" && !tab.DevTools {
		return "", typed
	}
	return tabLabel(tab), typed
}

// capsuleWords is the title and the address on one baseline. With an address
// beside it the title is cut at most wide.
func capsuleWords(gtx C, th *ui.Theme, title, address string, ink color.NRGBA, most int) D {
	gtx.Constraints.Min.Y = 0
	var line []layout.FlexChild
	if title != "" {
		line = append(line, layout.Rigid(func(gtx C) D {
			if address != "" {
				gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, most)
			}
			return th.Text(ui.TextXS, title).Weight(font.Medium).In(ink).Layout(gtx)
		}), ui.Gap(2))
	}
	line = append(line, layout.Flexed(1, th.Text(ui.TextXS, address).Muted().Layout))
	return layout.Flex{Alignment: layout.Baseline}.Layout(gtx, line...)
}

// capsuleMarks are what the capsule says only while there is something to
// say: the zoom off 100% and the logins' key.
func (u *window) capsuleMarks(p *browserPaneUI, th *ui.Theme) []layout.FlexChild {
	var marks []layout.FlexChild
	if u.browserZoom != defaultZoom {
		marks = append(marks, ui.Gap(2), layout.Rigid(th.Text(ui.TextXS, zoomDisplay(u.browserZoom)).Muted().Layout))
	}
	if p.keepsLogins {
		marks = append(marks, ui.Gap(2), layout.Rigid(func(gtx C) D {
			tip := th.Tooltip(&u.root, &p.loginsTip, i18n.T("layouts.browser.loginsKept"))
			return tip.Layout(gtx, func(gtx C) D {
				return p.logins.Layout(gtx, func(gtx C) D { return icBrowserLogins.Layout(gtx, browserGlyph, th.MutedForeground) })
			})
		}))
	}
	return marks
}

// typingAddress is whether the capsule is the address field: the person is in
// it or just asked for it, or the agent is typing into it.
func (p *browserPaneUI) typingAddress(gtx C) bool {
	asked := p.wantAddress
	p.wantAddress = false
	return asked || gtx.Focused(&p.url) || p.typing.what != ""
}

// addressField is the address being typed: a well with the page's color on its
// edge.
func (u *window) addressField(gtx C, p *browserPaneUI, edge color.NRGBA) {
	th := u.theme.On(u.theme.Background)
	size := gtx.Constraints.Max
	ui.Fill(gtx, u.theme.Background, ui.RadiusLG)
	ui.InsetBorder(gtx, size, gtx.Dp(ui.RadiusLG), edge)
	field := th.Input(&p.url, i18n.T("layouts.browser.address"))
	field.Height, field.TextSize, field.Bare = ui.RowHeight, ui.TextXS, true
	field.Layout(gtx)
}

// paintLoading runs a line along the capsule's foot, over and over.
func paintLoading(gtx C, th *ui.Theme, c color.NRGBA) {
	size := gtx.Constraints.Max
	w := int(float32(size.X) * loadingShare)
	phase := float32(gtx.Now.UnixNano()%int64(loadingLap)) / float32(loadingLap)
	x := int(phase*float32(size.X+w)) - w
	paint.FillShape(gtx.Ops, c, clip.Rect{Min: image.Pt(x, size.Y-gtx.Dp(loadingLine)), Max: image.Pt(x+w, size.Y)}.Op())
	th.Loop(gtx)
}

// tabLabel names a tab by its title, else its address, else as a blank one;
// a DevTools tab as DevTools, and lich's new-tab page as a blank one.
func tabLabel(tab api.BrowserTab) string {
	switch {
	case tab.DevTools:
		return i18n.T("layouts.browser.devtools")
	case tab.NewTab:
		return i18n.T("layouts.browser.blankTab")
	case tab.Title != "":
		return tab.Title
	case tab.URL != "" && tab.URL != "about:blank":
		return displayURL(tab.URL)
	}
	return i18n.T("layouts.browser.blankTab")
}

// tabArea lays w, a tab on the bar, under its middle press and the menu of a
// right click on it.
func (u *window) tabArea(gtx C, p *browserPaneUI, tab api.BrowserTab, w layout.Widget) D {
	pick, _, _ := p.tabs.widgets(tab.ID)
	th := u.theme.On(u.theme.Sidebar)
	menu := th.ContextMenuLazy(&u.root, p.tabs.menu[tab.ID], func() []ui.MenuEntry { return u.tabMenu(&p.tabs, tab) })
	return menu.Layout(gtx, func(gtx C) D { return middleArea(gtx, pick, w) })
}

func (u *window) tabMenu(t *browserTabsUI, tab api.BrowserTab) []ui.MenuEntry {
	entries := []ui.MenuEntry{{Label: i18n.T("layouts.browser.closeTab"), OnClick: func() { u.closeTab(t.session, t.listed, tab) }}}
	if len(t.listed) > 1 {
		entries = append(entries, ui.MenuEntry{Label: i18n.T("layouts.browser.closeOthers"), OnClick: func() { u.closeOtherTabs(t.session, t.listed, tab.ID) }})
	}
	return entries
}

func (u *window) tabNav(session, action, tab string) {
	u.sendBrowser(session, "tab", func(ctx context.Context) error { return u.client.For(session).BrowserTabNav(ctx, session, action, tab) })
}

// closeTab closes tab. The last page takes the browser with it, its DevTools
// included: the backend refuses to close it alone.
func (u *window) closeTab(session string, tabs []api.BrowserTab, tab api.BrowserTab) {
	if !tab.DevTools && !slices.ContainsFunc(tabs, func(t api.BrowserTab) bool { return t.ID != tab.ID && !t.DevTools }) {
		u.applyBrowser(sidebarAction{browserClose: session})
		return
	}
	u.tabNav(session, api.TabClose, tab.ID)
}

// closeOtherTabs brings the tab id to the front and closes the rest. DevTools
// keeps the page listed before it, the one it inspects.
func (u *window) closeOtherTabs(session string, tabs []api.BrowserTab, id string) {
	keep := slices.IndexFunc(tabs, func(t api.BrowserTab) bool { return t.ID == id })
	if keep < 0 {
		return
	}
	if !tabs[keep].Front {
		u.tabNav(session, api.TabSelect, id)
	}
	// Back to front: DevTools goes before its page takes it along.
	for i, tab := range slices.Backward(tabs) {
		if i != keep && (!tabs[keep].DevTools || i != keep-1) {
			u.tabNav(session, api.TabClose, tab.ID)
		}
	}
}

// tabClicks runs the tab clicks of the last frame. A new tab puts the focus
// in the address field, to type where it goes.
func (u *window) tabClicks(gtx C, p *browserPaneUI, session string, tabs []api.BrowserTab) {
	p.tabs.session, p.tabs.listed = session, tabs
	if p.tabs.newTab.Click.Clicked(gtx) {
		p.menu.panel.Close()
		u.tabNav(session, api.TabNew, "")
		p.wantAddress = true
	}
	for _, tab := range tabs {
		pick, closer, _ := p.tabs.widgets(tab.ID)
		// Read on every frame, clicked or not: gio drops the events of a
		// filter a frame did not ask for.
		middle := middlePressed(gtx, pick)
		if closer.Clicked(gtx) || middle {
			u.closeTab(session, tabs, tab)
			continue
		}
		if !pick.Clicked(gtx) {
			continue
		}
		if tab.Front {
			p.wantAddress = true
		} else {
			p.menu.panel.Close()
			p.tabs.list.Close()
			u.tabNav(session, api.TabSelect, tab.ID)
		}
	}
}

// counterFace is how many pages have no tile, and the arrow that lists them.
func counterFace(gtx C, th *ui.Theme, n int, ink color.NRGBA) D {
	return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(th.Text(ui.TextXS, strconv.Itoa(n)).Weight(font.Medium).In(ink).Layout),
		ui.Gap(0.5),
		layout.Rigid(func(gtx C) D { return icTabsMore.Layout(gtx, ui.Space(3), ink) }),
	)
}

// tabCounter is the button for the pages with no tile, and the list it opens.
func (u *window) tabCounter(gtx C, p *browserPaneUI, hidden []api.BrowserTab) D {
	t := &p.tabs
	if t.more.Clicked(gtx) {
		t.list.OpenFromKeys()
	}
	th := u.theme.On(u.theme.Sidebar)
	pop := u.theme.DropdownPanel(&u.root, &t.list, browserMenuWidth, func(gtx C, th *ui.Theme) D {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, u.pageRows(th, p, hidden)...)
	})
	size := gtx.Constraints.Max
	return pop.Layout(gtx, func(gtx C) D {
		tip := th.Tooltip(&u.root, &t.moreTip, i18n.T("layouts.pane.hidden", i18n.Args{"count": len(hidden)}))
		return tip.Layout(gtx, func(gtx C) D {
			return t.more.Layout(gtx, func(gtx C) D {
				bg, ink := th.Raised(), th.MutedForeground
				flashed := slices.ContainsFunc(hidden, func(tab api.BrowserTab) bool { return p.tabFlashed(gtx, tab.ID) })
				if t.list.Opened() || t.more.Hovered() || flashed {
					bg, ink = th.Accent, th.Foreground
				}
				gtx.Constraints = layout.Exact(size)
				ui.Fill(gtx, bg, ui.RadiusLG)
				return layout.Center.Layout(gtx, func(gtx C) D { return counterFace(gtx, th, len(hidden), ink) })
			})
		})
	})
}

// pageRows are the pages the bar has no tile for, as a menu's rows: a row
// brings its page to the front, its × closes it.
func (u *window) pageRows(th *ui.Theme, p *browserPaneUI, tabs []api.BrowserTab) []layout.FlexChild {
	rows := make([]layout.FlexChild, len(tabs))
	for i, tab := range tabs {
		rows[i] = layout.Rigid(func(gtx C) D {
			pick, _, _ := p.tabs.widgets(tab.ID)
			return middleArea(gtx, pick, func(gtx C) D { return u.pageRow(gtx, th, p, tab) })
		})
	}
	return rows
}

func (u *window) pageRow(gtx C, th *ui.Theme, p *browserPaneUI, tab api.BrowserTab) D {
	pick, closer, closeTip := p.tabs.widgets(tab.ID)
	// The × shows on the row the pointer or the keyboard is on.
	lit := pick.Hovered() || closer.Hovered() || pick.Focused(gtx) || closer.Focused(gtx)
	bg := th.Surface
	if lit {
		bg = th.Accent
	}
	size := image.Pt(gtx.Constraints.Max.X, gtx.Dp(browserMenuRowHeight))
	gtx.Constraints = layout.Exact(size)
	ui.Fill(gtx, bg, ui.RadiusMD)
	pick.Layout(gtx, func(C) D { return D{Size: size} })
	th = th.On(bg)
	return layout.Inset{Left: ui.Space(2), Right: ui.Space(2)}.Layout(gtx, func(gtx C) D {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx C) D { return u.siteMark(gtx, th, tab) }),
			ui.Gap(2),
			layout.Flexed(1, th.Text(ui.TextSM, tabLabel(tab)).Layout),
			layout.Rigid(func(gtx C) D {
				if !lit {
					return D{Size: image.Pt(gtx.Dp(ui.Space(4)), 0)}
				}
				tip := th.Tooltip(&u.root, closeTip, i18n.T("layouts.browser.closeTab"))
				return tip.Layout(gtx, th.CornerButton(closer, icTabClose, false).Layout)
			}),
		)
	})
}

// headerActions are the agent's actions the cursor plays on the pane's
// header's tabs.
var headerActions = map[string]bool{"tab-new": true, "tab-select": true, "tab-close": true}

// tabPoint is where on the bar the cursor plays a tab action: the middle of
// the new-tab button, of the tab, or of its close button, where they were
// last drawn. A tab already gone keeps where it was.
func tabPoint(gtx C, p *browserPaneUI, m browserMark) f32.Point {
	r := p.tabs.newAt
	switch m.action {
	case "tab-select":
		r = p.tabs.at[m.tab]
	case "tab-close":
		r = p.tabs.closeAt[m.tab]
	}
	if r.Empty() {
		_, pages, _ := browserIslands(gtx, gtx.Constraints.Max.X)
		return f32.Pt(float32(pages.Min.X+gtx.Dp(browserBarPad)), float32(pages.Dy()/2))
	}
	return middle(r)
}

func middle(r image.Rectangle) f32.Point {
	c := r.Min.Add(r.Size().Div(2))
	return f32.Pt(float32(c.X), float32(c.Y))
}

// tabFlashed is whether the agent's cursor lit the tab or its close.
func (p *browserPaneUI) tabFlashed(gtx C, id string) bool {
	return p.tabFlash(gtx, id) || p.tabFlash(gtx, "close "+id)
}

// tabFlash reports whether the agent's cursor lit what: "new", a tab's id,
// or "close " and its id.
func (p *browserPaneUI) tabFlash(gtx C, what string) bool {
	return p.flashing(gtx, "tab:"+what)
}
