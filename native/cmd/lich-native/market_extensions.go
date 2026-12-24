package main

import (
	"image"
	"image/color"
	"slices"
	"strings"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/widget"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/extension"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

// extensionsPage is the Extensions page's state: its search, each listing's
// row and the detail a row opens.
type extensionsPage struct {
	query      widget.Editor
	clearQuery ui.Clickable
	// shownQuery is the query the rows were built from.
	shownQuery string
	retry      ui.Clickable
	listings   map[string]*listingState
	// detail is the id of the extension whose page is open, "" for the list.
	detail       string
	back, readme ui.Clickable
}

// listingState is an available extension's row.
type listingState struct {
	row     marketRowState
	install ui.Clickable
}

func (g *extensionsPage) listing(id string) *listingState {
	if g.listings == nil {
		g.listings = map[string]*listingState{}
	}
	l, ok := g.listings[id]
	if !ok {
		l = new(listingState)
		g.listings[id] = l
	}
	return l
}

func (s *settingsScreen) showExtension(id string) {
	s.extensions.page.detail = id
}

// extensionsAttention is whether an installed extension has something to
// look at: an update, a failure, or the catalog taking it down.
func extensionsAttention(list []backend.Extension) bool {
	return slices.ContainsFunc(list, func(e backend.Extension) bool {
		return e.Latest != "" || e.Revoked != "" || e.Status == api.ExtensionFailed || e.Status == api.ExtensionInvalid
	})
}

func (s *settingsScreen) installedList() []backend.Extension {
	if s.extensions.store == nil {
		return nil
	}
	return s.extensions.store.all()
}

func (s *settingsScreen) catalogRead() (*backend.ExtensionCatalog, string) {
	if s.extensions.catalog == nil {
		return nil, ""
	}
	return s.extensions.catalog.read()
}

// extensionsPage is the page's rows: a listing's detail while one is open,
// else the search over Installed and Available.
func (s *settingsScreen) extensionsPage(th *ui.Theme) []layout.Widget {
	g := &s.extensions.page
	installed := s.installedList()
	cat, readErr := s.catalogRead()
	if g.detail != "" {
		if rows := s.extensionDetail(th, cat, installed, g.detail); rows != nil {
			return rows
		}
		g.detail = "" // removed, and the catalog does not list it
	}
	g.shownQuery = g.query.Text()
	query := strings.ToLower(strings.TrimSpace(g.shownQuery))
	rows := []layout.Widget{
		marketTitle(th, i18n.T("settings.settings.section.extensions")),
		s.extensionSearch(th),
	}
	var matched []backend.Extension
	for _, e := range installed {
		if query == "" || installedMatches(e, cat, query) {
			matched = append(matched, e)
		}
	}
	if len(matched) > 0 {
		rows = append(rows, marketHeading(th, i18n.T("settings.market.installed"), s.extensionCheck(th, installed)),
			marketGrid(len(matched), func(gtx C, i int) D { return s.installedExtension(gtx, th, cat, matched[i]) }))
	}
	var available []extension.CatalogEntry
	if cat != nil {
		available = availableListings(cat.Catalog, installed, query)
	}
	heading := marketHeading(th, i18n.T("settings.market.available"), nil)
	switch {
	case s.extensions.catalog == nil:
	case cat == nil && readErr != "":
		rows = append(rows, heading, s.catalogReadFailed(th, readErr))
	case cat == nil:
		rows = append(rows, heading, marketGrid(4, func(gtx C, _ int) D { return marketSkeleton(gtx, th) }))
	case len(available) > 0:
		rows = append(rows, heading, marketGrid(len(available), func(gtx C, i int) D { return s.availableExtension(gtx, th, cat, available[i]) }))
	case query != "" && len(matched) == 0:
		rows = append(rows, func(gtx C) D {
			return layout.Inset{Top: ui.Space(4)}.Layout(gtx, th.Text(ui.TextSM, i18n.T("settings.extensionsSettings.catalog.noMatch")).Muted().Layout)
		})
	}
	return rows
}

// extensionSearch is the search and Install from…, the catalog's error under
// them while no detail page shows it.
func (s *settingsScreen) extensionSearch(th *ui.Theme) layout.Widget {
	return func(gtx C) D {
		p := &s.extensions
		g := &p.page
		if p.snapshot().asking {
			p.installPanel.Close()
		}
		d := withErrorLine(gtx, th, p.snapshot().errorAt(installFromCatalog), 0, func(gtx C) D {
			return marketSearch(gtx, th, &g.query, &g.clearQuery, i18n.T("settings.market.searchExtensions"), s.installFromButton(th))
		})
		if g.query.Text() != g.shownQuery {
			gtx.Execute(op.InvalidateCmd{})
		}
		return d
	}
}

// installFromButton opens the panel of the other ways in, a GitHub URL and a
// folder.
func (s *settingsScreen) installFromButton(th *ui.Theme) layout.Widget {
	return func(gtx C) D {
		p := &s.extensions
		pop := th.DropdownPanel(s.root, &p.installPanel, extensionInstallPanelW, func(gtx C, th *ui.Theme) D {
			return layout.UniformInset(extensionInstallPanelPad).Layout(gtx, func(gtx C) D { return s.installSources(gtx, th) })
		})
		pop.AlignEnd = true
		open := th.Button(&p.installFrom, i18n.T("settings.extensionsSettings.installFrom"))
		open.Size, open.Lit = ui.SizeSM, p.installPanel.Opened()
		return pop.Layout(gtx, open.Layout)
	}
}

// extensionCheck is Check for updates, nil with nothing installed from a
// release.
func (s *settingsScreen) extensionCheck(th *ui.Theme, installed []backend.Extension) layout.Widget {
	if !slices.ContainsFunc(installed, func(e backend.Extension) bool { return e.Release != "" }) {
		return nil
	}
	return func(gtx C) D {
		p := &s.extensions
		if p.check.Clicked(gtx) {
			s.checkExtensionUpdates()
		}
		b := th.Button(&p.check, i18n.T("settings.extensionsSettings.checkUpdates"))
		b.Variant, b.Size = ui.VariantGhost, ui.SizeSM
		if p.snapshot().checking {
			b.Text, b.Disabled = i18n.T("settings.extensionsSettings.checkingUpdates"), true
		}
		return b.Layout(gtx)
	}
}

// catalogReadFailed says the catalog could not be read and that a GitHub
// URL still installs, over the backend's words, Try again on its right.
func (s *settingsScreen) catalogReadFailed(th *ui.Theme, err string) layout.Widget {
	g := &s.extensions.page
	return marketReadFailed(th, &g.retry, i18n.T("settings.extensionsSettings.catalog.readFailed"), err, s.extensions.catalog.retry)
}

func marketReadFailed(th *ui.Theme, retry *ui.Clickable, what, err string, again func()) layout.Widget {
	return func(gtx C) D {
		if retry.Clicked(gtx) {
			again()
		}
		b := th.Button(retry, i18n.T("common.action.tryAgain"))
		b.Variant, b.Size = ui.VariantSecondary, ui.SizeSM
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Flexed(1, func(gtx C) D {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(th.Text(ui.TextSM, what).Muted().Wrapped().Layout),
					ui.VGap(1),
					layout.Rigid(th.Text(ui.TextXS, err).Mono().In(th.Dim()).Wrapped().Layout),
				)
			}),
			ui.Gap(3),
			layout.Rigid(b.Layout),
		)
	}
}

// availableListings is what the catalog lists and is not installed, matching
// query, the most recently released first.
func availableListings(cat extension.Catalog, installed []backend.Extension, query string) []extension.CatalogEntry {
	var out []extension.CatalogEntry
	for _, e := range cat.Extensions {
		if _, has := installedAs(installed, e.ID); has || query != "" && !entryMatches(e, query) {
			continue
		}
		out = append(out, e)
	}
	slices.SortStableFunc(out, byRelease)
	return out
}

// installedMatches is whether an installed extension matches query, by its
// own words or its listing's.
func installedMatches(e backend.Extension, cat *backend.ExtensionCatalog, query string) bool {
	if entry, ok := installedListing(cat, e); ok && entryMatches(entry, query) {
		return true
	}
	for _, field := range []string{extensionName(e), extensionDescription(e), e.ID} {
		if strings.Contains(strings.ToLower(field), query) {
			return true
		}
	}
	return false
}

// listedAs is the listing of id, while the catalog is read and lists it.
func listedAs(cat *backend.ExtensionCatalog, id string) (extension.CatalogEntry, bool) {
	if cat == nil {
		return extension.CatalogEntry{}, false
	}
	return detailEntry(cat, id)
}

// installedListing is the listing an installed extension came from. An id is
// anybody's to take, so it is the catalog's only when its source is the listed
// repository, matched as the backend matches it.
func installedListing(cat *backend.ExtensionCatalog, e backend.Extension) (extension.CatalogEntry, bool) {
	entry, ok := listedAs(cat, e.ID)
	if !ok || e.Source == "" || !strings.EqualFold(entry.Repo, e.Source) {
		return extension.CatalogEntry{}, false
	}
	return entry, true
}

// releasedAgo is how long ago a listing's release came out.
func releasedAgo(released string, now time.Time) string {
	t, err := time.Parse(time.RFC3339, released)
	if err != nil {
		return released
	}
	return agoLabel(t.Unix(), now)
}

// listingMeta is the publisher and how long ago the listing was updated.
func listingMeta(entry extension.CatalogEntry) func(gtx C, th *ui.Theme) D {
	return func(gtx C, th *ui.Theme) D {
		text := entry.Publisher + " · " + i18n.T("settings.market.updated", i18n.Args{"ago": releasedAgo(entry.Released, gtx.Now)})
		return th.Text(ui.Text2XS, text).In(th.Dim()).Truncated().Layout(gtx)
	}
}

func mutedText(text string) func(gtx C, th *ui.Theme) D {
	return func(gtx C, th *ui.Theme) D {
		label := th.Text(ui.TextXS, text).Muted()
		label.MaxLines = 2
		return label.Layout(gtx)
	}
}

// listingCover is the cover the publisher sent, else the listing's icon in
// the same space; a cover that fails to load leaves the icon.
func (s *settingsScreen) listingCover(entry extension.CatalogEntry) func(gtx C, th *ui.Theme) D {
	return func(gtx C, th *ui.Theme) D {
		if img := s.extensions.catalog.image(entry.Cover); img != nil {
			return marketPicture(gtx, img)
		}
		if img := s.extensions.catalog.image(entry.Icon); img != nil {
			return marketGlyphPicture(gtx, img)
		}
		return marketGlyphCover(s.extensions.glyph(string(entry.Glyph)), th.Soft())(gtx, th)
	}
}

// marketGlyphPicture is a listing's icon centred in the cover's space.
func marketGlyphPicture(gtx C, src *ui.ImageData) D {
	size := gtx.Constraints.Max
	return layout.Center.Layout(gtx, func(gtx C) D {
		side := gtx.Dp(marketGlyph)
		gtx.Constraints = layout.Exact(size)
		gtx.Constraints.Min.X, gtx.Constraints.Min.Y = side, side
		gtx.Constraints.Max = gtx.Constraints.Min
		return marketPicture(gtx, src)
	})
}

// availableExtension is a listing's row: a click opens its page, Review &
// install stages it to the confirmation.
func (s *settingsScreen) availableExtension(gtx C, th *ui.Theme, cat *backend.ExtensionCatalog, entry extension.CatalogEntry) D {
	l := s.extensions.page.listing(entry.ID)
	if l.install.Clicked(gtx) {
		s.prepareInstall(installFromCatalog, entry.Repo)
		gtx.Execute(op.InvalidateCmd{})
	}
	if l.row.open.Clicked(gtx) {
		s.showExtension(entry.ID)
		gtx.Execute(op.InvalidateCmd{})
	}
	return marketRow{
		state: &l.row, name: entryName(entry), official: entry.Official,
		cover: s.listingCover(entry), desc: mutedText(entryDescription(entry)), meta: listingMeta(entry),
		actions: func(th *ui.Theme) []layout.Widget {
			return []layout.Widget{s.reviewInstall(th, cat, entry, &l.install, ui.VariantSecondary)}
		},
	}.layout(gtx, th)
}

// reviewInstall is Review & install, or the line saying there is no build for
// this system.
func (s *settingsScreen) reviewInstall(th *ui.Theme, cat *backend.ExtensionCatalog, entry extension.CatalogEntry, click *ui.Clickable, v ui.Variant) layout.Widget {
	if _, built := entry.Builds[cat.Platform]; !built {
		return th.Text(ui.TextXS, i18n.T("settings.extensionsSettings.catalog.notFor", i18n.Args{"os": systemName(cat.Platform)})).Muted().Layout
	}
	installing := s.extensions.snapshot().installing
	b := th.Button(click, i18n.T("settings.market.reviewInstall"))
	if installing == installFromCatalog {
		b.Text = i18n.T("settings.extensionsSettings.installing")
	}
	b.Variant, b.Size, b.Disabled = v, ui.SizeSM, installing != ""
	return b.Layout
}

// installedExtension is an installed one's row: a click opens its page, the
// right press and the ⋯ its menu, and an error from either lands under it.
func (s *settingsScreen) installedExtension(gtx C, th *ui.Theme, cat *backend.ExtensionCatalog, e backend.Extension) D {
	p := &s.extensions
	r := p.row(e.ID)
	s.extensionClicks(gtx, e, r)
	if r.row.open.Clicked(gtx) {
		s.showExtension(e.ID)
		gtx.Execute(op.InvalidateCmd{})
	}
	entry, listed := installedListing(cat, e)
	entries := func() []ui.MenuEntry { return s.extensionMenu(e) }
	row := marketRow{
		state: &r.row, name: extensionName(e), official: listed && entry.Official,
		cover: s.installedCover(e, entry), desc: extensionSecondLine(e), meta: s.extensionMeta(e, entry, listed, r),
		forceHover: r.menu.Opened() || r.context.Opened(),
		actions:    func(th *ui.Theme) []layout.Widget { return s.extensionButtons(th, e, r, ui.VariantSecondary) },
		more:       func(gtx C, th *ui.Theme) D { return s.extensionMore(gtx, th, e, r, entries()) },
	}
	card := func(gtx C) D {
		return th.ContextMenuLazy(s.root, &r.context, entries).Layout(gtx, func(gtx C) D { return row.layout(gtx, th) })
	}
	return withErrorLine(gtx, th, p.snapshot().errorAt(errAtRow(e.ID)), marketRowPad, card)
}

func (s *settingsScreen) installedCover(e backend.Extension, entry extension.CatalogEntry) func(gtx C, th *ui.Theme) D {
	return func(gtx C, th *ui.Theme) D {
		if s.extensions.catalog != nil {
			if img := s.extensions.catalog.image(entry.Cover); img != nil {
				return marketPicture(gtx, img)
			}
		}
		return marketGlyphCover(s.extensions.extensionIcon(e), th.Soft())(gtx, th)
	}
}

// extensionClicks acts on an installed extension's own buttons, on its row or
// its page.
func (s *settingsScreen) extensionClicks(gtx C, e backend.Extension, r *extensionRowState) {
	if r.restart.Clicked(gtx) {
		s.restartExtension(e.ID)
	}
	if r.update.Clicked(gtx) {
		s.updateExtension(e)
	}
	if r.remove.Clicked(gtx) {
		s.extensions.askRemove(e)
		// The dialogs were laid out before the row took the click.
		gtx.Execute(op.InvalidateCmd{})
	}
}

// extensionButtons is Remove for a revoked extension or Restart for a failed
// one, then Review update while a newer release waits.
func (s *settingsScreen) extensionButtons(th *ui.Theme, e backend.Extension, r *extensionRowState, variant ui.Variant) []layout.Widget {
	var out []layout.Widget
	button := func(c *ui.Clickable, key string, v ui.Variant) {
		b := th.Button(c, i18n.T(key))
		b.Variant, b.Size = v, ui.SizeSM
		out = append(out, b.Layout)
	}
	switch {
	case e.Revoked != "":
		button(&r.remove, "settings.extensionsSettings.removeMenuItem", ui.VariantDestructive)
	case e.Status == api.ExtensionFailed:
		button(&r.restart, "settings.extensionsSettings.restart", variant)
	}
	if e.Latest != "" {
		out = append(out, s.extensions.updateButton(th, e, r, variant))
	}
	return out
}

// updateButton is Review update, busy while this extension's update is staged
// and installed, off while any install runs.
func (p *extensionsSettings) updateButton(th *ui.Theme, e backend.Extension, r *extensionRowState, v ui.Variant) layout.Widget {
	b := th.Button(&r.update, i18n.T("settings.market.reviewUpdate"))
	installing := p.snapshot().installing
	if installing == errAtRow(e.ID) {
		b.Text = i18n.T("settings.extensionsSettings.updating")
	}
	b.Variant, b.Size, b.Disabled = v, ui.SizeSM, installing != ""
	return b.Layout
}

// extensionSecondLine is why the catalog took a revoked extension down or why
// an invalid one cannot run, else its description, else where it came from: the
// manifest asks a description only of a listed one.
func extensionSecondLine(e backend.Extension) func(gtx C, th *ui.Theme) D {
	return func(gtx C, th *ui.Theme) D {
		label := th.Text(ui.TextXS, extensionSourceLine(e)).Mono().Muted()
		switch {
		case e.Revoked != "":
			label = th.Text(ui.TextXS, i18n.T("settings.extensionsSettings.removedFromCatalog", i18n.Args{"reason": e.Revoked})).In(th.Destructive)
		case e.Status == api.ExtensionInvalid && e.Error != "":
			label = th.Text(ui.TextXS, e.Error).Muted()
		case extensionDescription(e) != "":
			label = th.Text(ui.TextXS, extensionDescription(e)).Muted()
		}
		label.MaxLines = 2
		return label.Layout(gtx)
	}
}

// rowStatus is the status a row shows: a revoked extension is stopped for
// good, its reason already on the row's second line.
func rowStatus(e backend.Extension) string {
	if e.Revoked != "" {
		return api.ExtensionStopped
	}
	return e.Status
}

// extensionMeta is the row's last line: the state of one that is not running,
// else the publisher and when the listing was updated, or where an unlisted one
// came from. A revoked one says nothing more.
func (s *settingsScreen) extensionMeta(e backend.Extension, entry extension.CatalogEntry, listed bool, r *extensionRowState) func(gtx C, th *ui.Theme) D {
	switch {
	case e.Revoked != "":
		return nil
	case e.Status != api.ExtensionRunning && e.Status != "":
		return func(gtx C, th *ui.Theme) D { return s.extensionStatus(gtx, th, e, r) }
	case listed:
		return listingMeta(entry)
	}
	return func(gtx C, th *ui.Theme) D {
		return th.Text(ui.Text2XS, extensionSourceLine(e)).In(th.Dim()).Truncated().Layout(gtx)
	}
}

// extensionStatus is the state's word; its tooltip holds where the extension
// came from, why it failed and what it may do.
func (s *settingsScreen) extensionStatus(gtx C, th *ui.Theme, e backend.Extension, r *extensionRowState) D {
	word := th.Text(ui.Text2XS, extensionStatusText(e.Status)).In(extensionStatusTone(th, e.Status))
	// The word keeps its own width, so the tooltip stands on it.
	gtx.Constraints.Min = image.Point{}
	if extensionSourceLine(e) == "" && e.Error == "" && len(e.Permissions) == 0 {
		return word.Layout(gtx)
	}
	return th.TooltipCard(s.root, &r.state, func(gtx C) D { return statusTip(gtx, th.On(th.Popover), e) }).Layout(gtx, word.Layout)
}

func statusTip(gtx C, th *ui.Theme, e backend.Extension) D {
	var children []layout.FlexChild
	add := func(w layout.Widget) {
		if len(children) > 0 {
			children = append(children, ui.VGap(3))
		}
		children = append(children, layout.Rigid(w))
	}
	if src := extensionSourceLine(e); src != "" {
		add(th.Text(ui.TextXS, src).Mono().Muted().Wrapped().Layout)
	}
	if err := tipError(e); err != "" {
		add(th.Text(ui.TextXS, err).Mono().Wrapped().Layout)
	}
	if len(e.Permissions) > 0 {
		add(func(gtx C) D { return permissionList(gtx, th, e.Permissions, nil) })
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

// extensionStatusTone is the status word's color: the destructive tone for
// what failed, the wait tone while restarting.
func extensionStatusTone(th *ui.Theme, status string) color.NRGBA {
	switch status {
	case api.ExtensionFailed, api.ExtensionInvalid:
		return th.Destructive
	case api.ExtensionRestarting:
		return th.ToneWait
	}
	return th.Dim()
}

// extensionMore is the ⋯ and the menu it opens.
func (s *settingsScreen) extensionMore(gtx C, th *ui.Theme, e backend.Extension, r *extensionRowState, entries []ui.MenuEntry) D {
	hint := i18n.T("settings.extensionsSettings.rowOptions", i18n.Args{"name": extensionName(e)})
	return th.DropdownMenu(s.root, &r.menu, entries).Layout(gtx, func(gtx C) D {
		return th.Tooltip(s.root, &r.moreTip, hint).Layout(gtx, func(gtx C) D {
			b := th.Button(&r.more, "")
			b.Icon, b.Variant, b.Size = icExtensionMore, ui.VariantGhost, ui.SizeIconSM
			return b.Layout(gtx)
		})
	})
}

// extensionMenu is an installed extension's menu: Restart for one not running
// and not revoked, its folder, then Remove…, which asks first.
func (s *settingsScreen) extensionMenu(e backend.Extension) []ui.MenuEntry {
	var entries []ui.MenuEntry
	if e.Status != api.ExtensionRunning && e.Revoked == "" {
		entries = append(entries, ui.MenuEntry{Label: i18n.T("settings.extensionsSettings.restart"), Icon: icExtensionRestart, OnClick: func() { s.restartExtension(e.ID) }})
	}
	return append(entries,
		ui.MenuEntry{Label: i18n.T("settings.extensionsSettings.openFolder"), Icon: icExtensionsFolder, OnClick: func() { s.openExtensionDir(e) }},
		ui.MenuEntry{Kind: ui.MenuSeparator},
		ui.MenuEntry{Label: i18n.T("settings.extensionsSettings.removeMenuItem"), Icon: icExtensionRemove, Variant: ui.VariantDestructive, OnClick: func() {
			s.extensions.askRemove(e)
			// The dialogs were laid out before the menu took the click.
			s.invalidate()
		}},
	)
}
