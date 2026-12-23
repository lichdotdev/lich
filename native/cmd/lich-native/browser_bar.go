package main

import (
	"context"
	"image"
	"image/color"
	"slices"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/widget"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
	"github.com/lichdotdev/lich/native/ui/icons"
)

// A page pane's top is three islands of one height: navigation, the pages and
// the pane's own controls. The page stands in its own island under them.

var (
	// browserBarHeight is a RowHeight button in an island inset browserBarPad.
	browserBarHeight = ui.Space(11)
	browserBarPad    = ui.Space(2)
	browserGlyph     = ui.Space(3.5)
)

const (
	browserNavButtons = 3
	browserWinButtons = 4
)

// browserChrome is where a page pane of size lays out: the bar's height, and
// the page's box a gutter under it.
func browserChrome(gtx C, size image.Point) (bar int, page image.Rectangle) {
	bar = gtx.Dp(browserBarHeight)
	top := bar + gtx.Dp(gutter)
	return bar, image.Rect(0, top, size.X, max(size.Y, top))
}

// browserIslands are the bar's three boxes over a pane width wide. In a pane
// too narrow for all of them one that does not fit is empty, the pane's own
// controls last to go.
func browserIslands(gtx C, width int) (nav, pages, win image.Rectangle) {
	side, pad, gap := gtx.Dp(ui.RowHeight), gtx.Dp(browserBarPad), gtx.Dp(gutter)
	height := gtx.Dp(browserBarHeight)
	nav = image.Rect(0, 0, browserNavButtons*side+2*pad, height)
	win = image.Rect(width-browserWinButtons*side-2*pad, 0, width, height)
	// image.Rect swaps crossed bounds, so the room is weighed before it.
	from, to := nav.Max.X+gap, win.Min.X-gap
	if from+side+2*pad <= to {
		pages = image.Rect(from, 0, to, height)
	}
	if from > win.Min.X {
		nav = image.Rectangle{}
	}
	return nav, pages, win
}

// browserIsland draws one of the bar's islands at r and lays body out inside
// its padding.
func (u *window) browserIsland(gtx C, r image.Rectangle, body func(gtx C)) {
	if r.Empty() {
		return
	}
	defer op.Offset(r.Min).Push(gtx.Ops).Pop()
	th := u.theme
	shape := clip.UniformRRect(image.Rectangle{Max: r.Size()}, gtx.Dp(ui.RadiusIsland))
	paint.FillShape(gtx.Ops, th.Sidebar, shape.Op(gtx.Ops))
	th.IslandEdge(gtx, r.Size(), th.Sidebar)
	pad := gtx.Dp(browserBarPad)
	defer op.Offset(image.Pt(pad, pad)).Push(gtx.Ops).Pop()
	inner := image.Pt(max(r.Dx()-2*pad, 0), max(r.Dy()-2*pad, 0))
	defer clip.Rect{Max: inner}.Push(gtx.Ops).Pop()
	gtx.Constraints = layout.Exact(inner)
	body(gtx)
}

// chromeButton is an island's icon button, a row high, its meaning in a
// tooltip; lit draws it pressed.
func (u *window) chromeButton(gtx C, s *ui.IconActionState, ic *icons.Icon, label string, fg color.NRGBA, lit bool) D {
	th := u.theme.On(u.theme.Sidebar)
	return th.Tooltip(&u.root, &s.Tip, label).Layout(gtx, func(gtx C) D {
		return s.Click.Layout(gtx, func(gtx C) D {
			side := gtx.Dp(ui.RowHeight)
			gtx.Constraints = layout.Exact(image.Pt(side, side))
			ink := fg
			if lit || s.Click.Hovered() {
				ui.Fill(gtx, th.Accent, ui.RadiusLG)
				ink = th.Foreground
			}
			return layout.Center.Layout(gtx, func(gtx C) D { return ic.Layout(gtx, browserGlyph, ink) })
		})
	})
}

// browserBar draws the three islands and runs what was clicked on them. On
// DevTools, the notes' tools go off and the rest acts on the page.
func (u *window) browserBar(gtx C, p *browserPaneUI, session string, st api.BrowserState, focused bool) {
	st.Tabs = frontedTabs(st)
	u.browserBarInput(gtx, p, session, st)
	th := u.theme
	nav, pages, win := browserIslands(gtx, gtx.Constraints.Max.X)
	u.browserIsland(gtx, nav, func(gtx C) {
		button := func(s *ui.IconActionState, ic *icons.Icon, label, action string) layout.FlexChild {
			return layout.Rigid(func(gtx C) D {
				return u.chromeButton(gtx, s, ic, label, th.MutedForeground, p.flashing(gtx, action))
			})
		}
		layout.Flex{}.Layout(gtx,
			button(&p.back, icBrowserBack, i18n.T("layouts.browser.back"), "back"),
			button(&p.forward, icBrowserForward, i18n.T("layouts.browser.forward"), "forward"),
			button(&p.reload, icBrowserReload, i18n.T("layouts.browser.reload"), "reload"),
		)
	})
	u.browserIsland(gtx, pages, func(gtx C) {
		u.spot(gtx, tourBrowserAddr, func(gtx C) D {
			return u.browserTabs(gtx, p, session, st, pages.Min.Add(image.Pt(gtx.Dp(browserBarPad), gtx.Dp(browserBarPad))), focused)
		})
	})
	u.browserIsland(gtx, win, func(gtx C) {
		button := func(s *ui.IconActionState, ic *icons.Icon, label string) layout.FlexChild {
			return layout.Rigid(func(gtx C) D { return u.chromeButton(gtx, s, ic, label, th.Dim(), false) })
		}
		layout.Flex{}.Layout(gtx,
			layout.Rigid(func(gtx C) D { return u.browserMenu(gtx, p, session) }),
			button(&p.zoom, icPaneZoom, i18n.T("layouts.pane.zoom")),
			button(&p.minimize, icMinimize, i18n.T("layouts.browser.minimize")),
			button(&p.close, icPaneUnsplit, i18n.T("layouts.browser.close")),
		)
	})
}

// browserBarInput runs the bar's clicks of the last frame and the address
// field's events, and settles what the field shows.
func (u *window) browserBarInput(gtx C, p *browserPaneUI, session string, st api.BrowserState) {
	u.browserBarClicks(gtx, p, session, st)
	u.browserAddressInput(gtx, p, session, st)
}

func (u *window) browserBarClicks(gtx C, p *browserPaneUI, session string, st api.BrowserState) {
	pane := browserPaneOf(session)
	nav := func(action string) {
		u.sendBrowser(session, action, func(ctx context.Context) error { return u.client.For(session).BrowserNav(ctx, session, action, "") })
	}
	if p.back.Click.Clicked(gtx) {
		nav("back")
	}
	if p.forward.Click.Clicked(gtx) {
		nav("forward")
	}
	if p.reload.Click.Clicked(gtx) {
		nav("reload")
	}
	if p.zoom.Click.Clicked(gtx) {
		u.layoutStage.focus, u.layoutStage.zoom = pane, true
	}
	if p.minimize.Click.Clicked(gtx) {
		u.model.minimizePage(session)
		u.model.invalidate()
	}
	if p.close.Click.Clicked(gtx) {
		session := paneSession(pane)
		u.sendBrowser(session, "close", func(ctx context.Context) error { return u.client.For(session).CloseBrowser(ctx, session) })
	}
	if !notesOnPage(st) && (p.notes.picking || p.notes.drawing) {
		p.notes.setPicking(false)
		p.notes.setDrawing(false)
	}
	p.keepsLogins = st.KeepsLogins && backend.ServerOf(session) == ""
	if p.logins.Clicked(gtx) {
		u.openLogins(session)
	}
}

// browserAddressInput sends what was typed, hands the keys between the field
// and the page, and settles what the field shows.
func (u *window) browserAddressInput(gtx C, p *browserPaneUI, session string, st api.BrowserState) {
	for {
		ev, ok := p.url.Update(gtx)
		if !ok {
			break
		}
		if submit, ok := ev.(widget.SubmitEvent); ok {
			target := typedURL(submit.Text)
			u.sendBrowser(session, "go", func(ctx context.Context) error { return u.client.For(session).BrowserNav(ctx, session, "go", target) })
			gtx.Execute(key.FocusCmd{Tag: &p.tag})
		}
	}
	u.leaveAddress(gtx, p, pageURL(st))
	u.tabClicks(gtx, p, session, st.Tabs)
	// A click on the front capsule, or a new tab, takes the keys to the
	// address: the field is drawn on this frame.
	if p.wantAddress {
		gtx.Execute(key.FocusCmd{Tag: &p.url})
	}
	u.syncAddress(gtx, p, pageURL(st))
	p.url.Submit = true
}

// leaveAddress gives the keys back to the page on Esc, dropping what was
// typed and not sent.
func (u *window) leaveAddress(gtx C, p *browserPaneUI, raw string) {
	for {
		ev, ok := gtx.Event(key.Filter{Focus: &p.url, Name: key.NameEscape})
		if !ok {
			return
		}
		if e, ok := ev.(key.Event); ok && e.State == key.Press {
			p.editing = false
			p.url.SetText(shortURL(raw))
			gtx.Execute(key.FocusCmd{Tag: &p.tag})
		}
	}
}

// frontedTabs is st's tabs with one in front, for the capsule the address
// lives in. The backend marks none while a page it is still opening holds a
// dialog: the tab at the pane's URL stands for it, else the newest.
func frontedTabs(st api.BrowserState) []api.BrowserTab {
	if len(st.Tabs) == 0 {
		return []api.BrowserTab{{URL: st.URL, Title: st.Title, NewTab: st.NewTab, Front: true}}
	}
	if slices.ContainsFunc(st.Tabs, func(t api.BrowserTab) bool { return t.Front }) {
		return st.Tabs
	}
	front := len(st.Tabs) - 1
	for i, t := range st.Tabs {
		if t.URL == st.URL {
			front = i
		}
	}
	tabs := slices.Clone(st.Tabs)
	tabs[front].Front = true
	return tabs
}
