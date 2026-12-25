package main

import (
	"fmt"
	"path/filepath"
	"slices"
	"testing"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
)

// panelWith is command's panel over a Claude Code chat whose method answers
// answer.
func panelWith(t *testing.T, command, method string, answer any) (*frameRig, *chatPane) {
	t.Helper()
	u, r, f, p := toolsFrames(t, chatMCPCommand)
	f.mu.Lock()
	f.answers[method] = answer
	f.mu.Unlock()
	p.tools.open(command)
	u.fetchTools(p, "s1")
	toolsSettle(r)
	return r, p
}

func (r *frameRig) count(label string) int {
	n := 0
	for _, node := range r.nodes() {
		if node.Desc.Label == label {
			n++
		}
	}
	return n
}

const longText = "Error: the server process exited with code 1 before the handshake completed, after printing that the module it was asked to load could not be found anywhere on the search path of this machine"

// The unfolded row says an error again only when its line could not hold it.
func TestAnErrorIsSaidOnceUnlessItsLineCutIt(t *testing.T) {
	for name, c := range map[string]struct {
		err   string
		again bool
	}{
		"short":     {"spawn failed", false},
		"cut":       {longText, true},
		"two lines": {"spawn failed\nexit 1", true},
	} {
		t.Run(name, func(t *testing.T) {
			r, p := panelWith(t, chatMCPCommand, api.ChatMCP.Name, api.ChatMCPList{Reported: true, Servers: []api.ChatMCPServer{{Name: "broken", Status: api.MCPFailed, Error: c.err}}})
			r.click(t, r.at(t, "broken"))
			r.frames(2)
			if _, whole := p.tools.md["mcp|broken"]; whole != c.again {
				t.Errorf("the error said whole = %v, want %v:\n%s", whole, c.again, r.drawn())
			}
		})
	}
}

// A list long enough to scroll keeps its switches where a short one has them:
// the bar stands in the panel's margin.
func TestAScrollingPanelMovesNothing(t *testing.T) {
	switchX := func(n int) float32 {
		list := api.ChatMCPList{Reported: true, Actions: []string{api.MCPEnable, api.MCPDisable}}
		for i := range n {
			list.Servers = append(list.Servers, api.ChatMCPServer{Name: fmt.Sprintf("server-%02d", i), Status: api.MCPConnected})
		}
		r, _ := panelWith(t, chatMCPCommand, api.ChatMCP.Name, list)
		r.frames(2)
		return r.switchOf(t, "server-00").X
	}
	if short, long := switchX(2), switchX(30); short != long {
		t.Errorf("the switch stands at %v in a short list and %v in a scrolling one", short, long)
	}
}

// An unfolded plugin repeats its description only when its line cut it, and
// gives its cost no line of its own.
func TestAnUnfoldedPluginDoesNotRepeatItsLine(t *testing.T) {
	for name, c := range map[string]struct {
		description string
		times       int
	}{"short": {"Lazy senior developer", 1}, "cut": {longText, 2}} {
		t.Run(name, func(t *testing.T) {
			list := toolsPlugins
			list.Plugins = slices.Clone(toolsPlugins.Plugins)
			list.Plugins[0].Description = c.description
			r, _ := panelWith(t, chatPluginCommand, api.ChatPlugins.Name, list)
			r.click(t, r.at(t, "ponytail"))
			r.frames(2)
			if n := r.count(c.description); n != c.times {
				t.Errorf("the description is drawn %d times, want %d:\n%s", n, c.times, r.drawn())
			}
			if r.shows("Cost") {
				t.Errorf("the cost has a line of its own:\n%s", r.drawn())
			}
		})
	}
}

// A subagent's model reads by the name people know it by; the session's own
// says nothing, and one lich does not know reads as it came.
func TestASubagentsModelReadsByItsName(t *testing.T) {
	list := api.ChatAgentList{Reported: true}
	for name, model := range map[string]string{"alias": "sonnet", "inherits": "inherit", "id": "claude-opus-5-5", "unknown": "gpt-9-mystery"} {
		list.Agents = append(list.Agents, api.ChatAgent{Name: name, Model: model, Source: api.AgentBuiltIn})
	}
	r, _ := panelWith(t, chatAgentsCommand, api.ChatAgents.Name, list)
	if !r.showsAll("Sonnet", "Opus 5.5", "gpt-9-mystery") || r.shows("inherit") || r.shows("sonnet") {
		t.Errorf("the models do not read by name:\n%s", r.drawn())
	}
}

// Hooks that do not run say so over the list, and none reads as running.
func TestStoppedHooksSaySoFirst(t *testing.T) {
	list := toolsHooks
	list.Actions, list.Blocked = nil, api.HooksOff
	r, _ := panelWith(t, chatHooksCommand, api.ChatHooks.Name, list)
	note := hooksBlockedNote(api.HooksOff)
	if note, hook := r.at(t, note), r.at(t, "Stopping"); note.Y > hook.Y {
		t.Errorf("the notice stands under the hooks:\n%s", r.drawn())
	}
	r.click(t, r.at(t, "Stopping"))
	if !r.shows("Off") {
		t.Errorf("a hook that does not run reads as running:\n%s", r.drawn())
	}
}

func TestWhichHooksAreStopped(t *testing.T) {
	for _, c := range []struct {
		blocked       string
		managed, want bool
	}{
		{"", false, false},
		{api.HooksOff, false, true},
		{api.HooksOff, true, true},
		{api.HooksManagedOnly, false, true},
		{api.HooksManagedOnly, true, false},
	} {
		if got := hookStopped(api.ChatHookList{Blocked: c.blocked}, api.ChatHook{Managed: c.managed}); got != c.want {
			t.Errorf("hookStopped(%q, managed %v) = %v", c.blocked, c.managed, got)
		}
	}
}

// A server's settings file reads short: under the project by its place in it,
// under a home with "~", whosever machine it is on, the whole in its tooltip.
func TestAPanelsPathReadsShort(t *testing.T) {
	for _, c := range []struct{ checkout, path, want string }{
		{"/srv/app", "/srv/app/.mcp.json", ".mcp.json"},
		{backend.Key("box", "/srv/app"), "/srv/app/.mcp.json", ".mcp.json"},
		{`C:\code\app`, `C:\code\app\.mcp.json`, ".mcp.json"},
		{"/srv/app", "/home/deploy/.claude.json", filepath.ToSlash("~/.claude.json")},
		{backend.Key("box", "/srv/app"), "/root/.claude.json", "~/.claude.json"},
		{"/srv/app", "/srv/app-two/.mcp.json", "/srv/app-two/.mcp.json"},
		{"/srv/app", "/rootfs/x", "/rootfs/x"},
	} {
		if got := memoryFilePlace(c.checkout, c.path); got != c.want {
			t.Errorf("memoryFilePlace(%q, %q) = %q, want %q", c.checkout, c.path, got, c.want)
		}
	}
	list := api.ChatMCPList{Reported: true, Servers: []api.ChatMCPServer{{Name: "memory", Status: api.MCPConnected, Scope: "user", Config: "/home/deploy/.claude.json"}}}
	r, _ := panelWith(t, chatMCPCommand, api.ChatMCP.Name, list)
	if !r.shows("~/.claude.json") || r.shows("/home/deploy/.claude.json") {
		t.Fatalf("the group's file is not short:\n%s", r.drawn())
	}
	r.click(t, r.at(t, "memory"))
	if n := r.count("~/.claude.json"); n != 2 {
		t.Errorf("the unfolded row's file is not short (%d):\n%s", n, r.drawn())
	}
}
