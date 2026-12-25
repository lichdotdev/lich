package main

import (
	"image"
	"image/color"
	"slices"
	"sync"
	"time"

	"gioui.org/f32"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
	"github.com/lichdotdev/lich/native/ui/icons"
)

// railDragDistance is ui.Sortable's: a shorter press stays a click.
var railDragDistance = unit.Dp(5)

// railDwell is how long a drag rests on the ⋯ before its menu opens, so that
// passing over it opens nothing.
const railDwell = 400 * time.Millisecond

// railScreen is a screen of the rail, on it or in its menu.
type railScreen struct {
	id, name string
	railEntry
	// alert is the dot it shows in the menu, zero for none.
	alert color.NRGBA
	open  func(act *topbarAction)
}

type railSpot struct {
	id  string
	box image.Rectangle
}

type railPress struct {
	id   string
	pid  pointer.ID
	at   f32.Point // in the window
	hold f32.Point // within the pressed item
}

type railDrag struct {
	preview railLayout
	at      f32.Point // in the window
	// over is when the drag came to rest on the ⋯, zero while it is elsewhere,
	// and opened that the menu is up because of it.
	over   time.Time
	opened bool
}

// railArrange is the app rail's arrangement and everything that changes it.
type railArrange struct {
	layout railLayout
	// save writes the arrangement; nil keeps it in this window only.
	save          func(railLayout)
	mu, writing   sync.Mutex
	pending       railLayout
	clicks        map[string]*ui.Clickable
	moreClick     ui.Clickable
	tag, menuTag  struct{ _ byte }
	panel         ui.DropdownPanelState
	context       ui.MenuState
	contextFor    string // the screen the right-click menu is of, "" for none
	contextHidden bool   // the menu is the hidden list alone
	contextAt     image.Point
	highlight     int
	reveal        bool // bring the highlighted row into the menu's view
	list          widget.List
	scroll        int // how far the menu's rows are scrolled
	hovered       string
	queued        []key.Name
	cancel        bool
	dropped       bool // a drag ended on the last frame
	press         railPress
	drag          *railDrag

	// What the last frame drew, in the rail's own coordinates: rows are the
	// menu's screens in order.
	spots             []railSpot
	more, menuBox     image.Rectangle
	size              image.Point
	topEnd, footStart int
	rows              []string
	ext               []string
	slots             int // how many buttons the height holds
}

func (a *railArrange) current() railLayout {
	if a.drag != nil {
		return a.drag.preview
	}
	return a.layout
}

func (a *railArrange) dragging(id string) bool { return a.drag != nil && a.press.id == id }

// commit takes next as the arrangement and writes it.
func (a *railArrange) commit(gtx C, next railLayout) {
	a.layout = next
	gtx.Execute(op.InvalidateCmd{})
	if a.save == nil {
		return
	}
	a.mu.Lock()
	a.pending = next
	a.mu.Unlock()
	// One writer at a time, each writing the latest, so a slow call cannot
	// leave an older order stored.
	go func() {
		a.writing.Lock()
		defer a.writing.Unlock()
		a.mu.Lock()
		latest := a.pending
		a.mu.Unlock()
		a.save(latest)
	}()
}

// startRail reads the saved arrangement and writes back what changes it.
func (u *window) startRail() error {
	l, err := loadRailLayout(u.ctx, u.client)
	if err != nil {
		return err
	}
	u.topbar.arrange.layout = l
	u.topbar.arrange.save = func(l railLayout) {
		if err := saveRailLayout(u.ctx, u.client, l); err != nil {
			u.toaster.Show(ui.Toast{Variant: ui.ToastError, Title: i18n.T("tabs.rail.saveFailed", i18n.Args{"error": backend.ErrorText(err)})})
		}
	}
	return nil
}

// keys reads what the drag and the open menu take from the keyboard, ahead of
// the content, which would have Escape and the arrows first.
func (a *railArrange) keys(gtx C) {
	if a.drag != nil {
		for {
			ev, ok := gtx.Event(key.Filter{Name: key.NameEscape})
			if !ok {
				return
			}
			if ke, ok := ev.(key.Event); ok && ke.State == key.Press {
				a.cancel = true
			}
		}
	}
	if !a.panel.Opened() || a.context.Opened() {
		return
	}
	tag := a.panel.FocusTag()
	// Only while the menu has the focus: a field or a dialog over it keeps its keys.
	filters := []event.Filter{key.Filter{Focus: tag, Name: key.NameF10, Required: key.ModShift}}
	for _, name := range []key.Name{key.NameUpArrow, key.NameDownArrow, key.NameHome, key.NameEnd,
		key.NameReturn, key.NameEnter, key.NameSpace, key.NameRightArrow} {
		filters = append(filters, key.Filter{Focus: tag, Name: name})
	}
	for {
		ev, ok := gtx.Event(filters...)
		if !ok {
			return
		}
		if ke, ok := ev.(key.Event); ok && ke.State == key.Press {
			a.queued = append(a.queued, ke.Name)
			gtx.Execute(op.InvalidateCmd{})
		}
	}
}

func (t *topbar) railClick(id string) *ui.Clickable {
	switch id {
	case railBell:
		return &t.bell.trigger
	case railGuides:
		return &t.menuOpen
	}
	a := &t.arrange
	if a.clicks == nil {
		a.clicks = map[string]*ui.Clickable{}
	}
	return clickableOf(a.clicks, id)
}

// railScreens is every screen there is now, and the extensions' ids in order.
func (t *topbar) railScreens(on *ui.Theme, f topbarFrame) (map[string]railScreen, []string) {
	items := map[string]railScreen{}
	add := func(it railScreen) {
		if it.alert.A == 0 {
			it.alert = it.dot
		}
		items[it.id] = it
	}
	screen := func(id, name string, icon icons.Glyph, open bool, asked func(*topbarAction)) railScreen {
		return railScreen{id: id, name: name, icon: icon, hint: name, on: open, open: asked}
	}
	list := func(id, name string, icon *icons.Icon, open, waits, news bool, asked func(*topbarAction)) {
		s := screen(id, name, icon, open, asked)
		s.news, s.bare = news, f.peeks
		if waits {
			s.dot = on.ToneWait
		}
		add(s)
	}
	list(railSessions, i18n.T("tabs.rail.sessions"), icRailSessions, f.agents && !f.bots, f.sessionsWait, f.sessionsNews, func(a *topbarAction) { a.sessions = true })
	list(railBots, i18n.T("tabs.rail.bots"), icBot, f.agents && f.bots, f.botsWait, f.botsNews, func(a *topbarAction) { a.bots = true })
	pulls := i18n.T(forgeKey(f.forge, "tabs.projectTabs.pullRequests", "tabs.projectTabs.mergeRequests"))
	add(screen(railPulls, pulls, icRailPulls, f.pulls, func(a *topbarAction) { a.pulls = true }))
	if f.project {
		s := screen(railServices, i18n.T("sidebar.services.title"), icRailServer, f.servicesOpen, func(a *topbarAction) { a.services = true })
		s.hint = servicesHint(f.services)
		if f.services.failed > 0 || f.services.up > 0 {
			s.ink = servicesInk(on, f.services)
		}
		if f.services.failed > 0 {
			s.alert = on.Destructive
		}
		add(s)
	}
	add(screen(railUsage, i18n.T("usage.title"), icRailUsage, f.usage, func(a *topbarAction) { a.usage = true }))
	bell := screen(railBell, i18n.T("tabs.notificationsButton.title"), icBell, false, nil)
	if len(f.pending) > 0 {
		bell.dot = on.ToneWait
	}
	add(bell)
	extensions := screen(railExtensions, i18n.T("settings.market.title"), icRailMarket, f.extensionsOpen, func(a *topbarAction) { a.extensions = true })
	if f.marketUpdates {
		extensions.dot = on.Destructive
	}
	add(extensions)
	add(screen(railGuides, i18n.T("tabs.mainMenu.guides"), icWelcome, false, nil))
	add(screen(railSettings, i18n.T("tabs.projectTabs.settings"), icSettings, f.settings, func(a *topbarAction) { a.settings = true }))
	var ext []string
	for _, e := range extensionScreens(on, f) {
		add(e)
		ext = append(ext, e.id)
	}
	return items, ext
}

// extensionScreens is a screen per extension surface, in the extensions' order.
func extensionScreens(on *ui.Theme, f topbarFrame) []railScreen {
	var out []railScreen
	for _, b := range surfaceButtons(f.extensions) {
		id := extensionItemID(b.key)
		e := railScreen{id: id, name: b.title, icon: surfaceGlyph(b.icon), hint: b.title, on: f.extension == b.key,
			open: func(a *topbarAction) { a.extension = b.key }}
		if img := f.surfaceImages[b.key]; img != nil {
			e.icon = img
		}
		e.key = id
		e.dot, _ = surfaceDot(on, b.status)
		out = append(out, e)
	}
	return out
}

// tourPin is the screen the guided tour points at, which stays on the rail
// however it was arranged.
func (t *topbar) tourPin() string {
	if t.tour == nil || !t.tour.Active() {
		return ""
	}
	switch t.tour.Steps[t.tour.Index()].Anchor {
	case tourPullsButton:
		return railPulls
	case tourMenu:
		return railGuides
	}
	return ""
}

func (t *topbar) railKeeps(items map[string]railScreen, pin string) func(string) bool {
	l := t.arrange.current()
	return func(id string) bool {
		_, here := items[id]
		return here && (!l.isHidden(id) || id == pin)
	}
}

// railHiddenScreens is what Hidden items lists.
func (t *topbar) railHiddenScreens(items map[string]railScreen) []railScreen {
	var out []railScreen
	for _, id := range t.arrange.layout.Hidden {
		if it, ok := items[id]; ok {
			out = append(out, it)
		}
	}
	return out
}

// railInput reads the rail's clicks, presses and keys, on what the last frame
// drew.
func (t *topbar) railInput(gtx C, items map[string]railScreen, ext []string, act *topbarAction) {
	a := &t.arrange
	// A drag that pressed, moved and was let go in one frame had the bell or
	// Guides open on that press, after the drop.
	if a.dropped {
		a.dropped = false
		t.closeRailPopups()
	}
	for id, it := range items {
		click := t.railClick(id)
		for {
			ev, ok := gtx.Event(key.Filter{Focus: &click.Clickable, Name: key.NameF10, Required: key.ModShift})
			if !ok {
				break
			}
			if ke, ok := ev.(key.Event); ok && ke.State == key.Press {
				t.railContextAt(gtx, items, id)
			}
		}
		// The bell and the guides open their own popups on the press.
		if it.open != nil && click.Clicked(gtx) {
			it.open(act)
		}
	}
	if a.moreClick.Clicked(gtx) && !a.panel.Opened() {
		a.panel.OpenFromKeys()
	}
	t.railPointer(gtx, items, ext)
	for _, name := range a.queued {
		t.railMenuKey(gtx, name, items, act)
	}
	a.queued = a.queued[:0]
}

// railContextAt opens the right-click menu of id beside where it stands.
func (t *topbar) railContextAt(gtx C, items map[string]railScreen, id string) {
	a := &t.arrange
	origin, _ := gtx.Source.Origin(&a.tag)
	for _, s := range a.spots {
		if s.id == id {
			t.openRailContext(items, id, origin.Round().Add(image.Pt(s.box.Max.X, s.box.Min.Y)))
		}
	}
}

// openRailContext opens the right-click menu at a point of the window, of the
// screen id, or of the empty rail for "".
func (t *topbar) openRailContext(items map[string]railScreen, id string, at image.Point) {
	a := &t.arrange
	if id == "" && len(t.railHiddenScreens(items)) == 0 {
		return
	}
	a.contextFor, a.contextHidden, a.contextAt = id, false, at
	a.context.OpenAt(at)
}

// openRailHidden opens the hidden list beside the menu's last row.
func (t *topbar) openRailHidden(gtx C) {
	a := &t.arrange
	origin, _ := gtx.Source.Origin(&a.menuTag)
	at := origin.Round().Add(image.Pt(a.menuBox.Max.X, a.menuBox.Max.Y-gtx.Dp(railRowHeight)))
	a.contextFor, a.contextHidden, a.contextAt = "", true, at
	a.context.OpenAt(at)
}

// railPointer follows the presses on the rail and on its menu: the right-click
// and the drag.
func (t *topbar) railPointer(gtx C, items map[string]railScreen, ext []string) {
	a := &t.arrange
	drop := false
	for _, src := range []struct {
		tag  event.Tag
		menu bool
	}{{&a.tag, false}, {&a.menuTag, true}} {
		for {
			ev, ok := gtx.Event(pointer.Filter{Target: src.tag, Kinds: pointer.Press | pointer.Drag | pointer.Release | pointer.Cancel})
			if !ok {
				break
			}
			e, ok := ev.(pointer.Event)
			if !ok {
				continue
			}
			origin, _ := gtx.Source.Origin(src.tag)
			at := origin.Add(e.Position)
			switch {
			case e.Kind == pointer.Press:
				t.railPressed(gtx, items, src.tag, src.menu, e, at)
			case e.PointerID != a.press.pid || a.press.id == "":
			case e.Kind == pointer.Drag:
				a.moved(gtx, src.tag, at)
			case e.Kind == pointer.Release:
				// Another button's release leaves the drag in the hand.
				if e.Buttons.Contain(pointer.ButtonPrimary) {
					break
				}
				if a.drag != nil {
					a.drag.at, drop = at, true
				} else {
					a.press = railPress{}
				}
			case e.Kind == pointer.Cancel:
				a.cancel = a.drag != nil
			}
		}
	}
	if a.drag == nil {
		a.cancel = false
		return
	}
	if !a.cancel {
		t.railDragOver(gtx, ext)
	}
	if drop || a.cancel {
		a.drop(gtx, drop && !a.cancel, t.railKeeps(items, t.tourPin()))
	}
}

func (t *topbar) railPressed(gtx C, items map[string]railScreen, tag event.Tag, menu bool, e pointer.Event, at f32.Point) {
	a := &t.arrange
	id, box := a.under(gtx, e.Position.Round(), menu)
	switch {
	case e.Buttons.Contain(pointer.ButtonSecondary) && a.drag == nil:
		t.openRailContext(items, id, at.Round())
	case e.Buttons.Contain(pointer.ButtonPrimary) && id != "" && a.drag == nil:
		a.press = railPress{id: id, pid: e.PointerID, at: at, hold: e.Position.Sub(layout.FPt(box.Min))}
	}
}

// under is the screen at p, of the rail or of the menu, and its box.
func (a *railArrange) under(gtx C, p image.Point, menu bool) (string, image.Rectangle) {
	if menu {
		row := gtx.Dp(railRowHeight)
		if i := (p.Y + a.scroll) / row; p.In(a.menuBox) && i < len(a.rows) {
			return a.rows[i], image.Rect(0, i*row-a.scroll, a.menuBox.Max.X, (i+1)*row-a.scroll)
		}
		return "", image.Rectangle{}
	}
	for _, s := range a.spots {
		if p.In(s.box) {
			return s.id, s.box
		}
	}
	return "", image.Rectangle{}
}

// moved turns a press that travelled far enough into a drag.
func (a *railArrange) moved(gtx C, tag event.Tag, at f32.Point) {
	if a.drag == nil {
		d := at.Sub(a.press.at)
		if far := float32(gtx.Dp(railDragDistance)); d.X*d.X+d.Y*d.Y < far*far {
			return
		}
		a.drag = &railDrag{preview: a.layout}
		// Takes the pointer from the button, which then counts no click.
		gtx.Execute(pointer.GrabCmd{Tag: tag, ID: a.press.pid})
	}
	a.drag.at = at
}

// railDragOver moves the dragged screen to where the pointer is, on the last
// frame's drawing, and opens the menu under a drag resting on the ⋯.
func (t *topbar) railDragOver(gtx C, ext []string) {
	// The press on the bell or on Guides opened it; a drag is no click.
	t.closeRailPopups()
	a := &t.arrange
	d, id := a.drag, a.press.id
	before := d.preview
	// A frame more only where the preview moved, or a still pointer would
	// keep the window drawing.
	defer func() {
		if !slices.Equal(before.Top, d.preview.Top) || !slices.Equal(before.Foot, d.preview.Foot) {
			gtx.Execute(op.InvalidateCmd{})
		}
	}()
	if row, ok := a.menuRowOf(gtx, d.at); ok {
		if a.rows[row] != id {
			d.preview = d.preview.take(ext, id, a.rows[row])
		}
		return
	}
	p, ok := a.onRail(gtx, d.at)
	if !ok {
		d.over = time.Time{}
		return
	}
	if p.In(a.more) {
		if d.over.IsZero() {
			d.over = gtx.Now
		}
		switch {
		case a.panel.Opened():
		case gtx.Now.Sub(d.over) >= railDwell:
			a.panel.OpenFromKeys()
			d.opened = true
			gtx.Execute(op.InvalidateCmd{})
		default:
			gtx.Execute(op.InvalidateCmd{At: d.over.Add(railDwell)})
		}
		return
	}
	d.over = time.Time{}
	for _, s := range a.spots {
		if p.Y >= s.box.Min.Y && p.Y < s.box.Max.Y {
			if s.id != id {
				d.preview = d.preview.take(ext, id, s.id)
			}
			return
		}
	}
	d.preview = a.betweenGroups(d.preview, ext, id, p.Y)
}

func (t *topbar) closeRailPopups() {
	t.bell.popover.Close()
	t.menu = ui.MenuState{}
}

// betweenGroups moves id for a drag at height y in the room between the groups,
// which is the end of the top or the start of the foot, whichever is nearer. A
// rail with a ⋯ has no such room.
func (a *railArrange) betweenGroups(l railLayout, ext []string, id string, y int) railLayout {
	if len(a.rows) > 0 || y < a.topEnd || y >= a.footStart {
		return l
	}
	toFoot := y >= (a.topEnd+a.footStart)/2
	before := ""
	if toFoot {
		for _, s := range a.spots {
			if s.box.Min.Y >= a.footStart && s.id != id {
				before = s.id
				break
			}
		}
	}
	return l.move(ext, id, toFoot, before)
}

// onRail is at in the rail's coordinates, and whether it is over the rail.
func (a *railArrange) onRail(gtx C, at f32.Point) (image.Point, bool) {
	origin, _ := gtx.Source.Origin(&a.tag)
	p := at.Sub(origin).Round()
	return p, p.In(image.Rectangle{Max: a.size})
}

// menuRowOf is the menu's row under at, the menu being open.
func (a *railArrange) menuRowOf(gtx C, at f32.Point) (int, bool) {
	origin, found := gtx.Source.Origin(&a.menuTag)
	if !found || !a.panel.Opened() {
		return 0, false
	}
	p := at.Sub(origin).Round()
	i := (p.Y + a.scroll) / gtx.Dp(railRowHeight)
	return i, p.In(a.menuBox) && i < len(a.rows)
}

// drop ends the drag: kept when let go over the rail or its menu.
func (a *railArrange) drop(gtx C, let bool, shown func(string) bool) {
	d, id := a.drag, a.press.id
	p, rail := a.onRail(gtx, d.at)
	_, menu := a.menuRowOf(gtx, d.at)
	if let && (rail || menu) {
		// Let go on the ⋯, it goes into the menu, at its head.
		if rail && p.In(a.more) && !slices.Contains(a.rows, id) {
			d.preview = a.intoMenu(d.preview, id, shown)
		}
		a.commit(gtx, d.preview)
	}
	if d.opened {
		a.panel.Close()
	}
	a.drag, a.press, a.cancel = nil, railPress{}, false
	a.dropped = true
	gtx.Execute(op.InvalidateCmd{})
}

// intoMenu moves id to the head of the menu: after the last of the top the
// rail still shows without it, the ⋯ and the foot keeping their slots.
func (a *railArrange) intoMenu(l railLayout, id string, shown func(string) bool) railLayout {
	top, foot := l.shown(a.ext, func(other string) bool { return other != id && shown(other) })
	n := max(a.slots-1, 0)
	before := ""
	if at := n - min(len(foot), n); at < len(top) {
		before = top[at]
	}
	return l.move(a.ext, id, false, before)
}
