package main

import (
	"context"
	"encoding/json"
	"log"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/extension"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/ui"
)

// gitPoll is how often each shown path's branch and changes are re-read. The
// backend pushes no git events. One second because a read is a few
// milliseconds per checkout (measured 3-35ms), while 3s left a commit made in a
// terminal off the card for long enough to read as lag.
const gitPoll = time.Second

// lastScreenKey is the global setting the last route is saved under, the one
// record of which project the user was on.
const lastScreenKey = "window.lastScreen"

var projectScreen = regexp.MustCompile(`^/projects/([^/]+)(?:/.*)?$`)

// model is the backend state the window draws, fed by LoadState, the /events
// stream and a git poll. Every method is safe from any goroutine.
type model struct {
	client     *backend.Client
	invalidate func()

	mu             sync.Mutex
	pinnedWriteMu  sync.Mutex
	projects       []backend.Project // open projects, in the user's order
	pinnedProjects map[string]bool
	// closedHere is what closed_here.go keeps closed, by project key.
	closedHere        map[string]backend.RecentProject
	closedHereWriteMu sync.Mutex
	// sending holds the closes of server cards on their way to the server.
	sending map[string]*cardSend
	// pendingOrder is a tab drag the backend has not confirmed: the strip
	// shows it, the store's order does not hold it. projects-reordered
	// settles it, a refused reorder drops it.
	pendingOrder []string
	// bellDismissed is the posts' rows the person took off the bell.
	bellDismissed map[string]bool
	status        *statusStore
	usage         *footerUsage
	quota         *planQuota
	cwd           map[string]sessionCwd          // session id -> last session-cwd report
	agent         map[string]string              // session id -> provider CLI live in its PTY
	sandbox       map[string]sandboxEvent        // session id -> how its spawn was confined
	relay         map[string]sessionRelay        // session id -> request open with another
	background    map[string]bool                // session id -> its agent left work running
	awaiting      map[string][]string            // session id -> sessions its turn is blocked on
	git           map[string]backend.DiffStats   // shown path -> its branch and changes
	base          map[string]*backend.BaseStatus // shown path -> where it stands against its base
	prs           map[string]prLookup            // shown path -> its open pull request
	// prLinks is each session's pull requests linked or unlinked by hand,
	// newest first (sessionpr_store.go).
	prLinks map[string][]backend.SessionPullRequest
	// deliveries is what each channel delivered (delivered_store.go).
	deliveries deliveryStore
	forges     *forgeStore
	created    createdStore
	// pastMerges is the merged pull request, by URL, each session's person
	// wrote on after.
	pastMerges    map[string]string
	activeProject string // project id on screen
	home          bool   // Home is on screen instead
	// homeID is the project rooted at the home directory, which Home shows:
	// pinned out of the strip and never closed.
	homeID string
	active string // session id on screen
	// list is the sidebar's list as last shown, and lastOn what each list had
	// on the stage last (sidebar_lists.go).
	list   sidebarList
	lastOn map[sidebarList]string
	// crew is botOwners' last answer.
	crew botCrew
	lost bool // the window gave the backend up
	// reconnecting is a drop the window is attaching again after.
	reconnecting bool
	focused      bool            // the window has the user's focus
	restored     bool            // unread marks taken from the first LoadState
	launched     bool            // the first screen was chosen from the last one
	folds        map[string]bool // foldKey -> block folded, once read or written
	providers    *providerBook   // detected providers, their flags and defaults
	// profiles is who is logged in to each Claude Code profile, and
	// codexProfiles who is logged in to each Codex one and ompProfiles each
	// oh-my-pi one.
	profiles, codexProfiles, ompProfiles *profileBook
	// xdgProfiles is each link-home provider's, by kind (xdgProfileProviders).
	xdgProfiles map[string]*profileBook
	// notify hands each session-status report to the desktop channel.
	notify func(statusReport)
	// withdrawStale hears a report whose alert is held, for what it takes down.
	withdrawStale func(statusReport)
	// alerts limits what notify hears from a session's own program.
	alerts programAlerts
	// seen hears a session the window just showed the user.
	seen func(id string)
	// loginProgress takes each step of a profile login on server's lich ("" for
	// the window's own), of the provider kind names.
	loginProgress func(server, kind string, step backend.ProfileLogin)
	// installs is every provider install the window started.
	installs installBook
	// diffTouched hears the checkout of a session that likely changed files,
	// for the Review tab's diff, which is read apart from the git store.
	diffTouched func(checkout string)
	// editorTouched hears the same checkout, for the stage editor holding
	// one of its files.
	editorTouched func(checkout string)
	// focusSession brings a session's card up, as `lich focus` asks.
	focusSession func(projectID, id string)
	// reviewHooks brings a session up with its chat's /hooks panel open.
	reviewHooks func(projectID, id string)
	// showToast puts a toast up.
	showToast func(ui.Toast)
	// dismissToast takes down the toast of an id.
	dismissToast func(id string)
	// cutListed is the sessions the cut turns' notice named.
	cutListed []string
	// raise brings the window forward, as the tray asks.
	raise func()
	// leave closes the window.
	leave func()
	// projectClosed hears a project that left the strip, whoever closed it,
	// once its tab is already gone: the window stops the terminals and moves
	// the screen.
	projectClosed func(closedProject)
	// worktreesChanged hears a project whose worktrees changed, by its path.
	worktreesChanged func(path string)
	// prChanged hears a pull request write land (PRChangedEvent).
	prChanged func()
	// themeSelection hears the stored theme selection change
	// (ThemeSelectionEvent).
	themeSelection func(backend.ThemeSelection)
	// themeUpdates hears the newer versions known for the installed theme
	// packs change (ThemeUpdatesEvent).
	themeUpdates func()
	// exited hears a session's process end.
	exited func(id string, e sessionExit)
	// duplicate hears a session report a conversation another open card
	// runs (api.SessionDuplicateEvent).
	duplicate func(sessionDuplicate)
	// profileOffer hears another profile offered to a session
	// (api.SessionProfileOfferEvent).
	profileOffer func(api.SessionProfileOffer)
	// pluginProblem hears what lich could not do to give its sessions their
	// plugin, or that the failure is over (api.PluginProblemEvent).
	pluginProblem func(backend.PluginProblem)
	// appUpdateProgress hears a step of an update being applied.
	appUpdateProgress func(backend.AppUpdateProgress)
	// closed is the closed projects, which the menu and the palette read.
	closed *closedProjects
	// refs is the issues and pull requests the chat's #numbers name.
	refs *refStore
	// services is every project service and its state.
	services servicesStore
	// bots is every bot and its routines; channels every channel and the
	// threads read so far.
	bots     botsStore
	channels channelsStore
	// channelsOn is whether the stage shows channel rather than Services.
	channelsOn bool
	channel    string
	// library is lich's library of skills and MCP servers.
	library libraryStore
	// threadFixes is the review threads waiting for a push.
	threadFixes threadFixStore
	// vetoes is the provider subagent calls lich opened as cards.
	vetoes vetoStore
	// subagentCards is Settings › Subagents.
	subagentCards subagentCardsStore
	// artifacts is every open session's artifact list.
	artifacts artifactStore
	// chat is every chat session's conversation (chat_store.go). toTerminal
	// hears a session leaving its chat before the store says so, and toChat
	// one that reached it.
	chat       chatStore
	toTerminal func(ctx context.Context, id string)
	toChat     func(id string)
	// extensions is every extension, its state and its surfaces' renders.
	extensions extensionStore
	// catalog is the lich catalog and the images it names.
	catalog *catalogStore
	// themeCatalog is the theme catalog, each listed theme read into its colors.
	themeCatalog *themeCatalogStore
	botCatalog   *botCatalogStore
	// extensionMessage hears a message an extension sent the window, a
	// render aside.
	extensionMessage func(id string, msg extension.Message)
	// extensionStarted hears an extension that went to running.
	extensionStarted func(id string)
	// extensionUpdate hears that the newer release known of an extension
	// changed.
	extensionUpdate func(id string)
	// servicesOn is whether the Services screen is on the stage in place of
	// the active session, and console the service it shows the console of,
	// "" for none.
	servicesOn bool
	console    string
	// editors are the checkouts' files in the stage editor, by checkout, and
	// editorOn the checkout whose editor the stage shows in place of the
	// active session, "" for none.
	editors  map[string]editorFiles
	editorOn string
	// opened is a session just opened off the frame, whose window must take
	// the screens that cover the stage away on its next frame (takeOpened).
	opened bool
	// serviceReveal hears the tray ask for a service's console.
	serviceReveal func(id string)

	// layouts are the window's split layouts; shownLayout is the one on
	// screen, "" for a project's session alone.
	layouts     layoutTabs
	shownLayout string
	// pages are the pages shown beside their sessions' terminals (pages.go).
	pages pageViews
	// minimized are the dividers of the pages minimized, by session.
	minimized pageViews
	// browsers are the session browsers (browser_model.go); browserOpened
	// hears one the agent started, and browserIdle one the backend starts or
	// stops asking about (State.Idle).
	browsers      browserStore
	logins        loginsStore
	browserOpened func(api.BrowserState)
	browserIdle   func(api.BrowserState)
	// showCode hears an agent point at lines of its checkout.
	showCode func(api.ShowCode)
	// browserDownloaded hears a file a session's page finished downloading.
	browserDownloaded func(api.BrowserDownload)

	// servers is each server the window holds besides the local backend, by
	// id, and where its sockets stand (servers.go).
	servers map[string]*serverLink
	// machines is each held server's providers and profiles, made on first
	// use.
	machines map[string]*serverMachine
	// remotes is the saved servers as the local backend last told them, and
	// remotesChanged hears every new word on them (servers_store.go).
	remotes        serverStore
	remotesChanged func()
}

type sessionCwd = api.SessionCwd

func newModel(client *backend.Client, invalidate func()) *model {
	quota := newPlanQuota(quotaReader(client), invalidate)
	m := &model{client: client, invalidate: invalidate, status: newStatusStore(), usage: newFooterUsage(), quota: quota, cwd: map[string]sessionCwd{},
		agent: map[string]string{}, sandbox: map[string]sandboxEvent{}, relay: map[string]sessionRelay{}, awaiting: map[string][]string{}, background: map[string]bool{}, git: map[string]backend.DiffStats{},
		base: map[string]*backend.BaseStatus{}, prs: map[string]prLookup{}, forges: newForgeStore(client, invalidate), folds: map[string]bool{},
		profiles:      newProfileBook(claudeProfileProvider, client, invalidate, quota),
		codexProfiles: newProfileBook(codexProfileProvider, client, invalidate, quota),
		ompProfiles:   newProfileBook(ompProfileProvider, client, invalidate, quota),
		xdgProfiles:   xdgProfileBooks(client, invalidate, quota),
		providers:     newProviderBook(client, invalidate),
		closed:        newClosedProjects(client, invalidate),
		refs:          newRefStore(client, invalidate),
		catalog:       newCatalogStore(client, invalidate),
		themeCatalog:  newThemeCatalogStore(client, invalidate),
		botCatalog:    newBotCatalogStore(client, invalidate),
		browsers:      newBrowserStore(),
		pages:         pageViews{}, minimized: pageViews{}}
	m.closed.here = m.closedHereMatching
	return m
}

func (m *model) reload(ctx context.Context) error {
	ps, err := m.client.LoadState(ctx)
	if err != nil {
		return err
	}
	m.mu.Lock()
	first := !m.launched
	m.mu.Unlock()
	if first {
		if ps, err = m.ensureHome(ctx, ps); err != nil {
			return err
		}
	}
	var pinned map[string]bool
	var closedHere map[string]backend.RecentProject
	if first {
		if pinned, err = loadPinnedProjects(ctx, m.client); err != nil {
			return err
		}
		if closedHere, err = loadClosedHere(ctx, m.client); err != nil {
			return err
		}
	}
	choose := first && len(ps) > 0
	launch := ""
	if choose {
		if launch, err = m.launchProject(ctx, ps); err != nil {
			return err
		}
	}
	normalizeCheckouts(ps)
	m.mu.Lock()
	m.projects = fromServer(m.projects, "", ps, projectKey)
	if first {
		m.pinnedProjects, m.closedHere = pinned, closedHere
	}
	fresh := m.providers.noteProjects(m.projects)
	if !m.restored {
		m.status.restoreUnread(unreadSessions(ps))
		m.restored = true
	}
	if choose {
		m.launched = true
		m.activeProject, m.home = launch, launch == "" || launch == m.homeID
	}
	m.settleProjects()
	if len(fresh) > 0 {
		go m.providers.readProfiles(ctx, fresh)
	}
	m.invalidate()
	return nil
}

// settleProjects follows the projects just read: the active session, the
// layouts of sessions gone. It unlocks m.mu, which the caller holds.
func (m *model) settleProjects() {
	if p := m.shownProject(); p != nil && !m.otherListStoredLocked(p) && !slices.ContainsFunc(p.Sessions, func(s backend.Session) bool { return s.ID == m.active }) {
		m.active = p.ActiveSessionID
	}
	m.aloneLocked()
	pruned := m.layouts.prune(m.liveLocked)
	if pruned {
		m.refocusLayoutLocked()
	}
	m.mu.Unlock()
	if pruned {
		m.saveLayouts()
	}
	m.settleCutNotice()
}

// launchProject is the project the window opens on: the one the last screen
// was on while it is still open, else "" for Home, where anything else lands
// too, Home and a closed project included.
func (m *model) launchProject(ctx context.Context, ps []backend.Project) (string, error) {
	saved, err := m.client.GetSetting(ctx, lastScreenKey, "")
	if err != nil {
		return "", err
	}
	if match := projectScreen.FindStringSubmatch(saved); match != nil {
		if slices.ContainsFunc(ps, func(p backend.Project) bool { return p.ID == match[1] }) {
			return match[1], nil
		}
	}
	return "", nil
}

// shownProject is the active project, else the first when the active one is
// not open; nil on Home. Callers hold m.mu.
func (m *model) shownProject() *backend.Project {
	if m.home {
		return m.projectByID(m.homeID)
	}
	if i := slices.IndexFunc(m.projects, func(p backend.Project) bool { return p.ID == m.activeProject }); i >= 0 {
		return &m.projects[i]
	}
	if len(m.projects) == 0 {
		return nil
	}
	return &m.projects[0]
}

// setActiveProject puts a project on screen with the session it last showed,
// and reports false when no open project has that id.
func (m *model) setActiveProject(id string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	i := slices.IndexFunc(m.projects, func(p backend.Project) bool { return p.ID == id })
	if i < 0 {
		return false
	}
	m.activeProject, m.home = id, id == m.homeID
	m.active = m.projects[i].ActiveSessionID
	m.shownLayout = ""
	m.servicesOn, m.editorOn = false, ""
	m.aloneLocked()
	return true
}

// openConsole puts the Services screen on the stage with service id's
// console, in place of the active session, which comes back when a card is
// picked again.
func (m *model) openConsole(id string) {
	m.mu.Lock()
	m.servicesOn, m.console, m.editorOn, m.channelsOn = true, id, "", false
	m.shownLayout = ""
	m.mu.Unlock()
}

// openServices puts the Services screen on the stage on projectID's first
// failed service, else on the console it showed last when that service is the
// project's, else on its first.
func (m *model) openServices(projectID string) {
	list := m.services.of(projectID)
	m.mu.Lock()
	defer m.mu.Unlock()
	if failed := slices.IndexFunc(list, func(v backend.Service) bool { return v.State == api.ServiceFailed }); failed >= 0 {
		m.console = list[failed].ID
	} else if !slices.ContainsFunc(list, func(v backend.Service) bool { return v.ID == m.console }) {
		m.console = ""
		if len(list) > 0 {
			m.console = list[0].ID
		}
	}
	m.servicesOn, m.editorOn, m.shownLayout, m.channelsOn = true, "", "", false
}

// openChannel puts channel id on the stage, in the place of the session.
func (m *model) openChannel(id string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.channel = id
	m.servicesOn, m.channelsOn, m.editorOn, m.shownLayout = true, true, "", ""
}

// channelShown is the channel on the stage, "" for none.
func (m *model) channelShown() string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.channel
}

// channelsShown is whether a channel is on the stage.
func (m *model) channelsShown() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.servicesOn && m.channelsOn
}

// projectScreenShown is whether Services or a channel covers the stage.
func (m *model) projectScreenShown() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.servicesOn
}

// closeServices takes the Services screen off the stage, back to the active
// session.
func (m *model) closeServices() {
	m.mu.Lock()
	m.servicesOn = false
	m.mu.Unlock()
}

// servicesShown is whether the Services screen is on the stage.
func (m *model) servicesShown() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.servicesOn && !m.channelsOn
}

// homeProject is the id of the project Home shows, "" before the first load.
func (m *model) homeProject() string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.homeID
}

// consoleShown is the service whose console is on screen, "" for none.
func (m *model) consoleShown() string {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.servicesOn || m.channelsOn {
		return ""
	}
	return m.console
}

// hydrateTurnStates seeds the status, usage and cwd stores from the backend's
// snapshot of what each live session last reported. /events replays nothing,
// so without it a card is blank until its next hook. It runs after /events
// attached and before follow starts: whatever the stream delivered meanwhile
// is queued behind it and lands on top, and a store that already heard a
// session ignores the snapshot for it.
func (m *model) hydrateTurnStates(ctx context.Context) error {
	return m.hydrateTurnStatesOf(ctx, m.client)
}

// hydrateTurnStatesOf is hydrateTurnStates from client's backend.
func (m *model) hydrateTurnStatesOf(ctx context.Context, client *backend.Client) error {
	states, err := client.TurnStates(ctx)
	if err != nil {
		return err
	}
	if running, err := client.ChatRunning(ctx); err != nil {
		log.Printf("chat.Running: %v", err)
	} else {
		m.chat.resync(running, func(id string) bool { return m.client.For(id) == client })
	}
	m.mu.Lock()
	m.status.hydrate(states)
	for _, ts := range states {
		if ts.Cwd != "" || ts.Host != "" {
			m.cwd[ts.ID] = sessionCwd{ID: ts.ID, Cwd: ts.Cwd, Host: ts.Host}
		}
	}
	m.mu.Unlock()
	for _, ts := range states {
		if ts.Usage == nil {
			continue
		}
		// seed reads the session-usage event's own bytes, the one decoding the
		// /events stream goes through too.
		raw, err := json.Marshal(ts.Usage)
		if err == nil {
			err = m.usage.seed(raw)
		}
		if err != nil {
			log.Printf("terminal.TurnStates: usage of %s: %v", ts.ID, err)
		}
	}
	m.invalidate()
	return nil
}

// follow applies /events until the stream ends. The backend replays nothing
// beyond what hydrateTurnStates read; stayAttached decides what an end means.
func (m *model) follow(ctx context.Context, events <-chan backend.Event) {
	m.followFrom(ctx, "", events)
}

// followFrom applies the /events of server's backend ("" for the window's
// own), keyed already when it is a server's (followServer).
func (m *model) followFrom(ctx context.Context, server string, events <-chan backend.Event) {
	kick := make(chan struct{}, frameDecoders)
	decoded := m.decodeFrames(kick)
	defer func() { close(kick); <-decoded }()
	for ev := range events {
		if m.applyWhole(ctx, server, ev) {
			m.invalidate()
			continue
		}
		if owner, frame := api.BrowserFrameEvents.ID(ev.Name); frame {
			m.offerBrowserFrame(owner, ev, kick)
			continue
		}
		if id, exited := api.TerminalExitEvents.ID(ev.Name); exited {
			m.mu.Lock()
			m.status.exited(id)
			m.alerts.forget(id)
			m.mu.Unlock()
			if m.exited != nil {
				m.exited(id, readSessionExit(ev))
			}
			m.invalidate()
			continue
		}
		// The usage store also clears on session-agent and session-status,
		// which the cases below still take.
		if _, err := m.usage.apply(ev); err != nil {
			log.Printf("%s: %v", ev.Name, err)
		}
		m.quota.apply(ev)
		switch ev.Name {
		case api.SessionUsageEvent.Name:
			// Taken by the usage store above; only the redraw is left.
		case api.SessionStatusEvent.Name:
			if err := m.applyStatus(ctx, ev); err != nil {
				log.Printf("%s: %v", ev.Name, err)
			}
		case api.SessionBroughtEvent.Name:
			if b, err := backend.Decode(ev, api.SessionBroughtEvent); err == nil {
				m.editSession(b.ID, func(s *backend.Session) { s.Brought = b.Brought })
			}
		case api.SessionBackgroundEvent.Name:
			if b, err := backend.Decode(ev, api.SessionBackgroundEvent); err == nil {
				m.backgroundEvent(b)
			}
		case api.SessionCutEvent.Name:
			if c, err := backend.Decode(ev, api.SessionCutEvent); err == nil {
				m.cutEvent(c)
			}
		case api.SubagentVetoEvent.Name:
			if v, err := backend.Decode(ev, api.SubagentVetoEvent); err == nil {
				m.vetoes.add(v)
			}
		case api.CodexHookUntrustedEvent.Name:
			if h, err := backend.Decode(ev, api.CodexHookUntrustedEvent); err == nil && m.showToast != nil {
				m.showToast(m.codexHookToast(h.SessionID))
			}
		case api.ArtifactsEvent.Name:
			if a, err := backend.Decode(ev, api.ArtifactsEvent); err == nil {
				m.artifacts.apply(a)
			}
		case api.ExtensionStatusEvent.Name, api.ExtensionUpdateEvent.Name, api.ExtensionRemovedEvent.Name, api.ExtensionMessageEvent.Name:
			m.extensionEvent(ev)
		case api.ExtensionCatalogEvent.Name:
			if c, err := backend.Decode(ev, api.ExtensionCatalogEvent); err == nil {
				m.catalog.set(c)
			}
		case api.ThemeCatalogEvent.Name:
			if c, err := backend.Decode(ev, api.ThemeCatalogEvent); err == nil {
				m.themeCatalog.set(c)
			}
		case api.ServiceRevealEvent.Name:
			if r, err := backend.Decode(ev, api.ServiceRevealEvent); err == nil && m.serviceReveal != nil {
				m.serviceReveal(r.ID)
			}
		case api.SessionCwdEvent.Name:
			if c, err := backend.Decode(ev, api.SessionCwdEvent); err == nil {
				m.mu.Lock()
				m.cwd[c.ID] = c
				m.mu.Unlock()
			}
		case api.SessionTitleEvent.Name:
			if s, err := backend.Decode(ev, api.SessionTitleEvent); err == nil {
				m.rename(s.ID, s.Label)
			}
		case api.BotRunEvent.Name:
			if r, err := backend.Decode(ev, api.BotRunEvent); err == nil {
				m.bots.ran(r.SessionID)
				m.runEvent(ctx, r)
				m.invalidate()
			}
		case api.BotMemoryEvent.Name:
			if c, err := backend.Decode(ev, api.BotMemoryEvent); err == nil {
				m.bots.memoryChanged(c.SessionID)
				m.invalidate()
			}
		case api.BotEnvEvent.Name:
			if env, err := backend.Decode(ev, api.BotEnvEvent); err == nil {
				m.bots.setEnv(env)
				m.invalidate()
			}
		case api.BotMovedEvent.Name:
			if b, err := backend.Decode(ev, api.BotMovedEvent); err == nil {
				m.channels.botMoved(b.From, b.To)
			}
		case api.ChannelMessageEvent.Name:
			if msg, err := backend.Decode(ev, api.ChannelMessageEvent); err == nil {
				m.channels.add(msg)
			}
		case api.SessionScheduleEvent.Name, api.SessionScheduleByEvent.Name, api.SessionWatchEvent.Name,
			api.SessionWatchStoppedEvent.Name, api.ScheduleForfeitedEvent.Name:
			m.scheduleEvent(ev)
		case api.ChatItemEvent.Name, api.ChatTurnEvent.Name, api.ChatOptionsEvent.Name, api.ChatCommandsEvent.Name, api.ChatShellsEvent.Name, api.ChatWorkflowsEvent.Name, api.ChatSubagentsEvent.Name,
			api.ChatSuggestionEvent.Name, api.SessionViewEvent.Name:
			m.chatEvent(ctx, ev)
		case api.SessionConversationEvent.Name:
			if c, err := backend.Decode(ev, api.SessionConversationEvent); err == nil {
				m.setConversation(c.ID, c.ProviderSessionID)
			}
		case api.SessionProfileEvent.Name:
			if moved, err := backend.Decode(ev, api.SessionProfileEvent); err == nil {
				m.setProfile(moved.ID, moved.Profile)
			}
		case api.SessionProfileOfferEvent.Name:
			if o, err := backend.Decode(ev, api.SessionProfileOfferEvent); err == nil && m.profileOffer != nil {
				m.profileOffer(o)
			}
		case api.PluginProblemEvent.Name:
			if p, err := backend.Decode(ev, api.PluginProblemEvent); err == nil && m.pluginProblem != nil {
				m.pluginProblem(p)
			}
		case api.ThemeSelectionEvent.Name:
			if sel, err := backend.Decode(ev, api.ThemeSelectionEvent); err == nil && m.themeSelection != nil {
				m.themeSelection(sel)
			}
		case api.ThemeUpdatesEvent.Name:
			if m.themeUpdates != nil {
				m.themeUpdates()
			}
		case api.PullRequestChangedEvent.Name:
			if m.prChanged != nil {
				m.prChanged()
			}
		case api.WorktreesEvent.Name:
			if p, err := backend.Decode(ev, api.WorktreesEvent); err == nil && m.worktreesChanged != nil {
				m.worktreesChanged(p.Path)
			}
		case api.BranchPullRequestEvent.Name:
			if b, err := backend.Decode(ev, api.BranchPullRequestEvent); err == nil {
				m.setBranchPR(b)
			}
		case api.ForgeEvent.Name:
			if f, err := backend.Decode(ev, api.ForgeEvent); err == nil {
				m.forges.set(f.Path, f.Forge)
			}
		case api.AppUpdateProgressEvent.Name:
			if p, err := backend.Decode(ev, api.AppUpdateProgressEvent); err == nil && m.appUpdateProgress != nil {
				m.appUpdateProgress(p)
			}
		case api.ServersEvent.Name:
			if list, err := backend.Decode(ev, api.ServersEvent); err == nil {
				m.setRemotes(list)
			}
		case api.SessionDuplicateEvent.Name:
			if d, err := backend.Decode(ev, api.SessionDuplicateEvent); err == nil && m.duplicate != nil {
				m.duplicate(d)
			}
		case api.SessionTouchedEvent.Name:
			m.sessionTouched(ctx, ev)
		case api.BrowserStateEvent.Name:
			if st, err := backend.Decode(ev, api.BrowserStateEvent); err == nil {
				m.applyBrowserState(st)
			}
		case api.BrowserLoginsEvent.Name:
			if l, err := backend.Decode(ev, api.BrowserLoginsEvent); err == nil {
				m.logins.set(l)
			}
		case api.BrowserAgentEvent.Name:
			if a, err := backend.Decode(ev, api.BrowserAgentEvent); err == nil {
				m.applyBrowserAgent(a, time.Now())
			}
		case api.ShowCodeEvent.Name:
			if s, err := backend.Decode(ev, api.ShowCodeEvent); err == nil && m.showCode != nil {
				m.showCode(s)
			}
		case api.BrowserDownloadEvent.Name:
			if d, err := backend.Decode(ev, api.BrowserDownloadEvent); err == nil && m.browserDownloaded != nil {
				m.browserDownloaded(d)
			}
		case api.SessionFocusEvent.Name:
			m.sessionFocus(ev)
		case api.WindowRaiseEvent.Name:
			if m.raise != nil {
				m.raise()
			}
		case api.WindowCloseEvent.Name:
			log.Print("lich asked this window to close")
			if m.leave != nil {
				m.leave()
			}
		case api.ProjectClosedEvent.Name:
			if gone, err := backend.Decode(ev, api.ProjectClosedEvent); err == nil {
				m.closed.stale()
				if out, ok := m.closeProject(gone.ID); ok && m.projectClosed != nil {
					m.projectClosed(out)
				}
				m.closedThere(ctx, gone.ID)
			}
		default:
			live, err := m.applyLive(ev)
			if err != nil {
				log.Printf("%s: %v", ev.Name, err)
			}
			if !live {
				continue
			}
		}
		m.invalidate()
	}
}

// markLost gives the window up: the backend serves another one, refuses its
// token, or stayed out of reach.
func (m *model) markLost() {
	m.mu.Lock()
	m.lost = true
	m.mu.Unlock()
	m.invalidate()
}

// connectionLost reports whether the window gave the backend up.
func (m *model) connectionLost() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.lost
}

func (m *model) setReconnecting(on bool) {
	m.mu.Lock()
	m.reconnecting = on
	m.mu.Unlock()
	m.invalidate()
}

// detached reports whether the window has no backend to talk to right now:
// it is reconnecting, or gave the backend up.
func (m *model) detached() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.lost || m.reconnecting
}

// forgetHeard has the next hydrateTurnStates and reload read the backend's
// snapshot as a fresh window does: what /events said before a drop is older
// than the snapshot taken after it.
func (m *model) forgetHeard() {
	m.mu.Lock()
	m.status, m.restored = newStatusStore(), false
	m.mu.Unlock()
	m.usage.forgetHeard()
}

func (m *model) rename(id, label string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for pi := range m.projects {
		for si := range m.projects[pi].Sessions {
			if m.projects[pi].Sessions[si].ID == id {
				m.projects[pi].Sessions[si].Label = label
			}
		}
	}
}

func (m *model) pollGit(ctx context.Context) {
	tick := time.NewTicker(gitPoll)
	defer tick.Stop()
	for {
		m.refreshGit(ctx)
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}

// refreshGit re-reads every shown path once. A path that is not a git
// checkout fails and keeps no entry, so its card shows no branch.
func (m *model) refreshGit(ctx context.Context) {
	for _, path := range m.shownPaths() {
		m.refreshPath(ctx, path)
	}
	m.forgetUntracked()
}

func (m *model) shownPaths() []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	p := m.shownProject()
	if p == nil {
		return nil
	}
	seen := map[string]bool{}
	var paths []string
	add := func(path string) {
		if !seen[path] {
			seen[path] = true
			paths = append(paths, path)
		}
	}
	for _, s := range p.Sessions {
		add(m.shownPath(*p, s))
	}
	// A layout's panes each keep a footer, another project's included.
	if t, ok := m.shownLayoutLocked(); ok {
		for _, id := range t.sessions() {
			if p, i := m.sessionAt(id); p != nil {
				add(m.shownPath(*p, p.Sessions[i]))
			}
		}
	}
	// The footer reads the project's own checkout while no card is active.
	if !slices.ContainsFunc(p.Sessions, func(s backend.Session) bool { return s.ID == m.active }) {
		add(p.Path)
	}
	return paths
}

// shownPath is where the card says a session is: its live cwd, else its
// checkout. Callers hold m.mu.
func (m *model) shownPath(p backend.Project, s backend.Session) string {
	if c := m.cwd[s.ID]; c.Cwd != "" {
		return c.Cwd
	}
	return sessionPath(p, s)
}

func sessionPath(p backend.Project, s backend.Session) string {
	if s.Path != "" {
		return s.Path
	}
	return p.Path
}

// sessionView is a session with what the card shows about it. path is the
// checkout it was spawned in, which groups it; shown is where its shell is now,
// and git describes shown.
type sessionView struct {
	backend.Session
	// under is the bot a row hangs from in its block when no row is its mother.
	under     string
	projectID string
	path      string
	shown     string
	host      string
	status    string
	unread    bool          // a done turn nobody has read
	turn      statusTurn    // the last status change, which the ring plays
	age       time.Duration // how long status has lasted, while aged
	aged      bool          // status has a clock (busy, compacting, waiting)
	idle      time.Duration // how long the last turn has been over, while idled
	idled     bool          // the last turn ended in this window and nothing runs since
	agent     string        // provider CLI live in the PTY, "" for none
	sandbox   sandboxEvent
	browser   bool         // a browser of this session runs
	web       webView      // what that browser shows, and where
	seatPages []seatPage   // the browsers of its seats and routines, which have no card
	relay     sessionRelay // Direction "" for none
	// background is that its agent has work running in the background.
	background bool
	awaiting   []string    // the sessions its turn is blocked on, in one of lich's waits
	reason     string      // what a waiting session is blocked on, "" for unsaid
	tool       sessionTool // what its turn is running, Name "" for nothing
	acted      bool        // its turn has run a step that is not reading
	git        backend.DiffStats
	base       *backend.BaseStatus // nil without a base to stand against
	// pr is the session's pull request in any state, nil for none: its newest
	// hand link (prLink), else its shown path's branch's unless unlinked.
	// prOthers are the rest, branchPR the branch's whatever was unlinked.
	pr       *backend.PullRequest
	prLink   *backend.SessionPullRequest
	prOthers []*backend.PullRequest
	branchPR *backend.PullRequest
	forge    string // the shown path's forge, "" while it is read
	// closesMerged is that its pull request merged and its worktree can go
	// with it, and pastMerge that the person wrote on after that merge.
	closesMerged, pastMerge bool
	// profileName is the profile the session runs in, "" for Personal.
	profileName string
	// split is the id of the layout the session is a pane of, "" for none.
	split string
	// guest is a card drawn in a layout's own sidebar, outside its project's
	// folders: its menu files it nowhere.
	guest bool
	// running is the model the provider's transcript reports, "" for a
	// provider that reports none.
	running string
	// said reads the finished turn's closing words, nil for a session with no
	// turn done. It takes m.mu: call it while drawing, never under the lock.
	said func() string
	// place is where the card sits in its block's tree, set when the block
	// lays its rows out.
	place treePlace
	// role is the session's role as a bot, "" for none, and paused whether its
	// routines are paused.
	role   string
	paused bool
	// look is the bot's character, quietAt when its latest quiet run ended.
	look    string
	quietAt time.Time
	// lastAt is a bot's last activity (api.Bot.LastAt), and ofBot that the row
	// is in the Bots list, where no folder files it.
	lastAt int64
	ofBot  bool
}

// botName is the session's name when it is a bot, "" otherwise.
func (sv *sessionView) botName() string {
	if sv.look == "" {
		return ""
	}
	return sv.Label
}

// pose is what a bot's look plays at now.
func (sv *sessionView) pose(now time.Time) botPose {
	return poseOf(sv.status, sv.age, sv.paused, sv.idle, sv.idled, sv.quietAt, now)
}

// viewOf is what s's card shows at now. Callers hold m.mu.
func (m *model) viewOf(p backend.Project, s backend.Session, now time.Time) sessionView {
	shown := m.shownPath(p, s)
	age, aged := m.status.age(s.ID, now)
	tool, _ := m.status.tool(s.ID)
	idle, idled := m.status.idle(s.ID, now)
	usage, _ := m.usage.get(s.ID)
	st, page := m.browsers.states[s.ID], m.pages[s.ID]
	web := webView{url: pageURL(st), title: pageTitle(st), headed: st.Headed, shown: page != nil, focused: page != nil && page.focused}
	branchPR := m.prs[shown].pr
	pr, prLink, prOthers := pickSessionPR(branchPR, m.prLinks[s.ID])
	split := ""
	if i := m.layouts.of(s.ID); i >= 0 {
		split = m.layouts.tabs[i].ID
	}
	bot, _ := m.bots.of(s.ID)
	var said func() string
	if m.status.status(s.ID) == statusDone {
		said = func() string { return m.lastWords(s.ID) }
	}
	sv := sessionView{
		said: said,
		role: bot.Role, paused: bot.PausedUntil > now.Unix(), look: bot.Look, lastAt: bot.LastAt, quietAt: m.bots.quietAt(s.ID),
		Session: s, projectID: p.ID, path: sessionPath(p, s), shown: shown, host: m.cwd[s.ID].Host, web: web,
		status: m.status.status(s.ID), unread: m.status.unread(s.ID), turn: m.status.turn(s.ID), age: age, aged: aged, idle: idle, idled: idled,
		agent: m.agent[s.ID], sandbox: m.sandbox[s.ID], git: m.git[shown],
		base: m.base[shown], pr: pr, prLink: prLink, prOthers: prOthers, branchPR: branchPR, forge: m.forges.peek(shown),
		relay: m.relay[s.ID], background: m.background[s.ID], awaiting: m.awaiting[s.ID], reason: m.status.reason(s.ID), tool: tool, acted: m.status.acted(s.ID), browser: m.browsers.states[s.ID].Open,
		profileName: m.profileNameOf(s.Kind, s.Profile),
		split:       split, running: usage.Model,
	}
	sv.closesMerged = m.canCloseMerged(p, &sv)
	sv.pastMerge = sv.closesMerged && m.pastMerges[s.ID] == sv.pr.URL
	return sv
}

// branchSessions are the shown project's sessions by the branch each is on, the
// first one for a branch several share.
func (m *model) branchSessions(now time.Time) map[string]sessionView {
	m.mu.Lock()
	defer m.mu.Unlock()
	p := m.shownProject()
	if p == nil {
		return nil
	}
	out := make(map[string]sessionView, len(p.Sessions))
	for _, s := range p.Sessions {
		v := m.viewOf(*p, s, now)
		if _, taken := out[v.git.Branch]; v.git.Branch != "" && !taken {
			out[v.git.Branch] = v
		}
	}
	return out
}

// sessionIn is the shown project's first session working in path.
func (m *model) sessionIn(path string, now time.Time) (sessionView, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	p := m.shownProject()
	if p == nil {
		return sessionView{}, false
	}
	for _, s := range p.Sessions {
		if v := m.viewOf(*p, s, now); v.shown == path {
			return v, true
		}
	}
	return sessionView{}, false
}

// gitStatus is path's last branch and changes, false while git has not
// answered for it or it is not a checkout.
func (m *model) gitStatus(path string) (backend.DiffStats, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	g, ok := m.git[path]
	return g, ok
}

// setConversation records the provider conversation session id runs, which
// its exit offers back.
func (m *model) setConversation(id, providerSessionID string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if p, i := m.sessionAt(id); p != nil {
		p.Sessions[i].ProviderSessionID = providerSessionID
	}
}

// sessionViewOf is what session id's card shows now, false once it left
// the open sessions.
func (m *model) sessionViewOf(id string) (sessionView, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.sessionViewLocked(id)
}

// authorView is how the thread draws member id: its session, with its bot's
// look where the chat is closed.
func (m *model) authorView(id string) sessionView {
	m.mu.Lock()
	defer m.mu.Unlock()
	sv, ok := m.sessionViewLocked(id)
	if !ok {
		bot, _ := m.bots.of(id)
		sv.look = bot.Look
	}
	return sv
}

func (m *model) sessionViewLocked(id string) (sessionView, bool) {
	p, i := m.sessionAt(id)
	if p == nil {
		return sessionView{}, false
	}
	return m.viewOf(*p, p.Sessions[i], time.Now()), true
}

func (m *model) activeSession() (sessionView, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	p := m.shownProject()
	if p == nil {
		return sessionView{}, false
	}
	i := slices.IndexFunc(p.Sessions, func(s backend.Session) bool { return s.ID == m.active })
	if i < 0 {
		return sessionView{}, false
	}
	return m.viewOf(*p, p.Sessions[i], time.Now()), true
}

// shownSession is the id of the session whose card is on screen, "" for none:
// activeSession's answer without building its view, cheap enough per frame.
func (m *model) shownSession() string {
	m.mu.Lock()
	defer m.mu.Unlock()
	p := m.shownProject()
	if p == nil || !slices.ContainsFunc(p.Sessions, func(s backend.Session) bool { return s.ID == m.active }) {
		return ""
	}
	return m.active
}

// setActive puts a session of the active project on screen, and records it
// as the session that project shows when it is put back on screen.
//
// Leaving a card reads its turn, so one that finished while it was on screen
// does not stay news; arriving reads the new one while the window has focus.
func (m *model) setActive(ctx context.Context, id string) {
	m.mu.Lock()
	refocused := m.routeLocked(id)
	left := m.active
	m.active = id
	m.servicesOn, m.editorOn = false, ""
	if p := m.shownProject(); p != nil {
		p.ActiveSessionID = id
	}
	readLeft := left != id && m.status.markSeen(left)
	readNew := m.focused && m.status.markSeen(id)
	shown := ""
	if p, i := m.sessionAt(id); p != nil {
		shown = m.shownPath(*p, p.Sessions[i])
	}
	m.mu.Unlock()
	if shown != "" {
		go m.refreshPath(ctx, shown)
	}
	if refocused {
		m.saveLayouts()
	}
	if readLeft {
		m.markRead(ctx, left)
	}
	if readNew {
		m.markRead(ctx, id)
	}
}

// project returns the active project.
func (m *model) project() (backend.Project, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	p := m.shownProject()
	if p == nil {
		return backend.Project{}, false
	}
	return *p, true
}

// closeSession drops a session from its project and, when it was on screen,
// puts its neighbor there: the session that fills its slot, else the one before
// it. It returns the project and the session now active, and false when no open
// session has that id.
func (m *model) closeSession(id string) (projectID, active string, ok bool) {
	defer m.settleCutNotice()
	m.mu.Lock()
	defer m.mu.Unlock()
	p, i := m.sessionAt(id)
	if p == nil {
		return "", "", false
	}
	owners := m.botOwners(p.Sessions)
	p.Sessions = slices.Delete(p.Sessions, i, i+1)
	if left, took := m.layouts.take(id); took {
		m.saveLayoutsLocked()
		if m.active == id && m.refocusLayoutLocked() {
			return p.ID, m.active, true
		}
		if lp, _ := m.sessionAt(left); m.active == id && lp != nil {
			m.active, m.activeProject = left, lp.ID
			return lp.ID, left, true
		}
	}
	if m.active == id {
		m.active = m.neighborLocked(p.Sessions, i, id, owners)
		p.ActiveSessionID = m.active
		m.aloneLocked()
	}
	return p.ID, m.active, true
}

// sessionAt finds the project holding a session and its slot there. Callers
// hold m.mu.
// sessionCalled is the open session target names as a lich tool takes it:
// its id, or its label in project projectID; false for none or for a label
// two of the project's sessions share.
func (m *model) sessionCalled(projectID, target string) (id, label string, ok bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if p, i := m.sessionAt(target); p != nil {
		return target, p.Sessions[i].Label, true
	}
	for _, p := range m.projects {
		if p.ID != projectID {
			continue
		}
		for _, s := range p.Sessions {
			if s.Label != target {
				continue
			}
			if ok {
				return "", "", false
			}
			id, label, ok = s.ID, s.Label, true
		}
	}
	return id, label, ok
}

func (m *model) sessionAt(id string) (*backend.Project, int) {
	for pi := range m.projects {
		if i := slices.IndexFunc(m.projects[pi].Sessions, func(s backend.Session) bool { return s.ID == id }); i >= 0 {
			return &m.projects[pi], i
		}
	}
	return nil, -1
}

// checkoutLabel titles a group with the project folder for the root checkout
// (an empty path), else with the name the worktree was made with, read past
// <worktrees-root>/<projectID>/ because a branch name may hold a slash. A
// checkout outside that root keeps its last segment.
func checkoutLabel(path, projectPath, projectID string) string {
	if path == "" {
		return baseName(projectPath)
	}
	// git spells a Windows checkout with forward slashes, lich with backslashes.
	unix := strings.ReplaceAll(path, `\`, "/")
	root := "/" + projectID + "/"
	// The first match: a worktree may itself be named after the project id.
	_, after, ok := strings.Cut(unix, root)
	if !ok {
		return baseName(path)
	}
	return after
}

// baseName is the last segment under either separator, ignoring a trailing
// one.
func baseName(path string) string {
	segments := strings.FieldsFunc(path, func(r rune) bool { return r == '/' || r == '\\' })
	if len(segments) == 0 {
		return ""
	}
	return segments[len(segments)-1]
}

// unreadSessions is every session the workspace database says came back with
// a finished turn nobody read.
func unreadSessions(ps []backend.Project) []string {
	var ids []string
	for _, p := range ps {
		for _, s := range p.Sessions {
			if s.Unread {
				ids = append(ids, s.ID)
			}
		}
	}
	return ids
}

// checkoutPath is the path a session stores; one in the project's own
// directory stores none of its own.
func checkoutPath(dir, projectPath string) string {
	if dir == projectPath {
		return ""
	}
	return dir
}

// normalizeCheckouts stores a session in the project's own directory with no
// path, as checkoutPath does at creation. Native builds before that fix
// wrote the project's path instead, which split the root block in two.
func normalizeCheckouts(ps []backend.Project) {
	for pi := range ps {
		for si := range ps[pi].Sessions {
			s := &ps[pi].Sessions[si]
			s.Path = checkoutPath(s.Path, ps[pi].Path)
		}
	}
}

// sessionOpened says a session was just opened and set active off the frame:
// the window's next frame shows it, taking away what covers the stage.
func (m *model) sessionOpened() {
	m.mu.Lock()
	m.opened = true
	m.mu.Unlock()
	m.invalidate()
}

// takeOpened reports a session opened since the last frame asked, once.
func (m *model) takeOpened() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	opened := m.opened
	m.opened = false
	return opened
}
