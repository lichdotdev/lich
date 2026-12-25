package main

import (
	"slices"
	"strings"

	"gioui.org/layout"
	"gioui.org/op"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

// pluginItems is the rows of the /plugin tab shown.
func (u *window) pluginItems(p *chatPane, id string) []panelItem {
	t := &p.tools
	t.mu.Lock()
	l, gen, running := t.plugins, t.gen, t.plug.running
	t.mu.Unlock()
	switch t.plug.tabs.Selected {
	case pluginTabDiscover:
		var items []panelItem
		for _, pl := range t.discovered(l.Plugins, gen) {
			items = append(items, u.pluginItem(p, id, l, pl, pl.ID, running))
		}
		return items
	case pluginTabMarkets:
		return u.marketItems(p, id, l, running)
	}
	shown := raise(t, installedPlugins(l.Plugins), chatPluginKey, func(pl api.ChatPlugin) bool { return pluginUpdatable(pl, l) })
	// An install or uninstall moves a plugin between the tabs: the one unfolded
	// is found by its ID then.
	if open, ok := chatPluginShown(l.Plugins, t.detail); ok && t.detail != "" && open.Installed {
		t.detail = chatPluginKey(open)
	}
	items := make([]panelItem, 0, len(shown))
	for _, pl := range shown {
		items = append(items, u.pluginItem(p, id, l, pl, chatPluginKey(pl), running))
	}
	return items
}

// pluginUpdatable is whether pl has a newer version the provider takes.
func pluginUpdatable(pl api.ChatPlugin, l api.ChatPluginList) bool {
	return pl.Installed && pl.Latest != "" &&
		slices.ContainsFunc(chatPluginActions(pl, l), func(a chatPluginAction) bool { return a.action == api.PluginUpdate })
}

// pluginButton is a's button on target, waiting while running, the key of
// the action still going, is set. What removes is destructive.
func (u *window) pluginButton(p *chatPane, id, key, target string, a chatPluginAction, running string) panelButton {
	b := panelButton{id: key + "|" + a.key(), label: a.label, variant: ui.VariantSecondary,
		busy: running == a.key(), disabled: running != "" && running != a.key(),
		run: func() { u.pluginAct(p, id, a.action, target, a.scope) }}
	if a.removes() {
		b.variant = ui.VariantDestructive
	}
	return b
}

func (u *window) pluginItem(p *chatPane, id string, l api.ChatPluginList, pl api.ChatPlugin, key, running string) panelItem {
	cut := new(bool)
	it := panelItem{key: key, body: pluginBody(pl, cut), more: pluginMore(pl, cut)}
	for _, a := range chatPluginActions(pl, l) {
		b := u.pluginButton(p, id, key, pl.ID, a, running)
		switch {
		case a.action == api.PluginEnable || a.action == api.PluginDisable:
			// the switch's
		case a.action == api.PluginUpdate:
			// only with a newer version to go to
			if pl.Latest != "" {
				it.buttons = append(it.buttons, b)
			}
		case a.removes():
			it.extra = slices.Insert(it.extra, 0, b)
		default:
			it.extra = append(it.extra, b)
		}
	}
	it.toggle = u.pluginToggle(p, id, l, pl, key, running)
	return it
}

// pluginToggle is pl's switch, nil on one not installed and where the
// provider turns no plugin on or off.
func (u *window) pluginToggle(p *chatPane, id string, l api.ChatPluginList, pl api.ChatPlugin, key, running string) *panelToggle {
	if !pl.Installed || !slices.Contains(l.Actions, api.PluginEnable) && !slices.Contains(l.Actions, api.PluginDisable) {
		return nil
	}
	act, tip := api.PluginEnable, i18n.T("chat.plugins.act.enable")
	if pl.Enabled {
		act, tip = api.PluginDisable, i18n.T("chat.plugins.act.disable")
	}
	offered := slices.ContainsFunc(chatPluginActions(pl, l), func(a chatPluginAction) bool { return a.action == act })
	if pl.Fixed && !offered {
		tip = i18n.T("chat.plugins.fixed")
	}
	return &panelToggle{id: "plugin|" + key, on: pl.Enabled, live: offered && running == "", tip: tip,
		run: func() { u.pluginAct(p, id, act, pl.ID, pl.Scope) }}
}

// pluginMeta is what a plugin's row says at its end: where an installed one
// is when that is not the person's own and what it costs, how many installed
// one on offer.
func pluginMeta(pl api.ChatPlugin) string {
	if !pl.Installed {
		if pl.Installs == 0 {
			return ""
		}
		return pluginInstalls(pl.Installs)
	}
	var parts []string
	if pl.Scope == api.PluginScopeProject || pl.Scope == api.PluginScopeLocal {
		parts = append(parts, pluginScopeLabel(pl.Scope))
	}
	if pl.Parts != nil && pl.Parts.Tokens > 0 {
		parts = append(parts, i18n.T("chat.tools.skill.tokens", i18n.Args{"count": pl.Parts.Tokens}))
	}
	return strings.Join(parts, " · ")
}

func pluginScopeLabel(scope string) string {
	switch scope {
	case api.PluginScopeProject:
		return i18n.T("chat.plugins.scope.project")
	case api.PluginScopeLocal:
		return i18n.T("chat.plugins.scope.local")
	}
	return i18n.T("chat.plugins.scope.user")
}

// pluginBody is a plugin's line, the newer version on offer in place of its
// facts. cut is told when its description did not fit.
func pluginBody(pl api.ChatPlugin, cut *bool) func(gtx C, th *ui.Theme) D {
	return func(gtx C, th *ui.Theme) D {
		name := panelName(th, pl.Name, pl.Installed && !pl.Enabled)
		desc := cutLabel(th.Text(ui.TextXS, cleanLine(pl.Description)).Muted(), cut)
		if pl.Latest == "" || !pl.Installed {
			return panelBodyOf(name, desc, pluginMeta(pl))(gtx, th)
		}
		update := i18n.T("chat.plugins.versionTo", i18n.Args{"version": pl.Version, "latest": pl.Latest})
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Flexed(1, func(gtx C) D { return panelBodyOf(name, desc, "")(gtx, th) }),
			ui.Gap(toolsMetaGap),
			layout.Rigid(th.Text(ui.TextXS, update).Mono().In(th.ToneWait).Layout),
		)
	}
}

// pluginMore is an unfolded plugin: its description where its line could not
// hold it, then its version, marketplace, scope, what it brings, and why
// lich's own takes no action.
func pluginMore(pl api.ChatPlugin, cut *bool) func(th *ui.Theme) []layout.Widget {
	return func(th *ui.Theme) []layout.Widget {
		var lines []layout.Widget
		if pl.Description != "" && saidWhole(pl.Description, *cut) {
			lines = append(lines, func(gtx C) D {
				return layout.Inset{Bottom: ui.Space(1)}.Layout(gtx, th.Text(ui.TextXS, pl.Description).Wrapped().Layout)
			})
		}
		if pl.Fixed {
			note := th.Text(ui.TextXS, i18n.T("chat.plugins.fixed")).Muted().Wrapped()
			lines = append(lines, func(gtx C) D { return layout.Inset{Bottom: ui.Space(1)}.Layout(gtx, note.Layout) })
		}
		text := func(label, value string) {
			if value != "" {
				lines = append(lines, panelFact(th, label, th.Text(ui.TextXS, value).Truncated().Layout))
			}
		}
		if pl.Latest != "" {
			text(i18n.T("chat.plugins.fact.version"), i18n.T("chat.plugins.versionNewer", i18n.Args{"version": pl.Version, "latest": pl.Latest}))
		} else {
			text(i18n.T("chat.plugins.fact.version"), pl.Version)
		}
		text(i18n.T("chat.plugins.fact.marketplace"), pl.Marketplace)
		if !pl.Installed {
			if pl.Installs > 0 {
				text(i18n.T("chat.plugins.fact.installs"), pluginInstalls(pl.Installs))
			}
			return lines
		}
		text(i18n.T("chat.plugins.fact.scope"), pluginScopeLabel(pl.Scope))
		if pl.Parts != nil {
			text(i18n.T("chat.plugins.fact.brings"), pluginBrings(*pl.Parts))
		}
		return lines
	}
}

// pluginBrings is what a plugin brings in words, the kinds it has none of
// left out.
func pluginBrings(p api.ChatPluginParts) string {
	var parts []string
	add := func(n int, text string) {
		if n > 0 {
			parts = append(parts, text)
		}
	}
	add(p.Skills, i18n.T("chat.tools.skillCount", i18n.Args{"count": p.Skills}))
	add(p.Agents, i18n.T("chat.plugins.part.agents", i18n.Args{"count": p.Agents}))
	add(p.Hooks, i18n.T("chat.plugins.part.hooks", i18n.Args{"count": p.Hooks}))
	add(p.MCP, i18n.T("chat.plugins.part.mcp", i18n.Args{"count": p.MCP}))
	return strings.Join(parts, " · ")
}

func (u *window) marketItems(p *chatPane, id string, l api.ChatPluginList, running string) []panelItem {
	items := make([]panelItem, 0, len(l.Marketplaces))
	for _, m := range l.Marketplaces {
		key := "market|" + m.Name
		it := panelItem{key: m.Name, more: marketMore(m), body: func(gtx C, th *ui.Theme) D {
			count := i18n.T("chat.plugins.pluginCount", i18n.Args{"count": m.Plugins})
			return panelBody(panelName(th, m.Name, false), th.Text(ui.TextXS, m.Source).Muted(), count)(gtx, th)
		}}
		for _, a := range marketActions(m, l) {
			b := u.pluginButton(p, id, key, m.Name, a, running)
			if a.removes() {
				it.extra = slices.Insert(it.extra, 0, b)
			} else {
				it.extra = append(it.extra, b)
			}
		}
		items = append(items, it)
	}
	return items
}

func marketMore(m api.ChatMarketplace) func(th *ui.Theme) []layout.Widget {
	return func(th *ui.Theme) []layout.Widget {
		return []layout.Widget{
			panelFact(th, i18n.T("chat.plugins.fact.source"), th.Text(ui.TextXS, m.Source).Mono().Truncated().Layout),
			panelFact(th, i18n.T("chat.plugins.fact.plugins"), th.Text(ui.TextXS, i18n.T("chat.plugins.pluginCount", i18n.Args{"count": m.Plugins})).Layout),
		}
	}
}

// pluginsView is the /plugin panel: its title, the Installed, Discover and
// Marketplaces tabs and the tab shown.
func (u *window) pluginsView(gtx C, th *ui.Theme, p *chatPane, sv sessionView) D {
	t := &p.tools
	t.mu.Lock()
	l, note := t.plugins, t.plug.note
	t.mu.Unlock()
	if !l.Reported {
		return toolsEmpty(gtx, th, toolsTitle(t.kind), i18n.T("chat.plugins.none", i18n.Args{"provider": u.providerName(sv)}))
	}
	items := u.pluginItems(p, sv.ID)
	empty, search := i18n.T("chat.plugins.noneInstalled"), false
	var foot layout.Widget
	switch t.plug.tabs.Selected {
	case pluginTabDiscover:
		empty, search = i18n.T("chat.plugins.noneFound"), true
	case pluginTabMarkets:
		empty, foot = i18n.T("chat.plugins.noMarkets"), t.addMarketLine(th)
	}
	var notes []layout.Widget
	if len(items) == 0 {
		notes = append(notes, func(gtx C) D { return toolsNote(gtx, th, empty) })
	}
	if note != "" {
		notes = append(notes, toolsFootNote(th, note))
	}
	head := func(gtx C) D { return t.pluginsHead(gtx, th, l, search) }
	return u.itemList(gtx, th, t, head, items, notes, foot)
}

func (t *chatTools) pluginsHead(gtx C, th *ui.Theme, l api.ChatPluginList, search bool) D {
	installed := len(installedPlugins(l.Plugins))
	tabs := th.Tabs(&t.plug.tabs,
		toolsTab(th, i18n.T("chat.plugins.tab.installed"), installed),
		toolsTab(th, i18n.T("chat.plugins.tab.discover"), 0),
		toolsTab(th, i18n.T("chat.plugins.tab.markets"), len(l.Marketplaces)),
	)
	rows := []layout.FlexChild{layout.Rigid(func(gtx C) D {
		return toolsTabsHead(gtx, th, i18n.T("chat.plugins.title"), func(gtx C) D {
			d := fitTabs(gtx, tabs)
			// The tabs read their clicks as they draw, after the rows of the
			// old one: the next frame draws the new one, from its top.
			if t.plug.tabs.Changed() {
				t.cursor, t.moved, t.focus, t.detail = 0, true, true, ""
				t.mu.Lock()
				t.plug.note = ""
				t.mu.Unlock()
				gtx.Execute(op.InvalidateCmd{})
			}
			return d
		})
	})}
	if search {
		rows = append(rows, layout.Rigid(func(gtx C) D { return toolsSearch(gtx, th, t, i18n.T("chat.plugins.search")) }))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
}

// addMarketLine is the Marketplaces tab's foot: the source to add and its
// button.
func (t *chatTools) addMarketLine(th *ui.Theme) layout.Widget {
	return func(gtx C) D {
		t.mu.Lock()
		running := t.plug.running
		t.mu.Unlock()
		// the field and the button end where the rows' fill does
		return layout.Inset{Top: ui.Space(1.5)}.Layout(gtx, func(gtx C) D {
			in := th.Input(&t.plug.source, i18n.T("chat.plugins.sourceHint"))
			in.Height, in.TextSize = ui.Space(8), ui.TextXS
			b := th.Button(&t.plug.add, i18n.T("chat.plugins.act.marketAdd"))
			b.Variant, b.Size = ui.VariantSecondary, ui.SizeMD
			b.Busy = running == chatPluginAction{action: api.MarketplaceAdd}.key()
			b.Disabled = running != "" && !b.Busy
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Flexed(1, in.Layout), ui.Gap(1.5), layout.Rigid(b.Layout))
		})
	}
}

// pluginInstalls is a plugin's install count as the catalog reads it, short:
// "1.3M installs", the plural picked on the whole number.
func pluginInstalls(n int) string {
	return i18n.T("chat.plugins.installs", i18n.Args{"count": n, "n": compactCount(n, i18n.Current())})
}
