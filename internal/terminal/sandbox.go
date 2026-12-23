package terminal

import (
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/lichdotdev/lich/internal/artifact"
	"github.com/lichdotdev/lich/internal/claudeprofile"
	"github.com/lichdotdev/lich/internal/project"
	"github.com/lichdotdev/lich/internal/providers"
	"github.com/lichdotdev/lich/internal/sandbox"
	"github.com/lichdotdev/lich/internal/store"
)

// wrapSandbox rewrites a session's spawn so its whole process tree runs
// confined: a private empty home holding only the provider's own state, the
// machine read-only, and write access to the checkout alone (internal/sandbox).
//
// It is the outermost wrapper, so everything put in front of the provider is
// confined too.
//
// home is the user's home directory, passed in rather than resolved here so the
// decision stays testable; an empty one returns the spawn untouched, because a
// sandbox whose private home has no path is one that would confine a session to
// nothing it can name.
//
// reads are this session's own read-only paths: where its dropped-file copies
// live (sessionDropDir), so a file dragged onto a confined terminal is a file
// the agent can actually open, and the shell-integration scripts. Both sit
// under lich's config directory, which the sandbox hides, so they are mounted
// back after it (sandbox.Spec's Session). Empty entries are left out.
//
// writes are this session's own writable paths under that hidden directory:
// its artifact directory (internal/artifact), where the agent writes the pages
// its browser opens. Empty entries are left out.
//
// profileDir is the Claude Code profile the session runs in, "" for Personal:
// a profile lives under lich's config dir, which the sandbox mounts read-only,
// so it is bound writable on top. The links inside it reach Personal's
// directory, which the provider's state already mounts, and the plugin store
// beside the profiles, bound writable too: Claude Code writes each running
// version's .in_use marker through the link.
//
// The second return is what the sandbox skipped for being a symlink, home-
// relative (sandbox.Spec's SkippedLinks). It rides back with the spawn because
// this is the only moment anything resolves it, and a session that cannot find
// its own ~/.gitconfig is owed the reason.
func wrapSandbox(
	spec ptySpec, kind, home string, reads, writes []string, profileDir string, confined bool, creds sandboxCreds,
) (ptySpec, []string, error) {
	if !confined || home == "" || !sandbox.Available() {
		return spec, nil, nil
	}
	gitCommon, err := project.OwnCommonDir(spec.dir)
	if err != nil {
		return ptySpec{}, nil, err
	}
	read := append(executables(spec.bin), reads...)
	sb := sandbox.Describe(kind, home, spec.dir, gitCommon, read, creds.sshAgent)
	sb.Checkout = spec.checkout
	for _, dir := range writes {
		if dir != "" {
			sb.Write = append(sb.Write, dir)
		}
	}
	if profileDir != "" {
		sb.Write = append(sb.Write, profileDir)
		// A bind of a missing source fails the whole spawn, and a profile that
		// never installed a plugin has no store yet.
		store := claudeprofile.PluginStore(profileDir)
		if info, err := os.Stat(store); kind == providers.Claude && err == nil && info.IsDir() {
			sb.Write = append(sb.Write, store)
		}
	}
	bin, args, err := sandbox.Wrap(sb, spec.bin, spec.args)
	if err != nil {
		return ptySpec{}, nil, err
	}
	// Wrap looks for the backend again, and hands the command back as it was
	// when it is gone.
	spec.sandboxed = bin != spec.bin
	spec.bin, spec.args = bin, args
	if setting, ok := confinedEnv[kind]; ok {
		spec.env = append(spec.env, setting)
	}
	// The token goes in the child's environment rather than through bubblewrap's
	// --setenv, which would write it into an argument list any process on the
	// machine can read out of /proc.
	if creds.ghEnv != "" {
		spec.env = append(spec.env, creds.ghEnv)
	}
	return spec, sb.SkippedLinks, nil
}

// confinedEnv is what a provider is told in a confined spawn so it does not
// open on a screen the sandbox makes moot, the first thing an unattended
// session would otherwise stop on.
var confinedEnv = map[string]string{
	// Read as "every folder is trusted", which skips the trust question
	// (measured on 2.1.302): what the question guards against, a folder's own
	// settings running on the machine, is what the sandbox confines.
	providers.Claude: "CLAUDE_CODE_SANDBOXED=1",
	// Skips the first-run setup wizard (measured on 18.8.9). A profile's
	// config.yml is a link into Personal, which the sandbox does not mount,
	// so a confined omp reads no setup as done and opens on "Sign in".
	providers.OMP: "OMP_SKIP_SETUP=1",
}

// confinedTrustArgs are the flags that keep a confined session from opening on
// its provider's "trust this folder?" question, for the same reason
// confinedEnv carries Claude Code's variable. They go first in the argv, which
// every provider given one reads as a global option.
func confinedTrustArgs(kind, cwd string, confined bool) []string {
	if !confined {
		return nil
	}
	switch kind {
	case providers.Codex:
		return []string{"-c", codexTrustOverride(codexTrustRoot(cwd))}
	case providers.Cursor:
		return []string{"--trust"}
	}
	return nil
}

// codexTrustRoot is the folder Codex keys a checkout's trust by: the main
// checkout's top, which is what accepting its question in a linked worktree
// records (measured on 0.144.5 and 0.162.1). Outside a repository it is the
// folder itself, which 0.144.5 asks about and 0.162.1 does not.
func codexTrustRoot(cwd string) string {
	top, origin := project.CheckoutRoots(cwd)
	switch {
	case origin != "":
		return origin
	case top != "":
		return top
	}
	return cwd
}

// codexTrustOverride is a `-c` value trusting root. Only an inline table works:
// the dotted `projects."<root>".trust_level` form still asks (measured on
// 0.144.5 and 0.162.1), and neither writes to config.toml.
func codexTrustOverride(root string) string {
	return "projects={" + strconv.Quote(root) + `={trust_level="trusted"}}`
}

// sandboxCreds is what a confined session is handed to act on the network as the
// user: the ssh agent a push authenticates through, and the GitHub token gh
// works through. The zero value is the sandbox as it first shipped — a session
// that commits locally and hands the push back to whoever is watching.
//
// They are two answers rather than one because they open different doors. The
// agent signs with every identity loaded into it, for any host; the token is one
// account's, carrying the scopes that account was granted. Wanting gh to work is
// not wanting to hand over your ssh keys.
type sandboxCreds struct {
	// sshAgent binds the host's ssh-agent socket into the session.
	sshAgent bool
	// ghEnv is the GitHub token's environment entry to put in the session's
	// environment (project.GHTokenEnv), or "" for none — which is also what a
	// token lookup that failed leaves behind.
	ghEnv string
}

// sandboxCredentials reads what this session's project allows a confined spawn to
// carry in. An unconfined session gets nothing here: it already runs with the
// user's ssh agent, and its token comes from withAccountToken.
//
// The grants carry no provider — they describe what is inside the sandbox, not
// who runs in it (internal/store/settings.go) — which is why the provider is not
// a parameter here even though the rung above it is keyed by one.
//
// The account is the project's own gh account (the store's "vcs.account"), so a
// confined session answers as the account the rest of lich answers as for this
// repository rather than as whichever one gh has active.
//
// Ceiling: one `gh auth token` subprocess in front of every confined spawn that
// asks for it, capped by the project package's own timeout. gh's tokens are
// short-lived and gh owns their refresh, so caching one here would mean owning
// the invalidation too — the same trade internal/project already priced.
func (s *Service) sandboxCredentials(projectID, cwd string, confined bool) sandboxCreds {
	if !confined {
		return sandboxCreds{}
	}
	creds := sandboxCreds{sshAgent: s.store.SandboxSSHAgent(projectID)}
	if s.store.SandboxGHToken(projectID) {
		creds.ghEnv = project.GHTokenEnv(s.store.GHAccountForPath(cwd))
	}
	return creds
}

// withAccountToken hands an unconfined session the token of its project's gh
// account, so its gh answers as the account the rest of lich answers as for
// this repository rather than as whichever one gh has active — which drifts on
// its own between accounts on the same host. A project with no account keeps
// the user's environment untouched; a confined session gets its token through
// sandboxCredentials, behind the sandbox's own grant.
//
// The token is read once, at the spawn: an account logged in again or revoked
// since reaches the session only when it is spawned again. Any GH_TOKEN the
// user exported is replaced rather than shadowed, because a duplicate key is
// resolved differently per platform.
func (s *Service) withAccountToken(spec ptySpec, cwd string, confined bool) ptySpec {
	if confined {
		return spec
	}
	account := s.store.GHAccountForPath(cwd)
	if account == "" {
		return spec
	}
	entry := project.GHTokenEnv(account)
	if entry == "" {
		return spec
	}
	spec.env = replaceEnv(spec.env, entry)
	return spec
}

// withScopedToken swaps the launch token out of a confined session's
// environment for one minted for that session alone (scoped.go). An
// unconfined session keeps the launch token: it already runs on the machine
// with the user's whole account, and the window's own flows run through it.
func (s *Service) withScopedToken(spec ptySpec, id string, confined bool) (ptySpec, error) {
	if !confined || s.ws == nil {
		return spec, nil
	}
	token, err := s.ws.mintScoped(id)
	if err != nil {
		return spec, err
	}
	spec.env = replaceEnv(spec.env, "LICH_TOKEN="+token)
	return spec, nil
}

// replaceEnv is env with entry's variable set to entry's value alone.
func replaceEnv(env []string, entry string) []string {
	name, _, _ := strings.Cut(entry, "=")
	return append(slices.DeleteFunc(slices.Clone(env), func(kv string) bool {
		return strings.HasPrefix(kv, name+"=")
	}), entry)
}

// sessionDropDir is the directory holding the copies of the files dropped into
// one session (internal/drop), created here because a bind mount of a source
// that does not exist yet is dropped from the spec — and the first drop of the
// session comes long after the spawn.
//
// One session's directory rather than the whole copies tree, so a confined
// session reads what was dropped into it and not what was dropped into the
// session beside it. Empty when there is nothing to mount, which costs the
// session its drops and never its spawn — and for an unconfined session, which
// reads the copy at its real path like any other file and would otherwise leave
// an empty directory behind for every spawn.
func sessionDropDir(dropDir, filesKey string, confined bool) string {
	if !confined || dropDir == "" || filesKey == "" {
		return ""
	}
	dir := filepath.Join(dropDir, filesKey)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		slog.Warn("session drop dir", "dir", dir, "err", err)
		return ""
	}
	return dir
}

// sessionArtifactDir is the artifact directory of the session whose files key
// (store.SessionFilesKey) is filesKey, created now: a confined spawn binds it, and a bind whose source is missing
// fails the spawn. Empty when there is none to give, which costs the session
// its artifacts and never its spawn.
func sessionArtifactDir(root, filesKey string) string {
	dir := artifact.SessionDir(root, filesKey)
	if dir == "" {
		return ""
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		slog.Warn("session artifact dir", "dir", dir, "err", err)
		return ""
	}
	return dir
}

// executables are the directories holding the binaries a confined spawn has to
// reach: the one it runs, and the lich binary a session calls back through
// (LICH_BIN — the `lich` CLI and the MCP server the provider is handed both run
// it). Both are regularly installed inside the home the sandbox is about to
// empty, and a `task dev` build is under /tmp, which the sandbox replaces too.
//
// Directories rather than the executables themselves, and every hop of their
// symlink chains: see sandbox.BinaryDirs, which is where that decision and the
// spawn failure behind it are written down.
func executables(bin string) []string {
	var dirs []string
	for _, name := range []string{bin, lichBin()} {
		if name == "" {
			continue
		}
		dirs = append(dirs, sandbox.BinaryDirs(name)...)
	}
	return dirs
}

// confined answers whether one session runs in the sandbox, and records the
// answer on its own row: the row's own value when it has one, otherwise the
// provider's rung for this project and checkout.
//
// The row wins outright, in both directions. A session the user opened confined
// stays confined through every later spawn — a reopened window, a respawn, the resume of
// a parked worktree session — and one they deliberately opened on the machine is
// not quietly confined later because the rung moved under it.
//
// Writing the verdict back is what makes that true for a session nobody was
// asked about, and it is also what the window reads to mark a confined card: the
// decision takes a rung, a checkout and an override to reach, and the card is
// not the place to reach it a second time. A failed write costs the mark on the
// card, never the confinement — the spawn already has its answer.
func confined(s sandboxStore, sessionID, kind, projectID, cwd string) bool {
	answer := false
	switch s.SessionSandbox(sessionID) {
	case store.SessionConfined:
		answer = true
	case store.SessionUnconfined:
		answer = false
	default:
		answer = s.SandboxDefault(kind, projectID, cwd)
	}
	record := store.SessionUnconfined
	if answer {
		record = store.SessionConfined
	}
	if err := s.SetSessionSandbox(sessionID, record); err != nil {
		slog.Warn("record sandbox verdict", "session", sessionID, "err", err)
	}
	return answer
}

// sandboxStore is the store as this file uses it, named separately so the
// decision above can be tested against a stub rather than a database.
type sandboxStore interface {
	SessionSandbox(sessionID string) string
	SandboxDefault(providerID, projectID, cwd string) bool
	SetSessionSandbox(sessionID, sandbox string) error
}

// userHome is the home directory the sandbox replaces, or "" when it cannot be
// resolved — which wrapSandbox reads as "do not confine", because a sandbox
// built around the wrong home is one that hides the checkout from the session.
func userHome() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return home
}
