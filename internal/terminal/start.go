package terminal

import (
	"cmp"
	"context"
	"fmt"
	"log/slog"
	"os"
	"slices"
	"time"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/internal/agentplugin"
	"github.com/lichdotdev/lich/internal/artifact"
	"github.com/lichdotdev/lich/internal/library"
	"github.com/lichdotdev/lich/internal/prompt"
	"github.com/lichdotdev/lich/internal/providers"
	"github.com/lichdotdev/lich/internal/relay"
	"github.com/lichdotdev/lich/internal/sandbox"
	"github.com/lichdotdev/lich/internal/subagent"

	"github.com/lichdotdev/lich/internal/events"
)

// Start spawns the binary for session opts.ID under project opts.ProjectID — the user's
// shell when opts.Kind is "shell", otherwise the provider binary for that kind
// resolved from the project's settings (falling back to the provider's default
// on $PATH) — attached to a new PTY sized to opts.Cols x opts.Rows and rooted at
// opts.Cwd, then streams its output to the window. An empty opts.Cwd defaults to
// the user's home directory. Starting a session that is already running is a no-op.
//
// A non-empty opts.Resume is a provider conversation id to reopen, spelled for the
// session's kind by resumeArgs, which the window passes after the user
// accepted the prompt to continue the session this card ran before the last
// restart. The prompt is only raised for a conversation ResumeAvailable still
// finds, so an id the provider no longer knows normally never reaches here; one
// that slips through (pruned between the check and the spawn) fails in the PTY
// like any other bad invocation — the user sees the provider's own error.
//
// opts.Fork turns that resume into a branch: the provider copies the conversation
// into a new one of its own and leaves the original alone, so the card that ran
// it stays where it is with its history intact. Only the three kinds
// providers.SupportsFork names can do it, and only alongside a resume id — the
// conversation being branched is the one that id points at. The copy's own id
// is the provider's to assign, and reaches lich through this session's
// session-start report like any other.
//
// The name the session answers to in its provider's peer roster (Claude Code's
// `/list-agents`, the only provider with one) is a name already on record for
// this session (AgentName): a restart opens a conversation of its own, and a
// `/rename` typed in the last one is a decision the user made about this card
// rather than about that conversation. A fork with nothing on record is named by
// lich (nameArgs); any other session is left to name itself.
func (s *Service) Start(_ context.Context, opts api.StartOptions) (api.None, error) {
	// Refused before the spawn rather than dropped in resumeArgs: a fork the
	// provider cannot spell would reopen the parent's own conversation, and two
	// cards on one conversation is exactly what a fork promises not to do.
	if s.store.SessionView(opts.ID) == api.ViewChat || s.spawnOf(opts.ID).chat {
		return api.None{}, ErrChatView
	}
	if opts.Fork && !providers.SupportsFork(opts.Kind) {
		return api.None{}, fmt.Errorf("%s cannot fork a conversation — it only resumes one", opts.Kind)
	}
	if opts.Fork && opts.Resume == "" {
		return api.None{}, fmt.Errorf("a fork needs the conversation to branch, and no resume id was given")
	}
	if opts.Fork {
		s.recordForkCost(opts.ID, opts.Kind, opts.Resume)
		s.inheritUltracode(opts.ID, opts.Resume)
		s.inheritSubagent(opts.ID, opts.Resume)
	}
	// Resolved before the lock, because it reads a file: the conversation this
	// spawn replaces is still on the row until its successor reports, so a name
	// recorded there is the one this card answers to.
	name := s.AgentName(opts.ID)
	if name == "" && opts.Fork {
		name = relay.RosterName(opts.Cwd, opts.ID)
	}
	// Before the lock: it may read the disk for the conversation's profile.
	bornIn, err := s.store.SessionProfile(opts.ID)
	if err != nil {
		return api.None{}, err
	}
	profileDir, err := s.profileDir(opts.ID, opts.Kind, opts.Resume)
	if err != nil {
		return api.None{}, err
	}
	oc2, err := s.opencode2Spawn(&opts, profileDir)
	if err != nil {
		return api.None{}, err
	}
	if err := s.antigravityForkSpawn(&opts, profileDir); err != nil {
		return api.None{}, err
	}
	kiro3 := s.runsKiro3(opts)
	inheritClaudeTrust(opts.Kind, opts.Cwd, profileDir)
	inheritCursorTrust(opts.Kind, opts.Cwd)
	markCrushInitialized(opts.Kind, opts.Cwd)
	s.reenablePlugin(opts.Kind, opts.ProjectID, profileDir)
	s.ensurePluginFor(opts.Kind)
	reports := s.awaitsStart(opts.Kind, profileDir)
	awaits := reports && !trustAnswered(opts.Kind, opts.Cwd, profileDir)
	sess, cwd, err := s.spawnSession(opts, profileDir, name, oc2, kiro3)
	if err != nil || sess == nil {
		return api.None{}, err
	}
	// Set a moment after the spawn rather than inside it, since awaitsStart
	// may run the provider's CLI and the spawn holds s.mu. The gap is far
	// shorter than readySettle, and Ready asks for the report before it
	// trusts a quiet it latched, so nothing gets through it.
	s.holdForStart(opts.ID, sess, awaits)
	// Emitted outside s.mu: Emit blocks on a stalled /events client, which
	// would freeze every session's I/O. Both are unconditional so a respawn
	// overwrites whatever the previous PTY left in the window's stores.
	if opts.Resume == "" {
		s.dropTurn(opts.ID)
	}
	s.publishCwd(cwdEvent{ID: opts.ID, Cwd: cwd})
	events.Send(s.hub.Emit, api.SessionAgentEvent, agentEvent{ID: opts.ID, Agent: ""})
	s.reportProfileMove(opts.ID, bornIn)
	s.reportSandbox(opts.ID, sess.confined, sess.sandboxLinks)
	s.reportMCPServers(opts.ID, opts.Kind, cwd, profileDir)
	s.reportBrought(opts.ID, sess.isCard, sess.card)
	go watchCwd(opts.ID, sess.pty.Pid(), cwd, sess.done, s.publishCwd)
	return api.None{}, nil
}

// spawnSession is the locked half of Start: dedupe, PTY spawn and session-map
// registration. A nil session with a nil error means opts.ID was already running.
// The returned cwd is the effective start directory (opts.Cwd, or the
// resolved home when it was empty).
func (s *Service) spawnSession(opts api.StartOptions, profileDir, name string, oc2, kiro3 bool) (*session, string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if _, running := s.sessions[opts.ID]; running {
		return nil, "", nil
	}
	// Whatever the previous provider left open under this id died with its PTY,
	// and the first report of the new one has to be read against its own turn.
	s.forgetTurn(opts.ID)
	opts.Cols, opts.Rows = s.sizeFor(opts.Cols, opts.Rows)

	if opts.Cwd == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return nil, "", fmt.Errorf("failed to resolve home directory: %w", err)
		}
		opts.Cwd = home
	}

	l, err := s.prepareSpawnLocked(opts, profileDir, name, oc2, kiro3, ptyArgs)
	if err != nil {
		return nil, "", err
	}
	spec := l.spec
	header, err := encodeFrame(opts.ID, nil)
	if err != nil {
		return nil, "", fmt.Errorf("start %q: %w", opts.ID, err)
	}
	p, err := startPTY(spec)
	if err != nil {
		return nil, "", fmt.Errorf("failed to start pty for %q: %w", opts.ID, err)
	}
	box := newOutbox(header, func(frame []byte) {
		if s.ws != nil && s.ws.send(frame) {
			return
		}
		s.emitData(opts.ID, frame[len(header):])
	}, func(tail []byte) {
		// The /events bridge has no replay: the window that asked for this
		// one reads /ws, and without /ws it reads no output at all.
		if s.ws != nil {
			s.ws.sendReplay(opts.ID, tail)
		}
	}, outboxDepth)
	out := newCoalescer(box.push, visibleFlushInterval, hiddenFlushInterval)
	sess := &session{
		pty:    p,
		out:    out,
		done:   make(chan struct{}),
		replay: newReplayBuffer(replayCapBytes),
		outbox: box,
		// Timed from the spawn, so a program that never writes anything still
		// becomes ready once: quiet is the signal, and silence from the start
		// is quiet too.
		lastOut:      time.Now(),
		confined:     l.confined,
		sandboxLinks: l.links,
		isCard:       l.isCard,
		card:         l.card,
		reaped:       make(chan struct{}),
	}
	if opts.Kind == providers.Codex {
		sess.stopHookCheck = s.startCodexHookCheck(opts.ID, l.cli)
	}
	if opts.Kind == providers.Antigravity {
		sess.prog.setAllowBlocked()
	}
	s.sessions[opts.ID] = sess
	// Outside mu's protection by design (see Service.spawns), and stored with the
	// registration so no report can arrive for a session whose kind is unknown.
	// The conversation moves on here, past what a chat of it answered.
	s.chatAnswers.Delete(opts.ID)
	s.spawns.Store(opts.ID, spawn{kind: opts.Kind, cwd: opts.Cwd, projectID: opts.ProjectID, profile: profileSlug(opts.Kind, profileDir), plugin: l.plugin, checkout: l.spec.checkout, confined: l.confined, holdsHidden: l.confined && holdsHidden(l.spec.checkout), botEnv: l.botEnv})
	go s.stream(opts.ID, sess)
	return sess, opts.Cwd, nil
}

// spawnLaunch is a spawn worked out and not yet started: the process to run,
// whether it runs confined, and the home paths its sandbox skipped for being
// symlinks.
type spawnLaunch struct {
	spec ptySpec
	// cli is spec as it was before the sandbox wrapped it, without the bot's own
	// variables: the provider's binary and environment, which a chat runs its
	// CLI's subcommands on.
	cli      ptySpec
	confined bool
	links    []string
	// plugin is the plugin release the spawn hands the process.
	plugin string
	// isCard is whether the session runs as a subagent card, and card what it
	// brings (cardFor).
	isCard bool
	card   subagent.Card
	// botMCP are the bot's own servers its provider takes in a chat over ACP.
	botMCP map[string]library.Server
	// botEnv is what of the bot's variables the process gets.
	botEnv EnvSum
}

// spawnArgs is everything a spawn's argv is decided from.
type spawnArgs struct {
	kind, cwd, name, resume, model, effort, lichBin, agent, plugin, profileDir string
	lib                                                                        library.Delivery
	card                                                                       subagent.Card
	// lean are the arguments of a lean session (leanArgs), global options.
	lean                                                   []string
	fork, skipPermissions, ultracode, oc2, kiro3, confined bool
	route                                                  relay.SubagentRoute
	lang                                                   prompt.Lang
}

// ptyArgs is the argv of a session's terminal.
func ptyArgs(a spawnArgs) []string {
	// A chat hands a bot's servers over ACP (ChatProcess.MCP); a Kiro terminal
	// takes them only from the agent the library wrote.
	a.agent = cmp.Or(a.lib.KiroAgent, a.agent)
	return slices.Concat(
		a.lean,
		confinedTrustArgs(a.kind, a.cwd, a.confined),
		codexBriefingArgs(a.kind, a.resume, a.route, a.lang),
		antigravityStatusLineArgs(a.kind, a.lichBin, a.profileDir),
		opencode2Args(a.oc2, kiroEngineArgs(a.kiro3, kiroChatV2Args, providerArgs(
			a.kind, a.name, a.resume, a.model, a.effort, a.lichBin, a.agent, a.plugin, a.lib, a.card, a.fork, a.skipPermissions, a.ultracode, a.route, a.lang,
		))),
	)
}

// prepareSpawnLocked works out everything one spawn of session opts.ID runs
// with but its argv, which argv decides: the environment, the profile, the
// tokens and the sandbox are the same whichever mode the provider runs in.
// opts.Cwd is already resolved. Called with s.mu held, which guards s.env.
func (s *Service) prepareSpawnLocked(opts api.StartOptions, profileDir, name string, oc2, kiro3 bool, argv func(spawnArgs) []string) (spawnLaunch, error) {
	// The MCP registration is withheld without a transport for the same reason
	// the hook coordinates are: the server it points at would have nothing to
	// talk to, so the session would carry tools that can only fail.
	mcpBin := ""
	if s.ws != nil {
		mcpBin = lichBin()
	}
	skipPermissions := s.store.SkipPermissions(opts.Kind, opts.ProjectID, opts.Cwd)
	ultracode := s.store.Ultracode(opts.Kind) || s.store.SessionUltracode(opts.ID)
	depth := s.store.SessionSubagentDepth(opts.ID)
	cardsAllowed := s.store.SubagentCards(opts.Kind)
	cardsOn := subagentCardsOn(opts.Kind, profileDir, depth) && cardsAllowed
	card, lean := s.spawnCard(opts.ID, opts.Kind, depth)
	// The model and effort are read from the row rather than passed in, so every
	// spawn that starts a conversation of its own gets them: the window's first
	// view and a restart. A resume leaves them to the provider (modelArgs).
	unfold := pasteUnfoldEnv
	if oc2 {
		unfold = opencode2PasteUnfoldEnv
	}
	env, err := unfold(
		subagentEnv(s.sessionEnv(opts.ID, opts.ProjectID, opts.Cwd), opts.Kind, depth, cardsOn, agentplugin.ClaudeAsksSubagentHook(profileDir)), opts.Kind, s.store.PasteUnfold(opts.Kind),
	)
	if err != nil {
		return spawnLaunch{}, err
	}
	env = mcpEnv(env, opts.Kind, mcpBin)
	plugin, _, _ := agentplugin.BundleDir()
	env = pluginEnv(env, opts.Kind, plugin)
	var botHome string
	var botMCP []string
	if s.bot != nil {
		botHome, botMCP = s.bot(opts.ID)
	}
	lib := s.libraryFor(opts.Kind, profileSlug(opts.Kind, profileDir), profileDir, botMCP)
	env = libraryEnv(env, opts.Kind, lib)
	var leanFlags []string
	if lean {
		leanFlags = leanArgs(opts.Kind, card, lib)
	}
	env = todoToolsEnv(env, opts.Kind)
	env = cardEnv(env, opts.Kind, card)
	filesKey := s.store.SessionFilesKey(opts.ID)
	artifacts := sessionArtifactDir(s.artifactDir, filesKey)
	if artifacts != "" {
		env = append(env, artifact.EnvVar+"="+artifacts)
	}
	route, lang := relay.RouteOff, s.promptLanguage()
	if cardsAllowed {
		route = subagentRoute(opts.Kind, s.store.SessionView(opts.ID), profileDir, depth, cardsOn)
	}
	env = briefingEnv(env, opts.Kind, route, lang)
	model := s.store.SessionModel(opts.ID)
	if oc2 {
		if env, err = opencode2ModelEnv(env, model, opts.Resume); err != nil {
			return spawnLaunch{}, err
		}
		model = ""
	}
	// The configured binary still runs, so a wrapper exporting a
	// CLAUDE_CONFIG_DIR (or CODEX_HOME) of its own wins over the profile.
	if profileDir != "" {
		env = profileEnv(opts.Kind, env, profileDir)
	}
	env = antigravityStatusLineEnv(env, opts.Kind, mcpBin, profileDir)
	// Decided before the argv, which carries the trust flags a confined spawn
	// is given (confinedTrustArgs).
	inSandbox := confined(s.store, opts.ID, opts.Kind, opts.ProjectID, opts.Cwd)
	// Here rather than beside the other trust writes in Start, before the lock,
	// because it depends on the sandbox verdict; it reads one small file and
	// asks git once, and only for an Antigravity spawn.
	inheritAntigravityTrust(opts.Kind, opts.Cwd, profileDir, inSandbox)
	spec := ptySpec{
		bin: resolveCommand(opts.Kind, s.store.ProviderBin(opts.Kind, opts.ProjectID), userShell()),
		args: argv(spawnArgs{
			kind: opts.Kind, cwd: opts.Cwd, name: name, resume: opts.Resume, model: model,
			effort: s.store.SessionEffort(opts.ID), lichBin: mcpBin, agent: kiroPluginAgent(opts.Kind), plugin: plugin, profileDir: profileDir, lib: lib,
			card: card, fork: opts.Fork, skipPermissions: skipPermissions, ultracode: ultracode, oc2: oc2, kiro3: kiro3,
			confined: inSandbox, route: route, lang: lang, lean: leanFlags,
		}),
		dir:  opts.Cwd,
		env:  env,
		cols: opts.Cols,
		rows: opts.Rows,
	}
	spec = withShellIntegration(spec, opts.Kind, s.shellIntegrationDir)
	spec = s.withAccountToken(spec, opts.Cwd, inSandbox)
	spec, err = s.withScopedToken(spec, opts.ID, inSandbox)
	if err != nil {
		return spawnLaunch{}, err
	}
	// One that cannot be read is the spawn's own failure to report.
	if spec.checkout, err = sandbox.Identity(opts.Cwd); err != nil {
		slog.Warn("identify a checkout", "session", opts.ID, "dir", opts.Cwd, "err", err)
	}
	creds := s.sandboxCredentials(opts.ProjectID, opts.Cwd, inSandbox)
	reads := []string{sessionDropDir(s.dropDir, filesKey, inSandbox), s.shellIntegrationDir}
	writes := []string{artifacts, botHome}
	cli := spec
	// After cli: what lich runs on the session's side, a title or Codex's hook
	// check, has no use for the bot's values.
	var given []string
	if s.botEnv != nil {
		given = s.botEnv(opts.ID)
		spec.env = withBotEnv(spec.env, given)
	}
	spec, skippedLinks, err := wrapSandbox(spec, opts.Kind, userHome(), reads, writes, profileDir, inSandbox, creds)
	if err != nil {
		return spawnLaunch{}, err
	}
	if err := s.views.start(opts.Cwd, spec.checkout, spec.sandboxed); err != nil {
		return spawnLaunch{}, fmt.Errorf("read what the sandbox hides: %w", err)
	}
	return spawnLaunch{spec: spec, cli: cli, confined: inSandbox, links: skippedLinks, plugin: plugin, isCard: depth > 0, card: card, botMCP: lib.BotMCP, botEnv: SumEnv(given)}, nil
}

// providerKind resolves which provider mark a session-start report puts on a
// card: the kind lich spawned when that kind is a provider, else the reported
// one. A session that is not running — the report raced its own PTY's exit —
// falls back to the report, which is all that is left to answer from.
func (s *Service) providerKind(id, reported string) string {
	if kind := s.kindOf(id); providers.Known(kind) {
		return kind
	}
	return reported
}

// spawn is how one live session's PTY was started: the kind it runs, the
// project and directory it was rooted at, and the profile it runs in ("" for
// Personal). The cwd is the spawn directory and not the foreground
// one the watcher follows (cwd.go) — Crush keeps its database in the checkout it
// was started in, which a `cd` inside the session does not move.
type spawn struct {
	kind      string
	cwd       string
	projectID string
	profile   string
	// chat is whether the session runs as a chat (StartChat) rather than in
	// its terminal.
	chat bool
	// plugin is the plugin release directory the process was handed, "" for
	// none; it is in use for as long as this record lives.
	plugin string
	// checkout is the directory cwd named when the session was started
	// (ptySpec.checkout), nil when it could not be read.
	checkout os.FileInfo
	// confined is whether it is set to run in the sandbox, and holdsHidden
	// whether its checkout then held what the sandbox hides (HoldsHidden).
	confined    bool
	holdsHidden bool
	// botEnv is what of its bot's variables the process was given (BotEnvGiven).
	botEnv EnvSum
}

// spawnOf is how a live session's PTY was started, or the zero spawn once it is
// gone. It never takes mu: a hook asks this on every report, and mu is held
// across a PTY spawn (see Service.spawns).
func (s *Service) spawnOf(id string) spawn {
	v, ok := s.spawns.Load(id)
	if !ok {
		return spawn{}
	}
	started, _ := v.(spawn)
	return started
}

// kindOf is what a live session's PTY was spawned to run, or "" once it is gone.
func (s *Service) kindOf(id string) string { return s.spawnOf(id).kind }

// repeatedEnding reports whether a `done` is the same turn ending a second
// time. Cursor CLI runs the same plugin as Claude Code, and its TUI
// delivers that plugin's UserPromptSubmit and Stop (measured on 2026.08.11
// through 2026.10.01), so every Cursor turn opens with a `busy`. Esc ends one
// with two stop hooks for the same generation, "aborted" then "error", about
// 60ms apart; the second would ring the card again and close as unanswered an
// errand the relay delivered in that gap.
//
// Cursor only, because only Cursor is measured to do it: a `done` with no turn
// open is not a repeat everywhere — the one that ends a /compact follows
// `compacting`, which opens no turn.
func (s *Service) repeatedEnding(id, state string) bool {
	return state == statusDone && s.kindOf(id) == providers.Cursor && !s.turns.busy(id)
}

// reportSandbox records and announces how this spawn was confined: the verdict,
// and the home paths the sandbox skipped for being symlinks. The verdict is
// already on the row (confined writes it); the skipped links are written here,
// because only the spawn resolves them and the PTY outlives the window — a
// reload has no second spawn to hear them from.
//
// A failed write is logged and nothing else, for the reason reportMCPServers
// gives: it costs the card a line at the next reload, and refusing to spawn a
// session over what its tooltip says would be the worse trade.
func (s *Service) reportSandbox(id string, confined bool, links []string) {
	if err := s.store.SetSessionSandboxLinks(id, links); err != nil {
		slog.Warn("record sandbox skipped links", "session", id, "error", err)
	}
	events.Send(s.hub.Emit, api.SessionSandboxEvent, sandboxEvent{ID: id, Confined: confined, SkippedLinks: links})
}

// reportMCPServers records and announces the MCP servers this spawn's provider
// could reach. Resolved here rather than once at startup because the answer
// takes the harness's own config documents and this session's directory to
// reach, and both move while lich is open: a server registered after launch is
// divided on the next card to spawn.
//
// A failed write is logged and nothing else. It costs a card the split on the
// next reload — the event has already gone out — and refusing to spawn a
// session over the way its tool names draw would be the worse trade.
func (s *Service) reportMCPServers(id, kind, cwd, profileDir string) {
	servers := agentplugin.MCPServers(kind, cwd, profileDir)
	if err := s.store.SetSessionMCPServers(id, servers); err != nil {
		slog.Warn("record MCP servers", "session", id, "error", err)
	}
	events.Send(s.hub.Emit, api.SessionMCPEvent, mcpEvent{ID: id, Servers: servers})
}
