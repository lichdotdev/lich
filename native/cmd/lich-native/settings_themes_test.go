package main

import (
	"cmp"
	"image"
	"slices"
	"strings"
	"testing"

	"gioui.org/f32"
	"gioui.org/font"
	"gioui.org/io/input"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

func testThemeCatalog() backend.ThemeCatalog {
	night := customTheme("moss-night", "Moss Night")
	night.Pair = "moss-day"
	day := customTheme("moss-day", "Moss Day")
	day.Scheme, day.Pair = themeSchemeLight, "moss-night"
	ember := customTheme("ember", "Ember")
	return backend.ThemeCatalog{Packs: []backend.ThemeCatalogPack{
		{ID: "moss", Name: "Moss", Publisher: "lichdotdev", Description: "Green and soft", Stars: 3, Version: "1.0.0",
			Updated: "2026-10-01T00:00:00Z", Repo: "https://github.com/lichdotdev/moss-lich", Themes: []backend.Theme{day, night}},
		{ID: "ember", Name: "Ember", Publisher: "someone", Description: "Warm, for the late hours", Stars: 9, Version: "2.0.0",
			Updated: "2026-11-01T00:00:00Z", Repo: "https://github.com/someone/ember", Themes: []backend.Theme{ember}},
	}}
}

func packIDs(packs []themePack) []string {
	out := make([]string, len(packs))
	for i, p := range packs {
		out[i] = p.def.ID
	}
	return out
}

func TestAThemeWhoseColorsDoNotParseIsLeftOutOfTheCatalog(t *testing.T) {
	cat := testThemeCatalog()
	broken := customTheme("bad", "Bad")
	delete(broken.App, "primary")
	cat.Packs = append(cat.Packs, backend.ThemeCatalogPack{ID: "bad", Name: "Bad", Themes: []backend.Theme{broken}})
	read := readThemeCatalog(cat)
	if got := packIDs(read.packs); !slices.Equal(got, []string{"moss", "ember"}) {
		t.Errorf("packs %v, want the two that draw", got)
	}
	if moss, _ := read.pack("moss"); moss.cover().def.ID != "moss-night" {
		t.Errorf("cover %q, want the pack's first dark theme", moss.cover().def.ID)
	}
}

// The contract changed: the orders are gone, the listed packs come newest
// first and the filter is the scheme and the search.
func TestTheThemeFilterNarrowsBySchemeAndQuery(t *testing.T) {
	packs := availablePacks(readThemeCatalog(testThemeCatalog()), nil)
	for _, c := range []struct {
		scheme, query string
		want          []string
	}{
		{themeFilterAll, "", []string{"Ember", "Moss"}},
		{themeFilterLight, "", []string{"Moss"}},
		{themeFilterDark, "", []string{"Ember", "Moss"}},
		{themeFilterAll, "LATE", []string{"Ember"}},
		{themeFilterAll, "lichdotdev", []string{"Moss"}},
		{themeFilterAll, "zzz", nil},
	} {
		var got []string
		for _, p := range packsShown(packs, c.scheme, c.query) {
			got = append(got, p.name)
		}
		if !slices.Equal(got, c.want) {
			t.Errorf("%s, %q: %v, want %v", c.scheme, c.query, got, c.want)
		}
	}
}

// The contract changed: a row is a whole pack, so a repository's themes are
// one row, a file is a pack of one and the bundled two are lich's.
func TestInstalledThemesAreGroupedByPack(t *testing.T) {
	day, night := customTheme("moss-day", "Moss Day"), customTheme("moss-night", "Moss Night")
	source := &backend.ThemeSource{URL: "https://github.com/lichdotdev/moss-lich", Version: "1.0.0"}
	day.Source, night.Source = source, source
	night.Latest = &backend.ThemeLatest{Version: "1.1.0"}
	entries, _ := readThemes([]backend.Theme{bundledTheme(t, themeLight), bundledTheme(t, themeDark), day, night, customTheme("file", "File")}, nil)
	p := &themePicker{}
	v := appearanceView{themes: entries, selected: "moss-night", resolved: entries[0]}
	cat := readThemeCatalog(testThemeCatalog())
	packs := installedPacks(v, cat, p.lookOf)
	var names []string
	for _, m := range packs {
		names = append(names, m.name)
	}
	if !slices.Equal(names, []string{"lich", "File", "Moss"}) {
		t.Fatalf("packs %v", names)
	}
	moss := packs[2]
	if version, id := moss.latest(); version != "1.1.0" || id != "moss-night" {
		t.Errorf("update %q through %q", version, id)
	}
	if ids := removalOf(moss).ids; len(ids) != 2 || !slices.Contains(ids, "moss-day") || !slices.Contains(ids, "moss-night") {
		t.Errorf("removes %v, want every variant", ids)
	}
	// The contract changed: a row's Use takes the variant of the window's scheme,
	// light here, not the chosen one.
	if !moss.inUse(v) || moss.preferred(v.resolved.light()) != "moss-day" || !packs[0].inUse(v) || packs[1].inUse(v) {
		t.Error("in use is the chosen theme's pack and the one on screen")
	}
	for _, m := range availablePacks(cat, packs) {
		if m.name == "Moss" {
			t.Error("an installed pack is still listed under Available")
		}
	}
}

func TestVariantNamesAndPairs(t *testing.T) {
	packs := availablePacks(readThemeCatalog(testThemeCatalog()), nil)
	ember, moss := packs[0], packs[1]
	if got := packPairs(moss); got != "Day ↔ Night" {
		t.Errorf("pairs %q", got)
	}
	if got := ember.variantName(ember.themes[0]); got != "Ember" {
		t.Errorf("a theme named as its pack is %q", got)
	}
}

func TestOnlyAnOlderReleaseIsRefused(t *testing.T) {
	for _, c := range []struct {
		lich, need string
		older      bool
	}{
		{"v0.52.9", "0.53.0", true},
		{"0.53.0", "0.53.0", false},
		{"v1.0.0", "0.53.0", false},
		{"", "0.53.0", false},
		{"v0.60.0-dev", "0.53.0", false},
		{"v0.10.0", "", false},
	} {
		if got := olderRelease(c.lich, c.need); got != c.older {
			t.Errorf("olderRelease(%q, %q) = %v", c.lich, c.need, got)
		}
	}
}

func TestATrialLetsGoOnASelectionFromElsewhereAndOnTheSystemsSwitch(t *testing.T) {
	f, client := newSidebarBackend(t)
	f.themes = []backend.Theme{bundledTheme(t, themeLight), bundledTheme(t, themeDark)}
	a := &appearance{ctx: t.Context(), client: client, invalidate: func() {}}
	if err := a.load(); err != nil {
		t.Fatal(err)
	}
	a.setSystemDark(true)
	moss, _ := readThemeCatalog(testThemeCatalog()).pack("moss")
	a.try(moss.themes[0].themeEntry)
	if e, ok := a.take(); !ok || e.def.ID != "moss-day" {
		t.Fatalf("a trial took %q, %v", e.def.ID, ok)
	}
	a.setSystemDark(true)
	if _, ok := a.trying(); !ok {
		t.Fatal("the same scheme again let the trial go")
	}
	a.setSystemDark(false)
	if _, ok := a.trying(); ok {
		t.Fatal("the system's switch kept the trial")
	}
	a.try(moss.themes[0].themeEntry)
	a.applySelection(backend.ThemeSelection{Theme: themeDark})
	if e, ok := a.take(); !ok || e.def.ID != themeDark {
		t.Errorf("a selection from elsewhere took %q, %v", e.def.ID, ok)
	}
}

// themesFrames is Settings on the Themes page over a fake backend holding the
// bundled themes, with the test catalog held, framed with the page's dialogs
// and the trial's bar the way the window frames them.
func themesFrames(t *testing.T) (*settingsScreen, *frameRig, *sidebarBackend) {
	t.Helper()
	s, r, f := settingsFramesOn(t, sectionThemes)
	f.themes = []backend.Theme{bundledTheme(t, themeLight), bundledTheme(t, themeDark)}
	a := &appearance{ctx: t.Context(), client: s.client, invalidate: r.invalidate}
	if err := a.load(); err != nil {
		t.Fatal(err)
	}
	s.theme = newThemePicker(t.Context(), s.client, a, new(ui.Toaster), s.root)
	s.theme.catalog = newThemeCatalogStore(nil, r.invalidate)
	s.theme.catalog.set(testThemeCatalog())
	r.draw = func(gtx C, th *ui.Theme) {
		s.root.Layout(gtx, func(gtx C) D {
			s.layoutThemesDialogs(gtx, th)
			if s.open {
				s.layout(gtx, th, openTabs)
			}
			s.layoutThemeTrial(gtx, th)
			return D{Size: gtx.Constraints.Max}
		})
	}
	return s, r, f
}

// The heading's check and a card's "In use" end where the cards and their
// buttons do.
func TestAThemeCardsEndsStandOnOneLine(t *testing.T) {
	s, r, f := themesFrames(t)
	f.themes[0].Source = &api.ThemeSource{URL: "https://github.com/o/r"}
	if err := s.theme.look.load(); err != nil {
		t.Fatal(err)
	}
	r.size = image.Pt(900, 900)
	r.settle(t)
	// The page's own end: Install from… closes the search's line.
	from := buttonOf(t, r, i18n.T("settings.themesPage.installFrom")).Max.X
	// A text's semantic box runs past it: its end is its start and its width.
	endOf := func(label string, weight font.Weight) int {
		gtx := C{Ops: new(op.Ops), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Constraints: layout.Exact(r.size)}
		return r.boundsOf(t, label).Min.X + naturalWidth(gtx, r.theme.Text(ui.TextXS, label).Weight(weight).Layout)
	}
	check := endOf(i18n.T("settings.themePicker.checkUpdates"), font.Medium)
	if d := from - check; d < -1 || d > 1 {
		t.Errorf("Check for updates ends at %d, the cards at %d", check, from)
	}
	install := buttonOf(t, r, i18n.T("settings.importThemeDialog.install")).Max.X
	if got := endOf(i18n.T("settings.themesPage.inUse"), font.Normal); got != install {
		t.Errorf("In use ends at %d, Install at %d:\n%s", got, install, r.drawn())
	}
}

// tryMossNight opens Moss's detail on its night theme and tries it.
func tryMossNight(t *testing.T, r *frameRig) {
	t.Helper()
	r.clickLabel(t, "Moss")
	r.settle(t)
	// Night's Try, the second of the page: Day's comes first.
	var tries []image.Rectangle
	for _, n := range r.nodes() {
		if n.Desc.Label != i18n.T("settings.themesPage.try") {
			continue
		}
		if at, ok := r.smallestClickAt(n.Desc.Bounds.Min.Add(image.Pt(2, 2))); ok {
			tries = append(tries, at)
		}
	}
	if len(tries) != 2 {
		t.Fatalf("no Try on each variant:\n%s", r.drawn())
	}
	night := slices.MaxFunc(tries, func(a, b image.Rectangle) int { return cmp.Or(a.Min.Y-b.Min.Y, a.Min.X-b.Min.X) })
	r.click(t, layout.FPt(night.Min.Add(night.Max).Div(2)))
	r.settle(t)
	if !r.shows(i18n.T("settings.themesPage.trying", i18n.Args{"name": "Moss Night"})) {
		t.Fatalf("no bar after Try:\n%s", r.drawn())
	}
}

func TestTryWearsTheThemeAndRevertGoesBackWithoutStoringAnything(t *testing.T) {
	s, r, f := themesFrames(t)
	tryMossNight(t, r)
	if e, ok := s.theme.look.trying(); !ok || e.def.ID != "moss-night" {
		t.Fatalf("trying %q, %v", e.def.ID, ok)
	}
	r.clickLabel(t, i18n.T("settings.themesPage.revert"))
	if _, ok := s.theme.look.trying(); ok {
		t.Fatal("Revert kept the trial")
	}
	if r.shows(i18n.T("settings.themesPage.revert")) {
		t.Error("the bar stayed after Revert")
	}
	if got := f.get(themeSettingKey + "@"); got != "" {
		t.Errorf("Try and Revert stored %q", got)
	}
}

func TestKeepInstallsTheListedPackThenChoosesTheTheme(t *testing.T) {
	s, r, f := themesFrames(t)
	tryMossNight(t, r)
	r.clickLabel(t, i18n.T("settings.themesPage.keep"))
	waitForSetting(t, f, themeSettingKey+"@", "moss-night")
	f.mu.Lock()
	installed := slices.ContainsFunc(f.calls, func(c string) bool { return strings.HasPrefix(c, "themes.InstallFromCatalog(") })
	f.mu.Unlock()
	if !installed {
		t.Error("Keep chose a theme it never installed")
	}
	if _, ok := s.theme.look.trying(); ok {
		t.Error("the trial outlived Keep")
	}
}

func TestClosingSettingsLetsTheTrialGo(t *testing.T) {
	s, r, f := themesFrames(t)
	tryMossNight(t, r)
	// contract changed: Settings has no ×; leaving from the window is hide
	s.hide()
	r.frames(1)
	if _, ok := s.theme.look.trying(); ok {
		t.Error("closing Settings kept the trial")
	}
	if got := f.get(themeSettingKey + "@"); got != "" {
		t.Errorf("closing stored %q", got)
	}
}

func TestEscapeRevertsATrial(t *testing.T) {
	s, r, _ := themesFrames(t)
	tryMossNight(t, r)
	r.router.Queue(key.Event{Name: key.NameEscape, State: key.Press})
	r.frame()
	r.frame()
	if _, ok := s.theme.look.trying(); ok {
		t.Fatal("Escape kept the trial")
	}
}

// A row's Update is its own: the press that updates the pack neither opens its
// page nor chooses a theme. Use chooses it, and the toast switches back.
func TestUseWearsAThemeAtOnceAndSwitchBackUndoesIt(t *testing.T) {
	s, r, f := themesFrames(t)
	rose := customTheme("rose-test", "Rose Test")
	rose.Source = &backend.ThemeSource{URL: "https://github.com/o/rose-lich", Version: "1.0.0"}
	rose.Latest = &backend.ThemeLatest{Version: "1.1.0"}
	f.themes = append(f.themes, rose)
	if err := s.theme.look.load(); err != nil {
		t.Fatal(err)
	}
	r.clickLabel(t, i18n.T("settings.themesPage.update"))
	// Update answers in its own toast, which would land on top of Use's.
	eventually(t, "the update finished", func() bool { return s.theme.snapshot().updating == "" })
	if got := f.get(themeSettingKey + "@"); got != "" || s.theme.page.detail != "" {
		t.Errorf("Update stored %q and opened %q", got, s.theme.page.detail)
	}
	r.clickLabel(t, i18n.T("settings.themesPage.use"))
	waitForSetting(t, f, themeSettingKey+"@", "rose-test")
	toasts := s.theme.toaster
	r.draw = func(gtx C, th *ui.Theme) { th.Toaster(toasts).Layout(gtx) }
	// Nothing stored reads as lich following the OS: both are kept that way.
	waitForSetting(t, f, followSystemKey+"@", "true")
	r.clickLabel(t, i18n.T("settings.themesPage.switchBack"))
	waitForSetting(t, f, themeSettingKey+"@", themeDark)
}

// Escape closes the Marketplace when nothing in it took the key: a trial's bar
// reverts first, and an open confirmation shuts first.
func TestEscapeClosesSettingsAfterWhatTakesItFirst(t *testing.T) {
	s, r, _ := themesFrames(t)
	// the window counts the overlays each frame, as Settings reads them
	r.theme.Overlays = &ui.OverlayCount{}
	draw := r.draw
	r.draw = func(gtx C, th *ui.Theme) {
		th.Overlays.Frame()
		draw(gtx, th)
	}
	escape := func() {
		r.router.Queue(key.Event{Name: key.NameEscape, State: key.Press})
		r.frame()
		r.frame()
	}
	tryMossNight(t, r)
	escape()
	if !s.open {
		t.Fatal("the Escape that reverted the trial also closed the Marketplace")
	}
	s.theme.askRemove(themeRemoval{name: "x"})
	r.frames(2)
	escape()
	if !s.open {
		t.Fatal("the Escape that shut the confirmation also closed the Marketplace")
	}
	// The dialog counts as an overlay until its fade ends.
	r.settle(t)
	escape()
	if s.open {
		t.Error("Escape left the Marketplace open")
	}
}

func TestEscapeEmptiesTheSettingsSearchFirst(t *testing.T) {
	s, r := settingsFrames(t, sectionGeneral)
	r.settle(t)
	r.router.Queue(key.Event{Name: "F", Modifiers: key.ModShortcut, State: key.Press})
	r.frame()
	r.frame()
	s.nav.query.SetText("font")
	r.router.Queue(key.Event{Name: key.NameEscape, State: key.Press})
	r.frame()
	r.frame()
	if !s.open || s.nav.query.Text() != "" {
		t.Fatalf("Escape in the search: open %v, query %q", s.open, s.nav.query.Text())
	}
}

// With nothing holding the keys, Escape closes Settings.
func TestEscapeClosesSettings(t *testing.T) {
	s, r := settingsFrames(t, sectionGeneral)
	r.settle(t)
	r.router.Queue(key.Event{Name: key.NameEscape, State: key.Press})
	r.frame()
	r.frame()
	if s.open {
		t.Error("Escape left Settings open")
	}
}

// Escape while a hotkey records cancels the recording and leaves Settings
// open.
func TestEscapeWhileRecordingAHotkeyOnlyCancelsIt(t *testing.T) {
	s, r := settingsFrames(t, sectionHotkeys)
	r.settle(t)
	s.hotkeys.startRecording(hotkeyNewWorktree)
	r.frames(2)
	r.router.Queue(key.Event{Name: key.NameEscape, State: key.Press})
	r.frame()
	r.frame()
	if !s.open || s.hotkeys.recording != "" {
		t.Errorf("Escape while recording: open %v, recording %q", s.open, s.hotkeys.recording)
	}
}

// Removing the pack in use hands the window back to System, every variant gone.
func TestRemovingThePackInUseFallsBackToSystem(t *testing.T) {
	s, _, f := themesFrames(t)
	f.themes = append(f.themes, customTheme("rose-test", "Rose Test"))
	if err := s.theme.look.load(); err != nil {
		t.Fatal(err)
	}
	s.theme.look.choose("rose-test")
	waitForSetting(t, f, themeSettingKey+"@", "rose-test")
	// The success toast is the last thing a removal does.
	done := make(chan struct{}, 1)
	s.theme.toaster.Invalidate = func() { done <- struct{}{} }
	s.theme.removeThemes(themeRemoval{name: "Other", ids: []string{"other"}})
	<-done
	if got := s.theme.look.view().selected; got != "rose-test" {
		t.Errorf("removing another theme chose %q", got)
	}
	s.theme.toaster.Invalidate = nil
	s.theme.removeThemes(themeRemoval{name: "Rose Test", ids: []string{"rose-test"}})
	waitForSetting(t, f, themeSettingKey+"@", themeSystem)
}

// The longest variants line, dark and light, on the narrowest page.
func TestTheVariantsLineIsWholeInEveryLanguage(t *testing.T) {
	eachLanguage(t, func(t *testing.T, th *ui.Theme) {
		_, r, _ := themesFrames(t)
		r.theme, r.size = th, image.Pt(wideSidebarIsland, 800)
		r.settle(t)
		line := variantsLine(availablePacks(readThemeCatalog(testThemeCatalog()), nil)[1])
		nodes := r.nodes()
		i := slices.IndexFunc(nodes, func(n input.SemanticNode) bool { return n.Desc.Label == line })
		if i < 0 {
			t.Fatalf("%q is not drawn:\n%s", line, r.drawn())
		}
		// Too long for one line, it wraps: what follows stands two lines down.
		one := drawn(th.Text(ui.TextXS, line).Layout, 5000)
		at := nodes[i].Desc.Bounds
		if below := nodes[i+1].Desc.Bounds.Min.Y - at.Min.Y; at.Dx() < one.X && below < 2*one.Y {
			t.Errorf("%q is cut: %dpx wide in %dpx, the next line %dpx down", line, one.X, at.Dx(), below)
		}
	})
}

// What was stored before the Marketplace wears what it wore, reads as lich
// following the OS when it was System, and is left as it was until changed.
func TestStoredSelectionsWearWhatTheyWore(t *testing.T) {
	themes := []themeEntry{}
	defs, _ := readThemes([]backend.Theme{bundledTheme(t, themeDark), bundledTheme(t, themeLight), customTheme("rose-test", "Rose Test")}, nil)
	themes = append(themes, defs...)
	for _, c := range []struct {
		stored             string
		follow, systemDark bool
		worn, shown        string
		shownFollow        bool
	}{
		{"", false, false, themeLight, themeDark, true},
		{themeSystem, false, true, themeDark, themeDark, true},
		{themeSystem, true, false, themeLight, themeDark, true},
		{"gone", false, false, themeLight, themeDark, true},
		{themeDark, false, false, themeDark, themeDark, false},
		{themeDark, true, false, themeLight, themeDark, true},
		{themeLight, false, true, themeLight, themeLight, false},
		{"rose-test", true, false, "rose-test", "rose-test", true},
	} {
		a := &appearance{themes: themes, selected: c.stored, followSystem: c.follow, systemDark: c.systemDark}
		v := a.view()
		if v.resolved.def.ID != c.worn || v.selected != c.shown || v.followSystem != c.shownFollow {
			t.Errorf("%q follow %v dark %v: wears %q, shows %q follow %v", c.stored, c.follow, c.systemDark, v.resolved.def.ID, v.selected, v.followSystem)
		}
		if a.selected != c.stored || a.followSystem != c.follow {
			t.Errorf("%q: reading it rewrote it to %q, %v", c.stored, a.selected, a.followSystem)
		}
	}
}

func TestTurningAutoOffUnderSystemKeepsTheThemeOnScreen(t *testing.T) {
	s, _, f := themesFrames(t)
	s.theme.look.setSystemDark(false)
	s.theme.look.setFollowSystem(false)
	waitForSetting(t, f, themeSettingKey+"@", themeLight)
	waitForSetting(t, f, followSystemKey+"@", "false")
}

// Settings › Interface chooses among the installed themes and leads to the
// Marketplace; a theme with no pair says why Auto light/dark is off.
func TestTheInterfacePageChoosesAThemeAndBrowsesTheRest(t *testing.T) {
	s, r, f := themesFrames(t)
	f.themes = append(f.themes, customTheme("rose-test", "Rose Test"))
	if err := s.theme.look.load(); err != nil {
		t.Fatal(err)
	}
	s.openPage(sectionAppearance, "interface")
	r.clickLabel(t, lichPackKey)
	r.clickLabel(t, "Rose Test")
	waitForSetting(t, f, themeSettingKey+"@", "rose-test")
	// A select's list stays up on a radio item: a press beside it shuts it.
	r.click(t, f32.Pt(1100, 700))
	r.settle(t)
	if why := i18n.T("settings.themesPage.noLight", i18n.Args{"name": "Rose Test"}); !r.shows(why) {
		t.Errorf("no %q:\n%s", why, r.drawn())
	}
	r.clickLabel(t, i18n.T("settings.themesPage.browse"))
	if s.section != sectionThemes {
		t.Errorf("Browse themes opened %q", s.section)
	}
}
