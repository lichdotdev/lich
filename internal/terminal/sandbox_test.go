package terminal

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/lichdotdev/lich/internal/providers"
	"github.com/lichdotdev/lich/internal/sandbox"
	"github.com/lichdotdev/lich/internal/store"
)

// stubSandboxStore answers what confined asks, and records what it writes back.
type stubSandboxStore struct {
	row        string
	rungAnswer bool
	recorded   *string
}

func (s stubSandboxStore) SessionSandbox(string) string       { return s.row }
func (s stubSandboxStore) SandboxDefault(_, _, _ string) bool { return s.rungAnswer }

func (s stubSandboxStore) SetSessionSandbox(_, sandbox string) error {
	if s.recorded != nil {
		*s.recorded = sandbox
	}
	return nil
}

// The row wins in both directions: a session opened confined stays confined
// when the rung is turned off under it, and one opened on the machine is not
// confined later because the rung moved.
func TestConfinedPrefersTheSessionRow(t *testing.T) {
	t.Parallel()
	tests := []struct {
		row  string
		rung bool
		want bool
	}{
		{"", false, false},
		{"", true, true},
		{store.SessionConfined, false, true},
		{store.SessionUnconfined, true, false},
		// A value no reader understands is not an answer, so the rung decides.
		{"maybe", true, true},
	}
	for _, tt := range tests {
		got := confined(stubSandboxStore{row: tt.row, rungAnswer: tt.rung}, "s1", providers.Claude, "p1", "/work/wt")
		if got != tt.want {
			t.Errorf("confined(row %q, rung %v) = %v, want %v", tt.row, tt.rung, got, tt.want)
		}
	}
}

func baseSpec() ptySpec {
	return ptySpec{bin: "/bin/sh", args: []string{"-c", "exec claude"}, dir: t0dir}
}

// t0dir is a directory every platform has, so the spec under test names
// something real without a fixture.
const t0dir = "/tmp"

func TestWrapSandboxLeavesAnUnconfinedSpawnAlone(t *testing.T) {
	t.Parallel()
	original := baseSpec()
	for _, tt := range []struct {
		name     string
		home     string
		confined bool
	}{
		{"not confined", "/home/u", false},
		{"no home to empty", "", true},
	} {
		got, _, _ := wrapSandbox(baseSpec(), providers.Claude, tt.home, nil, nil, "", tt.confined, sandboxCreds{})
		if got.bin != original.bin || !slices.Equal(got.args, original.args) {
			t.Errorf("%s: spawn rewritten to %q %v", tt.name, got.bin, got.args)
		}
	}
}

func TestWrapSandboxKeepsTheCommandAndItsArguments(t *testing.T) {
	t.Parallel()
	if !sandbox.Available() {
		t.Skip("no sandbox backend on this machine")
	}
	original := baseSpec()
	got, _, _ := wrapSandbox(baseSpec(), providers.Claude, t.TempDir(), nil, nil, "", true, sandboxCreds{})
	if got.bin == original.bin {
		t.Fatalf("the spawn was not confined: still %q", got.bin)
	}
	// The provider's own argv has to survive intact and in order, at the end —
	// an argument absorbed by the sandbox binary is a session that never starts.
	// The last occurrence, not the first: the binary is also mounted into the
	// sandbox, so its path appears in the mount list before it appears as the
	// command.
	at := lastIndex(got.args, original.bin)
	if at < 0 {
		t.Fatalf("%q is not in the confined argv: %v", original.bin, got.args)
	}
	if want := append([]string{original.bin}, original.args...); !slices.Equal(got.args[at:], want) {
		t.Errorf("confined argv tail = %v, want %v", got.args[at:], want)
	}
	// Everything else about the spawn belongs to the PTY, not to the sandbox.
	if got.dir != original.dir {
		t.Errorf("start directory moved to %q", got.dir)
	}
}

// lastIndex is the position of the final element equal to value, or -1.
func lastIndex(args []string, value string) int {
	for i, arg := range slices.Backward(args) {
		if arg == value {
			return i
		}
	}
	return -1
}

// What a confined spawn needs mounted is the directory holding each binary, not
// the binary — binding the executable itself is what fails the spawn when it is
// a symlink under a directory already mounted (sandbox.BinaryDirs). The missing
// binary case is BinaryDirs' own (TestBinaryDirsOfAMissingBinary); what is here
// is that this caller asks for both binaries and passes the answer through.
func TestExecutablesAreDirectoriesOnDisk(t *testing.T) {
	t.Parallel()
	dirs := executables("sh")
	if len(dirs) == 0 {
		t.Fatal("sh resolved to nothing")
	}
	for _, dir := range dirs {
		info, err := os.Stat(dir)
		if err != nil {
			t.Errorf("%q is not on disk: %v", dir, err)
			continue
		}
		if !info.IsDir() {
			t.Errorf("%q is a file; a mount of it would fail the spawn", dir)
		}
	}
	// The shell's own directory, and the lich binary's — the session calls back
	// through it, and its MCP server runs it.
	shell, err := exec.LookPath("sh")
	if err != nil {
		t.Skip("no sh on PATH")
	}
	if !slices.Contains(dirs, filepath.Dir(shell)) {
		t.Errorf("the spawned binary's directory is missing from %v", dirs)
	}
	if lich := lichBin(); lich != "" {
		if !slices.Contains(dirs, filepath.Dir(lich)) {
			t.Errorf("the lich binary's directory is missing from %v", dirs)
		}
	}
}

// TestSessionDropDirCreatesTheDirectory: the bind is built when the PTY spawns
// and the first file is dropped long after, so the directory has to be there
// already — a bind of a source that does not exist is dropped from the spec,
// and the copy would then land where the session cannot read it.
func TestSessionDropDirCreatesTheDirectory(t *testing.T) {
	t.Parallel()
	copies := t.TempDir()

	got := sessionDropDir(copies, "s1", true)

	if want := filepath.Join(copies, "s1"); got != want {
		t.Fatalf("sessionDropDir = %q, want %q", got, want)
	}
	if info, err := os.Stat(got); err != nil || !info.IsDir() {
		t.Fatalf("sessionDropDir did not create %s (%v)", got, err)
	}
}

// A session with nowhere to keep copies still spawns: it loses its drops, never
// its card. An unconfined one wants no directory at all — it opens the copy at
// the path it was written to, like any other file.
func TestSessionDropDirWithoutABase(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		base, session string
		confined      bool
	}{
		{"", "s1", true},
		{t.TempDir(), "", true},
		{t.TempDir(), "s1", false},
	} {
		if got := sessionDropDir(tt.base, tt.session, tt.confined); got != "" {
			t.Errorf("sessionDropDir(%q, %q, %v) = %q, want none", tt.base, tt.session, tt.confined, got)
		}
	}
	base := t.TempDir()
	if _, err := os.Stat(filepath.Join(base, "s1")); err == nil {
		t.Error("an unconfined session left a copies directory behind")
	}
}

// TestWrapSandboxBindsTheClaudeProfile: a profile lives under lich's config
// dir, which the sandbox mounts read-only, and a session that cannot write its
// own config dir cannot keep a conversation.
func TestWrapSandboxBindsTheClaudeProfile(t *testing.T) {
	t.Parallel()
	if !sandbox.Available() {
		t.Skip("no sandbox backend on this machine")
	}
	profile := t.TempDir()
	got, _, _ := wrapSandbox(baseSpec(), providers.Claude, t.TempDir(), nil, nil, profile, true, sandboxCreds{})
	if !slices.ContainsFunc(got.args, func(arg string) bool { return strings.Contains(arg, profile) }) {
		t.Fatalf("the profile dir %q is not in the confined spawn: %v", profile, got.args)
	}
}

// TestWrapSandboxBindsTheClaudePluginStore: each plugin version a profile
// runs is a link into the store beside the profiles, and Claude Code writes the
// version's .in_use marker through that link, so the store is bound writable
// too or a confined session cannot mark the plugins it runs.
func TestWrapSandboxBindsTheClaudePluginStore(t *testing.T) {
	t.Parallel()
	if !sandbox.Available() {
		t.Skip("no sandbox backend on this machine")
	}
	root := t.TempDir()
	profile, plugins := filepath.Join(root, "work"), filepath.Join(root, "plugin_cache")
	for _, dir := range []string{profile, plugins} {
		if err := os.Mkdir(dir, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	got, _, _ := wrapSandbox(baseSpec(), providers.Claude, t.TempDir(), nil, nil, profile, true, sandboxCreds{})
	if !slices.ContainsFunc(got.args, func(arg string) bool { return strings.Contains(arg, plugins) }) {
		t.Fatalf("the plugin store %q is not in the confined spawn: %v", plugins, got.args)
	}
}

// TestWrapSandboxMountsTheSessionsCopies is the drop's half of the sandbox: a
// file dragged onto a confined terminal is copied by lich outside it, so the
// path pasted at the prompt only names something the agent can open if the
// directory holding it is bound in.
func TestWrapSandboxMountsTheSessionsCopies(t *testing.T) {
	t.Parallel()
	if !sandbox.Available() {
		t.Skip("no sandbox backend on this machine")
	}
	copies := sessionDropDir(t.TempDir(), "s1", true)

	got, _, _ := wrapSandbox(baseSpec(), providers.Claude, t.TempDir(), []string{copies}, nil, "", true, sandboxCreds{})

	// Substring, not an argv element: the two backends spell a mounted path in
	// their own vocabulary — bubblewrap takes it as its own argument
	// (`--ro-bind dir dir`), seatbelt writes it into the profile it is handed as
	// one string (`(allow file-read* (subpath "dir"))`). What the spawn has to
	// carry is the path, not a shape only one of them uses.
	if !slices.ContainsFunc(got.args, func(arg string) bool { return strings.Contains(arg, copies) }) {
		t.Fatalf("the session's copies dir %q is not in the confined spawn: %v", copies, got.args)
	}
}

// TestWrapSandboxBindsTheSessionsArtifacts: the artifact directory sits under
// lich's config dir, which the sandbox hides, and a confined agent that cannot
// write it has nowhere to put the page its browser opens.
func TestWrapSandboxBindsTheSessionsArtifacts(t *testing.T) {
	t.Parallel()
	if !sandbox.Available() {
		t.Skip("no sandbox backend on this machine")
	}
	artifacts := sessionArtifactDir(t.TempDir(), "s1")

	got, _, _ := wrapSandbox(baseSpec(), providers.Claude, t.TempDir(), nil, []string{artifacts, ""}, "", true, sandboxCreds{})

	if !slices.ContainsFunc(got.args, func(arg string) bool { return strings.Contains(arg, artifacts) }) {
		t.Fatalf("the session's artifact dir %q is not in the confined spawn: %v", artifacts, got.args)
	}
}

func TestSessionArtifactDirCreatesTheSessionsOwn(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	dir := sessionArtifactDir(root, "s1")
	if dir != filepath.Join(root, "s1") {
		t.Fatalf("sessionArtifactDir = %q", dir)
	}
	if info, err := os.Stat(dir); err != nil || !info.IsDir() {
		t.Fatalf("the directory was not created: %v", err)
	}
	if got := sessionArtifactDir("", "s1"); got != "" {
		t.Errorf("with no root = %q, want empty", got)
	}
	if got := sessionArtifactDir(root, "../s1"); got != "" {
		t.Errorf("with an id that is not one element = %q, want empty", got)
	}
}

// The token is a credential, and an argument list is public: /proc/<pid>/cmdline
// is readable by every process on the machine, so a token passed through
// bubblewrap's --setenv would be handed to more than the session it is for.
func TestWrapSandboxKeepsTheTokenOutOfTheArguments(t *testing.T) {
	t.Parallel()
	if _, err := exec.LookPath("bwrap"); err != nil {
		t.Skip("bubblewrap is not installed")
	}
	const token = "gho_secret_probe_value"
	got, _, _ := wrapSandbox(baseSpec(), providers.Claude, t.TempDir(), nil, nil, "", true, sandboxCreds{ghEnv: "GH_TOKEN=" + token})

	if !slices.Contains(got.env, "GH_TOKEN="+token) {
		t.Errorf("GH_TOKEN missing from the child environment: %v", got.env)
	}
	if slices.ContainsFunc(got.args, func(a string) bool { return strings.Contains(a, token) }) {
		t.Error("the token reached the argument list, where any process can read it")
	}
}

// No flag, no credential: the sandbox as it shipped puts nothing in the
// environment, so a session that was never granted a token cannot find one.
func TestWrapSandboxAddsNoTokenWithoutOne(t *testing.T) {
	t.Parallel()
	if _, err := exec.LookPath("bwrap"); err != nil {
		t.Skip("bubblewrap is not installed")
	}
	got, _, _ := wrapSandbox(baseSpec(), providers.Claude, t.TempDir(), nil, nil, "", true, sandboxCreds{})
	if slices.ContainsFunc(got.env, func(kv string) bool { return strings.HasPrefix(kv, "GH_TOKEN=") }) {
		t.Errorf("GH_TOKEN set without the flag: %v", got.env)
	}
}

// TestWrapSandboxNamesTheLinksItSkipped is the second return the card's tooltip
// is built from. A dotfile the profile lists and the home answers with a
// symlink is dropped from the mounts (internal/sandbox), so a confined session
// simply does not have it — and the only moment anything knows which ones is
// this call. Asserting only the spec, as the rest of this file does, would let
// wrapSandbox hand back nil and leave a session unable to find its own
// ~/.gitconfig with nothing to read about why.
func TestWrapSandboxNamesTheLinksItSkipped(t *testing.T) {
	t.Parallel()
	if !sandbox.Available() {
		t.Skip("no sandbox backend on this machine")
	}
	home := t.TempDir()
	target := filepath.Join(t.TempDir(), "gitconfig")
	if err := os.WriteFile(target, []byte("[user]\n"), 0o600); err != nil {
		t.Fatalf("write link target: %v", err)
	}
	if err := os.Symlink(target, filepath.Join(home, ".gitconfig")); err != nil {
		t.Fatalf("symlink .gitconfig: %v", err)
	}

	_, links, _ := wrapSandbox(baseSpec(), providers.Claude, home, nil, nil, "", true, sandboxCreds{})

	if !slices.Contains(links, ".gitconfig") {
		t.Errorf("skipped links = %v, want them to name .gitconfig", links)
	}
}

// An unconfined spawn skips nothing, because it mounts nothing: the links are
// the sandbox's own answer, and reporting one for a session running on the
// machine would put a warning on a card that has no sandbox to warn about.
func TestWrapSandboxSkipsNoLinksWhenUnconfined(t *testing.T) {
	t.Parallel()
	if _, links, _ := wrapSandbox(baseSpec(), providers.Claude, t.TempDir(), nil, nil, "", false, sandboxCreds{}); links != nil {
		t.Errorf("an unconfined spawn reported skipped links %v", links)
	}
}

// TestWrapSandboxSkipsClaudesTrustQuestion: a confined Claude Code session is
// told it is sandboxed, which is what makes it skip the "trust this folder?"
// question a session lich opened unattended would otherwise stop on. Another
// provider is told nothing it would not understand.
func TestWrapSandboxSkipsClaudesTrustQuestion(t *testing.T) {
	t.Parallel()
	if !sandbox.Available() {
		t.Skip("no sandbox backend on this machine")
	}
	sandboxed := "CLAUDE_CODE_SANDBOXED=1"
	got, _, _ := wrapSandbox(baseSpec(), providers.Claude, t.TempDir(), nil, nil, "", true, sandboxCreds{})
	if !slices.Contains(got.env, sandboxed) {
		t.Errorf("confined Claude Code env lacks %s: %v", sandboxed, got.env)
	}
	got, _, _ = wrapSandbox(baseSpec(), providers.Codex, t.TempDir(), nil, nil, "", true, sandboxCreds{})
	if slices.Contains(got.env, sandboxed) {
		t.Errorf("confined Codex env carries %s", sandboxed)
	}
	got, _, _ = wrapSandbox(baseSpec(), providers.Claude, t.TempDir(), nil, nil, "", false, sandboxCreds{})
	if slices.Contains(got.env, sandboxed) {
		t.Errorf("unconfined Claude Code env carries %s", sandboxed)
	}
}

// TestConfinedTrustArgs: a confined Codex is told its checkout's main top is
// trusted, as the inline table Codex accepts, and a confined Cursor CLI gets
// --trust; an unconfined spawn and a provider without a flag get nothing.
func TestConfinedTrustArgs(t *testing.T) {
	t.Parallel()
	main, worktree := gitWorktree(t)
	want := []string{"-c", "projects={" + strconv.Quote(main) + `={trust_level="trusted"}}`}
	if got := confinedTrustArgs(providers.Codex, worktree, true); !slices.Equal(got, want) {
		t.Errorf("confined Codex in a worktree = %q, want %q", got, want)
	}
	plain := t.TempDir()
	if got := confinedTrustArgs(providers.Codex, plain, true); !slices.Contains(got, "projects={"+strconv.Quote(plain)+`={trust_level="trusted"}}`) {
		t.Errorf("confined Codex outside a repository = %q, want the folder itself trusted", got)
	}
	if got := confinedTrustArgs(providers.Cursor, worktree, true); !slices.Equal(got, []string{"--trust"}) {
		t.Errorf("confined Cursor CLI = %q, want --trust", got)
	}
	for _, kind := range []string{providers.Codex, providers.Cursor} {
		if got := confinedTrustArgs(kind, worktree, false); got != nil {
			t.Errorf("unconfined %s = %q, want nothing", kind, got)
		}
	}
	if got := confinedTrustArgs(providers.Claude, worktree, true); got != nil {
		t.Errorf("confined Claude Code = %q, want nothing (its trust rides confinedEnv)", got)
	}
}

func TestWrapSandboxSkipsOMPSetup(t *testing.T) {
	t.Parallel()
	if !sandbox.Available() {
		t.Skip("no sandbox backend on this machine")
	}
	got, _, _ := wrapSandbox(baseSpec(), providers.OMP, t.TempDir(), nil, nil, "", true, sandboxCreds{})
	if !slices.Contains(got.env, "OMP_SKIP_SETUP=1") {
		t.Errorf("confined oh-my-pi env lacks OMP_SKIP_SETUP=1: %v", got.env)
	}
}
