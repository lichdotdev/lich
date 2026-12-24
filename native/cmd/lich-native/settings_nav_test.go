package main

import (
	"image"
	"testing"

	"gioui.org/f32"
	"gioui.org/io/key"

	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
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
