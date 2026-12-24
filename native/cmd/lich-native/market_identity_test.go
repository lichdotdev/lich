package main

import (
	"slices"
	"strings"
	"testing"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
)

func packsFrom(t *testing.T, cat *themeCatalog, urls ...string) []marketPack {
	t.Helper()
	var themes []backend.Theme
	for i, url := range urls {
		th := customTheme("t"+string(rune('a'+i)), "Theme "+string(rune('A'+i)))
		th.Source = &backend.ThemeSource{URL: url, Version: "1.0.0"}
		themes = append(themes, th)
	}
	entries, _ := readThemes(themes, nil)
	return installedPacks(appearanceView{themes: entries}, cat, (&themePicker{}).lookOf)
}

// A pack is its repository's whole address: Remove never reaches another
// site's themes, and .git or a slash at the end names the same one.
func TestAPackIsOneRepository(t *testing.T) {
	const repo = "https://github.com/team/colors"
	for _, c := range []struct {
		name  string
		urls  []string
		packs int
	}{
		{"two sites", []string{repo, "https://gitlab.com/team/colors"}, 2},
		{"two hosts over ssh", []string{"git@github.com:team/colors", "git@gitlab.com:team/colors"}, 2},
		{"two folders", []string{"/a/team/colors", "/b/team/colors"}, 2},
		{"one, written four ways", []string{repo, repo + ".git", repo + "/", repo + ".git/"}, 1},
	} {
		packs := packsFrom(t, nil, c.urls...)
		if len(packs) != c.packs {
			t.Errorf("%s: %d packs, want %d", c.name, len(packs), c.packs)
		}
		for _, p := range packs {
			if ids := removalOf(p).ids; len(ids) != len(c.urls)/c.packs {
				t.Errorf("%s: Remove takes %v", c.name, ids)
			}
		}
	}
}

// Only the listed repository takes the catalog's name, publisher and badge.
func TestAnotherSitesPackIsNotTheCatalogs(t *testing.T) {
	cat := readThemeCatalog(testThemeCatalog())
	cat.packs[0].def.Official = true
	listed := cat.packs[0].def.Repo
	for _, c := range []struct {
		url    string
		linked bool
	}{
		{listed, true},
		{listed + ".git/", true},
		{"https://gitlab.com/lichdotdev/moss-lich", false},
		{"/home/ana/lichdotdev/moss-lich", false},
	} {
		installed := packsFrom(t, cat, c.url)
		p := installed[0]
		if (p.listed != nil) != c.linked || p.official != c.linked || (p.name == "Moss") != c.linked {
			t.Errorf("%s: name %q, official %v, listed %v", c.url, p.name, p.official, p.listed != nil)
		}
		offered := slices.ContainsFunc(availablePacks(cat, installed), func(a marketPack) bool { return a.name == "Moss" })
		if offered == c.linked {
			t.Errorf("%s: the catalog's Moss offered %v", c.url, offered)
		}
	}
}

// An installed extension is the catalog's only when it came from the listed
// repository: an id is anybody's to take.
func TestOnlyTheListedRepositoryLinksAnInstalledExtension(t *testing.T) {
	const cover = "https://example.test/notes.png"
	official := i18n.T("settings.extensionsSettings.catalog.official")
	readme := i18n.T("settings.extensionsSettings.catalog.readme")
	for _, c := range []struct {
		source string
		linked bool
	}{
		{notesRepo, true},
		// The backend matches a repository regardless of case.
		{"https://github.com/LichDotDev/lich-notes", true},
		{"", false},
		{"/tmp/local", false},
		{"https://github.com/someone/lich-notes", false},
	} {
		cat := testCatalog()
		cat.Catalog.Extensions[0].Cover = cover
		s := catalogScreen(t, &extensionBackend{}, cat)
		s.extensions.catalog.client = s.client // the cover is asked of the backend
		s.extensions.store.setStatus(backend.Extension{ID: "notes", Name: "Private", Source: c.source, Status: api.ExtensionRunning})
		r := extensionFrames(s)
		says := func(text string) bool {
			return slices.ContainsFunc(strings.Split(r.drawn(), "\n"), func(l string) bool { return strings.HasPrefix(l, `"`+text) })
		}
		check := func(where string, readmeShown bool) {
			t.Helper()
			asked := s.extensions.catalog.asked[cover]
			if says("lichdotdev") != c.linked || r.shows(official) != c.linked || asked != c.linked || r.shows(readme) != readmeShown {
				t.Errorf("%q, %s: publisher %v, official %v, cover %v, readme %v, want %v", c.source, where,
					says("lichdotdev"), r.shows(official), asked, r.shows(readme), c.linked)
			}
		}
		check("row", false)
		s.extensions.page.query.SetText("lichdotdev")
		// The field's own × is inside it, not a button beside Install from….
		r.allowMixed = true
		r.frames(3)
		if r.shows("Private") != c.linked {
			t.Errorf("%q: found by the catalog's publisher %v", c.source, r.shows("Private"))
		}
		s.extensions.page.query.SetText("")
		delete(s.extensions.catalog.asked, cover)
		s.showExtension("notes")
		r.frames(3)
		check("page", c.linked)
	}
}
