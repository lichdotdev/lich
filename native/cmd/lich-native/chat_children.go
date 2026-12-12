package main

import (
	"cmp"
	"image"
	"image/color"
	"slices"
	"strconv"
	"strings"
	"time"

	"gioui.org/font"
	"gioui.org/layout"

	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

const (
	// chatChildrenPanel is the panel's kind in chatTools.
	chatChildrenPanel = "children"
	// chatChildCorners is how many corners the chip draws before "+N".
	chatChildCorners = 5
)

var (
	chatChildMark = ui.Space(4.5)
	// chatChildCorner is a child's status corner, the rail badge's size, in a
	// slot of chatChildSlot so rows line up when one has none.
	chatChildCorner = railBadgeSize
	chatChildSlot   = ui.Space(4)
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
		out = append(out, toned{text: i18n.T("chat.tools.running", i18n.Args{"count": c.working}), ink: th.Foreground})
	}
	if c.done > 0 {
		out = append(out, toned{text: i18n.T("chat.children.done", i18n.Args{"count": c.done}), ink: th.TonePass})
	}
	return out
}

// childrenChip is a corner per child that has one, up to chatChildCorners,
// and the count by state; "N sessions" when none has a corner, nothing
// without children.
func (u *window) childrenChip(gtx C, th *ui.Theme, p *chatPane, sv sessionView) D {
	kids := u.model.childrenOf(sv.ID, gtx.Now)
	if len(kids) == 0 {
		return D{}
	}
	p.childrenChip.pressed = p.tools.kind == chatChildrenPanel
	count := countChildren(kids)
	shown := kids[:count.waiting+count.working+count.done]
	return footerButton(gtx, th, &u.root, &p.childrenChip, i18n.T("chat.children.title"), true, false, func(gtx C, th *ui.Theme, fg color.NRGBA) D {
		var row []layout.FlexChild
		for i := range shown[:min(len(shown), chatChildCorners)] {
			row = append(row, layout.Rigid(func(gtx C) D { return u.childCorner(gtx, th, &shown[i]) }), ui.Gap(0.75))
		}
		if extra := len(shown) - chatChildCorners; extra > 0 {
			row = append(row, layout.Rigid(th.Text(ui.TextXS, "+"+strconv.Itoa(extra)).Mono().Muted().Layout))
		}
		parts := count.tones(th)
		if len(parts) == 0 {
			parts = []toned{{text: i18n.T("chat.children.count", i18n.Args{"count": len(kids)}), ink: fg}}
		}
		row = append(row, ui.Gap(0.75), layout.Rigid(func(gtx C) D { return tonedParts(gtx, th, parts) }))
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx, row...)
	})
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

// childrenChipActs opens or shuts the panel on a click of the chip.
func (u *window) childrenChipActs(gtx C, p *chatPane) {
	if !p.childrenChip.click.Clicked(gtx) {
		return
	}
	if p.tools.kind == chatChildrenPanel {
		p.tools.shut()
		return
	}
	p.openPanel(chatChildrenPanel)
}

// childrenActs runs the panel: a row opens its session.
func (u *window) childrenActs(gtx C, p *chatPane, id string) (int, func(int)) {
	kids := u.model.childrenOf(id, gtx.Now)
	return len(kids), func(i int) {
		p.tools.shut()
		u.openSession(kids[i].projectID, kids[i].ID)
	}
}

// childrenView is the list the chip opens: a row per child, no head.
func (u *window) childrenView(gtx C, th *ui.Theme, p *chatPane, sv sessionView) D {
	t := &p.tools
	kids := u.model.childrenOf(sv.ID, gtx.Now)
	t.ensureRows(len(kids))
	if len(t.tips) < len(kids) {
		t.tips = append(t.tips, make([]ui.Tooltip, len(kids)-len(t.tips))...)
	}
	lines := make([]layout.Widget, len(kids))
	for i, k := range kids {
		lines[i] = func(gtx C) D {
			return th.Tooltip(&u.root, &t.tips[i], u.childMeta(k)).Layout(gtx, func(gtx C) D {
				return toolsPick(gtx, th, &t.rows[i], i == t.cursor, func(gtx C, th *ui.Theme) D { return u.childRow(gtx, th, k) })
			})
		}
	}
	return t.scrolled(gtx, th, nil, lines, nil)
}

// childRow is a child on one line: its corner, its provider's mark, its
// name, what it waits on in ToneWait, and how long it has been in its state.
// One no longer working reads muted.
func (u *window) childRow(gtx C, th *ui.Theme, k sessionView) D {
	name := th.Text(ui.TextSM, k.Label).Weight(font.Medium)
	if childRank(k) >= 2 {
		name = name.Muted()
	}
	why := layout.Spacer{}.Layout
	if k.status == statusWaiting && k.reason != "" {
		why = th.Text(ui.TextXS, cleanLine(k.reason)).In(th.ToneWait).Truncated().Layout
	}
	return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(func(gtx C) D { return u.childSlot(gtx, th, &k) }),
		ui.Gap(1),
		layout.Rigid(func(gtx C) D { return providerGlyph(gtx, th, childKind(k), chatChildMark, markPixel) }),
		ui.Gap(1.5),
		layout.Rigid(toolsName(name.Truncated().Layout)),
		ui.Gap(2),
		layout.Flexed(1, why),
		ui.Gap(toolsMetaGap),
		layout.Rigid(th.Text(ui.TextXS, childAge(k)).Mono().Muted().Layout),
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
	parts := []string{kind}
	if info, ok := u.model.providers.find(kind); ok && info.name != "" {
		parts[0] = info.name
	}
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
	s := formatModel(id)
	return strings.ToUpper(s[:1]) + s[1:]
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
