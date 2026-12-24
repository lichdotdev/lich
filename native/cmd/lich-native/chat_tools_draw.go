package main

import (
	"image"
	"image/color"
	"slices"
	"strings"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget/material"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
	"github.com/lichdotdev/lich/native/ui/icons"
)

const (
	// toolsMetaGap is the gap, in spacing steps, before a row's muted end.
	toolsMetaGap = 3
	// toolsNameShare is how much of a row its name may take.
	toolsNameShare = 0.6
	// toolsSubShare is the least of a detail's line what stands beside its
	// title keeps, when both are too long for it.
	toolsSubShare = 1.0 / 3
)

var (
	icToolsPending = icons.Lucide("circle-dashed")
	icToolsFailed  = icons.Lucide("x")
	icToolsAuth    = icons.Lucide("circle-alert")
	icToolsOff     = icons.Lucide("circle")
	icToolsBack    = icons.Lucide("chevron-left")
	icToolsClose   = icons.Lucide("x")
	toolsMaxH      = unit.Dp(460)
	toolsLabelW    = ui.Space(32)
	toolsGlyph     = ui.Space(4)
	toolsHeadH     = ui.Space(10)
	// toolsCloseRoom is the head's end the close stands in: its SizeIconXS
	// square between two Space(1).
	toolsCloseRoom  = ui.Space(8)
	toolsGroupOrder = []string{"user", "project", "local", "claudeai", "other"}
)

// chatToolsPanel draws the open panel over the composer's box, as wide as it
// and a gap above it, over the conversation the pane drew before it, no
// taller than room: the slash list's place. It grows out of the box's right
// corner, where the chips that open it stand.
func (u *window) chatToolsPanel(gtx C, th *ui.Theme, p *chatPane, sv sessionView, working bool, room int) {
	t := &p.tools
	t.motion.track(gtx.Now, t.opened(), t.kind+"|"+t.detail)
	if !t.opened() {
		return
	}
	u.pollTools(gtx, p, sv.ID)
	g := gtx
	lift := p.panelLift()
	g.Constraints = layout.Constraints{Max: image.Pt(gtx.Constraints.Max.X, max(min(gtx.Dp(toolsMaxH), room-lift), 0))}
	macro := op.Record(gtx.Ops)
	d := th.PopoverPanel(g, func(gtx C, th *ui.Theme) D {
		defer t.motion.fade(gtx)()
		// The children's list is rows alone: the chip that opened it shuts it,
		// as Esc and a press outside do.
		if t.kind == chatChildrenPanel {
			return u.toolsView(gtx, th, p, sv, working)
		}
		return withKeys(gtx, th, t, u.toolsFootAct(th, p, sv), func(gtx C) D {
			return u.toolsView(gtx, th, p, sv, working)
		})
	})
	call := macro.Stop()
	defer op.Offset(image.Pt(0, -d.Size.Y-gtx.Dp(ui.Space(2))-lift)).Push(gtx.Ops).Pop()
	pop := t.motion.push(gtx, d.Size, d.Size.X)
	ground(gtx, d.Size, &t.motion)
	call.Add(gtx.Ops)
	pop()
	// Only the presses around it are deferred, to reach past the island's
	// clip; deferring the panel would draw it over a dock peeking out.
	m := op.Record(gtx.Ops)
	t.watchOutside(gtx, d.Size)
	op.Defer(gtx.Ops, m.Stop())
}

// toolsFootAct is what the open view puts at the end of the keys' line: a
// detail's actions, the skills' note.
func (u *window) toolsFootAct(th *ui.Theme, p *chatPane, sv sessionView) layout.Widget {
	t := &p.tools
	t.mu.Lock()
	mcp, skills, plugins := t.mcp, t.skills, t.plugins
	rules, hooks, running := t.set.perms, t.set.hooks, t.set.running
	t.mu.Unlock()
	switch t.kind {
	case chatPluginCommand:
		return t.pluginFoot(th, plugins)
	case chatMCPCommand:
		return t.mcpFoot(th, mcp)
	case chatSkillsCommand:
		return skillsFoot(th, skills)
	case chatPermissionsCommand:
		return t.ruleFoot(th, rules, running)
	case chatHooksCommand:
		return t.hookFoot(th, hooks)
	}
	return nil
}

// toolsView is the open panel's screen.
func (u *window) toolsView(gtx C, th *ui.Theme, p *chatPane, sv sessionView, working bool) D {
	t := &p.tools
	t.mu.Lock()
	mcp, skills, plugins, loaded, failed := t.mcp, t.skills, t.plugins, t.loaded, t.failed
	memory, agents := t.mem.list, t.mem.agents
	t.mu.Unlock()
	switch {
	case t.kind == chatPlanPanel:
		return u.planView(gtx, th, p, sv.ID, working)
	case t.kind == chatChildrenPanel:
		return u.childrenView(gtx, th, p, sv)
	case t.kind == chatSubagentsPanel:
		return u.subagentsView(gtx, th, p, sv)
	case t.kind == chatWorkflowsPanel:
		return u.workflowsView(gtx, th, p, sv)
	case !loaded && failed != "":
		return toolsEmpty(gtx, th, toolsTitle(t.kind), failed)
	case !loaded:
		return toolsBlank(gtx, th, toolsTitle(t.kind), func(gtx C) D { return rowsSkeleton(gtx, th) })
	case t.kind == chatMCPCommand:
		return u.mcpView(gtx, th, p, sv, mcp)
	case t.kind == chatPluginCommand:
		return u.pluginsView(gtx, th, p, sv, plugins)
	case t.kind == chatPermissionsCommand:
		return u.permissionsView(gtx, th, p, sv)
	case t.kind == chatHooksCommand:
		return u.hooksView(gtx, th, p, sv)
	case t.kind == chatMemoryCommand:
		return u.memoryView(gtx, th, p, sv, memory)
	case t.kind == chatAgentsCommand:
		return u.agentsView(gtx, th, p, sv, agents)
	}
	return u.skillsView(gtx, th, p, sv, skills)
}

// toolsNote is one muted line where the first row would start, on its
// column: a list with nothing in it, or a read that failed.
func toolsNote(gtx C, th *ui.Theme, s string) D {
	gtx.Constraints.Min.X = gtx.Constraints.Max.X
	return layout.Inset{Left: ui.Space(2), Right: ui.Space(2), Top: ui.Space(1), Bottom: ui.Space(1)}.Layout(gtx, th.Text(ui.TextSM, s).Muted().Wrapped().Layout)
}

// toolsBlank is a panel with no list to show: its title over body.
func toolsBlank(gtx C, th *ui.Theme, title string, body layout.Widget) D {
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx C) D { return toolsHead(gtx, th, title, "", nil) }),
		layout.Rigid(body),
	)
}

// toolsEmpty is toolsBlank saying why in one line.
func toolsEmpty(gtx C, th *ui.Theme, title, note string) D {
	return toolsBlank(gtx, th, title, func(gtx C) D { return toolsNote(gtx, th, note) })
}

// rowsSkeleton stands for the rows a read is bringing, at their height, each
// an icon and a name: a panel's, and a server dialog's folders.
func rowsSkeleton(gtx C, th *ui.Theme) D {
	var rows []layout.FlexChild
	for _, w := range []unit.Dp{ui.Space(30), ui.Space(44), ui.Space(24)} {
		rows = append(rows, layout.Rigid(func(gtx C) D {
			return layout.Inset{Left: ui.Space(2)}.Layout(gtx, func(gtx C) D {
				return layout.Flex{}.Layout(gtx,
					layout.Rigid(th.SkeletonBar(toolsGlyph, ui.RowHeight, toolsGlyph).Layout),
					ui.Gap(2),
					layout.Rigid(th.SkeletonBar(w, ui.RowHeight, ui.Space(3)).Layout),
				)
			})
		}))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
}

// toolsTitle is the panel's title for the command that opens it.
func toolsTitle(kind string) string {
	switch kind {
	case chatMCPCommand:
		return i18n.T("chat.tools.mcpTitle")
	case chatSkillsCommand:
		return i18n.T("chat.tools.skillsTitle")
	case chatPluginCommand:
		return i18n.T("chat.plugins.title")
	case chatPermissionsCommand:
		return i18n.T("chat.permissions.title")
	case chatHooksCommand:
		return i18n.T("chat.hooks.title")
	case chatMemoryCommand:
		return i18n.T("chat.memory.title")
	}
	return i18n.T("chat.agents.title")
}

// toolsHead is the panel's title, its count muted beside it and an optional
// control at the end.
func toolsHead(gtx C, th *ui.Theme, title, count string, end layout.Widget) D {
	return toolsHeadTones(gtx, th, title, []toned{{text: count}}, end)
}

// toned is a part of a head's count, in a state's tone, or muted with none.
type toned struct {
	text string
	ink  color.NRGBA
}

// toolsHeadTones is toolsHead with a count told in parts, " · " between
// them, each in its tone: the state of what the panel lists.
func toolsHeadTones(gtx C, th *ui.Theme, title string, count []toned, end layout.Widget) D {
	var parts []layout.FlexChild
	for _, c := range count {
		if c.text == "" {
			continue
		}
		text := c.text
		if len(parts) > 0 {
			text = " · " + text
		}
		l := th.Text(ui.TextXS, text).Muted()
		if c.ink.A != 0 {
			l = th.Text(ui.TextXS, text).In(c.ink)
		}
		parts = append(parts, layout.Rigid(l.Layout))
	}
	return toolsHeadRow(gtx, ui.Space(2), []layout.FlexChild{
		layout.Rigid(th.Text(ui.TextSM, title).Weight(font.SemiBold).Layout),
		ui.Gap(2),
		layout.Flexed(1, func(gtx C) D { return layout.Flex{Alignment: layout.Middle}.Layout(gtx, parts...) }),
	}, end)
}

// toolsBackHead is a detail's head: Back to the list, a ghost SizeXS button
// with a chevron, in the title's place, then the title, sub muted beside it
// and an optional control at the end.
func toolsBackHead(gtx C, th *ui.Theme, back *ui.Clickable, label string, title ui.LabelStyle, sub string, end layout.Widget) D {
	return toolsBackHeadRow(gtx, th, back, label, title, toolsCapped(title, th.Text(ui.TextXS, sub).Muted()), end)
}

// toolsBackHeadIn is toolsBackHead with a state's word in its tone, which is
// never cut.
func toolsBackHeadIn(gtx C, th *ui.Theme, back *ui.Clickable, label string, title ui.LabelStyle, state string, ink color.NRGBA, end layout.Widget) D {
	return toolsBackHeadRow(gtx, th, back, label, title, th.Text(ui.TextXS, state).In(ink).Truncated().Layout, end)
}

func toolsBackHeadRow(gtx C, th *ui.Theme, back *ui.Clickable, label string, title ui.LabelStyle, aside, end layout.Widget) D {
	b := th.Button(back, label)
	b.Icon, b.Variant, b.Size = icToolsBack, ui.VariantGhost, ui.SizeXS
	return toolsHeadRow(gtx, 0, []layout.FlexChild{
		layout.Rigid(b.Layout),
		ui.Gap(2),
		layout.Flexed(1, func(gtx C) D { return toolsTitleAside(gtx, title, aside) }),
	}, end)
}

// toolsCapped is sub at what title leaves of the row, and never less than
// toolsSubShare of it: a marketplace's name gives way to a plugin's.
func toolsCapped(title ui.LabelStyle, sub ui.LabelStyle) layout.Widget {
	return func(gtx C) D {
		m := op.Record(gtx.Ops)
		t := title.Truncated().Layout(gtx)
		m.Stop()
		room := gtx.Constraints.Max.X
		gtx.Constraints.Max.X = max(room-t.Size.X-gtx.Dp(ui.Space(2)), int(float32(room)*toolsSubShare))
		return sub.Truncated().Layout(gtx)
	}
}

// toolsTitleAside is title with aside after it, the title giving way to it.
func toolsTitleAside(gtx C, title ui.LabelStyle, aside layout.Widget) D {
	m := op.Record(gtx.Ops)
	g := gtx
	g.Constraints.Min = image.Point{}
	a := aside(g)
	call := m.Stop()
	return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(func(gtx C) D {
			gtx.Constraints.Max.X = max(gtx.Constraints.Max.X-a.Size.X-gtx.Dp(ui.Space(2)), 0)
			return title.Truncated().Layout(gtx)
		}),
		ui.Gap(2),
		layout.Rigid(func(C) D {
			call.Add(gtx.Ops)
			return a
		}),
	)
}

// toolsName is a row's name, cut at toolsNameShare of the row so a long one
// leaves its facts in view.
func toolsName(name layout.Widget) layout.Widget {
	return func(gtx C) D {
		gtx.Constraints.Max.X = int(float32(gtx.Constraints.Max.X) * toolsNameShare)
		return name(gtx)
	}
}

// toolsHeadRow is a head's line, toolsHeadH tall, its control at the end.
func toolsHeadRow(gtx C, left unit.Dp, row []layout.FlexChild, end layout.Widget) D {
	gtx.Constraints.Min.X = gtx.Constraints.Max.X
	if end != nil {
		row = append(row, layout.Rigid(end))
	}
	return layout.Inset{Left: left, Right: toolsCloseRoom}.Layout(gtx, func(gtx C) D {
		gtx.Constraints.Min.Y = gtx.Dp(toolsHeadH)
		return layout.W.Layout(gtx, func(gtx C) D {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx, row...)
		})
	})
}

// toolsGroupLine is a group's label over its rows, uppercase as the
// palette's, and its file muted beside it.
func toolsGroupLine(th *ui.Theme, label, file string) layout.Widget {
	return func(gtx C) D {
		return layout.Inset{Left: ui.Space(2), Right: ui.Space(2), Top: ui.Space(3), Bottom: ui.Space(1)}.Layout(gtx, func(gtx C) D {
			heading := th.SectionHeading(label)
			heading.Leading = text2XSLeading
			row := []layout.FlexChild{layout.Rigid(heading.Layout)}
			if file != "" {
				row = append(row, ui.Gap(1.5), layout.Flexed(1, th.Text(ui.Text2XS, file).Muted().Truncated().Leading(text2XSLeading).Layout))
			}
			return layout.Flex{Alignment: layout.Baseline}.Layout(gtx, row...)
		})
	}
}

// toolsKeysLine is the panel's foot: Escape's hint, since the panel never
// holds the focus that would show it, at the right, or at the left with act
// at the right.
func toolsKeysLine(gtx C, hint, act layout.Widget) D {
	fill := layout.Flexed(1, func(gtx C) D { return D{Size: image.Pt(gtx.Constraints.Min.X, 0)} })
	row := []layout.FlexChild{fill, layout.Rigid(hint)}
	if act != nil {
		row = []layout.FlexChild{layout.Rigid(hint), fill, layout.Rigid(act)}
	}
	return layout.Inset{Left: ui.Space(2), Right: ui.Space(2), Top: ui.Space(3), Bottom: ui.Space(2)}.Layout(gtx, func(gtx C) D {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx, row...)
	})
}

// withKeys is view over the keys' line, set apart by space alone: Escape's
// hint, and act at the line's end where the view has one. The panel's close
// stands at the head's end, over the view, so every head keeps its room.
func withKeys(gtx C, th *ui.Theme, t *chatTools, act layout.Widget, view layout.Widget) D {
	m := op.Record(gtx.Ops)
	keys := toolsKeysLine(gtx, th.KeyHint("Esc", toolsEscHint(t)).Layout, act)
	keysCall := m.Stop()
	g := gtx
	g.Constraints.Max.Y = max(gtx.Constraints.Max.Y-keys.Size.Y, 0)
	g.Constraints.Min.Y = 0
	d := view(g)
	toolsClose(gtx, th, t, max(d.Size.X, keys.Size.X))
	defer op.Offset(image.Pt(0, d.Size.Y)).Push(gtx.Ops).Pop()
	keysCall.Add(gtx.Ops)
	return D{Size: image.Pt(max(d.Size.X, keys.Size.X), d.Size.Y+keys.Size.Y)}
}

// toolsClose is the panel's ghost ×, centred on the head's line at its end.
func toolsClose(gtx C, th *ui.Theme, t *chatTools, width int) {
	b := th.Button(&t.close, "")
	b.Icon, b.Variant, b.Size = icToolsClose, ui.VariantGhost, ui.SizeIconXS
	m := op.Record(gtx.Ops)
	d := b.Layout(gtx)
	call := m.Stop()
	// flush with the rows' fill, its glyph on the column of their facts
	at := image.Pt(width-d.Size.X, (gtx.Dp(toolsHeadH)-d.Size.Y)/2)
	defer op.Offset(at).Push(gtx.Ops).Pop()
	call.Add(gtx.Ops)
}

// toolsEscHint is what Escape does: back from a detail, else shut the panel.
func toolsEscHint(t *chatTools) string {
	if t.detail != "" {
		return i18n.T("chat.tools.keys.back")
	}
	return i18n.T("chat.tools.keys.close")
}

// toolsPick is a panel's row, its Enter key cap at the end while the cursor
// is on it: the key stands where it acts.
func toolsPick(gtx C, th *ui.Theme, click *ui.Clickable, cursor bool, content func(gtx C, th *ui.Theme) D) D {
	return pickerRow(gtx, th, click, cursor, func(gtx C, th *ui.Theme) D {
		if !cursor {
			return content(gtx, th)
		}
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Flexed(1, func(gtx C) D { return content(gtx, th) }),
			ui.Gap(2),
			layout.Rigid(th.KeyCap("↵").Layout),
		)
	})
}

// toolsGroup is where a server's scope files it in the list.
func toolsGroup(scope string) string {
	if slices.Contains(toolsGroupOrder, scope) {
		return scope
	}
	return "other"
}

func toolsGroupLabel(g string) string {
	switch g {
	case "user":
		return i18n.T("chat.tools.group.user")
	case "project":
		return i18n.T("chat.tools.group.project")
	case "local":
		return i18n.T("chat.tools.group.local")
	case "claudeai":
		return i18n.T("chat.tools.group.claudeai")
	}
	return i18n.T("chat.tools.group.misc")
}

// mcpOrdered is the servers in the order the list draws them: by group, each
// in the provider's order.
func mcpOrdered(servers []api.ChatMCPServer) []api.ChatMCPServer {
	var out []api.ChatMCPServer
	for _, g := range toolsGroupOrder {
		for _, s := range servers {
			if toolsGroup(s.Scope) == g {
				out = append(out, s)
			}
		}
	}
	return out
}

// mcpStatus is a server's glyph and its state in words.
func mcpStatus(th *ui.Theme, s api.ChatMCPServer) (*icons.Icon, color.NRGBA, string) {
	switch s.Status {
	case api.MCPConnected:
		return icCheck, th.TonePass, i18n.T("chat.tools.status.connected")
	case api.MCPPending:
		return icToolsPending, th.MutedForeground, i18n.T("chat.tools.status.pending")
	case api.MCPFailed:
		return icToolsFailed, th.Destructive, i18n.T("chat.tools.status.failed")
	case api.MCPNeedsAuth:
		return icToolsAuth, th.ToneWait, i18n.T("chat.tools.status.needsAuth")
	}
	return icToolsOff, th.MutedForeground, i18n.T("chat.tools.status.disabled")
}

func (u *window) mcpView(gtx C, th *ui.Theme, p *chatPane, sv sessionView, l api.ChatMCPList) D {
	t := &p.tools
	if !l.Reported {
		return toolsEmpty(gtx, th, toolsTitle(t.kind), i18n.T("chat.tools.mcpNone", i18n.Args{"provider": u.providerName(sv)}))
	}
	servers := mcpOrdered(l.Servers)
	if i := slices.IndexFunc(servers, func(s api.ChatMCPServer) bool { return s.Name == t.detail }); i >= 0 {
		return u.mcpDetail(gtx, th, t, servers[i])
	}
	t.ensureRows(len(servers))
	var lines []layout.Widget
	group := ""
	for i, s := range servers {
		if g := toolsGroup(s.Scope); g != group {
			group = g
			lines = append(lines, toolsGroupLine(th, toolsGroupLabel(g), s.Config))
		}
		lines = append(lines, func(gtx C) D {
			return toolsPick(gtx, th, &t.rows[i], i == t.cursor, func(gtx C, th *ui.Theme) D { return mcpRow(gtx, th, s) })
		})
	}
	if len(servers) == 0 {
		lines = append(lines, func(gtx C) D { return toolsNote(gtx, th, i18n.T("chat.tools.noServers")) })
	}
	count := mcpCounts(th, servers)
	head := func(gtx C) D {
		return toolsHeadTones(gtx, th, i18n.T("chat.tools.mcpTitle"), count, nil)
	}
	return t.scrolled(gtx, th, head, lines, nil)
}

// mcpCounts is the servers counted by state, in the state's tone, the
// states none is in left out.
func mcpCounts(th *ui.Theme, servers []api.ChatMCPServer) []toned {
	n := map[string]int{}
	for _, s := range servers {
		n[s.Status]++
	}
	var out []toned
	for _, st := range []string{api.MCPConnected, api.MCPPending, api.MCPFailed, api.MCPNeedsAuth, api.MCPDisabled} {
		if n[st] == 0 {
			continue
		}
		_, ink, _ := mcpStatus(th, api.ChatMCPServer{Status: st})
		if st != api.MCPFailed && st != api.MCPNeedsAuth {
			ink = color.NRGBA{}
		}
		out = append(out, toned{text: mcpStatusCount(st, n[st]), ink: ink})
	}
	return out
}

func mcpStatusCount(status string, n int) string {
	args := i18n.Args{"count": n}
	switch status {
	case api.MCPConnected:
		return i18n.T("chat.tools.statusCount.connected", args)
	case api.MCPPending:
		return i18n.T("chat.tools.statusCount.pending", args)
	case api.MCPFailed:
		return i18n.T("chat.tools.statusCount.failed", args)
	case api.MCPNeedsAuth:
		return i18n.T("chat.tools.statusCount.needsAuth", args)
	}
	return i18n.T("chat.tools.statusCount.disabled", args)
}

// mcpRow is a server's line: the glyph says its state, and only what the
// glyph cannot say is written, its tools once connected and the error of a
// failure.
func mcpRow(gtx C, th *ui.Theme, s api.ChatMCPServer) D {
	ic, ink, _ := mcpStatus(th, s)
	meta := ""
	if s.Status == api.MCPConnected {
		meta = i18n.T("chat.tools.toolCount", i18n.Args{"count": len(s.Tools)})
	}
	name := th.Text(ui.TextSM, s.Name).Weight(font.Medium)
	if s.Status == api.MCPDisabled {
		name = name.Muted()
	}
	desc := th.Text(ui.TextXS, "").Muted()
	if s.Status == api.MCPFailed && s.Error != "" {
		desc = th.Text(ui.TextXS, cleanLine(s.Error)).In(th.Destructive)
	}
	return toolsRow(gtx, th, ic, ink, name, desc, meta)
}

// toolsRow is a panel's row on one line: its state glyph, the name, what it
// is muted on the rest of the line and its facts at the end.
func toolsRow(gtx C, th *ui.Theme, ic *icons.Icon, ink color.NRGBA, name, desc ui.LabelStyle, meta string) D {
	return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(func(gtx C) D { return ic.Layout(gtx, toolsGlyph, ink) }),
		ui.Gap(2),
		layout.Rigid(toolsName(name.Truncated().Layout)),
		ui.Gap(2),
		layout.Flexed(1, desc.Truncated().Layout),
		ui.Gap(toolsMetaGap),
		layout.Rigid(th.Text(ui.TextXS, meta).Muted().Layout),
	)
}

// ensureRows keeps a clickable per row.
func (t *chatTools) ensureRows(n int) {
	if len(t.rows) < n {
		t.rows = append(t.rows, make([]ui.Clickable, n-len(t.rows))...)
	}
}

// scrolled is the panel's head, its lines scrolling under it and foot
// pinned under them.
func (t *chatTools) scrolled(gtx C, th *ui.Theme, head layout.Widget, lines []layout.Widget, foot layout.Widget) D {
	t.list.Axis = layout.Vertical
	if t.moved {
		t.list.ScrollTo(max(t.cursor-2, 0))
		t.moved = false
	}
	var children []layout.FlexChild
	if head != nil {
		children = append(children, layout.Rigid(head))
	}
	children = append(children, layout.Rigid(func(gtx C) D {
		area := th.ThinScrollArea(&t.list)
		if overflows(t.list.Position, len(lines)) {
			// a panel's rows end in their facts, which a bar laid over them hides
			area.AnchorStrategy = material.Occupy
		}
		return area.Layout(gtx, len(lines), func(gtx C, i int) D { return lines[i](gtx) })
	}))
	if foot != nil {
		children = append(children, layout.Rigid(foot))
	}
	// the panel is as tall as its lines, up to its room
	gtx.Constraints.Min.Y = 0
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

// overflows is whether a list laid out at p, last frame, had rows out of its
// view. Before its first frame it has none.
func overflows(p layout.Position, n int) bool {
	return p.Count > 0 && (p.First > 0 || p.Offset > 0 || p.OffsetLast < 0 || p.Count < n)
}

func toolsFootNote(th *ui.Theme, s string) layout.Widget {
	return func(gtx C) D {
		return layout.Inset{Left: ui.Space(2), Right: ui.Space(2), Top: ui.Space(1.5), Bottom: ui.Space(1)}.Layout(gtx, th.Text(ui.TextXS, s).Muted().Wrapped().Layout)
	}
}

// providerName is the name of sv's provider as people know it.
func (u *window) providerName(sv sessionView) string {
	if info, ok := u.model.providers.find(sv.Kind); ok && info.name != "" {
		return info.name
	}
	return sv.Kind
}

// skillMeta is what a skill's line says after its name: why it is locked,
// how it is offered when not plainly on, where it comes from and what it
// costs.
func skillMeta(s api.ChatSkill) string {
	var parts []string
	if s.Locked != "" {
		parts = append(parts, skillLockLabel(s.Locked))
	}
	switch s.State {
	case api.SkillNameOnly:
		parts = append(parts, i18n.T("chat.tools.skill.nameOnly"))
	case api.SkillUserInvocableOnly:
		parts = append(parts, i18n.T("chat.tools.skill.userOnly"))
	}
	if s.Source != "" {
		parts = append(parts, s.Source)
	}
	if s.Tokens > 0 {
		parts = append(parts, i18n.T("chat.tools.skill.tokens", i18n.Args{"count": s.Tokens}))
	}
	return strings.Join(parts, " · ")
}

func skillLockLabel(why string) string {
	switch why {
	case "author":
		return i18n.T("chat.tools.lock.author")
	case "plugin":
		return i18n.T("chat.tools.lock.plugin")
	case "policy":
		return i18n.T("chat.tools.lock.policy")
	}
	return i18n.T("chat.tools.lock.any")
}

func (u *window) skillsView(gtx C, th *ui.Theme, p *chatPane, sv sessionView, l api.ChatSkillList) D {
	t := &p.tools
	if !l.Reported {
		return toolsEmpty(gtx, th, toolsTitle(t.kind), i18n.T("chat.tools.skillsNone", i18n.Args{"provider": u.providerName(sv)}))
	}
	shown := t.shownSkills(l.Skills)
	t.ensureRows(len(shown))
	lines := make([]layout.Widget, len(shown))
	for i, s := range shown {
		lines[i] = func(gtx C) D {
			return toolsPick(gtx, th, &t.rows[i], i == t.cursor, func(gtx C, th *ui.Theme) D { return skillRow(gtx, th, s) })
		}
	}
	if len(shown) == 0 {
		note := i18n.T("chat.tools.noSkillMatch")
		if len(l.Skills) == 0 {
			note = i18n.T("chat.tools.noSkills")
		}
		lines = append(lines, func(gtx C) D { return toolsNote(gtx, th, note) })
	}
	return t.scrolled(gtx, th, t.skillsHead(th, l.Skills), lines, nil)
}

// skillsHead is the panel's title with how many skills are on, the sort
// control where a skill tells its cost, and the search under them.
func (t *chatTools) skillsHead(th *ui.Theme, skills []api.ChatSkill) layout.Widget {
	var sort layout.Widget
	if slices.ContainsFunc(skills, func(s api.ChatSkill) bool { return s.Tokens > 0 }) {
		label := i18n.T("chat.tools.sortName")
		if t.byTokens {
			label = i18n.T("chat.tools.sortTokens")
		}
		b := th.Button(&t.sortBtn, label)
		b.Variant, b.Size = ui.VariantGhost, ui.SizeXS
		sort = b.Layout
	}
	on := 0
	for _, s := range skills {
		if s.State != api.SkillOff {
			on++
		}
	}
	count := i18n.T("chat.tools.skillsOn", i18n.Args{"on": on, "count": len(skills)})
	return func(gtx C) D {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx C) D {
				return toolsHead(gtx, th, i18n.T("chat.tools.skillsTitle"), count, sort)
			}),
			layout.Rigid(func(gtx C) D {
				in := th.Input(&t.query, i18n.T("chat.tools.search"))
				in.Bare, in.Height = true, pickerRowH
				return in.Layout(gtx)
			}),
		)
	}
}

// skillsFoot is the note on the keys' line when a plugin brings a skill:
// the panel takes no action of its own.
func skillsFoot(th *ui.Theme, l api.ChatSkillList) layout.Widget {
	if !slices.ContainsFunc(l.Skills, func(s api.ChatSkill) bool { return s.Locked == "plugin" }) {
		return nil
	}
	return th.Text(ui.TextXS, i18n.T("chat.tools.pluginSkills")).Muted().Truncated().Layout
}

func skillRow(gtx C, th *ui.Theme, s api.ChatSkill) D {
	ic, ink := icCheck, th.TonePass
	name := th.Text(ui.TextSM, s.Name).Weight(font.Medium)
	if s.State == api.SkillOff {
		ic, ink, name = icToolsOff, th.MutedForeground, name.Muted()
	}
	if s.Locked != "" {
		ink = ui.Alpha(ink, 0.55)
	}
	return toolsRow(gtx, th, ic, ink, name, th.Text(ui.TextXS, cleanLine(s.Description)).Muted(), skillMeta(s))
}
