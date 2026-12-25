package main

import (
	"slices"
	"strings"

	"gioui.org/layout"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

// The groups /skills files a skill in, in the order they are drawn.
const (
	skillsProject = iota
	skillsUser
	skillsPlugin
	skillsOther
	skillsBuiltIn
)

// skillGroup is where a skill's source files it: each provider has its own
// words for the project's, the person's and its own.
func skillGroup(source string) int {
	switch source {
	case "project", "projectSettings", "localSettings", "repo":
		return skillsProject
	case "user", "userSettings":
		return skillsUser
	case "plugin":
		return skillsPlugin
	case "system", "built-in", "bundled":
		return skillsBuiltIn
	}
	return skillsOther
}

func skillGroupLabel(g int) string {
	switch g {
	case skillsProject:
		return i18n.T("chat.tools.group.project")
	case skillsUser:
		return i18n.T("chat.tools.group.user")
	case skillsPlugin:
		return i18n.T("chat.tools.group.plugins")
	case skillsBuiltIn:
		return i18n.T("chat.tools.group.builtIn")
	}
	return i18n.T("chat.tools.group.misc")
}

// shownSkills is the skills the search holds, by group and in each by name or
// by what they cost.
func (t *chatTools) shownSkills(all []api.ChatSkill) []api.ChatSkill {
	q := strings.ToLower(strings.TrimSpace(t.query.Text()))
	shown := slices.DeleteFunc(slices.Clone(all), func(s api.ChatSkill) bool {
		return q != "" && !strings.Contains(strings.ToLower(s.Name), q)
	})
	slices.SortStableFunc(shown, func(a, b api.ChatSkill) int {
		if d := skillGroup(a.Source) - skillGroup(b.Source); d != 0 || !t.byTokens {
			return d
		}
		return b.Tokens - a.Tokens
	})
	return shown
}

// skillMeta is what a skill's line says at its end: how it is offered when not
// plainly on, and what it costs.
func skillMeta(s api.ChatSkill) string {
	var parts []string
	switch s.State {
	case api.SkillNameOnly:
		parts = append(parts, i18n.T("chat.tools.skill.nameOnly"))
	case api.SkillUserInvocableOnly:
		parts = append(parts, i18n.T("chat.tools.skill.userOnly"))
	}
	if s.Tokens > 0 {
		parts = append(parts, i18n.T("chat.tools.skill.tokens", i18n.Args{"count": s.Tokens}))
	}
	return strings.Join(parts, " · ")
}

// skillLocked is why a skill cannot be turned, "" when it can.
func skillLocked(s api.ChatSkill) string {
	switch s.Locked {
	case "":
		return ""
	case "author":
		return i18n.T("chat.tools.lock.author")
	case "plugin":
		return i18n.T("chat.tools.lock.plugin") + ". " + i18n.T("chat.tools.pluginSkills")
	case "policy":
		return i18n.T("chat.tools.lock.policy")
	}
	return i18n.T("chat.tools.lock.any")
}

func (u *window) skillItems(p *chatPane, id string) []panelItem {
	t := &p.tools
	t.mu.Lock()
	l := t.skills
	t.mu.Unlock()
	shown := t.shownSkills(l.Skills)
	items := make([]panelItem, 0, len(shown))
	group := -1
	for _, s := range shown {
		on := s.State != api.SkillOff
		tg := &panelToggle{id: "skill|" + s.Name, on: on, live: s.Locked == "", tip: skillLocked(s),
			run: func() { u.toggleSkill(p, id, s) }}
		if tg.live {
			tg.tip = i18n.T("chat.plugins.act.enable")
			if on {
				tg.tip = i18n.T("chat.plugins.act.disable")
			}
		}
		it := panelItem{key: s.Name, toggle: tg, more: skillMore(s), enter: func() { u.toggleSkill(p, id, s) },
			body: func(gtx C, th *ui.Theme) D {
				desc := th.Text(ui.TextXS, cleanLine(s.Description)).Muted()
				return panelBody(panelName(th, s.Name, !on), desc, skillMeta(s))(gtx, th)
			}}
		if g := skillGroup(s.Source); g != group {
			group, it.heading = g, skillGroupLabel(g)
		}
		items = append(items, it)
	}
	return items
}

// skillMore is an unfolded skill: its description whole and, on one that is
// locked, why.
func skillMore(s api.ChatSkill) func(th *ui.Theme) []layout.Widget {
	return func(th *ui.Theme) []layout.Widget {
		var lines []layout.Widget
		for _, text := range []string{s.Description, skillLocked(s)} {
			if text != "" {
				lines = append(lines, func(gtx C) D {
					return layout.Inset{Bottom: ui.Space(1)}.Layout(gtx, th.Text(ui.TextXS, text).Muted().Wrapped().Layout)
				})
			}
		}
		return lines
	}
}

// toggleSkill turns s on when it is off and off otherwise, and reads the
// skills again.
func (u *window) toggleSkill(p *chatPane, id string, s api.ChatSkill) {
	if s.Locked != "" {
		return
	}
	u.toolsCall(p, id, "skill|"+s.Name, func() error {
		return u.client.For(id).ChatSetSkill(u.ctx, id, s.Name, s.State == api.SkillOff)
	})
}

func (u *window) skillsView(gtx C, th *ui.Theme, p *chatPane, sv sessionView) D {
	t := &p.tools
	t.mu.Lock()
	l := t.skills
	t.mu.Unlock()
	if !l.Reported {
		return toolsEmpty(gtx, th, toolsTitle(t.kind), i18n.T("chat.tools.skillsNone", i18n.Args{"provider": u.providerName(sv)}))
	}
	items := u.skillItems(p, sv.ID)
	var notes []layout.Widget
	if len(items) == 0 {
		note := i18n.T("chat.tools.noSkillMatch")
		if len(l.Skills) == 0 {
			note = i18n.T("chat.tools.noSkills")
		}
		notes = append(notes, func(gtx C) D { return toolsNote(gtx, th, note) })
	}
	return u.itemList(gtx, th, t, t.skillsHead(th, l.Skills), items, notes, nil)
}

// skillsHead is the panel's title, the sort control where a skill tells its
// cost, and the search under them.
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
	return func(gtx C) D {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx C) D { return toolsHead(gtx, th, i18n.T("chat.tools.skillsTitle"), "", sort) }),
			layout.Rigid(func(gtx C) D { return toolsSearch(gtx, th, t, i18n.T("chat.tools.search")) }),
		)
	}
}

// toolsSearch is a panel's search: a bare row of it, its glyph on the rows'
// column.
func toolsSearch(gtx C, th *ui.Theme, t *chatTools, hint string) D {
	in := th.Input(&t.query, hint)
	in.Bare, in.Height, in.TextSize = true, pickerRowH, ui.TextXS
	in.Leading, in.LeadingSize = icSearch, ui.Space(3.5)
	return layout.Inset{Bottom: ui.Space(2)}.Layout(gtx, in.Layout)
}
