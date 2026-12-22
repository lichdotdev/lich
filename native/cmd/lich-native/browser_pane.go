package main

import (
	"context"
	"fmt"
	"image"
	"image/color"
	"log"
	"net/url"
	"runtime"
	"strconv"
	"strings"
	"time"

	"gioui.org/f32"
	"gioui.org/io/clipboard"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/io/transfer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/widget"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/gioterm"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/internal/webview"
	"github.com/lichdotdev/lich/native/ui"
	"github.com/lichdotdev/lich/native/ui/icons"
)

// A page pane: the browser of a session drawn in its tab beside it, from the
// frames the backend streams, with the person's pointer and keys passed on.

var (
	icBrowserBack    = icons.Lucide("arrow-left")
	icBrowserForward = icons.Lucide("arrow-right")
	icBrowserReload  = icons.Lucide("rotate-cw")
	icBrowserLogins  = icons.Lucide("key-round")
)

// agentHold is how long the agent's cursor stays up after the agent's last
// action on the page or the end of its turn, before it fades. While its turn
// runs the cursor stays: between two tool calls the agent is thinking, not
// gone, and a cursor that left in between made it look stuttering.
const agentHold = 5 * time.Second

// doubleClick is the window two presses of a button count as one double
// click in, as most desktops set it.
const doubleClick = 400 * time.Millisecond

// browserPaneUI is one page pane's widgets and what it last told the
// backend, kept across frames by session.
type browserPaneUI struct {
	back, forward, reload          ui.IconActionState
	devtools, logins               ui.IconActionState
	pageZoom                       browserZoomState
	zoom, minimize, close          ui.Clickable
	zoomTip, minimizeTip, closeTip ui.Tooltip
	url                            widget.Editor
	// shownURL is the page's URL the field last showed: a navigation
	// replaces the field's text unless the person is editing it; editing is
	// the field holding the focus, showing the whole address.
	shownURL string
	editing  bool
	// editedFrom is the page's URL the field held when its edit began.
	editedFrom  string
	tag         int
	composition gioterm.Composition
	// view is the size the backend lays the page out at; zero until the
	// pane is attached.
	view api.BrowserViewOptions
	// held is the button the pointer holds down, for a drag's moves.
	held      string
	lastPress time.Time
	presses   int
	queue     *browserQueue
	// copied is the page selection a copy read, for the next frame to write
	// to the system clipboard.
	copied                chan string
	cursor                agentCursor
	onScreen, wasOnScreen bool
	// flash is the toolbar or dialog button the agent's cursor pressed, and
	// when; typing is the address it types into the field, from when.
	flash  agentPress
	typing agentPress
	notes  browserNotes
	dialog dialogCard
	tabs   browserTabsUI
	// native is the front tab's lich-browser window the pane shows, nil
	// where the pane draws the screencast.
	native *webview.Page
	// inDock is whether the dock drew the page last, not a pane: the dock's
	// own box, floating, is not something over it to cut out.
	inDock bool
	// shotPicked is whether -browser-pick pointed at this pane's page.
	shotPicked bool
	// nativeSize is the page area's size in the last layout; overlaySent is
	// what the page was last told to draw over itself (overlayScript).
	nativeSize  image.Point
	overlaySent string
	// pageCursor is the agent's cursor for the native page to draw this
	// frame, nil while it is not up.
	pageCursor *pageCursor
	// notesTool is whether Select or Draw was on over the native page in the
	// last layout.
	notesTool bool
}

// agentPress is what the agent's cursor does on the toolbar, from at: the
// button it presses (back, forward, reload, a dialog's accept or dismiss) or
// the address it types.
type agentPress struct {
	what string
	at   time.Time
}

func (u *window) browserPane(session string) *browserPaneUI {
	if u.browserPanes == nil {
		u.browserPanes = map[string]*browserPaneUI{}
	}
	p, ok := u.browserPanes[session]
	if !ok {
		p = &browserPaneUI{queue: newBrowserQueue(), copied: make(chan string, 1), notes: newBrowserNotes()}
		go p.queue.run(u.ctx, func(err error) {
			log.Printf("browser of %s: %v", session, err)
		})
		u.browserPanes[session] = p
	}
	return p
}

// sendBrowser queues one call to the backend for session's page; a failure
// is logged, since the page answers on screen.
func (u *window) sendBrowser(session, what string, call func(context.Context) error) {
	u.browserPane(session).queue.push(browserCall{send: func(ctx context.Context) error {
		if err := call(ctx); err != nil {
			return fmt.Errorf("%s: %w", what, err)
		}
		return nil
	}})
}

// browserChromeGap is the one gap of a page pane's chrome: from the pane's top
// edge to the tabs, from the tabs to the toolbar, from the toolbar to the
// page's card, and from the card to the pane's sides and foot.
var browserChromeGap = ui.Space(2)

// browserAddressHeight is the address pill's height.
var browserAddressHeight = ui.Space(7)

// browserChrome is where a page pane of size lays out: head is the tabs' row
// with the gap over it, bar the toolbar's row with a gap above and below its
// pill, and card the page.
func browserChrome(gtx C, size image.Point) (head, bar int, card image.Rectangle) {
	gap := gtx.Dp(browserChromeGap)
	head = gap + gtx.Dp(browserTabHeight)
	bar = gap + gtx.Dp(browserAddressHeight) + gap
	card = image.Rect(gap, head+bar, max(size.X-gap, gap), max(size.Y-gap, head+bar))
	return head, bar, card
}

// browserPaneAt draws session's page pane in r, the way paneAt draws a
// session's: the tabs, the toolbar, and the page as a card.
func (u *window) browserPaneAt(gtx C, v stageView, session string, r image.Rectangle) {
	pane := browserPaneOf(session)
	p := u.browserPane(session)
	p.onScreen = true
	st, frame, marks := u.model.browserView(session)
	defer op.Offset(r.Min).Push(gtx.Ops).Pop()
	gtx.Constraints = layout.Exact(r.Size())
	size := r.Size()
	u.spot(gtx, tourBrowserPane, func(C) D { return D{Size: size} })
	focused := pane == v.layout.Focus
	p.inDock = false
	th := u.theme
	shape := clip.UniformRRect(image.Rectangle{Max: size}, gtx.Dp(paneRadius))
	paint.FillShape(gtx.Ops, th.Background, shape.Op(gtx.Ops))
	area := shape.Push(gtx.Ops)
	head, bar, card := browserChrome(gtx, size)
	u.playAgentCursor(gtx, p, marks, head, bar, card)
	p.dialog.sync(st.Dialog, p.answering(gtx.Now))
	header := gtx
	header.Constraints = layout.Exact(image.Pt(size.X, head))
	u.browserHeader(header, p, session, st, focused)
	line := th.Over(th.Border)
	tool := op.Offset(image.Pt(0, head)).Push(gtx.Ops)
	toolbar := gtx
	toolbar.Constraints = layout.Exact(image.Pt(size.X, bar))
	u.browserToolbar(toolbar, p, session, st)
	tool.Pop()
	u.browserCard(gtx, p, session, st, frame, card, focused)
	u.paneFocusTarget(gtx, pane)
	area.Pop()
	paint.FillShape(gtx.Ops, line, clip.Stroke{Path: shape.Path(gtx.Ops), Width: float32(gtx.Dp(1))}.Op())
}

// browserCard draws session's page in card: the page, the notes over it, its
// dialog and the agent's cursor.
func (u *window) browserCard(gtx C, p *browserPaneUI, session string, st api.BrowserState, frame browserFrame, card image.Rectangle, focused bool) {
	line := u.theme.Over(u.theme.Border)
	page := gtx
	page.Constraints = layout.Exact(card.Size())
	off := op.Offset(card.Min).Push(gtx.Ops)
	cardShape := clip.UniformRRect(image.Rectangle{Max: card.Size()}, gtx.Dp(ui.RadiusLG))
	cardArea := cardShape.Push(gtx.Ops)
	// Unlike a terminal, the page is not dimmed out of focus: the person keeps
	// the session's prompt in focus nearly always, and watches the page.
	u.browserPage(page, p, session, st, frame, focused)
	if !p.inDock {
		u.spot(page, tourBrowserPage, func(C) D { return D{Size: page.Constraints.Max} })
	}
	// DevTools in the page's place: the notes and the agent's cursor are the
	// page's.
	_, inspecting := devtoolsOf(st.Tabs)
	if notesOnPage(st) {
		u.notesOverlay(page, p, session, st.URL)
		u.notesDock(page, p, session)
	}
	u.dialogCardAt(page, p, session, card.Min)
	cardArea.Pop()
	paint.FillShape(gtx.Ops, line, clip.Stroke{Path: cardShape.Path(gtx.Ops), Width: float32(gtx.Dp(1))}.Op())
	off.Pop()
	p.pageCursor = nil
	if !inspecting {
		u.paintAgentCursor(gtx, p, session, card)
	}
}

// dockPage draws session's page over the whole of gtx, in the dock, with no
// tabs or toolbar of its own. It takes the keys from the prompt only when the
// person clicks into it.
func (u *window) dockPage(gtx C, session string) {
	p := u.browserPane(session)
	p.onScreen, p.inDock = true, true
	st, frame, marks := u.model.browserView(session)
	card := image.Rectangle{Max: gtx.Constraints.Max}
	u.playAgentCursor(gtx, p, marks, 0, 0, card)
	p.dialog.sync(st.Dialog, p.answering(gtx.Now))
	u.browserCard(gtx, p, session, st, frame, card, false)
}

// browserHeader is the page pane's top row: the page's tabs, then zoom,
// minimize, which leaves the browser running off screen, and close.
func (u *window) browserHeader(gtx C, p *browserPaneUI, session string, st api.BrowserState, focused bool) {
	th := u.theme
	pane := browserPaneOf(session)
	if p.zoom.Clicked(gtx) {
		u.layoutStage.focus, u.layoutStage.zoom = pane, true
	}
	if p.minimize.Clicked(gtx) {
		u.model.minimizePage(session)
		u.model.invalidate()
	}
	if p.close.Clicked(gtx) {
		session := paneSession(pane)
		u.sendBrowser(session, "close", func(ctx context.Context) error { return u.client.For(session).CloseBrowser(ctx, session) })
	}
	layout.Inset{Left: browserChromeGap, Right: browserChromeGap, Top: browserChromeGap}.Layout(gtx, func(gtx C) D {
		gtx.Constraints.Min.Y = gtx.Constraints.Max.Y
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Flexed(1, func(gtx C) D { return u.browserTabs(gtx, p, session, st, focused) }),
			ui.Gap(1.5),
			layout.Rigid(func(gtx C) D {
				zoom := th.Tooltip(&u.root, &p.zoomTip, i18n.T("layouts.pane.zoom"))
				return zoom.Layout(gtx, func(gtx C) D { return th.CornerButton(&p.zoom, icPaneZoom, false).Layout(gtx) })
			}),
			ui.Gap(1.5),
			layout.Rigid(func(gtx C) D {
				minimize := th.Tooltip(&u.root, &p.minimizeTip, i18n.T("layouts.browser.minimize"))
				return minimize.Layout(gtx, func(gtx C) D { return th.CornerButton(&p.minimize, icMinimize, false).Layout(gtx) })
			}),
			ui.Gap(1.5),
			layout.Rigid(func(gtx C) D {
				closer := th.Tooltip(&u.root, &p.closeTip, i18n.T("layouts.browser.close"))
				return closer.Layout(gtx, func(gtx C) D { return th.CornerButton(&p.close, icPaneUnsplit, false).Layout(gtx) })
			}),
		)
	})
}

// browserToolbar is back, forward, reload, the address, the key while the
// page keeps its logins, the zoom and
// DevTools. On DevTools, the notes' tools go off and the rest acts on the
// page.
func (u *window) browserToolbar(gtx C, p *browserPaneUI, session string, st api.BrowserState) {
	th := u.theme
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
	devtools, _ := devtoolsOf(st.Tabs)
	if !notesOnPage(st) && (p.notes.picking || p.notes.drawing) {
		p.notes.setPicking(false)
		p.notes.setDrawing(false)
	}
	if p.logins.Click.Clicked(gtx) {
		u.openLogins(session)
	}
	if p.devtools.Click.Clicked(gtx) {
		u.openDevTools(session)
	}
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
	u.syncAddress(gtx, p, pageURL(st))
	p.url.Submit = true
	field := th.Input(&p.url, i18n.T("layouts.browser.address"))
	field.Height, field.TextSize, field.Bare = browserAddressHeight, ui.TextXS, true
	layout.Inset{Left: ui.Space(1.5), Right: ui.Space(1.5)}.Layout(gtx, func(gtx C) D {
		gtx.Constraints.Min.Y = gtx.Constraints.Max.Y
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx C) D {
				return th.IconAction(&u.root, &p.back, icBrowserBack, i18n.T("layouts.browser.back"), p.flashing(gtx, "back")).Layout(gtx)
			}),
			layout.Rigid(func(gtx C) D {
				return th.IconAction(&u.root, &p.forward, icBrowserForward, i18n.T("layouts.browser.forward"), p.flashing(gtx, "forward")).Layout(gtx)
			}),
			layout.Rigid(func(gtx C) D {
				return th.IconAction(&u.root, &p.reload, icBrowserReload, i18n.T("layouts.browser.reload"), p.flashing(gtx, "reload")).Layout(gtx)
			}),
			ui.Gap(1.5),
			layout.Flexed(1, func(gtx C) D { return u.spot(gtx, tourBrowserAddr, u.addressPill(field)) }),
			ui.Gap(1.5),
			layout.Rigid(func(gtx C) D {
				if !st.KeepsLogins || backend.ServerOf(session) != "" {
					return D{}
				}
				return th.IconAction(&u.root, &p.logins, icBrowserLogins, i18n.T("layouts.browser.loginsKept"), false).Layout(gtx)
			}),
			layout.Rigid(func(gtx C) D { return u.browserZoomControl(gtx, &p.pageZoom) }),
			layout.Rigid(func(gtx C) D {
				return th.IconAction(&u.root, &p.devtools, icDevTools, i18n.T("layouts.browser.openDevTools"), devtools).Layout(gtx)
			}),
		)
	})
}

// syncAddress keeps the address field's text: the agent's typing, the whole
// address while the person edits it, and the page's short form otherwise.
func (u *window) syncAddress(gtx C, p *browserPaneUI, raw string) {
	focused := gtx.Focused(&p.url)
	text, typing := p.typed(gtx)
	switch {
	case typing && !focused:
		p.url.SetText(text)
	case focused:
		if !p.editing || movedUnderEdit(p.editedFrom, raw, p.url.Text()) {
			p.editing, p.editedFrom = true, raw
			p.url.SetText(displayURL(raw))
			p.url.SetCaret(p.url.Len(), 0)
		}
	default:
		if p.editing {
			p.editing = false
			if p.url.Text() == displayURL(raw) {
				p.url.SetText(shortURL(raw))
			}
		}
		if raw != p.shownURL {
			p.shownURL = raw
			p.url.SetText(shortURL(raw))
		}
	}
}

// movedUnderEdit is whether the page changed since an edit of the address
// began, and the field still holds what it began with: the new tab the + just
// opened, whose address nobody typed, takes the field along.
func movedUnderEdit(editedFrom, raw, text string) bool {
	return raw != editedFrom && text == displayURL(editedFrom)
}

// addressPill is field on the accent fill, with no border.
func (u *window) addressPill(field ui.InputStyle) layout.Widget {
	return func(gtx C) D {
		gtx.Constraints.Min.Y = gtx.Dp(field.Height)
		return layout.Background{}.Layout(gtx,
			func(gtx C) D { return ui.Fill(gtx, u.theme.Accent, ui.RadiusLG) },
			field.Layout)
	}
}

// browserPage draws the page's last frame over gtx's area, keeps the
// backend's page the area's size, and passes the pointer and keys on.
func (u *window) browserPage(gtx C, p *browserPaneUI, session string, st api.BrowserState, frame browserFrame, focused bool) {
	size := gtx.Constraints.Max
	scale := u.pageScale(gtx)
	p.notes.cuts, p.notes.rings = p.notes.cuts[:0], p.notes.rings[:0]
	paint.FillShape(gtx.Ops, u.theme.Background, clip.Rect{Max: size}.Op())
	native := u.placeNativePage(gtx, p, st)
	u.shotPick(p, session)
	want := api.BrowserViewOptions{ID: session, W: int(float32(size.X) / scale), H: int(float32(size.Y) / scale), Scale: float64(scale), Drawn: native}
	if want.W > 0 && want.H > 0 && want != p.view {
		attach := p.view.ID == ""
		p.view = want
		if attach {
			u.sendBrowser(session, "attach", func(ctx context.Context) error { return u.client.For(want.ID).AttachBrowser(ctx, want) })
		} else {
			u.browserPane(session).queue.push(browserCall{resize: true, send: func(ctx context.Context) error { return u.client.For(want.ID).ResizeBrowser(ctx, want) }})
		}
	}
	if native {
		// The page is a window of the system's, square: the card's rounding
		// is cut out of it.
		p.notes.cuts = append(p.notes.cuts, ui.RoundedCorners(image.Rectangle{Max: size}, gtx.Dp(ui.RadiusLG))...)
		defer clip.Rect{Max: size}.Push(gtx.Ops).Pop()
		u.nativePageInput(gtx, p, session, scale, focused)
		event.Op(gtx.Ops, &p.tag)
		return
	}
	if frame.size.X > 0 {
		// A frame is the page at the size it was last laid out at, which
		// lags a resize by a frame or two: it is drawn scaled to the area.
		sx, sy := float32(size.X)/float32(frame.size.X), float32(size.Y)/float32(frame.size.Y)
		s := min(sx, sy)
		t := op.Affine(f32.Affine2D{}.Scale(f32.Point{}, f32.Pt(s, s))).Push(gtx.Ops)
		frame.img.Add(gtx.Ops)
		paint.PaintOp{}.Add(gtx.Ops)
		t.Pop()
	}
	u.browserInput(gtx, p, session, scale, focused)
	defer clip.Rect{Max: size}.Push(gtx.Ops).Pop()
	event.Op(gtx.Ops, &p.tag)
}

// pageScale is the pane pixels a page's CSS pixel takes: the window's scale
// times the page zoom.
func (u *window) pageScale(gtx C) float32 { return gtx.Metric.PxPerDp * float32(u.browserZoom) }

// setBrowserZoom zooms every page pane to zoom and keeps it for the next
// start. The Appearance prefs hold it too: Settings applies its whole set on
// every change it makes.
func (u *window) setBrowserZoom(zoom float64) {
	if zoom == u.browserZoom {
		return
	}
	u.browserZoom, u.settings.look.prefs.browserZoom = zoom, zoom
	value := strconv.FormatFloat(zoom, 'f', -1, 64)
	go func() {
		if err := u.client.SetSetting(u.ctx, browserZoomKey, "", value); err != nil {
			log.Printf("browser: save the page zoom: %v", err)
		}
	}()
	u.win.Invalidate()
}

// syncBrowserView tells the backend the window's size, at the page zoom, and
// its own scale, when they changed: a page no pane shows lays out there
// instead of at Chrome's cramped 800x600, and a pane's browser relaunches on a
// move to a monitor of another density, never on a zoom.
func (u *window) syncBrowserView(gtx C) {
	scale := u.pageScale(gtx)
	size := gtx.Constraints.Max
	want := api.BrowserDefaultViewOptions{W: int(float32(size.X) / scale), H: int(float32(size.Y) / scale), Scale: float64(scale), Window: float64(gtx.Metric.PxPerDp)}
	if want.W <= 0 || want.H <= 0 || want == u.browserView {
		return
	}
	u.browserView = want
	u.browserViews.push(browserCall{resize: true, send: func(ctx context.Context) error { return u.client.SetBrowserDefaultView(ctx, want) }})
}

// holdsKeys is whether the page or one of the pane's fields has the keys.
func (p *browserPaneUI) holdsKeys(gtx C) bool {
	return gtx.Focused(&p.tag) || gtx.Focused(&p.url) || gtx.Focused(&p.notes.editor) || gtx.Focused(&p.notes.closing) || gtx.Focused(&p.dialog.field)
}

// browserInput passes the pane's pointer and keys to the page.
func (u *window) browserInput(gtx C, p *browserPaneUI, session string, scale float32, focused bool) {
	filters := append(gioterm.KeyFilters(&p.tag),
		pointer.Filter{Target: &p.tag, Kinds: pointer.Scroll | pointer.Press | pointer.Release | pointer.Drag | pointer.Move | pointer.Leave,
			ScrollX: pointer.ScrollRange{Min: -1 << 20, Max: 1 << 20}, ScrollY: pointer.ScrollRange{Min: -1 << 20, Max: 1 << 20}},
		key.Filter{Focus: &p.tag, Name: "V", Required: key.ModCommand},
		key.Filter{Focus: &p.tag, Name: "C", Required: key.ModCommand},
		key.Filter{Focus: &p.tag, Name: "X", Required: key.ModCommand},
		key.Filter{Focus: &p.tag, Name: "-", Required: key.ModShortcut, Optional: key.ModShift},
		key.Filter{Focus: &p.tag, Name: "=", Required: key.ModShortcut, Optional: key.ModShift},
		key.Filter{Focus: &p.tag, Name: "+", Required: key.ModShortcut, Optional: key.ModShift},
		key.Filter{Focus: &p.tag, Name: "0", Required: key.ModShortcut},
		key.Filter{Focus: &p.tag, Name: "X", Required: key.ModShortcut | key.ModShift},
		key.Filter{Focus: &p.tag, Name: "D", Required: key.ModShortcut | key.ModShift},
		key.Filter{Focus: &p.tag, Name: "Z", Required: key.ModShortcut},
		key.Filter{Focus: &p.tag, Name: key.NameReturn, Required: key.ModShortcut},
		key.Filter{Focus: &p.tag, Name: key.NameEnter, Required: key.ModShortcut},
		transfer.TargetFilter{Target: &p.tag, Type: "application/text"})
	if focused && u.terminalTakesKeys(gtx) && !p.holdsKeys(gtx) {
		gtx.Execute(key.FocusCmd{Tag: &p.tag})
	}
	writeCopied(gtx, p)
	for {
		ev, ok := gtx.Event(filters...)
		if !ok {
			return
		}
		switch e := ev.(type) {
		case key.EditEvent, key.CompositionEvent, key.SelectionEvent, key.FocusEvent:
			if text := p.composition.Update(e, &p.tag, gtx.Execute); text != "" {
				u.sendBrowser(session, "text", func(ctx context.Context) error { return u.client.For(session).BrowserText(ctx, session, text) })
			}
		case key.Event:
			if u.dialogPageKey(p, session, e) || u.notesKey(p, session, e) {
				continue
			}
			if zoom, ok := pageZoomChord(e, runtime.GOOS, u.browserZoom); ok {
				u.setBrowserZoom(zoom)
				continue
			}
			switch browserClipboardChord(e, runtime.GOOS) {
			case "paste":
				gtx.Execute(clipboard.ReadCmd{Tag: &p.tag})
				continue
			case "copy", "cut":
				// Read before the key reaches the page: a cut takes the
				// selection away. The queue keeps the two in order.
				u.copyPageSelection(p, session)
			}
			if k, ok := browserKey(session, e); ok {
				u.sendBrowser(session, "key", func(ctx context.Context) error { return u.client.For(k.ID).BrowserKey(ctx, k) })
			}
		case transfer.DataEvent:
			text, err := readTransfer(e)
			if err != nil {
				log.Printf("paste into the browser of %s: %v", session, err)
				break
			}
			u.sendBrowser(session, "paste", func(ctx context.Context) error { return u.client.For(session).BrowserText(ctx, session, text) })
		case pointer.Event:
			u.browserPointer(gtx, p, session, scale, e)
		}
	}
}

func (u *window) browserPointer(gtx C, p *browserPaneUI, session string, scale float32, e pointer.Event) {
	m := api.BrowserMouseOptions{ID: session, X: float64(e.Position.X / scale), Y: float64(e.Position.Y / scale), Modifiers: cdpModifiers(e.Modifiers)}
	if p.notes.picking && e.Kind != pointer.Scroll {
		u.notesPointer(gtx, p, session, m.X, m.Y, e)
		return
	}
	if p.notes.drawing && e.Kind != pointer.Scroll {
		u.sketchPointer(gtx, p, session, m.X, m.Y, e)
		return
	}
	if e.Kind == pointer.Scroll && len(p.notes.strokes) > 0 {
		// The strokes stand on what the pane shows: a page that scrolled
		// under them would leave them pointing at something else.
		return
	}
	if e.Kind == pointer.Scroll && (len(p.notes.list) > 0 || p.notes.open) {
		p.notes.nextLocate, p.notes.followUntil = time.Time{}, gtx.Now.Add(noteFollowFor)
	}
	if e.Kind == pointer.Scroll && p.notes.picking {
		// What the pointer outlined moved with the page: look again under it.
		p.notes.hover = api.BrowserElement{}
		defer u.probeElement(p, session, m.X, m.Y, false)
	}
	switch e.Kind {
	case pointer.Press:
		gtx.Execute(key.FocusCmd{Tag: &p.tag})
		u.layoutStage.focus = browserPaneOf(session)
		if gtx.Now.Sub(p.lastPress) < doubleClick {
			p.presses++
		} else {
			p.presses = 1
		}
		p.lastPress = gtx.Now
		p.held = browserButton(e.Buttons)
		m.Type, m.Button, m.Clicks = "press", p.held, p.presses
	case pointer.Release:
		m.Type, m.Button, m.Clicks = "release", p.held, p.presses
		p.held = ""
	case pointer.Move, pointer.Drag:
		m.Type, m.Button = "move", p.held
	case pointer.Scroll:
		m.Type, m.DX, m.DY = "wheel", float64(e.Scroll.X/scale), float64(e.Scroll.Y/scale)
	default:
		return
	}
	u.browserPane(session).queue.push(browserCall{mouse: &m, send: func(ctx context.Context) error { return u.client.For(m.ID).BrowserMouse(ctx, m) }})
}

// settleBrowserPanes stops the frames of every page pane that was on screen
// last frame and is not on this one, after the frame laid everything out.
// A pane that left with its browser has nothing to stop.
func (u *window) settleBrowserPanes() {
	for session, p := range u.browserPanes {
		gone := p.wasOnScreen && !p.onScreen
		p.wasOnScreen, p.onScreen = p.onScreen, false
		if gone && p.native != nil {
			u.putNativePageAway(session, p)
		}
		if !gone || p.view.ID == "" {
			continue
		}
		p.view = api.BrowserViewOptions{}
		if st, ok := u.model.browserState(session); !ok || !st.Open {
			continue
		}
		u.sendBrowser(session, "detach", func(ctx context.Context) error { return u.client.For(session).DetachBrowser(ctx, session) })
	}
}

// displayURL is the page's URL as the address field shows it while it is
// edited: about:blank as an empty field.
func displayURL(raw string) string {
	if raw == "about:blank" {
		return ""
	}
	return raw
}

// shortURL is a web page's host and path, no scheme, query or fragment, as
// the address field shows it at rest; any other address shows whole.
func shortURL(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || u.Scheme != "http" && u.Scheme != "https" {
		return displayURL(raw)
	}
	return u.Host + strings.TrimSuffix(u.EscapedPath(), "/")
}

// typedURL is what the address field's text loads (api.TypedURL, which the
// new-tab page's own field loads by too).
func typedURL(text string) string { return api.TypedURL(text) }

// agentLook is how session's agent cursor is drawn: in its card color, or the
// theme's primary for a card without one, with the icon of the provider that
// runs in it; busy is whether the agent's turn is running.
func (u *window) agentLook(session string) (tint color.NRGBA, icon *icons.Icon, busy bool) {
	tint = u.theme.Primary
	sv, ok := u.model.sessionViewOf(session)
	if !ok {
		return tint, providerIcon(""), false
	}
	if c, tinted := cardColors[sv.Color]; tinted {
		tint = c
	}
	kind := sv.Kind
	if sv.agent != "" {
		kind = sv.agent
	}
	return tint, providerIcon(kind), sv.status == statusBusy
}

// toolbarFlash is how long a toolbar button the agent's cursor pressed stays
// lit, as a click's would.
const toolbarFlash = 220 * time.Millisecond

// typingStep and typingMost pace the address the agent's cursor types into
// the field: a key every typingStep, the whole address within typingMost.
const (
	typingStep = 28 * time.Millisecond
	typingMost = 700 * time.Millisecond
)

// playAgentCursor takes the agent's new actions and starts the next one, at
// its point of the page under the header and toolbar, on the toolbar, or on
// the dialog's card.
func (u *window) playAgentCursor(gtx C, p *browserPaneUI, marks []browserMark, head, bar int, card image.Rectangle) {
	p.cursor.take(marks)
	scale := u.pageScale(gtx)
	place := func(m browserMark) f32.Point {
		if toolbarActions[m.action] {
			return toolbarPoint(gtx, m.action, head, bar)
		}
		if headerActions[m.action] {
			return tabPoint(gtx, p, m, head)
		}
		if dialogActions[m.action] {
			return p.dialog.point(m.action, gtx.Constraints.Max.X, head+bar)
		}
		return pagePoint(*m.x, *m.y, scale, card)
	}
	m, started := p.cursor.advance(gtx.Now, place)
	if !started {
		return
	}
	landed := p.cursor.landing()
	switch m.action {
	case "navigate":
		p.typing = agentPress{what: displayURL(m.url), at: landed}
	case "back", "forward", "reload", "accept", "dismiss":
		p.flash = agentPress{what: m.action, at: landed}
	case "tab-new":
		p.flash = agentPress{what: "tab:new", at: landed}
	case "tab-select":
		p.flash = agentPress{what: "tab:" + m.tab, at: landed}
	case "tab-close":
		p.flash = agentPress{what: "tab:close " + m.tab, at: landed}
	}
}

// pagePoint is the pane point of the page's CSS point x,y, the page drawn in
// page, kept inside it: an action reported outside the viewport would carry
// the cursor off the pane.
func pagePoint(x, y float64, scale float32, page image.Rectangle) f32.Point {
	px := min(max(float32(x)*scale+float32(page.Min.X), float32(page.Min.X)), float32(page.Max.X-1))
	py := min(max(float32(y)*scale+float32(page.Min.Y), float32(page.Min.Y)), float32(page.Max.Y-1))
	return f32.Pt(px, py)
}

// toolbarPoint is where on the toolbar the cursor plays action: the middle of
// its button, or into the address field. It follows browserToolbar's layout:
// an inset, then back, forward and reload of one iconAction side each, a gap,
// and the field.
func toolbarPoint(gtx C, action string, head, bar int) f32.Point {
	inset, side, gap := gtx.Dp(ui.Space(1.5)), gtx.Dp(ui.Space(6)), gtx.Dp(ui.Space(1.5))
	y := float32(head + bar/2)
	slot := map[string]int{"back": 0, "forward": 1, "reload": 2}
	if i, ok := slot[action]; ok {
		return f32.Pt(float32(inset+side*i+side/2), y)
	}
	return f32.Pt(float32(inset+3*side+gap+gtx.Dp(ui.Space(10))), y)
}

// paintAgentCursor draws the agent's cursor over the whole pane.
func (u *window) paintAgentCursor(gtx C, p *browserPaneUI, session string, card image.Rectangle) {
	if !p.cursor.shown {
		return
	}
	tint, icon, busy := u.agentLook(session)
	p.cursor.observe(gtx.Now, busy)
	if p.native != nil {
		p.pageCursor = pageCursorOf(gtx, &p.cursor, tint, u.theme.PrimaryForeground, icon, card, u.pageScale(gtx))
	}
	u.drawAgentCursor(gtx, &p.cursor, tint, u.theme.PrimaryForeground, icon)
}

// flashing reports whether the agent's cursor lit the toolbar or dialog
// button for action at now.
func (p *browserPaneUI) flashing(gtx C, action string) bool {
	if p.flash.what != action || gtx.Now.Before(p.flash.at) {
		return false
	}
	end := p.flash.at.Add(toolbarFlash)
	if gtx.Now.Before(end) {
		gtx.Execute(op.InvalidateCmd{At: end})
		return true
	}
	return false
}

// typed is the part of the agent's address shown in the field at now, and
// whether the typing still runs; it waits for the cursor to land.
func (p *browserPaneUI) typed(gtx C) (string, bool) {
	t := p.typing
	if t.what == "" {
		return "", false
	}
	runes := []rune(t.what)
	step := min(typingStep, typingMost/time.Duration(max(len(runes), 1)))
	if gtx.Now.Before(t.at) {
		gtx.Execute(op.InvalidateCmd{})
		return "", true
	}
	n := int(gtx.Now.Sub(t.at)/step) + 1
	if n >= len(runes) {
		p.typing = agentPress{}
		return t.what, false
	}
	gtx.Execute(op.InvalidateCmd{})
	return string(runes[:n]), true
}
