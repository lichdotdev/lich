package main

import (
	"path/filepath"
	"slices"
	"strings"

	"gioui.org/layout"
	"gioui.org/unit"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
	"github.com/lichdotdev/lich/native/ui/icons"
)

var (
	icMemoryOpen = icons.Lucide("arrow-up-right")
	// memoryImportIndent is how far in a file another pulled in sits.
	memoryImportIndent = ui.Space(4)
	agentNameW         = ui.Space(40)
)

// memoryItems is the /memory rows: the instruction files, then what the agent
// saves.
func (u *window) memoryItems(p *chatPane, sv sessionView) []panelItem {
	t := &p.tools
	t.mu.Lock()
	l := t.mem.list
	t.mu.Unlock()
	rows := memoryRows(l)
	items := make([]panelItem, 0, len(rows))
	saves := false
	for i, r := range rows {
		var it panelItem
		switch {
		case r.toggle != nil:
			it = u.memorySetting(p, sv.ID, r, len(l.Memories))
		case r.note != nil:
			open := func() { u.openChatFile(p, sv, r.note.Path, false) }
			it = panelItem{click: open, enter: open,
				body: openBody(strings.TrimSuffix(r.note.Name, ".md"), r.note.Description, false, 0)}
		default:
			it = u.memoryFile(p, sv, *r.file)
		}
		if i == 0 && r.file != nil {
			it.heading = i18n.T("chat.memory.instructions")
		}
		if r.file == nil && !saves {
			saves, it.heading = true, i18n.T("chat.memory.whatItSaves")
		}
		items = append(items, it)
	}
	return items
}

func (u *window) memoryFile(p *chatPane, sv sessionView, f api.ChatMemoryFile) panelItem {
	open := func() { u.openMemoryFile(p, sv, f) }
	name := memoryFileLabel(sv.path, f)
	meta := memoryFilePlace(sv.path, f.Path)
	if meta == name {
		meta = ""
	}
	if !f.Exists {
		meta = i18n.T("chat.memory.missing")
	}
	var indent unit.Dp
	if f.Imported {
		indent = memoryImportIndent
	}
	return panelItem{click: open, enter: open, body: openBody(name, meta, !f.Exists, indent)}
}

// memorySetting is a setting's row, a click or Enter on it turning it as its
// switch does: there is nothing to unfold.
func (u *window) memorySetting(p *chatPane, id string, r memoryRow, saved int) panelItem {
	label, meta := i18n.T("chat.memory.auto"), ""
	if r.setting == api.MemoryDream {
		label = i18n.T("chat.memory.dream")
	} else if saved > 0 {
		meta = i18n.T("chat.memory.savedCount", i18n.Args{"count": saved})
	}
	turn := func() { u.setMemory(p, id, r.setting, r.toggle) }
	tg := &panelToggle{id: "memory|" + r.setting, on: r.toggle.Enabled, live: !r.toggle.Locked, run: turn,
		tip: i18n.T("chat.plugins.act.enable")}
	switch {
	case r.toggle.Locked:
		tg.tip = i18n.T("chat.memory.locked")
	case r.toggle.Enabled:
		tg.tip = i18n.T("chat.plugins.act.disable")
	}
	return panelItem{toggle: tg, click: turn, enter: turn, body: func(gtx C, th *ui.Theme) D {
		desc := th.Text(ui.TextXS, cleanLine(r.toggle.Detail)).Muted()
		return panelBody(panelName(th, label, !r.toggle.Enabled), desc, meta)(gtx, th)
	}}
}

// openBody is the line of a row that opens a file: its name, what says more of
// it at the end, and the mark that it opens.
func openBody(name, meta string, off bool, indent unit.Dp) func(gtx C, th *ui.Theme) D {
	return func(gtx C, th *ui.Theme) D {
		return layout.Inset{Left: indent}.Layout(gtx, func(gtx C) D {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(toolsName(panelName(th, name, off).Truncated().Layout)),
				ui.Gap(toolsMetaGap),
				layout.Flexed(1, func(gtx C) D {
					return layout.E.Layout(gtx, th.Text(ui.TextXS, cleanLine(meta)).Muted().Truncated().Layout)
				}),
				ui.Gap(2),
				layout.Rigid(func(gtx C) D { return icMemoryOpen.Layout(gtx, ui.Space(3.5), th.MutedForeground) }),
			)
		})
	}
}

func (u *window) memoryView(gtx C, th *ui.Theme, p *chatPane, sv sessionView) D {
	t := &p.tools
	t.mu.Lock()
	l := t.mem.list
	t.mu.Unlock()
	if !l.Reported {
		return toolsEmpty(gtx, th, i18n.T("chat.memory.title"), i18n.T("chat.memory.none", i18n.Args{"provider": u.providerName(sv)}))
	}
	head := func(gtx C) D { return toolsHead(gtx, th, i18n.T("chat.memory.title"), "", nil) }
	return u.itemList(gtx, th, t, head, u.memoryItems(p, sv), nil, nil)
}

// memoryFileLabel is what a file's row is called: the person's and the
// project's own by what they are, any other by its path in the checkout.
func memoryFileLabel(checkout string, f api.ChatMemoryFile) string {
	switch f.Kind {
	case api.MemoryUser:
		return i18n.T("chat.memory.user")
	case api.MemoryProject:
		return i18n.T("chat.memory.project")
	}
	return memoryFilePlace(checkout, f.Path)
}

// memoryFilePlace is where a file is: its path in the checkout, or its whole
// path outside it.
func memoryFilePlace(checkout, path string) string {
	// By prefix, not filepath.Rel: a server's paths are not always this
	// system's.
	rest, under := strings.CutPrefix(path, backend.IDOf(checkout))
	if checkout != "" && under && len(rest) > 1 && (rest[0] == '/' || rest[0] == '\\') {
		return rest[1:]
	}
	return displayPath(path)
}

// agentItems is the subagents by where they come from, then the row that adds
// one, its form unfolded under it.
func (u *window) agentItems(p *chatPane, sv sessionView) []panelItem {
	t := &p.tools
	t.mu.Lock()
	l := t.mem.agents
	t.mu.Unlock()
	agents := agentsOrdered(l.Agents)
	items := make([]panelItem, 0, len(agents)+1)
	group := ""
	for _, a := range agents {
		open := func() {
			if a.Path != "" {
				u.openChatFile(p, sv, a.Path, a.ReadOnly)
			}
		}
		it := panelItem{click: open, enter: open, body: agentBody(a, agentModel(u.model.providers, sv.Kind, a.Model))}
		if g := agentGroup(a.Source); g != group {
			group = g
			it.heading, it.file = agentGroupLabel(g), agentGroupDir(sv.path, g, a.Path)
		}
		items = append(items, it)
	}
	if len(l.Create) == 0 {
		return items
	}
	add := panelItem{key: panelAddDetail, body: addBody(i18n.T("chat.agents.add")),
		more: func(th *ui.Theme) []layout.Widget { return t.newAgentFields(th) }}
	for _, scope := range l.Create {
		label := i18n.T("chat.agents.addUser")
		if scope == api.AgentProject {
			label = i18n.T("chat.agents.addProject")
		}
		add.extra = append(add.extra, panelButton{id: agentAddKey(scope), label: label, variant: ui.VariantSecondary,
			run: func() { u.newAgent(p, sv.ID, scope) }})
	}
	return append(items, add)
}

func (u *window) agentsView(gtx C, th *ui.Theme, p *chatPane, sv sessionView) D {
	t := &p.tools
	t.mu.Lock()
	l := t.mem.agents
	t.mu.Unlock()
	if !l.Reported {
		return toolsEmpty(gtx, th, i18n.T("chat.agents.title"), i18n.T("chat.agents.none", i18n.Args{"provider": u.providerName(sv)}))
	}
	head := func(gtx C) D { return toolsHead(gtx, th, i18n.T("chat.agents.title"), "", nil) }
	return u.itemList(gtx, th, t, head, u.agentItems(p, sv), nil, nil)
}

func agentGroupLabel(g string) string {
	switch g {
	case api.AgentProject:
		return i18n.T("chat.tools.group.project")
	case api.AgentUser:
		return i18n.T("chat.tools.group.user")
	case api.AgentPlugin:
		return i18n.T("chat.agents.group.plugin")
	case api.AgentManaged:
		return i18n.T("chat.agents.group.managed")
	case api.AgentBuiltIn:
		return i18n.T("chat.agents.group.builtIn")
	}
	return i18n.T("chat.tools.group.misc")
}

// agentGroupDir is the folder a group's files are in, where they all share
// one.
func agentGroupDir(checkout, g, path string) string {
	if path == "" || (g != api.AgentProject && g != api.AgentUser) {
		return ""
	}
	return memoryFilePlace(checkout, filepath.Dir(path))
}

// claudeModelAliases are the families an agent file of Claude Code may name
// instead of a model id.
var claudeModelAliases = []string{"sonnet", "opus", "haiku", "fable"}

// agentModel is a subagent's model as the person knows it, "" for the
// session's own.
func agentModel(book *providerBook, kind, model string) string {
	if model == "" || model == "inherit" {
		return ""
	}
	label := modelLabel(book, kind, model)
	if label == model && slices.Contains(claudeModelAliases, model) {
		return capitalized(model)
	}
	return label
}

func agentBody(a api.ChatAgent, model string) func(gtx C, th *ui.Theme) D {
	return func(gtx C, th *ui.Theme) D {
		var meta []string
		if model != "" {
			meta = append(meta, model)
		}
		if len(a.Tools) > 0 {
			meta = append(meta, i18n.T("chat.tools.toolCount", i18n.Args{"count": len(a.Tools)}))
		}
		desc := th.Text(ui.TextXS, cleanLine(a.Description)).Muted()
		return panelBody(panelName(th, a.Name, false), desc, strings.Join(meta, " · "))(gtx, th)
	}
}

// newAgentFields is the new subagent's name and description.
func (t *chatTools) newAgentFields(th *ui.Theme) []layout.Widget {
	return []layout.Widget{func(gtx C) D {
		name := th.Input(&t.mem.name, i18n.T("chat.agents.name"))
		name.Height, name.TextSize = ui.Space(8), ui.TextXS
		desc := th.Input(&t.mem.desc, i18n.T("chat.agents.description"))
		desc.Height, desc.TextSize = ui.Space(8), ui.TextXS
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx C) D {
				gtx.Constraints.Min.X, gtx.Constraints.Max.X = gtx.Dp(agentNameW), gtx.Dp(agentNameW)
				return name.Layout(gtx)
			}),
			ui.Gap(1.5),
			layout.Flexed(1, desc.Layout),
		)
	}}
}
