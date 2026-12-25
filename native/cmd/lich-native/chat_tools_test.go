package main

import (
	"image"
	"slices"
	"strings"
	"testing"
	"time"

	"gioui.org/io/key"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
)

var toolsServers = api.ChatMCPList{
	Reported: true,
	Actions:  []string{api.MCPEnable, api.MCPDisable, api.MCPReconnect, api.MCPSignIn},
	Servers: []api.ChatMCPServer{
		{Name: "lich", Status: api.MCPConnected, Scope: "dynamic", Fixed: true, Tools: []api.ChatMCPTool{{Name: "open_session"}}},
		{Name: "ai-memory", Status: api.MCPConnected, Scope: "user", Config: "~/.claude.json", Target: "http://127.0.0.1:49374/mcp", Tools: []api.ChatMCPTool{{Name: "memory_query"}, {Name: "memory_recent"}}},
		{Name: "drive", Status: api.MCPNeedsAuth, Scope: "claudeai", Auth: api.MCPNotSignedIn},
	},
}

var toolsSkills = api.ChatSkillList{
	Reported: true,
	Skills: []api.ChatSkill{
		{Name: "lich-i18n", Source: "project", Tokens: 130, State: api.SkillOn},
		{Name: "ponytail-audit", Source: "plugin", Tokens: 120, State: api.SkillOn, Locked: "plugin"},
	},
}

// toolsFrames is session s1 drawn as a Claude Code chat with no turn running,
// its backend answering the servers and skills, command typed and sent.
func toolsFrames(t *testing.T, command string) (*window, *frameRig, *chatBackend, *chatPane) {
	t.Helper()
	u, r, f := chatFrames(t, api.ViewChat)
	f.answers = map[string]any{api.ChatMCP.Name: toolsServers, api.ChatSkills.Name: toolsSkills}
	u.model.chat.history("s1", []backend.ChatItem{{ID: "u1", Kind: api.ItemUser, Turn: 1, Text: "go"}})
	r.settle(t)
	p := u.chats.pane("s1")
	r.reading = func() bool {
		p.tools.mu.Lock()
		defer p.tools.mu.Unlock()
		return p.tools.fetching
	}
	typeIn(r, p, command)
	// the first Enter completes the command in the slash list, the second sends it
	r.press(key.NameReturn)
	r.press(key.NameReturn)
	toolsSettle(r)
	return u, r, f, p
}

// toolsSettle lets an action start its read, waits for the read to land however
// slow the machine is, and lets the frames draw it.
func toolsSettle(r *frameRig) {
	time.Sleep(50 * time.Millisecond)
	for deadline := time.Now().Add(settleTimeout); r.reading != nil && r.reading() && time.Now().Before(deadline); {
		time.Sleep(time.Millisecond)
	}
	r.frames(3)
}

// /mcp opens the servers over the box instead of reaching the agent.
func TestMCPOpensTheServersInsteadOfSending(t *testing.T) {
	u, r, f, p := toolsFrames(t, "/mcp")
	// The head counts nothing and a server that needs the person says why on
	// its row (contract changed: composer panels redraw).
	if !r.showsAll("MCP servers", "ai-memory", "2 tools", "Needs sign-in", "~/.claude.json") {
		t.Errorf("the servers are not drawn:\n%s", r.drawn())
	}
	if u.model.chat.isRunning("s1") || f.callsOf(api.ChatPrompt.Name) != 0 {
		t.Error("/mcp went to the agent")
	}
	if p.editor.Len() != 0 {
		t.Errorf("the box kept %q", p.editor.Text())
	}
}

// A panel opened while another's read is still running reads its own once that
// one lands, instead of staying on Loading.
func TestAPanelOpenedDuringAnothersReadStillLoads(t *testing.T) {
	u, r, f, p := toolsFrames(t, "/mcp")
	f.mu.Lock()
	f.answers[api.ChatPermissions.Name] = toolsRules
	p.tools.open(chatMCPCommand)
	u.fetchTools(p, "s1")
	p.tools.open(chatPermissionsCommand)
	u.fetchTools(p, "s1")
	f.mu.Unlock()
	r.waitFor(t, "Bash(npm run *)")
}

// A server unfolds on a click with what can be done to it; Escape folds it
// and then shuts the panel.
func TestAServerOpensAndEscapeGoesBack(t *testing.T) {
	_, r, f, p := toolsFrames(t, "/mcp")
	r.click(t, r.at(t, "ai-memory"))
	// Turning it off is the row's switch, not a button (contract changed).
	if !r.showsAll("Reconnect", "View tools", "http://127.0.0.1:49374/mcp") {
		t.Fatalf("the server's detail is not drawn:\n%s", r.drawn())
	}
	r.click(t, r.at(t, "Reconnect"))
	if body := f.waitCall(t, api.ChatMCPAct.Name); !strings.Contains(body, `"server":"ai-memory"`) || !strings.Contains(body, `"action":"reconnect"`) {
		t.Errorf("Reconnect asked %s", body)
	}
	r.press(key.NameEscape)
	if !r.shows("MCP servers") {
		t.Errorf("Escape did not go back to the list:\n%s", r.drawn())
	}
	r.press(key.NameEscape)
	if p.tools.opened() || r.shows("MCP servers") {
		t.Errorf("a second Escape left the panel open:\n%s", r.drawn())
	}
}

// lich's own server is never offered to turn off: every later session in the
// project would lose its tools.
func TestLichsOwnServerCannotBeTurnedOff(t *testing.T) {
	_, r, f, _ := toolsFrames(t, "/mcp")
	// Its switch stands dim (contract changed: there was no button).
	r.click(t, r.switchOf(t, "lich"))
	toolsSettle(r)
	if n := f.callsOf(api.ChatMCPAct.Name); n != 0 {
		t.Errorf("lich's server was turned off (%d calls):\n%s", n, r.drawn())
	}
}

// Signing in opens the page the provider answers.
func TestSigningInOpensThePage(t *testing.T) {
	_, r, f, _ := toolsFrames(t, "/mcp")
	f.mu.Lock()
	f.answers[api.ChatMCPAct.Name] = api.ChatMCPActResult{AuthURL: "https://claude.ai/connect"}
	f.mu.Unlock()
	r.click(t, r.at(t, "drive"))
	r.click(t, r.at(t, "Sign in"))
	if body := f.waitCall(t, api.SystemOpenExternal.Name); !strings.Contains(body, "https://claude.ai/connect") {
		t.Errorf("opened %s", body)
	}
}

// /skills lists the skills; a click turns one off, a locked one stays.
func TestSkillsTurnOnAndOff(t *testing.T) {
	_, r, f, _ := toolsFrames(t, "/skills")
	// Skills stand under where they come from; a lock and its reason are the
	// dim switch's and the unfolded row's (contract changed).
	if !r.showsAll("Skills", "This project", "From plugins", "lich-i18n", "~130 tokens", "~120 tokens") {
		t.Fatalf("the skills are not drawn:\n%s", r.drawn())
	}
	r.click(t, r.at(t, "ponytail-audit"))
	if !r.shows("Locked by its plugin. Plugin skills are managed with /plugin.") {
		t.Errorf("why the skill is locked is not said:\n%s", r.drawn())
	}
	r.click(t, r.switchOf(t, "ponytail-audit"))
	time.Sleep(20 * time.Millisecond)
	if n := f.callsOf(api.ChatSetSkill.Name); n != 0 {
		t.Errorf("a locked skill was turned (%d calls)", n)
	}
	// A click on the row unfolds it; its switch turns it (contract changed).
	r.click(t, r.switchOf(t, "lich-i18n"))
	if body := f.waitCall(t, api.ChatSetSkill.Name); !strings.Contains(body, `"name":"lich-i18n"`) || !strings.Contains(body, `"enabled":false`) {
		t.Errorf("turned %s", body)
	}
}

// /mcp typed while the agent works opens the panel too, not the queue.
func TestMCPDuringATurnOpensThePanel(t *testing.T) {
	u, r, f := chatFrames(t, api.ViewChat)
	f.answers = map[string]any{api.ChatMCP.Name: toolsServers}
	u.model.client = u.client
	u.model.chat.history("s1", nil)
	u.model.chat.turn(api.ChatTurn{SessionID: "s1", Running: true})
	r.frame()
	p := u.chats.pane("s1")
	typeIn(r, p, "/mcp")
	r.press(key.NameReturn)
	r.press(key.NameReturn)
	toolsSettle(r)
	if q := u.model.chat.queued("s1"); len(q) != 0 {
		t.Errorf("/mcp was queued: %q", q)
	}
	if !p.tools.opened() {
		t.Error("/mcp during a turn did not open the panel")
	}
}

// The slash list offers /mcp, /skills, /plugin, /permissions, /hooks, /memory
// and /agents only
// where the provider reports what they open.
func TestTheSlashListOffersTheToolsWhereTheyOpen(t *testing.T) {
	texts := func(kind string) []string {
		var out []string
		for _, c := range slashCommands([]backend.ChatCommand{{Text: "/mcp"}, {Text: "/review"}}, kind) {
			out = append(out, c.Text)
		}
		return out
	}
	if got := texts("claude"); !slices.Equal(got, []string{"/new", "/resume", "/mcp", "/skills", "/plugin", "/permissions", "/hooks", "/memory", "/agents", "/review"}) {
		t.Errorf("claude lists %q", got)
	}
	if got := texts("opencode"); !slices.Equal(got, []string{"/new", "/resume", "/mcp", "/review"}) {
		t.Errorf("opencode lists %q, want its own /mcp", got)
	}
}

func TestSplitDiffNamesTheFileAndKeepsTheHunks(t *testing.T) {
	diff := "--- a//repo/CHANGELOG.md\n+++ b//repo/CHANGELOG.md\n@@ -1,2 +1,3 @@\n-### Changed\n--- a rule\n+### Changed\n+\n ctx\n"
	name, added, deleted, body := splitDiff(diff)
	if name != "CHANGELOG.md" || added != 2 || deleted != 2 {
		t.Fatalf("got %q +%d -%d", name, added, deleted)
	}
	want := []string{"@@ -1,2 +1,3 @@", "-### Changed", "--- a rule", "+### Changed", "+", " ctx"}
	if !slices.Equal(body, want) {
		t.Fatalf("body %q", body)
	}
}

// A panel whose first read failed says why where its rows would stand, not
// that they are still on the way.
func TestAFailedFirstReadIsSaidInThePanel(t *testing.T) {
	for _, command := range []string{chatMCPCommand, chatHooksCommand, chatPluginCommand} {
		u, r, f, p := toolsFrames(t, "/mcp")
		f.mu.Lock()
		f.fails = map[string]bool{api.ChatMCP.Name: true, api.ChatHooks.Name: true, api.ChatPlugins.Name: true}
		f.mu.Unlock()
		p.tools.open(command)
		u.fetchTools(p, "s1")
		toolsSettle(r)
		if !r.showsAll(toolsTitle(command), `exec: "claude": executable file not found in $PATH`) {
			t.Errorf("%s: the failure is not drawn:\n%s", command, r.drawn())
		}
	}
}

// A list with nothing in it says so instead of standing blank under its title.
func TestAnEmptyListSaysSo(t *testing.T) {
	cases := []struct {
		command, method, note string
		answer                any
	}{
		{chatMCPCommand, api.ChatMCP.Name, "No MCP server is set up.", api.ChatMCPList{Reported: true}},
		{chatSkillsCommand, api.ChatSkills.Name, "No skill is set up.", api.ChatSkillList{Reported: true}},
	}
	for _, c := range cases {
		u, r, f, p := toolsFrames(t, "/mcp")
		f.mu.Lock()
		f.answers[c.method] = c.answer
		f.mu.Unlock()
		p.tools.open(c.command)
		u.fetchTools(p, "s1")
		toolsSettle(r)
		if !r.shows(c.note) {
			t.Errorf("%s: %q is not drawn:\n%s", c.command, c.note, r.drawn())
		}
	}
}

// Trust leaves the detail once clicked: what stands there next must not be
// Turn off, or a double click trusts the hook and switches it off.
func TestADoubleClickOnTrustLeavesTheHookOn(t *testing.T) {
	u, r, f, p := toolsFrames(t, "/mcp")
	h := api.ChatHook{Event: "PreToolUse", Matcher: "Bash", Source: api.SettingsUser, Type: "command", Command: "echo pre", Key: "k1", Hash: "h", Trust: api.HookUntrusted}
	list := func(h api.ChatHook) {
		f.mu.Lock()
		defer f.mu.Unlock()
		f.answers[api.ChatHooks.Name] = api.ChatHookList{Reported: true, Actions: []string{api.HookTrust, api.HookEnable, api.HookDisable}, Hooks: []api.ChatHook{h}}
	}
	list(h)
	p.tools.open(chatHooksCommand)
	u.fetchTools(p, "s1")
	toolsSettle(r)
	p.tools.detail = hookKey(h)
	r.frames(20)
	trust := r.at(t, "Trust")

	h.Trust = api.HookTrusted
	list(h)
	// Neither click is judged frame by frame: the read it starts can land in
	// between. The second one waits for the list that no longer offers Trust,
	// however late the trust is answered.
	r.queueClick(trust)
	r.frame()
	for deadline := time.Now().Add(settleTimeout); r.shows("Trust") && time.Now().Before(deadline); time.Sleep(time.Millisecond) {
		r.frames(1)
	}
	r.queueClick(trust)
	r.frame()
	toolsSettle(r)

	f.mu.Lock()
	defer f.mu.Unlock()
	var acts []string
	for _, c := range f.calls {
		if method, body, _ := strings.Cut(c, " "); method == api.ChatHookAct.Name {
			acts = append(acts, body)
		}
	}
	if len(acts) != 1 || !strings.Contains(acts[0], `"`+api.HookTrust+`"`) {
		t.Errorf("two clicks where Trust stood asked for %v, want the one trust", acts)
	}
}

// A marketplace's long name gives way to the plugin's, which is what the
// detail is about.
func TestALongMarketplaceLeavesThePluginItsName(t *testing.T) {
	const name, market = "security-guidance", "acme-platform-engineering-internal-plugins"
	// room is how far the marketplace stands from the start of the name.
	room := func(window int) int {
		u, r, f := chatFramesIn(t, api.ViewChat, image.Pt(window, 640), busySession())
		u.model.chat.history("s1", []backend.ChatItem{{ID: "u1", Kind: api.ItemUser, Turn: 1, Text: "go"}})
		f.mu.Lock()
		f.answers = map[string]any{api.ChatPlugins.Name: api.ChatPluginList{Reported: true, Plugins: []api.ChatPlugin{{ID: "a", Name: name, Marketplace: market, Installed: true, Enabled: true}}}}
		f.mu.Unlock()
		r.settle(t)
		p := u.chats.pane("s1")
		p.tools.open(chatPluginCommand)
		u.fetchTools(p, "s1")
		r.waitFor(t, name)
		p.tools.detail = "a"
		r.frames(20)
		starts := map[string]int{}
		for _, n := range r.nodes() {
			starts[n.Desc.Label] = n.Desc.Bounds.Min.X
		}
		return starts[market] - starts[name]
	}
	if narrow, wide := room(480), room(1400); narrow != wide {
		t.Errorf("at 480 the plugin's name has %d, want the %d it has with room to spare", narrow, wide)
	}
}

func TestAnEmptySubagentsPanelKeepsItsTitle(t *testing.T) {
	_, r, _, p := toolsFrames(t, "/mcp")
	p.openPanel(chatSubagentsPanel)
	r.frames(20)
	if !r.showsAll(i18n.T("chat.subagents.title"), i18n.T("chat.subagents.none")) {
		t.Errorf("the empty panel is not drawn under its title:\n%s", r.drawn())
	}
}
