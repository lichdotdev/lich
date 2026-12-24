package main

import (
	"cmp"
	"slices"
	"strings"

	"github.com/lichdotdev/lich/native/i18n"
)

// lichPackKey is the pack the bundled themes make, lich's own.
const lichPackKey = "lich"

// marketPack is one row of Themes: a whole pack, installed, listed or both.
// Update and Remove act on all its themes; a theme imported from a file is a
// pack of one.
type marketPack struct {
	// key names the pack across an install: its repository, or the theme of
	// an imported file.
	key, name, publisher string
	bundled, official    bool
	// listed is the catalog's listing, nil while it lists none.
	listed *themePack
	// themes are the installed ones, else the listing's.
	themes    []themeLook
	installed bool
}

func (p marketPack) holds(id string) bool {
	return slices.ContainsFunc(p.themes, func(t themeLook) bool { return t.def.ID == id })
}

// cover is the theme a pack's picture is drawn in: its first dark one, else
// its first.
func (p marketPack) cover() themeLook { return themePack{themes: p.themes}.cover() }

// thumb is the theme a pack's picture is painted from on a window wearing v:
// lich's own follows a light window, every other pack keeps its cover.
func (p marketPack) thumb(v appearanceView) themeLook {
	if p.bundled && v.resolved.light() {
		if i := slices.IndexFunc(p.themes, func(t themeLook) bool { return t.light() }); i >= 0 {
			return p.themes[i]
		}
	}
	return p.cover()
}

func (p marketPack) schemes() (dark, light bool) { return themePack{themes: p.themes}.schemes() }

// latest is the newer version waiting and the installed theme an update is
// asked through, both "" for none.
func (p marketPack) latest() (version, id string) {
	for _, t := range p.themes {
		if p.installed && t.def.Latest != nil {
			return t.def.Latest.Version, t.def.ID
		}
	}
	return "", ""
}

// version is the installed one, else the listed.
func (p marketPack) version() string {
	if p.installed && len(p.themes) > 0 && p.themes[0].def.Source != nil {
		return p.themes[0].def.Source.Version
	}
	if p.listed != nil {
		return p.listed.def.Version
	}
	return ""
}

// repo is the pack's repository, "" for lich's own and an imported file.
func (p marketPack) repo() string {
	if p.listed != nil {
		return p.listed.def.Repo
	}
	if p.installed && len(p.themes) > 0 && p.themes[0].def.Source != nil {
		return p.themes[0].def.Source.URL
	}
	return ""
}

// inUse is whether one of the pack's themes is chosen or on screen.
func (p marketPack) inUse(v appearanceView) bool {
	return p.installed && (p.holds(v.selected) || p.holds(v.resolved.def.ID))
}

// preferred is the theme a row's Use chooses: the pack's first of the window's
// scheme, else its cover.
func (p marketPack) preferred(light bool) string {
	if i := slices.IndexFunc(p.themes, func(t themeLook) bool { return t.light() == light }); i >= 0 {
		return p.themes[i].def.ID
	}
	return p.cover().def.ID
}

// variantName is a theme's name less its pack's, the name itself when that
// leaves nothing: Rosé Pine's Dawn, Moon and Rosé Pine.
func (p marketPack) variantName(t themeLook) string {
	if rest := strings.TrimSpace(strings.TrimPrefix(t.def.Name, p.name)); rest != "" && rest != t.def.Name {
		return rest
	}
	return t.def.Name
}

// installedPacks groups the window's themes into packs: lich's own first, then
// the rest by name, each with its listing while cat lists its repository.
func installedPacks(v appearanceView, cat *themeCatalog, look func(themeEntry) themeLook) []marketPack {
	lich := marketPack{key: lichPackKey, name: lichPackKey, bundled: true, official: true, installed: true}
	byKey := map[string]*marketPack{}
	var order []*marketPack
	for _, e := range v.themes {
		if e.def.Origin != themeOriginCustom {
			lich.themes = append(lich.themes, look(e))
			continue
		}
		key := e.def.ID
		if e.def.Source != nil {
			key = repoLabel(e.def.Source.URL)
		}
		p, ok := byKey[key]
		if !ok {
			p = &marketPack{key: key, installed: true}
			byKey[key] = p
			order = append(order, p)
		}
		p.themes = append(p.themes, look(e))
	}
	out := make([]marketPack, 0, len(order)+1)
	for _, p := range order {
		p.describe(cat)
		out = append(out, *p)
	}
	slices.SortStableFunc(out, func(a, b marketPack) int { return strings.Compare(strings.ToLower(a.name), strings.ToLower(b.name)) })
	if len(lich.themes) == 0 {
		return out
	}
	return append([]marketPack{lich}, out...)
}

// describe fills an installed pack's name and publisher from its listing, else
// from the repository it came from.
func (p *marketPack) describe(cat *themeCatalog) {
	first := p.themes[0].def
	if pack, ok := cat.fromRepo(first.Source); ok {
		p.listed, p.name, p.publisher, p.official = &pack, pack.def.Name, pack.def.Publisher, pack.def.Official
		return
	}
	p.name = first.Name
	if first.Source == nil {
		p.publisher = i18n.T("settings.themesPage.imported")
		return
	}
	owner, repo, ok := strings.Cut(repoLabel(first.Source.URL), "/")
	p.publisher = owner
	if ok && len(p.themes) > 1 {
		// a theme repository is named <pack>-lich (docs/themes.md)
		p.name = strings.TrimSuffix(repo, "-lich")
	}
}

// availablePacks is what the catalog lists and is not installed, the most
// recently updated first.
func availablePacks(cat *themeCatalog, installed []marketPack) []marketPack {
	if cat == nil {
		return nil
	}
	have := map[string]bool{}
	for _, p := range installed {
		have[p.key] = true
	}
	var out []marketPack
	for _, pack := range cat.packs {
		key := repoLabel(pack.def.Repo)
		if have[key] {
			continue
		}
		out = append(out, marketPack{key: key, name: pack.def.Name, publisher: pack.def.Publisher, official: pack.def.Official, listed: &pack, themes: pack.themes})
	}
	slices.SortStableFunc(out, func(a, b marketPack) int {
		return cmp.Or(strings.Compare(b.listed.def.Updated, a.listed.def.Updated), strings.Compare(strings.ToLower(a.name), strings.ToLower(b.name)))
	})
	return out
}

// The scheme filter's values.
const (
	themeFilterAll   = "all"
	themeFilterDark  = "dark"
	themeFilterLight = "light"
)

// packsShown is the packs the scheme filter and the query leave, matched on
// name, publisher and description.
func packsShown(packs []marketPack, scheme, query string) []marketPack {
	q := strings.ToLower(strings.TrimSpace(query))
	var out []marketPack
	for _, p := range packs {
		dark, light := p.schemes()
		if scheme == themeFilterDark && !dark || scheme == themeFilterLight && !light {
			continue
		}
		fields := []string{p.name, p.publisher}
		if p.listed != nil {
			fields = append(fields, p.listed.def.Description)
		}
		if q != "" && !slices.ContainsFunc(fields, func(f string) bool { return strings.Contains(strings.ToLower(f), q) }) {
			continue
		}
		out = append(out, p)
	}
	return out
}

// variantsLine is "3 variants · dark & light", in one sentence per scheme mix.
func variantsLine(p marketPack) string {
	args := i18n.Args{"count": len(p.themes)}
	switch dark, light := p.schemes(); {
	case dark && light:
		return i18n.T("settings.themesPage.variantsBoth", args)
	case light:
		return i18n.T("settings.themesPage.variantsLight", args)
	}
	return i18n.T("settings.themesPage.variantsDark", args)
}

// packPairs names the themes that are each other's pair, "Dawn ↔ Rosé Pine".
func packPairs(p marketPack) string {
	var pairs []string
	for i, a := range p.themes {
		for _, b := range p.themes[i+1:] {
			if a.def.Pair == b.def.ID && b.def.Pair == a.def.ID {
				pairs = append(pairs, p.variantName(a)+" ↔ "+p.variantName(b))
			}
		}
	}
	return strings.Join(pairs, ", ")
}
