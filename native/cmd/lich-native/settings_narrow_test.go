package main

import (
	"fmt"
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
	width := r.size.X
	b := th.Button(new(ui.Clickable), label)
	b.Variant, b.Size = ui.VariantSecondary, ui.SizeSM
	if trailing {
		b.TrailingIcon = icSettingsOpens
	} else {
		b.Icon = icRefresh
	}
	want := drawn(b.Layout, 5000).X
	got, ok := r.smallestClickAt(r.glyph(t, label))
	if !ok || got.Dx() < want || got.Max.X > width {
		t.Errorf("%q drawn in %v, want %d wide inside %d", label, got, want, width)
	}
}

// wideSidebarIsland is the island in a 900 wide window with the sidebar
// dragged out to 338.
const wideSidebarIsland = 500

// wholeTabs fails unless every tab is drawn as wide as on a wide screen.
func wholeTabs(t *testing.T, r *frameRig, labels ...string) {
	t.Helper()
	narrow := r.size
	widths := func() (out []int) {
		r.settle(t)
		for _, l := range labels {
			b, _ := r.smallestClickAt(r.glyph(t, l))
			out = append(out, b.Dx())
			if r.size == narrow && b.Max.X > narrow.X {
				t.Errorf("tab %q drawn in %v, past %d", l, b, narrow.X)
			}
		}
		return out
	}
	got := widths()
	r.size = image.Pt(3000, narrow.Y)
	want := widths()
	r.size = narrow
	r.settle(t)
	if !slices.Equal(got, want) {
		t.Errorf("tabs %q are %v wide, want %v", labels, got, want)
	}
}

func TestTheTitleLineKeepsItsActionsWholeInANarrowWindow(t *testing.T) {
	eachLanguage(t, func(t *testing.T, th *ui.Theme) {
		for _, width := range []int{narrowIsland, wideSidebarIsland} {
			t.Run(fmt.Sprint("themes ", width), func(t *testing.T) {
				_, r := narrowThemes(t, th)
				r.size.X = width
				r.settle(t)
				wholeButton(t, th, r, i18n.T("settings.themePicker.checkUpdates"), false)
				wholeButton(t, th, r, i18n.T("settings.themesPage.installFrom"), true)
				wholeTabs(t, r, i18n.T("settings.themesPage.catalogTab"), i18n.T("settings.themesPage.installedTab"))
			})
			t.Run(fmt.Sprint("extensions ", width), func(t *testing.T) {
				_, r := narrowExtensions(t, th)
				r.size.X = width
				r.settle(t)
				wholeButton(t, th, r, i18n.T("settings.extensionsSettings.checkUpdates"), false)
				wholeButton(t, th, r, i18n.T("settings.extensionsSettings.openFolder"), false)
				wholeButton(t, th, r, i18n.T("settings.extensionsSettings.installFrom"), true)
				wholeTabs(t, r, i18n.T("settings.extensionsSettings.installedTab"), i18n.T("settings.extensionsSettings.catalog.title"))
			})
		}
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

// The nav's scrollbar stands in the gap beside its rows, so a row answers a
// click up to its own right edge.
func TestTheNavsScrollbarStandsBesideItsRows(t *testing.T) {
	s, r := settingsFrames(t, sectionProviders)
	r.size = image.Pt(narrowIsland, 420)
	r.settle(t)
	label := sectionByID(sectionGeneral).pages[0]
	row, ok := r.smallestClickAt(r.glyph(t, sectionByID(sectionGeneral).only(label).label()))
	if !ok {
		t.Fatalf("no row to click:\n%s", r.drawn())
	}
	r.click(t, f32.Pt(float32(row.Max.X-3), float32((row.Min.Y+row.Max.Y)/2)))
	if s.section != sectionGeneral {
		t.Errorf("a click at the row's right edge left %q open", s.section)
	}
}

func TestASignInStateIsNeverCutForThePathNotice(t *testing.T) {
	eachLanguage(t, func(t *testing.T, th *ui.Theme) {
		for _, width := range []int{narrowIsland, 1138} {
			quota := newQuotaRig()
			quota.set([]backend.QuotaPlan{{Provider: codexKind, Status: "signed-out"}}, nil)
			defer quota.q.watch("")()
			waitChanged(t, quota.changed)
			s, r := settingsFrames(t, sectionProviders)
			s.footer = &footer{quota: quota.q}
			s.providers.mu.Lock()
			s.providers.versions.put(codexKind+"\x00", binVersions{version: "1.0.0", onPath: []backend.ProviderBinary{{Path: "/opt/codex", Version: "0.9.0"}}})
			s.providers.mu.Unlock()
			r.theme, r.size = th, image.Pt(width, 800)
			r.settle(t)
			status := i18n.T("env.providerSummary.signedOut")
			notice := i18n.T("settings.settingsProviders.otherVersionsOnPath")
			shown := false
			for _, n := range r.nodes() {
				if l := n.Desc.Label; l == status || l == notice {
					shown = shown || l == notice
					if want := drawn(th.Text(ui.TextXS, l).Layout, 5000).X; n.Desc.Bounds.Dx() < want {
						t.Errorf("at %d, %q is cut: %d of %d", width, l, n.Desc.Bounds.Dx(), want)
					}
				}
			}
			if !r.shows(status) || width == 1138 && !shown {
				t.Errorf("at %d the row lacks its state or, with room, its notice:\n%s", width, r.drawn())
			}
		}
	})
}

// Under the cover, the theme in use reads like the cards below it: the
// preview the card's whole width, the text on their line.
func TestTheStackedThemeInUseFillsItsCard(t *testing.T) {
	th := shapingTheme()
	at := func(width int) (name, other image.Point) {
		_, r := narrowThemes(t, th)
		r.size = image.Pt(width, 900)
		r.settle(t)
		return r.glyph(t, i18n.T("settings.themePicker.system")), r.glyph(t, "Rose Test")
	}
	narrow, other := at(660)
	if narrow.X != other.X {
		t.Errorf("the name in use starts at %d, a card's at %d", narrow.X, other.X)
	}
	wide, _ := at(700)
	// 40 more across is 25 more of a 16:10 preview.
	if got := wide.Y - narrow.Y; got < 24 || got > 26 {
		t.Errorf("40 more width moved the name down %d, want the preview's 25", got)
	}
}

// The reason a folder would not open is at the end of the line.
func TestAFolderErrorWrapsInsteadOfBeingCut(t *testing.T) {
	th := shapingTheme()
	tall := func(text string) int {
		return drawn(func(gtx C) D {
			return withErrorLine(gtx, th, text, ui.Space(4), func(C) D { return D{} })
		}, 300).Y
	}
	long := "open folder: exec: \"xdg-open\": executable file not found in $PATH, install xdg-utils and try again"
	if one, two := tall("open folder"), tall(long); two <= one {
		t.Errorf("a long error is %d tall, a short one %d: cut, not wrapped", two, one)
	}
}

func TestThePreviewSidebarsNamesStandInTheMiddleOfTheirRows(t *testing.T) {
	r := newFrameRig(image.Pt(170, 200), func(gtx C, th *ui.Theme) { previewSidebar(gtx, th, ui.Dark) })
	r.frame()
	// A label's node runs on past its text, so the row is judged by its top.
	line := drawn(r.theme.Text(previewSmall, "New").Layout, 5000).Y
	names := []string{i18n.T("sidebar.sessionSidebar.newSessionButton")}
	for _, s := range previewSessions {
		names = append(names, i18n.T(s.nameKey))
	}
	for i, name := range names {
		n := slices.IndexFunc(r.nodes(), func(n input.SemanticNode) bool { return n.Desc.Label == name })
		if n < 0 {
			t.Fatalf("%q not drawn:\n%s", name, r.drawn())
		}
		b := r.nodes()[n].Desc.Bounds
		middle := int(previewSidePad) + i*int(previewRowH) + int(previewRowH)/2
		if got := b.Min.Y + line/2; got < middle-1 || got > middle+1 {
			t.Errorf("%q drawn from %d, %d tall, want centred on %d", name, b.Min.Y, line, middle)
		}
	}
}
