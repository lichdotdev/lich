package main

import (
	"strings"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

// ruleColumnW is the room a rule's text takes, so their readings start on one
// column.
var ruleColumnW = ui.Space(52)

// permissionItems is the rows of the /permissions tab shown, the row that
// adds a rule after them and its form unfolded under it. A provider that
// reports no rules lists its modes instead.
func (u *window) permissionItems(p *chatPane, sv sessionView) []panelItem {
	t := &p.tools
	t.mu.Lock()
	l, saved, running := t.set.perms, t.set.saved, t.set.running
	t.set.saved = false
	t.mu.Unlock()
	if saved {
		t.set.rule.SetText("")
		t.detail, t.focus = "", true
	}
	if !l.Reported {
		return u.modeItems(p, sv)
	}
	if t.set.tabs.Selected == permTabFolders {
		return nil
	}
	rules := tabRules(l, permTabBehaviors[t.set.tabs.Selected])
	items := make([]panelItem, 0, len(rules))
	for _, r := range rules {
		items = append(items, u.ruleItem(p, sv.ID, r, running))
	}
	if len(l.Destinations) == 0 {
		return items
	}
	return append(items, u.addRuleItems(p, sv.ID, l.Destinations, len(items), running)...)
}

func (u *window) ruleItem(p *chatPane, id string, r api.ChatPermissionRule, running bool) panelItem {
	it := panelItem{key: ruleKey(r), body: ruleBody(r), more: ruleMore(r)}
	if r.Removable && !r.Ignored {
		it.extra = []panelButton{{id: "rule|" + it.key, label: i18n.T("chat.permissions.remove"), variant: ui.VariantDestructive, busy: running,
			run: func() {
				u.permissionAct(p, id, api.ChatPermissionActOptions{Action: api.PermissionRemove, Behavior: r.Behavior, Rule: r.Rule, Source: r.Source})
			}}}
	}
	return it
}

func ruleBody(r api.ChatPermissionRule) func(gtx C, th *ui.Theme) D {
	return func(gtx C, th *ui.Theme) D {
		name := th.Text(ui.TextXS, cleanLine(r.Rule)).Mono()
		if r.Ignored {
			name = name.Muted()
		}
		column := min(gtx.Dp(ruleColumnW), int(float32(gtx.Constraints.Max.X)*toolsSubShare))
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx C) D {
				gtx.Constraints.Min.X, gtx.Constraints.Max.X = column, column
				return name.Truncated().Layout(gtx)
			}),
			ui.Gap(2),
			layout.Flexed(1, th.Text(ui.TextXS, cleanLine(r.Description)).Muted().Truncated().Layout),
			ui.Gap(toolsMetaGap),
			layout.Rigid(th.Text(ui.TextXS, permSourceLabel(r.Source)).Muted().Layout),
		)
	}
}

// ruleMore is a rule unfolded: its text whole, as the settings file holds it
// and Remove names it, what it means, where it comes from and why it cannot
// be removed.
func ruleMore(r api.ChatPermissionRule) func(th *ui.Theme) []layout.Widget {
	return func(th *ui.Theme) []layout.Widget {
		wrapped := func(l ui.LabelStyle) layout.Widget {
			return func(gtx C) D {
				return layout.Inset{Bottom: ui.Space(1)}.Layout(gtx, l.Wrapped().Layout)
			}
		}
		lines := []layout.Widget{wrapped(th.Text(ui.TextXS, r.Rule).Mono())}
		if r.Description != "" {
			lines = append(lines, panelFact(th, i18n.T("chat.permissions.fact.means"), th.Text(ui.TextXS, r.Description).Wrapped().Layout))
		}
		lines = append(lines, panelFact(th, i18n.T("chat.permissions.fact.source"), th.Text(ui.TextXS, permSourceLabel(r.Source)).Layout))
		switch {
		case r.Ignored:
			lines = append(lines, wrapped(th.Text(ui.TextXS, i18n.T("chat.permissions.ignored")).Muted()))
		case !r.Removable:
			lines = append(lines, wrapped(th.Text(ui.TextXS, i18n.T("chat.permissions.readOnly")).Muted()))
		}
		return lines
	}
}

// addRuleItems is the row that adds a rule and, unfolded, a row per file the
// rule typed can be saved in, Enter or a click saving it there. first is
// where the adding row stands in the list.
func (u *window) addRuleItems(p *chatPane, id string, dests []string, first int, running bool) []panelItem {
	t := &p.tools
	toggle := func() {
		t.unfold(panelAddDetail)
		if t.detail == panelAddDetail {
			t.cursor, t.moved = first+1, true
		}
	}
	add := panelItem{key: panelAddDetail, click: toggle, enter: toggle, body: addBody(i18n.T("chat.permissions.add")),
		more: func(th *ui.Theme) []layout.Widget { return u.ruleForm(th, t) }}
	items := []panelItem{add}
	if t.detail != panelAddDetail {
		return items
	}
	for i, d := range dests {
		save := func() {
			if rule := strings.TrimSpace(t.set.rule.Text()); rule != "" && !running {
				u.permissionAct(p, id, api.ChatPermissionActOptions{Action: api.PermissionAdd, Behavior: permTabBehaviors[t.set.tabs.Selected], Rule: rule, Source: d})
			}
		}
		it := panelItem{click: save, enter: save, body: func(gtx C, th *ui.Theme) D {
			who, file := permDestination(d)
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Flexed(1, func(gtx C) D {
					return panelBody(panelName(th, permSourceLabel(d), false), th.Text(ui.TextXS, who).Muted(), "")(gtx, th)
				}),
				ui.Gap(toolsMetaGap),
				layout.Rigid(th.Text(ui.TextXS, file).Mono().Muted().Layout),
			)
		}}
		if i == 0 {
			it.heading = i18n.T("chat.permissions.saveIn")
		}
		items = append(items, it)
	}
	return items
}

// ruleForm is the field of the rule to add, under what the rule will do.
func (u *window) ruleForm(th *ui.Theme, t *chatTools) []layout.Widget {
	title := i18n.T("chat.permissions.addTitle.allow")
	switch permTabBehaviors[min(t.set.tabs.Selected, len(permTabBehaviors)-1)] {
	case api.PermissionAsk:
		title = i18n.T("chat.permissions.addTitle.ask")
	case api.PermissionDeny:
		title = i18n.T("chat.permissions.addTitle.deny")
	}
	return []layout.Widget{
		th.Text(ui.TextXS, title).Muted().Layout,
		func(gtx C) D {
			return layout.Inset{Top: ui.Space(1)}.Layout(gtx, func(gtx C) D {
				in := th.Input(&t.set.rule, i18n.T("chat.permissions.ruleHint"))
				in.Height, in.TextSize, in.Mono = ui.Space(8), ui.TextXS, true
				return in.Layout(gtx)
			})
		},
	}
}

// addBody is the line of a row that adds to the list.
func addBody(label string) func(gtx C, th *ui.Theme) D {
	return func(gtx C, th *ui.Theme) D {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx C) D { return icTabNew.Layout(gtx, ui.Space(3.5), th.MutedForeground) }),
			ui.Gap(2),
			layout.Rigid(th.Text(ui.TextXS, label).Weight(font.Medium).Muted().Layout),
		)
	}
}

// modeItems is Codex's /permissions: its modes, the one in force checked and
// a dangerous one marked, as the mode chip's menu has them. A pick is set from
// the next message on and shuts the panel, as its TUI's picker does; nothing
// while a turn runs, as the mode chip.
func (u *window) modeItems(p *chatPane, sv sessionView) []panelItem {
	opt, ok := u.model.chat.optionOf(sv.ID, api.OptionMode)
	if !ok {
		return nil
	}
	items := make([]panelItem, len(opt.Choices))
	for i, c := range opt.Choices {
		pick := func() {
			if !u.chatBusy(sv.ID) {
				u.setChatOption(sv.ID, opt.ID, c.ID)
				p.tools.shut()
			}
		}
		items[i] = panelItem{click: pick, enter: pick, body: func(gtx C, th *ui.Theme) D {
			glyph := pickerCheck(th, c.ID == opt.Current)
			if c.Danger && c.ID != opt.Current {
				glyph = func(gtx C) D { return rainbowBolt(th)(gtx, toolsGlyph) }
			}
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(glyph), ui.Gap(2), layout.Flexed(1, th.Text(ui.TextSM, modeLabel(sv.Kind, c)).Layout))
		}}
	}
	return items
}

// permissionsView is the /permissions panel: the Allow, Ask, Deny and Folders
// tabs and the tab shown; Codex's modes for a provider that reports no rules.
func (u *window) permissionsView(gtx C, th *ui.Theme, p *chatPane, sv sessionView) D {
	t := &p.tools
	t.mu.Lock()
	l, note := t.set.perms, t.set.note
	t.mu.Unlock()
	if !l.Reported {
		return u.modesView(gtx, th, p, sv)
	}
	items := u.permissionItems(p, sv)
	var notes []layout.Widget
	if t.set.tabs.Selected == permTabFolders {
		notes = folderLines(th, l)
	} else if len(tabRules(l, permTabBehaviors[t.set.tabs.Selected])) == 0 {
		notes = []layout.Widget{func(gtx C) D { return toolsNote(gtx, th, i18n.T("chat.permissions.noRules")) }}
	}
	var foot []string
	if note != "" {
		foot = append(foot, note)
	}
	if l.Locked {
		foot = append(foot, i18n.T("chat.permissions.locked"))
	}
	if len(l.Errors) > 0 {
		foot = append(foot, i18n.T("chat.permissions.skipped", i18n.Args{"files": strings.Join(l.Errors, "; ")}))
	}
	head := func(gtx C) D { return t.permissionsHead(gtx, th, l) }
	return u.itemList(gtx, th, t, head, items, notes, footNotes(th, foot))
}

func (u *window) modesView(gtx C, th *ui.Theme, p *chatPane, sv sessionView) D {
	t := &p.tools
	if _, ok := u.model.chat.optionOf(sv.ID, api.OptionMode); !ok {
		return toolsEmpty(gtx, th, toolsTitle(t.kind), i18n.T("chat.permissions.none", i18n.Args{"provider": u.providerName(sv)}))
	}
	head := func(gtx C) D { return toolsHead(gtx, th, i18n.T("chat.permissions.title"), "", nil) }
	var foot layout.Widget
	if u.chatBusy(sv.ID) {
		foot = toolsFootNote(th, i18n.T("chat.option.busy"))
	}
	return u.itemList(gtx, th, t, head, u.modeItems(p, sv), nil, foot)
}

func (t *chatTools) permissionsHead(gtx C, th *ui.Theme, l api.ChatPermissionList) D {
	tabs := th.Tabs(&t.set.tabs,
		toolsTab(th, i18n.T("chat.permissions.tab.allow"), len(tabRules(l, api.PermissionAllow))),
		toolsTab(th, i18n.T("chat.permissions.tab.ask"), len(tabRules(l, api.PermissionAsk))),
		toolsTab(th, i18n.T("chat.permissions.tab.deny"), len(tabRules(l, api.PermissionDeny))),
		toolsTab(th, i18n.T("chat.permissions.tab.folders"), len(l.Folders)),
	)
	return toolsTabsHead(gtx, th, i18n.T("chat.permissions.title"), func(gtx C) D {
		d := fitTabs(gtx, tabs)
		if t.set.tabs.Changed() {
			t.cursor, t.moved, t.focus, t.detail = 0, true, true, ""
			t.mu.Lock()
			t.set.note = ""
			t.mu.Unlock()
			gtx.Execute(op.InvalidateCmd{})
		}
		return d
	})
}

// folderLines is the folder the session started in, then those it may also
// work in, each with where it was granted.
func folderLines(th *ui.Theme, l api.ChatPermissionList) []layout.Widget {
	lines := []layout.Widget{folderLine(th, l.Cwd, i18n.T("chat.permissions.startedIn"))}
	for _, f := range l.Folders {
		lines = append(lines, folderLine(th, f.Path, permSourceLabel(f.Source)))
	}
	return lines
}

func folderLine(th *ui.Theme, path, meta string) layout.Widget {
	return func(gtx C) D {
		return layout.Inset{Left: ui.Space(2), Right: ui.Space(2)}.Layout(gtx, func(gtx C) D {
			gtx.Constraints.Min.Y = gtx.Dp(panelRowH)
			return layout.W.Layout(gtx, func(gtx C) D {
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
					layout.Flexed(1, th.Text(ui.TextXS, path).Mono().Truncated().Layout),
					ui.Gap(toolsMetaGap),
					layout.Rigid(th.Text(ui.TextXS, meta).Muted().Layout),
				)
			})
		})
	}
}

// footNotes is the muted notes under a list, nil when there are none.
func footNotes(th *ui.Theme, notes []string) layout.Widget {
	if len(notes) == 0 {
		return nil
	}
	return func(gtx C) D {
		children := make([]layout.FlexChild, len(notes))
		for i, n := range notes {
			children[i] = layout.Rigid(toolsFootNote(th, n))
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	}
}
