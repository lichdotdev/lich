package main

import (
	"context"
	"image"
	"image/color"
	"log"
	"maps"
	"sync"
	"sync/atomic"
	"time"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/fonts"
	"github.com/lichdotdev/lich/native/gioterm"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

const (
	settingsSectionKey   = "lich.settings.section"
	settingsLitFor       = 2 * time.Second
	settingsLitFadingFor = 700 * time.Millisecond // SettingBlock's duration-700
	// settingsDescCh is the description's max-w-[62ch], a ch taken as 0.6em.
	settingsDescCh = 62
)

// The island's geometry, from gockup's DS · Settings.
var (
	settingsNavWidth = unit.Dp(232)
	// The list stands on the island's edge, as every screen's: a row adds its
	// own rowPadX, so its mark lands with the header's title at 16, and a body
	// that is not a row adds it by hand (bodyInset).
	settingsPanePadX = ui.Space(2)
	settingsPanePadY = ui.Space(4) // under the last row
)

// settingsScreen is the Settings screen: one island, its nav and its pane,
// over the stage, the sessions sidebar left beside it. It owns its backend
// reads and writes, as the footer does.
type settingsScreen struct {
	ctx        context.Context
	client     *backend.Client
	root       *ui.Root
	invalidate func()
	// applyEditor hands the review panel the Editor preference at key that
	// just changed.
	applyEditor func(key string, prefs editorPrefs)
	// editVimConfig opens the person's Neovim config, at path, in the editor.
	editVimConfig func(path string)
	// promptUpdate is the update gate's prompt, for the manual check.
	promptUpdate func(backend.AppUpdateStatus)
	// serverRows is the Servers pane, which the window's servers draw.
	serverRows   func(th *ui.Theme) []layout.Widget
	serverHeader func(th *ui.Theme) layout.Widget
	// servers are the servers the window holds, whose lich a scope edits;
	// machines are the providers and profiles of one ("" for this computer's);
	// openTerminal runs a sign-in command in a shell card on one.
	servers      func() []settingsServer
	machines     func(server string) (*providerBook, machineProfiles)
	openTerminal func(server, command string) bool
	// installs is the window's provider installs, and install starts one on
	// c's machine; nil where nothing installs, which keeps the docs link.
	installs *installBook
	install  func(c *backend.Client, id string)
	// shownServer is the server whose books the pages read, "" for this
	// computer, and bound its client and book for what runs off the frame.
	shownServer string
	bound       atomic.Pointer[machineBinding]

	open     bool
	section  string
	page     string // the page of a split section, "" for its first
	scope    string // a project id, "" for Global, a server's for its Global
	projects []settingsProject

	mu     sync.Mutex
	values scopedValues

	nav  settingsNav
	pane widget.List
	// paneTab is the tab of a tabbed pane the list was last laid out for.
	paneTab int
	resets  map[string]*ui.Clickable
	// openGlobal is the pane foot's way to the rows a project cannot change.
	openGlobal ui.Clickable
	// lit is the row the search sent the user to, lit until litUntil.
	lit      string
	litUntil time.Time
	scrollTo int // the pane's row to scroll in next frame, -1 for none

	editor editorSettings
	theme  *themePicker
	footer *footer
	look   appearanceControls
	// behindSection and behindPage are the page Extensions covers.
	behindSection, behindPage string
	// revealing is the row reveal asked for, lit on the next frame.
	revealing *settingHit

	general   generalSwitches
	languages languageMenus
	notify    *notifier
	sandbox   sandboxSettings
	vcs       vcsSettings
	help      helpSettings
	hotkeys   hotkeyEditor
	updates   updatesSettings
	providers providerSettings
	// sessionView is the view new sessions open in, on the Providers page.
	sessionView sessionViewSetting
	services    servicesSettings
	worktrees   worktreesSettings
	library     librarySettings
	subagents   subagentSettings
	extensions  extensionsSettings
	browser     browserSettings
}

func newSettingsScreen(ctx context.Context, c *backend.Client, root *ui.Root, invalidate func()) *settingsScreen {
	s := &settingsScreen{ctx: ctx, client: c, root: root, invalidate: invalidate, section: defaultSection,
		resets: map[string]*ui.Clickable{}, scrollTo: -1}
	s.browser.store = &loginsStore{}
	s.providers.book = newProviderBook(c, invalidate)
	s.editor.nvim.invalidate = invalidate
	s.look.font = fontPicker{find: fonts.MonoFamilies, faces: gioterm.Faces, system: fonts.SystemMono}
	s.look.editorFont = fontPicker{find: fonts.MonoFamilies, faces: gioterm.Faces, system: fonts.SystemMono}
	s.look.uiFont = fontPicker{find: uiFamilies, faces: func(family string) ([]font.FontFace, error) {
		faces, _, err := uiFaces(family)
		return faces, err
	}, system: fonts.SystemSans}
	s.pane.Axis = layout.Vertical
	s.nav.init()
	return s
}

// load reads the remembered section before the first open.
func (s *settingsScreen) load() error {
	raw, err := s.client.GetSetting(s.ctx, settingsSectionKey, "")
	s.section, s.page = parseSettingsSection(raw), settingsPageOf(raw)
	// Stored by the lich that had Extensions among Settings' pages.
	if s.section == sectionExtensions {
		s.section, s.page = defaultSection, ""
	}
	return err
}

// show opens the screen in scope ("" for Global; a project that is not open
// falls back to it) and rereads what the open projects set.
func (s *settingsScreen) show(scope string, projects []settingsProject) {
	s.open, s.projects = true, projects
	s.scope = resolveScope(scope, projects, s.scopeServers())
	s.updates.revalidate()
	if server := backend.ServerOf(s.scope); server != s.shownServer {
		s.showMachine(server)
		return
	}
	s.vcs.revalidate()
	s.providers.revalidate()
	s.refresh()
}

func (s *settingsScreen) hide() {
	if s == nil {
		return
	}
	s.leaveExtensions()
	s.open = false
	s.watchPlans()
}

func (s *settingsScreen) refresh() {
	projects := s.projects
	s.loadSandbox()
	go func() {
		s.loadLogins(projects)
		values, err := loadScopedValues(s.ctx, s.client, projects)
		if err != nil {
			log.Printf("settings: %v", err)
			return
		}
		s.mu.Lock()
		s.values = values
		s.mu.Unlock()
		s.invalidate()
	}()
}

// snapshot is what the open projects set, the providers' own defaults and
// profiles taken from the book rather than read a second time.
func (s *settingsScreen) snapshot() scopedValues {
	s.mu.Lock()
	values := maps.Clone(s.values)
	s.mu.Unlock()
	if values == nil {
		values = scopedValues{}
	}
	book := s.providers.book.snapshot()
	values[providerDefaultKey] = book.projectDefaults
	maps.Copy(values, book.projectProfiles)
	return values
}

// leaves reports whether h is nothing the open scope can show.
func (s *settingsScreen) leaves(h settingHit) bool {
	return !s.shows(h.section, s.scope) || s.inProject() && h.globalOnly
}

func (s *settingsScreen) openSection(id string) { s.openPage(id, "") }

// choose opens a search result's section on the page that holds its row, in a
// Global when the scope cannot show it, and lights the row.
func (s *settingsScreen) choose(gtx C, h settingHit) {
	if s.leaves(h) {
		global := s.globalFor(h.section)
		if !s.reachable(backend.ServerOf(global)) {
			return
		}
		s.scope = global
	}
	s.openPage(h.section, sectionByID(h.section).pageOfRow(h.title))
	if h.section == sectionExtensions {
		s.extensions.awaiting = false
		s.extensions.view.Selected = extensionsViewCatalog
		if h.title == i18n.T("settings.extensionsSettings.listRow") {
			s.extensions.view.Selected = extensionsViewInstalled
		}
	}
	if s.theme != nil && h.title == i18n.T("settings.themesPage.installedRow") {
		s.theme.view.Selected = themesViewInstalled
	}
	s.providers.open = h.providerID
	s.lit, s.litUntil, s.scrollTo = h.title, gtx.Now.Add(settingsLitFor), -1
	for i, e := range s.shown().rows {
		if e.titleText() == h.title {
			s.scrollTo = i
		}
	}
}

// useGlobal deletes a project's value: the backend reads "" as unset.
func (s *settingsScreen) useGlobal(key, projectID string) {
	switch {
	case key == providerDefaultKey:
		s.providers.book.setProjectDefault(projectID, "")
	case isProfileKey(key):
		s.providers.book.setProjectProfile(projectID, key, "")
	default:
		s.mu.Lock()
		delete(s.values[key], projectID)
		s.mu.Unlock()
	}
	go func() {
		if err := s.client.For(projectID).SetSetting(s.ctx, key, projectID, ""); err != nil {
			log.Printf("settings: use global: %v", err)
			return
		}
		if key == providerDefaultKey {
			s.providersChanged()
		}
	}()
}

// layout draws the island across gtx; th is on the window's canvas.
func (s *settingsScreen) layout(gtx C, th *ui.Theme, projects []settingsProject) {
	s.projects = projects
	s.scope = resolveScope(s.scope, projects, s.scopeServers())
	if server := backend.ServerOf(s.scope); server != s.shownServer {
		s.showMachine(server)
	}
	s.leaveHiddenPage()
	if !s.escapeTaken(th) && escapePressed(gtx) {
		if s.nav.searching() && s.section != sectionExtensions {
			s.nav.closeSearch(gtx)
		} else {
			s.open = false
		}
		s.invalidate() // the window read open before laying Settings out
	}
	s.navClicks(gtx)
	if s.revealing != nil {
		s.choose(gtx, *s.revealing)
		s.revealing = nil
	}
	values := s.snapshot()
	s.watchPlans(s.planKeys(values)...)
	gtx.Constraints.Min = gtx.Constraints.Max
	// Extensions is a screen of the app rail: it has no nav of Settings'.
	if s.section == sectionExtensions {
		s.island(gtx, th, th.Sidebar, func(gtx C, th *ui.Theme) D { return s.paneLayout(gtx, th, values) })
		return
	}
	s.island(gtx, th, th.Sidebar, func(gtx C, th *ui.Theme) D {
		return layout.Flex{}.Layout(gtx,
			layout.Rigid(func(gtx C) D {
				gtx.Constraints = layout.Exact(image.Pt(gtx.Dp(settingsNavWidth), gtx.Constraints.Max.Y))
				return s.navLayout(gtx, th, values)
			}),
			layout.Rigid(func(gtx C) D {
				gtx.Constraints = layout.Exact(image.Pt(gtx.Dp(1), gtx.Constraints.Max.Y))
				return ui.Fill(gtx, th.Over(th.Border), 0)
			}),
			layout.Flexed(1, func(gtx C) D {
				gtx.Constraints.Min = gtx.Constraints.Max
				return s.paneLayout(gtx, th, values)
			}),
		)
	})
}

// escapeTaken is whether an Escape is another's to take: a dialog's or a
// menu's on screen, a hotkey's recording, which it cancels, or the theme
// trial's, which reverts. The first reader of
// an unfocused Escape in the frame takes it, so Settings does not read it
// then.
func (s *settingsScreen) escapeTaken(th *ui.Theme) bool {
	if th.Overlays.Open() || s.hotkeys.recording != "" {
		return true
	}
	if s.theme == nil || s.theme.look == nil {
		return false
	}
	_, trying := s.theme.look.trying()
	return trying
}

// island is an island of bg the size of gtx.
func (s *settingsScreen) island(gtx C, th *ui.Theme, bg color.NRGBA, w func(gtx C, th *ui.Theme) D) D {
	gtx.Constraints.Min = gtx.Constraints.Max
	ui.Fill(gtx, bg, ui.RadiusIsland)
	on := th.On(bg)
	defer on.IslandEdge(gtx, gtx.Constraints.Max, bg)
	return w(gtx, on)
}

// paneLayout is the open section: its header, fixed, over the project pill in
// a project's scope and the rows. A detail page has no header of its own here,
// its way back and name lead its rows.
func (s *settingsScreen) paneLayout(gtx C, th *ui.Theme, values scopedValues) D {
	s.providerPaneClicks(gtx)
	sec := s.shown()
	rows := s.paneRows(sec, th, values)
	list := func(gtx C) D {
		// A detail page's way back stands where the other pages' title does; the
		// header already leaves its own room under it.
		var top unit.Dp
		switch {
		case s.onDetailPage(sec):
			top = ui.Space(2)
		case sec.id == sectionExtensions || s.onThemesPage():
			top = ui.Space(1) // a grid or its filters, off the header's tabs
		}
		return layout.Inset{Left: settingsPanePadX, Top: top, Bottom: settingsPanePadY}.Layout(gtx, func(gtx C) D {
			return paneScroll(th, &s.pane).Layout(gtx, len(rows), func(gtx C, i int) D {
				return layout.Inset{Right: settingsPanePadX}.Layout(gtx, func(gtx C) D { return s.readingColumn(gtx, rows[i]) })
			})
		})
	}
	if s.onDetailPage(sec) {
		return list(gtx)
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(s.paneHeader(th, sec)),
		layout.Flexed(1, list),
	)
}

// onDetailPage is whether the pane shows one provider's, one library item's or
// one provider's subagents page.
func (s *settingsScreen) onDetailPage(sec settingsSection) bool {
	switch sec.id {
	case sectionProviders:
		_, ok := s.providerScreen()
		return ok
	case sectionSkills, sectionMCP:
		return s.library.open[libraryKind(sec.id)] != ""
	case sectionPlugins:
		return s.library.open[api.LibraryPluginKind] != ""
	case sectionSubagents:
		return s.subagents.open != ""
	}
	return false
}

// paneHeader is the section's title line with the section's own action.
func (s *settingsScreen) paneHeader(th *ui.Theme, sec settingsSection) layout.Widget {
	switch {
	case sec.id == sectionExtensions:
		return s.extensionsTitle(th, sec.label())
	case s.onThemesPage():
		return s.themesTitle(th, sec.label())
	case sec.id == sectionServers && s.serverHeader != nil:
		return s.serverHeader(th)
	}
	return s.pageTitle(th, sec)
}

// paneScroll is the pane's list with its scrollbar on the island's right
// edge, over the padding.
func paneScroll(th *ui.Theme, state *widget.List) ui.ListStyle {
	list := th.ThinScrollArea(state)
	list.Track.MinorPadding = ui.Space(0.5)
	return list
}

// paneRows are the pane's list children: the header lines, then each row.
func (s *settingsScreen) paneRows(sec settingsSection, th *ui.Theme, values scopedValues) []layout.Widget {
	var rows []layout.Widget
	if s.scope != "" {
		rows = append(rows, func(gtx C) D {
			return bodyInset(ui.Space(3)).Layout(gtx, func(gtx C) D { return s.scopePill(gtx, th) })
		})
	}
	if sec.id == sectionSkills || sec.id == sectionMCP || sec.id == sectionPlugins {
		return append(rows, s.libraryPaneRows(th, sec)...)
	}
	if sec.id == sectionSubagents {
		return append(rows, s.subagentsPaneRows(th, sec)...)
	}
	if sec.id == sectionServers && s.serverRows != nil {
		return append(rows, s.serverRows(th)...)
	}
	if p, ok := s.providerScreen(); ok && sec.id == sectionProviders {
		rows = append(rows, s.providerHeader(th, p)...)
	}
	if desc, ok := s.footerDescription(sec); ok {
		rows = append(rows, func(gtx C) D {
			return bodyInset(ui.Space(3)).Layout(gtx, th.Text(ui.TextXS, desc).Muted().Layout)
		})
	}
	if sec.id == sectionServices {
		return append(rows, s.servicesPaneRows(th)...)
	}
	if sec.id == sectionExtensions {
		return append(rows, s.extensionsPaneRows(th)...)
	}
	if s.onThemesPage() {
		return append(rows, s.themesPaneRows(th)...)
	}
	if sec.id == sectionHotkeys {
		return append(rows, s.hotkeyPaneRows(th)...)
	}
	if sec.id == sectionProviders {
		return append(rows, s.providerPaneRows(th, values, len(rows))...)
	}
	if len(sec.rows) == 0 {
		return append(rows, mutedLine(th, i18n.T("settings.settings.notYet")))
	}
	headerRows := len(rows)
	shown, group, elsewhere := 0, "", 0
	for i, e := range sec.rows {
		r := s.rowFor(e, values)
		if r.kind == rowGlobalOnly && s.rowApplies(e) {
			elsewhere++
		}
		if r.kind == rowHidden || r.kind == rowGlobalOnly || !s.rowApplies(e) {
			continue
		}
		if g := e.groupText(); g != group {
			rows = append(rows, groupHeading(th, g, shown == 0))
			group, shown = g, 0
		}
		if i == s.scrollTo {
			s.pane.ScrollTo(len(rows))
		}
		if e.key == worktreesKey {
			rows = append(rows, s.worktreesPaneRows(th)...)
			shown++
			continue
		}
		first := shown == 0
		shown++
		rows = append(rows, func(gtx C) D { return s.drawRow(gtx, th, e, r, first) })
	}
	s.scrollTo = -1
	if elsewhere > 0 {
		rows = append(rows, s.globalElsewhere(th, len(rows) == headerRows))
	}
	return rows
}

// globalElsewhere is the foot of a project's page that leaves rows out: they
// are the same in every project, and its button opens Global to change them.
// all is a page that left out every row.
func (s *settingsScreen) globalElsewhere(th *ui.Theme, all bool) layout.Widget {
	note := i18n.T("settings.settingsRow.restGlobal")
	if all {
		note = i18n.T("settings.settingsRow.allGlobal")
	}
	return func(gtx C) D {
		reachable := s.reachable(backend.ServerOf(s.scope))
		if reachable && s.openGlobal.Clicked(gtx) {
			s.scope = serverScope(backend.ServerOf(s.scope))
			s.invalidate() // the rows above were laid out in the project's scope
		}
		return layout.Inset{Top: ui.Space(6)}.Layout(gtx, func(gtx C) D {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx C) D {
					return layout.Inset{Left: rowPadX, Right: rowPadX}.Layout(gtx, func(gtx C) D {
						children := []layout.FlexChild{layout.Flexed(1, th.Text(ui.TextXS, note).Muted().Wrapped().Layout)}
						if reachable {
							children = append(children, layout.Rigid(layout.Spacer{Width: rowGap}.Layout), layout.Rigid(func(gtx C) D {
								b := th.Button(&s.openGlobal, i18n.T("settings.settingsRow.openGlobal"))
								b.Variant, b.Size = ui.VariantOutline, ui.SizeSM
								return b.Layout(gtx)
							}))
						}
						return layout.Flex{Alignment: layout.Middle}.Layout(gtx, children...)
					})
				}),
			)
		})
	}
}

// rowFor is e's SettingRow without its control.
func (s *settingsScreen) rowFor(e settingEntry, values scopedValues) settingRow {
	r := settingRow{title: e.titleText(), kind: rowKindOf(e, s.scope, s.projects, values)}
	switch r.kind {
	case rowOverridden:
		r.overriddenIn = overriders(e, s.scope, s.projects, values)
	case rowChanged:
		r.reset = clickableOf(s.resets, e.key)
	}
	return r
}

// drawRow lays one row out with its control, lit while the search's
// highlight on it lasts.
func (s *settingsScreen) drawRow(gtx C, th *ui.Theme, e settingEntry, r settingRow, first bool) D {
	if r.reset != nil && r.reset.Clicked(gtx) {
		s.useGlobal(e.key, s.scope)
		s.refresh()
	}
	if s.lit == e.titleText() && gtx.Now.Before(s.litUntil) {
		r.lit = min(1, float32(s.litUntil.Sub(gtx.Now))/float32(settingsLitFadingFor))
		gtx.Execute(op.InvalidateCmd{})
	}
	switch e.key {
	case uiLanguageKey, promptLanguageKey:
		return s.languageRow(gtx, th, e.key, r, first)
	case footerLayoutKey:
		return s.footerRow(gtx, th, r, first)
	case sandboxLadderKey:
		return s.sandboxLadder(gtx, th)
	case sshAgentKey, ghTokenKey:
		return s.grantRow(gtx, th, e, r, first)
	}
	if d, ok := s.appearanceRow(gtx, th, e, r, first); ok {
		return d
	}
	if d, ok := s.browserRow(gtx, th, e, r, first); ok {
		return d
	}
	if d, ok := s.vcsRow(gtx, th, e, r, first); ok {
		return d
	}
	if d, ok := s.helpRow(gtx, th, e, r, first); ok {
		return d
	}
	if d, ok := s.updatesRow(gtx, th, e, r, first); ok {
		return d
	}
	if desc, control, ok := s.notifyRow(gtx, e.key); ok {
		r.description = desc
		return r.layout(gtx, th, first, control)
	}
	desc, control := s.editor.row(gtx, e.key, s)
	r.description = desc
	return r.layout(gtx, th, first, control)
}

// scopePill is the pane's pill naming the project or server whose scope is
// open.
func (s *settingsScreen) scopePill(gtx C, th *ui.Theme) D {
	name := scopeTitle(s.scopeOf())
	// A pill has no box, so side padding would only indent it off the title.
	return th.Pill(th.Text(ui.TextXS, name).Muted().Weight(font.Medium).Layout, 0, 0).Layout(gtx)
}

func settingsProjectsOf(tabs []projectTab) []settingsProject {
	projects := make([]settingsProject, len(tabs))
	for i, t := range tabs {
		projects[i] = settingsProject{id: t.ID, name: t.Name, path: t.Path, server: t.host}
	}
	return projects
}

// loadSettings reads the Editor preferences the review panel starts from and
// the section Settings was left on.
func (u *window) loadSettings() error {
	prefs, err := loadEditorPrefs(u.ctx, u.client)
	if err != nil {
		return err
	}
	u.settings.editor.prefs = prefs
	for _, panel := range u.diffPanels() {
		panel.hiding, panel.split = prefs.hideWhitespace, prefs.split()
	}
	u.git.detail.split = prefs.split()
	if err := u.settings.loadHotkeys(); err != nil {
		return err
	}
	if err := u.settings.loadSessionView(); err != nil {
		return err
	}
	return u.settings.load()
}

// takeEditorPref is Settings › Editor's change reaching the diff panels:
// whitespace at once, the layout as each panel's split, which its header
// toggle goes on flipping from there. Vim turned off ends the editors'
// Neovim; the editors take their keys back on their next frame.
func (u *window) takeEditorPref(key string, prefs editorPrefs) {
	if key == diffLayoutKey {
		u.git.detail.split = prefs.split()
	}
	for _, panel := range u.diffPanels() {
		switch key {
		case hideWhitespaceKey:
			panel.setHiding(prefs.hideWhitespace)
		case diffLayoutKey:
			panel.split = prefs.split()
		}
	}
	if key == vimKey && !prefs.vim && u.vim != nil {
		u.vim.close()
	}
}

// diffPanels are the dock's Review tab and the Pulls screen's Files tab.
func (u *window) diffPanels() []*reviewPanel { return []*reviewPanel{u.review, u.pulls.view.files} }
