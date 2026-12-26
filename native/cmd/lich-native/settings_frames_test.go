package main

import (
	"image"
	"testing"

	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

// settingsFrames is the Settings screen open on section, a "section/page"
// one opening that page, over a fake
// backend with Claude Code and Codex installed and on, framed the way the
// window frames it: its dialogs first, then the screen.
func settingsFrames(t *testing.T, section string) (*settingsScreen, *frameRig) {
	t.Helper()
	s, r, _ := settingsFramesOn(t, section)
	return s, r
}

// settingsFramesOn is settingsFrames with the fake backend it draws over, for
// a test that reads what a row stored.
func settingsFramesOn(t *testing.T, section string) (*settingsScreen, *frameRig, *sidebarBackend) {
	t.Helper()
	r := newFrameRig(rigWindow, nil)
	f, client := newSidebarBackend(t)
	twoInstalled(f)
	root := new(ui.Root)
	s := newSettingsScreen(t.Context(), client, root, r.invalidate)
	s.providers.book = newModel(client, r.invalidate).providers
	if err := s.providers.book.reload(t.Context()); err != nil {
		t.Fatal(err)
	}
	s.theme = &themePicker{toaster: new(ui.Toaster)}
	s.notify = newNotifier(t.Context(), client, nil, r.invalidate)
	s.open, s.section, s.page = true, parseSettingsSection(section), settingsPageOf(section)
	r.reading = s.providers.reading
	r.draw = func(gtx C, th *ui.Theme) {
		root.Layout(gtx, func(gtx C) D {
			s.layoutPatchNotesDialog(gtx, th)
			s.layoutProfileDialogs(gtx, th)
			if s.open {
				s.layout(gtx, th, openTabs)
			}
			return D{Size: gtx.Constraints.Max}
		})
	}
	return s, r, f
}

// TestAProjectLeavesOutWhatOnlyGlobalSets: a project's provider screen draws
// the rows it can change, Model among them, and leaves the global-only ones to
// one line at the foot, whose button opens Global where they are.
func TestAProjectLeavesOutWhatOnlyGlobalSets(t *testing.T) {
	s, r := settingsFrames(t, sectionProviders)
	s.providers.open, s.scope = claudeKind, "pg"
	r.settle(t)
	skip := i18n.T("settings.providerBinSettings.skipTitle")
	if r.shows(skip) || r.shows(i18n.T("settings.ultracodeSetting.title")) {
		t.Error("a project's screen drew a row only Global sets")
	}
	if !r.shows(i18n.T("settings.chatPrefSetting.modelTitle")) || !r.shows(i18n.T("settings.settingsRow.restGlobal")) {
		t.Fatalf("drawn: %s", r.drawn())
	}
	r.clickLabel(t, i18n.T("settings.settingsRow.openGlobal"))
	r.settle(t)
	if s.scope != "" || !r.shows(skip) {
		t.Errorf("Open Global left scope %q", s.scope)
	}
}

// TestAPageWithNothingAProjectSetsSaysSo: Sandbox is in a project's nav for
// its grants; where the machine cannot confine, every row left is global and
// the page is the foot alone.
func TestAPageWithNothingAProjectSetsSaysSo(t *testing.T) {
	s, r := settingsFrames(t, sectionSandbox)
	s.scope = "pg"
	r.settle(t)
	if r.shows(i18n.T("settings.sandboxSettings.confinedTitle")) || !r.shows(i18n.T("settings.settingsRow.allGlobal")) {
		t.Errorf("drawn: %s", r.drawn())
	}
}

// chatPrefFrames is the Claude Code screen over two profiles, Personal on Opus
// high and Work on Sonnet medium, with what the last chat offered.
func chatPrefFrames(t *testing.T) (*settingsScreen, *frameRig) {
	t.Helper()
	s, r, f := settingsFramesOn(t, sectionProviders)
	f.mu.Lock()
	f.settings["provider.claude.model.choices@"] = `[{"id":"opus","label":"Opus"},{"id":"sonnet","label":"Sonnet"},{"id":"haiku","label":"Haiku"}]`
	f.settings["provider.claude.model@"] = "opus"
	f.settings["provider.claude.thought_level.choices@"] = `[{"id":"low","label":"Low"},{"id":"medium","label":"Medium"},{"id":"high","label":"High"}]`
	f.settings["provider.claude.effort@"] = "high"
	f.mu.Unlock()
	if err := s.providers.book.reload(t.Context()); err != nil {
		t.Fatal(err)
	}
	book := newProfileBook(claudeProfileProvider, nil, r.invalidate, newPlanQuota(quotaReader(nil), r.invalidate))
	book.list = []backend.Profile{
		{Slug: personalProfile, Name: "Personal", Personal: true, LoggedIn: true, Email: "me@x.y", Plan: "max"},
		{Slug: "work", Name: "Work", LoggedIn: true, Email: "w@x.y", Plan: "team"},
	}
	book.loaded = true
	s.providers.claude.bind(book, nil)
	s.providers.claude.asked = true
	s.providers.claude.prefs = map[string]string{"provider.claude.model@work": "sonnet", "provider.claude.effort@work": "medium"}
	s.providers.open = claudeKind
	return s, r
}

// TestEachProfileShowsTheModelItsChatsStartOn: Global lists each profile with
// its own model and effort at the end of its account line, and a project born
// in Work follows Work's, not Personal's.
func TestEachProfileShowsTheModelItsChatsStartOn(t *testing.T) {
	s, r := chatPrefFrames(t)
	r.settle(t)
	writeShot(t, r, "providers-global.png")
	for _, label := range []string{"me@x.y · Max · no plugins · Opus High", "w@x.y · Team · no plugins · Sonnet Medium"} {
		if !r.shows(label) {
			t.Fatalf("no %q in: %s", label, r.drawn())
		}
	}
	s.scope = "pg"
	s.values = scopedValues{claudeProfileKey: {"pg": "work"}}
	s.providers.book.setProjectProfile("pg", claudeProfileKey, "work")
	r.settle(t)
	writeShot(t, r, "providers-project.png")
	for _, value := range []string{"Sonnet", "Medium"} {
		follows := i18n.T("settings.settingsRow.followsFrom", i18n.Args{"name": "Work", "value": value})
		if !r.shows(follows) {
			t.Errorf("no %q in: %s", follows, r.drawn())
		}
	}
}

// Crush's New chats rows wait for its first chat: a Crush below 1.2.0 has none
// to be born on them.
func TestCrushsChatPreferencesWaitForItsFirstChat(t *testing.T) {
	s, r, f := settingsFramesOn(t, sectionProviders)
	setDetected(f, []backend.DetectedProvider{{ID: "crush", Name: "Crush", Installed: true}})
	f.mu.Lock()
	f.settings["provider.crush.enabled@"] = "1"
	f.mu.Unlock()
	if err := s.providers.book.reload(t.Context()); err != nil {
		t.Fatal(err)
	}
	s.providers.open = "crush"
	r.settle(t)
	if !r.shows(i18n.T("settings.providerBinSettings.skipTitle")) {
		t.Fatalf("Crush's screen is not open: %s", r.drawn())
	}
	if r.shows(i18n.T("settings.chatPrefSetting.modelTitle")) {
		t.Fatalf("a Crush never opened in a chat has a model row: %s", r.drawn())
	}
	f.mu.Lock()
	f.settings["provider.crush.model.choices@"] = `[{"id":"fake/m1","label":"M1"}]`
	f.mu.Unlock()
	if err := s.providers.book.reload(t.Context()); err != nil {
		t.Fatal(err)
	}
	r.settle(t)
	if !r.shows(i18n.T("settings.chatPrefSetting.modelTitle")) {
		t.Errorf("no model row after its first chat: %s", r.drawn())
	}
}

// TestAProfileRowsMenuOpensFromItsDots: the ⋯ a profile row shows under the
// pointer stays while the pointer is on it, and a click opens the row's menu.
// The row once lost its hover to the button over it, hid the button, found the
// pointer again and drew it back, every frame: the cursor flickered and no
// click landed.
func TestAProfileRowsMenuOpensFromItsDots(t *testing.T) {
	_, r := chatPrefFrames(t)
	r.settle(t)
	// The name itself: the only clickable around it is the whole pane.
	name := r.glyphAt(t, "Work")
	r.hover(name)
	y := int(name.Y)
	dots := r.smallestClickIn(t, image.Rect(rigWindow.X/2, y-48, rigWindow.X, y+48))
	r.hover(dots)
	r.frames(4)
	if _, ok := r.smallestClickAt(dots.Round()); !ok {
		t.Fatal("the ⋯ went away under the pointer")
	}
	r.click(t, dots)
	r.settle(t)
	for _, item := range []string{i18n.T("settings.settingsProfilesView.rename"), i18n.T("settings.settingsProfilesView.prefs")} {
		if !r.shows(item) {
			t.Errorf("no %q after clicking the ⋯:\n%s", item, r.drawn())
		}
	}
	writeShot(t, r, "profile-menu.png")
	r.click(t, r.glyphAt(t, i18n.T("settings.settingsProfilesView.prefs")))
	r.settle(t)
	writeShot(t, r, "profile-prefs.png")
	if title := i18n.T("settings.settingsProfilesDialogs.prefsTitle", i18n.Args{"name": "Work"}); !r.shows(title) {
		t.Errorf("no %q after picking it in the menu:\n%s", title, r.drawn())
	}
}

// reading is whether a binary's check, its versions or a project's bin-off
// flag was asked and has not answered yet.
func (p *providerSettings) reading() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.projectOff.pending() || p.checks.pending() || p.versions.pending()
}

// pending is whether a key was asked and has no answer yet.
func (a *askOnce[V]) pending() bool {
	for key := range a.asked {
		if _, ok := a.got[key]; !ok {
			return true
		}
	}
	return false
}
