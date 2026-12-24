package main

import (
	"context"
	"path"
	"path/filepath"
	"sync"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

// The window's side of a session browser: the card's Browser item, the toast
// that offers a browser the agent opened, and the one that names a download.

// applyBrowser carries out what a card's menu or a browser row asked of a
// session's browser: show it, minimize its page, move it to a window of its
// own, or close it.
func (u *window) applyBrowser(act sidebarAction) {
	if act.browser != "" {
		u.openBrowser(act.browser)
	}
	if id := act.browserMinimize; id != "" {
		u.model.minimizePage(id)
		u.model.invalidate()
	}
	if id := act.browserWindow; id != "" {
		u.sendBrowser(id, "show", func(ctx context.Context) error { return u.client.For(id).ShowBrowser(ctx, id) })
	}
	if id := act.browserClose; id != "" {
		u.sendBrowser(id, "close", func(ctx context.Context) error { return u.client.For(id).CloseBrowser(ctx, id) })
	}
}

// openBrowser puts session's browser on screen: its page beside its
// terminal, at its right or under it, wherever the layout on screen has room
// (besideEdge), refused with a toast only when it has none, or, for a
// browser moved to its own window, by bringing that window forward.
func (u *window) openBrowser(session string) {
	if st, ok := u.model.browserState(session); ok && st.Open && st.Headed {
		go func() {
			if err := u.client.For(session).ShowBrowser(u.ctx, session); err != nil {
				u.toaster.Show(ui.Toast{Variant: ui.ToastError, Title: i18n.T("sidebar.sessionCard.browserFailed", i18n.Args{"error": backend.ErrorText(err)})})
			}
		}()
		return
	}
	u.uncoverStage()
	axis := u.model.pageAxis(session)
	if d := &u.layoutStage.pointer; !u.model.pageShown(session) && d.drawn(session) {
		edge, ok := d.besideEdge(u.shownTree(session), session, edgeOfAxis(axis))
		if !ok {
			u.toaster.Show(ui.Toast{Title: i18n.T("layouts.split.noRoom")})
			return
		}
		axis = axisOfEdge(edge)
	}
	u.model.showPage(u.ctx, session, axis)
	u.model.invalidate()
}

// browserOffers are the browsers agents opened since the last frame.
type browserOffers struct {
	mu     sync.Mutex
	states []api.BrowserState
}

// offerBrowser hands a browser an agent opened to the next frame: it arrives
// off the frame, which alone knows whether the page is already on screen.
func (u *window) offerBrowser(st api.BrowserState) {
	u.offers.mu.Lock()
	u.offers.states = append(u.offers.states, st)
	u.offers.mu.Unlock()
	u.model.invalidate()
}

func (u *window) takeBrowserOffers() {
	u.offers.mu.Lock()
	states := u.offers.states
	u.offers.states = nil
	u.offers.mu.Unlock()
	for _, st := range states {
		u.toastBrowser(st)
	}
}

// toastBrowser tells the person the agent of a session opened a browser, with
// Open to put it on screen.
func (u *window) toastBrowser(st api.BrowserState) {
	label := u.model.sessionLabel(st.Owner)
	if label == "" {
		return
	}
	session := st.Owner
	// Nothing to offer for a page already on screen, as after the person opens
	// an artifact.
	if u.onScreenPage(session) {
		return
	}
	u.toaster.Show(ui.Toast{
		ID:          "browser:" + session,
		Title:       i18n.T("layouts.browser.opened", i18n.Args{"label": label}),
		Description: displayURL(pageURL(st)),
		Icon:        icBrowser,
		Cancel:      &ui.ToastButton{Label: i18n.T("layouts.browser.dismiss")},
		Action:      &ui.ToastButton{Label: i18n.T("layouts.browser.open"), OnClick: func() { u.openBrowser(session) }},
	})
}

// onScreenPage is whether session's page is on the stage or open in the dock,
// with no screen over the stage.
func (u *window) onScreenPage(session string) bool {
	covered := u.settings.open || u.git.open || u.pulls.open || u.usageView.open || u.extension.open ||
		u.model.projectScreenShown()
	return !covered && (u.model.pageShown(session) || u.dock.visible() && u.dock.showsPage(session))
}

// askIdleBrowser asks whether to close session's browser, which nobody used
// for the backend's idle window, or takes the question down once it is no
// longer idle. It stays up until answered: swiping it away keeps the browser,
// since only Close closes it.
func (u *window) askIdleBrowser(st api.BrowserState) {
	id := idleBrowserToastID(st.Owner)
	if !st.Open || !st.Idle {
		u.toaster.Dismiss(id)
		return
	}
	label, project := u.model.sessionPlace(st.Owner)
	if label == "" {
		return
	}
	u.toaster.Show(idleBrowserToast(st, label, project, func() { u.answerIdleBrowser(st.Owner, u.client.For(st.Owner).KeepBrowser) },
		func() { u.answerIdleBrowser(st.Owner, u.client.For(st.Owner).CloseBrowser) }))
}

func idleBrowserToastID(session string) string { return "browser-idle:" + session }

func idleBrowserToast(st api.BrowserState, label, project string, keep, closeIt func()) ui.Toast {
	t := ui.Toast{
		ID:        idleBrowserToastID(st.Owner),
		Title:     i18n.T("layouts.browser.idle", i18n.Args{"label": label}),
		Icon:      icBrowser,
		Duration:  ui.ToastForever,
		Cancel:    &ui.ToastButton{Label: i18n.T("layouts.browser.keepOpen"), OnClick: keep},
		Action:    &ui.ToastButton{Label: i18n.T("layouts.browser.closeIdle"), OnClick: closeIt},
		OnDismiss: keep,
	}
	if url := displayURL(pageURL(st)); url != "" {
		t.Lines = append(t.Lines, ui.ToastLine{Text: url})
	}
	if project != "" {
		t.Lines = append(t.Lines, ui.ToastLine{Icon: icFolder, Text: project})
	}
	return t
}

// answerIdleBrowser sends the person's answer about session's idle browser,
// KeepBrowser or CloseBrowser. A failure is logged: the browser it answers
// about is gone, or the next idle window asks again.
func (u *window) answerIdleBrowser(session string, answer func(context.Context, string) error) {
	go func() { u.logErr("answer about an idle browser", answer(u.ctx, session)) }()
}

// tellDownload names a file a session's page downloaded and the folder it
// went to, which the toast's button opens.
func (u *window) tellDownload(d api.BrowserDownload) {
	u.toaster.Show(downloadToast(d, func(dir string) {
		go func() {
			if err := u.client.OpenFolder(u.ctx, dir); err != nil {
				u.toaster.Show(ui.Toast{Variant: ui.ToastError, Title: i18n.T("sidebar.sessionCard.openFolderFailed", i18n.Args{"error": backend.ErrorText(err)})})
			}
		}()
	}))
}

// downloadToast offers no folder to open for a session on a server, whose
// downloads land on the server.
func downloadToast(d api.BrowserDownload, openFolder func(dir string)) ui.Toast {
	dir := filepath.Dir(d.Path)
	remote := backend.ServerOf(d.Owner) != ""
	if remote {
		// A server runs Linux: its paths are slashed whatever runs the window.
		dir = path.Dir(backend.IDOf(d.Path))
	}
	toast := ui.Toast{
		Title: i18n.T("layouts.browser.downloaded", i18n.Args{"name": filepath.Base(d.Path)}),
		Icon:  icDownload,
		Lines: []ui.ToastLine{{Icon: icFolder, Text: dir}},
	}
	if !remote {
		toast.Action = &ui.ToastButton{Label: i18n.T("layouts.browser.showFolder"), OnClick: func() { openFolder(dir) }}
	}
	return toast
}
