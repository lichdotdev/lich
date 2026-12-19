package main

import (
	"context"

	"gioui.org/layout"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
	"github.com/lichdotdev/lich/native/ui/icons"
)

var (
	icBotMCP      = icons.Lucide("plug")
	icBotChatOnly = icons.Lucide("message-square")
	icBotNoMCP    = icons.Lucide("ban")
)

// botMCPState is what the Files sub-tab's MCP servers hold between frames:
// a switch per server, the Settings link, and whether a switch changed since
// the bot came on screen, which is when the footnote shows.
type botMCPState struct {
	switches map[string]*ui.SwitchState
	settings ui.Clickable
	changed  bool
	// reads is the library load the rows were read after.
	reads int
}

func (m *botMCPState) switchOf(name string) *ui.SwitchState {
	if m.switches == nil {
		m.switches = map[string]*ui.SwitchState{}
	}
	sw, ok := m.switches[name]
	if !ok {
		sw = new(ui.SwitchState)
		m.switches[name] = sw
	}
	return sw
}

// mcpRows are the library's MCP servers under their label, each switched for
// this bot: the line saying a chat-only provider's terminal gets none, the
// way to the library when it holds none, and the footnote once one changed.
// Nothing before the backend answered, rather than a library that looks empty.
func (t *botTab) mcpRows(th *ui.Theme, id string, home api.BotFiles) []layout.Widget {
	t.followLibrary(id)
	if home.MCP == nil {
		return nil
	}
	rows := []layout.Widget{func(gtx C) D { return artifactGroupLabel(gtx, th, i18n.T("bots.tab.mcp")) }}
	if home.MCPNone {
		if sv, ok := t.session(id); ok {
			name := t.providers.nameOf(sv.Kind)
			rows = append(rows, func(gtx C) D {
				return t.mcpGap(gtx, th, icBotNoMCP, i18n.T("bots.tab.mcpNoneHere", i18n.Args{"provider": name}))
			})
		}
	}
	if home.MCPChatOnly {
		if sv, ok := t.session(id); ok && sv.View != api.ViewChat {
			name := t.providers.nameOf(sv.Kind)
			rows = append(rows, func(gtx C) D {
				return t.mcpGap(gtx, th, icBotChatOnly, i18n.T("bots.tab.mcpChatOnly", i18n.Args{"provider": name}))
			})
		}
	}
	if len(home.MCP) == 0 {
		return append(rows, func(gtx C) D { return t.mcpNone(gtx, th) })
	}
	for _, sv := range home.MCP {
		rows = append(rows, func(gtx C) D { return t.mcpRow(gtx, th, id, sv) })
	}
	if t.mcp.changed {
		rows = append(rows, th.Footnote(i18n.T("bots.tab.mcpNextStart")).Layout)
	}
	return rows
}

// mcpGap is the amber line saying where the bot's agent takes none of them.
func (t *botTab) mcpGap(gtx C, th *ui.Theme, ic *icons.Icon, text string) D {
	return layout.Inset{Left: rowInset, Right: ui.Space(1), Bottom: ui.Space(1)}.Layout(gtx, func(gtx C) D {
		glyph := func(gtx C) D { return ic.Layout(gtx, ui.Space(3.5), th.ToneWait) }
		return th.Stat(gtx, glyph, text, th.ToneWait)
	})
}

// followLibrary reads the bot's servers again once the library changed, so a
// server Settings turned on or off for everyone shows as it is now.
func (t *botTab) followLibrary(id string) {
	if t.libraryReads == nil {
		return
	}
	if reads := t.libraryReads(); reads != t.mcp.reads {
		t.mcp.reads = reads
		c := t.client(id)
		go func() {
			t.readHome(c, id)
			t.invalidate()
		}()
	}
}

func (t *botTab) mcpNone(gtx C, th *ui.Theme) D {
	if t.mcp.settings.Clicked(gtx) && t.openMCPSettings != nil {
		t.openMCPSettings()
	}
	return layout.Inset{Left: rowInset, Right: ui.Space(1)}.Layout(gtx, func(gtx C) D {
		return layout.Flex{Alignment: layout.Baseline}.Layout(gtx,
			layout.Rigid(th.Text(ui.TextXS, i18n.T("bots.tab.mcpNone")).Muted().Layout),
			ui.Gap(1.5),
			layout.Rigid(func(gtx C) D { return th.HoverLink(gtx, &t.mcp.settings, i18n.T("bots.tab.mcpAddInSettings")) }),
		)
	})
}

// mcpRow is one server: its name and command, or that Settings hands it to
// every session, which locks its switch on.
func (t *botTab) mcpRow(gtx C, th *ui.Theme, id string, sv api.BotMCPServer) D {
	sw := t.mcp.switchOf(sv.Name)
	if sw.Update(gtx) && !sv.Everywhere {
		t.switchMCP(id, sv.Name, sw.Value)
	} else {
		sw.Value = sv.On
	}
	detail := sv.Command
	if sv.Everywhere {
		detail = i18n.T("bots.tab.mcpEverywhere")
	}
	e := homeEntry{name: sv.Name, detail: detail}
	gtx.Constraints.Min.X = gtx.Constraints.Max.X
	h := gtx.Dp(artifactRowHeight)
	gtx.Constraints.Min.Y, gtx.Constraints.Max.Y = h, h
	return layout.Inset{Left: rowInset, Right: ui.Space(1.5)}.Layout(gtx, func(gtx C) D {
		gtx.Constraints.Min.Y = h
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(inNodeColumn(func(gtx C) D { return icBotMCP.Layout(gtx, ui.Space(3.5), th.MutedForeground) })),
			ui.Gap(1.5),
			layout.Flexed(1, func(gtx C) D { return homeLabel(gtx, th, e, api.BotFileDiff{}, false) }),
			ui.Gap(1),
			layout.Rigid(func(gtx C) D {
				s := th.Switch(sw)
				s.Disabled = sv.Everywhere
				return s.Layout(gtx)
			}),
		)
	})
}

// switchMCP shows the switch where it was put at once and tells the backend,
// then reads the bot's servers back, which a refusal sets right again.
func (t *botTab) switchMCP(id, name string, on bool) {
	t.mcp.changed = true
	t.mu.Lock()
	for i := range t.home.MCP {
		if t.home.MCP[i].Name == name {
			t.home.MCP[i].On = on
		}
	}
	t.mu.Unlock()
	t.do(id, func(ctx context.Context, c *backend.Client) error {
		err := c.SetBotMCP(ctx, id, name, on)
		t.readHome(c, id)
		t.invalidate()
		return err
	})
}
