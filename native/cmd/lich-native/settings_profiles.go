package main

import (
	"log"
	"strings"
	"sync"

	"gioui.org/gesture"
	"gioui.org/widget"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

// flowKind is what the profile dialog is doing.
type flowKind uint8

const (
	flowNew flowKind = iota
	flowRename
	flowDelete
	flowCopy
	flowLogin
	flowPrefs
)

// flowStep is how far along the dialog is: asking, waiting on the backend, or
// waiting on the user's browser, then the outcome.
type flowStep uint8

const (
	stepForm flowStep = iota
	stepWorking
	stepWaiting
	stepResult
)

// flowData is what the backend's goroutines write into the dialog and the
// frame reads; widgets stay with the frame.
type flowData struct {
	kind   flowKind
	open   bool
	step   flowStep
	target backend.Profile
	// fresh asks the frame to empty the inputs, which only it may touch;
	// refresh asks it to read Settings again, which a delete made stale.
	fresh   bool
	refresh bool
	working string
	// keys are the plugins to install once the login is through.
	keys []string
	url  string
	// deviceCode is the one-time code a device login asks for at url.
	deviceCode string
	// authenticating is a login past the browser, or handed a code: the field
	// is hidden until the login ends or the hand-over fails.
	authenticating bool
	failure        string
	account        string
	results        []backend.ProfilePluginResult
	// pluginNote is why the lich plugin did not install, in the backend's
	// words.
	pluginNote string
	plugins    []backend.ProfilePlugin
	source     string
	// prefs are the model and effort the Model and effort dialog has picked,
	// by category, stored only on Save.
	prefs map[string]string
}

// profileFlow is the dialog every profile action runs in: New profile, Rename,
// Delete, Copy plugins, Model and effort, and the login that follows a
// creation.
type profileFlow struct {
	// ps is the provider's profiles the dialog belongs to.
	ps   *profileSettings
	mu   sync.Mutex
	data flowData

	dialog  ui.DialogState
	name    widget.Editor
	code    widget.Editor
	checks  map[string]*ui.Bool
	focus   bool
	source  ui.DropdownPanelState
	options map[string]*ui.Clickable
	list    widget.List

	cancel, confirm, done              ui.Clickable
	submitCode, openURL, copyURL, term ui.Clickable
	copyDeviceCode                     ui.Clickable
}

func (f *profileFlow) view() flowData {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.data
}

func (f *profileFlow) set(change func(d *flowData)) {
	f.mu.Lock()
	defer f.mu.Unlock()
	change(&f.data)
}

// checkedKeys are the plugins the checklist has ticked, in the list's order.
// A plugin is ticked until the user unticks it.
func (f *profileFlow) checkedKeys(plugins []backend.ProfilePlugin) []string {
	var keys []string
	for _, p := range plugins {
		if c := f.checks[p.Key]; c == nil || c.Value {
			keys = append(keys, p.Key)
		}
	}
	return keys
}

// profileSettings is the profiles' own state of a provider's screen beyond the
// generic provider blocks: the profile list's rows, the picker and the dialog.
type profileSettings struct {
	provider profileProvider
	book     *profileBook
	// openTerminal runs a command in a new shell card on a server ("" for
	// this computer) and takes Settings out of the way; the window wires it.
	openTerminal func(server, command string) bool
	// asked is whether the book was read again on this visit.
	asked  bool
	binary profileBinaryLinks
	picker ui.DropdownPanelState
	// pickLogin is the Log in a project's Profile row offers beside the picker.
	pickLogin ui.Clickable
	options   map[string]*ui.Clickable
	rows      map[string]*profileRowState
	add       ui.Clickable
	flow      profileFlow
	// prefs are the chat model and effort of each named profile, by
	// profilePrefKey; Personal's are the machine's global values.
	prefsMu sync.Mutex
	prefs   map[string]string
	pickers map[string]*chatPrefPicker
}

type profileRowState struct {
	hover gesture.Hover
	tip   ui.Tooltip
	login ui.Clickable
	more  ui.Clickable
	menu  ui.MenuState
}

// prefPicker is the profile slug's picker for category.
func (c *profileSettings) prefPicker(slug, category string) *chatPrefPicker {
	if c.pickers == nil {
		c.pickers = map[string]*chatPrefPicker{}
	}
	key := slug + "\x00" + category
	if c.pickers[key] == nil {
		c.pickers[key] = new(chatPrefPicker)
	}
	return c.pickers[key]
}

// bind connects the screen's profiles to the window's book of them.
func (c *profileSettings) bind(book *profileBook, openTerminal func(server, command string) bool) {
	c.provider, c.book, c.openTerminal = book.provider, book, openTerminal
	c.flow.ps = c
	c.asked = false
}

// onServer reports whether the profiles are a server's lich's.
func (c *profileSettings) onServer() bool { return c.book.server() != "" }

// terminalLogin is whether a login runs only in a shell card: for the
// providers whose login is a picker.
func (c *profileSettings) terminalLogin() bool {
	return c.provider.terminalLogin
}

// runLogin types a login command into a shell card on the profiles' machine.
func (c *profileSettings) runLogin(command string) bool {
	if c.openTerminal == nil {
		return false
	}
	server := c.book.server()
	if server != "" {
		command = serverLoginLine(c.provider.kind, command)
	}
	return c.openTerminal(server, command)
}

// serverLoginLine is a login command as it runs on a server, where no browser
// opens and a sign-in page cannot reach its localhost: the device flow of the
// CLIs that have one (kiro-cli 1.x --use-device-flow; Codex's login command is
// its device flow everywhere), and Cursor CLI kept from opening a browser,
// which then prints the address and waits for it.
func serverLoginLine(kind, command string) string {
	switch kind {
	case kiroKind:
		return command + " --use-device-flow"
	case cursorKind:
		return "NO_OPEN_BROWSER=1 " + command
	}
	return command
}

func (c *profileSettings) row(slug string) *profileRowState {
	if c.rows == nil {
		c.rows = map[string]*profileRowState{}
	}
	if c.rows[slug] == nil {
		c.rows[slug] = new(profileRowState)
	}
	return c.rows[slug]
}

// ensureProfiles has the book read again once per visit: a login finished in a
// terminal, or a plugin installed outside lich, shows the next time Settings
// opens.
func (s *settingsScreen) ensureProfiles(c *profileSettings) {
	if c.asked || c.book == nil {
		return
	}
	c.asked = true
	go s.reloadProfiles(c)
}

func (s *settingsScreen) reloadProfiles(c *profileSettings) {
	if err := c.book.reload(s.ctx); err != nil {
		log.Printf("settings: %s profiles: %v", c.provider.kind, err)
	}
	if hasChatPrefs(c.provider.kind) {
		s.readProfilePrefs(c)
	}
	s.invalidate()
}

// readProfilePrefs reads each named profile's chat model and effort.
func (s *settingsScreen) readProfilePrefs(c *profileSettings) {
	list, _ := c.book.snapshot()
	prefs := map[string]string{}
	for _, p := range list {
		if p.Personal {
			continue
		}
		for _, category := range []string{api.OptionModel, api.OptionEffort} {
			key := profilePrefKey(providerPrefKey(c.provider.kind, category), p.Slug)
			v, err := c.book.client.GetSetting(s.ctx, key, "")
			if err != nil {
				log.Printf("settings: read %s: %v", key, err)
				continue
			}
			prefs[key] = v
		}
	}
	c.prefsMu.Lock()
	c.prefs = prefs
	c.prefsMu.Unlock()
}

// profilePrefKey is store.profilePrefKey: key for a named profile, the bare
// key for Personal.
func profilePrefKey(key, slug string) string {
	if slug == "" || slug == personalProfile {
		return key
	}
	return key + "@" + slug
}

// pref is the value a new chat born in the profile slug starts on for key.
func (c *profileSettings) pref(key, slug string, m providersMachine) string {
	k := profilePrefKey(key, slug)
	if k == key {
		return m.globals[key]
	}
	c.prefsMu.Lock()
	defer c.prefsMu.Unlock()
	return c.prefs[k]
}

// setProfilePref stores a profile's chat model or effort for every project.
func (s *settingsScreen) setProfilePref(c *profileSettings, key, slug, value string) {
	k := profilePrefKey(key, slug)
	if k == key {
		s.writeProviderKey(key, serverScope(c.book.server()), value, nil)
		return
	}
	c.prefsMu.Lock()
	if c.prefs == nil {
		c.prefs = map[string]string{}
	}
	c.prefs[k] = value
	c.prefsMu.Unlock()
	scope := serverScope(c.book.server())
	s.providers.enqueue(k+"\x00"+scope, func() { s.store(c.book.client, k, scope, value) })
}

// setProfile stores the profile the open scope's new sessions are born in.
func (s *settingsScreen) setProfile(c *profileSettings, slug string) {
	s.writeProviderKey(c.provider.key, s.scope, profileChoiceValue(slug, s.scope), nil)
}

// startNewProfile opens the New profile dialog on the plugins Personal has.
func (s *settingsScreen) startNewProfile(c *profileSettings) {
	f := &c.flow
	f.set(func(d *flowData) {
		*d = flowData{kind: flowNew, open: true, fresh: true, source: personalProfile}
	})
	f.name.SetText("")
	f.focus = true
	if c.provider.plugins {
		go s.loadPluginChoices(c, personalProfile)
	}
	s.invalidate()
}

// startRename, startDelete and startCopy open the dialog of their name on p.
func (s *settingsScreen) startRename(c *profileSettings, p backend.Profile) {
	f := &c.flow
	f.set(func(d *flowData) { *d = flowData{kind: flowRename, open: true, fresh: true, target: p} })
	f.name.SetText(p.Name)
	f.focus = true
	s.invalidate()
}

func (s *settingsScreen) startDelete(c *profileSettings, p backend.Profile) {
	f := &c.flow
	f.set(func(d *flowData) { *d = flowData{kind: flowDelete, open: true, target: p} })
	s.invalidate()
}

func (s *settingsScreen) startCopy(c *profileSettings, p backend.Profile) {
	f := &c.flow
	list, _ := c.book.snapshot()
	source := defaultCopySource(list, p.Slug)
	f.set(func(d *flowData) { *d = flowData{kind: flowCopy, open: true, fresh: true, target: p, source: source} })
	go s.loadPluginChoices(c, source)
	s.invalidate()
}

// startPrefs opens Model and effort on p, on the values it has now.
func (s *settingsScreen) startPrefs(c *profileSettings, p backend.Profile, m providersMachine) {
	prefs := map[string]string{}
	for _, category := range []string{api.OptionModel, api.OptionEffort} {
		prefs[category] = c.pref(providerPrefKey(c.provider.kind, category), p.Slug, m)
	}
	c.flow.set(func(d *flowData) { *d = flowData{kind: flowPrefs, open: true, target: p, prefs: prefs} })
	s.invalidate()
}

// saveProfilePrefs stores what Model and effort picked, for the columns the
// provider shows.
func (s *settingsScreen) saveProfilePrefs(c *profileSettings, d flowData) {
	for _, col := range s.profilePrefColumns(c, s.providers.snapshot()) {
		s.setProfilePref(c, col.key, d.target.Slug, d.prefs[col.category])
	}
	c.flow.set(func(d *flowData) { d.open = false })
}

// defaultCopySource is where a copy reads from unless asked otherwise:
// Personal, or the first other profile when Personal is the target.
func defaultCopySource(list []backend.Profile, target string) string {
	if target != personalProfile {
		return personalProfile
	}
	for _, p := range list {
		if p.Slug != personalProfile {
			return p.Slug
		}
	}
	return personalProfile
}

// loadPluginChoices reads the plugins slug has, for the checklist.
func (s *settingsScreen) loadPluginChoices(c *profileSettings, slug string) {
	f := &c.flow
	plugins, err := c.provider.api(c.book.client).Plugins(s.ctx, slug)
	if err != nil {
		log.Printf("settings: plugins of %s: %v", slug, err)
	}
	f.set(func(d *flowData) {
		if d.source == slug {
			d.plugins = plugins
		}
	})
	s.invalidate()
}

// pickCopySource changes the profile a copy reads its checklist from.
func (s *settingsScreen) pickCopySource(c *profileSettings, slug string) {
	f := &c.flow
	f.set(func(d *flowData) { d.source, d.plugins = slug, nil })
	go s.loadPluginChoices(c, slug)
}

// confirmFlow is the dialog's primary button.
func (s *settingsScreen) confirmFlow(c *profileSettings, d flowData) {
	f := &c.flow
	switch d.kind {
	case flowNew:
		s.createProfile(c, strings.TrimSpace(f.name.Text()), f.checkedKeys(d.plugins))
	case flowRename:
		s.renameProfile(c, d.target.Slug, strings.TrimSpace(f.name.Text()))
	case flowDelete:
		s.deleteProfile(c, d.target.Slug)
	case flowCopy:
		s.copyPlugins(c, d.target, f.checkedKeys(d.plugins))
	case flowPrefs:
		s.saveProfilePrefs(c, d)
	}
}

// failFlow puts the dialog back on its form with the backend's sentence, a
// toast when the dialog closed meanwhile.
func (s *settingsScreen) failFlow(c *profileSettings, err error) {
	text := backend.ErrorText(err)
	c.flow.set(func(d *flowData) { d.step, d.failure = stepForm, text })
	if !c.flow.view().open {
		s.writeFailed("profile", err)
	}
	s.invalidate()
}

func (s *settingsScreen) createProfile(c *profileSettings, name string, keys []string) {
	f := &c.flow
	f.set(func(d *flowData) {
		d.step, d.working, d.failure = stepWorking, i18n.T("settings.settingsProfiles.creating"), ""
	})
	go func() {
		p, err := c.provider.api(c.book.client).Create(s.ctx, name)
		if err != nil {
			s.failFlow(c, err)
			return
		}
		go s.reloadProfiles(c)
		if view := f.view(); !view.open || view.kind != flowNew {
			return
		}
		s.startLogin(c, backend.Profile{Slug: p.Slug, Name: p.Name}, keys)
	}()
}

func (s *settingsScreen) renameProfile(c *profileSettings, slug, name string) {
	f := &c.flow
	f.set(func(d *flowData) {
		d.step, d.working, d.failure = stepWorking, i18n.T("settings.settingsProfiles.renaming"), ""
	})
	go func() {
		if _, err := c.provider.api(c.book.client).Update(s.ctx, slug, backend.ProfileUpdate{Name: name}); err != nil {
			s.failFlow(c, err)
			return
		}
		f.set(func(d *flowData) { d.open = false })
		s.invalidate()
	}()
}

func (s *settingsScreen) deleteProfile(c *profileSettings, slug string) {
	f := &c.flow
	f.set(func(d *flowData) {
		d.step, d.working, d.failure = stepWorking, i18n.T("settings.settingsProfiles.deleting"), ""
	})
	go func() {
		if err := c.provider.api(c.book.client).Delete(s.ctx, slug); err != nil {
			s.failFlow(c, err)
			return
		}
		f.set(func(d *flowData) { d.open, d.refresh = false, true })
		s.reloadProfiles(c)
	}()
}

func (s *settingsScreen) copyPlugins(c *profileSettings, target backend.Profile, keys []string) {
	f := &c.flow
	f.set(func(d *flowData) {
		d.step, d.working, d.failure = stepWorking, i18n.T("settings.settingsProfiles.installing"), ""
	})
	go func() {
		results, err := c.provider.api(c.book.client).InstallPlugins(s.ctx, target.Slug, keys)
		if err != nil {
			s.failFlow(c, err)
			return
		}
		f.set(func(d *flowData) { d.step, d.results = stepResult, results })
		s.reloadProfiles(c)
	}()
}

// startLogin runs the login of p in the dialog and installs keys into it once
// it is through. It is called from any goroutine.
func (s *settingsScreen) startLogin(c *profileSettings, p backend.Profile, keys []string) {
	f := &c.flow
	if c.terminalLogin() {
		s.startTerminalLogin(c, p)
		return
	}
	f.set(func(d *flowData) {
		*d = flowData{kind: flowLogin, open: true, fresh: true, step: stepWorking, working: i18n.T("settings.settingsProfiles.startingLogin"), target: p, keys: keys}
	})
	s.invalidate()
	go func() {
		err := c.provider.api(c.book.client).Login(s.ctx, p.Slug)
		f.set(func(d *flowData) {
			switch {
			case err != nil:
				d.step, d.failure = stepResult, backend.ErrorText(err)
			case d.step == stepWorking:
				d.step = stepWaiting
			}
		})
		s.invalidate()
	}()
}

// logInSession opens Settings on a session's project, at its provider, and
// starts the login of the profile the session runs in.
func (s *settingsScreen) logInSession(projectID string, projects []settingsProject, kind, profile string) {
	s.show(projectID, projects)
	c := s.providers.profiles(kind)
	if c == nil {
		return
	}
	s.openSection(sectionProviders)
	s.providers.open = kind
	p, ok := c.book.find(profile)
	if !ok {
		p = backend.Profile{Slug: effectiveProfile(profile), Name: c.book.nameOf(profile)}
	}
	s.startLogin(c, p, nil)
}

// startTerminalLogin hands the login of p to a shell card, the only place a
// provider with terminalLogin runs one, and closes the dialog. Where there is no
// card to open it in, the dialog ends on the failure.
func (s *settingsScreen) startTerminalLogin(c *profileSettings, p backend.Profile) {
	f := &c.flow
	f.set(func(d *flowData) {
		*d = flowData{kind: flowLogin, open: true, fresh: true, step: stepWorking, working: i18n.T("settings.settingsProfiles.startingLogin"), target: p}
	})
	s.invalidate()
	go func() {
		command, err := c.provider.api(c.book.client).LoginCommand(s.ctx, p.Slug)
		switch {
		case err != nil:
			f.set(func(d *flowData) { d.step, d.failure = stepResult, backend.ErrorText(err) })
		case !c.runLogin(command):
			f.set(func(d *flowData) { d.step, d.failure = stepResult, s.noTerminal(c.book.server()) })
		default:
			f.set(func(d *flowData) { d.open = false })
		}
		s.invalidate()
	}()
}

// loginProgress takes one step of a login of the provider kind names on
// server's lich, as it reports it: the sign-in address while the CLI waits,
// then how it ended. The dialog shows the profiles of one lich at a time.
func (s *settingsScreen) loginProgress(server, kind string, ev backend.ProfileLogin) {
	c := s.providers.profiles(kind)
	if c == nil || c.book.server() != server {
		return
	}
	f := &c.flow
	d := f.view()
	mine := d.open && d.kind == flowLogin && d.target.Slug == ev.Profile
	switch {
	case !ev.Done:
		if mine && ev.URL != "" {
			f.set(func(d *flowData) { d.url = ev.URL })
		}
		if mine && ev.Code != "" {
			f.set(func(d *flowData) { d.deviceCode = ev.Code })
		}
		if mine && ev.Authenticating {
			f.set(func(d *flowData) { d.authenticating = true })
		}
	case !mine:
	case ev.Cancelled:
		f.set(func(d *flowData) { d.open = false })
	case !ev.LoggedIn:
		failure := ev.Error
		if failure == "" {
			failure = i18n.T("settings.settingsProfiles.loginFailed")
		}
		f.set(func(d *flowData) { d.step, d.failure = stepResult, failure })
	default:
		go s.finishLogin(c, d, ev)
	}
	s.invalidate()
}

// finishLogin reads who is logged in now, then brings the plugins that were
// asked for: they need the login, so they come last.
func (s *settingsScreen) finishLogin(c *profileSettings, d flowData, ev backend.ProfileLogin) {
	c.book.planChanged(d.target.Slug)
	s.reloadProfiles(c)
	account := ""
	if p, ok := c.book.find(d.target.Slug); ok {
		account = loggedInAs(p)
	}
	var results []backend.ProfilePluginResult
	if len(d.keys) > 0 {
		c.flow.set(func(d *flowData) { d.step, d.working = stepWorking, i18n.T("settings.settingsProfiles.installing") })
		s.invalidate()
		var err error
		if results, err = c.provider.api(c.book.client).InstallPlugins(s.ctx, d.target.Slug, d.keys); err != nil {
			ev.PluginError = backend.ErrorText(err)
		}
	}
	c.flow.set(func(d *flowData) {
		d.step, d.account, d.results, d.pluginNote = stepResult, account, results, ev.PluginError
	})
	s.invalidate()
}

// dismissFlow closes the dialog; a login still running is ended with it.
func (s *settingsScreen) dismissFlow(c *profileSettings, d flowData) {
	c.flow.set(func(data *flowData) { data.open = false })
	if d.kind == flowLogin && d.step != stepResult {
		go func() {
			if err := c.provider.api(c.book.client).CancelLogin(s.ctx, d.target.Slug); err != nil {
				log.Printf("settings: cancel login %s: %v", d.target.Slug, err)
			}
		}()
	}
}

// loginInTerminal ends the login lich runs and hands the same command to a
// shell card, for a browser lich's own flow cannot work with.
func (s *settingsScreen) loginInTerminal(c *profileSettings, d flowData) {
	go func() {
		command, err := c.provider.api(c.book.client).LoginCommand(s.ctx, d.target.Slug)
		if err != nil {
			s.failFlow(c, err)
			return
		}
		if !c.runLogin(command) {
			c.flow.set(func(d *flowData) { d.failure = s.noTerminal(c.book.server()) })
			s.invalidate()
			return
		}
		s.dismissFlow(c, d)
	}()
}
