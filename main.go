package main

import (
	"context"
	"embed"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"slices"
	"strconv"
	"sync"
	"syscall"
	"time"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/internal/agentplugin"
	"github.com/lichdotdev/lich/internal/appkit"
	"github.com/lichdotdev/lich/internal/appupdate"
	"github.com/lichdotdev/lich/internal/artifact"
	"github.com/lichdotdev/lich/internal/botenv"
	"github.com/lichdotdev/lich/internal/bots"
	"github.com/lichdotdev/lich/internal/browser"
	"github.com/lichdotdev/lich/internal/chat"
	"github.com/lichdotdev/lich/internal/claudeprofile"
	"github.com/lichdotdev/lich/internal/cli"
	"github.com/lichdotdev/lich/internal/codexprofile"
	"github.com/lichdotdev/lich/internal/commitmsg"
	"github.com/lichdotdev/lich/internal/drop"
	"github.com/lichdotdev/lich/internal/events"
	"github.com/lichdotdev/lich/internal/extensions"
	"github.com/lichdotdev/lich/internal/library"
	"github.com/lichdotdev/lich/internal/logging"
	"github.com/lichdotdev/lich/internal/newtab"
	"github.com/lichdotdev/lich/internal/ompprofile"
	"github.com/lichdotdev/lich/internal/patchnotes"
	"github.com/lichdotdev/lich/internal/preview"
	"github.com/lichdotdev/lich/internal/project"
	"github.com/lichdotdev/lich/internal/providers"
	"github.com/lichdotdev/lich/internal/quota"
	"github.com/lichdotdev/lich/internal/relay"
	"github.com/lichdotdev/lich/internal/restart"
	"github.com/lichdotdev/lich/internal/routes"
	"github.com/lichdotdev/lich/internal/rpc"
	"github.com/lichdotdev/lich/internal/sandbox"
	"github.com/lichdotdev/lich/internal/servers"
	"github.com/lichdotdev/lich/internal/services"
	"github.com/lichdotdev/lich/internal/shellintegration"
	"github.com/lichdotdev/lich/internal/singleton"
	"github.com/lichdotdev/lich/internal/spawn"
	"github.com/lichdotdev/lich/internal/store"
	"github.com/lichdotdev/lich/internal/subagent"
	"github.com/lichdotdev/lich/internal/system"
	"github.com/lichdotdev/lich/internal/terminal"
	"github.com/lichdotdev/lich/internal/themes"
	"github.com/lichdotdev/lich/internal/tray"
	"github.com/lichdotdev/lich/internal/xdgprofile"
	"github.com/ncruces/zenity"
)

// changelog is embedded so the app can show a "what's new" popup after an
// update, parsed for the running version's section (internal/patchnotes).
//
//go:embed CHANGELOG.md
var changelog string

// changelogTranslations are the latest release's notes in each interface
// language (internal/patchnotes).
//
//go:embed changelog/*.md
var changelogTranslations embed.FS

// The tray icon, in the encoding each platform's tray takes (internal/tray).
var (
	//go:embed build/appicon-256.png
	trayPNG []byte
	//go:embed build/windows/lich.ico
	trayICO []byte
)

// trayIcons are the tray's icons; a dev instance's flame is amber, so it reads
// apart from an installed lich's beside it.
func trayIcons() tray.Icons {
	icons := tray.Icons{PNG: trayPNG, ICO: trayICO}
	if os.Getenv("LICH_DEV") == "" {
		return icons
	}
	devPNG, err := tray.DevPNG(trayPNG)
	if err != nil {
		slog.Warn("tray: dev icon", "err", err)
		return icons
	}
	devICO, err := tray.DevICO(trayICO)
	if err != nil {
		slog.Warn("tray: dev icon", "err", err)
		return icons
	}
	return tray.Icons{PNG: devPNG, ICO: devICO}
}

// version is the running build's version, injected at build time via
// -ldflags "-X main.version=<git tag>" (see Taskfile.yml). Unset in dev builds
// ("dev"), which the update check treats as "not a release".
var version = "dev"

func main() {
	// `lich <subcommand>` is the CLI a session's agent calls to reach the
	// sessions beside it (internal/cli). It answers before anything else here:
	// it must not open the database, take the log file or race the singleton
	// bind of the lich it is talking to. Anything that is not a subcommand
	// falls through and opens the app.
	if code := cli.Run(os.Args[1:], version, os.Getenv, os.Stdout, os.Stderr); code != cli.NotACommand {
		os.Exit(code)
	}
	// On macOS AppKit's loop takes the main thread, and the app runs beside it
	// (internal/appkit).
	appkit.Run(app)
}

// app is lich itself: the backend, its listener and its window.
func app() {
	noWindow := slices.Contains(os.Args[1:], restart.NoWindowArg)

	configDir, err := os.UserConfigDir()
	if err != nil {
		slog.Error("resolve config dir", "err", err)
		os.Exit(1)
	}
	// File logging before anything that can fail: every startup failure must be
	// readable after the fact — on Windows the console may not exist at all, and
	// a GUI launch (Finder, .desktop) has no stderr on any of them. The login
	// shell resolution below is why the order matters: it is the one failure
	// that leaves lich running on the launcher's bare PATH, and a warning about
	// it written before this line goes nowhere anybody can read.
	logDir := filepath.Join(configDir, "lich")
	logPath := logging.Path(logDir)
	if closer, err := logging.Init(logDir); err != nil {
		slog.Warn("file log unavailable, stderr only", "err", err)
		// Nothing to reveal or attach to a bug report; the Help section says so
		// rather than pointing at a file that was never written.
		logPath = ""
	} else {
		defer closer.Close()
	}

	launchEnv, env := resolveEnv(configDir, noWindow)

	db, err := store.New()
	if err != nil {
		slog.Error("open store", "err", err)
		// Before the listener and the window, so the dialog is the only surface:
		// a launcher start would otherwise end in silence (handleBindFailure).
		_ = zenity.Error(fmt.Sprintf("lich %s could not open its workspace database.\n\n%v\n\nLog: %s",
			version, err, logPath), zenity.Title("lich"))
		os.Exit(1)
	}
	defer db.Close()

	// App events ride the /events socket; no client connected means no
	// listener yet (the window is still starting) and the event is dropped.
	hub := events.New()
	term := terminal.New(db, env, hub)
	// After db's own defer, so it runs before the database closes: what every
	// session was worked in this run is still in memory until something writes
	// it (internal/terminal.handsOn).
	defer term.FlushHandsOn()
	// Deferred after the hands-on flush, so it runs first: a chat's process
	// is lich's child, as a terminal's is.
	chats := chat.New(term, db, hub, db.PromptLanguage)
	defer chats.Shutdown()
	coord := newCoordinator()
	svcs := services.New(db, term, hub.Emit)
	// Deferred after the hands-on flush, so it runs first: a service's process
	// is lich's child, and quitting lich is what stops it.
	defer shutdownServices(svcs, coord)
	exts := extensions.New(extensions.Dir(configDir), extensions.DataDir(configDir), version, env, hub.Emit)
	exts.SetLanguage(db.InterfaceLanguage)
	defer exts.Shutdown()
	sys, closeBrowsers, reconnectServers := registerServices(db, term, chats, svcs, exts, hub, configDir, logPath, env, launchEnv, coord)
	defer closeBrowsers()

	coord.SetWindowOpen(hub.Attached)
	term.SetRestart(coord.Do)

	bootServices := servicesBoot(svcs)
	boot := func() {
		if err := db.CutOpenTurns(); err != nil {
			slog.Warn("read the turns the last run left open", "err", err)
		}
		if err := db.StopOpenRuns(); err != nil {
			slog.Warn("end the routine runs the last run left open", "err", err)
		}
		bootServices()
		reconnectServers()
		exts.Boot()
		exts.WatchUpdates()
	}
	run(term, configDir, coord, boot, startWindow(sys, noWindow), handOver(closeWindow(hub), chats.Shutdown, coord.Restarting))
}

// handOver is closeNative, and on a restart the chats ended too while the port
// is still held. The successor reads every turn still open as cut
// (store.CutOpenTurns) once it has the port, so a turn that ended after that
// would come back as cut. A quit leaves them to the teardown: a relaunch gives
// up on the port sooner than a chat may take to stop.
func handOver(closeNative, endChats func(), restarting func() bool) func() {
	return func() {
		closeNative()
		if restarting() {
			endChats()
		}
	}
}

func shutdownServices(svcs *services.Service, coord *restart.Coordinator) {
	if coord.Restarting() {
		svcs.ShutdownForRestart(serviceQuitGrace)
		return
	}
	svcs.Shutdown(serviceQuitGrace)
}

func servicesBoot(svcs *services.Service) func() {
	if os.Getenv(restart.WaitEnv) == "" {
		return svcs.Boot
	}
	return func() { svcs.BootAfterRestart(serviceQuitGrace + services.RestartWaitMargin) }
}

// windowStart is what a launch does about lich's window: open it, its own or
// the one of a lich already running. --no-window does neither, and leaves the
// backend for a client of its own (`lich native`); the tray and a second
// launch still open the window later.
type windowStart struct {
	open        func()
	openRunning func(configDir string, running *singleton.Info)
}

func startWindow(sys *system.Service, noWindow bool) windowStart {
	if noWindow {
		return windowStart{open: func() {}, openRunning: func(string, *singleton.Info) {}}
	}
	return windowStart{open: func() { showWindow(sys, "at launch") }, openRunning: showRunning}
}

// resolveEnv returns the environment lich was launched in and the one its
// children get, and pins the listener port into both.
//
// The launch environment is snapshotted before any tweak, minus the restart
// marker that is this process's alone (restart.WithoutMarker), because spawned
// terminal sessions must inherit what the user launched lich with (see
// terminal.childEnv) and because a re-check resolves from it again, exactly as
// this does (providers.Service.RefreshPath). ResolveShellEnv recovers the
// rc-exported vars a GUI launch misses (see its doc); its slice is what
// children inherit, and exec.LookPath reads the process PATH instead, so the
// resolved one has to land there too (see PinPath).
//
// The port is pinned rather than only resolved so the restart successor and
// every spawned session agree on where lich listens (singleton.DefaultPort).
func resolveEnv(configDir string, noWindow bool) (launchEnv, env []string) {
	launchEnv = restart.WithoutMarker(os.Environ())
	env = terminal.ResolveShellEnv(launchEnv)
	terminal.PinPath(env)
	if os.Getenv("LICH_LISTEN_PORT") == "" {
		port := singleton.DefaultPort
		// A server's lich is started by the window's ssh, and a second user of
		// the machine must not lose to the first one's pinned port.
		if noWindow {
			port = singleton.ServerPort(configDir, port, os.Getenv(restart.WaitEnv) != "", singleton.Ping)
		}
		if err := os.Setenv("LICH_LISTEN_PORT", strconv.Itoa(port)); err != nil {
			slog.Error("set LICH_LISTEN_PORT", "err", err)
			os.Exit(1)
		}
	}
	return launchEnv, env
}

// newPreviews serves checkouts without what the sandbox hides from a confined
// session.
func newPreviews(term *terminal.Service) *preview.Service {
	previews := preview.New()
	previews.SetView(term.ConfinedView)
	return previews
}

// newProjects reads a confined session's checkout as newPreviews does.
func newProjects(term *terminal.Service) *project.Service {
	proj := project.New(project.ZenityPicker{})
	proj.SetConfinedView(term.ConfinedView)
	return proj
}

// registerServices wires every service the window reaches over the loopback RPC,
// in the order main built them: a service that hands another one a callback has
// to exist first. It is lifted out of main only for its length; nothing here
// runs anywhere else.
func registerServices(db *store.Service, term *terminal.Service, chats *chat.Service, svcs *services.Service, exts *extensions.Service, hub *events.Hub,
	configDir, logPath string, env, launchEnv []string, coord *restart.Coordinator) (sys *system.Service, closeAll, reconnectServers func()) {
	// One page per session in lich-browser, closed with the card and with the
	// process.
	brows := browser.New(hub.Emit, filepath.Join(configDir, "lich"))
	previews := newPreviews(term)
	artifacts := artifact.Dir(configDir)
	artifactURL := func(session, raw string) (string, bool, error) {
		_, port := term.SessionCheckout(session)
		return previews.ArtifactURL(artifact.SessionDir(artifacts, db.SessionFilesKey(session)), port, raw)
	}
	brows.SetLocal(preview.IsLocal, func(owner, raw string) (string, error) {
		if u, ok, err := artifactURL(owner, raw); ok || err != nil {
			return u, err
		}
		dir, port := term.SessionCheckout(owner)
		return previews.URL(dir, port, raw)
	})
	brows.SetShotDirs(func(owner string) []browser.ShotDir {
		var dirs []browser.ShotDir
		if dir, born := term.ConfinedCheckout(owner); born != nil && !term.HoldsHidden(owner) {
			dirs = append(dirs, browser.ShotDir{Path: dir, Open: func() (*os.Root, error) { return sandbox.OpenSame(dir, born) }})
		}
		if dir := artifact.SessionDir(artifacts, db.SessionFilesKey(owner)); dir != "" {
			dirs = append(dirs, browser.ShotDir{Path: dir, Open: func() (*os.Root, error) { return os.OpenRoot(dir) }})
		}
		return dirs
	})
	brows.SetPicker(project.ZenityPicker{}.PickFile, project.ZenityPicker{}.PickFiles)
	// Beside lich's database: the sandbox hides this directory from a confined
	// session.
	brows.SetLogins(browser.Logins{
		Dir: filepath.Join(configDir, "lich", "browser"), Project: db.LoginsProject, Keeps: db.KeepsLogins, SetKeep: db.SetKeepsLogins,
	})
	proj := newProjects(term)
	// gh has one active account per host; a project can name a different one.
	proj.SetAccounts(db.GHAccountForPath)
	// Relocating a project is the one flow that can point two rows at the same
	// directory, so it validates the picked one against the workspace.
	proj.SetProjects(db.ProjectAt)
	proj.SetClosedSessions(db.ClosedSessionsByPath)
	proj.SetOpenCheckouts(db.OpenCheckouts)
	proj.SetEmit(hub.Emit)
	proj.SetSessionCheckout(func(id string) string {
		dir, _ := term.SessionCheckout(id)
		return dir
	})
	// A review thread handed to a session waits for the pull request's next
	// push across restarts, since the push comes whenever the agent gets there.
	proj.SetThreadFixes(db)
	proj.SetSessionPullRequests(db)
	proj.SetDeliveries(db)
	db.SetSessionsShut(proj.FollowClosedSessions)
	db.SetDeliveriesMoved(proj.EmitDeliveries)
	go proj.RunThreadFixWatch()
	// Parking a session records the branch its checkout was on, so the history
	// search can match a branch the row is showing (store.SetBranchOf), and a
	// copy of what was said in it, capped, so the same search reaches the
	// conversation and not only the names around it.
	db.SetBranchOf(proj.Branch)
	db.SetTranscriptOf(terminal.TranscriptText)
	// The history offers conversations started outside lich in a project's
	// checkouts (store.ExternalSessions): the providers' stores list them, git
	// says which directories are the project's.
	db.SetConversationsOf(terminal.Conversations)
	db.SetCheckoutsOf(func(path string) ([]string, error) {
		// Asked for every project on each listing: one that is not a repository,
		// or whose directory is gone, would log a git failure every time.
		if _, err := os.Stat(filepath.Join(path, ".git")); err != nil {
			return nil, err
		}
		checkouts, err := proj.ListCheckouts(context.Background(), api.PathOptions{Path: path})
		if err != nil {
			return nil, err
		}
		paths := make([]string, len(checkouts))
		for i, c := range checkouts {
			paths[i] = c.Path
		}
		return paths, nil
	})

	// Every service the window uses goes through the loopback RPC
	// (internal/rpc). store.Close manages the DB lifecycle and stays Go-only.
	dispatcher := rpc.New()
	// db.FilesKeyInUse is what keeps the age rule off a live session's copies:
	// they are deleted by the session's row going away, not by the clock.
	// A channel's files likewise live as long as the channel.
	drops := drop.New(configDir, func(key string) bool {
		if channel, ok := drop.ChannelOf(key); ok {
			return db.ChannelExists(channel)
		}
		return db.FilesKeyInUse(key)
	})
	drops.SetFilesKey(db.SessionFilesKey)
	// The other prune runs after each new copy; this one is what clears the
	// last of them for a lich that is never dropped on again — and the only one
	// that may remove a session's directory outright, no session having spawned
	// around it yet.
	drops.PruneStale()
	// A copy belongs to the session it was dropped into: that session reads it
	// through a bind mount when it is confined, and deleting the session's row
	// takes the copies with it.
	term.SetDropDir(drop.Dir(configDir))
	// A shell whose prompt is not marked still works; it only keeps the lines
	// a resize wraps on screen.
	shellScripts := shellintegration.Dir(configDir)
	if err := shellintegration.Install(shellScripts); err != nil {
		slog.Warn("shell integration unavailable", "err", err)
	} else {
		term.SetShellIntegrationDir(shellScripts)
	}
	// The pages a session's agent writes for its browser live as long as the
	// row, like the copies, under the same files key.
	arts := artifact.New(artifacts, db.FilesKeyInUse)
	arts.PruneOrphans()
	arts.SetSessions(artifact.Sessions{
		Open: db.OpenFilesKeys, Key: db.SessionFilesKey, Label: db.SessionLabel, Lang: db.PromptLanguage,
		// Another session's page keeps its own origin: served from its
		// folder's listener, not copied under the viewing session's.
		Show: func(session, from, path string) error {
			u, ok, err := artifactURL(from, path)
			if err == nil && !ok {
				err = fmt.Errorf("%q is not an artifact of session %q", path, from)
			}
			if err != nil {
				return err
			}
			_, err = brows.Open(session, u)
			return err
		},
	}, hub.Emit)
	go arts.RunWatch()
	term.SetArtifactDir(artifacts)
	forgetPages := wireNewTab(db, term, svcs, previews, arts, artifactURL, brows)
	db.SetSessionGone(func(key string) {
		drops.Purge(key)
		arts.Purge(key)
		forgetPages(key)
	})
	// The footer's attach button opens the picker through the drop service, so
	// the file it copies for a confined session is one a human chose in a dialog
	// (drop.Attach says why that matters).
	drops.SetPicker(func(title string) (string, error) {
		return proj.PickFile(context.Background(), api.PickFileOptions{Title: title})
	})
	routes.Terminal(dispatcher, term)
	routes.Chat(dispatcher, chats)
	routes.Browser(dispatcher, brows)
	routes.Drop(dispatcher, drops)
	routes.Artifact(dispatcher, arts)
	routes.Project(dispatcher, proj)
	commits := commitmsg.New(term, db, db.PromptLanguage)
	commits.SetBranchWork(proj.BranchWork)
	routes.CommitMessage(dispatcher, commits)
	plugins := agentplugin.New(db)
	routes.AgentPlugin(dispatcher, plugins)
	go plugins.RepairRegistrations()
	plugins.SetEmit(hub.Emit)
	// Before the pass and before any spawn, so no session of this lich runs a
	// version the sweep takes (claudeprofile.SweepPluginStore).
	if err := claudeprofile.SweepPluginStore(); err != nil {
		slog.Warn("sweep the Claude Code plugin store", "err", err)
	}
	// The plugin sets itself up with no click: the release sessions load, and
	// the install of every provider that still takes one, now and every hour,
	// Codex's profiles included (agentplugin.Ensure).
	plugins.SetInUse(term.PluginReleasesInUse)
	go plugins.Watch()
	// lich's library of skills and MCP servers, shared by every profile, and
	// what each provider holds beside it, watched for the screens.
	lib := library.New(db, hub.Emit, libraryProfiles, func() string {
		dir, _, _ := agentplugin.BundleDir()
		return dir
	})
	routes.Library(dispatcher, lib)
	term.SetLibrary(lib)
	go lib.Watch(context.Background())
	term.SetPluginEnsure(plugins.EnsureFor)
	// Every Claude Code profile gets the lich plugin once it is logged in, run as
	// that profile so its account's plugin policy applies; a profile with a
	// session running in it is never deleted, and deleting one clears the
	// settings that named it.
	profiles := claudeprofile.New(db, hub.Emit)
	profiles.SetLichPlugin(plugins.InstallInClaudeProfile, agentplugin.PluginKey)
	profiles.SetSessions(term.ProfileSessions, func(slug string) error {
		dir, err := claudeprofile.ConfigDir(slug)
		if err != nil {
			return err
		}
		return errors.Join(quota.ForgetClaudeLogin(dir), db.ForgetClaudeProfile(slug))
	})
	routes.Profiles(dispatcher, api.ClaudeProfiles, profiles)
	routes.ProfileLogin(dispatcher, api.ClaudeProfileLogin, profiles)
	routes.ProfilePluginCalls(dispatcher, api.ClaudeProfilePlugins, profiles)
	routes.ClaudeLoginCode(dispatcher, profiles.LoginCode)
	// Codex profiles have plugin sets of their own too, and get the lich plugin
	// the same way.
	codexProfiles := codexprofile.New(db, hub.Emit)
	codexProfiles.SetLichPlugin(plugins.InstallInCodexProfile, agentplugin.PluginKey)
	codexProfiles.SetSessions(term.CodexProfileSessions, db.ForgetCodexProfile)
	routes.Profiles(dispatcher, api.CodexProfiles, codexProfiles)
	routes.ProfileLogin(dispatcher, api.CodexProfileLogin, codexProfiles)
	routes.ProfilePluginCalls(dispatcher, api.CodexProfilePlugins, codexProfiles)
	// oh-my-pi's login is a terminal card's, so its service runs no login of its
	// own; on /events it reports only a profile's update.
	ompProfiles := ompprofile.New(db, hub.Emit)
	ompProfiles.SetSessions(term.OMPProfileSessions, db.ForgetOMPProfile)
	routes.Profiles(dispatcher, api.OMPProfiles, ompProfiles)
	// opencode, Cursor CLI and Kiro CLI log in from a terminal card too, and have
	// profiles only where a variable moves their logins (xdgprofile.Providers).
	for _, provider := range xdgprofile.Providers() {
		profiles := xdgprofile.New(provider, db, hub.Emit)
		profiles.SetSessions(
			func(slug string) int { return term.XDGProfileSessions(provider.ID, slug) },
			func(slug string) error { return db.ForgetXDGProfile(provider.ID, slug) },
		)
		routes.Profiles(dispatcher, api.XDGProfiles[provider.ID], profiles)
	}
	updates := appupdate.New(version, coord.Install, hub.Emit, db.BetaUpdates)
	db.SetSessionGate(updates.RequiredUpdate)
	// A new session is drawn as a chat where its provider has one.
	db.SetChatKinds(func(kind, projectID string) bool { return chats.Offers(kind, projectID) == nil })
	routes.AppUpdate(dispatcher, updates)
	routes.PatchNotes(dispatcher, patchnotes.New(version, changelog, changelogTranslations))
	routes.Store(dispatcher, db)
	// Read before run writes this run's runtime file over the previous
	// run's: a file still there is the only trace a bad exit leaves, and the
	// restored workspace looks exactly like one closed on purpose.
	uncleanExit := singleton.UncleanExit(configDir, os.Getenv(restart.WaitEnv))
	sys = system.New(env, logPath, version, uncleanExit)
	// A second launch of lich asks for the window here, and `lich quit` is the
	// one way to end a lich whose window is closed.
	sys.SetQuit(coord.Quit)
	liveCount := func() (int, error) { return term.LiveCount(context.Background(), api.None{}) }
	sys.SetNativeWindow(system.NativeHooks{
		Raise:  raiseNative(hub),
		Launch: launchNative(term, filepath.Join(configDir, "lich")),
		Locate: func() (string, error) { return restart.NativeExecutable(os.Getenv) },
		Failed: windowFailed(configDir, liveCount, coord.Quit),
	})
	routes.System(dispatcher, sys)
	// macOS opens lich again by telling the running one, and ends it at logout
	// the same way.
	appkit.Handle(func() { showWindow(sys, "on reopen") }, func() {
		if err := coord.Quit(); err != nil {
			slog.Warn("quit at logout", "err", err)
		}
	})
	// Deleting a session for good takes any prompt parked on it, and the row is
	// the only copy of what the user wrote. Both channels are used, and neither
	// is the other's fallback: the toast is what the user reading the card sees,
	// and the desktop notification is what reaches a forfeit nobody was at the
	// window for — an agent closing a session while a restart reopens the window, where
	// an event with no client connected is dropped.
	db.SetScheduleForfeited(func(lost store.ForfeitedSchedule) {
		events.Send(hub.Emit, api.ScheduleForfeitedEvent, api.ScheduleForfeited(lost))
		summary, detail := lost.Notice()
		if _, err := sys.Notify(context.Background(), api.NotifyOptions{Summary: summary, Detail: detail}); err != nil {
			slog.Warn("notify forfeited schedule", "session", lost.Label, "err", err)
		}
	})
	db.SetProjectChanged(func(name string, data any) {
		hub.Emit(name, data)
		svcs.ProjectChanged(name, data)
	})
	providerSvc := providers.New()
	// One resolution, three readers: the process PATH exec.LookPath resolves a
	// binary through, what a new session inherits, and the editor lookup. They
	// are replaced together or not at all — a failed re-read leaves every one of
	// them on the pin lich booted with, which is what the surface reports.
	// installDirs are the folders a provider's installer wrote into this run and
	// left off PATH: every resolution keeps them on it, and the shell's startup
	// file carries them to the next launch.
	var installDirs struct {
		sync.Mutex
		list []string
	}
	applyEnv := func(next []string) {
		installDirs.Lock()
		for _, dir := range installDirs.list {
			next = terminal.WithPathDir(next, dir)
		}
		installDirs.Unlock()
		terminal.PinPath(next)
		term.SetEnv(next)
		sys.SetEnv(next)
	}
	providerSvc.SetPathRefresh(func() error {
		next, err := terminal.ReresolveShellEnv(launchEnv)
		if err != nil {
			return err
		}
		applyEnv(next)
		return nil
	})
	providerSvc.SetPathAdder(func(dir string) error {
		if home, err := os.UserHomeDir(); err == nil {
			if file, err := terminal.AddToShellRC(os.Getenv("SHELL"), home, dir); err != nil {
				slog.Warn("put an installer's folder in the shell's startup file", "dir", dir, "err", err)
			} else if file != "" {
				slog.Info("put an installer's folder in the shell's startup file", "dir", dir, "file", file)
			}
		}
		installDirs.Lock()
		installDirs.list = append(installDirs.list, dir)
		installDirs.Unlock()
		next, err := terminal.ReresolveShellEnv(launchEnv)
		if err != nil {
			next = env
		}
		applyEnv(next)
		return nil
	})
	// Detection resolves a provider the way the spawn does, so an agent reached
	// only through the binary setting counts as installed — otherwise a machine
	// with one configured agent and nothing on PATH reads as bare, and every
	// implicit new session opens a terminal instead.
	providerSvc.SetConfiguredBin(func(id string) string { return db.ProviderBin(id, "") })
	providerSvc.SetEmit(hub.Emit)
	routes.Providers(dispatcher, providerSvc)
	// The quota reading is per session, not per machine: a session spawned from
	// a binary the user configured can spend another account entirely, and the
	// terminal is what knows the environment that binary set up.
	plans := quota.New()
	plans.SetSessions(func(sessionID string) quota.Account {
		env, read := term.SessionAccount(sessionID)
		return quota.Account{Env: env, Read: read}
	})
	plans.SetEnabled(func(provider string) bool {
		on, err := db.ProviderEnabled(provider)
		if err != nil {
			slog.Error("quota: read provider switch", "provider", provider, "err", err)
		}
		return on
	})
	plans.SetBinary(func() string { return db.ProviderBin(providers.Claude, "") })
	term.SetRateLimitReports(plans.ReportClaude)
	routes.Quota(dispatcher, plans)
	codexProfiles.SetAccount(func(slug string) (string, string) {
		plan, err := plans.CodexProfilePlan(context.Background(), api.ProfilePlanOptions{Profile: slug})
		if err != nil || plan.Status != quota.StatusOK {
			return "", ""
		}
		return plan.Account, plan.Plan
	})
	// The relay is the only service whose caller is not the window: the `lich`
	// CLI running inside a session reaches it over the same listener. It watches
	// the hooks' state reports too, to notice a target that ends a turn without
	// answering the request it was given.
	rl := relay.New(db, term, hub)
	// Bots are woken by routines and channels, and learn a turn ended from the
	// same reports the relay reads.
	botsRoot, err := project.BotsRoot()
	if err != nil {
		slog.Warn("resolve the bots' homes", "err", err)
	}
	botSvc := bots.New(db, rl, term, hub, func(summary, detail string) {
		if _, err := sys.Notify(context.Background(), api.NotifyOptions{Summary: summary, Detail: detail}); err != nil {
			slog.Warn("notify a bot", "err", err)
		}
	}, botsRoot, func(session string) string { return artifact.SessionDir(artifacts, db.SessionFilesKey(session)) },
		botenv.New(filepath.Join(configDir, "lich")))
	term.SetBot(botSvc.SpawnOf)
	term.SetBotEnv(botSvc.EnvOf)
	term.SetBotAccess(botSvc.Access)
	db.SetSessionRenamed(func(id, label string) {
		events.Send(hub.Emit, api.SessionTitleEvent, spawn.RenamedEvent{ID: id, Label: label})
		botSvc.Renamed(id, label)
	})
	db.SetBotMoved(botSvc.Moved)
	botSvc.SetLibrary(lib)
	botSvc.SetAsker(commits)
	rl.SetRoles(db.BotRole)
	rl.SetSeatThread(botSvc.SeatThread)
	term.SetSessionState(func(id, state string) {
		rl.Observe(id, state)
		botSvc.Observe(id, state)
	})
	term.SetToolUse(rl.ObserveTool)
	term.SetUserTyped(rl.UserTyped)
	term.SetEditNotes(rl.Touched)
	// A closed worker's errand ends without a word to its caller.
	term.SetSessionClosed(func(id, closerID string) {
		rl.SessionClosed(id, closerID)
	})
	term.SetCardClosed(func(id string) {
		closeSessionBrowser(brows, id)
		chats.End(id)
		botSvc.CardClosed(id)
	})
	term.SetSessionExited(func(id string) {
		rl.SessionExited(id)
		closeSessionBrowser(brows, id)
	})
	// Both questions the relay asks about a provider — whether its sessions
	// report at all, and whether they can answer with a tool — are about what
	// the plugin put there.
	rl.SetPlugins(plugins)
	// `lich focus` opens a card for someone outside the window, who then needs
	// the window in front, or open again: what a second launch of lich asks for.
	rl.SetRaiseWindow(func(string) { showWindow(sys, "for lich focus") })
	rl.SetWindowAttached(hub.Attached)
	// The language of the text lich types into sessions is read live from the
	// settings table, by the relay at every message, by the terminal at
	// every spawn and by drop at every copy notice.
	rl.SetPromptLanguage(db.PromptLanguage)
	drops.SetPromptLanguage(db.PromptLanguage)
	term.SetPromptLanguage(db.PromptLanguage)
	// A session whose provider runs lich's hooks is held until its session-start
	// report, which comes only from the agent's own prompt, past a trust
	// question that a quiet screen cannot be told apart from.
	term.SetStartReports(plugins.Installed)
	// The scheduled prompts are the relay's other clock: nobody calls in for
	// them, they come due.
	go rl.RunSchedules()
	go botSvc.Run(context.Background())
	routes.Bots(dispatcher, botSvc)
	// The pull request watch reads every checkout an agent runs in, and tells
	// its agents of a merge made outside lich as the Pulls screen tells them
	// of its own.
	proj.SetAgentCheckouts(rl.AgentCheckouts)
	proj.SetAnnounceMerge(rl.AnnounceMerge)
	rl.SetMergeCollisions(proj.HeadCommit, proj.MergeCollisions)
	proj.SetPullRequestWatch(rl.WatchesCheckout, rl.ReadPullRequest)
	go proj.RunBranchPRWatch()
	// A turn a usage limit ended is picked up again once it resets, through
	// the same scheduled prompt. Codex reports no end for that turn, so the
	// terminal watches its open turns for one. Another profile with quota left
	// is offered to the person, whose answer sends the prompt at once.
	term.SetQuotaLeft(plans.HasQuotaLeft)
	term.SetResumeNow(rl.ResumeNow)
	term.SetUsageLimit(rl.ParkResume)
	go term.RunLimitWatch()
	routes.Relay(dispatcher, rl)
	// Its caller is not the window either: opening a session for an agent starts
	// the PTY here rather than waiting for someone to click the card.
	spawner := spawn.New(db, proj, term, hub)
	// A session the store drew as a chat at its birth starts its chat, not a
	// terminal.
	spawner.SetChat(chats)
	botSvc.SetSpawner(spawner)
	botSvc.SetDrops(drops)
	botSvc.SetForge(proj)
	// A subagent worker in its caller's checkout closes once it reported and
	// its turn ended, the way a native subagent ends with its result.
	rl.SetWorkerFinished(spawner.CloseFinishedWorker)
	routes.Spawn(dispatcher, spawner)
	// A provider's own subagent call asks /subagent first, which opens it as a
	// card and tells the asker's chat which call it vetoed.
	// What a card brings is Settings › Subagents', read at each card's spawn.
	cardSettings := subagent.NewCards(db, lib, func() { events.Send(hub.Emit, api.SubagentCardsChangedEvent, api.None{}) })
	term.SetCards(cardSettings.Card)
	term.SetSeatCard(cardSettings.Seat)
	routes.SubagentCards(dispatcher, cardSettings)
	cards := subagent.New(subagent.Workspace{Load: db.LoadState, Depth: db.SessionSubagentDepth, CardsOff: func(kind string) bool { return !cardSettings.On(kind) }},
		spawner, rl, db.PromptLanguage, func(v api.SubagentVeto) { events.Send(hub.Emit, api.SubagentVetoEvent, v) })
	term.SetSubagent(cards.Decide)
	routes.Subagent(dispatcher, cards)
	// An extension's calls reach what lich's MCP tools reach.
	exts.SetLich(extensions.Lich{
		Projects: db.LoadState, Peers: rl.Peers, Worktrees: spawner.Worktrees, Open: spawner.Open, Send: rl.Send,
		Wait: rl.Wait, Project: spawner.Project,
		Services: svcs.List, StartService: svcs.Start, StopService: svcs.Stop, RestartService: svcs.Restart,
		Output: svcs.Output, LiveOutput: svcs.LiveOutput,
		Diff: proj.Diff, BaseStatus: proj.BaseStatus, Upstream: proj.UpstreamCounts, PullRequest: proj.OpenPullRequest,
		Notify: sys.Notify, ShowCode: proj.ShowCode, OpenURL: brows.OpenURL, Attached: hub.Attached, PromptLang: db.PromptLanguage,
	})
	hub.Observe(exts.Observe)
	hub.Observe(botSvc.ObserveEvent)
	themeSvc := themes.New(version, db, hub.Emit)
	routes.Themes(dispatcher, themeSvc)
	go themeSvc.WatchUpdates(context.Background())
	// The tray is what a lich with its window closed shows of itself; it comes
	// up once the window hands it its words (tray.SetLabels).
	trayIcon := tray.New(trayIcons(), func() { showWindow(sys, "from the tray") }, coord.Quit)
	trayIcon.SetSessions(tray.Sessions{
		Live:   func() ([]api.Peer, error) { return rl.Peers(context.Background(), relay.PeersOptions{}) },
		Status: term.Status,
		Unread: db.UnreadSessions,
		Focus: func(id string) {
			if _, err := rl.Focus(context.Background(), relay.FocusOptions{Target: id}); err != nil {
				slog.Warn("tray: focus a session", "session", id, "err", err)
			}
		},
	})
	trayIcon.SetServices(tray.Services{
		Running: svcs.Running,
		Reveal:  svcs.Reveal,
		Stop:    func(id string) { logServiceError(svcs.Stop(context.Background(), api.ServiceIDOptions{ID: id})) },
		Restart: func(id string) { logServiceError(svcs.Restart(context.Background(), api.ServiceIDOptions{ID: id})) },
		StopAll: svcs.StopRunning,
	})
	routes.Tray(dispatcher, trayIcon)
	routes.Services(dispatcher, svcs)
	routes.Extensions(dispatcher, exts)
	remote := servers.New(db, version, func() (int, string) {
		t := term.Transport()
		return t.Port, t.Token
	}, hub.Emit)
	routes.Servers(dispatcher, remote)
	term.Mount("/rpc/", dispatcher)
	term.Mount("/drop", http.HandlerFunc(drops.Upload))
	term.Mount("/blob", http.HandlerFunc(proj.ServeBlob))
	term.Mount("/events", hub)
	return sys, func() {
		remote.Shutdown()
		if err := brows.Cleanup(); err != nil {
			slog.Warn("close the session browsers on exit", "err", err)
		}
		if err := previews.Close(); err != nil {
			slog.Warn("close the checkout preview servers on exit", "err", err)
		}
	}, remote.Reconnect
}

func closeSessionBrowser(brows *browser.Service, id string) {
	if err := brows.CloseOwnedBy(id); err != nil {
		slog.Warn("close a session's browser", "session", id, "err", err)
	}
}

// run serves the loopback listener, opens the window on it (the native one,
// a process of its own) and serves until lich is told to quit. The window is
// not the app's lifecycle: closing it leaves every session running, and a
// second launch opens a new one on them (handleBindFailure).
func run(term *terminal.Service, configDir string, coord *restart.Coordinator, boot func(), start windowStart, closeNative func()) {
	info := term.Transport()
	if info.Port == 0 {
		handleBindFailure(configDir, term.TransportError(), start.openRunning) // never returns
	}
	// Past the bind check: a lich that lost the port to one already running
	// would otherwise start a second copy of every service before it exits.
	boot()

	// The runtime file lets install.sh reach a running lich for /restart when it
	// runs outside a lich terminal (no LICH_PORT/LICH_TOKEN in the env), and lets
	// a second launch find this instance to show its window instead of dying (see
	// handleBindFailure). Removed on the clean exit; a stale file from a crash is
	// harmless (the token check rejects a mismatched or dead listener).
	if path, err := singleton.Write(configDir, info.Port, info.Token); err != nil {
		slog.Warn("runtime file", "err", err)
	} else {
		defer func() { _ = os.Remove(path) }()
	}

	serve(coord, start.open, closeNative)
	// The deferred teardown waits out the services' stop grace; a relaunch or
	// a restart successor binding the port gives up well before that.
	if err := term.CloseTransport(); err != nil {
		slog.Warn("close the loopback listener", "err", err)
	}
}

// serve opens the window and returns when lich is told to quit (`lich quit`,
// a restart, SIGINT or SIGTERM), so the caller's defers still run. The native
// window is told to close, a restart's included: its successor opens a window
// of its own.
func serve(coord *restart.Coordinator, open, closeNative func()) {
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
	defer signal.Stop(stop)
	coord.SetStop(func() {
		// A second quit while the first is unwinding has nothing left to do.
		select {
		case stop <- os.Interrupt:
		default:
		}
	})
	open()
	<-stop
	slog.Info("quitting")
	closeNative()
}

// newCoordinator is the in-place restart: the update flow (install.sh) POSTs
// /restart after replacing the binary. os.Environ() here carries the pinned
// LICH_LISTEN_PORT so the successor rebinds the same port. A missing
// executable path only disables restart; the app still runs.
func newCoordinator() *restart.Coordinator {
	exe, err := os.Executable()
	if err != nil {
		slog.Warn("resolve executable — restart disabled", "err", err)
		exe = ""
	}
	return restart.New(exe, os.Environ())
}

// windowFailed is the dialog for a window that would not open. A launcher
// start has no terminal, so without it a window that will not start reads as
// lich doing nothing (#409). With no session running there is nothing left to
// keep lich for, and it quits. The dialog waits on its button off the caller's
// goroutine: a second launch asking for the window is waiting on the reply.
//
// A session count it cannot read counts as sessions running: quitting would end
// them, and staying up costs only a lich the user quits by hand.
func windowFailed(configDir string, live func() (int, error), quit func() error) func(string) {
	return func(reason string) {
		slog.Error("native window", "reason", reason)
		count, err := live()
		if err != nil {
			slog.Warn("count the running sessions", "err", err)
		}
		running := err != nil || count > 0
		text := fmt.Sprintf("lich could not open its window.\n\n%s\n\n", reason)
		if running {
			text += "lich is still running with its sessions: launch it again to reopen the window, " +
				"or run `lich quit` to end it.\n\n"
		}
		logDir := filepath.Join(configDir, "lich")
		text += fmt.Sprintf("Logs:\n%s\n%s", logging.NativePath(logDir), logging.Path(logDir))
		go func() {
			_ = zenity.Error(text, zenity.Title("lich"))
			if running {
				return
			}
			if err := quit(); err != nil {
				slog.Warn("quit after the window failed", "err", err)
			}
		}()
	}
}

// handleBindFailure runs when the pinned listener would not bind, and never
// returns. It gathers the two inputs the decision needs, asks
// singleton.BindFailureVerdict what they mean, and performs the effects. cause
// is the bind error, carried into the log for the launches that end here, and
// openRunning is what a duplicate launch asks of the lich already running.
func handleBindFailure(configDir string, cause error, openRunning func(string, *singleton.Info)) {
	port := os.Getenv("LICH_LISTEN_PORT")
	restartWait := os.Getenv(restart.WaitEnv)
	// A restart successor never probes: the verdict is already decided, and the
	// probe would only cost it a timeout on a port it is racing for.
	var running *singleton.Info
	if restartWait == "" {
		want, _ := strconv.Atoi(port)
		running, _ = singleton.Detect(configDir, want, singleton.Ping)
	}
	if singleton.BindFailureVerdict(restartWait, running) == singleton.BindFailureIsDuplicate {
		slog.Info("lich already running, showing its window",
			"pid", running.PID, "port", running.Port)
		openRunning(configDir, running)
		os.Exit(0)
	}
	// No "is the port free?" here: on Windows the answer is regularly yes and
	// the bind still fails, so the OS error is the message.
	slog.Error("loopback listener failed to start", "port", port, "err", cause)
	// The window never opens on this path, so a double-click launch dies in
	// silence with only the log to explain — and nothing on screen says a log
	// exists. The dialog is the one surface left. Best effort: where no dialog
	// backend answers, the log line above still has the story.
	_ = zenity.Error(fmt.Sprintf(
		"lich could not listen on 127.0.0.1:%s.\n\n%v\n\n"+
			"If another program is holding the port, set the LICH_LISTEN_PORT "+
			"environment variable to a free one and launch lich again.\n\n"+
			"Log: %s",
		port, cause, logging.Path(filepath.Join(configDir, "lich"))),
		zenity.Title("lich"))
	os.Exit(1)
}

// windowLeaveWait bounds waiting for the native window to end once told to
// close. It ends at once (os.Exit on the event); the bound is for a window
// that never reads it, which must not keep lich from quitting.
const windowLeaveWait = 5 * time.Second

// serviceQuitGrace is how long quitting waits for the services to stop on
// their own before killing them. Docker's own stop timeout is 10 seconds, and
// `docker compose up` is the service this is most often.
const serviceQuitGrace = 10 * time.Second

func logServiceError(_ api.None, err error) {
	if err != nil {
		slog.Warn("tray: service action", "err", err)
	}
}

// closeWindow tells the native window to close and waits for its process to
// end, so a Windows update that runs once lich has exited finds lich-native.exe
// free to replace.
func closeWindow(hub *events.Hub) func() {
	return func() {
		gone := hub.Gone()
		events.Send(hub.Emit, api.WindowCloseEvent, api.None{})
		select {
		case <-gone:
		case <-time.After(windowLeaveWait):
			slog.Warn("the window did not close", "waited", windowLeaveWait)
		}
	}
}

// raiseNative brings the native window forward through /events, which only it
// holds once it attached.
func raiseNative(hub *events.Hub) func() bool {
	return func() bool {
		if !hub.Attached() {
			return false
		}
		events.Send(hub.Emit, api.WindowRaiseEvent, api.None{})
		return true
	}
}

// launchNative starts the native window again on this backend, pointed at it
// the way `lich native` points the first one, logs how it ends and hands
// that end to exited.
func launchNative(term *terminal.Service, logDir string) func(string, func(string)) error {
	return func(executable string, exited func(string)) error {
		info := term.Transport()
		env := append(os.Environ(), "LICH_PORT="+strconv.Itoa(info.Port), "LICH_TOKEN="+info.Token)
		cmd, err := restart.StartNative(executable, env, logDir)
		if err != nil {
			return err
		}
		go func() {
			restart.WatchNative(cmd)
			exited(cmd.ProcessState.String())
		}()
		return nil
	}
}

// showWindow opens the window where nobody waits on the answer but the log:
// the launch and the tray.
func showWindow(sys *system.Service, from string) {
	if _, err := sys.ShowWindow(context.Background(), system.ShowWindowOptions{}); err != nil {
		slog.Warn("show the window "+from, "err", err)
	}
}

// showRunning asks the running lich for its window: it opens one when the user
// had closed it, and brings the open one forward otherwise. The running lich
// owns that window, so it is tied to that backend and not to this launch,
// which exits.
func showRunning(_ string, running *singleton.Info) {
	if err := singleton.Show(running); err != nil {
		slog.Warn("show the running lich's window", "err", err)
	}
}

// listeningTimeout bounds the new-tab page's look at whether a port answers;
// a loopback connect either lands at once or is refused.
const listeningTimeout = 200 * time.Millisecond

// wireNewTab hands the session browser the page a new tab opens on, built from
// what lich knows of the session, and returns what forgets the pages a
// session's browser visited once its row is gone.
func wireNewTab(db *store.Service, term *terminal.Service, svcs *services.Service, previews *preview.Service, arts *artifact.Service,
	artifactURL func(session, raw string) (string, bool, error), brows *browser.Service) func(filesKey string) {
	pages := newtab.New(newtab.Source{
		Project:  db.SessionProject,
		Services: func() ([]api.Service, error) { return svcs.List(context.Background(), api.None{}) },
		WorktreePort: func(session string) int {
			_, port := term.SessionCheckout(session)
			return port
		},
		Listening: func(port int) bool {
			conn, err := net.DialTimeout("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)), listeningTimeout)
			if err != nil {
				return false
			}
			_ = conn.Close()
			return true
		},
		Artifacts: func(session string) []newtab.Artifact {
			var out []newtab.Artifact
			for _, a := range arts.Of(session) {
				if u, ok, err := artifactURL(session, a.Path); ok && err == nil {
					out = append(out, newtab.Artifact{Name: a.Name, URL: u, Modified: a.Modified})
				}
			}
			return out
		},
		Resolve: brows.ResolveURL,
		Key:     db.SessionFilesKey,
		Load: func(key string) string {
			value, _ := db.GetSetting(context.Background(), api.GetSettingOptions{Key: key})
			return value
		},
		Save: func(key, value string) error {
			_, err := db.SetSetting(context.Background(), api.SetSettingOptions{Key: key, Value: value})
			return err
		},
		Drop: db.DeleteGlobalSetting,
		Skip: previews.IsNewTab,
	})
	previews.SetNewTab(pages.Handler())
	brows.SetNewTab(browser.NewTab{URL: previews.NewTabURL, Is: previews.IsNewTab, Visit: pages.Visit, Look: pages.Look})
	return pages.Forget
}

// libraryProfiles are a provider's profiles for the library's switches,
// Personal first, nil for a provider without any.
func libraryProfiles(provider string) []api.Profile {
	var list func() ([]api.Profile, error)
	switch provider {
	case providers.Claude:
		list = claudeprofile.List
	case providers.Codex:
		list = codexprofile.List
	case providers.OMP:
		list = ompprofile.List
	default:
		for _, p := range xdgprofile.Providers() {
			if p.ID == provider {
				list = p.List
			}
		}
		if list == nil {
			return nil
		}
	}
	profiles, err := list()
	if err != nil {
		slog.Warn("list profiles for the library", "provider", provider, "err", err)
		return nil
	}
	return profiles
}
