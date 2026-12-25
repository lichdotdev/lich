package main

import (
	"slices"
	"sync"
	"testing"
	"time"

	"gioui.org/io/key"

	"github.com/lichdotdev/lich/api"
)

type reopenedPanel struct {
	command, method string
	open            func(t *testing.T) (*window, *frameRig, *chatBackend, *chatPane)
	act             func(t *testing.T, r *frameRig)
}

// reopened is each panel that changes something: how it is opened, the call
// its control sends and a click on that control.
var reopened = []reopenedPanel{
	{chatPluginCommand, api.ChatPluginAct.Name, pluginPanelFrames, func(t *testing.T, r *frameRig) {
		r.click(t, r.switchOf(t, "skill-creator"))
	}},
	{chatPermissionsCommand, api.ChatPermissionAct.Name, func(t *testing.T) (*window, *frameRig, *chatBackend, *chatPane) {
		return permFrames(t, chatPermissionsCommand)
	}, func(t *testing.T, r *frameRig) {
		r.click(t, r.at(t, "Bash(npm run *)"))
		r.click(t, r.at(t, "Remove"))
	}},
	{chatHooksCommand, api.ChatHookAct.Name, func(t *testing.T) (*window, *frameRig, *chatBackend, *chatPane) {
		return permFrames(t, chatHooksCommand)
	}, func(t *testing.T, r *frameRig) {
		r.click(t, r.at(t, "Trust"))
	}},
	{chatMCPCommand, api.ChatMCPAct.Name, func(t *testing.T) (*window, *frameRig, *chatBackend, *chatPane) {
		return toolsFrames(t, chatMCPCommand)
	}, func(t *testing.T, r *frameRig) {
		r.click(t, r.switchOf(t, "ai-memory"))
	}},
	{chatSkillsCommand, api.ChatSetSkill.Name, func(t *testing.T) (*window, *frameRig, *chatBackend, *chatPane) {
		return toolsFrames(t, chatSkillsCommand)
	}, func(t *testing.T, r *frameRig) {
		r.click(t, r.switchOf(t, "lich-i18n"))
	}},
	{chatMemoryCommand, api.ChatSetMemory.Name, func(t *testing.T) (*window, *frameRig, *chatBackend, *chatPane) {
		return memoryFrames(t, chatMemoryCommand)
	}, func(t *testing.T, r *frameRig) {
		r.click(t, r.at(t, "Auto-memory"))
	}},
}

func pluginPanelFrames(t *testing.T) (*window, *frameRig, *chatBackend, *chatPane) {
	t.Helper()
	u, r, f, p := toolsFrames(t, chatMCPCommand)
	f.mu.Lock()
	f.answers[api.ChatPlugins.Name] = toolsPlugins
	f.mu.Unlock()
	p.tools.open(chatPluginCommand)
	u.fetchTools(p, "s1")
	toolsSettle(r)
	return u, r, f, p
}

// holdThenShut clicks the panel's control with method's answer held, shuts the
// panel and returns what lets the answer through.
func holdThenShut(t *testing.T, r *frameRig, f *chatBackend, p *chatPane, method string, act func(*testing.T, *frameRig)) func() {
	t.Helper()
	gate := make(chan struct{})
	release := sync.OnceFunc(func() { close(gate) })
	t.Cleanup(release)
	f.mu.Lock()
	f.holds = map[string]chan struct{}{method: gate}
	f.mu.Unlock()
	act(t, r)
	f.waitCall(t, method)
	for i := 0; i < 2 && p.tools.opened(); i++ {
		r.press(key.NameEscape)
	}
	if p.tools.opened() {
		t.Fatalf("Escape left the panel open:\n%s", r.drawn())
	}
	return release
}

func reopen(r *frameRig, p *chatPane, command string) {
	typeIn(r, p, command)
	r.press(key.NameReturn)
	r.press(key.NameReturn)
	toolsSettle(r)
}

// waitLanded waits for a change to end with its panel shut.
func waitLanded(t *testing.T, p *chatPane) {
	t.Helper()
	landed := func() bool {
		p.tools.mu.Lock()
		defer p.tools.mu.Unlock()
		return len(p.tools.settle) > 0
	}
	for deadline := time.Now().Add(settleTimeout); !landed(); time.Sleep(time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("the change never ended")
		}
	}
}

// A change that ends while its panel is shut leaves the reopened panel's
// controls working.
func TestAChangeThatEndsWithThePanelShutLeavesItWorking(t *testing.T) {
	for _, c := range reopened {
		t.Run(c.command, func(t *testing.T) {
			_, r, f, p := c.open(t)
			release := holdThenShut(t, r, f, p, c.method, c.act)
			release()
			waitLanded(t, p)
			reopen(r, p, c.command)
			c.act(t, r)
			toolsSettle(r)
			if n := f.callsOf(c.method); n != 2 {
				t.Errorf("%d calls, want the reopened panel's second:\n%s", n, r.drawn())
			}
		})
	}
}

// What a change left to say, when it ended with the panel shut, is said by the
// panel reopened.
func TestAResultThatLandsWithThePanelShutIsSaidOnReopening(t *testing.T) {
	cases := []struct {
		command, method, said string
		answer                any
	}{
		{chatPluginCommand, api.ChatPluginAct.Name, "This is already the latest version.", api.ChatPluginActResult{Current: true}},
		{chatPermissionsCommand, api.ChatPermissionAct.Name, "The rule is broad.", api.ChatPermissionActResult{Warnings: []string{"The rule is broad."}}},
	}
	for _, c := range cases {
		t.Run(c.command, func(t *testing.T) {
			i := slices.IndexFunc(reopened, func(p reopenedPanel) bool { return p.command == c.command })
			_, r, f, p := reopened[i].open(t)
			f.mu.Lock()
			f.answers[c.method] = c.answer
			f.mu.Unlock()
			act := reopened[i].act
			if c.command == chatPluginCommand {
				act = func(t *testing.T, r *frameRig) { r.click(t, r.at(t, "Update")) }
			}
			release := holdThenShut(t, r, f, p, c.method, act)
			release()
			waitLanded(t, p)
			reopen(r, p, c.command)
			if !r.shows(c.said) {
				t.Errorf("the result is not said:\n%s", r.drawn())
			}
		})
	}
}

// A change still on its way keeps its control waiting in the reopened panel.
func TestAChangeStillRunningKeepsTheReopenedPanelWaiting(t *testing.T) {
	for _, c := range reopened {
		t.Run(c.command, func(t *testing.T) {
			_, r, f, p := c.open(t)
			release := holdThenShut(t, r, f, p, c.method, c.act)
			reopen(r, p, c.command)
			c.act(t, r)
			toolsSettle(r)
			if n := f.callsOf(c.method); n != 1 {
				t.Errorf("%d calls, want the one still running:\n%s", n, r.drawn())
			}
			release()
		})
	}
}
