package main

import (
	"log"
	"slices"
	"sync"

	"gioui.org/layout"

	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

const (
	sectionBrowser = "browser"
	keepLoginsKey  = "browser.keepLogins"
	savedSitesKey  = "browser.savedSiteData" // no backend key: the row is the store's
)

// loginsAsk is what Settings › Browser asks before doing.
type loginsAsk uint8

const (
	askKeep loginsAsk = iota
	askDelete
	askStop
)

// browserSettings is Settings › Browser, a project's scope only: whether its
// pages keep their logins, and deleting what they kept.
type browserSettings struct {
	store *loginsStore
	// pages is model.loginPages.
	pages func(project string, keeping bool) []string

	keep            ui.SwitchState
	remove          ui.Clickable
	dialog          ui.DialogState
	cancel, confirm ui.Clickable

	mu sync.Mutex
	loginsDialog
}

// loginsDialog is the question up, or the last one while it fades out, about
// project and the pages it had open then.
type loginsDialog struct {
	open            bool
	ask             loginsAsk
	project         string
	pages           []string
	running, failed bool
}

func (b *browserSettings) current() loginsDialog {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.loginsDialog
}

func (b *browserSettings) with(fn func(*loginsDialog)) {
	b.mu.Lock()
	defer b.mu.Unlock()
	fn(&b.loginsDialog)
}

// shows reports whether section id has a page in scope: Browser only in a
// project whose browser can keep logins.
func (s *settingsScreen) shows(id, scope string) bool {
	if id != sectionBrowser {
		return shownIn(id, scope)
	}
	l, _ := s.browser.store.of(scope)
	return l.Supported
}

// leaveHiddenPage takes Settings off a page the scope does not have. A project
// whose answer about its Browser page is on its way keeps it.
func (s *settingsScreen) leaveHiddenPage() {
	if s.onMarket() || s.shows(s.section, s.scope) {
		return
	}
	if s.section == sectionBrowser && s.inProject() && s.shownServer == "" {
		if _, known := s.browser.store.of(s.scope); !known {
			return
		}
	}
	s.section, s.page, s.providers.open = defaultSection, "", ""
}

// searchHits are the search's results this scope has a page for.
func (s *settingsScreen) searchHits() []settingHit {
	hits := searchSettings(s.nav.query.Text(), s.providers.snapshot().launchEnabled()...)
	return slices.DeleteFunc(hits, func(h settingHit) bool {
		// Browser has no Global to open instead.
		if h.section == sectionBrowser {
			return !s.shows(h.section, s.scope)
		}
		return s.leaves(h) && !s.reachable(backend.ServerOf(s.globalFor(h.section)))
	})
}

func (s *settingsScreen) loadLogins(projects []settingsProject) {
	for _, p := range projects {
		if err := s.browser.store.load(s.ctx, s.client, p.id); err != nil {
			log.Printf("settings: read the saved logins: %v", err)
		}
	}
}

// browserRow draws the Browser rows, false for any other key.
func (s *settingsScreen) browserRow(gtx C, th *ui.Theme, e settingEntry, r settingRow, first bool) (D, bool) {
	b := &s.browser
	logins, _ := b.store.of(s.scope)
	d := b.current()
	// The whole page is the project's: a line on each row saying so is noise.
	r.kind = rowPlain
	switch e.key {
	case keepLoginsKey:
		if b.keep.Update(gtx) && !d.running {
			s.toggleLogins(!logins.Keep, logins.Saved)
		}
		b.keep.Value = logins.Keep
		r.description = i18n.T("settings.browserSettings.keepDescription")
		return r.layout(gtx, th, first, func(gtx C, th *ui.Theme) D {
			if d.running {
				gtx = gtx.Disabled()
			}
			return th.Switch(&b.keep).Layout(gtx)
		}), true
	case savedSitesKey:
		if b.remove.Clicked(gtx) && !d.running {
			s.askLogins(askDelete)
		}
		r.description = i18n.T("settings.browserSettings.savedDescription")
		return r.layout(gtx, th, first, func(gtx C, th *ui.Theme) D {
			if d.running {
				gtx = gtx.Disabled()
			}
			del := th.Button(&b.remove, i18n.T("settings.browserSettings.delete"))
			del.Variant, del.Size = ui.VariantDestructive, ui.SizeSM
			return del.Layout(gtx)
		}), true
	}
	return D{}, false
}

// toggleLogins asks before either way, but turns off at once what has saved
// nothing: there is nothing to lose.
func (s *settingsScreen) toggleLogins(keep, saved bool) {
	switch {
	case keep:
		s.askLogins(askKeep)
	case saved:
		s.askLogins(askStop)
	default:
		s.browser.with(func(d *loginsDialog) { *d = loginsDialog{ask: askStop, project: s.scope} })
		s.runLogins()
	}
}

func (s *settingsScreen) askLogins(ask loginsAsk) {
	pages := s.browser.pages(s.scope, ask != askKeep)
	s.browser.with(func(d *loginsDialog) { *d = loginsDialog{open: true, ask: ask, project: s.scope, pages: pages} })
	s.invalidate() // the dialog was laid out before the row that opens it
}

// runLogins does what the dialog asks. One that fails is up after it, in its
// failed state, a turn off nobody was asked about included. Nothing else is
// asked while it runs (browserRow), so its end finds its own question.
func (s *settingsScreen) runLogins() {
	b := &s.browser
	d := b.current()
	run := s.client.KeepBrowserLogins
	switch d.ask {
	case askDelete:
		run = s.client.DeleteBrowserLogins
	case askStop:
		run = s.client.ForgetBrowserLogins
	}
	b.with(func(d *loginsDialog) { d.running, d.failed = true, false })
	s.invalidate()
	go func() {
		err := run(s.ctx, d.project)
		if err != nil {
			log.Printf("settings: browser logins: %v", err)
		}
		b.with(func(d *loginsDialog) { d.running, d.failed, d.open = false, err != nil, err != nil })
		s.invalidate()
	}()
}

// layoutLoginsDialog draws the page's question over the window, as every
// dialog is. A turn off nobody was asked about can fail with another project
// on screen: its question waits for its own.
func (s *settingsScreen) layoutLoginsDialog(gtx C, th *ui.Theme) {
	b := &s.browser
	d := b.current()
	d.open = d.open && d.project == s.scope
	if !d.open && !b.dialog.Animating(gtx) {
		return
	}
	if s.open && !s.reachable(s.shownServer) {
		s.closeLogins()
		return
	}
	cancelled := b.cancel.Clicked(gtx)
	if b.confirm.Clicked(gtx) && d.open && !d.running {
		s.runLogins()
		d.running, d.failed = true, false
	}
	if cancelled && !d.running {
		s.closeLogins()
		d.open = false
	}
	on := th.On(th.Popover)
	cancel := on.Button(&b.cancel, i18n.T("common.action.cancel"))
	cancel.Variant, cancel.Size, cancel.Disabled = ui.VariantGhost, ui.SizeSM, d.running
	title, desc, action := d.copy()
	confirm := on.Button(&b.confirm, action)
	confirm.Size, confirm.Busy = ui.SizeSM, d.running
	if d.ask != askKeep {
		confirm.Variant = ui.VariantDestructive
	}
	dlg := th.Dialog(&b.dialog, d.open, title, desc)
	dlg.HideClose, dlg.Held = true, d.running
	if d.failed {
		failed := i18n.T("settings.browserSettings.failed")
		if d.ask == askKeep {
			failed = i18n.T("settings.browserSettings.keepFailed")
		}
		dlg.Body = on.Text(ui.TextXS, failed).In(on.Destructive).Wrapped().Layout
	}
	dlg.Actions = []layout.Widget{cancel.Layout, confirm.Layout}
	if dlg.Layout(gtx) {
		s.closeLogins()
	}
}

func (s *settingsScreen) closeLogins() { s.browser.with(func(d *loginsDialog) { d.open = false }) }

func (d loginsDialog) copy() (title, desc, action string) {
	open := i18n.Args{"count": len(d.pages)}
	if len(d.pages) > 0 {
		open["session"] = d.pages[0]
	}
	switch d.ask {
	case askKeep:
		title, action = i18n.T("settings.browserSettings.keepDialog.title"), i18n.T("settings.browserSettings.keepDialog.action")
		desc = i18n.T("settings.browserSettings.keepDialog.description")
		if len(d.pages) > 0 {
			desc = i18n.T("settings.browserSettings.keepDialog.descriptionPages", open)
		}
	case askDelete:
		title, action = i18n.T("settings.browserSettings.deleteDialog.title"), i18n.T("settings.browserSettings.delete")
		desc = i18n.T("settings.browserSettings.deleteDialog.description")
		if len(d.pages) > 0 {
			desc = i18n.T("settings.browserSettings.deleteDialog.descriptionPages", open)
		}
	case askStop:
		title, action = i18n.T("settings.browserSettings.stopDialog.title"), i18n.T("settings.browserSettings.stopDialog.action")
		desc = i18n.T("settings.browserSettings.stopDialog.description")
		if len(d.pages) > 0 {
			desc = i18n.T("settings.browserSettings.stopDialog.descriptionPages", open)
		}
	}
	if d.failed {
		action = i18n.T("settings.browserSettings.retry")
	}
	return title, desc, action
}

// openLogins opens the page that decides whether session's browser keeps its
// logins.
func (u *window) openLogins(session string) {
	project, ok := u.model.projectOfSession(session)
	if !ok {
		return
	}
	tabs, _ := u.model.projectTabs()
	u.settings.show(project, settingsProjectsOf(tabs))
	u.settings.openSection(sectionBrowser)
}
