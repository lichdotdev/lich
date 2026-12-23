package main

import (
	"gioui.org/layout"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
	"github.com/lichdotdev/lich/native/ui/icons"
)

var (
	icBotGap  = icons.Lucide("triangle-alert")
	icBotGone = icons.Lucide("file-x")
)

// botGitSwitch is one of the settings' git switches: its words, the
// command it stands for, and how it reads and writes its field of api.BotGit.
type botGitSwitch struct {
	key, command string
	on           func(api.BotGit) bool
	set          func(*api.BotGit, bool)
}

// botGitSwitches are push, tag and merge, in the order the settings
// list them; the command is what the agent would type, not translated.
var botGitSwitches = []botGitSwitch{
	{"bots.tab.gitPush", "git push", func(g api.BotGit) bool { return g.Push }, func(g *api.BotGit, on bool) { g.Push = on }},
	{"bots.tab.gitTag", "git push --tags", func(g api.BotGit) bool { return g.Tag }, func(g *api.BotGit, on bool) { g.Tag = on }},
	{"bots.tab.gitMerge", "gh pr merge", func(g api.BotGit) bool { return g.Merge }, func(g *api.BotGit, on bool) { g.Merge = on }},
}

// accessRows are what the bot may do: its git switches, with a line under them
// for each kind of its sessions they do not hold in, and the library's MCP
// servers, each group under its own label.
func (t *botTab) accessRows(th *ui.Theme, id string, bot api.Bot) []layout.Widget {
	rows := []layout.Widget{botSection(th, i18n.T("bots.tab.git"), "")}
	for i := range botGitSwitches {
		rows = append(rows, func(gtx C) D { return t.gitRow(gtx, th, id, bot, &t.git[i], botGitSwitches[i]) })
	}
	rows = append(rows, t.unheldRows(th, bot)...)
	t.mu.Lock()
	home := t.home
	t.mu.Unlock()
	return append(rows, t.mcpRows(th, id, home)...)
}

// unheldRows say where the switches do not hold: a Cursor CLI chat, and
// sessions on a lich-plugin older than the hook. Nothing while all are on.
func (t *botTab) unheldRows(th *ui.Theme, bot api.Bot) []layout.Widget {
	if bot.Git.Push && bot.Git.Tag && bot.Git.Merge {
		return nil
	}
	var rows []layout.Widget
	var noHooks, oldPlugin bool
	for _, u := range bot.GitUnheld {
		switch u.Reason {
		case api.GitUnheldNoHooks:
			if !noHooks {
				noHooks = true
				name := t.providers.nameOf(t.kindOf(u.SessionID))
				rows = append(rows, func(gtx C) D {
					return t.mcpGap(gtx, th, icBotGap, i18n.T("bots.tab.gitUnheldNoHooks", i18n.Args{"provider": name}))
				})
			}
		case api.GitUnheldOldPlugin:
			if !oldPlugin {
				oldPlugin = true
				rows = append(rows, func(gtx C) D { return t.mcpGap(gtx, th, icBotGap, i18n.T("bots.tab.gitUnheldOldPlugin")) })
			}
		}
	}
	return rows
}

func (t *botTab) kindOf(id string) string {
	sv, _ := t.session(id)
	return sv.Kind
}

// gitRow is one git switch: what it lets the bot do, the command it stands
// for, and the switch.
func (t *botTab) gitRow(gtx C, th *ui.Theme, id string, bot api.Bot, sw *ui.SwitchState, s botGitSwitch) D {
	git := t.shownGit(bot.Git)
	if sw.Update(gtx) {
		s.set(&git, sw.Value)
		t.switchGit(id, git)
	} else {
		sw.Value = s.on(git)
	}
	return switchRow(th, i18n.T(s.key), th.Text(ui.Text2XS, s.command).Mono(), sw, false)(gtx)
}

// shownGit is the switches to draw: the ones last clicked until the store
// holds them.
func (t *botTab) shownGit(stored api.BotGit) api.BotGit {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.gitWant == nil {
		return stored
	}
	if *t.gitWant == stored {
		t.gitWant = nil
		return stored
	}
	return *t.gitWant
}

// gitCall is one switch change of bot id, waiting its turn.
type gitCall struct {
	id  string
	git api.BotGit
}

// switchGit tells the backend, after the changes clicked before it; the
// switches show git until the bots event it emits, or a refusal puts them
// back.
func (t *botTab) switchGit(id string, git api.BotGit) {
	t.mu.Lock()
	t.gitWant = &git
	t.gitQueue = append(t.gitQueue, gitCall{id: id, git: git})
	start := !t.gitSending
	t.gitSending = true
	t.mu.Unlock()
	if start {
		go t.sendGit()
	}
}

// sendGit sends the queued switch changes in order until none is left.
func (t *botTab) sendGit() {
	for {
		t.mu.Lock()
		if len(t.gitQueue) == 0 {
			t.gitSending = false
			t.mu.Unlock()
			return
		}
		call := t.gitQueue[0]
		t.gitQueue = t.gitQueue[1:]
		t.mu.Unlock()
		if err := t.client(call.id).SetBotGit(t.ctx, call.id, call.git); err != nil {
			t.mu.Lock()
			t.gitWant = nil
			t.mu.Unlock()
			t.fail(err)
		}
	}
}
