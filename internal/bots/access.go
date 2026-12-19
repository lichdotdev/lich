package bots

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"slices"
	"strings"
	"time"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/internal/agentplugin"
	"github.com/lichdotdev/lich/internal/gitutil"
	"github.com/lichdotdev/lich/internal/prompt"
	"github.com/lichdotdev/lich/internal/providers"
)

// gitLookTimeout bounds each git call a push's refspecs need: the agent's tool
// waits on it.
const gitLookTimeout = 2 * time.Second

// Access answers /bot-access (docs/hooks/bot-access.md): a shell command or
// MCP tool of a session working for a bot is denied when it runs a git action
// that bot is switched off for. A session that works for no bot, or a bot with
// every switch on, is allowed without reading the command.
func (s *Service) Access(_ context.Context, req api.BotAccessRequest) api.BotAccessAnswer {
	allow := api.BotAccessAnswer{Decision: api.BotAccessAllow}
	_, git, ok, err := s.store.GitBotOf(req.SessionID)
	if err != nil {
		slog.Warn("bots: read a session's bot for bot-access", "session", req.SessionID, "err", err)
		return allow
	}
	off := gitOff(git)
	if !ok || len(off) == 0 {
		return allow
	}
	allow.Locked, allow.OfflineReason = true, prompt.For(s.relay.Lang()).BotGitUnreachable
	actions := mcpActions(req.MCPTool)
	if req.Command != "" {
		actions = append(actions, gitActions(req.Command, req.Cwd, s.refs)...)
	}
	blocked := slices.DeleteFunc(slices.Clone(off), func(a string) bool { return !slices.Contains(actions, a) })
	if len(blocked) == 0 {
		return allow
	}
	allow.Decision, allow.Reason = api.BotAccessDeny, s.deniedReason(blocked)
	return allow
}

// gitOff are the actions git leaves off, in api.GitMerge, api.GitPush,
// api.GitTag order.
func gitOff(git api.BotGit) []string {
	var off []string
	for _, a := range []struct {
		name string
		on   bool
	}{{api.GitMerge, git.Merge}, {api.GitPush, git.Push}, {api.GitTag, git.Tag}} {
		if !a.on {
			off = append(off, a.name)
		}
	}
	return off
}

func (s *Service) deniedReason(blocked []string) string {
	c := prompt.For(s.relay.Lang())
	words := map[string]string{api.GitPush: c.BotGitPush, api.GitTag: c.BotGitTag, api.GitMerge: c.BotGitMerge}
	var names []string
	for _, a := range blocked {
		names = append(names, words[a])
	}
	return fmt.Sprintf(c.BotGitDenied, strings.Join(names, c.BotGitJoin))
}

// SetGit switches the git actions a bot's sessions may run. It reaches them
// on their next tool call, since /bot-access reads the store each time.
func (s *Service) SetGit(_ context.Context, o api.SetBotGitOptions) (api.None, error) {
	if _, ok, err := s.store.Bot(o.SessionID); err != nil || !ok {
		if err == nil {
			err = fmt.Errorf("session %q is no bot", o.SessionID)
		}
		return api.None{}, err
	}
	if err := s.store.SetBotGit(o.SessionID, o.Git); err != nil {
		return api.None{}, err
	}
	s.emitBots()
	return api.None{}, nil
}

// unheldReason is why session id, working for a bot, does not hold its git
// switches, "" when it does or nobody knows yet: a Cursor CLI chat runs no
// hook, and a plugin release before agentplugin.BotAccessRelease has none
// that asks. A session that has not reported yet is not counted.
func (s *Service) unheldReason(id string) string {
	if s.store.SessionKind(id) == providers.Cursor && s.store.SessionView(id) == api.ViewChat {
		return api.GitUnheldNoHooks
	}
	release := s.term.PluginRelease(id)
	if release != "" && !agentplugin.HoldsBotAccess(release) {
		return api.GitUnheldOldPlugin
	}
	return ""
}

// gitUnheld lists, for a bot, its sessions where a switch does not hold: its
// chat, its channel seats and its routine sessions.
func (s *Service) gitUnheld(bot string, routines []api.Routine) []api.BotGitUnheld {
	ids := []string{bot}
	if seats, err := s.store.Seats(bot); err == nil {
		ids = append(ids, seats...)
	} else {
		slog.Warn("bots: read a bot's seats", "bot", bot, "err", err)
	}
	for _, r := range routines {
		ids = append(ids, r.Seat)
	}
	out := []api.BotGitUnheld{}
	for _, id := range ids {
		if id == "" || slices.ContainsFunc(out, func(u api.BotGitUnheld) bool { return u.SessionID == id }) {
			continue
		}
		if reason := s.unheldReason(id); reason != "" {
			out = append(out, api.BotGitUnheld{SessionID: id, Reason: reason})
		}
	}
	return out
}

// noteRelease emits the bots again when a session's plugin release changes,
// which can move it in or out of a bot's GitUnheld.
func (s *Service) noteRelease(id string) {
	release := s.term.PluginRelease(id)
	s.mu.Lock()
	changed := s.releases[id] != release
	s.releases[id] = release
	s.mu.Unlock()
	if !changed {
		return
	}
	if _, _, ok, err := s.store.GitBotOf(id); err == nil && ok {
		s.emitBots()
	}
}

// checkoutRefs reads a push's names from the checkout it runs in.
type checkoutRefs struct{}

func (checkoutRefs) kind(cwd, name string) refKind {
	if cwd == "" || name == "" {
		return refNone
	}
	branch := gitQuiet(cwd, "show-ref", "--verify", "--quiet", "refs/heads/"+name) == nil
	tag := gitQuiet(cwd, "show-ref", "--verify", "--quiet", "refs/tags/"+name) == nil
	switch {
	case branch && !tag:
		return refBranch
	case tag && !branch:
		return refTag
	}
	return refBoth
}

func (checkoutRefs) followTags(cwd string) bool {
	if cwd == "" {
		return false
	}
	out, err := gitOutput(cwd, "config", "--bool", "--get", "push.followTags")
	return err == nil && strings.TrimSpace(out) == "true"
}

func gitQuiet(cwd string, args ...string) error {
	_, err := gitOutput(cwd, args...)
	return err
}

func gitOutput(cwd string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), gitLookTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", append([]string{"-C", cwd}, args...)...)
	cmd.Env = gitutil.NoPrompt(os.Environ())
	out, err := cmd.Output()
	return string(out), err
}
