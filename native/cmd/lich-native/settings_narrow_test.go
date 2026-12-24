package main

import (
	"fmt"
	"image"
	"slices"
	"testing"

	"gioui.org/f32"
	"gioui.org/io/input"
	"gioui.org/io/pointer"
	"gioui.org/layout"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

// narrowIsland is Settings' island in a 900 wide window, the sidebar open.
const narrowIsland = 598

// wideSidebarIsland is the island in a 900 wide window with the sidebar
// dragged out to 338.
const wideSidebarIsland = 500

// wholeButtons fails unless every button labeled is drawn inside the island
// as wide as on a wide screen.
func wholeButtons(t *testing.T, r *frameRig, labels ...string) {
	t.Helper()
	narrow := r.size
	widths := func() (out []int) {
		r.settle(t)
		for _, l := range labels {
			b, _ := r.smallestClickAt(r.glyph(t, l))
			out = append(out, b.Dx())
			if r.size == narrow && b.Max.X > narrow.X {
				t.Errorf("%q drawn in %v, past %d", l, b, narrow.X)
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
		t.Errorf("buttons %q are %v wide, want %v", labels, got, want)
	}
}

func TestTheMarketplaceKeepsItsButtonsWholeInANarrowWindow(t *testing.T) {
	eachLanguage(t, func(t *testing.T, th *ui.Theme) {
		for _, width := range []int{narrowIsland, wideSidebarIsland} {
			t.Run(fmt.Sprint("themes ", width), func(t *testing.T) {
				s, r, _ := themesFrames(t)
				imported := customTheme("rose-test", "Rose Test")
				imported.Source = &backend.ThemeSource{}
				imported.Latest = &backend.ThemeLatest{Version: "1.1.0"}
				s.theme.look.themes = append(s.theme.look.themes, themeEntry{def: imported})
				r.theme, r.size = th, image.Pt(width, 1600)
				r.settle(t)
				wholeButtons(t, r, i18n.T("settings.themePicker.checkUpdates"), i18n.T("settings.themesPage.installFrom"),
					i18n.T("settings.themesPage.use"), i18n.T("settings.themesPage.update"), i18n.T("settings.importThemeDialog.install"))
			})
			t.Run(fmt.Sprint("extensions ", width), func(t *testing.T) {
				s, r := settingsFrames(t, sectionExtensions)
				s.extensions.store = new(extensionStore)
				s.extensions.store.setStatus(backend.Extension{ID: "a", Name: "Board", Status: api.ExtensionRunning, Release: "v1.0.0", Latest: "v1.1.0"})
				s.extensions.catalog = newCatalogStore(nil, r.invalidate)
				s.extensions.catalog.set(testCatalog())
				r.theme, r.size = th, image.Pt(width, 1600)
				r.settle(t)
				wholeButtons(t, r, i18n.T("settings.extensionsSettings.checkUpdates"), i18n.T("settings.extensionsSettings.installFrom"),
					i18n.T("settings.market.reviewUpdate"), i18n.T("settings.market.reviewInstall"))
			})
		}
	})
}

// A page a row opens starts at its top, however far the list was scrolled.
func TestADetailPageOpensAtItsTop(t *testing.T) {
	s, r := settingsFrames(t, sectionExtensions)
	s.extensions.store = new(extensionStore)
	for _, id := range []string{"a", "b", "c", "d", "e", "f", "g"} {
		s.extensions.store.setStatus(backend.Extension{ID: id, Name: id, Status: api.ExtensionRunning})
	}
	r.size = image.Pt(900, 300)
	r.settle(t)
	r.router.Queue(pointer.Event{Kind: pointer.Scroll, Source: pointer.Mouse, Position: f32.Pt(400, 250), Scroll: f32.Pt(0, 150)})
	r.settle(t)
	if p := s.pane.Position; p.First == 0 && p.Offset == 0 {
		t.Fatalf("nothing to scroll:\n%s", r.drawn())
	}
	s.showExtension("g")
	r.settle(t)
	if p := s.pane.Position; p.First != 0 || p.Offset != 0 {
		t.Errorf("the page opened at row %d, %d down, want its top", p.First, p.Offset)
	}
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

// Back from a detail page leaves the list where it was.
func TestBackFromADetailPageKeepsThePlaceInTheList(t *testing.T) {
	names := []string{"a1", "b2", "c3", "d4", "e5", "f6", "g7", "h8", "i9"}
	pages := map[string]func(t *testing.T) (*settingsScreen, *frameRig, string){
		"extensions": func(t *testing.T) (*settingsScreen, *frameRig, string) {
			s, r := settingsFrames(t, sectionExtensions)
			s.extensions.store = new(extensionStore)
			for _, id := range names {
				s.extensions.store.setStatus(backend.Extension{ID: id, Name: id, Status: api.ExtensionRunning})
			}
			return s, r, i18n.T("settings.settings.section.extensions")
		},
		"themes": func(t *testing.T) (*settingsScreen, *frameRig, string) {
			s, r, f := themesFrames(t)
			for _, id := range names {
				f.themes = append(f.themes, customTheme(id, id))
			}
			if err := s.theme.look.load(); err != nil {
				t.Fatal(err)
			}
			return s, r, i18n.T("settings.themesPage.title")
		},
	}
	for name, page := range pages {
		t.Run(name, func(t *testing.T) {
			s, r, back := page(t)
			r.size = image.Pt(900, 300)
			r.settle(t)
			r.router.Queue(pointer.Event{Kind: pointer.Scroll, Source: pointer.Mouse, Position: f32.Pt(400, 250), Scroll: f32.Pt(0, 250)})
			r.settle(t)
			was := s.pane.Position
			if was.First == 0 && was.Offset == 0 {
				t.Fatalf("nothing to scroll:\n%s", r.drawn())
			}
			var row string
			for _, id := range names {
				if i := slices.IndexFunc(r.nodes(), func(n input.SemanticNode) bool {
					b := n.Desc.Bounds
					return n.Desc.Label == id && b.Min.Y > 60 && b.Min.Y < 270
				}); i >= 0 {
					row = id
					break
				}
			}
			if row == "" {
				t.Fatalf("no row in view:\n%s", r.drawn())
			}
			r.clickLabel(t, row)
			r.settle(t)
			if p := s.pane.Position; p.First != 0 || p.Offset != 0 {
				t.Errorf("the detail opened at row %d, %d down, want its top", p.First, p.Offset)
			}
			// The way back, not the menu's entry of the same name.
			i := slices.IndexFunc(r.nodes(), func(n input.SemanticNode) bool { return n.Desc.Label == back && n.Desc.Bounds.Min.X > 250 })
			if i < 0 {
				t.Fatalf("no way back:\n%s", r.drawn())
			}
			r.click(t, layout.FPt(r.nodes()[i].Desc.Bounds.Min.Add(image.Pt(2, 2))))
			r.settle(t)
			if p := s.pane.Position; p.First != was.First || p.Offset != was.Offset {
				t.Errorf("back at row %d, %d down, want row %d, %d down", p.First, p.Offset, was.First, was.Offset)
			}
		})
	}
}

// A narrow page's text stands 16 from the menu's line; the right keeps its 8
// and the scrollbar.
func TestTheNarrowMarketplaceStandsSixteenFromItsMenu(t *testing.T) {
	const width = 500
	s, r := settingsFrames(t, sectionExtensions)
	s.extensions.store = new(extensionStore)
	r.draw = func(gtx C, th *ui.Theme) { s.marketPage(gtx, th.On(th.Sidebar)) }
	r.size = image.Pt(width, 600)
	r.settle(t)
	bounds := func(label string) image.Rectangle {
		i := slices.IndexFunc(r.nodes(), func(n input.SemanticNode) bool { return n.Desc.Label == label })
		if i < 0 {
			t.Fatalf("no %q:\n%s", label, r.drawn())
		}
		return r.nodes()[i].Desc.Bounds
	}
	if left := bounds(i18n.T("settings.settings.section.extensions")).Min.X; left != 16 {
		t.Errorf("the title stands %d from the left, want 16", left)
	}
	button, ok := r.smallestClickAt(bounds(i18n.T("settings.extensionsSettings.installFrom")).Min.Add(image.Pt(2, 2)))
	if !ok {
		t.Fatal("Install from… takes no click")
	}
	if right := width - button.Max.X; right != narrowRight {
		t.Errorf("Install from… stands %d from the right, want %d", right, narrowRight)
	}
}

// narrowRight is the narrow page's right margin with the scrollbar's width.
const narrowRight = 20
