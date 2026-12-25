package main

import (
	"cmp"
	"image"
	"image/color"
	"slices"
	"strconv"
	"strings"

	"gioui.org/f32"
	"gioui.org/font"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
	"github.com/lichdotdev/lich/native/ui/icons"
)

// recentLimit is OpenProjectMenu's MENU_LIMIT: what fits above the picker
// entry without turning the menu into a second project list.
const recentLimit = 5

const openRowIcon unit.Dp = 14

// menuWidth is the menu's with projects to search, menuPlainWidth without.
var menuWidth, menuPlainWidth = ui.Space(90), ui.Space(60)

var (
	icFolderPlain = icons.Lucide("folder")
	icFolderGone  = icons.Lucide("folder-x")
	icFolderOpen  = icons.Lucide("folder-open")
)

type openKind int

const (
	openRecent openKind = iota
	openFolder
	openOnServer
	openAddServer
)

// openItem is one row Enter or a click can choose.
type openItem struct {
	kind    openKind
	project backend.RecentProject
	server  string
}

func (i openItem) key() string { return strconv.Itoa(int(i.kind)) + ":" + i.project.ID + i.server }

// openMenu is OpenProjectMenu: a search over the closed projects, the newest
// five while it is empty, then the ways to open a folder.
type openMenu struct {
	popover ui.DropdownPanelState
	plus    ui.Clickable
	field   widget.Editor
	list    widget.List
	clicks  map[string]*ui.Clickable
	tips    map[string]*ui.Tooltip
	addTip  ui.Tooltip

	// closed is the window's store of closed projects, shared with the
	// command palette; remotes its store of servers.
	closed  *closedProjects
	remotes *serverStore
	// shotOpen opens the menu on the next frame, for -servers-shot.
	shotOpen bool

	settle settler
	// found is what the search shows and foundTerm what it answers for, held
	// while the next term's answer is on its way.
	found        []backend.RecentProject
	foundMissing map[string]bool
	foundTerm    string

	// items are the rows the last frame drew: a key acts on what is on screen,
	// never on an answer not drawn yet. lit is the one the arrows or the
	// pointer chose, "" while neither has, which leaves the first project lit.
	items      []openItem
	lit        string
	searchable bool
	// pointer hears the pointer move over the panel, and pointerAt is where it
	// last did: a row the list brought under a resting pointer lights nothing.
	pointer   struct{ _ byte }
	pointerAt f32.Point
	// byKeys is that the keyboard opened the menu from "+", which gets the
	// focus back when the menu is dismissed.
	byKeys bool
	// focused is that the field took the keyboard since the menu opened: once,
	// so Tab still walks the rows.
	focused bool
}

// openView is what a frame of the menu draws.
type openView struct {
	rows    []backend.RecentProject
	missing map[string]bool
	servers []backend.Server
	// searchable is whether there is any recent project to search.
	searchable bool
	noMatch    bool
}

// snapshot is the menu's page of the closed projects and which of their
// directories are gone.
func (o *openMenu) snapshot() ([]backend.RecentProject, map[string]bool) {
	if o.closed == nil {
		return nil, nil
	}
	answer := o.closed.read("")
	return answer.rows[:min(len(answer.rows), recentLimit)], answer.missing
}

func (o *openMenu) savedServers() []backend.Server {
	if o.remotes == nil {
		return nil
	}
	return o.remotes.all()
}

func (o *openMenu) typed() string { return strings.TrimSpace(o.field.Text()) }

// view settles the search and answers what to draw, keeping lit on its row
// while the list moves under it.
func (o *openMenu) view(gtx C) openView {
	recents, missing := o.snapshot()
	v := openView{rows: recents, missing: missing, servers: o.savedServers(), searchable: len(recents) > 0}
	term, next := o.settle.at(o.typed(), gtx.Now)
	if !next.IsZero() {
		gtx.Execute(op.InvalidateCmd{At: next})
	}
	o.search(term)
	if o.foundTerm != "" {
		v.rows, v.missing, v.noMatch = o.found, o.foundMissing, len(o.found) == 0
	}
	o.searchable = v.searchable
	o.items = openItems(v)
	if o.index(o.lit) < 0 {
		o.lit = ""
	}
	return v
}

func (o *openMenu) index(k string) int {
	return slices.IndexFunc(o.items, func(i openItem) bool { return i.key() == k })
}

// litKey is the row Enter opens.
func (o *openMenu) litKey() string {
	if o.lit == "" && len(o.items) > 0 && o.items[0].kind == openRecent {
		return o.items[0].key()
	}
	return o.lit
}

// search moves found on to term once its answer landed, or has rows of this
// computer's to show while a server has yet to answer.
func (o *openMenu) search(term string) {
	if term == "" {
		if o.foundTerm != "" {
			o.reset()
		}
		return
	}
	a := o.closed.read(term)
	if len(a.rows) == 0 && !a.landed {
		return
	}
	if term != o.foundTerm {
		o.reset()
	}
	found := slices.Clone(a.rows)
	slices.SortStableFunc(found, func(x, y backend.RecentProject) int {
		return cmp.Compare(foundRank(x.Name, term, a.missing[x.Path]), foundRank(y.Name, term, a.missing[y.Path]))
	})
	o.found, o.foundMissing, o.foundTerm = found, a.missing, term
}

// foundRank is where a match stands in the search: a name starting with the
// term, then a name holding its words, then a match in the path alone, and
// last a folder that is gone.
func foundRank(name, term string, gone bool) int {
	if gone {
		return 3
	}
	name, term = asciiLower(name), asciiLower(term)
	if strings.HasPrefix(name, term) {
		return 0
	}
	for word := range strings.FieldsSeq(term) {
		if !strings.Contains(name, word) {
			return 2
		}
	}
	return 1
}

// asciiLower folds case as the store's LIKE does: ASCII letters alone.
func asciiLower(s string) string {
	return strings.Map(func(r rune) rune {
		if 'A' <= r && r <= 'Z' {
			return r + 'a' - 'A'
		}
		return r
	}, s)
}

// reset drops the search's answer and puts lit and the scroll back on top.
func (o *openMenu) reset() {
	o.found, o.foundMissing, o.foundTerm, o.lit = nil, nil, "", ""
	o.list.ScrollTo(0)
}

func openItems(v openView) []openItem {
	var items []openItem
	for _, r := range v.rows {
		items = append(items, openItem{kind: openRecent, project: r})
	}
	items = append(items, openItem{kind: openFolder})
	for _, s := range v.servers {
		items = append(items, openItem{kind: openOnServer, server: s.ID})
	}
	if serversOff == "" {
		items = append(items, openItem{kind: openAddServer})
	}
	return items
}

// openButton is the "+" right after the last tab, where the tour opens a
// project.
func (t *topbar) openButton(gtx C, th *ui.Theme, act *topbarAction) D {
	return t.tour.Anchor(gtx, tourOpen, func(gtx C) D { return t.openButtonFace(gtx, th, act) })
}

func (t *topbar) openButtonFace(gtx C, th *ui.Theme, act *topbarAction) D {
	t.openForShot(gtx)
	o := &t.open
	if !o.popover.Opened() {
		if o.byKeys {
			gtx.Execute(key.FocusCmd{Tag: &o.plus.Clickable})
			o.byKeys = false
		}
		if o.field.Len() > 0 || o.foundTerm != "" {
			o.field.SetText("")
			o.settle = settler{}
			o.reset()
		}
		o.lit, o.focused = "", false
	}
	o.handle(gtx, act)
	// gio focuses a clickable by the keyboard alone, so a focused "+" that was
	// clicked was pressed with Enter or Space, which the panel does not hear.
	if o.plus.Clicked(gtx) && o.plus.Focused(gtx) && !o.popover.Opened() {
		o.popover.OpenFromKeys()
		o.byKeys = true
	}
	v := o.view(gtx)
	tip := th.Tooltip(t.root, t.hint("open"), i18n.T("tabs.openProjectMenu.open"))
	tip.Side = ui.SideBottom
	width := menuWidth
	if !v.searchable {
		width = menuPlainWidth
	}
	pop := th.DropdownPanel(t.root, &o.popover, width, func(gtx C, th *ui.Theme) D { return o.content(gtx, th, t.root, v) })
	return tip.Layout(gtx, func(gtx C) D {
		return pop.Layout(gtx, func(gtx C) D { return th.BarIconButton(&o.plus, icPlus, o.popover.Opened()).Layout(gtx) })
	})
}

// handle does what the keys and the pointer asked of the rows drawn last.
func (o *openMenu) handle(gtx C, act *topbarAction) {
	moved := o.pointerMoved(gtx)
	for _, it := range o.items {
		k := it.key()
		click := o.click(k)
		if click.Clicked(gtx) {
			o.choose(it, act)
		}
		if moved && click.Hovered() {
			o.lit = k
		}
	}
	if o.popover.Opened() {
		o.keys(gtx, act)
	}
}

func (o *openMenu) pointerMoved(gtx C) (moved bool) {
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: &o.pointer, Kinds: pointer.Move})
		if !ok {
			return moved
		}
		if e, ok := ev.(pointer.Event); ok && e.Position != o.pointerAt {
			o.pointerAt, moved = e.Position, true
		}
	}
}

// keys moves lit with the arrows and chooses it with Enter. The field holds
// the keys where there is one, else the panel.
func (o *openMenu) keys(gtx C, act *topbarAction) {
	focus := o.popover.FocusTag()
	names := []key.Name{key.NameUpArrow, key.NameDownArrow}
	if o.searchable {
		focus = &o.field
	} else {
		names = append(names, key.NameReturn, key.NameEnter)
	}
	filters := make([]event.Filter, len(names))
	for i, name := range names {
		filters[i] = key.Filter{Focus: focus, Name: name}
	}
	for {
		ev, ok := gtx.Event(filters...)
		if !ok {
			break
		}
		e, isKey := ev.(key.Event)
		if !isKey || e.State != key.Press {
			continue
		}
		at, n := o.index(o.litKey()), len(o.items)
		switch e.Name {
		case key.NameDownArrow:
			o.light((at + 1) % n)
		case key.NameUpArrow:
			if at <= 0 {
				at = n
			}
			o.light(at - 1)
		default:
			o.enter(act)
		}
	}
	if !o.searchable {
		return
	}
	// The field's own Enter, which comes after the letters typed before it: a
	// key read apart from them would pass letters landed in the same frame.
	for {
		ev, ok := o.field.Update(gtx)
		if !ok {
			return
		}
		if _, ok := ev.(widget.SubmitEvent); ok {
			o.enter(act)
		}
	}
}

// enter chooses the lit row, a project only once the list answers what is
// typed: a row lit under another term is not what was asked for.
func (o *openMenu) enter(act *topbarAction) {
	at := o.index(o.litKey())
	if at >= 0 && (o.items[at].kind != openRecent || o.typed() == o.foundTerm) {
		o.choose(o.items[at], act)
	}
}

// light lights the i-th row and scrolls the projects to show it.
func (o *openMenu) light(i int) {
	o.lit = o.items[i].key()
	if o.items[i].kind != openRecent {
		return
	}
	switch p := o.list.Position; {
	case i <= p.First:
		o.list.ScrollTo(i)
	case i >= p.First+p.Count-1:
		o.list.ScrollTo(max(0, i-p.Count+2))
	}
}

func (o *openMenu) choose(it openItem, act *topbarAction) {
	switch it.kind {
	case openRecent:
		act.reopen = &it.project
	case openFolder:
		act.pick = true
	case openOnServer:
		act.server = it.server
	case openAddServer:
		act.addServer = true
	}
	o.byKeys = false
	o.popover.Close()
}

// shut closes the menu for something opening over it, which takes the keyboard.
func (o *openMenu) shut() {
	o.byKeys = false
	o.popover.Close()
}

func (o *openMenu) click(k string) *ui.Clickable {
	if o.clicks == nil {
		o.clicks = map[string]*ui.Clickable{}
	}
	return clickableOf(o.clicks, k)
}

func (o *openMenu) tooltip(k string) *ui.Tooltip {
	if o.tips == nil {
		o.tips = map[string]*ui.Tooltip{}
	}
	if o.tips[k] == nil {
		o.tips[k] = &ui.Tooltip{}
	}
	return o.tips[k]
}

func (o *openMenu) content(gtx C, th *ui.Theme, root *ui.Root, v openView) D {
	var children []layout.FlexChild
	if v.searchable {
		o.list.Axis, o.field.SingleLine, o.field.Submit = layout.Vertical, true, true
		if o.popover.Opened() && !o.focused {
			gtx.Execute(key.FocusCmd{Tag: &o.field})
			o.focused = true
		}
		children = append(children,
			layout.Rigid(func(gtx C) D {
				field := th.Input(&o.field, i18n.T("tabs.openProjectMenu.search"))
				field.Bare, field.Height, field.Leading, field.LeadingSize = true, ui.Space(8), icSearch, openRowIcon
				// The field's glyph stands a half step in from where the rows' do.
				return layout.Inset{Left: -ui.Space(0.5)}.Layout(gtx, field.Layout)
			}),
			layout.Rigid(func(gtx C) D { return openRule(gtx, th, 0) }),
			layout.Flexed(1, func(gtx C) D {
				gtx.Constraints.Min.Y = 0
				return o.projects(gtx, th, root, v)
			}),
			layout.Rigid(func(gtx C) D { return openRule(gtx, th, ui.Space(1)) }),
		)
	}
	for _, it := range o.items {
		if it.kind == openRecent {
			continue
		}
		k := it.key()
		click, lit := o.click(k), o.litKey() == k
		children = append(children, layout.Rigid(func(gtx C) D {
			switch it.kind {
			case openFolder:
				return menuAction(gtx, th, click, lit, icFolderOpen, i18n.T("tabs.openProjectMenu.openFolder"))
			case openOnServer:
				i := slices.IndexFunc(v.servers, func(s backend.Server) bool { return s.ID == it.server })
				return serverRow(gtx, th, click, lit, v.servers[i])
			}
			return menuAction(gtx, th, click, lit, icServerAdd, i18n.T("tabs.openProjectMenu.addServer"))
		}))
	}
	if serversOff != "" {
		children = append(children, layout.Rigid(func(gtx C) D {
			return th.Tooltip(root, &o.addTip, i18n.T(serversOff)).Layout(gtx, func(gtx C) D {
				defer paint.PushOpacity(gtx.Ops, rowOffOpacity).Pop()
				return menuAction(gtx, th, &ui.Clickable{}, false, icServerAdd, i18n.T("tabs.openProjectMenu.addServer"))
			})
		}))
	}
	macro := op.Record(gtx.Ops)
	dims := layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	rows := macro.Stop()
	defer clip.Rect{Max: dims.Size}.Push(gtx.Ops).Pop()
	event.Op(gtx.Ops, &o.pointer)
	rows.Add(gtx.Ops)
	return dims
}

// openRule is a line across the whole panel, past the padding its rows keep,
// with the room below it that the padding is, and above it above.
func openRule(gtx C, th *ui.Theme, above unit.Dp) D {
	pad := ui.Space(1)
	return layout.Inset{Top: above, Bottom: pad}.Layout(gtx, func(gtx C) D {
		width := gtx.Constraints.Max.X
		defer op.Offset(image.Pt(-gtx.Dp(pad), 0)).Push(gtx.Ops).Pop()
		gtx.Constraints.Max.X = width + 2*gtx.Dp(pad)
		d := th.RuleAbove(gtx)
		return D{Size: image.Pt(width, d.Size.Y)}
	})
}

// projects is the rows the search found, or the line saying it found none.
func (o *openMenu) projects(gtx C, th *ui.Theme, root *ui.Root, v openView) D {
	if v.noMatch {
		gtx.Constraints.Min.Y = gtx.Dp(ui.RowHeight)
		return layout.W.Layout(gtx, func(gtx C) D {
			return layout.Inset{Left: ui.Space(2), Right: ui.Space(2)}.Layout(gtx,
				th.Text(ui.TextXS, i18n.T("tabs.openProjectMenu.noMatch")).Muted().Layout)
		})
	}
	return th.ThinScrollArea(&o.list).Layout(gtx, len(v.rows), func(gtx C, i int) D {
		r := v.rows[i]
		k := openItem{kind: openRecent, project: r}.key()
		host := ""
		if server := backend.ServerOf(r.ID); server != "" && o.remotes != nil {
			host = serverNameIn(o.remotes, server)
		}
		// Drawn first: only the drawing says whether the place was cut.
		macro := op.Record(gtx.Ops)
		dims, cut := recentRow(gtx, th, o.click(k), o.litKey() == k, r, host, v.missing[r.Path])
		call := macro.Stop()
		tip := ""
		if cut {
			tip = displayPath(r.Path)
		}
		return th.Tooltip(root, o.tooltip(k), tip).Layout(gtx, func(gtx C) D {
			call.Add(gtx.Ops)
			return dims
		})
	})
}

// openRow is a row of the menu: its glyph, then what rest draws.
func openRow(gtx C, th *ui.Theme, click *ui.Clickable, lit bool, ic *icons.Icon, rest func(gtx C, th *ui.Theme) []layout.FlexChild) D {
	return th.NavRow(gtx, click, lit, ui.RowHeight, ui.Space(2), func(gtx C, th *ui.Theme) D {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		children := []layout.FlexChild{
			layout.Rigid(func(gtx C) D { return ic.Layout(gtx, openRowIcon, th.MutedForeground) }),
			ui.Gap(2),
		}
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx, append(children, rest(gtx, th)...)...)
	})
}

// menuAction is a menu row that does something rather than open a project:
// its glyph and its label.
func menuAction(gtx C, th *ui.Theme, click *ui.Clickable, lit bool, ic *icons.Icon, label string) D {
	return openRow(gtx, th, click, lit, ic, func(_ C, th *ui.Theme) []layout.FlexChild {
		return []layout.FlexChild{layout.Flexed(1, th.Text(ui.TextSM, label).Truncated().Layout)}
	})
}

// serverRow opens a folder on a saved server: at the end, a TonePass dot once
// it is connected or a spinner while it connects.
func serverRow(gtx C, th *ui.Theme, click *ui.Clickable, lit bool, s backend.Server) D {
	return openRow(gtx, th, click, lit, icServer, func(_ C, th *ui.Theme) []layout.FlexChild {
		return []layout.FlexChild{
			layout.Flexed(1, th.Text(ui.TextSM, i18n.T("tabs.openProjectMenu.openFolderOn", i18n.Args{"name": s.Name})).Truncated().Layout),
			layout.Rigid(func(gtx C) D {
				switch {
				case s.State == api.ServerReady:
					return ui.StatusDot(gtx, th.TonePass)
				case serverConnecting(s.State):
					return th.Spinner(gtx, ui.Space(3.5), th.MutedForeground)
				}
				return D{}
			}),
		}
	})
}

// serverConnecting is whether a connection in state is on its way up.
func serverConnecting(state string) bool {
	switch state {
	case api.ServerConnecting, api.ServerSignedIn, api.ServerInstalling, api.ServerStarting, api.ServerReconnecting:
		return true
	}
	return false
}

// recentRow is a closed project on one line: its name, and at the end where it
// is, behind the server's name for one not on this machine. cut reports a
// place that did not fit.
func recentRow(gtx C, th *ui.Theme, click *ui.Clickable, lit bool, r backend.RecentProject, host string, gone bool) (dims D, cut bool) {
	ic := homeRecentIcon(host, gone)
	dims = openRow(gtx, th, click, lit, ic, func(_ C, th *ui.Theme) []layout.FlexChild {
		nameInk, ink := recentInks(th, lit, gone)
		name := th.Text(ui.TextSM, r.Name).Truncated().In(nameInk)
		place := projectPlace(r.Name, r.Path)
		if host != "" {
			place = host + " · " + place
		}
		children := []layout.FlexChild{
			layout.Rigid(func(gtx C) D {
				gtx.Constraints.Max.X /= 2
				return name.Layout(gtx)
			}),
			ui.Gap(2),
			layout.Flexed(1, func(gtx C) D {
				return layout.E.Layout(gtx, func(gtx C) D {
					whole := th.Text(ui.TextXS, place).In(ink).Truncated()
					shown := middleCut(gtx, whole, gtx.Constraints.Max.X)
					cut = shown.Text != whole.Text
					return shown.Layout(gtx)
				})
			}),
		}
		if gone {
			children = append(children, ui.Gap(2),
				layout.Rigid(th.Text(ui.TextXS, i18n.T("tabs.openProjectMenu.relocate")).Weight(font.Medium).Muted().Layout))
		}
		if lit {
			children = append(children, ui.Gap(2), layout.Rigid(th.KeyCap("Enter").Layout))
		}
		return children
	})
	return dims, cut
}

// recentInks are the colors of a project row's name and place, on the row's
// own surface.
func recentInks(th *ui.Theme, lit, gone bool) (name, place color.NRGBA) {
	name, place = th.Foreground, th.Dim()
	if gone {
		name = th.Dim()
	}
	if lit {
		place = th.MutedForeground
		// Dim is at the contrast floor on the accent, which thin glyphs never
		// reach on screen.
		if gone {
			name = place
		}
	}
	return name, place
}

// projectPlace is where a project is: the folder it is in, or its whole path
// where the last folder is not the project's name and so would be lost.
func projectPlace(name, path string) string {
	shown := displayPath(path)
	trimmed := strings.TrimRight(shown, `/\`)
	i := strings.LastIndexAny(trimmed, `/\`)
	if i < 0 || trimmed[i+1:] != name {
		return shown
	}
	parent := trimmed[:i]
	// A root keeps its separator: "/", `C:\`.
	if parent == "" || strings.HasSuffix(parent, ":") {
		return trimmed[:i+1]
	}
	return parent
}
