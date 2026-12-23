// Package sandbox confines a session's process tree to the work it was opened
// for: a private empty home, the rest of the machine read-only, and write
// access only inside the checkout and the provider's own state directory.
//
// It is the counterweight to skipping permission prompts. An agent running
// unattended edits files and runs commands with the user's whole account behind
// it — every other repository on the disk, every credential in the home
// directory, every dotfile. Confining it costs the session nothing it needs and
// takes the rest of the machine off the table.
//
// It is not a boundary against hostile code. The backends here use namespaces
// and mounts (Linux) or a path policy (macOS) and nothing else: no seccomp
// filter, no Landlock ruleset, no kernel-bug mitigation. It protects a machine
// from an agent working unsupervised, not from something written to break out.
// Running genuinely hostile code still wants a disposable VM.
//
// The backend is selected by build tag behind Available and Wrap, the seam the
// PTY uses (internal/terminal): Linux runs bubblewrap, macOS runs sandbox-exec,
// and every other platform answers that it cannot confine anything.
package sandbox

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"github.com/lichdotdev/lich/internal/claudeprofile"
	"github.com/lichdotdev/lich/internal/providers"
)

// Spec is one confined spawn: what stays writable, what is merely readable, and
// what is not there at all. Everything is an absolute host path, and the paths
// are what the backends translate into their own vocabulary.
//
// Home is the user's real home directory. Inside the sandbox that path exists
// and is empty — the point of the whole exercise — with Write and Read entries
// under it mounted back in one by one.
type Spec struct {
	// Home is the user's home directory, replaced by an empty private one.
	Home string
	// Cwd is the checkout the session works in, writable.
	Cwd string
	// Checkout is the directory Cwd named when the spawn began, nil when it was
	// not read: a Cwd that names another by the time it is mounted is refused.
	Checkout os.FileInfo
	// GitCommon is the repository's common git directory when Cwd is a linked
	// worktree, writable, and empty when Cwd is a repository of its own. Without
	// it every git command in a worktree session fails: the worktree's `.git` is
	// a file pointing at a directory that would not be there.
	GitCommon string
	// Write is every other path bound read-write: the provider's state, and the
	// build caches a toolchain cannot work without.
	Write []string
	// Read is every path bound read-only: configuration and installed
	// toolchains.
	Read []string
	// Hidden is what Read brought in and the session may not see, replaced by
	// an empty directory: lich's own config directory (the launch token in
	// runtime.json, the database, every account's profile) and the worktrees
	// of every other session. Applied after Read and before Session, Write,
	// GitCommon and Cwd, which mount back the parts of it this session owns,
	// and once more over the ones of those that hold it whole (hideAgain).
	Hidden []string
	// Session is this session's own read-only paths: the binaries it runs, its
	// dropped files, the hook scripts. After Hidden, because some of them live
	// under what it hides.
	Session []string
	// SkippedLinks names the paths under Home that were dropped for being
	// symlinks, relative to Home (".gitconfig", ".ssh/known_hosts"). It is not a
	// mount list: it is what the session will not find where it expects it, so
	// the window can say so rather than leave the absence to be discovered by a
	// command that fails inside the sandbox and works outside it.
	SkippedLinks []string
}

// stateDirs is where each provider keeps the state a confined session still
// needs: its credentials, so it can authenticate at all, and its transcript, so
// lich goes on reading the cost and context readouts off it. Bound read-write —
// the session writes its own conversation there.
//
// Each entry is the directory that provider's own docs and CLI name, in the
// same spelling internal/agentplugin and internal/terminal/transcript.go use.
// Each of the three resolves its own harness paths rather than sharing one
// table: they are read at different times, and a package that cannot see a
// provider's env var would answer for it anyway.
//
// A provider missing from here confines to a home with no credentials in it,
// which is a session that opens and cannot log in. The registry is the
// checklist, so all eight are listed.
func stateDirs(providerID, home string) []string {
	switch providerID {
	case providers.Claude:
		// The JSON file beside the directory holds the account, so a session
		// without it starts at the login prompt.
		config := envDir("CLAUDE_CONFIG_DIR", filepath.Join(home, ".claude"))
		dirs := []string{config, filepath.Join(home, ".claude.json")}
		// CLAUDE_CODE_PLUGIN_CACHE_DIR can move the plugins directory out of the
		// config dir; claudeprofile resolves it the way the session will.
		plugins := claudeprofile.PluginsDir(claudeprofile.Personal, config)
		if filepath.IsAbs(plugins) && !strings.HasPrefix(plugins, config+string(filepath.Separator)) {
			dirs = append(dirs, plugins)
		}
		return dirs
	case providers.Codex:
		return []string{envDir("CODEX_HOME", filepath.Join(home, ".codex"))}
	case providers.Antigravity:
		// One directory covers all three things a confined session needs: the
		// OAuth credentials it authenticates with sit at the root (shared with
		// Gemini CLI), its customizations under `config/`, and its conversations
		// under `antigravity-cli/`. No environment variable moves it — 1.1.19
		// falls back to a hardcoded ".gemini" when it cannot resolve the home.
		return []string{filepath.Join(home, ".gemini")}
	case providers.OMP:
		return []string{ompAgentDir(home)}
	case providers.OpenCode:
		// opencode is xdg-basedir on every platform, and splits config from the
		// session store it writes conversations into.
		return []string{
			filepath.Join(configHome(home), "opencode"),
			filepath.Join(dataHome(home), "opencode"),
		}
	case providers.Crush:
		return []string{
			filepath.Join(configHome(home), "crush"),
			filepath.Join(dataHome(home), "crush"),
		}
	case providers.Cursor:
		// Up to three, because Cursor splits its state and reaches two of them
		// without its config dir: `cli-config.json` and the chats are under the
		// config dir (providers.CursorConfigDir, which is not xdg-basedir and
		// says why), the login `auth.json` under its own directory
		// (providers.CursorAuthDir, which is xdg-basedir on Linux), and
		// `~/.cursor` holds the `mcp.json` it reads, its per-project transcripts
		// and its CLI state. With no variable set the first and last are the
		// same directory and the login is in ~/.config/cursor.
		dirs := []string{providers.CursorConfigDir(home)}
		for _, dir := range []string{filepath.Join(home, ".cursor"), providers.CursorAuthDir(home)} {
			if !slices.Contains(dirs, dir) {
				dirs = append(dirs, dir)
			}
		}
		return dirs
	case providers.Kiro:
		// Two, because Kiro splits credentials from everything else and only the
		// first half is xdg-basedir: the login token lives in the SQLite store
		// under the data home (`kiro-cli/data.sqlite3`, key
		// `kirocli:social:token`, and XDG_DATA_HOME is honoured — both measured
		// on 2.21.0), while `~/.kiro` ($KIRO_HOME when set) holds the agents
		// lich installs into, the settings and the conversations usage.go reads.
		// A session with only the second opens at the login prompt.
		return []string{
			filepath.Join(dataHome(home), "kiro-cli"),
			providers.KiroHome(home),
		}
	}
	return nil
}

// ompAgentDir resolves oh-my-pi's agent directory. A named profile wins outright
// over the explicit override — the order `omp config path` was measured to
// apply, and the same rule lives in internal/ompprofile, which
// internal/agentplugin and internal/terminal answer through.
func ompAgentDir(home string) string {
	if profile := os.Getenv("OMP_PROFILE"); profile != "" {
		return filepath.Join(home, ".omp", "profiles", profile, "agent")
	}
	return envDir("PI_CODING_AGENT_DIR", filepath.Join(home, ".omp", "agent"))
}

// envDir returns the directory named by an environment variable, or fallback
// when it is unset. A relative value is ignored: a bind mount needs an absolute
// path, and a provider pointed at a relative one resolves it against a working
// directory this package does not own.
func envDir(name, fallback string) string {
	if dir := os.Getenv(name); filepath.IsAbs(dir) {
		return dir
	}
	return fallback
}

// configHome and dataHome are the XDG directories, which every provider here
// resolves the same way on Linux and macOS alike.
func configHome(home string) string {
	return envDir("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
}

func dataHome(home string) string {
	return envDir("XDG_DATA_HOME", filepath.Join(home, ".local", "share"))
}

// writableCaches are the directories a toolchain writes into on an ordinary
// build, listed by what breaks without them rather than by which tool owns
// them. They hold downloaded dependencies and compiler output — no credentials,
// nothing the user typed — which is why they are the one part of the home a
// confined session may still write outside its own state.
//
// A missing entry is not a warning, it is `go build` failing to write its cache
// in a session that worked yesterday, so the list errs towards including a
// cache rather than towards a smaller sandbox.
var writableCaches = []string{
	".cache",             // XDG, and where go-build, pnpm and pip land
	"go/pkg",             // module downloads; ~/go/bin is read-only below
	".cargo/registry",    // crate downloads
	".npm",               // npm's own cache, which is not XDG
	".bun/install/cache", // bun's package cache
}

// readableToolchain are the directories a session reads to find the language
// versions and tools the project runs on, plus the configuration that makes git
// and the shell behave the way they do outside the sandbox. Read-only: a
// session may use the toolchain it was given and may not install into it.
//
// ~/.config is here as one entry rather than a list of the tools under it,
// because a project uses whichever ones it uses. That is the deliberate hole in
// this profile: a token stored under ~/.config (gh's, for one) is readable
// inside the sandbox. What is not there at all is the material that hole would
// be worth closing for — ~/.ssh, ~/.aws, ~/.gnupg, ~/.kube and every other
// repository on the machine — and none of them is in this list. The two things
// these entries would bring in that are exactly that material, lich's own
// directory under ~/.config and the other sessions' worktrees under
// ~/.local/share, are taken back out (hidden).
var readableToolchain = []string{
	".config",
	".local/bin",
	".local/share",
	".local/state",
	".gitconfig",
	".gitignore_global",
	".asdf",
	".nvm",
	".rustup",
	".cargo/bin",
	".bun/bin",
	".deno",
	"go/bin",
	".pyenv",
	".rbenv",
	".sdkman",
}

// Describe builds the Spec for one confined session: the provider's state and
// the build caches writable, the toolchain and configuration readable, the
// checkout writable, and nothing else in the home there at all.
//
// The display server's socket is in there too, which is the one thing mounted
// back that is not about running the project: without it the agent's own copy
// and its clipboard image paste fail, because both shell out to a tool that has
// to reach the compositor (displaySockets).
//
// extraRead is what the caller knows and this package does not — where the
// binaries the spawn actually runs live. The provider's own executable and the
// lich binary (which the session calls back through, and which serves its MCP
// server) are installed wherever the user put them, which is regularly inside
// the home this call is about to empty. Pass directories, from BinaryDirs.
//
// Paths that do not exist are dropped: a bind mount of a missing source fails
// the whole spawn, and every entry here is optional by nature — a machine
// without Rust has no ~/.cargo, and that is not an error.
func Describe(providerID, home, cwd, gitCommon string, extraRead []string, sshAgent bool) Spec {
	spec := Spec{Home: home, Cwd: cwd, GitCommon: gitCommon}
	write := append(stateDirs(providerID, home), under(home, writableCaches)...)
	read := append(under(home, readableToolchain), displaySockets(home)...)
	if sshAgent {
		read = append(read, AgentSocket(), knownHosts(home))
	}
	m := mounts{home: home}
	spec.Write = m.keep(write)
	spec.Read = m.keep(read)
	spec.Hidden = hidden(home)
	spec.Session = m.keep(nil, []string{pluginHooksDir(home), libraryDir(home)}, extraRead)
	spec.SkippedLinks = m.links
	return spec
}

// lichConfigDir is lich's own directory under the config home, where
// internal/store, internal/singleton and the profiles keep theirs. Spelled
// here as well because the sandbox has to name what it hides, and resolved the
// way os.UserConfigDir resolves it on Linux and the providers' config homes
// are resolved above.
func lichConfigDir(home string) string {
	return filepath.Join(configHome(home), "lich")
}

// pluginHooksDir holds the hook scripts lich installs for the providers that
// have no plugin system of their own (internal/agentplugin, pluginScriptDir)
// and the plugin releases sessions load (BundleDir): the one part of lich's
// directory every confined session may read.
func pluginHooksDir(home string) string {
	return filepath.Join(lichConfigDir(home), "plugin")
}

// libraryDir is lich's library of skills and MCP servers (internal/library),
// which sessions are handed folders of: readable, like the plugin's.
func libraryDir(home string) string {
	return filepath.Join(lichConfigDir(home), "library")
}

// worktreesDir is where lich creates the worktrees its sessions work in
// (internal/project, worktreesRoot): every other session's checkout, which
// the comment above readableToolchain promises is not in the sandbox.
func worktreesDir(home string) string {
	return filepath.Join(dataHome(home), "lich", "worktrees")
}

// hidden resolves the directories the sandbox blanks, following a symlink to
// the directory it names: a hole the user's dotfile manager moved is still a
// hole, and a mount over the link itself would land somewhere else. A path
// that is not there is left out, since there is nothing to hide.
func hidden(home string) []string {
	var out []string
	for _, path := range []string{lichConfigDir(home), worktreesDir(home)} {
		resolved, err := filepath.EvalSymlinks(path)
		if err != nil {
			continue
		}
		if info, err := os.Stat(resolved); err == nil && info.IsDir() {
			out = append(out, resolved)
		}
	}
	return out
}

// ErrLichDir refuses a confined spawn whose checkout would hand the session
// what the sandbox hides from it.
var ErrLichDir = errors.New("the sandbox does not open a session inside lich's own config directory")

// refuse is an error when the checkout or its common git directory resolves
// to lich's config directory, or inside it: mounted, it would be the
// session's to read and write whatever Hidden says. One that does not exist
// is the backend's to report.
func (s Spec) refuse() error {
	lich, err := os.Stat(lichConfigDir(s.Home))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("the sandbox cannot read lich's config directory: %w", err)
	}
	for _, path := range []string{s.Cwd, s.GitCommon} {
		real, err := filepath.EvalSymlinks(path)
		if path == "" || errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return fmt.Errorf("the sandbox cannot resolve the session's checkout: %w", err)
		}
		if inLichDir(real, lich, checkoutRoots(s.Home)) {
			return fmt.Errorf("%w: %s", ErrLichDir, path)
		}
	}
	return nil
}

// inLichDir reports whether path, its links resolved, is lich or inside it,
// and not inside one of roots. Directories are compared as files: a name can
// differ from the one on disk where the file system ignores case.
func inLichDir(path string, lich os.FileInfo, roots []os.FileInfo) bool {
	for dir := path; ; dir = filepath.Dir(dir) {
		info, err := os.Stat(dir)
		if err == nil && os.SameFile(info, lich) {
			return true
		}
		if err == nil && dir != path && slices.ContainsFunc(roots, func(root os.FileInfo) bool { return os.SameFile(info, root) }) {
			return false
		}
		if dir == filepath.Dir(dir) {
			return false
		}
	}
}

// checkoutDirs are where lich itself puts checkouts (internal/project,
// dataDir), which XDG directories set to one path put inside its config
// directory.
func checkoutDirs(home string) []string {
	return []string{worktreesDir(home), filepath.Join(dataHome(home), "lich", "bots")}
}

func checkoutRoots(home string) []os.FileInfo {
	var out []os.FileInfo
	for _, dir := range checkoutDirs(home) {
		if info, err := os.Stat(dir); err == nil {
			out = append(out, info)
		}
	}
	return out
}

// shownBy is where paths, once mounted, show the hidden directories: a mount
// of a directory above one brings it back, under the name the mount is given.
func shownBy(paths, hidden []string) []string {
	var out []string
	for _, path := range paths {
		real, err := filepath.EvalSymlinks(path)
		if err != nil {
			real = path
		}
		for _, dir := range hidden {
			rel, err := filepath.Rel(real, dir)
			if path == "" || err != nil || !filepath.IsLocal(rel) {
				continue
			}
			if at := filepath.Join(path, rel); !slices.Contains(out, at) {
				out = append(out, at)
			}
		}
	}
	return out
}

// HoldsHidden reports whether dir is, or holds, a directory the sandbox hides: a
// checkout opened on the home or on ~/.config, part of which its session does
// not see. Code outside the sandbox that writes there for the session cannot
// take the whole checkout as the session's.
func HoldsHidden(home string, dir os.FileInfo) bool {
	for _, path := range hidden(home) {
		for ; ; path = filepath.Dir(path) {
			if info, err := os.Stat(path); err == nil && os.SameFile(info, dir) {
				return true
			}
			if path == filepath.Dir(path) {
				break
			}
		}
	}
	return false
}

// ErrOtherDir is a path that came to name another directory since a session was
// started in it.
var ErrOtherDir = errors.New("the path names another directory than the one the session was started in")

// Identity is the directory at path, whatever comes to its name later. Read
// off a descriptor: Windows leaves os.Stat's to be looked up by path when it is
// compared.
func Identity(path string) (os.FileInfo, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	return f.Stat()
}

// OpenSame opens the directory at path when it is still born (Identity). The one
// opened is compared, not the path, so nothing can change between the check and
// the use.
func OpenSame(path string, born os.FileInfo) (*os.Root, error) {
	root, err := os.OpenRoot(path)
	if err != nil {
		return nil, err
	}
	info, err := root.Stat(".")
	if err == nil && !os.SameFile(info, born) {
		err = ErrOtherDir
	}
	if err != nil {
		return nil, errors.Join(err, root.Close())
	}
	return root, nil
}

// below keeps the paths that are inside one of dirs.
func below(paths, dirs []string) []string {
	var out []string
	for _, path := range paths {
		if slices.ContainsFunc(dirs, func(dir string) bool {
			return strings.HasPrefix(path, dir+string(filepath.Separator))
		}) {
			out = append(out, path)
		}
	}
	return out
}

// writable is every path the session may write, in the order they are given
// to it: the checkout is last, because nothing may land on top of it but what
// hides lich's own directories again.
func (s Spec) writable() []string {
	out := slices.Clone(s.Write)
	if s.GitCommon != "" {
		out = append(out, s.GitCommon)
	}
	return append(out, s.Cwd)
}

// hideAgain is the spec's second pass, for a checkout opened on the home or
// on ~/.config: giving it to the session uncovers what Hidden covered. It
// answers those directories, to hide once more, and the session's own paths
// in them, to give back over that. Seatbelt matches a path by its real name
// and bubblewrap by the one it was mounted under, so it answers both.
func (s Spec) hideAgain() (hidden, session, writable []string) {
	if shown := shownBy(append(slices.Clone(s.Session), s.writable()...), s.Hidden); len(shown) > 0 {
		hidden = shownBy(append(slices.Clone(s.Hidden), shown...), s.Hidden)
	}
	return hidden, below(s.Session, hidden), below(s.writable(), hidden)
}

// Backend names what confines a session on this machine, or "" when nothing can.
// It is Available's answer with the name attached: a confined session behaves
// differently on each backend, and the name is the first thing a report about
// one needs.
func Backend() string {
	if !Available() {
		return ""
	}
	return backendName
}

// AgentSocket is the ssh agent's socket, read from the environment lich itself
// was launched in, or "" when there is no agent to hand over. Mounting it is
// what makes `git push` work in a confined session: the private home takes
// ~/.ssh with it, and the agent is the way to authenticate without ever putting
// a private key inside the sandbox — the agent signs, and the key never moves.
//
// The cost is the honest one, and it is why this is behind a setting rather
// than always on: an agent holds every identity loaded into it, and a session
// handed the socket can sign with all of them, for any host it can reach, for
// as long as it runs. OpenSSH can pin a key to one destination (`ssh-add -h`),
// but only at the moment the key is added on the host — lich is given a socket
// that is already populated and can only pass it on whole.
//
// Exported because the window shows what is in the agent beside the setting
// that hands it over (internal/system): a choice made without that list is a
// choice about "my GitHub key" that actually covers every key.
func AgentSocket() string {
	path := os.Getenv("SSH_AUTH_SOCK")
	if !filepath.IsAbs(path) || !isSocket(path) {
		return ""
	}
	return path
}

// knownHosts is the user's ssh host-key file, mounted read-only alongside the
// agent socket because without it the agent is useless: the private home takes
// ~/.ssh with it, so ssh has no record of github.com's host key, cannot verify
// it, and — with no tty and no askpass — cannot ask. It fails with "Host key
// verification failed" before the key it was just handed is ever offered.
//
// The file rather than the directory it sits in, which is the whole point:
// ~/.ssh holds the private keys this sandbox exists to keep away from an
// unattended agent, and known_hosts holds none of them. Its contents are public
// host keys; what a confined session learns from it is the list of machines the
// user connects to, not a credential.
//
// Read-only, so ssh may verify a host and may not record a new one. A host the
// user has never connected to outside the sandbox therefore still fails inside
// it — blind trust-on-first-use is not something to grant a session running
// unattended, and the fix is to connect to it once on the machine.
//
// The system-wide file (/etc/ssh/ssh_known_hosts) needs nothing here: /etc is
// already mounted read-only.
func knownHosts(home string) string {
	return filepath.Join(home, ".ssh", "known_hosts")
}

// isSocket reports whether path is a unix socket on disk, without following a
// link to get there — the answer decides what gets mounted into the sandbox.
func isSocket(path string) bool {
	info, err := os.Lstat(path)
	return err == nil && info.Mode()&os.ModeSocket != 0
}

// symlinkHops caps the chain BinaryDirs walks, so a link that points at itself
// cannot spin the spawn.
const symlinkHops = 16

// BinaryDirs returns the directories a confined session needs mounted to run
// the executable named by name — a bare name resolved on PATH, or a path. Empty
// when nothing on PATH answers to it, which is a spawn that would have failed
// outside the sandbox too.
//
// It returns *directories*, never the executable itself, and that is the whole
// point. Agents are installed as a symlink into a versioned store
// (`~/.local/bin/claude` → `~/.local/share/claude/versions/2.1.234`), and
// binding the symlink is what breaks: bubblewrap resolves a mount destination
// through symlinks, so it tries to create the mount point at a target that is
// not in the sandbox yet and fails the whole spawn with "Can't create file at
// …: No such file or directory". Binding the directories that hold each hop
// leaves the link intact and puts its target where the link already points.
//
// The chain is walked hop by hop rather than resolved in one step because it
// can leave the home and come back — a version manager's shim into a store
// elsewhere — and every directory it passes through has to be there.
func BinaryDirs(name string) []string {
	path, err := exec.LookPath(name)
	if err != nil {
		return nil
	}
	var dirs []string
	for range symlinkHops {
		dirs = append(dirs, filepath.Dir(path))
		target, err := os.Readlink(path)
		if err != nil {
			break
		}
		if !filepath.IsAbs(target) {
			target = filepath.Join(filepath.Dir(path), target)
		}
		path = target
	}
	return dirs
}

// under joins each relative name to base, so the tables above read as the
// dotfiles they are.
func under(base string, names []string) []string {
	out := make([]string, 0, len(names))
	for _, name := range names {
		out = append(out, filepath.Join(base, name))
	}
	return out
}

// mounts is the single pass over the paths a Spec mounts. Both of its answers
// come out of the one Lstat: what a backend binds, and the names of the links
// that Lstat refused. Two passes over the same lists would be two copies of one
// decision, free to drift the day the rule takes in something other than
// symlinks.
//
// Symlinks are refused rather than followed, for two reasons that point the same
// way. A link under a directory this list already mounts is a mount destination
// bubblewrap resolves *through* — it then tries to create the mount point at a
// target that is not in the sandbox yet, and fails the whole spawn with "Can't
// create file at …: No such file or directory". And a link is an instruction
// written inside the home to reach somewhere outside it, which is the one thing
// a private home exists to stop; following it would widen the sandbox by
// whatever the user's dotfile manager happens to point at.
//
// The cost is real and deliberate: a `~/.gitconfig` symlinked out of a dotfiles
// repository is not in a confined session. What it is not is silent — links is
// what the card reads to say which ones are missing.
type mounts struct {
	home string
	// links names the refused paths relative to home, in the order the profile
	// lists them, without duplicates.
	links []string
}

// keep filters one of the Spec's lists, dropping duplicates, paths that are not
// on disk and symlinks. Order is kept: a backend that mounts in order needs the
// parent before the child.
//
// exempt lists are filtered the same way but never reach links. That is the
// binaries: their symlink chains are walked and every hop's directory is mounted
// (BinaryDirs), so naming one would report a link that is in fact mounted. They
// go through this call rather than one of their own because deduplication has to
// span them and the list they extend.
func (m *mounts) keep(named []string, exempt ...[]string) []string {
	seen := make(map[string]bool, len(named))
	out := make([]string, 0, len(named))
	filter := func(paths []string, name bool) {
		for _, path := range paths {
			if path == "" || seen[path] {
				continue
			}
			seen[path] = true
			info, err := os.Lstat(path)
			if err != nil {
				continue
			}
			if info.Mode()&os.ModeSymlink != 0 {
				if name {
					m.nameLink(path)
				}
				continue
			}
			out = append(out, path)
		}
	}
	filter(named, true)
	for _, list := range exempt {
		filter(list, false)
	}
	return out
}

// nameLink records a refused path for the card, under the short name a person
// reading a tooltip would recognise.
//
// Only paths under home get one. Everything else in a Spec is either not a link
// by construction (the display socket and the ssh agent are checked as sockets)
// or is one on purpose, and a path outside the home has no such name.
func (m *mounts) nameLink(path string) {
	prefix := m.home + string(filepath.Separator)
	if !strings.HasPrefix(path, prefix) {
		return
	}
	name := path[len(prefix):]
	if !slices.Contains(m.links, name) {
		m.links = append(m.links, name)
	}
}
