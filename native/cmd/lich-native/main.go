// lich-native is lich's window, a Gio app driven by the lich backend over its
// loopback contract (docs/native-window.md).
package main

import (
	"cmp"
	"context"
	"crypto/rand"
	"flag"
	"fmt"
	"image"
	"image/color"
	"log"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"gioui.org/app"
	"gioui.org/font"
	"gioui.org/font/gofont"
	"gioui.org/io/event"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget/material"

	"github.com/lichdotdev/godemirror"
	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/fonts"
	"github.com/lichdotdev/lich/native/gioterm"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/internal/framelog"
	"github.com/lichdotdev/lich/native/internal/shot"
	"github.com/lichdotdev/lich/native/internal/webview"
	"github.com/lichdotdev/lich/native/ui"
)

var (
	flagRuntime  = flag.String("runtime", "", "the backend's runtime file (runtime.json / runtime-dev.json); without it, LICH_PORT and LICH_TOKEN as `lich native` sets them")
	flagProject  = flag.String("project", "", "checkout to open when the backend has no project yet")
	flagRenderer = flag.String("renderer", gioterm.RenderRows, "terminal renderer: rows, atlas or paths")
	flagFont     = flag.String("font", fonts.SystemMono, "terminal and diff font family (fontconfig name) until Settings applies its own")
	flagSize     = flag.Float64("size", 13, "terminal font size in sp")
	flagShot     = flag.String("shot", "", "write a PNG of the frame drawn -shot-after into the run")
	flagAfter    = flag.Duration("shot-after", 3*time.Second, "when to take -shot")
	flagTab      = flag.String("tab", "terminal", "what opens at start beside the terminal: terminal (the dock on its stored tab), the dock on code or artifacts, git for Changes, or ext:<extension>/<surface> for an extension's dock or panel surface")
	flagWindow   = flag.String("window", "1400x900", "the window's size in dp, WxH, for -shot")
	flagDropHint = flag.Bool("drop-hint", false, "draw the file-drop hint over the terminal, or a chat's drag preview, as if a drag were over it, for -shot")
)

func main() {
	flag.Parse()
	tuneGC(os.Getenv)
	app.ID = windowClass(os.Getenv)
	if err := claimTaskbarIdentity(app.ID); err != nil {
		log.Printf("taskbar: the window groups apart from lich's shortcut: %v", err)
	}
	rt, err := backendRuntime()
	if err != nil {
		log.Fatal(err)
	}
	if addr := os.Getenv(pprofEnv); addr != "" {
		ln, err := pprofListener(addr)
		if err != nil {
			log.Fatal(err)
		}
		go servePprof(ln)
	}
	webview.PrepareWindow()
	go func() {
		width, height := windowSize(*flagWindow)
		w := new(app.Window)
		w.Option(app.Title("lich"), app.Size(width, height), app.Decorated(false), app.TrafficLights(topbarHeight))
		code := 0
		if err := run(w, rt); err != nil {
			log.Print(err)
			code = 1
		}
		os.Exit(code)
	}()
	app.Main()
}

// windowClass is the Wayland app_id and X11 WM_CLASS. Gio's default, the
// binary's name, matches no .desktop entry, so the dock shows the window as an
// unknown app beside lich's own icon. build/linux/lich.desktop claims "lich",
// and the dev window keeps its own so compositor rules for the daily driver
// never capture it.
func windowClass(getenv func(string) string) string {
	if getenv("LICH_DEV") != "" {
		return "lichdev"
	}
	return "lich"
}

type window struct {
	// dropMotion grows in the label of the zone a carried pane would land
	// in; dropKey is the zone it shows.
	dropMotion panelMotion
	dropKey    string
	// hooksOnChat is the session whose /hooks panel opens once its chat is
	// drawn (reviewHooks).
	hooksOnChat string
	ctx         context.Context
	client      *backend.Client
	backdrops   backdrops
	pictures    pictures
	// covers are where the window's floating layers draw over everything in
	// the frame being laid out, in the window's pixels (coverPages).
	covers []image.Rectangle
	// browserWindow is the X window the backend was last told of.
	browserWindow uint64
	// uiFonts is what the interface's shaper was last built from.
	uiFonts *interfaceFonts
	model   *model
	// reconnect paces the tries after a drop (stayAttached).
	reconnect backoff
	// serverSync keeps two syncServers from overlapping.
	serverSync sync.Mutex
	// servers is the screens of the remote servers (servers_ui.go).
	servers serversUI
	terms   *terminals
	review  *reviewPanel
	// comments is the review batch every surface shares.
	comments commentStore
	// vim is the Neovim the editors run in while Settings › Editor › Vim
	// is on, started at the first key.
	vim *vimHost
	// lsp runs the editors' language servers while Vim is off.
	lsp         *lspHost
	editors     stageEditors
	commentEdit commentEditDialog
	dock        *dock
	git         *gitPanel
	sidebar     *sidebar
	// console is what a service's console keeps between frames, and
	// services the rest of the Services screen.
	console  serviceConsole
	services servicesScreen
	channels channelsScreen
	newBot   botDialog
	former   formerLine
	footer   *footer
	topbar   *topbar
	// settings is the Settings screen, drawn over the stage while open.
	settings *settingsScreen
	gate     *spawnGate
	resume   resumeDialog
	chats    chatScreens
	// viewer is the screen a chat's picture or file card opens.
	viewer  pictureScreen
	th      *material.Theme
	theme   *ui.Theme
	root    ui.Root
	toaster ui.Toaster
	// toastFloor is how high off the window's bottom the toasts stand a
	// gutter over this frame: the stage's foot, or the balloons' top;
	// toastRight is the right balloon's right edge they end at, 0 for the
	// window's.
	toastFloor, toastRight int
	// caption is where the topbar draws the window's buttons, swapped whole
	// when the desktop's layout changes; chrome what the window manager last
	// said about the window.
	caption atomic.Pointer[captionLayout]
	chrome  windowChrome
	// shown is what the backend was told is on screen.
	shown shownReport
	// shortcuts is the keyboard shortcuts overlay.
	shortcuts shortcutsOverlay
	// palette is the command palette.
	palette *commandPalette
	// worktree is the new-worktree-session dialog.
	worktree *worktreeDialog
	// pulls is the Pulls screen, drawn over the stage while open.
	pulls *pullsScreen
	// usageView is the Usage screen, drawn over the stage while open.
	usageView *usageScreen
	// extension is an extension's surface, drawn over the stage while open,
	// and extOutbox what the window sends extensions, in order.
	extension *extensionScreen
	// extPanel is an extension's panel surface at the stage's foot.
	extPanel  *extensionPanel
	extOutbox *extensionOutbox
	// extLanguage tells extensions the interface language.
	extLanguage extensionLanguage
	// extUpdates offers the extensions' newer releases.
	extUpdates extensionUpdateGate
	// closeWorktree is the closed toast's question before removing a worktree.
	closeWorktree closeWorktreeConfirm
	// closeAllConfirm is Close all sessions' question when a turn is in flight.
	closeAllConfirm closeAllConfirm
	// homeOpen is Open folder on the screen with no project open.
	homeOpen  ui.Clickable
	noProject noProjectScreen
	// uncover is a request, from any goroutine, to uncover the stage at the
	// next frame: the screens that cover it are the frame's alone to touch.
	uncover atomic.Bool
	offers  browserOffers
	// codeAsk is a request, from another goroutine, the frame carries out; a
	// later one replaces it.
	codeAsk  atomic.Pointer[func()]
	codeMenu codeMenu
	linkMenu linkMenu
	// start is the screen of a project with no session.
	start    startScreen
	emptyBot ui.Clickable // the empty Bots list's New bot
	// exitFocus is the card that had focus last frame, and exitRaised the
	// cards whose exit toast is up, under exitMu: syncExitToasts reads both.
	exitFocus  string
	exitMu     sync.Mutex
	exitRaised map[string]bool
	code       godemirror.Theme
	// appearance is the theme state the frame repaints from.
	appearance *appearance
	// zoom scales everything but the terminals, which keep their own size.
	zoom float64
	// browserZoom scales the pages of the page panes on top of zoom: a small
	// screen fits more of a page without shrinking the rest of the window.
	browserZoom float64
	// reduceMotion is the Reduce motion setting, "" before it is read.
	reduceMotion string
	// chatWidth is the chat width setting, "" before it is read.
	chatWidth string
	// chatVerbs is the working words setting, "" for the language's own.
	chatVerbs string
	// backdropStyle is the backdrop setting, "" before it is read, and
	// grainStrength how much of Grain's band shows behind a session's text.
	backdropStyle string
	grainStrength float32
	win           *app.Window
	closer        closePrompt
	// notifier is the desktop channel; optIn its one-time question.
	notifier    *notifier
	optIn       notifyOptIn
	gitMissing  gitMissing
	usage       usageDialog
	welcome     welcome
	tour        windowTour
	appUpdate   appUpdateGate
	themeUpdate themeUpdateGate
	drop        terminalDrop
	// islandAt is the island's top-left in window pixels, where body put it.
	islandAt image.Point
	// termWidth is the width the session's terminal was last laid out at
	// while no slide moved the stage's edge.
	termWidth int
	// layoutStage is the panes' state while a layout is on screen.
	layoutStage layoutStage
	// notesBar is the notes bar's state every page pane shares
	// (browser_notes_dock.go).
	notesBar notesBarPrefs
	// browserPanes are the page panes' widgets, by session (browser_pane.go).
	browserPanes map[string]*browserPaneUI
	// browserView is the window's size as the backend last heard it, the size
	// a page no pane shows lays out at, sent in order through browserViews.
	browserView api.BrowserDefaultViewOptions
	// newTabLook is what syncNewTabPage last sent.
	newTabLook   api.BrowserNewTabPageOptions
	browserViews *browserQueue
	// hotkeyLanguage is the language the hotkeys' labels were last put in.
	hotkeyLanguage i18n.Locale
	// fontsLanguage is the language the interface's CJK faces were last
	// picked for.
	fontsLanguage i18n.Locale
	// cjkAsked is set once the interface has had CJK to draw, and cjkSeen once
	// cjkFaces were read for it (noteOutsideFaces).
	cjkSeen  atomic.Bool
	cjkAsked atomic.Bool
	cjkFaces atomic.Pointer[[]font.FontFace]
	// emojiFetched is set once this run downloaded NotoColorEmoji (fetchEmojiFont).
	emojiFetched atomic.Bool
	// trayLanguage is the language the tray's words were last sent in, unset
	// until the tray is up.
	trayLanguage atomic.Value
}

// backendRuntime is the backend to talk to: the -runtime file when given,
// else the one a launching `lich native` put in the environment.
func backendRuntime() (backend.Runtime, error) {
	if *flagRuntime != "" {
		return backend.ReadRuntime(*flagRuntime)
	}
	return backend.RuntimeFromEnv(os.Getenv)
}

func run(w *app.Window, rt backend.Runtime) error {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	client := backend.New(rt)
	faces, err := gioterm.Faces(*flagFont)
	if err != nil {
		return err
	}
	sans, err := fonts.Faces()
	if err != nil {
		return err
	}
	th := material.NewTheme()
	th.Shaper = text.NewShaper(text.WithCollection(append(append(gofont.Collection(), sans...), faces...)))
	th.Fg, th.Bg = ui.Dark.Foreground, ui.Dark.Background

	beat := &ui.LoopBeat{}
	frameLog, err := openFrameLog(beat)
	if err != nil {
		return err
	}
	defer frameLog.Close()
	invalidate := frameLog.Invalidator(w.Invalidate)
	u := &window{
		ctx: ctx, client: client, reconnect: reconnectBackoff, th: th, win: w, zoom: defaultZoom, browserZoom: defaultZoom, browserViews: newBrowserQueue(),
		theme: &ui.Theme{Palette: ui.Dark, Shaper: th.Shaper, Sans: fonts.Sans, Mono: faces[0].Font.Typeface, Surface: ui.Dark.Canvas, Beat: beat, Overlays: &ui.OverlayCount{}},
		model: newModel(client, invalidate),
		terms: &terminals{client: client, invalidate: invalidate, beat: beat, renderer: *flagRenderer, family: *flagFont,
			size: unit.Sp(*flagSize), byID: map[string]*termView{}, invalidateEcho: frameLog.Tagged(w.Invalidate, causeEcho)},
	}
	u.root.Theme = u.theme
	u.appearance = &appearance{ctx: ctx, client: client, invalidate: invalidate}
	u.grainStrength, u.pictures.invalidate = backdropOpacity, invalidate
	caption := platformCaption()
	u.caption.Store(&caption)
	go followCaption(ctx, func(l captionLayout) {
		u.caption.Store(&l)
		invalidate()
	})
	u.toaster.Invalidate = invalidate
	u.terms.toaster = &u.toaster
	u.chats.readImage = clipboardImage
	u.terms.profileGone = u.profileGone
	u.sidebar = newSidebar(&u.root)
	u.sidebar.tour = &u.tour.Tour
	u.console = newServiceConsole()
	u.services = newServicesScreen()
	u.channels = newChannelsScreen()
	u.palette = newCommandPalette(invalidate)
	u.worktree = newWorktreeDialog(client, u.model.forges, &u.root, invalidate)
	u.pulls = newPullsScreen(newPullsStore(ctx, client, u.model.forges, invalidate), &u.root)
	u.pulls.sessionsIn = func(projectID, path string) []string {
		ids, _, _ := u.model.sessionsAt(projectID, path)
		return ids
	}
	u.pulls.sessionLabel = u.model.sessionLabel
	u.usageView = newUsageScreen(&u.root, ctx, client.UsageReport, invalidate)
	u.pulls.threadState = u.model.threadFixes.state
	u.pulls.onAccount = u.model.accountChanged
	u.pulls.tour = &u.tour.Tour
	u.extOutbox = newExtensionOutbox()
	u.extension = newExtensionScreen(&u.model.extensions, &u.root, u.extOutbox.send)
	u.extPanel = newExtensionPanel(&u.root, u.extension)
	u.model.extensionMessage = u.extensionMessage
	u.extLanguage.send = u.extOutbox.send
	u.model.extensionStarted = func(id string) {
		u.extLanguage.started(id)
		u.extension.started(id)
	}
	u.model.extensionUpdate = func(string) { go u.offerExtensionUpdates() }
	u.model.prChanged = u.prChanged
	u.model.worktreesChanged = u.worktreesChanged
	u.model.themeSelection = u.appearance.applySelection
	u.model.themeUpdates = u.themeUpdatesChanged
	u.model.exited = u.sessionExited
	u.model.toTerminal, u.model.toChat = u.leaveChat, u.enterChat
	u.model.serviceReveal = u.revealService
	u.model.duplicate = u.warnDuplicate
	u.model.profileOffer = u.offerProfile
	u.model.browserOpened = u.offerBrowser
	u.model.browserIdle = u.askIdleBrowser
	u.model.browserDownloaded = u.tellDownload
	u.model.showCode = u.tellShowCode
	u.terms.followCode = u.followCodeRef
	u.terms.imageKey = u.serverImageKey
	u.model.pluginProblem = u.showPluginProblem
	go u.checkPluginProblem()
	u.model.appUpdateProgress = u.updateProgressed
	u.palette.closed = u.model.closed
	u.topbar = newTopbar(&u.root)
	u.topbar.bell.said = u.model.lastWords
	u.topbar.tour = &u.tour.Tour
	u.topbar.open.closed = u.model.closed
	u.topbar.open.remotes = &u.model.remotes
	notes := newDesktopNotes(ctx, backendNotes{ctx: ctx, client: client}, func(projectID, id, token string) {
		u.focusSession(projectID, id)
		w.Activate(token)
	}, func(id string) { u.notifier.closed(id) })
	sink := recapping{next: notes, said: func(id string) (string, error) { return u.model.finishedSaid(ctx, id) }}
	u.notifier = newNotifier(ctx, client, sink, invalidate)
	u.model.seen = u.notifier.seen
	attention := attentionToast{show: func(t ui.Toast) { u.toaster.Show(t) }, open: u.openSession}
	u.model.notify = func(r statusReport) {
		// Read as the turn finishes, so the bell and the tooltip open with it.
		if r.status == statusDone {
			u.model.lastWords(r.id)
		}
		u.notifier.report(r)
		attention.report(r)
	}
	u.model.withdrawStale = u.notifier.withdrawStale
	u.settings = newSettingsScreen(ctx, client, &u.root, invalidate)
	u.settings.notify = u.notifier
	u.settings.services.store = &u.model.services
	u.settings.library.store = &u.model.library
	u.settings.subagents.store = &u.model.subagentCards
	u.settings.worktrees = worktreesSettings{store: newWorktreesStore(ctx, client, u.model.forgeOf, invalidate), inUse: u.model.checkoutInUse, ask: u.closeWorktree.askPicked}
	u.settings.worktrees.fail = func(text string) { u.showToast(ui.Toast{Variant: ui.ToastError, Title: text}) }
	u.settings.services.home = u.model.homeProject
	u.settings.services.dirOf = u.model.projectDir
	u.settings.extensions.store = &u.model.extensions
	u.settings.extensions.catalog = u.model.catalog
	u.settings.browser.store, u.settings.browser.pages = &u.model.logins, u.model.loginPages
	u.settings.promptUpdate = u.promptAppUpdate
	u.footer = newFooter(ctx, client, &u.root, u.model.usage, u.model.quota, invalidate)
	u.footer.tour = &u.tour.Tour
	u.gate = &spawnGate{probe: routedProbe{client}, invalidate: invalidate, park: u.parkSession, notify: func(t ui.Toast) { u.toaster.Show(t) }}
	u.footer.toaster = &u.toaster
	comments, notify := &u.comments, func(t ui.Toast) { u.toaster.Show(t) }
	if u.review, err = newReviewPanel(client, &u.root, comments, *flagFont, unit.Sp(*flagSize), invalidate, notify); err != nil {
		return err
	}
	if u.pulls.view.files, err = newReviewPanel(client, &u.root, comments, *flagFont, unit.Sp(*flagSize), invalidate, notify); err != nil {
		return err
	}
	u.pulls.view.files.pr = &prFiles{ticks: map[string]*ui.Bool{}}
	u.editors = stageEditors{client: client, invalidate: invalidate, family: *flagFont, size: unit.Sp(*flagSize),
		dirty: func(checkout, path string, dirty bool) {
			u.model.markEditorDirty(checkout, path, dirty)
			u.model.invalidate()
		},
		saved: func(checkout string) { go u.model.checkoutWritten(u.ctx, checkout) },
		quit:  u.closeEditor, goTo: u.stageFile}
	code := newCodeTab(client, invalidate, comments, notify, func(checkout, rel string, line int) {
		u.openInEditor(checkout, rel, line, 0, agentNote{})
	})
	u.dock = newDock(code, u.newArtifactsTab(), u.extension)
	u.dock.bot = u.newBotTab()
	u.review.tour = &u.tour.Tour
	u.model.diffTouched = u.review.feed.touched
	u.model.editorTouched = u.editors.touched
	u.model.focusSession = u.focusSession
	u.model.reviewHooks = u.reviewHooks
	u.model.showToast, u.model.dismissToast = u.showToast, u.toaster.Dismiss
	u.model.raise = func() { w.Activate("") }
	u.model.leave = u.leave
	u.model.remotesChanged = func() { go u.syncServers() }
	u.review.wrote = func(checkout string) { u.model.checkoutWritten(u.ctx, checkout) }
	u.settings.applyEditor = u.takeEditorPref
	u.settings.editVimConfig = u.editVimConfig
	u.settings.serverRows = u.serverSettingsRows
	u.settings.serverHeader = func(th *ui.Theme) layout.Widget {
		return func(gtx C) D { return u.serverSettingsTitle(gtx, th) }
	}
	u.settings.vcs.pathOf, u.settings.vcs.onAccount = u.model.projectPath, u.model.accountChanged
	u.settings.vcs.gitLab = u.model.forges.gitLab
	u.bindSettingsMachines()
	u.settings.vcs.setup.openTerminal = u.openLoginTerminal
	u.model.loginProgress = u.settings.loginProgress
	u.model.projectClosed = u.projectClosed
	u.settings.theme = newThemePicker(ctx, client, u.appearance, &u.toaster, &u.root)
	u.settings.theme.catalog = u.model.themeCatalog
	u.settings.bots.catalog, u.settings.bots.use = u.model.botCatalog, u.newBotFrom
	u.settings.bots.canUse = func() bool { _, ok := u.model.project(); return ok }
	u.footer.dock = u.dock
	u.git = newGitPanel(u.ctx, client, &u.root, invalidate, notify, *flagFont, unit.Sp(*flagSize))
	u.git.showPR = u.openPR
	u.git.openSession = u.focusSession
	u.git.wrote = u.review.wrote
	u.git.review, u.git.tour = u.review, &u.tour.Tour
	u.git.showReview = u.git.reveal
	u.footer.git = u.git
	u.footer.panel = u.extPanel
	u.footer.extensions = &u.model.extensions
	u.git.open = *flagTab == "git" || *flagTab == "review"
	u.footer.attachAt = u.attachAtPrompt
	u.footer.showDelegates = func(id string) { u.layoutStage.delegates = id }
	u.settings.footer = u.footer
	u.footer.customize = u.customizeFooter
	if err := u.connect(); err != nil {
		return err
	}
	if *flagToasts != "" {
		if err := u.raiseDemoToasts(*flagToasts); err != nil {
			return err
		}
	}
	started := time.Now()
	stalls := newStallWatch()
	go stalls.watch(ctx)
	var ops op.Ops
	for {
		stalls.waiting()
		event := w.Event()
		stalls.handling()
		switch e := event.(type) {
		case app.DestroyEvent:
			return e.Err
		case app.ConfigEvent:
			frameLog.Note(framelog.CauseConfig)
			u.configure(e.Config, invalidate)
		case app.ViewEvent:
			u.setBrowserWindow(webview.SetParent(e))
		case *app.ClosingEvent:
			u.onClosing(e)
		case app.DropEvent:
			frameLog.Note(framelog.CauseDrop)
			u.onDrag(e, invalidate)
		case app.FrameEvent:
			frame := frameLog.Begin(e.Size)
			gtx := app.NewContext(&ops, e)
			u.covers = u.covers[:0]
			u.terms.unzoomed = gtx.Metric
			gtx.Metric.PxPerDp *= float32(u.zoom)
			gtx.Metric.PxPerSp *= float32(u.zoom)
			u.syncBrowserView(gtx)
			u.syncNewTabPage()
			if err := u.layout(gtx); err != nil {
				return err
			}
			keyboardFromPages(gtx)
			u.reportShown()
			if *flagShot != "" {
				gtx.Execute(op.InvalidateCmd{At: started.Add(*flagAfter)})
				if time.Since(started) > *flagAfter {
					if err := shot.Write(*flagShot, e.Size, &ops); err != nil {
						return err
					}
					*flagShot = ""
				}
			}
			frame.HandOff()
			u.cutNativePages()
			e.Frame(gtx.Ops)
			u.placeNativePages(e.Source)
			frame.End()
			frames.Add(1)
		}
	}
}

// readLive reads the backend's state the window draws and /events keeps up
// to date, after /events attached: a change from then on lands on top.
func (u *window) readLive() error {
	if err := u.model.reload(u.ctx); err != nil {
		return err
	}
	u.readServers()
	if err := u.model.hydrateTurnStates(u.ctx); err != nil {
		return err
	}
	if err := u.model.services.load(u.ctx, u.client); err != nil {
		return err
	}
	if err := u.model.library.load(u.ctx, u.client); err != nil {
		log.Printf("load the library: %v", err)
	}
	if err := u.model.bots.load(u.ctx, u.client); err != nil {
		log.Printf("load the bots: %v", err)
	}
	if err := u.model.bots.reloadEnv(u.ctx, u.client); err != nil {
		log.Printf("load the bots' secrets: %v", err)
	}
	if err := u.model.channels.load(u.ctx, u.client); err != nil {
		log.Printf("load the channels: %v", err)
	}
	if err := u.model.vetoes.load(u.ctx, u.client); err != nil {
		log.Printf("load subagent vetoes: %v", err)
	}
	if err := u.model.subagentCards.load(u.ctx, u.client); err != nil {
		log.Printf("load subagent cards: %v", err)
	}
	if err := u.model.threadFixes.load(u.ctx, u.client); err != nil {
		return err
	}
	if err := u.model.loadBackgroundWork(u.ctx, u.client); err != nil {
		u.logErr("read the sessions working in the background", err)
	}
	if err := u.model.loadSessionPRs(u.ctx, u.client); err != nil {
		u.logErr("read the linked pull requests", err)
	}
	if err := u.model.deliveries.load(u.ctx, u.client); err != nil {
		u.logErr("read the channels' deliveries", err)
	}
	if err := u.model.artifacts.load(u.ctx, u.client); err != nil {
		u.logErr("read the session artifacts", err)
	}
	if err := u.model.chat.loadKinds(u.ctx, u.client); err != nil {
		u.logErr("read the chat providers", err)
	}
	if err := u.model.extensions.load(u.ctx, u.client); err != nil {
		u.logErr("read the extensions", err)
	}
	return nil
}

// connect opens the event and terminal sockets before loading state, so no
// change made in between is missed.
func (u *window) connect() error {
	s, err := u.dial()
	if err != nil {
		return err
	}
	if err := u.readLive(); err != nil {
		return err
	}
	u.openTabSurface()
	// The backend's first look for updates may have ended before this window
	// listened for its events.
	go u.offerExtensionUpdates()
	// A stored value this build cannot read starts the window with no
	// layouts and says so; the next split stores over it.
	if err := u.model.loadLayouts(u.ctx); err != nil {
		u.logErr("load layouts", err)
		u.toaster.Show(ui.Toast{Variant: ui.ToastError, Title: i18n.T("layouts.load.failed", i18n.Args{"error": backend.ErrorText(err)})})
	}
	if err := u.model.loadPages(u.ctx); err != nil {
		u.logErr("load the shown pages", err)
	}
	if err := u.model.hydrateBrowsers(u.ctx, u.client); err != nil {
		u.logErr("read the session browsers", err)
	}
	if _, ok := u.model.project(); !ok && *flagProject != "" {
		path, err := filepath.Abs(*flagProject)
		if err != nil {
			return err
		}
		if err := u.client.AddProject(u.ctx, "native", filepath.Base(path), path); err != nil {
			return err
		}
		if err := u.model.reload(u.ctx); err != nil {
			return err
		}
		u.model.setActiveProject("native")
	}
	if err := u.appearance.load(); err != nil {
		return err
	}
	u.takeTheme()
	if err := u.loadSidebar(); err != nil {
		return err
	}
	if u.extPanel.heights, err = loadPanelHeights(u.ctx, u.client); err != nil {
		return err
	}
	if err = u.git.loadColumns(u.ctx, u.client); err != nil {
		return err
	}
	if u.dock.widthRem, err = loadDockWidth(u.ctx, u.client); err != nil {
		return err
	}
	if u.dock.collapsed, err = loadDockCollapsed(u.ctx, u.client); err != nil {
		return err
	}
	tab, err := loadDockTab(u.ctx, u.client)
	if err != nil {
		return err
	}
	if t, ok := map[string]dockTab{"code": dockCode, "artifacts": dockArtifacts}[*flagTab]; ok {
		tab = t
	}
	u.dock.restore(tab)
	if u.pulls.view.tree.widthRem, err = loadTreeWidth(u.ctx, u.client); err != nil {
		return err
	}
	if u.notesBar.folded, err = loadNotesFolded(u.ctx, u.client); err != nil {
		return err
	}
	if err := u.loadSettings(); err != nil {
		return err
	}
	if err := u.loadAppearance(); err != nil {
		return err
	}
	if err := u.loadLanguages(); err != nil {
		return err
	}
	if u.notifier.prefs, err = loadNotifyPrefs(u.ctx, u.client); err != nil {
		return err
	}
	u.notifier.asking = *flagNotifyOptIn
	if *flagSettings != "" {
		u.settings.openPage(parseSettingsSection(*flagSettings), settingsPageOf(*flagSettings))
		tabs, _ := u.model.projectTabs()
		u.settings.show(*flagSettingsScope, settingsProjectsOf(tabs))
		u.settings.providers.open = *flagSettingsProvider
		u.settings.providers.adding, u.settings.providers.addingSet = *flagSettingsAdd, *flagSettingsAdd
		if *flagSettingsThemes {
			u.settings.openSection(sectionThemes)
		}
		u.settings.updates.patch.open = *flagPatchNotes
		u.settings.nav.query.SetText(*flagSettingsQuery)
		u.catalogShot()
		if *flagProfileDialog != "" {
			if err := u.settings.showProfileDialog(*flagProfileDialog); err != nil {
				return err
			}
		}
	}
	if *flagProfileUsage != "" {
		if err := u.model.profiles.seedProfilePlans(*flagProfileUsage); err != nil {
			return err
		}
	}
	u.shortcuts.open = *flagShortcuts
	u.servicesShot()
	u.botsShot()
	if err := u.serversShot(); err != nil {
		return err
	}
	if err := u.installsShot(); err != nil {
		return err
	}
	u.linkPRShot()
	if err := u.welcomeShot(*flagWelcomeShot); err != nil {
		return err
	}
	u.paletteShot()
	u.worktreeShot()
	u.pullsShot()
	if err := u.usageShot(); err != nil {
		return err
	}
	u.extensionShot()
	if *flagCustomizeFooter {
		u.customizeFooter()
	}
	if *flagThemePicker != "" {
		if err := u.showThemePicker(*flagThemePicker); err != nil {
			return err
		}
	}
	if err := u.themesShot(); err != nil {
		return err
	}
	if err := u.footer.start(); err != nil {
		return err
	}
	if err := u.startRail(); err != nil {
		return err
	}
	go u.stayAttached(s)
	go u.browserViews.run(u.ctx, func(err error) { log.Printf("browser default view: %v", err) })
	go u.extOutbox.run(u.ctx, u.client.SendExtension, func(err error) { log.Printf("send to an extension: %v", err) })
	go u.loadProfiles()
	go u.fetchEmojiFont()
	go u.model.pollGit(u.ctx)
	go u.warnUncleanExit()
	go u.attachTray()
	u.gitMissing.missing.Store(*flagGitMissing)
	if !*flagGitMissing {
		go u.checkGit(false)
	}
	go u.settings.startupPatchNotes()
	go u.pollAppUpdate()
	go u.promptThemeUpdates()
	return nil
}

// configure takes what the window manager last said about the window.
func (u *window) configure(cfg app.Config, invalidate func()) {
	u.chrome = chromeOf(cfg)
	switch was := u.model.isFocused(); {
	case cfg.Focused && !was:
		u.editors.recheckAll()
	case !cfg.Focused && was:
		u.editors.flushAll()
	}
	u.model.setFocused(u.ctx, cfg.Focused)
	u.pulls.setFocused(cfg.Focused)
	u.toaster.SetHidden(!cfg.Focused)
	if !cfg.Focused {
		u.theme.Overlays.ReleaseEscape()
	}
	if still := !cfg.Focused; still != u.theme.Still {
		u.theme.Still = still
		invalidate()
	}
}

func (u *window) layout(gtx C) error {
	u.followLanguage()
	u.extLanguage.follow(u.model.extensions.all())
	u.takeTheme()
	u.takeMotion()
	u.takeUncover()
	u.takeCodeAsk()
	u.takeBrowserOffers()
	u.extension.writeClipboard(gtx)
	u.leaveNews()
	paint.Fill(gtx.Ops, u.theme.Canvas)
	u.backdrops.sweep(gtx.Now)
	u.pictures.sweep(gtx.Now)
	if u.model.connectionLost() {
		u.lostNotice(gtx)
		return nil
	}
	if u.model.detached() {
		u.reconnectingNotice(gtx)
		return nil
	}
	if *flagCardMenu != "" {
		u.openShotMenu()
	}
	if *flagEditorFiles != "" {
		u.openShotFiles()
	}
	fired := u.pollHotkeys(gtx)
	u.topbar.arrange.keys(gtx)
	u.readDragPointer(gtx)
	pointerArea := clip.Rect{Max: gtx.Constraints.Max}.Push(gtx.Ops)
	event.Op(gtx.Ops, &u.layoutStage.pointer.tag)
	var act, peekAct, usageAct sidebarAction
	var top topbarAction
	var contentErr error
	if u.model.takeOpened() {
		u.uncoverStage()
	}
	u.followPulls()
	v := u.stageView(gtx.Now)
	u.extension.follow(activeContext(v))
	u.frameTour(gtx)
	content := func(gtx C) D {
		u.layoutCodeMenu(gtx)
		defer u.layoutLinkMenu(gtx)
		filed := u.sidebar.layoutFolderDialog(gtx, u.theme, u.model.projectFolders())
		u.settings.layoutServiceDialog(gtx, u.theme)
		defer func() {
			if filed.ids != nil {
				act.file = filed
			}
		}()
		closed := u.topbar.layoutConfirm(gtx, u.theme)
		u.resume.layout(u.ctx, gtx, u.theme, u.gate, u.model)
		u.shortcuts.layout(gtx, u.theme, u.settings.hotkeys.current())
		u.layoutPalette(gtx, u.theme)
		u.layoutWorktreeDialog(gtx, u.theme)
		u.layoutServers(gtx, u.theme)
		u.sidebar.schedule.layout(u.ctx, gtx, u.theme, u.client, u.showToast)
		u.layoutChannelDialog(gtx, u.theme)
		u.layoutBotDialog(gtx, u.theme)
		if b := u.dock.bot; b != nil {
			b.runtime.settle()
			b.formRuntime.settle()
		}
		u.sidebar.linkPR.layout(u.ctx, gtx, u.theme, &u.root, u.client, u.model.invalidate)
		u.layoutRemoveConfirm(gtx, u.theme)
		u.layoutCloseWorktreeConfirm(gtx, u.theme)
		u.layoutCloseAllConfirm(gtx, u.theme)
		u.layoutSubmitDialog(gtx, u.theme)
		u.layoutMergeDialog(gtx, u.theme)
		u.layoutDeleteCommentDialog(gtx, u.theme)
		u.editors.follow(u.model.editorFileShown())
		u.editors.leaveComments(gtx)
		u.editors.layoutAsk(gtx, u.theme, &u.root)
		u.review.layoutDialogs(gtx, u.theme)
		u.git.layoutDialogs(gtx, u.theme)
		u.comments.settle()
		u.commentEdit.layout(gtx, u.theme, &u.comments)
		u.settings.layoutThemesDialogs(gtx, u.theme)
		u.settings.layoutExtensionDialogs(gtx, u.theme)
		u.settings.layoutLoginsDialog(gtx, u.theme)
		u.settings.layoutFontReplication(gtx, u.theme)
		u.layoutWelcome(gtx, u.theme)
		u.settings.layoutSandboxDialog(gtx, u.theme)
		u.settings.layoutProviderDialog(gtx, u.theme)
		u.settings.layoutProfileDialogs(gtx, u.theme)
		u.settings.layoutPatchNotesDialog(gtx, u.theme)
		u.settings.layoutHanFontDialog(gtx, u.theme)
		u.layoutClosePrompt(gtx, u.theme)
		u.layoutNotifyOptIn(gtx, u.theme)
		u.layoutGitMissing(gtx, u.theme)
		u.layoutMoveConfirm(gtx, u.theme)
		usageAct = u.layoutUsageDialog(gtx, u.theme)
		var edge int
		edge, act, contentErr = u.body(gtx, v)
		peekAct = u.sidebar.peekLayout(gtx, u.theme, u.model, sidebarActive(v), image.Pt(gtx.Dp(appRailWidth+gutter), gtx.Dp(topbarHeight)))
		frame := u.topbarFrame(gtx, v, edge)
		top = u.topbar.layout(gtx, u.theme, frame)
		u.topbar.rail(gtx, u.theme, frame, &top)
		u.watchRailLists(gtx)
		u.drawCarried(gtx)
		top.close = closed
		u.settings.layoutThemeTrial(gtx, u.theme)
		u.layoutToasts(gtx)
		return D{Size: gtx.Constraints.Max}
	}
	u.tour.Motion = tourMotionNow()
	u.root.Layout(gtx, func(gtx C) D { return u.tour.Layout(gtx, content) })
	u.dock.bot.endFrame()
	u.theme.Overlays.Settle(gtx)
	u.settings.worktrees.store.follow(u.settings.worktreeProjects())
	u.extension.settle()
	pointerArea.Pop()
	u.endStrandedDrag(gtx)
	u.apply(act)
	u.apply(peekAct)
	u.apply(usageAct)
	u.chats.settleQuota()
	u.applyTopbar(top)
	u.applyLayoutStage()
	u.settleBrowserPanes()
	u.runHotkeys(gtx, fired)
	return contentErr
}

// stageView is what the frame shows under the strip, read once before
// layout so the strip and the stage agree.
type stageView struct {
	active    sessionView
	hasActive bool
	// home is no project on screen at all, and noProject that or Home with
	// no session in it: the stage then offers to open a project.
	home      bool
	noProject bool
	in        footerInput
	tabs      []projectTab
	project   string // the active tab's project
	// strip is the topbar's tabs, the projects then the layouts, and
	// stripActive the one on screen.
	strip       []projectTab
	stripActive string
	// layout is the layout on screen when hasLayout, with each pane's
	// session.
	layout    layoutTab
	hasLayout bool
	// hasConsole is whether the Services screen is on the stage in place of
	// the active session, and console the service it shows, when hasService.
	hasConsole bool
	// channel is whether what covers the session is a channel, not Services.
	channel    bool
	console    backend.Service
	hasService bool
	// editor is the checkout whose stage editor is on screen in place of the
	// active session, when hasEditor.
	editor    string
	hasEditor bool
	panes     map[string]sessionView
	// projectNames are the projects' names by id, set only when the layout's
	// panes come from more than one: their headers then name the project.
	projectNames map[string]string
}

func (u *window) stageView(now time.Time) stageView {
	_, shown := u.model.project()
	v := stageView{in: u.footer.input(u.model, now), home: !shown}
	v.active, v.hasActive = u.model.activeSession()
	v.tabs, v.project = u.model.projectTabs()
	v.strip, v.stripActive = u.model.stripTabs()
	v.layout, v.hasLayout = u.model.shownLayoutTab()
	if u.model.projectScreenShown() && shown {
		v.hasConsole, v.hasLayout = true, false
		v.channel = u.model.channelsShown()
		v.console, v.hasService = u.model.services.byID(u.model.consoleShown())
	}
	if c := u.model.editorShown(); c != "" && shown && !v.hasConsole {
		v.editor, v.hasEditor = c, true
		v.hasLayout = false
	}
	v.noProject = v.home || !v.hasActive && !v.hasConsole && !v.hasEditor && u.model.homeEmpty()
	if v.hasLayout {
		v.panes = u.model.viewsOf(v.layout.sessions(), now)
		if mixedProjects(v.panes) {
			v.projectNames, _ = u.model.projectNamesAndPaths()
		}
	}
	return v
}

// body lays the sidebar and the stage out under the strip, and answers the
// stage's left edge.
func (u *window) body(gtx C, v stageView) (int, sidebarAction, error) {
	bar := gtx.Dp(topbarHeight)
	defer op.Offset(image.Pt(0, bar)).Push(gtx.Ops).Pop()
	gtx.Constraints = layout.Exact(image.Pt(gtx.Constraints.Max.X, max(gtx.Constraints.Max.Y-bar, 0)))
	var err error
	u.toastFloor, u.toastRight = gtx.Dp(gutter), 0
	u.footer.frame(gtx, v.in)
	u.chats.sweepThumbs(gtx.Metric)
	// Before the sidebar: Changes opening takes a full screen down.
	u.actGit(gtx, v)
	u.actPicture(gtx, v)
	edge, act := u.sidebarColumn(gtx, v)
	u.islandAt = image.Pt(edge, bar)
	u.stage(gtx, edge, func(gtx C) D {
		return layout.Inset{Right: gutter, Bottom: gutter}.Layout(gtx, func(gtx C) D {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Flexed(1, func(gtx C) D {
					if u.viewer.open {
						u.layoutPicture(gtx, u.theme)
						return D{Size: gtx.Constraints.Max}
					}
					if u.settings.open {
						u.pulls.hide()
						u.extension.hide()
						u.usageView.hide()
						u.settings.layout(gtx, u.theme, settingsProjectsOf(v.tabs))
						return D{Size: gtx.Constraints.Max}
					}
					if u.gitShown(v) {
						u.layoutGit(gtx, v)
						return D{Size: gtx.Constraints.Max}
					}
					if u.extPanel != nil && u.extPanel.covers {
						u.layoutExtPanelCovering(gtx, v)
						u.applyExtension(u.extPanel.takeAction())
						return D{Size: gtx.Constraints.Max}
					}
					if u.extension.open {
						u.applyExtension(u.extension.layout(gtx, u.theme, !u.terminalTakesKeys(gtx)))
						return D{Size: gtx.Constraints.Max}
					}
					if u.usageView.open {
						u.usageStage(gtx)
						return D{Size: gtx.Constraints.Max}
					}
					if u.pullsShown(v) {
						u.pulls.files = filesInput{activeID: v.in.sessionID, injector: u.injector, submitter: u.terms.submitter, code: u.code}
						u.applyPulls(u.pulls.layout(gtx, u.theme))
						return D{Size: gtx.Constraints.Max}
					}
					if t, ok := detachedTab(v.tabs, v.project); ok {
						return u.theme.Island(gtx, func(gtx C, th *ui.Theme) D { return serverCover(gtx, th, t.host) })
					}
					err = u.stageRow(gtx, v)
					return D{Size: gtx.Constraints.Max}
				}),
				layout.Rigid(func(gtx C) D {
					d := u.extPanelRow(gtx, v)
					u.applyExtension(u.extPanel.takeAction())
					return d
				}),
			)
		})
	})
	return edge, act, err
}

// mixedProjects reports whether panes come from more than one project.
func mixedProjects(panes map[string]sessionView) bool {
	first := ""
	for _, sv := range panes {
		if first == "" {
			first = sv.projectID
		} else if sv.projectID != first {
			return true
		}
	}
	return false
}

// sidebarActive is the session the sidebar lights: none while a channel or
// the stage editor is on screen. Under a screen of the app rail, Services
// included, it stays the one Agents goes back to.
func sidebarActive(v stageView) string {
	if v.channel || v.hasEditor {
		return ""
	}
	return v.active.ID
}

// editorBackdropID names the stage editor's backdrop: one field, whatever
// file it shows.
const editorBackdropID = "editor"

// homeBackdropID names the canvas of the screen with no project open.
const homeBackdropID = "home"

// stageBackdropID names the stage island's backdrop: the session alone on
// it, or the stage itself while it holds none.
func stageBackdropID(v stageView) string {
	if v.noProject {
		return homeBackdropID
	}
	if !v.hasActive {
		return startBackdropID
	}
	return v.active.ID
}

// island is the stage's rounded box: Home, the empty notice, the diff or
// the terminal, under the footer's balloons. A layout has no box: its panes
// are islands of their own on the canvas (layoutPanes).
func (u *window) island(gtx C, v stageView, termWidth, termHeight int) error {
	size := gtx.Constraints.Max
	gtx.Constraints.Min = size
	u.drop.reset()
	u.start.frame()
	u.startWatch()
	u.syncExitToasts(focusedCard(v))
	if v.hasLayout && !v.home && !v.hasConsole && !v.hasEditor {
		defer clip.Rect{Max: size}.Push(gtx.Ops).Pop()
		defer u.drawBalloons(gtx, v, 0)
		return u.layoutPanes(gtx, v)
	}
	// Services' list and console are islands of their own too.
	if v.hasConsole && !u.model.channelsShown() && u.servicesSplit(gtx) {
		return u.servicesIsland(gtx, v)
	}
	r := gtx.Dp(ui.RadiusIsland)
	defer clip.UniformRRect(image.Rectangle{Max: size}, r).Push(gtx.Ops).Pop()
	fill := u.islandColor(v)
	paint.Fill(gtx.Ops, fill)
	on := u.theme.Grounded(fill)
	// Deferred, so run last to first: the footer, the drop hint over it, the
	// edge over both. The edge is against the window's canvas, so it takes the
	// window's own theme.
	defer u.theme.On(fill).IslandEdge(gtx, size, fill)
	defer u.loneDropHint(gtx, v, on)
	defer u.drawBalloons(gtx, v, gtx.Dp(balloonInset))
	switch {
	case u.backdropStyle == backdropNone:
	case !v.hasConsole && !v.hasEditor:
		u.backdrop(gtx, stageBackdropID(v), size, fill, u.sessionBand(gtx, v))
	}
	if u.homeOpen.Clicked(gtx) {
		go u.pickProject()
	}
	if u.emptyBot.Clicked(gtx) {
		u.newBotHere()
	}
	switch {
	case v.noProject && !u.model.botsEmptyShown():
		u.homeView(gtx, on)
		return nil
	case v.hasConsole && u.model.channelsShown():
		return u.channelsIsland(gtx)
	case v.hasConsole:
		return u.servicesIsland(gtx, v)
	case v.hasEditor:
		return u.editorIsland(gtx, v)
	case !v.hasActive && u.model.botsEmptyShown():
		noBotsView(gtx, on, &u.emptyBot)
		return nil
	case !v.hasActive:
		u.startView(gtx, on)
		return nil
	}
	return u.loneSession(gtx, v, fill, termWidth, termHeight)
}

// loneSession is the active session alone on the island, laid out termWidth
// wide, which the dock's slide, for a terminal, sets to where the box came
// from: wider, the box clips it;
// narrower, its fill shows past it. The Git panel's slide sets termHeight the
// same way.
func (u *window) loneSession(gtx C, v stageView, fill color.NRGBA, termWidth, termHeight int) error {
	size := gtx.Constraints.Max
	u.spot(gtx, tourStage, func(C) D { return D{Size: size} })
	u.layoutStage.metric = gtx.Metric
	u.terms.onScreen(v.active.ID)
	term, band := gtx, u.sessionBand(gtx, v)
	term.Constraints = layout.Exact(image.Pt(termWidth, termHeight+band))
	// A session alone has no pane, but the panes it came from or goes to
	// move against its place, so it stands in the run as one (paneMotion).
	motion, alone := &u.layoutStage.motion, image.Rectangle{Max: size}
	motion.begin(gtx.Now, false, []string{v.active.ID})
	reveal := clip.Rect{Max: size}
	if frame := motion.frame(v.active.ID, alone); frame != alone {
		reveal = clip.Rect(frame)
	}
	area := reveal.Push(gtx.Ops)
	err := u.bandedSession(term, v.active, band, u.ptyBand(gtx, v), fill, u.terminalTakesKeys(gtx))
	area.Pop()
	u.endPaneMotion(gtx)
	if err != nil {
		return err
	}
	u.layoutStage.pointer.stage = size
	u.paneDropZones(gtx, v.active.ID, image.Rectangle{Max: size}, image.Rectangle{Max: size}.Add(u.islandAt), true)
	if u.terms.has(v.active.ID) || v.active.View == api.ViewChat {
		u.drop.add(v.active.ID, image.Rectangle{Min: u.islandAt, Max: u.islandAt.Add(size)})
	}
	return nil
}

// loneDropHint is the hint for a file dragged over the terminal of the session
// alone on the stage, drawn over the whole island, its footer included.
func (u *window) loneDropHint(gtx C, v stageView, th *ui.Theme) {
	if v.home || v.hasConsole || v.hasEditor || !v.hasActive || v.active.View == api.ViewChat || !u.terms.has(v.active.ID) {
		return
	}
	if u.drop.hinting(v.active.ID) || *flagDropHint {
		dropHintFor(th, v.active.Label, v.active.sandbox.Confined, u.model.hostOf(v.active.ID)).Layout(gtx)
	}
}

// focusedCard is the session whose terminal takes the keys, "" for none.
func focusedCard(v stageView) string {
	switch {
	case v.home, v.hasConsole, v.hasEditor:
		return ""
	case v.hasLayout:
		return v.layout.Focus
	case v.hasActive:
		return v.active.ID
	}
	return ""
}

// islandColor is the terminal's own background while it is on the island,
// else the theme's.
func (u *window) islandColor(v stageView) color.NRGBA {
	if v.home || v.hasConsole || v.hasEditor || !v.hasActive || v.hasLayout {
		return u.theme.Sidebar
	}
	if bg := u.terms.backgroundOf(v.active.ID); bg.A != 0 {
		return bg
	}
	return u.theme.Sidebar
}

func (u *window) topbarFrame(gtx C, v stageView, edge int) topbarFrame {
	f := topbarFrame{
		stripX: edge,
		tabs:   v.strip, active: v.stripActive, pending: u.model.notifications(),
		caption: u.caption.Load().under(u.settings.look.prefs.windowButtons), chrome: u.chrome,
		windowButtons: u.settings.look.prefs.windowButtons, guides: u.guideItems(),
		pulls: u.pulls.open && !v.home, usage: u.usageView.open,
	}
	if path := u.model.projectPath(v.stripActive); path != "" {
		f.forge = u.model.forgeOf(path)
	}
	if p, ok := u.model.project(); ok && !v.home {
		f.project, f.services = true, tallyServices(u.model.services.of(p.ID))
		f.servicesOpen = u.servicesOnScreen(v) && !u.model.channelsShown()
	}
	f.extensions, f.surfaceImages = u.model.extensions.all(), u.model.extensions.surfaceImages()
	for _, e := range f.extensions {
		f.marketUpdates = f.marketUpdates || e.Latest != ""
	}
	f.marketUpdates = f.marketUpdates || themesAttention(u.appearance.view())
	f.agents = !u.viewer.open && !u.settings.open && !u.extension.open && !f.usage && !f.pulls && !f.servicesOpen
	f.bots = u.model.botsListShown()
	rowed := u.layoutRows()
	sessions, bots := u.model.listMarks(rowed)
	// A list in sight says its news on its rows. A layout's sidebar stands in
	// for both, with rows for its panes alone.
	seen := !u.fullScreen() && rowed == nil && u.sidebar.wide()
	f.peeks = !u.sidebar.open && !u.fullScreen()
	f.sessionsWait, f.sessionsNews = sessions.waits, sessions.news && (!seen || f.bots)
	f.botsWait, f.botsNews = bots.waits, bots.news && (!seen || !f.bots)
	switch {
	case u.settings.open:
		f.extensionsOpen = u.settings.onMarket()
		f.settings = !f.extensionsOpen
	case u.extension.open:
		f.extension = u.extension.shown
	}
	return f
}

// watchRailLists lays the collapsed sidebar's hover areas over the rail's
// Sessions and Bots. A full screen brings nothing out, and neither does a
// button being dragged.
func (u *window) watchRailLists(gtx C) {
	var sessions, bots image.Rectangle
	a := &u.topbar.arrange
	if !u.sidebar.open && !u.fullScreen() {
		for _, spot := range a.spots {
			box := spot.box.Add(image.Pt(0, gtx.Dp(topbarHeight)))
			switch {
			case a.dragging(spot.id):
			case spot.id == railSessions:
				sessions = box
			case spot.id == railBots:
				bots = box
			}
		}
	}
	u.sidebar.watchLists(gtx, sessions, bots)
}

// layoutRows are the sessions with a row on a layout's sidebar, nil when none
// is drawn.
func (u *window) layoutRows() map[string]bool {
	_, _, groups, split := u.model.splitSidebar(time.Now())
	if !split || u.fullScreen() || !u.sidebar.wide() {
		return nil
	}
	rows := map[string]bool{}
	for _, g := range groups {
		for _, sv := range g.block.sessions {
			rows[sv.ID] = true
		}
	}
	return rows
}

// stageRow is the island and, to its right, the dock, which covers the whole
// row in full screen. Home has no dock: a project-less screen has no checkout
// to show.
func (u *window) stageRow(gtx C, v stageView) error {
	d := u.dock
	d.letGo(gtx, u.theme, &u.root, u.sidebar.holdsKeys())
	d.act(gtx)
	d.offer = false
	if d.saveCollapsed {
		d.saveCollapsed = false
		collapsed := d.collapsed
		go func() { u.logErr("dock collapsed", saveDockCollapsed(u.ctx, u.client, collapsed)) }()
	}
	if t, ok := d.tabToSave(); ok {
		go func() { u.logErr("dock tab", saveDockTab(u.ctx, u.client, t)) }()
	}
	if u.channelOnStage(v) {
		return u.channelStage(gtx, v)
	}
	// Services has no dock beside it: it is a full screen.
	if u.servicesOnScreen(v) {
		if err := u.island(gtx, v, 0, 0); err != nil {
			return err
		}
		return u.dockPeek(gtx, v)
	}
	if d.tab != dockClosed && !v.noProject {
		d.shown = d.tab
	}
	size := gtx.Constraints.Max
	was := d.narrow
	d.fit(gtx, size.X-gtx.Dp(gutter))
	d.offer = d.tab != dockClosed && !v.noProject && d.off() && !d.fullscreen
	open := d.docked(v.noProject)
	// a window resized under it moves the dock at once
	if d.fullscreen || d.narrow != was {
		d.slide.snap(open)
	}
	share := d.slide.at(gtx, open)
	u.terms.refitNow = d.slide.landed || u.sidebar.away.moving() || u.sidebar.away.landed || u.extPanel.moved()
	defer func() { u.terms.refitNow = false }()
	slot := 0
	if !d.fullscreen {
		slot = int(share * float32(d.column(gtx)+gtx.Dp(gutter)))
	}
	// While the dock's slide moves the stage's edge, the chat
	// follows the island on every frame, and a terminal keeps its grid,
	// clipped by the island or short of its edge, until the slide lands: a
	// resize reaches the agent, which redraws everything it printed, too slow
	// for the slide's frames.
	termWidth := size.X
	if open && !d.fullscreen {
		termWidth -= d.column(gtx) + gtx.Dp(gutter)
	}
	termWidth = max(termWidth, 0)
	switch {
	case !d.slide.moving():
		u.termWidth = termWidth
	case v.active.View == api.ViewChat || u.termWidth == 0:
		termWidth = max(size.X-slot, 0)
	default:
		termWidth = u.termWidth
	}
	termHeight := max(size.Y-u.extPanel.pending()-u.ptyBand(gtx, v)-u.sessionBand(gtx, v), 0)
	if share == 0 {
		if err := u.island(gtx, v, termWidth, termHeight); err != nil {
			return err
		}
		return u.dockPeek(gtx, v)
	}
	at, w := 0, size.X
	if d.fullscreen {
		u.coverPages(image.Rectangle{Max: size}.Add(u.islandAt))
	} else {
		w = d.column(gtx)
		at = size.X - slot + gtx.Dp(gutter)
	}
	island := gtx
	island.Constraints = layout.Exact(image.Pt(max(size.X-slot, 0), size.Y))
	if err := u.island(island, v, termWidth, termHeight); err != nil {
		return err
	}
	defer clip.Rect{Max: size}.Push(gtx.Ops).Pop()
	if !open {
		// Sliding out: draw the tab it closed from, then hand the state back.
		defer func(tab dockTab) { d.tab = tab }(d.tab)
		d.tab = d.shown
	}
	defer op.Offset(image.Pt(at, 0)).Push(gtx.Ops).Pop()
	gtx.Constraints = layout.Exact(image.Pt(w, size.Y))
	return u.layoutDock(gtx, v)
}

// actGit runs every click that opens or closes Changes, before the frame reads
// any of it. Changes stands over one stage: it closes when the person goes to
// another session or screen.
func (u *window) actGit(gtx C, v stageView) {
	u.footer.actGit(gtx)
	u.git.act(gtx)
	u.extPanel.actHeader(gtx)
	under := gitUnder{session: v.in.sessionID, console: u.model.consoleShown(), editor: v.editor,
		settings: u.settings.open, pulls: u.pulls.open, usage: u.usageView.open, extension: u.extension.open}
	switch {
	case !u.git.open:
		u.git.standing = false
	case !u.git.standing:
		u.uncoverStage()
		u.git.open, u.git.standing = true, true
		u.git.under = gitUnder{session: under.session, console: under.console, editor: under.editor}
	case under != u.git.under:
		u.git.open = false
	}
	// Here rather than where the stage is drawn: whatever covers it, the
	// panel off screen stops reading.
	if !u.gitShown(v) {
		u.git.hidden()
	}
}

// pullsShown is whether Pulls covers the stage.
func (u *window) pullsShown(v stageView) bool {
	// A dropped server's cover comes first: what Pulls would read is stale.
	_, away := detachedTab(v.tabs, v.project)
	return u.pulls.open && !v.home && !away
}

// gitShown is whether Changes is open and has room to draw.
func (u *window) gitShown(v stageView) bool {
	return u.git.open && !v.home && !u.settings.open
}

func (u *window) layoutGit(gtx C, v stageView) {
	in := gitPanelInput{path: v.in.path, sessions: u.model.branchSessions(gtx.Now), code: u.code, status: u.model.gitStatus, newKind: u.model.newSessionKind()}
	in.cur, _ = u.model.gitStatus(v.in.path)
	in.branchPR, in.prRead, in.base = u.model.branchStanding(v.in.path)
	in.forge = u.model.forges.peek(v.in.path)
	in.review = dockInput{sessionID: v.in.sessionID, inject: u.injector(v.in.sessionID), submit: u.terms.submitter(v.in.sessionID), checkout: v.in.path, git: v.in.git, isGit: v.in.isGit, code: u.code}
	if v.hasActive {
		in.back = v.active.Label
	} else if p, ok := u.model.project(); ok {
		in.back = p.Name
	}
	if sv, ok := u.model.sessionIn(v.in.path, gtx.Now); ok {
		in.here = &sv
	}
	u.git.layout(gtx, u.theme, in)
}

// gutter is the canvas around the sidebar.
const gutter = unit.Dp(6)

// stage lays the main column out from x, the sidebar's edge, clipped to the
// window. Its width is the one the sidebar leaves once it lands, taken at
// once: it slides with that edge.
func (u *window) stage(gtx C, x int, w layout.Widget) {
	width := gtx.Constraints.Max.X - gtx.Dp(appRailWidth+gutter)
	if !u.sidebar.away.open {
		width -= u.sidebar.boxWidth(gtx) + gtx.Dp(gutter)
	}
	defer clip.Rect{Min: image.Pt(x, 0), Max: gtx.Constraints.Max}.Push(gtx.Ops).Pop()
	defer op.Offset(image.Pt(x, 0)).Push(gtx.Ops).Pop()
	gtx.Constraints = layout.Exact(image.Pt(max(width, 0), gtx.Constraints.Max.Y))
	w(gtx)
}

// loadSidebar reads the sidebar's stored width, open state and folds before
// the first frame, so nothing is drawn one way and then jumps; the launch
// menus' providers come in after, being slower to detect.
func (u *window) loadSidebar() error {
	l, err := loadSidebarLayout(u.ctx, u.client)
	if err != nil {
		return err
	}
	u.sidebar.widthRem, u.sidebar.open = l.widthRem, l.open
	// Stored collapsed, it starts out of sight rather than sliding out.
	u.sidebar.away.snap(!l.open)
	if err := u.model.loadFolds(u.ctx); err != nil {
		return err
	}
	go func() { u.logErr("load providers", u.model.providers.reload(u.ctx)) }()
	return nil
}

// lostNotice replaces the whole window once the backend dropped it: what it
// would draw is stale, and a terminal there would type into nothing.
func (u *window) lostNotice(gtx C) D {
	gtx.Constraints.Min = gtx.Constraints.Max
	return layout.Center.Layout(gtx, func(gtx C) D {
		return layout.Flex{Axis: layout.Vertical, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(u.theme.Text(ui.TextSM, i18n.T("shell.main.lostTitle")).Weight(font.Medium).Layout),
			ui.VGap(1.5),
			layout.Rigid(u.theme.Text(ui.TextSM, i18n.T("shell.main.lostHint")).Muted().Layout),
		)
	})
}

// reconnectingNotice replaces the whole window while it attaches again after
// a drop, for the reason lostNotice does.
func (u *window) reconnectingNotice(gtx C) D {
	gtx.Constraints.Min = gtx.Constraints.Max
	return layout.Center.Layout(gtx, u.theme.Text(ui.TextSM, i18n.T("shell.main.reconnecting")).Muted().Layout)
}

// terminalTakesKeys is whether the terminal on screen takes the keyboard back
// this frame: not while a menu, a field or a dialog over it is typing.
func (u *window) terminalTakesKeys(gtx C) bool {
	typing := u.sidebar.holdsKeys() || u.footer.holdsKeys() || u.dock.holdsKeys(gtx) || u.git.holdsKeys(gtx) || u.extPanel.holdsKeys(gtx) || u.topbar.holdsKeys()
	// The flags cover the frame that asks for a dialog, before it is drawn.
	dialog := u.theme.Overlays.Modal() || u.palette.open || u.worktree.open || u.channels.newChannel.open || u.newBot.open
	return !typing && !dialog && !u.root.MenuOpen() && (u.settings == nil || !u.settings.services.open) && !u.comments.isEditing() && !u.servers.holdsKeys()
}

// takeUncover carries out what was asked through uncover.
func (u *window) takeUncover() {
	if u.uncover.CompareAndSwap(true, false) {
		u.uncoverStage()
	}
}

// uncoverStage takes away the screens that cover the stage, Settings, Pulls
// and an extension's, so the session put on it shows.
func (u *window) uncoverStage() {
	u.pulls.hide()
	u.uncoverForProject()
}

// uncoverForProject is uncoverStage for a switch of project alone, which Pulls
// stays up across.
func (u *window) uncoverForProject() {
	u.viewer.close()
	u.settings.hide()
	u.extension.hide()
	u.usageView.hide()
	if u.git != nil {
		u.git.open = false
	}
}

func (u *window) apply(act sidebarAction) {
	if act.keepList {
		u.keepList(act.keepBots)
	}
	u.applyService(act.service)
	if act.activate != "" {
		u.uncoverStage()
		u.model.setActive(u.ctx, act.activate)
		if p, ok := u.model.project(); ok {
			id := act.activate
			go func() { u.logErr("set active session", u.client.For(p.ID).SetActiveSession(u.ctx, p.ID, id)) }()
		}
		u.model.invalidate()
	}
	if l := act.launch; l.kind != "" {
		go u.newSession(l, "")
	}
	if act.worktree {
		u.showWorktreeDialog()
	}
	if act.forkHere != "" {
		go u.forkHere(act.forkHere)
	}
	if act.resume != "" {
		go u.continueTurn(act.resume)
	}
	if act.schedule != "" {
		if sv, ok := u.model.sessionViewOf(act.schedule); ok {
			u.sidebar.schedule.show(sv)
		}
	}
	if act.bot != "" {
		u.showBotTab(act.bot)
	}
	if act.channel != "" {
		u.openChannel(act.channel)
	}
	if act.channelDelete != "" {
		u.deleteChannel(act.channelDelete)
	}
	if act.channelEdit.ID != "" {
		u.editChannel(act.channelEdit)
	}
	if act.newChannel {
		u.newChannelHere()
	}
	if act.newBot {
		u.newBotHere()
	}
	if act.linkPR != "" {
		if sv, ok := u.model.sessionViewOf(act.linkPR); ok {
			u.sidebar.linkPR.show(sv, &u.root)
		}
	}
	if l := act.unlinkPR; l.id != "" {
		go func() { u.logErr("unlink a pull request", u.client.For(l.id).UnlinkPullRequest(u.ctx, l.id, l.url)) }()
	}
	if act.forkWorktree != "" {
		u.showForkDialog(act.forkWorktree)
	}
	if act.close != "" {
		u.closeSession(act.close)
	}
	if act.closeMerged != "" {
		u.askCloseMerged(act.closeMerged)
	}
	if len(act.closeAll) > 0 {
		u.closeAll(act.closeAll)
	}
	u.openPR(act.openPR, act.openPRURL)
	if act.pin != "" && u.model.setPinned(act.pin, act.pinTo) {
		u.model.invalidate()
		id, pinned := act.pin, act.pinTo
		go func() { u.logErr("pin session", u.client.For(id).SetSessionPinned(u.ctx, id, pinned)) }()
	}
	u.applyOpenIn(act)
	u.applyBrowser(act)
	u.applyEditor(act)
	if act.unsplit != "" {
		u.model.unsplit(u.ctx, act.unsplit)
		u.model.invalidate()
	}
	u.applyContinueIn(act)
	if pick := act.profilePick; pick.key != "" {
		u.settings.writeProviderKey(pick.key, pick.projectID, pick.value, nil)
	}
	u.applyUseReset(act.useReset)
	u.applySidebarWrites(act.sidebarWrites)
	if act.color != "" && u.model.setColor(act.color, act.colorTo) {
		u.model.invalidate()
		id, tint := act.color, act.colorTo
		go func() { u.logErr("color session", u.client.For(id).SetSessionColor(u.ctx, id, tint)) }()
	}
	if r := act.rename; r.id != "" {
		go renameSession(u.ctx, u.client, u.toaster.Show, r.id, r.label)
	}
}

// renameSession asks the backend for a new label. The card takes it from the
// session-title event the backend emits once the row is written, so a rename
// that fails changes nothing on screen and says why.
func renameSession(ctx context.Context, c *backend.Client, show func(ui.Toast) string, id, label string) {
	if err := c.For(id).RenameSession(ctx, id, label); err != nil {
		show(ui.Toast{Variant: ui.ToastError, Title: i18n.T("shell.main.renameFailed", i18n.Args{"error": backend.ErrorText(err)})})
	}
}

// applyOpenIn carries out the card menu's Open in: a shell session at the
// card's directory, the directory in the editor, or in the file manager.
func (u *window) applyOpenIn(act sidebarAction) {
	if act.terminalAt != "" {
		go u.newSession(launchRequest{kind: "shell", dir: act.terminalAt}, "")
	}
	if dir := act.editorAt; dir != "" {
		go func() {
			command, err := u.client.OpenFolderInEditor(u.ctx, dir)
			if err != nil {
				u.toaster.Show(ui.Toast{Variant: ui.ToastError, Title: i18n.T("sidebar.sessionCard.openCheckoutFailed", i18n.Args{"error": backend.ErrorText(err)})})
				return
			}
			// A terminal editor runs in a shell at the directory.
			if command != "" {
				u.newSession(launchRequest{kind: "shell", dir: dir}, command+"\n")
			}
		}()
	}
	if dir := act.folderAt; dir != "" {
		go func() {
			if err := u.client.OpenFolder(u.ctx, dir); err != nil {
				u.toaster.Show(ui.Toast{Variant: ui.ToastError, Title: i18n.T("sidebar.sessionCard.openFolderFailed", i18n.Args{"error": backend.ErrorText(err)})})
			}
		}()
	}
}

// closeSession parks the session in the backend and stops its process, and
// offers the park's undo and, for the last session of a worktree, the
// checkout's removal.
func (u *window) closeSession(id string) {
	closed, index, _ := u.model.slotOf(id)
	project, worktree := u.model.worktreeLeftBy(id)
	projectID, active, ok := u.model.closeSession(id)
	if !ok {
		return
	}
	u.terms.drop(id)
	u.gate.forget(id)
	u.model.invalidate()
	parked := make(chan error, 1)
	if backend.ServerOf(id) != "" {
		u.closeServerCard(projectID, id, closed.Label, active, parked)
	} else {
		go func() {
			err := u.client.For(projectID).CloseSession(u.ctx, projectID, id, active)
			parked <- err
			u.logErr("close session", err)
			u.logErr("close terminal", u.client.For(id).CloseTerminal(u.ctx, id))
		}()
	}
	toast := u.closedToast(projectID, closed, index, parked)
	if worktree != "" {
		toast.Secondary = &ui.ToastButton{Label: i18n.T("pulls.pulls.removeWorktree"), OnClick: func() {
			go u.removeClosedWorktree(project, worktree, parked)
		}}
	}
	u.toaster.Show(toast)
}

// parkSession is keepSession: the row leaves the open list and stays for a
// later reopen. There is no PTY to close; the gate held its spawn.
func (u *window) parkSession(id string) {
	projectID, active, ok := u.model.closeSession(id)
	if !ok {
		return
	}
	u.logErr("park session", u.client.For(projectID).CloseSession(u.ctx, projectID, id, active))
}

func (u *window) logErr(what string, err error) {
	if err != nil {
		log.Printf("%s: %v", what, err)
	}
}

// applySidebarWrites runs the frame's block-level writes off the frame.
func (u *window) applySidebarWrites(w sidebarWrites) {
	if w.fold == "" && w.file.ids == nil && w.paint.ids == nil && w.folder.from == "" &&
		w.blockOrder == nil && w.cardOrder.key == "" && !w.saveWidth && !w.saveOpen {
		return
	}
	l := sidebarLayout{widthRem: u.sidebar.widthRem, open: u.sidebar.open}
	go func() { u.logErr("sidebar", writeSidebar(u.ctx, u.model, w, l)) }()
}

// newSession adds a session of the launch's kind at its dir ("" for the
// project's own checkout), filed under its folder, and puts it on screen;
// typeahead is typed into it once it starts. It reports whether the session
// was added: one the backend refused is said in a toast.
func (u *window) newSession(l launchRequest, typeahead string) bool {
	_, ok := u.addSession(l, typeahead, nil)
	return ok
}

// addSession is newSession that also names the session it added; l.label
// names it at birth, "" for the provider and the next number. born, when
// given, runs once the backend holds the session and before the window
// reloads it, which waits on its chat.
func (u *window) addSession(l launchRequest, typeahead string, born func(id string) error) (string, bool) {
	p, ok := u.model.project()
	if !ok {
		log.Print("new session: the backend has no project open")
		return "", false
	}
	id, err := u.bear(p, l)
	if err != nil {
		u.logErr("new session", err)
		u.toaster.Show(ui.Toast{Variant: ui.ToastError, Title: backend.ErrorText(err)})
		return "", false
	}
	if born != nil {
		if err := born(id); err != nil {
			u.toaster.Show(ui.Toast{Variant: ui.ToastError, Title: backend.ErrorText(err)})
			// The session is open on the backend whatever failed after it: the
			// sidebar lists it, or it is there and nowhere to be seen.
			u.logErr("reload", u.loadSessions(id))
			return id, false
		}
	}
	u.showBorn(p.ID, id, typeahead)
	return id, true
}

// newSessionID is an id for a session of project projectID, on its server.
func newSessionID(projectID string) string {
	return backend.Key(backend.ServerOf(projectID), strings.ToLower(rand.Text()))
}

// bear has the backend hold a session of l in project p and answers its id.
func (u *window) bear(p backend.Project, l launchRequest) (string, error) {
	id := cmp.Or(l.id, newSessionID(p.ID))
	label := l.label
	if label == "" {
		label = fmt.Sprintf("%s %d", strings.ToUpper(l.kind[:1])+l.kind[1:], p.NextSeq+1)
	}
	return id, u.client.For(p.ID).AddPickedSession(u.ctx, api.AddSessionInFolderOptions{
		ProjectID: p.ID, SessionID: id, Label: label, Kind: l.kind, Path: checkoutPath(l.dir, p.Path), NextSeq: p.NextSeq + 1,
		Folder: l.folder, Model: l.model, Effort: l.effort,
	})
}

// showBorn puts session id, just added to project projectID, on screen.
func (u *window) showBorn(projectID, id, typeahead string) {
	if err := u.loadSessions(id); err != nil {
		u.logErr("reload", err)
		return
	}
	if typeahead != "" {
		u.terms.queue(id, typeahead)
	}
	u.model.setActive(u.ctx, id)
	u.model.sessionOpened()
	u.logErr("set active session", u.client.For(projectID).SetActiveSession(u.ctx, projectID, id))
}

// windowSize reads -window; one that is not WxH is the default size.
func windowSize(spec string) (width, height unit.Dp) {
	w, h, ok := strings.Cut(spec, "x")
	wi, errW := strconv.Atoi(w)
	hi, errH := strconv.Atoi(h)
	if !ok || errW != nil || errH != nil || wi <= 0 || hi <= 0 {
		return 1400, 900
	}
	return unit.Dp(wi), unit.Dp(hi)
}
