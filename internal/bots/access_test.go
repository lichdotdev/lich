package bots

import (
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/internal/agentplugin"
	"github.com/lichdotdev/lich/internal/providers"
)

// fakeRefs is a checkout holding the branches and tags named, by bare name.
type fakeRefs struct {
	kinds  map[string]refKind
	follow bool
}

func (f fakeRefs) kind(_, name string) refKind { return f.kinds[name] }
func (f fakeRefs) followTags(string) bool      { return f.follow }

var checkout = fakeRefs{kinds: map[string]refKind{"main": refBranch, "feat/x": refBranch, "v1.2.3": refTag, "dual": refBoth}}

func TestGitActions(t *testing.T) {
	push, tag, merge := []string{api.GitPush}, []string{api.GitTag}, []string{api.GitMerge}
	both := []string{api.GitPush, api.GitTag}
	cases := []struct {
		line string
		refs fakeRefs
		want []string
	}{
		{"git status", checkout, nil},
		{"git push", checkout, push},
		{"git push", fakeRefs{follow: true}, both},
		{"git push origin main", checkout, push},
		{"git push -u origin feat/x", checkout, push},
		{"git push origin v1.2.3", checkout, tag},
		{"git push origin dual", checkout, both},
		{"git push origin unknown", checkout, both},
		{"git push origin refs/tags/x", checkout, tag},
		{"git push origin HEAD:refs/tags/x", checkout, tag},
		{"git push origin +HEAD:refs/heads/main", checkout, push},
		{"git push origin HEAD", checkout, push},
		{"git push origin tag v2", checkout, tag},
		{"git push origin --delete v1.2.3", checkout, tag},
		{"git push origin :main", checkout, push},
		{"git push --tags", checkout, tag},
		{"git push --tags origin main", checkout, both},
		{"git push --follow-tags", checkout, both},
		{"git push --mirror", checkout, both},
		{"git push --all origin", checkout, push},
		{"git push -o ci.skip origin main", checkout, push},
		{"git -C sub -c core.x=y push origin main", checkout, push},
		{"FOO=1 env BAR=2 git push", checkout, push},
		{"/usr/bin/git push", checkout, push},
		{"cd x && git commit -m 'a; b' && git push origin v1.2.3", checkout, tag},
		{"echo 'git push'", checkout, nil},
		{`bash -c "git push origin main"`, checkout, push},
		{"gh pr merge 12 --squash", checkout, merge},
		{"gh pr merge --auto --squash", checkout, merge},
		{"gh pr view 12", checkout, nil},
		{"gh release create v1.3.0", checkout, tag},
		{"gh api -X PUT repos/o/r/pulls/12/merge", checkout, merge},
		{"gh api repos/o/r/merges -f base=main -f head=x", checkout, merge},
		{"gh api repos/o/r/pulls/12", checkout, nil},
		{"git push origin main", fakeRefs{kinds: checkout.kinds, follow: true}, both},
		{"git push --no-follow-tags origin main", fakeRefs{kinds: checkout.kinds, follow: true}, push},
		{"git -c push.followTags=true push origin main", checkout, both},
		{"git -c push.followtags=false push origin main", fakeRefs{kinds: checkout.kinds, follow: true}, push},
		{"timeout 60 git push origin main", checkout, push},
		{"timeout -s KILL 5m git push origin main", checkout, push},
		{"nice -n 5 git push origin main", checkout, push},
		{"stdbuf -oL git push origin main", checkout, push},
		{"sudo -u deploy git push origin main", checkout, push},
		{"env -i HOME=/x git push origin main", checkout, push},
		{"if true; then git push origin main; fi", checkout, push},
		{"! git push origin main", checkout, push},
		{"{ git push origin main; }", checkout, push},
		{"for r in a b; do git push origin main; done", checkout, push},
		{"bash -lc 'git push origin main'", checkout, push},
		{"echo $(git push origin main)", checkout, push},
		{"echo `gh pr merge 3`", checkout, merge},
		{"(git push origin main)", checkout, push},
		{"glab mr accept 12", checkout, merge},
		{"gh release new v1", checkout, tag},
		{"gh repo create o/r --source . --push", checkout, push},
		{"gh repo create o/r --source .", checkout, nil},
		{"glab mr create --push --fill", checkout, push},
		{`gh api graphql -f query='mutation { mergePullRequest(input: {pullRequestId: "x"}) { clientMutationId } }'`, checkout, merge},
		{`gh api graphql -f query='mutation { enablePullRequestAutoMerge(input: {}) { clientMutationId } }'`, checkout, merge},
		{`glab api graphql -f query='mutation { mergeRequestAccept(input: {}) { errors } }'`, checkout, merge},
		{"glab mr merge 3", checkout, merge},
		{"glab release create v1", checkout, tag},
		{"glab api -X PUT projects/1/merge_requests/3/merge", checkout, merge},
	}
	for _, c := range cases {
		if got := gitActions(c.line, "/repo", c.refs); !slices.Equal(got, c.want) {
			t.Errorf("gitActions(%q) = %v, want %v", c.line, got, c.want)
		}
	}
}

func TestMCPActions(t *testing.T) {
	for tool, want := range map[string]bool{
		"mcp__github__merge_pull_request":  true,
		"github/merge_pull_request":        true,
		"gitlab_merge_merge_request":       true,
		"mcp__github__create_pull_request": false,
		"mcp__lich__list_sessions":         false,
		"":                                 false,
	} {
		if got := len(mcpActions(tool)) > 0; got != want {
			t.Errorf("mcpActions(%q) merges = %v, want %v", tool, got, want)
		}
	}
}

// A real checkout: the refs a push names are read from git itself.
func TestCheckoutRefs(t *testing.T) {
	dir := t.TempDir()
	for _, args := range [][]string{
		{"init", "-q", "-b", "main"},
		{"-c", "user.email=a@b", "-c", "user.name=a", "commit", "-q", "--allow-empty", "-m", "x"},
		{"tag", "v1"},
		{"branch", "dual"},
		{"tag", "dual"},
		{"config", "push.followTags", "true"},
	} {
		if out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	r := checkoutRefs{}
	for name, want := range map[string]refKind{"main": refBranch, "v1": refTag, "dual": refBoth, "nope": refBoth} {
		if got := r.kind(dir, name); got != want {
			t.Errorf("kind(%q) = %v, want %v", name, got, want)
		}
	}
	if !r.followTags(dir) || r.followTags(filepath.Join(dir, "missing")) {
		t.Error("followTags misread push.followTags")
	}
}

// Every provider's session working for a bot gets the same answer: the
// decision is lich's, and only the hook that asks differs per provider.
func TestAccessAcrossProviders(t *testing.T) {
	for _, p := range providers.Registry {
		t.Run(p.ID, func(t *testing.T) {
			r := newRigOf(t, p.ID, "bot", "plain")
			r.refs = checkout
			r.bot(t, "bot")
			if _, err := r.SetGit(t.Context(), api.SetBotGitOptions{SessionID: "bot"}); err != nil {
				t.Fatal(err)
			}
			ask := func(id, line string) api.BotAccessAnswer {
				return r.Access(t.Context(), api.BotAccessRequest{SessionID: id, Tool: "Bash", Command: line, Cwd: "/repo"})
			}
			if a := ask("bot", "git push origin main"); a.Decision != api.BotAccessDeny || !a.Locked || !strings.Contains(a.Reason, "pushing branches") {
				t.Errorf("a bot with push off pushes: %+v", a)
			}
			if a := ask("bot", "git status"); a.Decision != api.BotAccessAllow || !a.Locked {
				t.Errorf("a held bot's status is refused or unlocked: %+v", a)
			}
			if a := ask("plain", "git push origin main"); a.Decision != api.BotAccessAllow || a.Locked {
				t.Errorf("a session of no bot is held: %+v", a)
			}
			if _, err := r.SetGit(t.Context(), api.SetBotGitOptions{SessionID: "bot", Git: api.BotGit{Push: true, Merge: true}}); err != nil {
				t.Fatal(err)
			}
			if a := ask("bot", "git push origin main"); a.Decision != api.BotAccessAllow {
				t.Errorf("push turned on is refused: %+v", a)
			}
			if a := ask("bot", "git push origin dual"); a.Decision != api.BotAccessDeny || !strings.Contains(a.Reason, "pushing tags") {
				t.Errorf("a push that may be a tag passes with tags off: %+v", a)
			}
			m := r.Access(t.Context(), api.BotAccessRequest{SessionID: "bot", Tool: "mcp", MCPTool: "mcp__github__merge_pull_request"})
			if m.Decision != api.BotAccessAllow {
				t.Errorf("merge turned on is refused: %+v", m)
			}
			if _, err := r.SetGit(t.Context(), api.SetBotGitOptions{SessionID: "bot", Git: api.BotGit{Push: true, Tag: true, Merge: true}}); err != nil {
				t.Fatal(err)
			}
			if a := ask("bot", "git push --mirror"); a.Decision != api.BotAccessAllow || a.Locked {
				t.Errorf("a bot with every switch on is held: %+v", a)
			}
		})
	}
}

// A session a bot opened, and the ones that one opens, answer to the bot's
// switches: delegating is no way around them.
func TestAccessHoldsSessionsTheBotOpened(t *testing.T) {
	r := newRig(t, "bot")
	r.refs = checkout
	r.bot(t, "bot")
	if _, err := r.SetGit(t.Context(), api.SetBotGitOptions{SessionID: "bot"}); err != nil {
		t.Fatal(err)
	}
	for _, s := range []struct{ id, from string }{{"child", "bot"}, {"grandchild", "child"}} {
		if _, err := r.db.AddSessionFrom(t.Context(), api.AddSessionFromOptions{ProjectID: "p1", SessionID: s.id, Label: s.id, Kind: "claude", NextSeq: 10, OriginID: s.from}); err != nil {
			t.Fatal(err)
		}
		if err := r.db.SetSessionGitBot(s.id, s.from); err != nil {
			t.Fatal(err)
		}
	}
	for _, id := range []string{"child", "grandchild"} {
		a := r.Access(t.Context(), api.BotAccessRequest{SessionID: id, Tool: "Bash", Command: "gh pr merge 3", Cwd: "/repo"})
		if a.Decision != api.BotAccessDeny {
			t.Errorf("%s merges for a bot switched off: %+v", id, a)
		}
	}
	// child's row going does not free the session it opened: each records its
	// bot at birth.
	if err := r.db.DeleteSession("p1", "child", ""); err != nil {
		t.Fatal(err)
	}
	if a := r.Access(t.Context(), api.BotAccessRequest{SessionID: "grandchild", Tool: "Bash", Command: "gh pr merge 3"}); a.Decision != api.BotAccessDeny {
		t.Errorf("a session whose opener is gone merges: %+v", a)
	}
}

// A held bot that drops its role stays held, and so does a session it
// opened, which also keeps the bot's switches when it takes a role.
func TestAHeldBotCannotFreeItself(t *testing.T) {
	r := newRig(t, "bot")
	r.refs = checkout
	r.bot(t, "bot")
	if _, err := r.SetGit(t.Context(), api.SetBotGitOptions{SessionID: "bot", Git: api.BotGit{Tag: true, Merge: true}}); err != nil {
		t.Fatal(err)
	}
	if _, err := r.db.AddSessionFrom(t.Context(), api.AddSessionFromOptions{ProjectID: "p1", SessionID: "child", Label: "child", Kind: "claude", NextSeq: 10, OriginID: "bot"}); err != nil {
		t.Fatal(err)
	}
	if err := r.db.SetSessionGitBot("child", "bot"); err != nil {
		t.Fatal(err)
	}
	push := func(id string) api.BotAccessAnswer {
		return r.Access(t.Context(), api.BotAccessRequest{SessionID: id, Tool: "Bash", Command: "git push origin main"})
	}
	if _, err := r.SetOwnRole(t.Context(), api.SetOwnRoleOptions{From: "bot", Role: ""}); err != nil {
		t.Fatal(err)
	}
	if _, ok, _ := r.db.Bot("bot"); ok {
		t.Fatal("the role is still there")
	}
	for _, id := range []string{"bot", "child"} {
		if a := push(id); a.Decision != api.BotAccessDeny {
			t.Errorf("%s pushes once the held bot dropped its role: %+v", id, a)
		}
	}
	if _, err := r.SetOwnRole(t.Context(), api.SetOwnRoleOptions{From: "bot", Role: "Back"}); err != nil {
		t.Fatal(err)
	}
	if b, _, _ := r.db.Bot("bot"); b.Git != (api.BotGit{Tag: true, Merge: true}) {
		t.Errorf("the role taken back came with %+v, want the switches it had", b.Git)
	}
	if _, err := r.SetOwnRole(t.Context(), api.SetOwnRoleOptions{From: "child", Role: "Free"}); err != nil {
		t.Fatal(err)
	}
	if a := push("child"); a.Decision != api.BotAccessDeny {
		t.Errorf("a session the held bot opened freed itself by becoming a bot: %+v", a)
	}
}

// The person frees a session whose agent dropped its role held: by changing
// its switches once the role is back, or by removing the role in the window.
func TestThePersonFreesAKeptBot(t *testing.T) {
	for _, way := range []string{"switches", "role"} {
		t.Run(way, func(t *testing.T) {
			r := newRig(t, "bot")
			r.refs = checkout
			r.bot(t, "bot")
			if _, err := r.db.AddSessionFrom(t.Context(), api.AddSessionFromOptions{ProjectID: "p1", SessionID: "child", Label: "child", Kind: "claude", NextSeq: 10, OriginID: "bot"}); err != nil {
				t.Fatal(err)
			}
			if err := r.db.SetSessionGitBot("child", "bot"); err != nil {
				t.Fatal(err)
			}
			if _, err := r.SetOwnRole(t.Context(), api.SetOwnRoleOptions{From: "bot", Role: ""}); err != nil {
				t.Fatal(err)
			}
			if way == "switches" {
				if _, err := r.SetRole(t.Context(), api.SetBotRoleOptions{SessionID: "bot", Role: "Back"}); err != nil {
					t.Fatal(err)
				}
				if _, err := r.SetGit(t.Context(), api.SetBotGitOptions{SessionID: "bot", Git: api.BotGit{Push: true, Tag: true, Merge: true}}); err != nil {
					t.Fatal(err)
				}
			}
			if _, err := r.SetRole(t.Context(), api.SetBotRoleOptions{SessionID: "bot", Role: ""}); err != nil {
				t.Fatal(err)
			}
			for _, id := range []string{"bot", "child"} {
				if a := r.Access(t.Context(), api.BotAccessRequest{SessionID: id, Tool: "Bash", Command: "git push origin main"}); a.Decision != api.BotAccessAllow {
					t.Errorf("%s is still held once the person freed it: %+v", id, a)
				}
			}
		})
	}
}

// The window is told where a switch does not hold: a Cursor CLI chat runs no
// hook, and a plugin release before the hook has none to ask.
func TestGitUnheld(t *testing.T) {
	r := newRigOf(t, providers.Cursor, "bot")
	r.bot(t, "bot")
	if err := r.db.SetSessionView("bot", api.ViewChat); err != nil {
		t.Fatal(err)
	}
	if got := r.gitUnheld("bot", nil); len(got) != 1 || got[0].Reason != api.GitUnheldNoHooks {
		t.Errorf("Cursor chat unheld = %+v", got)
	}

	r = newRig(t, "bot")
	r.bot(t, "bot")
	if got := r.gitUnheld("bot", nil); len(got) != 0 {
		t.Errorf("a session that never reported is unheld: %+v", got)
	}
	r.f.mu.Lock()
	r.f.releases["bot"] = "0.24.0"
	r.f.mu.Unlock()
	before := r.f.emitted(api.BotsEvent.Name)
	r.Observe("bot", stateBusy)
	if got := r.gitUnheld("bot", nil); len(got) != 1 || got[0].Reason != api.GitUnheldOldPlugin {
		t.Errorf("an old plugin's session unheld = %+v", got)
	}
	if r.f.emitted(api.BotsEvent.Name) == before {
		t.Error("a bot session's new plugin release emitted no bots")
	}
	r.f.mu.Lock()
	r.f.releases["bot"] = agentplugin.BotAccessRelease
	r.f.mu.Unlock()
	if got := r.gitUnheld("bot", nil); len(got) != 0 {
		t.Errorf("a plugin with the hook is unheld: %+v", got)
	}
}

// What a session last reported is dropped with its card, so lich does not keep
// every session that ever ran.
func TestAClosedCardsStateIsForgotten(t *testing.T) {
	r := newRig(t, "bot")
	r.Observe("bot", stateBusy)
	r.CardClosed("bot")
	if _, kept := r.states["bot"]; kept {
		t.Errorf("states = %v, want the closed session gone", r.states)
	}
}
