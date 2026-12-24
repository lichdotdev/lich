package main

import (
	"bytes"
	"encoding/json"
	"image"
	"image/png"
	"net/http"
	"slices"
	"sync"
	"testing"

	"gioui.org/font/gofont"
	"gioui.org/text"

	"gioui.org/io/input"

	"gioui.org/layout"
	"gioui.org/op"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/extension"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

const notesRepo = "https://github.com/lichdotdev/lich-notes"

func testCatalog() backend.ExtensionCatalog {
	return backend.ExtensionCatalog{Platform: "linux_amd64", Catalog: extension.Catalog{
		Categories: []extension.CatalogCategory{
			{ID: "agents", Names: map[string]string{"en": "Agents", "pt-br": "Agentes"}},
			{ID: "git", Names: map[string]string{"en": "Git"}},
			{ID: "tools", Names: map[string]string{"en": "Tools"}},
		},
		Extensions: []extension.CatalogEntry{
			{ID: "notes", Name: "LichNotes", Description: "Markdown notes", Translations: map[string]extension.CatalogText{"pt-br": {Description: "Notas em Markdown"}},
				Publisher: "lichdotdev", Official: true, Stars: 3, Released: "2026-11-14T02:57:14Z", Categories: []string{"agents"},
				Builds: map[string]string{"linux_amd64": "a"}, Repo: notesRepo, Version: "0.1.2"},
			{ID: "board", Name: "PR Board", Description: "Every pull request on one board, grouped by review state, across your projects.",
				Publisher: "sample-dev", Stars: 200, Released: "2026-11-10T00:00:00Z", Categories: []string{"git", "agents"},
				Builds: map[string]string{"linux_amd64": "b"}, Repo: "https://github.com/sample-dev/board"},
			{ID: "menubar", Name: "Menu Bar", Description: "The sessions that wait on you, in the macOS menu bar.",
				Publisher: "someone", Stars: 12, Released: "2026-11-02T00:00:00Z", Categories: []string{"agents"},
				Builds: map[string]string{"darwin_arm64": "c"}, Repo: "https://github.com/someone/menubar"},
		},
	}}
}

func ids(entries []extension.CatalogEntry) []string {
	out := make([]string, len(entries))
	for i, e := range entries {
		out[i] = e.ID
	}
	return out
}

// The contract changed: the categories and the orders are gone, so what is
// left is the search over what is not installed, the newest release first.
func TestAvailableListsWhatIsNotInstalledNewestFirstMatchingTheQuery(t *testing.T) {
	cat := testCatalog().Catalog
	for _, c := range []struct {
		query     string
		installed []backend.Extension
		want      []string
	}{
		{"", nil, []string{"notes", "board", "menubar"}},
		{"", []backend.Extension{{ID: "board"}}, []string{"notes", "menubar"}},
		{"pull request", nil, []string{"board"}},
		{"someone", nil, []string{"menubar"}},
		{"zzz", nil, nil},
	} {
		if got := ids(availableListings(cat, c.installed, c.query)); !slices.Equal(got, c.want) {
			t.Errorf("%q with %v installed: %v, want %v", c.query, c.installed, got, c.want)
		}
	}
}

func TestCatalogTextFollowsTheInterfaceLanguage(t *testing.T) {
	cat := testCatalog().Catalog
	i18n.SetCurrent(i18n.PtBR)
	defer i18n.SetCurrent(i18n.EN)
	if got := entryDescription(cat.Extensions[0]); got != "Notas em Markdown" {
		t.Errorf("description = %q, want the pt-br one", got)
	}
	if got := entryName(cat.Extensions[0]); got != "LichNotes" {
		t.Errorf("name = %q, want the entry's own where pt-br has none", got)
	}
	if !entryMatches(cat.Extensions[0], "notas") {
		t.Error("the search does not find the translated description")
	}
}

func TestPlatformAndSystemNames(t *testing.T) {
	if got := platformName("darwin_arm64"); got != "macOS Apple Silicon" {
		t.Errorf("darwin_arm64 = %q", got)
	}
	if got := platformName("plan9_386"); got != "plan9_386" {
		t.Errorf("an unknown key = %q, want itself", got)
	}
	if got := systemName("windows_arm64"); got != "Windows" {
		t.Errorf("windows_arm64's system = %q", got)
	}
}

// catalogBackend answers extensions.Catalog with answers in turn, the last
// one from then on, and each image with a PNG.
func catalogBackend(answers ...func() (any, int)) *rpcStub {
	var mu sync.Mutex
	n := 0
	return &rpcStub{answer: func(method string, _ []json.RawMessage) (any, int) {
		switch method {
		case api.ExtensionsCatalog.Name:
			mu.Lock()
			a := answers[min(n, len(answers)-1)]
			n++
			mu.Unlock()
			return a()
		case api.ExtensionsCatalogImage.Name:
			var buf bytes.Buffer
			_ = png.Encode(&buf, image.NewNRGBA(image.Rect(0, 0, 4, 4)))
			return buf.Bytes(), http.StatusOK
		}
		return api.None{}, http.StatusOK
	}}
}

func TestTheCatalogStoreReadsOnceAndAgainOnlyOnTryAgain(t *testing.T) {
	stub := catalogBackend(func() (any, int) { return failing("dial tcp: no such host") }, func() (any, int) { return testCatalog(), http.StatusOK })
	store := newCatalogStore(stub.client(t), func() {})
	store.read()
	eventually(t, "the failed read", func() bool { _, err := store.read(); return err != "" })
	if _, err := store.read(); err != "dial tcp: no such host" || stub.calls(api.ExtensionsCatalog.Name) != 1 {
		t.Fatalf("err %q after %d reads, want the backend's words after one", err, stub.calls(api.ExtensionsCatalog.Name))
	}
	store.retry()
	eventually(t, "the second read", func() bool { cat, _ := store.read(); return cat != nil })
	if cat, err := store.read(); err != "" || len(cat.Catalog.Extensions) != 3 {
		t.Errorf("catalog %+v, %q after Try again", cat, err)
	}
}

func TestACopyTheEventBroughtWinsOverAnAnswerStillOnItsWay(t *testing.T) {
	release := make(chan struct{})
	stale := testCatalog()
	stale.Catalog.Extensions = stale.Catalog.Extensions[:1]
	stub := catalogBackend(func() (any, int) { <-release; return stale, http.StatusOK })
	store := newCatalogStore(stub.client(t), func() {})
	store.read()
	eventually(t, "the read under way", func() bool { return stub.calls(api.ExtensionsCatalog.Name) == 1 })
	store.set(testCatalog())
	close(release)
	eventually(t, "the read done", func() bool { store.mu.Lock(); defer store.mu.Unlock(); return !store.reading })
	if cat, _ := store.read(); len(cat.Catalog.Extensions) != 3 {
		t.Errorf("catalog has %d extensions, want the event's three", len(cat.Catalog.Extensions))
	}
}

func TestEachCatalogImageIsReadOnce(t *testing.T) {
	stub := catalogBackend(func() (any, int) { return testCatalog(), http.StatusOK })
	store := newCatalogStore(stub.client(t), func() {})
	if store.image("") != nil {
		t.Fatal("no URL drew an image")
	}
	store.image("https://x/cover.png")
	eventually(t, "the image", func() bool { return store.image("https://x/cover.png") != nil })
	store.image("https://x/cover.png")
	if n := stub.calls(api.ExtensionsCatalogImage.Name); n != 1 {
		t.Errorf("read %d times, want once", n)
	}
}

// catalogScreen is the Extensions pane with cat held and nothing installed.
func catalogScreen(t *testing.T, b *extensionBackend, cat backend.ExtensionCatalog) *settingsScreen {
	t.Helper()
	s := extensionsScreen(t, b)
	s.extensions.catalog = newCatalogStore(nil, func() {})
	s.extensions.catalog.set(cat)
	return s
}

// frames draws the page's rows, stacked, so a test reads what it says.
func extensionFrames(s *settingsScreen) *frameRig {
	s.section = sectionExtensions
	r := newFrameRig(image.Pt(1200, 2000), nil)
	r.draw = func(gtx C, th *ui.Theme) {
		s.root.Layout(gtx, func(gtx C) D { return s.marketPage(gtx, th) })
	}
	r.frames(2)
	return r
}

// The contract changed: one page, Installed over Available, in place of the
// Installed and Catalog tabs.
func TestThePageIsInstalledOverAvailable(t *testing.T) {
	s := catalogScreen(t, &extensionBackend{}, testCatalog())
	installed, available := i18n.T("settings.market.installed"), i18n.T("settings.market.available")
	none := i18n.T("settings.extensionsSettings.catalog.noMatch")
	r := extensionFrames(s)
	// The drawing: with nothing installed the page starts at Available.
	if !r.showsAll(available, "LichNotes") || r.shows(installed) {
		t.Errorf("nothing installed: %s", r.drawn())
	}
	s.extensions.store.setStatus(backend.Extension{ID: "local", Name: "Local", Status: api.ExtensionRunning})
	r.frames(2)
	if !r.showsAll(installed, "Local", available) {
		t.Errorf("one installed: %s", r.drawn())
	}
	s.extensions.page.query.SetText("zzz")
	// The field's own × is inside it, not a button beside Install from….
	r.allowMixed = true
	r.frames(2)
	if !r.shows(none) || r.shows(installed) || r.shows(available) {
		t.Errorf("no match: %s", r.drawn())
	}
	s.extensions.page.query.SetText("")
	s.extensions.catalog = &catalogStore{err: "no such host"}
	r.frames(2)
	if !r.showsAll("Local", available, "no such host", i18n.T("common.action.tryAgain")) {
		t.Errorf("a catalog that can't be read hid the installed or why: %s", r.drawn())
	}
}

func TestInstallOnTheDetailStagesTheListedRepositoryAndLeadsToTheConfirmation(t *testing.T) {
	b := &extensionBackend{}
	s := catalogScreen(t, b, testCatalog())
	s.showExtension("notes")
	r := extensionFrames(s)
	r.clickLabel(t, i18n.T("settings.market.reviewInstall"))
	eventually(t, "the confirmation", func() bool { return s.extensions.snapshot().asking })
	if method, args := b.last(); method != api.ExtensionsPrepareFromGit.Name || args != `{"url":"`+notesRepo+`"}` {
		t.Errorf("called %s %s, want the listed repository staged", method, args)
	}
	if slices.Contains(b.called(), api.ExtensionsCommitInstall.Name) {
		t.Error("installed without the confirmation")
	}
}

func TestTheDetailWaitsForTheCatalogInsteadOfClosing(t *testing.T) {
	s := extensionsScreen(t, &extensionBackend{})
	s.extensions.catalog = &catalogStore{reading: true}
	s.showExtension("notes")
	extensionFrames(s)
	if s.extensions.page.detail != "notes" {
		t.Error("a detail opened before the catalog arrived closed itself")
	}
}

func TestAFailedInstallFromTheDetailSaysWhyInIt(t *testing.T) {
	s := catalogScreen(t, &extensionBackend{fail: "no build for linux_amd64"}, testCatalog())
	p := &s.extensions
	s.showExtension("notes")
	s.prepareInstall(installFromCatalog, notesRepo)
	eventually(t, "the prepare done", func() bool { return p.snapshot().installing == "" })
	r := extensionFrames(s)
	if !r.shows("no build for linux_amd64") || p.page.detail != "notes" {
		t.Errorf("want the backend's words with the detail open: %s", r.drawn())
	}
}

func TestTheDetailOffersWhatTheListingAllows(t *testing.T) {
	install, update := i18n.T("settings.market.reviewInstall"), i18n.T("settings.market.reviewUpdate")
	cases := []struct {
		name            string
		id              string
		installed       *backend.Extension
		install, update bool
	}{
		{"built for this system", "notes", nil, true, false},
		{"no build for it", "menubar", nil, false, false},
		{"installed with a newer release", "notes", &backend.Extension{ID: "notes", Version: "0.1.1", Latest: "v0.1.2"}, false, true},
		{"installed and current", "notes", &backend.Extension{ID: "notes", Version: "0.1.2"}, false, false},
	}
	for _, c := range cases {
		s := catalogScreen(t, &extensionBackend{}, testCatalog())
		if c.installed != nil {
			s.extensions.store.setStatus(*c.installed)
		}
		s.showExtension(c.id)
		r := extensionFrames(s)
		if r.shows(install) != c.install || r.shows(update) != c.update {
			t.Errorf("%s: %s", c.name, r.drawn())
		}
	}
}

func TestTheConfirmationNamesThePublisherAndTheCatalogsWord(t *testing.T) {
	git := backend.ExtensionInstallPreview{Source: "https://github.com/o/notes", Release: "v1.2.0", Publisher: "o"}
	if got := previewSource(git); got != "From github.com/o/notes · v1.2.0, published by o" {
		t.Errorf("source = %q", got)
	}
	if got := previewSource(backend.ExtensionInstallPreview{Source: "/home/me/ext"}); got != "From /home/me/ext" {
		t.Errorf("a folder's source = %q", got)
	}
	th := shapingTheme()
	height := func(p backend.ExtensionInstallPreview) int {
		gtx := layout.Context{Ops: new(op.Ops), Constraints: layout.Constraints{Max: image.Pt(500, 2000)}}
		return previewWarning(gtx, th, p, nil).Size.Y
	}
	listed := git
	listed.Listed = true
	if height(listed) <= height(git) {
		t.Error("a listed release's confirmation does not say what the catalog checks")
	}
}

func TestARevokedRowSaysWhyIsStoppedAndOffersNoRestart(t *testing.T) {
	e := backend.Extension{ID: "clip", Status: api.ExtensionInvalid, Revoked: "it typed prompts", Description: "Clips", Source: "https://github.com/o/clip", Release: "v0.9.0"}
	second := func(e backend.Extension, want string) {
		r := newFrameRig(image.Pt(600, 200), func(gtx C, th *ui.Theme) { extensionSecondLine(e)(gtx, th) })
		r.frames(1)
		if !r.shows(want) {
			t.Errorf("second line: %s, want %q", r.drawn(), want)
		}
	}
	second(e, "Removed from the lich catalog: it typed prompts")
	if got := rowStatus(e); got != api.ExtensionStopped {
		t.Errorf("status = %q, want stopped", got)
	}
	s := extensionsScreen(t, &extensionBackend{})
	for _, entry := range s.extensionMenu(e) {
		if entry.Label == "Restart" {
			t.Error("a revoked extension's menu offers Restart")
		}
	}
	e.Revoked = ""
	second(e, "Clips")
	e.Description = ""
	second(e, "github.com/o/clip · v0.9.0")
}

// The contract changed: every installed extension has a page, listed or not,
// and the row's ⋯ is its own.
func TestAnInstalledRowOpensItsPage(t *testing.T) {
	for _, c := range []struct {
		name, id string
	}{{"a listed extension", "notes"}, {"one the catalog does not list", "local"}} {
		s := catalogScreen(t, &extensionBackend{}, testCatalog())
		s.extensions.store.setStatus(backend.Extension{ID: c.id, Name: c.id, Status: api.ExtensionRunning})
		r := extensionFrames(s)
		r.clickLabel(t, c.id)
		if got := s.extensions.page.detail; got != c.id {
			t.Errorf("%s: page %q, want %q", c.name, got, c.id)
		}
	}
	s := catalogScreen(t, &extensionBackend{}, testCatalog())
	s.extensions.store.setStatus(backend.Extension{ID: "local", Name: "local", Status: api.ExtensionRunning})
	r := extensionFrames(s)
	r.settle(t)
	// The ⋯ is the row's one square button.
	i := slices.IndexFunc(r.nodes(), func(n input.SemanticNode) bool {
		b := n.Desc.Bounds
		return n.Desc.Gestures&input.ClickGesture != 0 && b.Dx() == b.Dy() && b.Dx() == int(ui.RowHeight)
	})
	if i < 0 {
		t.Fatalf("no ⋯:\n%s", r.drawn())
	}
	at := r.nodes()[i].Desc.Bounds
	r.click(t, layout.FPt(at.Min.Add(at.Max).Div(2)))
	if s.extensions.page.detail != "" || !s.extensions.row("local").menu.Opened() {
		t.Errorf("a press on the ⋯: page %q, menu %v", s.extensions.page.detail, s.extensions.row("local").menu.Opened())
	}
}

func TestTheSkeletonRowStandsAsTallAsALoadedOne(t *testing.T) {
	th := &ui.Theme{Palette: ui.Dark, Surface: ui.Dark.Popover, Shaper: text.NewShaper(text.WithCollection(gofont.Collection()))}
	loaded := marketRow{name: "Board", cover: marketGlyphCover(icExtension, th.Foreground), desc: mutedText("A board"), meta: mutedText("someone")}
	want := drawn(func(gtx C) D { return loaded.layout(gtx, th) }, 600).Y
	if got := drawn(func(gtx C) D { return marketSkeleton(gtx, th) }, 600).Y; got != want {
		t.Errorf("skeleton %d tall, a row %d", got, want)
	}
}

// A running row says nothing of its state; the others say it in the last
// line, offer Restart only when it failed, and Remove once the catalog took it
// down.
func TestAnInstalledRowSaysItsState(t *testing.T) {
	restart, remove := i18n.T("settings.extensionsSettings.restart"), i18n.T("settings.extensionsSettings.removeMenuItem")
	for _, c := range []struct {
		name            string
		e               backend.Extension
		says            string
		restart, remove bool
	}{
		{"running", backend.Extension{Status: api.ExtensionRunning}, "", false, false},
		{"stopped", backend.Extension{Status: api.ExtensionStopped}, extensionStatusText(api.ExtensionStopped), false, false},
		{"restarting", backend.Extension{Status: api.ExtensionRestarting}, extensionStatusText(api.ExtensionRestarting), false, false},
		{"failed", backend.Extension{Status: api.ExtensionFailed, Error: "exit status 1"}, extensionStatusText(api.ExtensionFailed), true, false},
		{"invalid", backend.Extension{Status: api.ExtensionInvalid, Error: "no program"}, extensionStatusText(api.ExtensionInvalid), false, false},
		{"revoked", backend.Extension{Status: api.ExtensionStopped, Revoked: "reads files"}, "", false, true},
	} {
		s := catalogScreen(t, &extensionBackend{}, testCatalog())
		c.e.ID, c.e.Name, c.e.Description = "local", "Local", "A local board"
		s.extensions.store.setStatus(c.e)
		r := extensionFrames(s)
		r.settle(t)
		for _, state := range []string{api.ExtensionStopped, api.ExtensionRestarting, api.ExtensionFailed, api.ExtensionInvalid} {
			if word := extensionStatusText(state); r.shows(word) != (word == c.says) {
				t.Errorf("%s: %q drawn %v:\n%s", c.name, word, r.shows(word), r.drawn())
			}
		}
		if r.shows(restart) != c.restart || r.shows(remove) != c.remove {
			t.Errorf("%s: Restart %v, Remove %v", c.name, r.shows(restart), r.shows(remove))
		}
		// The description stays, but for why it is invalid or was taken down.
		if described := c.e.Status != api.ExtensionInvalid && c.e.Revoked == ""; r.shows("A local board") != described {
			t.Errorf("%s: description drawn %v", c.name, !described)
		}
	}
}
