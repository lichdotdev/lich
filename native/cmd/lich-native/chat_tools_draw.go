package main

import (
	"image"
	"image/color"
	"strconv"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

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
	// toolsBarW is the panel's scrollbar: the popover's padding, whole.
	toolsBarW   = ui.Space(1)
	toolsMaxH   = unit.Dp(460)
	toolsLabelW = ui.Space(32)
	toolsGlyph  = ui.Space(4)
	toolsHeadH  = ui.Space(8)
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
		return withClose(gtx, th, t, func(gtx C) D {
			return u.toolsView(gtx, th, p, sv, working)
		})
	})
	call := macro.Stop()
	defer op.Offset(image.Pt(0, -d.Size.Y-gtx.Dp(ui.Space(2))-lift)).Push(gtx.Ops).Pop()
	pop := t.motion.push(gtx, d.Size, d.Size.X)
	call.Add(gtx.Ops)
	pop()
	// Only the presses around it are deferred, to reach past the island's
	// clip; deferring the panel would draw it over a dock peeking out.
	m := op.Record(gtx.Ops)
	t.watchOutside(gtx, d.Size)
	op.Defer(gtx.Ops, m.Stop())
}

// toolsView is the open panel's screen.
func (u *window) toolsView(gtx C, th *ui.Theme, p *chatPane, sv sessionView, working bool) D {
	t := &p.tools
	t.mu.Lock()
	loaded, failed := t.loaded, t.failed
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
		return toolsBlank(gtx, th, toolsTitle(t.kind), func(gtx C) D { return rowsSkeleton(gtx, th, panelRowH) })
	case t.kind == chatMCPCommand:
		return u.mcpView(gtx, th, p, sv)
	case t.kind == chatPluginCommand:
		return u.pluginsView(gtx, th, p, sv)
	case t.kind == chatPermissionsCommand:
		return u.permissionsView(gtx, th, p, sv)
	case t.kind == chatHooksCommand:
		return u.hooksView(gtx, th, p, sv)
	case t.kind == chatMemoryCommand:
		return u.memoryView(gtx, th, p, sv)
	case t.kind == chatAgentsCommand:
		return u.agentsView(gtx, th, p, sv)
	}
	return u.skillsView(gtx, th, p, sv)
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

// rowsSkeleton stands for the rows a read is bringing, height tall, each
// an icon and a name: a panel's, and a server dialog's folders.
func rowsSkeleton(gtx C, th *ui.Theme, height unit.Dp) D {
	var rows []layout.FlexChild
	for _, w := range []unit.Dp{ui.Space(30), ui.Space(44), ui.Space(24)} {
		rows = append(rows, layout.Rigid(func(gtx C) D {
			return layout.Inset{Left: ui.Space(2)}.Layout(gtx, func(gtx C) D {
				return layout.Flex{}.Layout(gtx,
					layout.Rigid(th.SkeletonBar(toolsGlyph, height, toolsGlyph).Layout),
					ui.Gap(2),
					layout.Rigid(th.SkeletonBar(w, height, ui.Space(3)).Layout),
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

// toolsGroupLine is a group's label over its rows, and its file muted
// beside it.
func toolsGroupLine(th *ui.Theme, label, file string) layout.Widget {
	return panelHeading(th, label, file, ui.Space(2))
}

// toolsTabsHead is the panel's title and its tabs on one line, the tabs under
// it where the two do not fit.
func toolsTabsHead(gtx C, th *ui.Theme, title string, tabs layout.Widget) D {
	name := th.Text(ui.TextSM, title).Weight(font.SemiBold)
	m := op.Record(gtx.Ops)
	g := gtx
	g.Constraints.Min = image.Point{}
	nd := name.Layout(g)
	m.Stop()
	m = op.Record(gtx.Ops)
	td := tabs(g)
	call := m.Stop()
	placed := func(C) D {
		call.Add(gtx.Ops)
		return td
	}
	if nd.Size.X+td.Size.X+gtx.Dp(ui.Space(2)+ui.Space(3)+toolsCloseRoom) <= gtx.Constraints.Max.X {
		return toolsHeadRow(gtx, ui.Space(2), []layout.FlexChild{layout.Rigid(name.Layout), ui.Gap(3), layout.Rigid(placed)}, nil)
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx C) D { return toolsHead(gtx, th, title, "", nil) }),
		layout.Rigid(placed),
	)
}

// fitTabs is tabs, each as wide as its own words: given no more than those
// take, the triggers have no spare width to share evenly.
func fitTabs(gtx C, tabs ui.TabsStyle) D {
	gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, tabs.NaturalWidth(gtx))
	return tabs.Layout(gtx)
}

// toolsTab is a panel's tab with what it holds counted, nothing where it
// holds none.
func toolsTab(th *ui.Theme, label string, count int) ui.TabsTrigger {
	tab := ui.TabsTrigger{Text: label}
	if count > 0 {
		tab.Trailing = th.Text(ui.Text2XS, strconv.Itoa(count)).Mono().Muted().Layout
	}
	return tab
}

// withClose is view with the panel's close at the end of its head, over the
// view, so every head keeps its room.
func withClose(gtx C, th *ui.Theme, t *chatTools, view layout.Widget) D {
	gtx.Constraints.Min.Y = 0
	d := view(gtx)
	toolsClose(gtx, th, t, d.Size.X)
	return d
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
		// The list reaches over the popover's padding, so the bar stands
		// there instead of on what ends the rows, as the dock's does.
		margin := gtx.Dp(toolsBarW)
		gtx.Constraints.Min.X += margin
		gtx.Constraints.Max.X += margin
		area := th.ThinScrollArea(&t.list)
		area.Indicator.MinorWidth, area.Indicator.CornerRadius = toolsBarW, toolsBarW/2
		d := area.Layout(gtx, len(lines), func(gtx C, i int) D {
			return layout.Inset{Right: toolsBarW}.Layout(gtx, lines[i])
		})
		d.Size.X -= margin
		return d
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

// toolsPick is a list's row with its Enter key cap at the end while the cursor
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
