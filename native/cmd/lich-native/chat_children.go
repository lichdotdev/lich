package main

import (
	"cmp"
	"image"
	"image/color"
	"slices"
	"strings"
	"time"

	"gioui.org/font"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/widget"

	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

// childrenShown is how many sessions the open group lists before it scrolls,
// so the conversation keeps its room.
const childrenShown = 5

// chatChildGroup is the tray's group of the sessions a chat opened: folded
// until the person unfolds it, and as they left it while the chat is open.
type chatChildGroup struct {
	head ui.Clickable
	open bool
	// armed is the arrows and Enter walking the rows, from the unfold until
	// something is typed; base is the box's length at the unfold.
	armed        bool
	base, cursor int
	moved        bool
	rows         []ui.Clickable
	tips         []ui.Tooltip
	list         widget.List
	// hidden while the waiting line stands for the group, which then takes no key.
	hidden bool
}

var (
	// chatChildCorner is a child's status corner, the rail badge's size, in a
	// slot of chatChildSlot so rows line up when one has none.
	chatChildCorner = railBadgeSize
	chatChildSlot   = ui.Space(3.5)
)

// childOf is whether session id opened s as work of its own: a bot it created
// is nobody's child (treeMother). Callers hold m.mu.
func (m *model) childOf(s backend.Session, id string) bool {
	_, bot := m.bots.of(s.ID)
	return s.OriginSessionID == id && s.ID != id && !bot
}

// childrenOf are the open sessions session id opened, in every project, in
// childRank's order.
func (m *model) childrenOf(id string, now time.Time) []sessionView {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []sessionView
	for _, p := range m.projects {
		for _, s := range p.Sessions {
			if m.childOf(s, id) {
				out = append(out, m.viewOf(p, s, now))
			}
		}
	}
	slices.SortStableFunc(out, func(a, b sessionView) int { return cmp.Compare(childRank(a), childRank(b)) })
	return out
}

// childRank orders a child by its corner: waiting on the person, working, a
// finished turn nobody read, then the rest.
func childRank(sv sessionView) int {
	mode, ok := cornerWant(&sv)
	switch {
	case !ok:
		return 3
	case mode == cornerWait:
		return 0
	case mode == cornerWork:
		return 1
	}
	return 2
}

// childDot is the color of a child's state.
func childDot(th *ui.Theme, sv sessionView) color.NRGBA {
	switch sv.status {
	case statusWaiting:
		return th.ToneWait
	case statusBusy, statusCompacting:
		return th.Primary
	case statusDone:
		return th.TonePass
	}
	return th.MutedForeground
}

// childCount is how many children each corner holds.
type childCount struct{ waiting, working, done int }

func countChildren(kids []sessionView) childCount {
	var c childCount
	for _, k := range kids {
		switch childRank(k) {
		case 0:
			c.waiting++
		case 1:
			c.working++
		case 2:
			c.done++
		}
	}
	return c
}

// tones is the count in its states' tones, " · " between the parts: "1 needs
// you · 2 running · 1 done".
func (c childCount) tones(th *ui.Theme) []toned {
	var out []toned
	if c.waiting > 0 {
		out = append(out, toned{text: i18n.T("chat.children.needYou", i18n.Args{"count": c.waiting}), ink: th.ToneWait})
	}
	if c.working > 0 {
		out = append(out, toned{text: i18n.T("chat.tools.running", i18n.Args{"count": c.working}), ink: th.MutedForeground})
	}
	if c.done > 0 {
		out = append(out, toned{text: i18n.T("chat.children.done", i18n.Args{"count": c.done}), ink: th.TonePass})
	}
	return out
}

// childGroup draws the group: its head, which says how many sessions there are
// and how many need the person or run, and their rows while it is open.
func (u *window) childGroup(gtx C, th *ui.Theme, p *chatPane, sv sessionView) D {
	kids := u.model.childrenOf(sv.ID, gtx.Now)
	if len(kids) == 0 {
		return D{}
	}
	g := &p.children
	head := func(gtx C) D {
		return trayRow(gtx, th, &g.head, false, func(gtx C, th *ui.Theme) D { return childHead(gtx, th, g.open, kids) })
	}
	if !g.open {
		return head(gtx)
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(head),
		layout.Rigid(func(gtx C) D { return u.childList(gtx, th, g, kids) }),
	)
}

func childHead(gtx C, th *ui.Theme, open bool, kids []sessionView) D {
	chevron := icChatClosed
	if open {
		chevron = icChatOpen
	}
	parts := countChildren(kids).tones(th)
	return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(func(gtx C) D { return chevron.Layout(gtx, ui.Space(3.5), th.MutedForeground) }),
		ui.Gap(2),
		layout.Flexed(1, th.Text(ui.TextSM, i18n.T("chat.children.count", i18n.Args{"count": len(kids)})).Weight(font.Medium).Truncated().Layout),
		ui.Gap(2),
		layout.Rigid(func(gtx C) D { return tonedParts(gtx, th, parts) }),
	)
}

// childList is the open group's rows, childrenShown of them in view. Its bar
// stands in the tray's own margin, over nothing and moving nothing.
func (u *window) childList(gtx C, th *ui.Theme, g *chatChildGroup, kids []sessionView) D {
	g.ensure(len(kids))
	g.cursor = min(g.cursor, len(kids)-1)
	g.list.Axis = layout.Vertical
	if g.moved {
		g.list.ScrollTo(max(g.cursor-2, 0))
		g.moved = false
	}
	margin := gtx.Dp(trayPad)
	gtx.Constraints.Min = image.Pt(gtx.Constraints.Max.X+margin, 0)
	gtx.Constraints.Max.X += margin
	gtx.Constraints.Max.Y = min(gtx.Constraints.Max.Y, childrenShown*gtx.Dp(ui.RowHeight))
	list := th.ThinScrollArea(&g.list)
	list.Indicator.MinorWidth, list.Indicator.CornerRadius = trayPad, trayPad/2
	d := list.Layout(gtx, len(kids), func(gtx C, i int) D {
		return layout.Inset{Right: trayPad}.Layout(gtx, func(gtx C) D {
			return th.Tooltip(&u.root, &g.tips[i], u.childMeta(kids[i])).Layout(gtx, func(gtx C) D {
				cursor := g.armed && i == g.cursor
				return trayRow(gtx, th, &g.rows[i], cursor, func(gtx C, th *ui.Theme) D { return u.childRow(gtx, th, kids[i], cursor) })
			})
		})
	})
	d.Size.X -= margin
	return d
}

func (g *chatChildGroup) ensure(n int) {
	if len(g.rows) < n {
		g.rows = append(g.rows, make([]ui.Clickable, n-len(g.rows))...)
		g.tips = append(g.tips, make([]ui.Tooltip, n-len(g.tips))...)
	}
}

// childrenActs runs the group: its head unfolds and folds it, a row opens its
// session, Esc folds it, and the arrows and Enter walk the rows until
// something is typed.
func (u *window) childrenActs(gtx C, p *chatPane, id string) {
	g := &p.children
	if g.head.Clicked(gtx) {
		g.open = !g.open
		g.armed, g.moved, g.base, g.cursor = g.open, true, p.editor.Len(), 0
	}
	if !g.open {
		return
	}
	kids := u.model.childrenOf(id, gtx.Now)
	g.ensure(len(kids))
	open := func(i int) { u.openSession(kids[i].projectID, kids[i].ID) }
	for i := range kids {
		if g.rows[i].Clicked(gtx) {
			open(i)
		}
	}
	g.armed = g.armed && p.editor.Len() == g.base
	if g.hidden || len(kids) == 0 || p.tools.opened() || p.search.open {
		return
	}
	filters := []event.Filter{key.Filter{Focus: &p.editor, Name: key.NameEscape}}
	if g.armed {
		for _, name := range []key.Name{key.NameUpArrow, key.NameDownArrow, key.NameReturn, key.NameEnter} {
			filters = append(filters, key.Filter{Focus: &p.editor, Name: name})
		}
	}
	for {
		ev, ok := gtx.Event(filters...)
		if !ok {
			return
		}
		e, isKey := ev.(key.Event)
		if !isKey || e.State != key.Press || !g.open {
			continue
		}
		switch e.Name {
		case key.NameEscape:
			u.theme.Overlays.Took(gtx, ev)
			g.open, g.armed = false, false
		case key.NameDownArrow:
			g.cursor, g.moved = min(g.cursor+1, len(kids)-1), true
		case key.NameUpArrow:
			g.cursor, g.moved = max(g.cursor-1, 0), true
		default:
			open(min(g.cursor, len(kids)-1))
		}
	}
}

// childCorner is k's status corner, the sidebar's own, so it keeps its motion
// across both; nothing for a status that shows none.
func (u *window) childCorner(gtx C, th *ui.Theme, k *sessionView) D {
	c, ok := u.sidebar.cornerAt(gtx, th, k)
	if !ok {
		return D{}
	}
	side := gtx.Dp(chatChildCorner)
	drawCells(gtx, side, th.Surface, c.color(th, gtx.Now), c.alphas(gtx.Now))
	return D{Size: image.Pt(side, side)}
}

// childKind is the provider a child runs.
func childKind(sv sessionView) string {
	if sv.agent != "" {
		return sv.agent
	}
	return sv.Kind
}

// childRow is a child on one line: its corner, its provider's mark, its name,
// what it waits on in ToneWait or else its model and branch, and how long it
// has been in its state. One no longer working reads muted.
func (u *window) childRow(gtx C, th *ui.Theme, k sessionView, cursor bool) D {
	name := th.Text(ui.TextSM, k.Label).Weight(font.Medium)
	if childRank(k) >= 2 {
		name = name.Muted()
	}
	why := th.Text(ui.TextXS, childFacts(k)).Muted()
	if k.status == statusWaiting && k.reason != "" {
		why = th.Text(ui.TextXS, cleanLine(k.reason)).In(th.ToneWait)
	}
	enter := func(gtx C) D {
		if !cursor {
			return D{}
		}
		return layout.Inset{Right: ui.Space(2)}.Layout(gtx, th.KeyCap("↵").Layout)
	}
	return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(func(gtx C) D { return u.childSlot(gtx, th, &k) }),
		ui.Gap(2),
		layout.Rigid(func(gtx C) D { return providerGlyph(gtx, th, childKind(k), ui.Space(3.5), markPixel) }),
		ui.Gap(2),
		layout.Rigid(toolsName(name.Truncated().Layout)),
		ui.Gap(2),
		layout.Flexed(1, why.Truncated().Layout),
		ui.Gap(toolsMetaGap),
		layout.Rigid(enter),
		layout.Rigid(th.Text(ui.TextXS, childAge(k)).Muted().Layout),
	)
}

// childSlot is k's corner centred in a slot every row keeps.
func (u *window) childSlot(gtx C, th *ui.Theme, k *sessionView) D {
	side := gtx.Dp(chatChildSlot)
	gtx.Constraints = layout.Exact(image.Pt(side, side))
	return layout.Center.Layout(gtx, func(gtx C) D { return u.childCorner(gtx, th, k) })
}

// childMeta is "Codex · GPT-5.6 · fix-412": the provider, the model and the
// branch, which a name that is the branch already says.
func (u *window) childMeta(k sessionView) string {
	kind := childKind(k)
	if info, ok := u.model.providers.find(kind); ok && info.name != "" {
		kind = info.name
	}
	if facts := childFacts(k); facts != "" {
		return kind + " · " + facts
	}
	return kind
}

// childFacts is childMeta past the provider, whose mark the row draws.
func childFacts(k sessionView) string {
	var parts []string
	if model := cmp.Or(k.running, k.Model); model != "" {
		parts = append(parts, modelName(model))
	}
	if b := k.git.Branch; b != "" && b != k.Label {
		parts = append(parts, b)
	}
	return strings.Join(parts, " · ")
}

// modelName is a model id as people read it: "claude-opus-5-5" is "Opus 5.5".
// Other providers' ids pass through.
func modelName(id string) string {
	if !strings.HasPrefix(id, "claude-") {
		return id
	}
	return cmp.Or(capitalized(formatModel(id)), id)
}

// childAge is how long k has been in its state: working or waiting, or
// since it ended.
func childAge(k sessionView) string {
	switch {
	case k.aged:
		return chatElapsed(k.age)
	case k.idled:
		return i18n.T("chat.children.ended", i18n.Args{"time": chatElapsed(k.idle)})
	}
	return ""
}

// tonedParts draws parts on one line, each in its tone and " · " muted
// between them.
func tonedParts(gtx C, th *ui.Theme, parts []toned) D {
	var row []layout.FlexChild
	for i, c := range parts {
		if i > 0 {
			row = append(row, layout.Rigid(th.Text(ui.TextXS, " · ").Muted().Layout))
		}
		row = append(row, layout.Rigid(th.Text(ui.TextXS, c.text).In(c.ink).Layout))
	}
	return layout.Flex{Alignment: layout.Middle}.Layout(gtx, row...)
}
