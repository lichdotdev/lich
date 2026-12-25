package main

import (
	"slices"
	"strings"

	"gioui.org/layout"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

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

// mcpOrdered is the servers by group, each in the provider's order.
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

func mcpNeedsPerson(s api.ChatMCPServer) bool {
	return s.Status == api.MCPNeedsAuth || s.Status == api.MCPFailed
}

// mcpActions is what the panel offers on s, of what its provider takes:
// signing in where it lacks one, reconnecting what is on, and turning it on
// or off, but never lich's own server.
func mcpActions(s api.ChatMCPServer, offered []string) []string {
	var acts []string
	add := func(a string, ok bool) {
		if ok && slices.Contains(offered, a) {
			acts = append(acts, a)
		}
	}
	add(api.MCPSignIn, s.Auth == api.MCPNotSignedIn || s.Status == api.MCPNeedsAuth)
	add(api.MCPReconnect, s.Status != api.MCPDisabled)
	add(api.MCPEnable, s.Status == api.MCPDisabled && !s.Fixed)
	add(api.MCPDisable, s.Status != api.MCPDisabled && !s.Fixed)
	return acts
}

func mcpActLabel(a string) string {
	switch a {
	case api.MCPSignIn:
		return i18n.T("chat.tools.act.signIn")
	case api.MCPReconnect:
		return i18n.T("chat.tools.act.reconnect")
	case api.MCPEnable:
		return i18n.T("chat.tools.act.enable")
	}
	return i18n.T("chat.tools.act.disable")
}

// mcpMends is the action that mends a server that needs the person, "" for
// one that does not.
func mcpMends(s api.ChatMCPServer) string {
	switch s.Status {
	case api.MCPNeedsAuth:
		return api.MCPSignIn
	case api.MCPFailed:
		return api.MCPReconnect
	}
	return ""
}

func (u *window) mcpItems(p *chatPane, sv sessionView) []panelItem {
	id := sv.ID
	t := &p.tools
	t.mu.Lock()
	l := t.mcp
	t.mu.Unlock()
	th := u.theme
	servers := raise(t, mcpOrdered(l.Servers), func(s api.ChatMCPServer) string { return s.Name }, mcpNeedsPerson)
	items := make([]panelItem, 0, len(servers))
	group := ""
	for _, s := range servers {
		it := panelItem{key: s.Name, toggle: u.mcpToggle(p, id, s, l.Actions)}
		if g := toolsGroup(s.Scope); !t.raised[s.Name] && g != group {
			group, it.heading = g, toolsGroupLabel(g)
			if s.Config != "" {
				it.path, it.file = s.Config, memoryFilePlace(sv.path, s.Config)
			}
		}
		cut := new(bool)
		it.body = mcpBody(th, s, cut)
		busy := t.waiting("mcp|" + s.Name)
		button := func(a string) panelButton {
			return panelButton{id: "mcp|" + s.Name + "|" + a, label: mcpActLabel(a), variant: ui.VariantSecondary, busy: busy,
				run: func() { u.mcpAct(p, id, s.Name, a) }}
		}
		acts, mends := mcpActions(s, l.Actions), mcpMends(s)
		if slices.Contains(acts, mends) {
			it.buttons = []panelButton{button(mends)}
		}
		if len(s.Tools) > 0 {
			label := i18n.T("chat.tools.act.viewTools")
			if t.showTools {
				label = i18n.T("chat.tools.act.hideTools")
			}
			it.extra = append(it.extra, panelButton{id: "mcp|" + s.Name + "|tools", label: label, variant: ui.VariantGhost,
				run: func() { t.showTools = !t.showTools }})
		}
		for _, a := range acts {
			if a != mends && a != api.MCPEnable && a != api.MCPDisable {
				it.extra = append(it.extra, button(a))
			}
		}
		it.more = u.mcpMore(t, sv.path, s, cut)
		items = append(items, it)
	}
	return items
}

// mcpToggle is s's switch, nil where the provider turns no server on or off.
func (u *window) mcpToggle(p *chatPane, id string, s api.ChatMCPServer, offered []string) *panelToggle {
	if !slices.Contains(offered, api.MCPEnable) && !slices.Contains(offered, api.MCPDisable) {
		return nil
	}
	on := s.Status != api.MCPDisabled
	act := api.MCPDisable
	if !on {
		act = api.MCPEnable
	}
	tg := &panelToggle{id: "mcp|" + s.Name, on: on, live: slices.Contains(mcpActions(s, offered), act), tip: mcpActLabel(act),
		run: func() { u.mcpAct(p, id, s.Name, act) }}
	if s.Fixed {
		tg.tip = i18n.T("chat.tools.fixed")
	}
	return tg
}

// mcpAct runs action on server, opens the page a sign-in leaves, and reads
// the servers again.
func (u *window) mcpAct(p *chatPane, id, server, action string) {
	u.toolsCall(p, id, "mcp|"+server, func() error {
		res, err := u.client.For(id).ChatMCPAct(u.ctx, id, server, action)
		if err == nil && res.AuthURL != "" {
			openLink(u.client, func(t ui.Toast) { u.toaster.Show(t) }, res.AuthURL)
		}
		return err
	})
}

// mcpBody is a server's line: what needs the person in words, a failure's
// error, and its tools once connected. cut is told when the error did not fit.
func mcpBody(th *ui.Theme, s api.ChatMCPServer, cut *bool) func(gtx C, th *ui.Theme) D {
	return func(gtx C, th *ui.Theme) D {
		meta := ""
		if s.Status == api.MCPConnected {
			meta = i18n.T("chat.tools.toolCount", i18n.Args{"count": len(s.Tools)})
		}
		desc := th.Text(ui.TextXS, "").Muted()
		switch s.Status {
		case api.MCPNeedsAuth:
			desc = th.Text(ui.TextXS, i18n.T("chat.tools.status.needsAuth")).In(th.ToneWait)
		case api.MCPPending:
			desc = th.Text(ui.TextXS, i18n.T("chat.tools.status.pending")).Muted()
		case api.MCPFailed:
			desc = th.Text(ui.TextXS, i18n.T("chat.tools.status.failed")).In(th.Destructive)
			if s.Error != "" {
				desc = th.Text(ui.TextXS, cleanLine(s.Error)).Mono().In(th.Destructive)
			}
		}
		line := desc.Truncated().Layout
		if s.Status == api.MCPFailed && s.Error != "" {
			line = cutLabel(desc, cut)
		}
		return panelBodyOf(panelName(th, s.Name, s.Status == api.MCPDisabled), line, meta)(gtx, th)
	}
}

func (u *window) mcpView(gtx C, th *ui.Theme, p *chatPane, sv sessionView) D {
	t := &p.tools
	t.mu.Lock()
	l := t.mcp
	t.mu.Unlock()
	if !l.Reported {
		return toolsEmpty(gtx, th, toolsTitle(t.kind), i18n.T("chat.tools.mcpNone", i18n.Args{"provider": u.providerName(sv)}))
	}
	items := u.mcpItems(p, sv)
	var notes []layout.Widget
	if len(items) == 0 {
		notes = append(notes, func(gtx C) D { return toolsNote(gtx, th, i18n.T("chat.tools.noServers")) })
	}
	head := func(gtx C) D { return toolsHead(gtx, th, i18n.T("chat.tools.mcpTitle"), "", nil) }
	return u.itemList(gtx, th, t, head, items, notes, nil)
}

// mcpMore is an unfolded server's facts, its error whole and selectable where
// its line could not hold it, and its tools once asked for.
func (u *window) mcpMore(t *chatTools, checkout string, s api.ChatMCPServer, cut *bool) func(th *ui.Theme) []layout.Widget {
	return func(th *ui.Theme) []layout.Widget {
		var lines []layout.Widget
		text := func(label, value string, mono bool) {
			if value == "" {
				return
			}
			l := th.Text(ui.TextXS, value)
			if mono {
				l = l.Mono()
			}
			lines = append(lines, panelFact(th, label, l.Truncated().Layout))
		}
		switch s.Auth {
		case api.MCPSignedIn:
			text(i18n.T("chat.tools.fact.auth"), i18n.T("chat.tools.auth.signedIn"), false)
		case api.MCPNotSignedIn:
			text(i18n.T("chat.tools.fact.auth"), i18n.T("chat.tools.auth.notSignedIn"), false)
		}
		text(i18n.T("chat.tools.fact.version"), s.Version, false)
		text(i18n.T("chat.tools.fact.target"), s.Target, true)
		// a file reads in mono as the target does; the group a server falls in
		// when no file is known is a word
		if s.Config != "" {
			shown := memoryFilePlace(checkout, s.Config)
			value := th.Text(ui.TextXS, shown).Mono().Truncated().Layout
			lines = append(lines, panelFact(th, i18n.T("chat.tools.fact.config"), u.pathTip(th, t, s.Config, shown, value)))
		} else {
			text(i18n.T("chat.tools.fact.config"), toolsGroupLabel(toolsGroup(s.Scope)), false)
		}
		if s.Status != api.MCPFailed {
			text(i18n.T("chat.tools.fact.tools"), i18n.T("chat.tools.toolCount", i18n.Args{"count": len(s.Tools)}), false)
		}
		if saidWhole(s.Error, *cut) {
			lines = append(lines, func(gtx C) D {
				return layout.Inset{Top: ui.Space(1)}.Layout(gtx, func(gtx C) D {
					return t.md.LayoutCompact(gtx, th, "mcp|"+s.Name, verbatim(s.Error))
				})
			})
		}
		if t.showTools {
			for _, tool := range s.Tools {
				lines = append(lines, mcpToolLine(th, tool))
			}
		}
		return lines
	}
}

// verbatim is s as a Markdown code block, fenced past any backticks it holds.
func verbatim(s string) string {
	fence := "```"
	for strings.Contains(s, fence) {
		fence += "`"
	}
	return fence + "\n" + s + "\n" + fence
}

// panelFact is an unfolded row's fact: a muted label and its value, on the
// card's own inset.
func panelFact(th *ui.Theme, label string, value layout.Widget) layout.Widget {
	return func(gtx C) D {
		return layout.Inset{Top: ui.Space(1), Bottom: ui.Space(1)}.Layout(gtx, func(gtx C) D {
			// baseline: a value that wraps keeps its label on its first line
			return layout.Flex{Alignment: layout.Baseline}.Layout(gtx,
				layout.Rigid(func(gtx C) D {
					gtx.Constraints.Min.X = gtx.Dp(toolsLabelW)
					gtx.Constraints.Max.X = gtx.Constraints.Min.X
					return th.Text(ui.TextXS, label).Muted().Wrapped().Layout(gtx)
				}),
				ui.Gap(2),
				layout.Flexed(1, value),
			)
		})
	}
}

func mcpToolLine(th *ui.Theme, tool api.ChatMCPTool) layout.Widget {
	return func(gtx C) D {
		return layout.Inset{Top: ui.Space(0.5)}.Layout(gtx, func(gtx C) D {
			return layout.Flex{Alignment: layout.Baseline}.Layout(gtx,
				layout.Rigid(th.Text(ui.TextXS, tool.Name).Mono().Layout),
				ui.Gap(2),
				layout.Flexed(1, th.Text(ui.TextXS, cleanLine(tool.Description)).Muted().Truncated().Layout),
			)
		})
	}
}
