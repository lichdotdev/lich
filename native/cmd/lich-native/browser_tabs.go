package main

import (
	"context"
	"image"
	"image/color"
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
)

// A browser's tabs in the bar's middle island: the front page a capsule with
// its title and address, every other its icon, then a new-tab button. Each
// keeps its place as pages come and go.

var (
	browserTabGap = ui.Space(1)
	// capsuleMin keeps the front page's title on screen; past it the icon tiles
	// shrink, down to tabTileMin.
	capsuleMin = ui.Space(24)
	tabTileMin = ui.Space(3.5)
	// siteIcon is a page's icon in its capsule or tile, its corners clipped.
	siteIcon       = ui.Space(3.5)
	siteIconRadius = ui.RadiusSM
	loadingLine    = ui.Space(0.5)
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
	at, closeAt        map[string]image.Rectangle
	newAt              image.Rectangle
	front              string
}

func (t *browserTabsUI) widgets(id string) (pick, closer *ui.Clickable, tip *ui.Tooltip) {
	if t.pick == nil {
		t.pick, t.close, t.closeTip = map[string]*ui.Clickable{}, map[string]*ui.Clickable{}, map[string]*ui.Tooltip{}
		t.tileTip, t.pausedTip = map[string]*ui.Tooltip{}, map[string]*ui.Tooltip{}
		t.at, t.closeAt = map[string]image.Rectangle{}, map[string]image.Rectangle{}
	}
	if t.pick[id] == nil {
		t.pick[id], t.close[id], t.closeTip[id] = new(ui.Clickable), new(ui.Clickable), new(ui.Tooltip)
		t.tileTip[id], t.pausedTip[id] = new(ui.Tooltip), new(ui.Tooltip)
	}
	return t.pick[id], t.close[id], t.closeTip[id]
}

// browserTabWidths shares width among n tabs and the new-tab button: the capsule
// takes what the tiles and the gaps leave. Short of room the tiles shrink and
// the gaps close, so the capsule keeps capMin.
func browserTabWidths(width, side, gap, capMin, tileMin, n int) (capsule, tile, between int) {
	others := max(n-1, 0)
	tile, between = side, gap
	capsule = width - side - between*max(n, 1) - tile*others
	if capsule >= capMin || others == 0 {
		return max(capsule, 0), tile, between
	}
	tile = max((width-side-between*n-capMin)/others, tileMin)
	if capsule = width - side - between*n - tile*others; capsule < capMin {
		between = 0
		tile = max(min((width-side-capMin)/others, side), tileMin)
		capsule = width - side - tile*others
	}
	return max(capsule, 0), tile, between
}

// browserTabs is the middle island: the tabs, then the new-tab button, at
// origin in the bar. It handles their clicks first.
func (u *window) browserTabs(gtx C, p *browserPaneUI, session string, st api.BrowserState, origin image.Point, focused bool) D {
	tabs := st.Tabs
	th := u.theme.On(u.theme.Sidebar)
	t := &p.tabs
	size := gtx.Constraints.Max
	side := size.Y
	capW, tileW, gap := browserTabWidths(size.X, side, gtx.Dp(browserTabGap), gtx.Dp(capsuleMin), gtx.Dp(tabTileMin), len(tabs))
	x := 0
	for _, tab := range tabs {
		pick, closer, closeTip := t.widgets(tab.ID)
		w := tileW
		if tab.Front {
			w, t.front = capW, tab.ID
		}
		at := image.Rect(x, 0, x+w, side).Add(origin)
		t.at[tab.ID], t.closeAt[tab.ID] = at, at
		off := op.Offset(image.Pt(x, 0)).Push(gtx.Ops)
		tgtx := gtx
		tgtx.Constraints = layout.Exact(image.Pt(w, side))
		if tab.Front {
			closeAt := u.tabCapsule(tgtx, p, tab, pick, closer, closeTip, focused)
			if !closeAt.Empty() {
				t.closeAt[tab.ID] = closeAt.Add(at.Min)
			}
		} else {
			u.tabTile(tgtx, p, tab, pick)
		}
		off.Pop()
		x += w + gap
	}
	t.newAt = image.Rect(x, 0, x+side, side).Add(origin)
	off := op.Offset(image.Pt(x, 0)).Push(gtx.Ops)
	u.chromeButton(gtx, &t.newTab, icTabNew, i18n.T("layouts.browser.newTab"), th.MutedForeground, p.tabFlash(gtx, "new"))
	off.Pop()
	return D{Size: size}
}

// tabTile draws a tab behind the front one: its icon over a raised square, its
// name in a tooltip.
func (u *window) tabTile(gtx C, p *browserPaneUI, tab api.BrowserTab, pick *ui.Clickable) {
	th := u.theme.On(u.theme.Sidebar)
	label := tabLabel(tab)
	if tab.Paused {
		label = i18n.T("layouts.browser.paused")
	}
	th.Tooltip(&u.root, p.tabs.tileTip[tab.ID], label).Layout(gtx, func(gtx C) D {
		bg := th.Raised()
		if pick.Hovered() || p.tabFlash(gtx, tab.ID) {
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
// returns its close button's box, empty while the button is not up.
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
	bg := ui.Over(base, ui.Alpha(tone, siteFill))
	if p.tabFlash(gtx, tab.ID) {
		bg = th.Accent
	}
	shape := clip.UniformRRect(image.Rectangle{Max: size}, radius)
	paint.FillShape(gtx.Ops, bg, shape.Op(gtx.Ops))
	ui.InsetBorder(gtx, size, radius, ui.Over(base, ui.Alpha(tone, siteEdge)))
	pick.Layout(gtx, func(gtx C) D { return D{Size: size} })
	closing := tab.ID != "" && (pick.Hovered() || closer.Hovered() || p.tabFlash(gtx, "close "+tab.ID))
	closeAt := u.capsuleLine(gtx, p, th.On(bg), tab, closer, closeTip, closing, focused)
	if tab.Loading {
		defer shape.Push(gtx.Ops).Pop()
		paintLoading(gtx, th, ui.MixOKLab(tone, th.Foreground, 0.3))
	}
	return closeAt
}

// capsuleLine is the capsule's words, marks and × on one line.
func (u *window) capsuleLine(gtx C, p *browserPaneUI, th *ui.Theme, tab api.BrowserTab, closer *ui.Clickable, closeTip *ui.Tooltip, closing, focused bool) image.Rectangle {
	size := gtx.Constraints.Max
	pad := ui.Space(2)
	// The title reads as the pane's focus.
	ink := th.Foreground
	if !focused {
		ink = th.MutedForeground
	}
	title, address := capsuleText(tab, p.url.Text())
	children := []layout.FlexChild{
		layout.Rigid(func(gtx C) D {
			if tab.Paused {
				tip := th.Tooltip(&u.root, p.tabs.pausedTip[tab.ID], i18n.T("layouts.browser.paused"))
				return tip.Layout(gtx, func(gtx C) D { return u.siteMark(gtx, th, tab) })
			}
			return u.siteMark(gtx, th, tab)
		}),
		ui.Gap(2),
		layout.Flexed(1, func(gtx C) D { return capsuleWords(gtx, th, title, address, ink) }),
	}
	children = append(children, u.capsuleMarks(p, th)...)
	closeSide := gtx.Dp(ui.Space(4))
	// The ×'s room is there before it shows: what stands beside it must not
	// move under the pointer.
	children = append(children, ui.Gap(2), layout.Rigid(func(gtx C) D {
		if !closing {
			return D{Size: image.Pt(closeSide, 0)}
		}
		tip := th.Tooltip(&u.root, closeTip, i18n.T("layouts.browser.closeTab"))
		return tip.Layout(gtx, th.CornerButton(closer, icTabClose, p.tabFlash(gtx, "close "+tab.ID)).Layout)
	}))
	layout.Inset{Left: pad, Right: pad}.Layout(gtx, func(gtx C) D {
		gtx.Constraints.Min = gtx.Constraints.Max
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx, children...)
	})
	if !closing {
		return image.Rectangle{}
	}
	right := size.X - gtx.Dp(pad)
	return image.Rect(right-closeSide, (size.Y-closeSide)/2, right, (size.Y+closeSide)/2)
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

// capsuleWords is the title and the address on one baseline. A long title is
// cut where the address would have less than its own width, or half the line.
func capsuleWords(gtx C, th *ui.Theme, title, address string, ink color.NRGBA) D {
	gtx.Constraints.Min.Y = 0
	shown := th.Text(ui.TextXS, address).Muted()
	var line []layout.FlexChild
	if title != "" {
		room := gtx.Constraints.Max.X
		unseen := op.Record(gtx.Ops)
		probe := gtx
		probe.Constraints.Min = image.Point{}
		wide := shown.Layout(probe).Size.X
		unseen.Stop()
		most := max(room-wide-gtx.Dp(ui.Space(2)), room/2)
		line = append(line, layout.Rigid(func(gtx C) D {
			gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, most)
			return th.Text(ui.TextXS, title).Weight(font.Medium).In(ink).Layout(gtx)
		}), ui.Gap(2))
	}
	line = append(line, layout.Flexed(1, shown.Layout))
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

// tabClicks runs the tab clicks of the last frame. A new tab puts the focus
// in the address field, to type where it goes.
func (u *window) tabClicks(gtx C, p *browserPaneUI, session string, tabs []api.BrowserTab) {
	nav := func(action, tab string) {
		u.sendBrowser(session, "tab", func(ctx context.Context) error { return u.client.For(session).BrowserTabNav(ctx, session, action, tab) })
	}
	if p.tabs.newTab.Click.Clicked(gtx) {
		nav(api.TabNew, "")
		p.wantAddress = true
	}
	for _, tab := range tabs {
		pick, closer, _ := p.tabs.widgets(tab.ID)
		if closer.Clicked(gtx) {
			nav(api.TabClose, tab.ID)
			continue
		}
		if !pick.Clicked(gtx) {
			continue
		}
		if tab.Front {
			p.wantAddress = true
		} else {
			nav(api.TabSelect, tab.ID)
		}
	}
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

// tabFlash reports whether the agent's cursor lit what: "new", a tab's id,
// or "close " and its id.
func (p *browserPaneUI) tabFlash(gtx C, what string) bool {
	return p.flashing(gtx, "tab:"+what)
}
