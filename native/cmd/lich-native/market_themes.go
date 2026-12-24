package main

import (
	"slices"
	"strings"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/widget"

	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

// sectionThemes is the Marketplace's Themes page. themesPage is the page of
// Appearance it was, which a stored or typed id still names.
const (
	sectionThemes = "themes"
	themesPage    = "themes"
)

// themesCatalogKey and themesInstalledKey name the page's two search results;
// nothing is stored under them.
const (
	themesCatalogKey   = "themes.catalog"
	themesInstalledKey = "themes.installed"
)

// themesPageState is the Themes page's state: its search and filter, each
// pack's row and the detail a row opens.
type themesPageState struct {
	query      widget.Editor
	clearQuery ui.Clickable
	scheme     ui.Enum
	// shownQuery is the query the rows were built from.
	shownQuery string
	retry      ui.Clickable
	check      ui.Clickable
	rows       map[string]*packRowState
	broken     map[string]*ui.Clickable
	// detail is the key of the pack whose page is open, "" for the list.
	detail     string
	back, repo ui.Clickable
	variants   map[string]*ui.Clickable

	installFrom          ui.Clickable
	installPanel         ui.DropdownPanelState
	url                  widget.Editor
	install, choose, tpl ui.Clickable
}

// packRowState is one pack's row, or its page's head.
type packRowState struct {
	row                  marketRowState
	use, install, update ui.Clickable
	more                 ui.Clickable
	menu, context        ui.MenuState
	moreTip              ui.Tooltip
}

func (g *themesPageState) row(key string) *packRowState {
	if g.rows == nil {
		g.rows = map[string]*packRowState{}
	}
	r, ok := g.rows[key]
	if !ok {
		r = new(packRowState)
		g.rows[key] = r
	}
	return r
}

func (g *themesPageState) variant(id string) *ui.Clickable {
	if g.variants == nil {
		g.variants = map[string]*ui.Clickable{}
	}
	return clickableOf(g.variants, id)
}

// themesAttention is whether an installed theme has something to look at: an
// update, or one that can't load.
func themesAttention(v appearanceView) bool {
	return len(v.broken) > 0 || slices.ContainsFunc(v.themes, func(e themeEntry) bool { return e.def.Latest != nil })
}

func (s *settingsScreen) showPack(key string) {
	s.theme.page.detail = key
}

// themePacks is what the page holds: the installed packs and, once the catalog
// is read, the listed ones that are not.
func (s *settingsScreen) themePacks(v appearanceView) (installed, available []marketPack, cat *themeCatalog, readErr string) {
	p := s.theme
	if p.catalog != nil {
		cat, readErr = p.catalog.read()
	}
	installed = installedPacks(v, cat, p.lookOf)
	return installed, availablePacks(cat, installed), cat, readErr
}

// themesPageRows is the page's rows: a pack's page while one is open, else the
// search over Installed and Available.
func (s *settingsScreen) themesPageRows(th *ui.Theme) []layout.Widget {
	p := s.theme
	if p == nil || p.look == nil {
		return nil
	}
	g := &p.page
	v := p.look.view()
	installed, available, cat, readErr := s.themePacks(v)
	if g.detail != "" {
		all := append(slices.Clone(installed), available...)
		if i := slices.IndexFunc(all, func(m marketPack) bool { return m.key == g.detail }); i >= 0 {
			return s.themeDetail(th, v, all[i])
		}
		g.detail = "" // removed, and the catalog does not list it
	}
	if g.scheme.Value == "" {
		g.scheme.Value = themeFilterAll
	}
	g.shownQuery = g.query.Text()
	rows := []layout.Widget{marketTitle(th, i18n.T("settings.themesPage.title")), s.themeSearch(th)}
	shown := packsShown(installed, g.scheme.Value, g.shownQuery)
	broken := brokenShown(v.broken, g.shownQuery)
	if len(shown)+len(broken) > 0 {
		rows = append(rows, marketHeading(th, i18n.T("settings.market.installed"), s.themeCheck(th, v)),
			marketGrid(len(shown)+len(broken), func(gtx C, i int) D {
				if i < len(shown) {
					return s.packRow(gtx, th, v, shown[i])
				}
				return s.brokenThemeRow(gtx, th, broken[i-len(shown)])
			}))
	}
	listed := packsShown(available, g.scheme.Value, g.shownQuery)
	heading := marketHeading(th, i18n.T("settings.market.available"), nil)
	switch {
	case p.catalog == nil:
	case cat == nil && readErr != "":
		rows = append(rows, heading, marketReadFailed(th, &g.retry, i18n.T("settings.themesPage.readFailed"), readErr, p.catalog.retry))
	case cat == nil:
		rows = append(rows, heading, marketGrid(4, func(gtx C, _ int) D { return marketSkeleton(gtx, th) }))
	case len(listed) > 0:
		rows = append(rows, heading, marketGrid(len(listed), func(gtx C, i int) D { return s.packRow(gtx, th, v, listed[i]) }))
	case len(shown)+len(broken) == 0:
		rows = append(rows, func(gtx C) D {
			return layout.Inset{Top: ui.Space(4)}.Layout(gtx, th.Text(ui.TextSM, i18n.T("settings.themesPage.noMatch")).Muted().Layout)
		})
	}
	return rows
}

// brokenShown is the broken themes the search matches.
func brokenShown(broken []backend.BrokenTheme, query string) []backend.BrokenTheme {
	query = strings.ToLower(strings.TrimSpace(query))
	var shown []backend.BrokenTheme
	for _, b := range broken {
		if strings.Contains(strings.ToLower(b.ID), query) {
			shown = append(shown, b)
		}
	}
	return shown
}

// themeSearch is the search, the scheme filter and Install from….
func (s *settingsScreen) themeSearch(th *ui.Theme) layout.Widget {
	return func(gtx C) D {
		g := &s.theme.page
		filter := func(gtx C) D {
			return th.ToggleGroup(&g.scheme,
				ui.ToggleItem{Value: themeFilterAll, Text: i18n.T("settings.themesPage.all")},
				ui.ToggleItem{Value: themeFilterDark, Text: i18n.T("settings.themesPage.dark")},
				ui.ToggleItem{Value: themeFilterLight, Text: i18n.T("settings.themesPage.light")},
			).Layout(gtx)
		}
		if g.scheme.Update(gtx) {
			gtx.Execute(op.InvalidateCmd{})
		}
		d := marketSearch(gtx, th, &g.query, &g.clearQuery, i18n.T("settings.themesPage.search"), filter, s.themeInstallFrom(th))
		if g.query.Text() != g.shownQuery {
			gtx.Execute(op.InvalidateCmd{})
		}
		return d
	}
}

// themeCheck is Check for updates, nil with no theme from a repository.
func (s *settingsScreen) themeCheck(th *ui.Theme, v appearanceView) layout.Widget {
	if !slices.ContainsFunc(v.themes, func(e themeEntry) bool { return e.def.Source != nil }) {
		return nil
	}
	return func(gtx C) D {
		p := s.theme
		checking := p.snapshot().checking
		if p.page.check.Clicked(gtx) && !checking {
			p.checkUpdates()
		}
		b := th.Button(&p.page.check, i18n.T("settings.themePicker.checkUpdates"))
		b.Variant, b.Size, b.Disabled = ui.VariantGhost, ui.SizeSM, checking
		return b.Layout(gtx)
	}
}

// packRow is one pack: its picture, its variants and where it came from, with
// Use, Install or Update, and Remove in its menu.
func (s *settingsScreen) packRow(gtx C, th *ui.Theme, v appearanceView, m marketPack) D {
	p := s.theme
	r := p.page.row(m.key)
	s.packClicks(gtx, v, m, r)
	if r.row.open.Clicked(gtx) {
		s.showPack(m.key)
		gtx.Execute(op.InvalidateCmd{})
	}
	meta := m.publisher
	if m.bundled {
		meta = i18n.T("settings.themesPage.comesWithLich")
	}
	if version, _ := m.latest(); version != "" {
		meta += " · " + i18n.T("settings.themePicker.updateAvailable", i18n.Args{"version": version})
	}
	row := marketRow{
		state: &r.row, name: m.name, official: m.official,
		cover: themeThumb(m.thumb(v)),
		// wraps: on a narrow page a cut line loses the schemes it names
		desc: func(gtx C, th *ui.Theme) D { return th.Text(ui.TextXS, variantsLine(m)).Muted().Wrapped().Layout(gtx) },
		meta: func(gtx C, th *ui.Theme) D {
			return th.Text(ui.Text2XS, meta).In(th.Dim()).Truncated().Layout(gtx)
		},
		forceHover: r.menu.Opened() || r.context.Opened(),
		actions:    func(th *ui.Theme) []layout.Widget { return s.packActions(th, v, m, r) },
	}
	if !m.installed || m.bundled {
		return row.layout(gtx, th)
	}
	row.more = func(gtx C, th *ui.Theme) D { return s.packMore(gtx, th, m, r) }
	return th.ContextMenuLazy(s.root, &r.context, func() []ui.MenuEntry { return s.packMenu(m) }).
		Layout(gtx, func(gtx C) D { return row.layout(gtx, th) })
}

// packClicks acts on a pack's buttons, on its row or its page.
func (s *settingsScreen) packClicks(gtx C, v appearanceView, m marketPack, r *packRowState) {
	p := s.theme
	busy := p.snapshot()
	if r.use.Clicked(gtx) {
		p.use(m.preferred(v.resolved.light()), m.name)
		gtx.Execute(op.InvalidateCmd{})
	}
	if r.install.Clicked(gtx) && m.listed != nil && s.themeRefusal(m) == "" && !busy.importing {
		p.installCatalog(m.listed.def.ID, false, nil)
	}
	if _, id := m.latest(); r.update.Clicked(gtx) && id != "" && busy.updating == "" {
		p.updateTheme(id)
	}
}

// packActions is Update while a newer version waits, then In use or Use, or
// Install for a listed one.
func (s *settingsScreen) packActions(th *ui.Theme, v appearanceView, m marketPack, r *packRowState) []layout.Widget {
	if !m.installed {
		return []layout.Widget{s.themeInstall(th, m, r, ui.VariantSecondary)}
	}
	var out []layout.Widget
	if version, _ := m.latest(); version != "" {
		b := th.Button(&r.update, i18n.T("settings.themesPage.update"))
		b.Variant, b.Size, b.Disabled = ui.VariantSecondary, ui.SizeSM, s.theme.snapshot().updating != ""
		out = append(out, b.Layout)
	}
	if m.inUse(v) {
		out = append(out, func(gtx C) D {
			return layout.Inset{Left: ui.Space(2), Right: ui.Space(2)}.Layout(gtx, th.Text(ui.TextXS, i18n.T("settings.themesPage.inUse")).Muted().Layout)
		})
	} else {
		b := th.Button(&r.use, i18n.T("settings.themesPage.use"))
		b.Variant, b.Size = ui.VariantSecondary, ui.SizeSM
		out = append(out, b.Layout)
	}
	return out
}

// themeInstall is Install, busy while an install runs, or why lich will not
// install the pack.
func (s *settingsScreen) themeInstall(th *ui.Theme, m marketPack, r *packRowState, v ui.Variant) layout.Widget {
	if why := s.themeRefusal(m); why != "" {
		return th.Text(ui.TextXS, why).Muted().Layout
	}
	b := th.Button(&r.install, i18n.T("settings.importThemeDialog.install"))
	b.Variant, b.Size = v, ui.SizeSM
	if s.theme.snapshot().importing {
		b.Text, b.Disabled = i18n.T("settings.importThemeDialog.installing"), true
	}
	return b.Layout
}

// themeRefusal is why lich will not install a pack, "" when it will: one
// written for a newer lich than this one.
func (s *settingsScreen) themeRefusal(m marketPack) string {
	if m.listed == nil {
		return ""
	}
	if need := m.listed.def.MinLichVersion; olderRelease(s.updates.version(), need) {
		return i18n.T("settings.themesPage.needsLich", i18n.Args{"version": strings.TrimPrefix(need, "v")})
	}
	return ""
}

func (s *settingsScreen) packMore(gtx C, th *ui.Theme, m marketPack, r *packRowState) D {
	hint := i18n.T("settings.themesPage.rowOptions", i18n.Args{"name": m.name})
	return th.DropdownMenu(s.root, &r.menu, s.packMenu(m)).Layout(gtx, func(gtx C) D {
		return th.Tooltip(s.root, &r.moreTip, hint).Layout(gtx, func(gtx C) D {
			b := th.Button(&r.more, "")
			b.Icon, b.Variant, b.Size = icExtensionMore, ui.VariantGhost, ui.SizeIconSM
			return b.Layout(gtx)
		})
	})
}

// packMenu is an imported pack's menu: Remove, which asks first.
func (s *settingsScreen) packMenu(m marketPack) []ui.MenuEntry {
	return []ui.MenuEntry{{Label: i18n.T("settings.extensionsSettings.removeMenuItem"), Icon: icTrash, Variant: ui.VariantDestructive, OnClick: func() {
		s.theme.askRemove(removalOf(m))
		// The dialogs were laid out before the menu took the click.
		s.invalidate()
	}}}
}

// removalOf is what removing a pack asks and does.
func removalOf(m marketPack) themeRemoval {
	r := themeRemoval{name: m.name, description: i18n.T("settings.themesPage.removeVariants", i18n.Args{"count": len(m.themes)})}
	for _, t := range m.themes {
		r.ids = append(r.ids, t.def.ID)
	}
	if m.repo() == "" {
		r.description = i18n.T("settings.appearanceSettings.removeThemeDescription", i18n.Args{"name": m.name})
	}
	return r
}

// brokenThemeRow is a theme lich cannot load: its reason and Remove.
func (s *settingsScreen) brokenThemeRow(gtx C, th *ui.Theme, b backend.BrokenTheme) D {
	p := s.theme
	if p.page.broken == nil {
		p.page.broken = map[string]*ui.Clickable{}
	}
	click := clickableOf(p.page.broken, b.ID)
	if click.Clicked(gtx) {
		p.askRemove(themeRemoval{name: b.ID, ids: []string{b.ID}, description: i18n.T("settings.appearanceSettings.removeThemeDescription", i18n.Args{"name": b.ID})})
		// The dialogs were laid out before the row took the click.
		gtx.Execute(op.InvalidateCmd{})
	}
	return marketRow{
		name:  b.ID,
		cover: marketGlyphCover(icTriangleAlert, th.Soft()),
		desc: func(gtx C, th *ui.Theme) D {
			l := th.Text(ui.TextXS, i18n.T("settings.themesPage.cantLoad", i18n.Args{"reason": b.Reason})).Muted()
			l.MaxLines = 0
			return l.Layout(gtx)
		},
		actions: func(th *ui.Theme) []layout.Widget {
			button := th.Button(click, i18n.T("settings.brokenThemeList.remove"))
			button.Variant, button.Size = ui.VariantSecondary, ui.SizeSM
			return []layout.Widget{button.Layout}
		},
	}.layout(gtx, th)
}
