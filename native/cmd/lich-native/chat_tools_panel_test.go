package main

import (
	"image"
	"slices"
	"strings"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/input"
	"gioui.org/io/key"

	"github.com/lichdotdev/lich/api"
)

// switchOf is a point on the switch of the row drawn with label: the
// rightmost narrow clickable on its line.
func (r *frameRig) switchOf(t *testing.T, label string) f32.Point {
	t.Helper()
	const switchWidest, halfRow = 30, 12
	for _, n := range r.nodes() {
		if n.Desc.Label != label {
			continue
		}
		y := n.Desc.Bounds.Min.Y + 7
		var best image.Rectangle
		for _, c := range r.nodes() {
			b := c.Desc.Bounds
			if c.Desc.Gestures&input.ClickGesture != 0 && b.Dx() <= switchWidest && b.Min.Y >= y-halfRow && b.Max.Y <= y+halfRow+8 && b.Max.X > best.Max.X {
				best = b
			}
		}
		if best.Empty() {
			t.Fatalf("no switch on the row of %q:\n%s", label, r.drawn())
		}
		return centre(best)
	}
	t.Fatalf("nothing drawn as %q:\n%s", label, r.drawn())
	return f32.Point{}
}

// bodiesOf is the request of every call of method.
func (f *chatBackend) bodiesOf(method string) []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []string
	for _, c := range f.calls {
		if name, body, _ := strings.Cut(c, " "); name == method {
			out = append(out, body)
		}
	}
	return out
}

// A row unfolds in place on a click, the list still around it, and folds on
// the next; Escape folds it before it shuts the panel.
func TestARowUnfoldsInPlace(t *testing.T) {
	_, r, _, p := toolsFrames(t, "/mcp")
	r.click(t, r.at(t, "ai-memory"))
	if !r.showsAll("MCP servers", "http://127.0.0.1:49374/mcp", "drive", "lich") {
		t.Fatalf("the row did not unfold in the list:\n%s", r.drawn())
	}
	r.click(t, r.at(t, "ai-memory"))
	if r.shows("http://127.0.0.1:49374/mcp") {
		t.Errorf("a second click left the row unfolded:\n%s", r.drawn())
	}
	r.click(t, r.at(t, "ai-memory"))
	r.press(key.NameEscape)
	if !p.tools.opened() || r.shows("http://127.0.0.1:49374/mcp") {
		t.Errorf("Escape did not fold the row alone:\n%s", r.drawn())
	}
}

// What needs the person comes first with its reason and the button that mends
// it, and neither that button nor a switch unfolds the row.
func TestARowsControlsDoNotUnfoldIt(t *testing.T) {
	_, r, f, p := toolsFrames(t, "/mcp")
	if drive, lich := r.glyph(t, "drive"), r.glyph(t, "ai-memory"); drive.Y > lich.Y {
		t.Errorf("the server waiting for a sign-in is not first:\n%s", r.drawn())
	}
	if !r.shows("Needs sign-in") {
		t.Errorf("the reason is not in words:\n%s", r.drawn())
	}
	r.click(t, r.at(t, "Sign in"))
	f.waitCall(t, api.ChatMCPAct.Name)
	if p.tools.detail != "" {
		t.Errorf("Sign in unfolded %q", p.tools.detail)
	}
	toolsSettle(r)
	r.click(t, r.switchOf(t, "ai-memory"))
	toolsSettle(r)
	if p.tools.detail != "" {
		t.Errorf("the switch unfolded %q", p.tools.detail)
	}
	bodies := f.bodiesOf(api.ChatMCPAct.Name)
	if len(bodies) != 2 || !strings.Contains(bodies[1], `"action":"disable"`) || !strings.Contains(bodies[1], `"server":"ai-memory"`) {
		t.Errorf("the switch asked %v", bodies)
	}
}

// A switch shows the backend's state: it does not flip on the click, two quick
// clicks send one call, and it shows the new state once the list is read
// again.
func TestASwitchWaitsForTheBackend(t *testing.T) {
	_, r, f, p := toolsFrames(t, "/skills")
	at := r.switchOf(t, "lich-i18n")
	off := toolsSkills
	off.Skills = slices.Clone(toolsSkills.Skills)
	off.Skills[0].State = api.SkillOff
	release := make(chan struct{})
	f.mu.Lock()
	f.holds = map[string]chan struct{}{api.ChatSetSkill.Name: release}
	f.answers[api.ChatSkills.Name] = off
	f.mu.Unlock()
	r.click(t, at)
	r.click(t, at)
	f.waitCall(t, api.ChatSetSkill.Name)
	if on := p.tools.switches["skill|lich-i18n"].state.Value; !on {
		t.Error("the switch flipped before the backend answered")
	}
	close(release)
	for deadline := time.Now().Add(settleTimeout); p.tools.switches["skill|lich-i18n"].state.Value && time.Now().Before(deadline); time.Sleep(time.Millisecond) {
		r.frames(1)
	}
	if p.tools.switches["skill|lich-i18n"].state.Value {
		t.Error("the switch did not take the state read again")
	}
	if n := f.callsOf(api.ChatSetSkill.Name); n != 1 {
		t.Errorf("two quick clicks sent %d calls", n)
	}
}

// A refused change leaves the switch where it was.
func TestARefusedChangeLeavesTheSwitch(t *testing.T) {
	u, r, f, p := toolsFrames(t, "/skills")
	f.mu.Lock()
	f.fails = map[string]bool{api.ChatSetSkill.Name: true}
	f.mu.Unlock()
	r.click(t, r.switchOf(t, "lich-i18n"))
	f.waitCall(t, api.ChatSetSkill.Name)
	toolsSettle(r)
	if !p.tools.switches["skill|lich-i18n"].state.Value {
		t.Error("the switch moved though the backend refused")
	}
	p.tools.mu.Lock()
	busy := len(p.tools.busy)
	p.tools.mu.Unlock()
	if busy != 0 {
		t.Error("the switch is still waiting")
	}
	if u.toaster.Empty() {
		t.Error("no toast says why")
	}
}

// With a newer version known, Update stands on the row; with none it is offered
// only among the unfolded row's actions, and says when the plugin was already
// the latest.
func TestUpdateStandsOnTheRowOnlyWithAVersionKnown(t *testing.T) {
	for name, c := range map[string]struct {
		latest string
		folded bool
	}{"known": {"1.9.0", true}, "unknown": {"", false}} {
		t.Run(name, func(t *testing.T) {
			list := toolsPlugins
			list.Plugins = slices.Clone(toolsPlugins.Plugins)
			list.Plugins[0].Latest = c.latest
			u, r, f, p := toolsFrames(t, chatMCPCommand)
			f.mu.Lock()
			f.answers[api.ChatPlugins.Name] = list
			f.answers[api.ChatPluginAct.Name] = api.ChatPluginActResult{Current: true}
			f.mu.Unlock()
			p.tools.open(chatPluginCommand)
			u.fetchTools(p, "s1")
			toolsSettle(r)
			if r.shows("Update") != c.folded {
				t.Fatalf("Update on the folded row = %v, want %v:\n%s", !c.folded, c.folded, r.drawn())
			}
			r.click(t, r.at(t, "ponytail"))
			if n := r.count("Update"); n != 1 {
				t.Fatalf("the unfolded row offers Update %d times:\n%s", n, r.drawn())
			}
			r.click(t, r.at(t, "Update"))
			f.waitCall(t, api.ChatPluginAct.Name)
			toolsSettle(r)
			if !r.shows("This is already the latest version.") {
				t.Errorf("it does not say the plugin was the latest:\n%s", r.drawn())
			}
		})
	}
}

// Escape shuts an open panel and leaves the agent working; what is typed after
// stays in the box.
func TestEscapeShutsThePanelAndLeavesTheAgentWorking(t *testing.T) {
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
	r.press(key.NameEscape)
	if p.tools.opened() {
		t.Fatalf("Escape left the panel open:\n%s", r.drawn())
	}
	typeIn(r, p, "hello")
	if got := p.editor.Text(); got != "hello" {
		t.Errorf("the box holds %q", got)
	}
	if n := f.callsOf(api.ChatCancel.Name); n != 0 {
		t.Errorf("Escape stopped the agent (%d calls)", n)
	}
}

// A server that failed has no tools to report, so its unfolded row says
// nothing of them; one connected with none still does, on its line and there.
func TestOnlyAFailedServerLeavesItsToolsUnsaid(t *testing.T) {
	u, r, f, _ := toolsFrames(t, "/mcp")
	f.mu.Lock()
	f.answers[api.ChatMCP.Name] = api.ChatMCPList{Reported: true, Servers: []api.ChatMCPServer{
		{Name: "broken", Status: api.MCPFailed, Scope: "user", Error: "boom"},
		{Name: "empty", Status: api.MCPConnected, Scope: "user"},
	}}
	f.mu.Unlock()
	r.press(key.NameEscape)
	typeIn(r, u.chats.pane("s1"), "/mcp")
	r.press(key.NameReturn)
	r.press(key.NameReturn)
	toolsSettle(r)
	r.click(t, r.at(t, "broken"))
	if n := r.count("0 tools"); n != 1 {
		t.Errorf("the failed server's card counts tools:\n%s", r.drawn())
	}
	r.click(t, r.at(t, "empty"))
	if n := r.count("0 tools"); n != 2 {
		t.Errorf("the connected server says 0 tools %d times, want its line and its card:\n%s", n, r.drawn())
	}
}
