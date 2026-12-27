package main

import (
	"image"
	"image/color"
	"slices"
	"strings"

	"gioui.org/font"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/extension"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

// An extension's page, from gockup's "Marketplace, an extension": the
// screenshots at the left, About beside them, under them on a narrow page.
var (
	detailAboutW     = ui.Space(86)
	detailColumnGap  = ui.Space(8)
	detailSectionGap = ui.Space(6)
	detailFactLabelW = ui.Space(24)
	detailTwoColumns = unit.Dp(760)
)

// detailEntry is the listing shown, while the catalog still lists it.
func detailEntry(cat *backend.ExtensionCatalog, id string) (extension.CatalogEntry, bool) {
	if id == "" {
		return extension.CatalogEntry{}, false
	}
	i := slices.IndexFunc(cat.Catalog.Extensions, func(e extension.CatalogEntry) bool { return e.ID == id })
	if i < 0 {
		return extension.CatalogEntry{}, false
	}
	return cat.Catalog.Extensions[i], true
}

// extensionPageData is what an extension's page draws: its listing, what is
// installed of it, or both.
type extensionPageData struct {
	cat       *backend.ExtensionCatalog
	entry     extension.CatalogEntry
	listed    bool
	installed *backend.Extension
}

func (d extensionPageData) permissions() []string {
	if d.installed != nil {
		return d.installed.Permissions
	}
	names := make([]string, len(d.entry.Permissions))
	for i, p := range d.entry.Permissions {
		names[i] = string(p)
	}
	return names
}

// extensionDetail is the page of the extension id, nil when it is neither
// installed nor listed. While the catalog is still read, an unlisted one that
// is not installed has nothing to show but the way back.
func (s *settingsScreen) extensionDetail(th *ui.Theme, cat *backend.ExtensionCatalog, installed []backend.Extension, id string) []layout.Widget {
	g := &s.extensions.page
	d := extensionPageData{cat: cat}
	if e, ok := installedAs(installed, id); ok {
		d.installed = &e
		d.entry, d.listed = installedListing(cat, e)
	} else {
		d.entry, d.listed = listedAs(cat, id)
	}
	back := func(gtx C) D {
		if g.back.Clicked(gtx) {
			g.detail = ""
			gtx.Execute(op.InvalidateCmd{})
		}
		return marketBackButton(gtx, th, &g.back, i18n.T("settings.settings.section.extensions"))
	}
	if !d.listed && d.installed == nil {
		if cat == nil {
			return []layout.Widget{back}
		}
		return nil
	}
	return []layout.Widget{back, s.extensionHead(th, d), s.extensionColumns(th, d)}
}

// extensionHead is the cover, name, description and what can be done, why the
// last of it failed above the buttons.
func (s *settingsScreen) extensionHead(th *ui.Theme, d extensionPageData) layout.Widget {
	return func(gtx C) D {
		p := &s.extensions
		if d.installed == nil {
			l := p.page.listing(d.entry.ID)
			if l.install.Clicked(gtx) {
				s.prepareInstall(installFromCatalog, d.entry.Repo)
				gtx.Execute(op.InvalidateCmd{})
			}
			actions := append(s.readmeLink(gtx, th, d), s.reviewInstall(th, d.cat, d.entry, &l.install, ui.VariantDefault))
			return marketHead(gtx, th, func(gtx C) D { return marketCover(gtx, th, s.listingCover(d.entry)) }, entryName(d.entry), d.entry.Official, entryDescription(d.entry),
				p.snapshot().errorAt(installFromCatalog), actions)
		}
		e := *d.installed
		r := p.row(e.ID)
		s.extensionClicks(gtx, e, r)
		actions := append(s.readmeLink(gtx, th, d), s.extensionButtons(th, e, r, ui.VariantDefault)...)
		actions = append(actions, func(gtx C) D { return s.extensionMore(gtx, th, e, r, s.extensionMenu(e)) })
		return marketHead(gtx, th, func(gtx C) D { return marketCover(gtx, th, s.installedCover(e, d.entry)) }, extensionName(e), d.listed && d.entry.Official, extensionDescription(e),
			p.snapshot().errorAt(errAtRow(e.ID)), actions)
	}
}

// readmeLink is README on GitHub before the page's buttons, none for an
// extension the catalog does not list.
func (s *settingsScreen) readmeLink(gtx C, th *ui.Theme, d extensionPageData) []layout.Widget {
	if !d.listed {
		return nil
	}
	g := &s.extensions.page
	if g.readme.Clicked(gtx) {
		go func() { _ = s.client.OpenExternal(s.ctx, d.entry.Repo) }()
	}
	b := th.Button(&g.readme, i18n.T("settings.extensionsSettings.catalog.readme"))
	b.Variant, b.Size, b.Icon = ui.VariantGhost, ui.SizeSM, icThemeRepo
	return []layout.Widget{b.Layout}
}

// extensionColumns is the screenshots with About at their right, under them on
// a narrow page.
func (s *settingsScreen) extensionColumns(th *ui.Theme, d extensionPageData) layout.Widget {
	return func(gtx C) D {
		return layout.Inset{Top: detailSectionGap}.Layout(gtx, func(gtx C) D {
			about := func(gtx C) D { return s.extensionAbout(gtx, th, d) }
			shots := func(gtx C) D { return s.extensionShots(gtx, th, d.entry.Screenshots) }
			if len(d.entry.Screenshots) == 0 {
				gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(detailTwoColumns))
				gtx.Constraints.Min.X = 0
				return about(gtx)
			}
			if gtx.Constraints.Max.X < gtx.Dp(detailTwoColumns) {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(shots),
					layout.Rigid(layout.Spacer{Height: detailSectionGap}.Layout),
					layout.Rigid(about),
				)
			}
			return layout.Flex{}.Layout(gtx,
				layout.Flexed(1, shots),
				layout.Rigid(layout.Spacer{Width: detailColumnGap}.Layout),
				layout.Rigid(func(gtx C) D {
					gtx.Constraints = layout.Constraints{Min: image.Pt(gtx.Dp(detailAboutW), 0), Max: image.Pt(gtx.Dp(detailAboutW), gtx.Constraints.Max.Y)}
					return about(gtx)
				}),
			)
		})
	}
}

// extensionShots is the screenshots one under the other, each with its alt for
// a screen reader.
func (s *settingsScreen) extensionShots(gtx C, th *ui.Theme, shots []extension.CatalogImage) D {
	w := gtx.Constraints.Max.X
	size := image.Pt(w, w*coverRatioH/coverRatioW)
	children := make([]layout.FlexChild, 0, 2*len(shots))
	for i, shot := range shots {
		if i > 0 {
			children = append(children, ui.VGap(3))
		}
		children = append(children, layout.Rigid(func(gtx C) D {
			gtx.Constraints = layout.Exact(size)
			r := gtx.Dp(ui.RadiusMenu)
			area := clip.UniformRRect(image.Rectangle{Max: size}, r).Push(gtx.Ops)
			semantic.DescriptionOp(shot.Alt).Add(gtx.Ops)
			ui.Fill(gtx, th.Background, 0)
			if img := s.extensions.catalog.image(shot.URL); img != nil {
				marketPicture(gtx, img)
			}
			area.Pop()
			ui.InsetBorder(gtx, size, r, th.Over(th.Border))
			return D{Size: size}
		}))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

// extensionFacts is About's lines, the ones with no value left out.
func extensionFacts(d extensionPageData, now func() string) [][2]string {
	var facts [][2]string
	add := func(key, value string) {
		if value != "" {
			facts = append(facts, [2]string{i18n.T(key), value})
		}
	}
	add("settings.market.publisher", d.entry.Publisher)
	version := d.entry.Version
	if d.installed != nil {
		version = d.installed.Version
	}
	add("settings.extensionsSettings.catalog.version", version)
	if d.listed {
		add("settings.extensionsSettings.catalog.released", now())
		add("settings.extensionsSettings.catalog.license", d.entry.License)
		add("settings.extensionsSettings.catalog.platforms", builtFor(d.entry))
	}
	if e := d.installed; e != nil {
		add("settings.market.source", extensionSourceLine(*e))
	}
	return facts
}

// builtFor names the systems a listing has a build for.
func builtFor(e extension.CatalogEntry) string {
	var names []string
	for _, p := range catalogPlatforms {
		if _, ok := e.Builds[p.key]; ok {
			names = append(names, p.name)
		}
	}
	return strings.Join(names, ", ")
}

// extensionAbout is the facts, that it runs as you and what else it can do,
// why it fails, and the way to its README.
func (s *settingsScreen) extensionAbout(gtx C, th *ui.Theme, d extensionPageData) D {
	children := []layout.FlexChild{
		layout.Rigid(th.Text(ui.TextSM, i18n.T("settings.market.about")).Weight(font.SemiBold).Layout),
		ui.VGap(3),
	}
	fact := func(label, value string, ink color.NRGBA) {
		children = append(children, layout.Rigid(func(gtx C) D {
			return layout.Flex{Alignment: layout.Baseline}.Layout(gtx,
				layout.Rigid(func(gtx C) D {
					gtx.Constraints.Min.X = gtx.Dp(detailFactLabelW)
					return th.Text(ui.TextXS, label).In(th.Dim()).Layout(gtx)
				}),
				ui.Gap(2),
				layout.Flexed(1, th.Text(ui.TextXS, value).Weight(font.Medium).In(ink).Wrapped().Layout),
			)
		}), ui.VGap(2))
	}
	for _, f := range extensionFacts(d, func() string { return releasedAgo(d.entry.Released, gtx.Now) }) {
		fact(f[0], f[1], th.Foreground)
	}
	if e := d.installed; e != nil {
		if status := rowStatus(*e); status != api.ExtensionRunning && status != "" {
			// The list's color for it, save the quiet one a fact is not.
			ink := th.Foreground
			if status != api.ExtensionStopped {
				ink = extensionStatusTone(th, status)
			}
			fact(i18n.T("settings.market.status"), extensionStatusText(status), ink)
		}
	}
	if e := d.installed; e != nil && tipError(*e) != "" {
		children = append(children, ui.VGap(2), layout.Rigid(th.Text(ui.TextXS, tipError(*e)).Mono().In(extensionStatusTone(th, e.Status)).Wrapped().Layout))
	}
	runs := "settings.extensionsSettings.catalog.runsAsYou"
	if d.installed != nil {
		runs = "settings.extensionsSettings.catalog.runsAsYouInstalled"
	}
	children = append(children, ui.VGap(4), layout.Rigid(th.Text(ui.TextXS, i18n.T(runs)).Muted().Wrapped().Layout))
	if names := d.permissions(); len(names) > 0 {
		children = append(children, ui.VGap(3), layout.Rigid(func(gtx C) D { return permissionList(gtx, th, names, nil) }))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

// tipError is the error the page and the tooltip show: none for a revoked extension, whose
// head already says why.
func tipError(e backend.Extension) string {
	if e.Revoked != "" {
		return ""
	}
	return e.Error
}
