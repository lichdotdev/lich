package commitmsg

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/internal/prompt"
	"github.com/lichdotdev/lich/internal/providers"
)

// The test binary stands in for every provider's CLI: run with fakeKindEnv
// set, it logs its arguments and stdin to fakeLogEnv and answers the way that
// provider's print mode does.
const (
	fakeKindEnv  = "COMMITMSG_FAKE_KIND"
	fakeLogEnv   = "COMMITMSG_FAKE_LOG"
	fakeReplyEnv = "COMMITMSG_FAKE_REPLY"
	fakeFailEnv  = "COMMITMSG_FAKE_FAIL"
)

func TestMain(m *testing.M) {
	if kind := os.Getenv(fakeKindEnv); kind != "" {
		os.Exit(fakeCLI(kind))
	}
	os.Exit(m.Run())
}

func fakeCLI(kind string) int {
	stdin, _ := io.ReadAll(os.Stdin)
	log, err := os.OpenFile(os.Getenv(fakeLogEnv), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return 3
	}
	defer log.Close()
	fmt.Fprintf(log, "ARGS %s\nSTDIN %s\n", strings.Join(os.Args[1:], " "), stdin)
	if os.Getenv(fakeFailEnv) != "" {
		fmt.Fprintln(os.Stderr, "Working...\nError: usage limit reached")
		return 1
	}
	reply := os.Getenv(fakeReplyEnv)
	if kind == providers.OpenCode && len(os.Args) > 1 && os.Args[1] == "run" {
		fmt.Printf("{\"type\":\"step_start\",\"sessionID\":\"ses_fake\"}\n{\"type\":\"text\",\"sessionID\":\"ses_fake\",\"part\":{\"text\":%q}}\n", reply)
		return 0
	}
	fmt.Print(reply)
	return 0
}

type fakePrinter struct {
	t       *testing.T
	log     string
	env     []string
	session string
}

func (f *fakePrinter) PrintCommand(ctx context.Context, sessionID, kind, _, cwd string, args ...string) (*exec.Cmd, error) {
	f.session = sessionID
	cmd := exec.CommandContext(ctx, os.Args[0], args...)
	cmd.Dir = cwd
	cmd.Env = append(os.Environ(), append(f.env, fakeKindEnv+"="+kind, fakeLogEnv+"="+f.log)...)
	return cmd, nil
}

func (f *fakePrinter) logged() string {
	data, _ := os.ReadFile(f.log)
	return string(data)
}

type fakeStore struct {
	kinds map[string]string
}

func (f fakeStore) SessionKind(id string) string { return f.kinds[id] }

// stagedRepo is a repository with one commit and one staged change.
func stagedRepo(t *testing.T) string {
	t.Helper()
	repo := t.TempDir()
	git := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", repo}, args...)...)
		cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@t", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@t")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Skipf("git %v: %v (%s)", args, err, out)
		}
	}
	write := func(content string) {
		if err := os.WriteFile(filepath.Join(repo, "a.txt"), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	git("init", "-q", "-b", "main")
	git("config", "maintenance.auto", "false")
	write("one\n")
	git("add", "a.txt")
	git("commit", "-q", "-m", "feat: first subject")
	write("one\nstaged line\n")
	git("add", "a.txt")
	return repo
}

func english() prompt.Lang { return prompt.English }

func TestGitWriteMessageOnEveryProvider(t *testing.T) {
	repo := stagedRepo(t)
	for _, tc := range []struct {
		kind string
		// want is an argument the provider's call must carry; "" for one
		// that is out.
		want string
	}{
		{providers.Claude, "haiku"},
		{providers.Codex, "--ephemeral"},
		{providers.OMP, "@smol"},
		{providers.OpenCode, "title"},
		{providers.Antigravity, ""},
		{providers.Cursor, ""},
		{providers.Kiro, ""},
		{providers.Crush, ""},
	} {
		t.Run(tc.kind, func(t *testing.T) {
			run := &fakePrinter{t: t, log: filepath.Join(t.TempDir(), "log"), env: []string{fakeReplyEnv + "=```\n\"fix: write it\"\n\nBody line.   \n```"}}
			s := New(run, fakeStore{kinds: map[string]string{"s1": tc.kind}}, english)
			got, err := s.GitWriteMessage(context.Background(), api.GitWriteMessageOptions{Path: repo, SessionID: "s1"})
			if tc.want == "" {
				if err == nil || !strings.Contains(err.Error(), "can't write commit messages") {
					t.Fatalf("err = %v, want the provider refused", err)
				}
				if run.logged() != "" {
					t.Errorf("an unsupported provider ran: %s", run.logged())
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if got.Message != "fix: write it\n\nBody line." || got.Read != got.Total || got.Total == 0 {
				t.Errorf("got %+v", got)
			}
			logged := run.logged()
			if !strings.Contains(logged, tc.want) || !strings.Contains(logged, "+staged line") || !strings.Contains(logged, "feat: first subject") {
				t.Errorf("call = %s", logged)
			}
			if run.session != "s1" {
				t.Errorf("ran on session %q's profile, want s1", run.session)
			}
			if deleted := strings.Contains(logged, "ARGS session delete ses_fake"); deleted != (tc.kind == providers.OpenCode) {
				t.Errorf("opencode's session deleted = %v on %s", deleted, tc.kind)
			}
		})
	}
}

func TestGitWriteMessageFailures(t *testing.T) {
	for _, tc := range []struct {
		name, want string
		env        []string
		repo       func(t *testing.T) string
	}{
		{"cli fails", "Claude Code could not write the message: Error: usage limit reached", []string{fakeFailEnv + "=1"}, stagedRepo},
		{"empty reply", "Claude Code wrote no message.", []string{fakeReplyEnv + "=  \n"}, stagedRepo},
		{"nothing staged", "Nothing is staged", nil, func(t *testing.T) string {
			repo := stagedRepo(t)
			if out, err := exec.Command("git", "-C", repo, "reset", "-q").CombinedOutput(); err != nil {
				t.Fatalf("reset: %v (%s)", err, out)
			}
			return repo
		}},
		{"not a repository", "", nil, func(t *testing.T) string { return t.TempDir() }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			run := &fakePrinter{t: t, log: filepath.Join(t.TempDir(), "log"), env: tc.env}
			_, err := New(run, fakeStore{}, english).GitWriteMessage(context.Background(), api.GitWriteMessageOptions{Path: tc.repo(t)})
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("err = %v, want %q", err, tc.want)
			}
		})
	}
}

func TestKindIsTheSessionsElseTheOneTheWindowAskedFor(t *testing.T) {
	store := fakeStore{kinds: map[string]string{"s1": providers.OMP}}
	for _, tc := range []struct {
		opts api.GitWriteMessageOptions
		want string
	}{
		{api.GitWriteMessageOptions{SessionID: "s1", Kind: providers.Codex}, providers.OMP},
		{api.GitWriteMessageOptions{SessionID: "gone", Kind: providers.Codex}, providers.Codex},
		{api.GitWriteMessageOptions{Kind: providers.OpenCode}, providers.OpenCode},
		{api.GitWriteMessageOptions{}, providers.Claude},
	} {
		if got := New(nil, store, english).kind(tc.opts); got != tc.want {
			t.Errorf("kind(%+v) = %q, want %q", tc.opts, got, tc.want)
		}
	}
}

func TestClipDiff(t *testing.T) {
	line := strings.Repeat("x", 99) + "\n"
	for _, tc := range []struct {
		name             string
		diff             string
		wantRead, wantOf int
	}{
		{"small", "a\nb\n", 2, 2},
		{"no final newline", "a\nb", 2, 2},
		{"cut at a whole line", strings.Repeat(line, maxDiffBytes/100+10), maxDiffBytes / 100, maxDiffBytes/100 + 10},
		{"one huge line", strings.Repeat("x", maxDiffBytes*2), 0, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			shown, read, total := clipDiff(tc.diff)
			if read != tc.wantRead || total != tc.wantOf || len(shown) > maxDiffBytes {
				t.Errorf("read %d of %d (%d bytes), want %d of %d", read, total, len(shown), tc.wantRead, tc.wantOf)
			}
		})
	}
}

func TestCleanMessage(t *testing.T) {
	for in, want := range map[string]string{
		"fix: x\n":                     "fix: x",
		"```text\nfix: x\n\nbody\n```": "fix: x\n\nbody",
		"\"fix: x\"":                   "fix: x",
		"fix: x  \n\nbody  \n":         "fix: x\n\nbody",
		"\"fix: x\"\n\nbody":           "fix: x\n\nbody",
		"\"fix: x\n\nbody\"":           "fix: x\n\nbody",
	} {
		if got := cleanMessage(in); got != want {
			t.Errorf("cleanMessage(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestEveryLocaleAsksForTheMessage(t *testing.T) {
	for _, lang := range prompt.Langs {
		text := prompt.For(lang).CommitMessagePrompt
		if strings.Count(text, "%s") != 2 || !strings.Contains(text, "72") {
			t.Errorf("%s: %q", lang, text)
		}
	}
}

// Ask runs Claude Code in the same print mode a commit message does, with no
// tool and no MCP server, the text on stdin, and answers the reply. Every
// other provider is refused without a run (contract change: Codex, oh-my-pi
// and opencode keep tools in print mode), and a failed call is an error.
func TestAskOnEveryProvider(t *testing.T) {
	for _, tc := range []struct {
		kind string
		want string
	}{
		{providers.Claude, "--setting-sources project"},
		{providers.Codex, ""},
		{providers.OMP, ""},
		{providers.OpenCode, ""},
		{providers.Antigravity, ""},
		{providers.Cursor, ""},
		{providers.Kiro, ""},
		{providers.Crush, ""},
	} {
		t.Run(tc.kind, func(t *testing.T) {
			run := &fakePrinter{t: t, log: filepath.Join(t.TempDir(), "log"), env: []string{fakeReplyEnv + "=@ada"}}
			s := New(run, fakeStore{kinds: map[string]string{"s1": tc.kind}}, english)
			got, err := s.Ask(context.Background(), "s1", "p1", t.TempDir(), "who answers?")
			if tc.want == "" {
				if err == nil || run.logged() != "" {
					t.Fatalf("Ask = %q, %v, ran %q; want an error and no run", got, err, run.logged())
				}
				return
			}
			if err != nil || strings.TrimSpace(got) != "@ada" {
				t.Fatalf("Ask = %q, %v, want @ada", got, err)
			}
			if log := run.logged(); !strings.Contains(log, tc.want) || !strings.Contains(log, "STDIN who answers?") {
				t.Fatalf("the call lacks %q or the text:\n%s", tc.want, log)
			}
			run.env = append(run.env, fakeFailEnv+"=1")
			if _, err := s.Ask(context.Background(), "s1", "p1", t.TempDir(), "who answers?"); err == nil || !strings.Contains(err.Error(), "usage limit") {
				t.Fatalf("a failed call answered %v, want its error", err)
			}
		})
	}
}
