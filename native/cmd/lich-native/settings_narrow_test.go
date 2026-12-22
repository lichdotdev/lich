package main

import (
	"image"
	"slices"
	"strconv"
	"testing"

	"gioui.org/f32"
	"gioui.org/font"
	"gioui.org/io/input"
	"gioui.org/io/pointer"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

// narrowIsland is Settings' island in a 900 wide window, the sidebar open.
const narrowIsland = 598

func narrowThemes(t *testing.T, th *ui.Theme) (*settingsScreen, *frameRig) {
	t.Helper()
	s, r, _ := themesFrames(t)
	imported := customTheme("rose-test", "Rose Test")
	imported.Source = &backend.ThemeSource{}
	s.theme.look.themes = append(s.theme.look.themes, themeEntry{def: imported})
	s.theme.view.Selected = themesViewInstalled
	r.theme, r.size = th, image.Pt(narrowIsland, 800)
	return s, r
}

func narrowExtensions(t *testing.T, th *ui.Theme) (*settingsScreen, *frameRig) {
	t.Helper()
	s, r := settingsFrames(t, sectionExtensions)
	s.extensions.store = new(extensionStore)
	s.extensions.store.setStatus(backend.Extension{ID: "a", Name: "Board", Status: api.ExtensionRunning, Release: "v1.0.0"})
	s.extensions.view.Selected = extensionsViewInstalled
	r.theme, r.size = th, image.Pt(narrowIsland, 800)
	return s, r
}

// wholeButton fails unless the button labeled label stands whole in the island.
func wholeButton(t *testing.T, th *ui.Theme, r *frameRig, label string, trailing bool) {
	t.Helper()
	b := th.Button(new(ui.Clickable), label)
	b.Variant, b.Size = ui.VariantSecondary, ui.SizeSM
	if trailing {
		b.TrailingIcon = icSettingsOpens
	} else {
		b.Icon = icRefresh
	}
	want := drawn(b.Layout, 5000).X
	got, ok := r.smallestClickAt(r.glyph(t, label))
	if !ok || got.Dx() < want || got.Max.X > narrowIsland {
		t.Errorf("%q drawn in %v, want %d wide inside %d", label, got, want, narrowIsland)
	}
}

func TestTheTitleLineKeepsItsActionsWholeInANarrowWindow(t *testing.T) {
	eachLanguage(t, func(t *testing.T, th *ui.Theme) {
		t.Run("themes", func(t *testing.T) {
			_, r := narrowThemes(t, th)
			r.settle(t)
			wholeButton(t, th, r, i18n.T("settings.themePicker.checkUpdates"), false)
			wholeButton(t, th, r, i18n.T("settings.themesPage.installFrom"), true)
		})
		t.Run("extensions", func(t *testing.T) {
			_, r := narrowExtensions(t, th)
			r.settle(t)
			wholeButton(t, th, r, i18n.T("settings.extensionsSettings.checkUpdates"), false)
			wholeButton(t, th, r, i18n.T("settings.extensionsSettings.openFolder"), false)
			wholeButton(t, th, r, i18n.T("settings.extensionsSettings.installFrom"), true)
		})
	})
}

func TestTheThemeInUseKeepsItsNameAndSwitchInANarrowWindow(t *testing.T) {
	eachLanguage(t, func(t *testing.T, th *ui.Theme) {
		_, r := narrowThemes(t, th)
		r.settle(t)
		name := th.Text(themeHeroName, i18n.T("settings.themePicker.system")).Weight(font.SemiBold)
		follow := th.Text(ui.TextXS, i18n.T("settings.settingsTheme.autoLightDark"))
		for _, l := range []ui.LabelStyle{name, follow} {
			want := drawn(l.Layout, 5000).X
			i := slices.IndexFunc(r.nodes(), func(n input.SemanticNode) bool { return n.Desc.Label == l.Text })
			if i < 0 {
				t.Errorf("%q is not drawn", l.Text)
				continue
			}
			if got := r.nodes()[i].Desc.Bounds; got.Dx() < want || got.Min.X+want > narrowIsland {
				t.Errorf("%q drawn in %v, want %d wide inside %d", l.Text, got, want, narrowIsland)
			}
		}
	})
}

func TestARowsTitleWrapsInsteadOfBeingCut(t *testing.T) {
	th := shapingTheme()
	long := "Las sesiones nuevas se abren como"
	for name, w := range map[string]func(string) func(C) D{
		"setting": func(title string) func(C) D {
			return func(gtx C) D { return settingRow{title: title}.text(gtx, th) }
		},
		"hotkey": func(title string) func(C) D {
			return func(gtx C) D { return hotkeyName(gtx, th, title, nil, "") }
		},
	} {
		if one, two := drawn(w("Las"), 150).Y, drawn(w(long), 150).Y; two <= one {
			t.Errorf("%s: a long title is %d tall, a short one %d: cut, not wrapped", name, two, one)
		}
	}
}

// scrollPane scrolls the pane down and reports that it moved.
func scrollPane(t *testing.T, s *settingsScreen, r *frameRig) {
	t.Helper()
	r.settle(t)
	r.router.Queue(pointer.Event{Kind: pointer.Scroll, Source: pointer.Mouse, Position: f32.Pt(400, 250), Scroll: f32.Pt(0, 150)})
	r.settle(t)
	if p := s.pane.Position; p.First == 0 && p.Offset == 0 {
		t.Fatalf("nothing to scroll:\n%s", r.drawn())
	}
}

func wantTop(t *testing.T, s *settingsScreen) {
	t.Helper()
	if p := s.pane.Position; p.First != 0 || p.Offset != 0 {
		t.Errorf("the other tab opened at row %d, %d down, want its top", p.First, p.Offset)
	}
}

func TestAnotherTabOpensAtItsTop(t *testing.T) {
	t.Run("themes", func(t *testing.T) {
		s, r, _ := themesFrames(t)
		r.size = image.Pt(900, 300)
		scrollPane(t, s, r)
		r.clickLabel(t, i18n.T("settings.themesPage.installedTab"))
		r.settle(t)
		wantTop(t, s)
	})
	t.Run("extensions", func(t *testing.T) {
		s, r := narrowExtensions(t, shapingTheme())
		for _, id := range []string{"b", "c", "d", "e", "f", "g"} {
			s.extensions.store.setStatus(backend.Extension{ID: id, Name: id, Status: api.ExtensionRunning})
		}
		s.extensions.catalog = newCatalogStore(nil, r.invalidate)
		catalog := testCatalog()
		for i := range 12 {
			e := catalog.Catalog.Extensions[0]
			e.ID = "fill" + strconv.Itoa(i)
			catalog.Catalog.Extensions = append(catalog.Catalog.Extensions, e)
		}
		s.extensions.catalog.set(catalog)
		s.extensions.view.Selected = extensionsViewCatalog
		r.size = image.Pt(900, 300)
		scrollPane(t, s, r)
		r.clickLabel(t, i18n.T("settings.extensionsSettings.installedTab"))
		r.settle(t)
		wantTop(t, s)
	})
}

func TestAFolderThatWontOpenSaysSoOverTheScrolledList(t *testing.T) {
	s, r := narrowExtensions(t, shapingTheme())
	for _, id := range []string{"b", "c", "d"} {
		s.extensions.store.setStatus(backend.Extension{ID: id, Name: id, Status: api.ExtensionRunning})
	}
	r.size = image.Pt(900, 300)
	scrollPane(t, s, r)
	s.extensions.with(func(x *extensionTasks) { x.err = extensionError{errAtFolder, "permission denied"} })
	r.settle(t)
	i := slices.IndexFunc(r.nodes(), func(n input.SemanticNode) bool { return n.Desc.Label == "permission denied" })
	if i < 0 || r.nodes()[i].Desc.Bounds.Min.Y < 36 || r.nodes()[i].Desc.Bounds.Max.Y > r.size.Y {
		t.Errorf("the error is off screen:\n%s", r.drawn())
	}
}

func TestExtensionsOpenedBeforeTheListLandsMovesToWhatIsInstalled(t *testing.T) {
	late := func(t *testing.T) (*settingsScreen, *frameRig) {
		s, r := settingsFrames(t, sectionGeneral)
		s.extensions.store = new(extensionStore)
		s.openSection(sectionExtensions)
		r.settle(t)
		return s, r
	}
	land := func(s *settingsScreen, r *frameRig) {
		s.extensions.store.land([]backend.Extension{{ID: "a", Name: "Late", Status: api.ExtensionRunning}})
		r.invalidate()
		r.settle(t)
	}
	t.Run("nothing chosen", func(t *testing.T) {
		s, r := late(t)
		land(s, r)
		if s.extensions.view.Selected != extensionsViewInstalled {
			t.Error("stayed on the catalog with an extension installed")
		}
	})
	t.Run("a tab chosen", func(t *testing.T) {
		s, r := late(t)
		r.clickLabel(t, i18n.T("settings.extensionsSettings.installedTab"))
		r.clickLabel(t, i18n.T("settings.extensionsSettings.catalog.title"))
		land(s, r)
		if s.extensions.view.Selected != extensionsViewCatalog {
			t.Error("the list landing moved the tab the person chose")
		}
	})
}

func TestTheThemePreviewsComposerStandsOnItsIsland(t *testing.T) {
	// Catppuccin, Eldritch and Rosé Pine publish a card equal to the sidebar.
	p := ui.Dark
	p.Card = p.Sidebar
	if got := previewComposerFill(p); got == p.Sidebar {
		t.Errorf("the composer's fill is the island's, %v", got)
	}
}
