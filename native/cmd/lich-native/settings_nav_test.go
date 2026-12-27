package main

import (
	"fmt"
	"image"
	"image/color"
	"slices"
	"testing"

	"gioui.org/f32"
	"gioui.org/io/key"
	"gioui.org/io/pointer"

	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

var (
	// The square beside the scope's line, where the search's × stands once the
	// search holds it.
	navEndSquare = image.Rect(192, 8, 224, 36)
	navScopeName = image.Pt(60, 22)
)

func pressKey(r *frameRig, name key.Name, mods key.Modifiers) {
	r.router.Queue(key.Event{Name: name, Modifiers: mods, State: key.Press})
	r.frame()
	r.frame()
}

func TestEscapeGivesTheScopeBackBeforeItClosesSettings(t *testing.T) {
	for name, c := range map[string]struct {
		query   string
		unfocus bool
	}{
		"empty":                 {},
		"typed":                 {query: "font"},
		"empty, the focus gone": {unfocus: true},
		"typed, the focus gone": {query: "font", unfocus: true},
	} {
		t.Run(name, func(t *testing.T) {
			s, r := settingsFrames(t, sectionGeneral)
			r.settle(t)
			pressKey(r, "F", key.ModShortcut)
			s.nav.query.SetText(c.query)
			r.settle(t)
			if c.unfocus {
				r.router.Source().Execute(key.FocusCmd{})
				r.settle(t)
			}
			pressKey(r, key.NameEscape, 0)
			if !s.open || s.nav.searching() || !r.shows(i18n.T("settings.settingsNav.scopeGlobal")) {
				t.Fatalf("first Escape: open %v, searching %v:\n%s", s.open, s.nav.searching(), r.drawn())
			}
			pressKey(r, key.NameEscape, 0)
			if s.open {
				t.Error("the second Escape left Settings open")
			}
		})
	}
}

func TestTheSearchTakesTheScopesLine(t *testing.T) {
	global := i18n.T("settings.settingsNav.scopeGlobal")
	for name, open := range map[string]func(t *testing.T, r *frameRig){
		"Ctrl+F":     func(_ *testing.T, r *frameRig) { pressKey(r, "F", key.ModShortcut) },
		"its button": func(t *testing.T, r *frameRig) { r.click(t, r.smallestClickIn(t, navEndSquare)) },
	} {
		t.Run(name, func(t *testing.T) {
			s, r := settingsFrames(t, sectionGeneral)
			r.settle(t)
			open(t, r)
			r.settle(t)
			if r.shows(global) || !r.router.Source().Focused(&s.nav.query) {
				t.Fatalf("scope still there or the field unfocused:\n%s", r.drawn())
			}
			s.nav.query.SetText("font")
			r.settle(t)
			// the field's 8 and 28, then 8 to the first result
			if first, ok := r.smallestClickAt(image.Pt(20, 45)); !ok || first.Min.Y != 44 {
				t.Errorf("the first result starts at %v, want y 44", first.Min)
			}
			if r.shows(i18n.T("settings.settings.section.hotkeys")) || r.shows(i18n.T("settings.settings.section.help")) {
				t.Error("the nav or its foot stands beside the results")
			}
			r.click(t, r.smallestClickIn(t, navEndSquare))
			r.settle(t)
			if !r.shows(global) || s.nav.query.Len() != 0 || !s.open {
				t.Errorf("the × left query %q:\n%s", s.nav.query.Text(), r.drawn())
			}
		})
	}
}

func TestAProjectsNavHasOnlyWhatItCanChange(t *testing.T) {
	s, r := settingsFrames(t, sectionAppearance+"/terminal")
	r.settle(t)
	r.click(t, f32.Pt(float32(navScopeName.X), float32(navScopeName.Y)))
	r.settle(t)
	r.clickLabel(t, "lich-playground")
	r.settle(t)
	if s.scope != "pg" || s.section != defaultSection {
		t.Fatalf("scope %q on %q, want the project on %q", s.scope, s.section, defaultSection)
	}
	for _, key := range []string{"settings.settings.section.providers", "settings.settings.section.sandbox", "settings.settings.section.services"} {
		if !r.shows(i18n.T(key)) {
			t.Errorf("a project's nav lacks %s", key)
		}
	}
	for _, key := range []string{"settings.language.group", "settings.settings.section.hotkeys", "settings.settings.section.subagents", "settings.settings.section.updates"} {
		if r.shows(i18n.T(key)) {
			t.Errorf("a project's nav has %s", key)
		}
	}
}

func TestAResultAProjectHasNoPageForOpensInGlobal(t *testing.T) {
	s, r := settingsFrames(t, sectionProviders)
	s.scope = "pg"
	s.nav.query.SetText("copy on")
	r.settle(t)
	r.clickLabel(t, "Copy on select")
	if s.scope != "" || s.section != sectionAppearance || s.page != "terminal" {
		t.Errorf("scope %q on %q/%q, want Global on appearance/terminal", s.scope, s.section, s.page)
	}
}

func TestTheScopeMenuSaysOnlyWhatHelpsToChoose(t *testing.T) {
	s, r := settingsFrames(t, sectionProviders)
	s.values = scopedValues{sshAgentKey: {"pg": "true", "ij": "true"}, ghTokenKey: {"ij": "true"}}
	r.settle(t)
	r.click(t, f32.Pt(float32(navScopeName.X), float32(navScopeName.Y)))
	r.settle(t)
	for _, want := range []string{"1 changed", "2 changed", "lich-playground"} {
		if !r.shows(want) {
			t.Errorf("the menu lacks %q:\n%s", want, r.drawn())
		}
	}
	if r.shows(i18n.T("settings.settingsNav.thisComputer")) || r.shows("/work/lich-playground") {
		t.Errorf("This computer with no server, or a path on a row:\n%s", r.drawn())
	}
	if got := scopeDetail(openTabs[1]); got != "/work/lich-playground" {
		t.Errorf("the row's tooltip is %q", got)
	}
}

func TestTheScopeMenusNotesWithAServer(t *testing.T) {
	u, _, _ := boxSettings(t)
	s := u.settings
	remote := settingsProject{id: backend.Key("box", "p"), name: "api", path: "/srv/api", server: "devbox"}
	values := scopedValues{sshAgentKey: {remote.id: "true", "p": "true"}}
	for _, c := range []struct {
		entry        settingsProject
		note, detail string
	}{
		{settingsProject{}, "This computer", ""},
		{settingsProject{id: serverScope("box"), name: "devbox", path: "me@box"}, "", "me@box"},
		{remote, "devbox", "devbox\n/srv/api"},
		{settingsProject{id: "p", name: "repo"}, "1 changed", ""},
	} {
		if note, detail := s.scopeNote(c.entry, values), scopeDetail(c.entry); note != c.note || detail != c.detail {
			t.Errorf("%q: note %q, tooltip %q, want %q and %q", c.entry.id, note, detail, c.note, c.detail)
		}
	}
}

// The count on a nav row waits on nobody: it is drawn with no hue, amber
// being for a person waited on.
func TestTheNavsCountIsGray(t *testing.T) {
	s, r := settingsFrames(t, sectionProviders)
	s.scope, s.values = "pg", scopedValues{sshAgentKey: {"pg": "true"}}
	r.settle(t)
	if !r.shows("1") {
		t.Fatalf("no count on the nav:\n%s", r.drawn())
	}
	img := renderGrounded(t, r)
	for y := range img.Bounds().Dy() {
		for x := range int(settingsNavWidth) {
			red, _, blue, _ := img.At(x, y).RGBA()
			if int(red>>8)-int(blue>>8) > 40 {
				t.Fatalf("a colored pixel at %d,%d of the nav", x, y)
			}
		}
	}
}

// Global's page already says which project overrides a row, so only a
// project's nav counts: what that project changed.
func TestOnlyAProjectsNavCountsChanges(t *testing.T) {
	s, r := settingsFrames(t, sectionProviders)
	s.values = scopedValues{sshAgentKey: {"pg": "true"}}
	r.settle(t)
	if r.shows("1") {
		t.Errorf("Global's nav has a count:\n%s", r.drawn())
	}
	s.scope = "pg"
	r.settle(t)
	if !r.shows("1") {
		t.Errorf("the project's nav has no count:\n%s", r.drawn())
	}
}

func TestTheScopesLineTellsWhereTheScopeIs(t *testing.T) {
	for scope, want := range map[string]string{"pg": "/work/lich-playground", "": i18n.T("settings.settingsNav.scopeLabel")} {
		s, r := settingsFrames(t, sectionProviders)
		s.scope = scope
		r.settle(t)
		r.hover(f32.Pt(float32(navScopeName.X), float32(navScopeName.Y)))
		r.settle(t)
		if !r.shows(want) {
			t.Errorf("scope %q: no %q in the tooltip:\n%s", scope, want, r.drawn())
		}
	}
}

// A result a project cannot show opens in the Global of the project's own
// machine, this computer's only where that server has no such page.
func TestAResultAProjectCannotShowOpensInItsMachinesGlobal(t *testing.T) {
	u, _, _ := boxSettings(t)
	s := u.settings
	remote := settingsProject{id: backend.Key("box", "p"), name: "api", server: "devbox"}
	for name, c := range map[string]struct {
		hit  settingHit
		want string
	}{
		"a page it lacks":            {settingHit{section: sectionSubagents, title: "x"}, serverScope("box")},
		"a row it lacks":             {settingHit{section: sectionSandbox, title: i18n.T("settings.sandboxSettings.confinedTitle"), globalOnly: true}, serverScope("box")},
		"a page the server lacks":    {settingHit{section: sectionAppearance, title: "x"}, ""},
		"a provider row it lacks":    {settingHit{section: sectionProviders, title: i18n.T("settings.restoreSetting.title"), providerID: claudeKind, globalOnly: true}, serverScope("box")},
		"a provider row it has":      {settingHit{section: sectionProviders, title: i18n.T("settings.providerBinary.title"), providerID: claudeKind}, remote.id},
		"a chat preference":          {settingHit{section: sectionProviders, title: i18n.T("settings.chatPrefSetting.modelTitle"), providerID: claudeKind}, remote.id},
		"a row a project may change": {settingHit{section: sectionSandbox, title: i18n.T("settings.sandboxSettings.sshTitle")}, remote.id},
	} {
		s.show(remote.id, []settingsProject{{id: "p", name: "repo"}, remote})
		s.choose(C{}, c.hit)
		if s.scope != c.want {
			t.Errorf("%s: opened in %q, want %q", name, s.scope, c.want)
		}
	}
}

func TestAScopeWithoutTheOpenPageShowsTheProviderList(t *testing.T) {
	s, r := settingsFrames(t, sectionProviders)
	r.settle(t)
	s.providers.open = claudeKind
	r.settle(t)
	r.clickLabel(t, i18n.T("settings.settings.section.hotkeys"))
	r.settle(t)
	r.click(t, f32.Pt(float32(navScopeName.X), float32(navScopeName.Y)))
	r.settle(t)
	r.clickLabel(t, "lich-playground")
	r.settle(t)
	if s.section != sectionProviders || s.providers.open != "" {
		t.Errorf("on %q, provider %q's screen; want the list", s.section, s.providers.open)
	}
}

func TestALongScopeMenuFitsTheWindowAndScrolls(t *testing.T) {
	s, r := settingsFrames(t, sectionProviders)
	r.size = image.Pt(1000, 420)
	var projects []settingsProject
	for i := range 30 {
		projects = append(projects, settingsProject{id: fmt.Sprint("q", i), name: fmt.Sprint("proj", i)})
	}
	root := s.root
	r.draw = func(gtx C, th *ui.Theme) {
		root.Layout(gtx, func(gtx C) D {
			s.layout(gtx, th, projects)
			return D{Size: gtx.Constraints.Max}
		})
	}
	s.scope = "q29"
	r.settle(t)
	r.click(t, f32.Pt(float32(navScopeName.X), float32(navScopeName.Y)))
	r.settle(t)
	seen := func(name string) bool {
		box := s.nav.scopeMenu.Box()
		for _, n := range r.nodes() {
			if b := n.Desc.Bounds; n.Desc.Label == name && b.Dy() > 4 && b.Min.In(box) && b.Max.Y <= box.Max.Y+4 {
				return true
			}
		}
		return false
	}
	if box := s.nav.scopeMenu.Box(); box.Max.Y > 420 || !seen("proj29") {
		t.Fatalf("box %v, the current scope seen %v", box, seen("proj29"))
	}
	for range 40 {
		r.router.Queue(pointer.Event{Kind: pointer.Scroll, Source: pointer.Mouse, Position: f32.Pt(100, 200), Scroll: f32.Pt(0, -100)})
		r.frame()
	}
	r.settle(t)
	if !seen("proj0") {
		t.Error("the first project is out of the wheel's reach")
	}
	for range 40 {
		r.router.Queue(pointer.Event{Kind: pointer.Scroll, Source: pointer.Mouse, Position: f32.Pt(100, 200), Scroll: f32.Pt(0, 100)})
		r.frame()
	}
	r.settle(t)
	if !seen("proj29") {
		t.Error("the last project is out of the wheel's reach")
	}
}

// In a project the count is what the project changed; what turned up on the
// machine since the last visit is counted in Global.
func TestAProjectsCountLeavesOutWhatWasFound(t *testing.T) {
	s, r, _ := libraryFrames(t, sectionMCP)
	s.library.store.lib.Found[1].New = true
	s.scope = "pg"
	r.settle(t)
	if r.shows("1") {
		t.Errorf("a project's nav counts what was found:\n%s", r.drawn())
	}
}

// The menu's notes are text to read, on the active row too.
func TestTheScopeMenusNotesReadOnEveryRow(t *testing.T) {
	s, r := settingsFrames(t, sectionProviders)
	light := ui.Light
	r.theme.Palette, r.theme.Surface = light, light.Background
	s.values = scopedValues{sshAgentKey: {"pg": "true"}, ghTokenKey: {"ij": "true", "pg": "true"}}
	s.scope = "ij"
	r.settle(t)
	r.click(t, f32.Pt(float32(navScopeName.X), float32(navScopeName.Y)))
	r.settle(t)
	img := renderGrounded(t, r)
	for _, note := range []string{"1 changed", "2 changed"} {
		var box image.Rectangle
		for _, n := range r.nodes() {
			if n.Desc.Label == note {
				box = n.Desc.Bounds
			}
		}
		if box.Empty() {
			t.Fatalf("no %q:\n%s", note, r.drawn())
		}
		best := labelContrast(img, box)
		if best < 4.5 {
			t.Errorf("%q reads at %.2f:1", note, best)
		}
	}
}

// labelContrast is the best contrast a text label's first glyphs reach against
// its ground. The label's node reaches past them, so only the line's own box is
// sampled.
func labelContrast(img image.Image, box image.Rectangle) float64 {
	ground := color.NRGBAModel.Convert(img.At(box.Min.X-3, box.Min.Y+2)).(color.NRGBA)
	best := 1.0
	for y := box.Min.Y; y < box.Min.Y+14; y++ {
		for x := box.Min.X; x < box.Min.X+40; x++ {
			best = max(best, ui.Contrast(color.NRGBAModel.Convert(img.At(x, y)).(color.NRGBA), ground))
		}
	}
	return best
}

func TestSelectedResultPathReadsAsTheMenuNotesDo(t *testing.T) {
	s, r := settingsFrames(t, sectionProviders)
	light := ui.Light
	r.theme.Palette, r.theme.Surface = light, light.Background
	s.nav.query.SetText("editor font")
	r.settle(t)
	img := renderGrounded(t, r)
	var box image.Rectangle
	for _, n := range r.nodes() {
		if n.Desc.Label == "Appearance › Editor" {
			box = n.Desc.Bounds
		}
	}
	if box.Empty() {
		t.Fatalf("no path:\n%s", r.drawn())
	}
	if got := labelContrast(img, box); got < 4.5 {
		t.Errorf("the selected result's path reads at %.2f:1", got)
	}
}

func TestEveryResultPathIsItsNavGroupAndPage(t *testing.T) {
	var providers []launchProvider
	for _, kind := range kindsWhere(func(string) bool { return true }) {
		providers = append(providers, launchProvider{id: kind, name: kind})
	}
	paged := map[string]string{sectionGeneral: "General", sectionAppearance: "Appearance"}
	paths := map[string]string{
		sectionHotkeys: "General › Hotkeys", sectionEditor: "Appearance › Editor",
		sectionProviders: "Agents › Providers", sectionSubagents: "Agents › Subagents",
		sectionSkills: "Agents › Skills", sectionMCP: "Agents › MCP servers",
		sectionPlugins: "Agents › Plugins", sectionSandbox: "Agents › Sandbox",
		sectionChat: "Agents › Chat", sectionBrowser: "Agents › Browser",
		sectionVersionControl: "Workspace › Version Control", sectionServices: "Workspace › Services",
		sectionExtensions: "Marketplace › Extensions", sectionThemes: "Marketplace › Themes", sectionBots: "Marketplace › Bots", sectionServers: "Workspace › Servers",
		sectionUpdates: "Updates", sectionHelp: "Help",
	}
	for _, section := range settingsSections {
		for _, e := range section.rows {
			title, found := e.titleText(), false
			for _, h := range searchSettings(title, providers...) {
				if h.section != section.id || h.title != title || h.isSection {
					continue
				}
				found = true
				want := paths[section.id]
				switch {
				case h.providerID != "":
					want = "Providers › " + h.group
				case paged[section.id] != "":
					want = paged[section.id] + " › " + h.group
				case want == title:
					want = ""
				}
				if got := h.path(); got != want {
					t.Errorf("%s / %s: path %q, want %q", section.id, title, got, want)
				}
			}
			if !found {
				t.Errorf("%s / %s is not found by its own title", section.id, title)
			}
		}
		for _, h := range searchSettings(section.label()) {
			if h.isSection && h.path() != "" {
				t.Errorf("%s: the section as a result has the path %q", section.id, h.path())
			}
		}
	}
}

// A server out of reach keeps its project's tab: nothing on it may land in
// this computer's Global instead of the server's.
func TestAServerOutOfReachNeverSendsItsProjectToThisComputer(t *testing.T) {
	remote := settingsProject{id: backend.Key("box", "p"), name: "api", server: "devbox"}
	for _, how := range []string{"click", "enter", "open global"} {
		t.Run(how, func(t *testing.T) {
			u, local, box := boxSettings(t)
			done := make(chan struct{})
			t.Cleanup(func() { close(done) })
			go func() {
				for {
					select {
					case <-local.calls:
					case <-box.calls:
					case <-done:
						return
					}
				}
			}()
			s := u.settings
			r := newFrameRig(rigWindow, nil)
			root := new(ui.Root)
			s.root, s.invalidate = root, r.invalidate
			r.draw = func(gtx C, th *ui.Theme) {
				root.Layout(gtx, func(gtx C) D {
					s.layout(gtx, th, []settingsProject{remote})
					return D{Size: gtx.Constraints.Max}
				})
			}
			s.show(remote.id, []settingsProject{remote})
			s.section = sectionSandbox
			r.frames(6)
			openGlobal := i18n.T("settings.settingsRow.openGlobal")
			button := r.at(t, openGlobal)
			u.model.setServerReconnecting("box", true)
			switch how {
			case "open global":
				r.queueClick(button)
				r.frames(4)
				if r.shows(openGlobal) {
					t.Error("Open Global is still offered")
				}
			default:
				pressKey(r, "F", key.ModShortcut)
				s.nav.query.SetText(i18n.T("settings.sandboxSettings.confinedTitle"))
				r.frames(3)
				if hits := s.searchHits(); len(hits) != 0 {
					t.Errorf("offered: %+v", hits)
				}
				if how == "enter" {
					pressKey(r, key.NameReturn, 0)
				} else {
					r.queueClick(f32.Pt(60, 60))
				}
				r.frames(4)
			}
			if s.scope != remote.id || s.machine().Server() != "box" {
				t.Errorf("scope %q writes to %q", s.scope, s.machine().Server())
			}
		})
	}
}

func TestAServerOutOfReachKeepsOnlyWhatItsProjectCanOpen(t *testing.T) {
	u, _, _ := boxSettings(t)
	s := u.settings
	remote := settingsProject{id: backend.Key("box", "p"), name: "api", server: "devbox"}
	s.show(remote.id, []settingsProject{remote})
	u.model.setServerReconnecting("box", true)
	for title, c := range map[string]struct {
		offered bool
		scope   string
	}{
		i18n.T("settings.settings.section.subagents"):         {false, remote.id},
		i18n.T("settings.sandboxSettings.confinedTitle"):      {false, remote.id},
		i18n.T("settings.sandboxSettings.sshTitle"):           {true, remote.id},
		i18n.T("settings.settingsAppearance.editorFontTitle"): {true, ""},
	} {
		s.scope = remote.id
		s.nav.query.SetText(title)
		offered := slices.ContainsFunc(s.searchHits(), func(h settingHit) bool { return h.title == title })
		s.choose(C{}, searchSettings(title)[0])
		if offered != c.offered || s.scope != c.scope {
			t.Errorf("%s: offered %v, opened in %q", title, offered, s.scope)
		}
	}
}

// Japanese and Korean give a provider's profile row and its list one title.
func TestARowOnlyGlobalHasIsNotTakenForItsNamesake(t *testing.T) {
	defer i18n.SetCurrent(i18n.EN)
	for _, locale := range []i18n.Locale{i18n.JA, i18n.KO} {
		i18n.SetCurrent(locale)
		s, _ := settingsFrames(t, sectionProviders)
		title := i18n.T("settings.settingsProfiles.profilesTitle")
		var got []string
		for _, h := range searchSettings(title, launchProvider{id: claudeKind, name: "Claude Code"}) {
			if h.title != title || h.providerID != claudeKind {
				continue
			}
			s.scope = "pg"
			s.choose(C{}, h)
			got = append(got, s.scope)
		}
		if want := []string{"pg", ""}; !slices.Equal(got, want) {
			t.Errorf("%s: %q opened in %q, want %q", locale, title, got, want)
		}
	}
}
