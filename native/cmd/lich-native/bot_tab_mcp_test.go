package main

import (
	"image"
	"testing"

	"gioui.org/layout"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/ui"
)

// mcpRig draws the Access sub-tab of a bot with every git switch on, where
// the library's servers moved from Files (mockup "Bot – permissions and
// memory diff").
func mcpRig(tab *botTab) *frameRig {
	if tab.bots == nil {
		tab.bots = new(botsStore)
	}
	bot := api.Bot{SessionID: "s1", Git: api.BotGit{Push: true, Tag: true, Merge: true}}
	return newFrameRig(image.Pt(440, 420), func(gtx C, th *ui.Theme) {
		rows := tab.accessRows(th, "s1", bot)
		children := make([]layout.FlexChild, len(rows))
		for i, r := range rows {
			children[i] = layout.Rigid(r)
		}
		layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	})
}

// The Access sub-tab lists the library's servers under their label, a
// Settings-wide one saying so, and the chat-only line for a provider whose
// terminal takes none.
func TestBotAccessListsMCPServers(t *testing.T) {
	tab := &botTab{
		id: "s1", artifacts: newArtifactsTab(new(artifactStore)), providers: newProviderBook(nil, func() {}),
		session: func(string) (sessionView, bool) {
			return sessionView{Kind: "antigravity"}, true
		},
		home: api.BotFiles{MCPChatOnly: true, MCP: []api.BotMCPServer{
			{Name: "gockup", Command: "gockup mcp", On: true},
			{Name: "postgres", Command: "npx pg", On: true, Everywhere: true},
		}},
	}
	rig := mcpRig(tab)
	rig.frame()
	for _, want := range []string{"MCP SERVERS", "antigravity takes these only in the chat view", "gockup", "gockup mcp", "postgres", "On for every session in Settings"} {
		rig.at(t, want)
	}
}

// With no server in the library the section points to Settings, and the
// link opens it.
func TestBotAccessMCPNoneOpensSettings(t *testing.T) {
	opened := 0
	tab := &botTab{
		id: "s1", artifacts: newArtifactsTab(new(artifactStore)),
		session:         func(string) (sessionView, bool) { return sessionView{}, false },
		openMCPSettings: func() { opened++ },
		home:            api.BotFiles{MCP: []api.BotMCPServer{}},
	}
	rig := mcpRig(tab)
	rig.frame()
	rig.at(t, "None in the library yet.")
	rig.click(t, rig.at(t, "Add one in Settings"))
	if opened != 1 {
		t.Fatalf("Settings opened %d times, want once", opened)
	}
}

// A provider that takes none of the bot's servers on this system says so.
func TestBotAccessMCPNoneHere(t *testing.T) {
	tab := &botTab{
		id: "s1", artifacts: newArtifactsTab(new(artifactStore)), providers: newProviderBook(nil, func() {}),
		session: func(string) (sessionView, bool) { return sessionView{Kind: "crush"}, true },
		home:    api.BotFiles{MCPNone: true, MCP: []api.BotMCPServer{{Name: "gockup", Command: "gockup mcp"}}},
	}
	rig := mcpRig(tab)
	rig.frame()
	rig.at(t, "crush takes none of these on Windows")
}
