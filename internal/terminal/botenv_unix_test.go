//go:build unix

package terminal

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/internal/events"
	"github.com/lichdotdev/lich/internal/providers"
	"github.com/lichdotdev/lich/internal/sandbox"
	"github.com/lichdotdev/lich/testexec"
)

const fakeBotValue = "fake-value-3f9a"

// reportBin is an agent that writes what script prints to ./seen, then waits
// for its stdin to close.
func reportBin(t *testing.T, script string) string {
	t.Helper()
	// A version probe runs it where the test is.
	t.Chdir(t.TempDir())
	bin := filepath.Join(t.TempDir(), "agent")
	body := "#!/bin/sh\n{ " + script + "; } > seen.tmp 2>&1; mv seen.tmp seen\nexec cat >/dev/null\n"
	if err := testexec.WriteFile(bin, []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
	return bin
}

// seenBy starts session id of kind in cwd, in mode, and reads what its agent
// reported.
func seenBy(t *testing.T, svc *Service, id, kind, mode, cwd string) string {
	t.Helper()
	opts := api.StartOptions{ID: id, ProjectID: "p1", Cwd: cwd, Kind: kind, Cols: 80, Rows: 24}
	if mode == api.ViewChat {
		p, err := svc.StartChat(t.Context(), opts, ChatLaunch{})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(p.Close)
	} else {
		if _, err := svc.Start(t.Context(), opts); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _, _ = svc.Close(t.Context(), api.SessionIDOptions{ID: id}) })
	}
	var raw []byte
	waitFor(t, func() bool {
		var err error
		raw, err = os.ReadFile(filepath.Join(cwd, "seen"))
		return err == nil
	}, "the agent to report")
	return string(raw)
}

// The one path every provider spawns through, in a terminal and in a chat, hands
// the bot's session its value over the shell's own, and no other session.
func TestABotsVariablesReachItsAgentOnEveryProvider(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	bin := reportBin(t, `echo "$API_TOKEN"`)
	for _, p := range providers.Registry {
		for _, mode := range []string{api.ViewTerminal, api.ViewChat} {
			t.Run(p.ID+"/"+mode, func(t *testing.T) {
				svc := New(stubBins{bin: bin}, nil, events.New())
				// Else Codex's hook check runs the same binary beside the
				// session, without the value, and reports over it.
				svc.ReportCodexHook("", "")
				svc.SetEnv([]string{"PATH=" + os.Getenv("PATH"), "HOME=" + os.Getenv("HOME"), "API_TOKEN=the-shells-own"})
				svc.SetBotEnv(func(id string) []string {
					if id == "bot" {
						return []string{"API_TOKEN=" + fakeBotValue}
					}
					return nil
				})
				if got := seenBy(t, svc, "bot", p.ID, mode, t.TempDir()); got != fakeBotValue+"\n" {
					t.Errorf("the bot's agent read %q", got)
				}
				if got := seenBy(t, svc, "other", p.ID, mode, t.TempDir()); got != "the-shells-own\n" {
					t.Errorf("another session's agent read %q", got)
				}
			})
		}
	}
}

// The value is the agent's environment alone: neither its argv nor what lich
// runs beside it (a title, Codex's hook check, a print call) holds it.
func TestABotsVariablesStayOutOfTheArgvAndTheSideCalls(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	holds := func(list []string) bool {
		return slices.ContainsFunc(list, func(s string) bool { return strings.Contains(s, fakeBotValue) })
	}
	for _, p := range providers.Registry {
		t.Run(p.ID, func(t *testing.T) {
			svc := New(stubBins{bin: "sh", sandboxOn: sandbox.Available()}, nil, events.New())
			svc.SetBotEnv(func(string) []string { return []string{"API_TOKEN=" + fakeBotValue} })
			svc.mu.Lock()
			l, err := svc.prepareSpawnLocked(api.StartOptions{ID: "s1", ProjectID: "p1", Cwd: t.TempDir(), Kind: p.ID}, "", "", false, false, ptyArgs)
			svc.mu.Unlock()
			if err != nil {
				t.Fatal(err)
			}
			if !holds(l.spec.env) {
				t.Fatal("the agent's environment lacks the value")
			}
			if holds(l.spec.args) || holds(ownScope(append([]string{l.spec.bin}, l.spec.args...), l.spec.env)) {
				t.Error("the argv holds the value")
			}
			if holds(l.cli.env) || holds(l.cli.args) {
				t.Error("what a title and the hook check run with holds the value")
			}
			cmd, err := svc.PrintCommand(t.Context(), "s1", p.ID, "p1", home)
			if err != nil {
				t.Fatal(err)
			}
			if holds(cmd.Env) || holds(cmd.Args) {
				t.Error("a print call holds the value")
			}
		})
	}
}

// A variable a spawn sets is one a bot's may not replace.
func TestEveryVariableASpawnSetsIsReserved(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	for _, p := range providers.Registry {
		for _, profile := range []string{"", filepath.Join(t.TempDir(), "work", "agent")} {
			if profile != "" && !hasProfiles(p.ID) {
				continue
			}
			svc := New(stubBins{bin: "sh", lean: true, pasteUnfold: true, projectPath: "/p"}, nil, events.New())
			svc.SetEnv([]string{"PATH=" + os.Getenv("PATH")})
			svc.SetArtifactDir(t.TempDir())
			svc.mu.Lock()
			l, err := svc.prepareSpawnLocked(api.StartOptions{ID: "s1", ProjectID: "p1", Cwd: t.TempDir(), Kind: p.ID}, profile, "", false, false, ptyArgs)
			svc.mu.Unlock()
			if err != nil {
				t.Fatal(err)
			}
			for _, kv := range l.spec.env {
				if name, _, _ := strings.Cut(kv, "="); !api.BotEnvReserved(name) {
					t.Errorf("%s (profile %q) sets %s, which a bot's variable could replace", p.ID, profile, name)
				}
			}
		}
	}
	for _, name := range []string{openCodeQuestionEnv, openCodePasswordEnv, claudeCheckpointEnv, crushConfigVar, crushSkillsVar, claudeDisableMemoryVar, opencodeDisableClaudeVar} {
		if !api.BotEnvReserved(name) {
			t.Errorf("%s is not reserved", name)
		}
	}
}
