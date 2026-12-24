package main

import (
	"fmt"
	"image"
	"testing"

	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

// choiceTheme is a theme the choice table picks, with its pair, "" for none.
type choiceTheme struct {
	id, name, pair string
	light          bool
}

var choiceThemes = []choiceTheme{
	{"forest-day", "Forest Day", "forest-night", true},
	{"forest-night", "Forest Night", "forest-day", false},
	{"sun", "Sun", "", true},
	{"dusk", "Dusk", "", false},
}

// choiceFrames is the Themes page over choiceThemes, its toasts drawn, on a
// system of that scheme with stored as the selection.
func choiceFrames(t *testing.T, stored backend.ThemeSelection, systemDark bool) (*settingsScreen, *frameRig, *sidebarBackend) {
	t.Helper()
	s, r, f := themesFrames(t)
	for _, c := range choiceThemes {
		th := customTheme(c.id, c.name)
		th.Pair = c.pair
		if c.light {
			th.Scheme = themeSchemeLight
		}
		f.themes = append(f.themes, th)
	}
	if err := s.theme.look.load(); err != nil {
		t.Fatal(err)
	}
	s.theme.look.setSystemDark(systemDark)
	s.theme.look.applySelection(stored)
	page := r.draw
	r.draw = func(gtx C, th *ui.Theme) {
		page(gtx, th)
		th.Toaster(s.theme.toaster).Layout(gtx)
	}
	r.size = image.Pt(1200, 2400)
	r.settle(t)
	return s, r, f
}

// Picking a theme by name leaves that theme on screen, turning Auto off when
// it would wear the pair; a pack's Use names no variant and keeps following.
// Switch back brings back the theme and Auto as they were.
func TestChoosingAThemeShowsTheOneChosen(t *testing.T) {
	stored := []struct {
		name    string
		sel     backend.ThemeSelection
		follows bool
		trigger string
	}{
		{"System", backend.ThemeSelection{Theme: themeSystem}, true, lichPackKey},
		{"Auto on", backend.ThemeSelection{Theme: themeDark, FollowSystem: true}, true, lichPackKey},
		{"Auto off", backend.ThemeSelection{Theme: themeDark}, false, lichPackKey + " Dark"},
	}
	paths := []struct {
		name           string
		named, toasted bool
		pick           func(t *testing.T, s *settingsScreen, r *frameRig, c choiceTheme, trigger string)
	}{
		{"pack Use", false, true, func(_ *testing.T, s *settingsScreen, _ *frameRig, c choiceTheme, _ string) {
			s.theme.page.row(c.id).use.Click()
		}},
		{"variant Use", true, true, func(t *testing.T, s *settingsScreen, r *frameRig, c choiceTheme, _ string) {
			s.showPack(c.id)
			r.settle(t)
			s.theme.page.variant(c.id).Click()
		}},
		{"Try and Keep", true, true, func(t *testing.T, s *settingsScreen, r *frameRig, c choiceTheme, _ string) {
			e, _ := themeByID(s.theme.look.view().themes, c.id)
			s.theme.look.try(e)
			r.settle(t)
			s.theme.bar.keep.Click()
		}},
		{"Settings select", true, false, func(t *testing.T, s *settingsScreen, r *frameRig, c choiceTheme, trigger string) {
			s.openPage(sectionAppearance, "interface")
			r.settle(t)
			r.clickLabel(t, trigger)
			r.settle(t)
			r.click(t, r.glyphAt(t, c.name))
		}},
	}
	for _, st := range stored {
		for _, dark := range []bool{false, true} {
			for _, c := range choiceThemes {
				for _, p := range paths {
					t.Run(fmt.Sprintf("%s/dark %v/%s/%s", st.name, dark, c.id, p.name), func(t *testing.T) {
						s, r, f := choiceFrames(t, st.sel, dark)
						before := s.theme.look.view()
						p.pick(t, s, r, c, st.trigger)
						r.settle(t)
						swaps := c.pair != "" && c.light == dark
						worn, follows := c.id, st.follows
						if p.named {
							follows = follows && !swaps
						} else if follows && swaps {
							worn = c.pair
						}
						v := s.theme.look.view()
						if v.selected != c.id || v.resolved.def.ID != worn || v.followSystem != follows {
							t.Fatalf("chose %q wearing %q following %v, want %q wearing %q following %v",
								v.selected, v.resolved.def.ID, v.followSystem, c.id, worn, follows)
						}
						waitForSetting(t, f, themeSettingKey+"@", c.id)
						if !p.toasted {
							return
						}
						r.clickLabel(t, i18n.T("settings.themesPage.switchBack"))
						r.settle(t)
						waitForSetting(t, f, themeSettingKey+"@", before.selected)
						if before.followSystem != follows {
							waitForSetting(t, f, followSystemKey+"@", fmt.Sprint(before.followSystem))
						}
						v = s.theme.look.view()
						if v.selected != before.selected || v.followSystem != before.followSystem || v.resolved.def.ID != before.resolved.def.ID {
							t.Errorf("switched back to %q wearing %q following %v, want %q wearing %q following %v",
								v.selected, v.resolved.def.ID, v.followSystem, before.selected, before.resolved.def.ID, before.followSystem)
						}
					})
				}
			}
		}
	}
}

// lich is one option while Auto is on, and picking it keeps following.
func TestChoosingLichWithAutoOnKeepsFollowing(t *testing.T) {
	for dark, worn := range map[bool]string{false: themeLight, true: themeDark} {
		s, r, _ := choiceFrames(t, backend.ThemeSelection{Theme: "dusk", FollowSystem: true}, dark)
		s.openPage(sectionAppearance, "interface")
		r.settle(t)
		r.clickLabel(t, "Dusk")
		r.settle(t)
		r.click(t, r.glyphAt(t, lichPackKey))
		r.settle(t)
		if v := s.theme.look.view(); v.resolved.def.ID != worn || !v.followSystem {
			t.Errorf("dark %v: wears %q following %v, want %q following", dark, v.resolved.def.ID, v.followSystem, worn)
		}
	}
}

// A pack's page says "In use" of the variant on screen alone: with Auto on, the
// chosen one the pair stands in for offers Use, which pins it.
func TestAPacksPageOffersUseOnTheVariantNotOnScreen(t *testing.T) {
	const repo = "o/forest-lich"
	packs := map[string]struct{ dark, light string }{
		repo:        {"forest-night", "forest-day"},
		lichPackKey: {themeDark, themeLight},
	}
	for key, pack := range packs {
		for _, chosen := range []string{pack.dark, pack.light} {
			for _, systemDark := range []bool{false, true} {
				t.Run(fmt.Sprintf("%s/chosen %s/dark %v", key, chosen, systemDark), func(t *testing.T) {
					s, r, f := themesFrames(t)
					night, day := customTheme("forest-night", "Forest Night"), customTheme("forest-day", "Forest Day")
					night.Pair, day.Pair, day.Scheme = day.ID, night.ID, themeSchemeLight
					night.Source = &backend.ThemeSource{URL: "https://github.com/" + repo, Version: "1.0.0"}
					day.Source = night.Source
					f.themes = append(f.themes, night, day)
					if err := s.theme.look.load(); err != nil {
						t.Fatal(err)
					}
					s.theme.look.setSystemDark(systemDark)
					s.theme.look.applySelection(backend.ThemeSelection{Theme: chosen, FollowSystem: true})
					other := pack.light
					if !systemDark {
						other = pack.dark
					}
					r.size = image.Pt(1200, 2400)
					s.showPack(key)
					r.settle(t)
					r.clickLabel(t, i18n.T("settings.themesPage.use"))
					r.settle(t)
					if v := s.theme.look.view(); v.selected != other || v.resolved.def.ID != other || v.followSystem {
						t.Errorf("Use chose %q wearing %q following %v, want %q pinned", v.selected, v.resolved.def.ID, v.followSystem, other)
					}
				})
			}
		}
	}
}

// A pack row's Use names no variant: it wears the pack's one in the window's
// scheme, else the one it has, and leaves Auto as it is.
func TestAPacksUseKeepsTheWindowsScheme(t *testing.T) {
	const repo = "o/forest-lich"
	// by window: light, then dark
	packs := map[string][2]string{
		repo:        {"forest-day", "forest-night"},
		lichPackKey: {themeLight, themeDark},
		"sun":       {"sun", "sun"},
		"dusk":      {"dusk", "dusk"},
	}
	for key, pack := range packs {
		for i, light := range []bool{true, false} {
			for _, follow := range []bool{true, false} {
				t.Run(fmt.Sprintf("%s/light %v/auto %v", key, light, follow), func(t *testing.T) {
					s, r, f := themesFrames(t)
					theme := func(id, name, pair string, isLight bool) backend.Theme {
						th := customTheme(id, name)
						th.Pair = pair
						if isLight {
							th.Scheme = themeSchemeLight
						}
						return th
					}
					night, day := theme("forest-night", "Forest Night", "forest-day", false), theme("forest-day", "Forest Day", "forest-night", true)
					night.Source = &backend.ThemeSource{URL: "https://github.com/" + repo, Version: "1.0.0"}
					day.Source = night.Source
					// paper and slate are what the window wears before the click, in no pack under test.
					f.themes = append(f.themes, night, day, theme("sun", "Sun", "", true), theme("dusk", "Dusk", "", false),
						theme("paper", "Paper", "slate", true), theme("slate", "Slate", "paper", false))
					if err := s.theme.look.load(); err != nil {
						t.Fatal(err)
					}
					worn := "slate"
					if light && !follow {
						worn = "paper"
					}
					s.theme.look.setSystemDark(!light)
					s.theme.look.applySelection(backend.ThemeSelection{Theme: worn, FollowSystem: follow})
					r.size = image.Pt(1200, 2400)
					r.settle(t)
					s.theme.page.row(key).use.Click()
					r.settle(t)
					want := pack[i]
					if v := s.theme.look.view(); v.selected != want || v.resolved.def.ID != want || v.followSystem != follow {
						t.Errorf("Use chose %q wearing %q following %v, want %q following %v", v.selected, v.resolved.def.ID, v.followSystem, want, follow)
					}
				})
			}
		}
	}
}
