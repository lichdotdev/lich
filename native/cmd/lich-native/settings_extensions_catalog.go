package main

import (
	"image"
	"image/color"
	"strconv"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/lichdotdev/lich/extension"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
	"github.com/lichdotdev/lich/native/ui/icons"
)

// The catalog's grid, from gockup's cards: as many to a line as keep each
// between catalogCardMin and catalogCardMax wide, two in the pane at the
// window's default size.
var (
	catalogCardGap    = ui.Space(3)
	catalogCardPad    = ui.Space(2)  // around the cover and the text
	catalogCardMin    = ui.Space(65) // a card's narrowest, before a line drops a column
	catalogCardMax    = ui.Space(90) // its widest, past which a line takes a column more
	catalogCoverR     = ui.InnerRadius(ui.RadiusXL, catalogCardPad)
	catalogGlyphSize  = ui.Space(7)
	catalogTextTop    = ui.Space(3)
	catalogTextX      = ui.Space(1)
	catalogTextBelow  = ui.Space(1)
	catalogMetaAbove  = ui.Space(2)
	catalogStripGap   = ui.Space(2)
	catalogStripBelow = ui.Space(3)
	catalogSearchH    = ui.Space(7)
	catalogSearchW    = ui.Space(60)
	catalogSearchIcon = ui.Space(3.5)
	catalogSkelName   = ui.Space(36) // the skeleton's bars
	catalogSkelBy     = ui.Space(22)
	catalogSkelMeta   = ui.Space(20)
)

const (
	catalogNameSize    = ui.TextSM
	catalogNameLeading = unit.Sp(20) // text-sm
	catalogDescLeading = unit.Sp(16) // text-xs
	catalogDescLines   = 2
	catalogMetaLeading = unit.Sp(16) // text-xs
	// catalogCoverW by catalogCoverH is the cover's 16:10, the listing's own.
	catalogCoverW, catalogCoverH = 16, 10
	// catalogHoverMix is a card under the pointer, color-mix(card 55%, accent).
	catalogHoverMix = 0.45
	// catalogSkelShort is the skeleton's second line of description, 60% wide.
	catalogSkelShort = 0.6
	catalogSkelLong  = 0.95
)

var (
	icCatalogSearch   = icons.Lucide("search")
	icCatalogSort     = icons.Lucide("arrow-down-wide-narrow")
	icCatalogOfficial = icons.Lucide("badge-check")
	icCatalogStar     = icons.Lucide("star")
	icCatalogCheck    = icons.Lucide("check")
	icCatalogRetry    = icons.Lucide("rotate-ccw")
)

// catalogGrid is the catalog group's state: its filter and the controls
// that set it, each card's click, and the detail a card opens.
type catalogGrid struct {
	filter     catalogFilter
	tabs       ui.TabsState
	query      widget.Editor
	clearQuery ui.Clickable
	sortMenu   ui.MenuState
	sortButton ui.Clickable
	retry      ui.Clickable
	cards      map[string]*ui.Clickable
	detail     catalogDetail
}

func (g *catalogGrid) card(id string) *ui.Clickable {
	if g.cards == nil {
		g.cards = map[string]*ui.Clickable{}
	}
	c, ok := g.cards[id]
	if !ok {
		c = new(ui.Clickable)
		g.cards[id] = c
	}
	return c
}

// catalogRows is the Catalog view: the filter strip over the grid, a skeleton
// while the catalog is read, or why it could not be.
func (s *settingsScreen) catalogRows(th *ui.Theme, installed []backend.Extension) []layout.Widget {
	p := &s.extensions
	cat, err := p.catalog.read()
	switch {
	case cat == nil && err != "":
		return []layout.Widget{s.catalogReadFailed(th, err)}
	case cat == nil:
		return []layout.Widget{catalogSkeletonRow(th)}
	}
	counts := catalogCounts(cat.Catalog)
	g := &p.grid
	if g.tabs.Selected >= len(counts) {
		g.tabs.Selected = 0
	}
	g.filter.category, g.filter.query = counts[g.tabs.Selected].id, g.query.Text()
	strip := s.catalogStrip(th, counts)
	rows := []layout.Widget{func(gtx C) D {
		errText := ""
		if g.detail.id == "" {
			errText = p.snapshot().errorAt(installFromCatalog)
		}
		return withErrorLine(gtx, th, errText, rowPadX, strip)
	}}
	entries := g.filter.entries(cat.Catalog)
	if len(entries) == 0 {
		return append(rows, mutedLine(th, i18n.T("settings.extensionsSettings.catalog.noMatch")))
	}
	return append(rows, func(gtx C) D {
		return inRowLine(gtx, func(gtx C) D {
			return catalogCards(gtx, len(entries), func(gtx C, i int) D {
				_, has := installedAs(installed, entries[i].ID)
				return s.catalogCard(gtx, th, cat, entries[i], has)
			})
		})
	})
}

// catalogColumns is how many cards a line width px wide holds: enough that
// none is wider than catalogCardMax, unless that would make one narrower than
// catalogCardMin; one at the least. A wide pane takes columns, never a bigger
// cover.
func catalogColumns(gtx C, width int) int {
	gap := gtx.Dp(catalogCardGap)
	enough := (width + gap + gtx.Dp(catalogCardMax)) / (gtx.Dp(catalogCardMax) + gap)
	room := (width + gap) / (gtx.Dp(catalogCardMin) + gap)
	return max(1, min(enough, room))
}

// catalogCards lays n cards in lines of as many as the width holds, each an
// equal share of its line, the grid's gap between and under them.
func catalogCards(gtx C, n int, card func(gtx C, i int) D) D {
	width, gap := gtx.Constraints.Max.X, gtx.Dp(catalogCardGap)
	cols := catalogColumns(gtx, width)
	w := (width - (cols-1)*gap) / cols
	y := 0
	for first := 0; first < n; first += cols {
		line := 0
		for i := first; i < min(first+cols, n); i++ {
			c := gtx
			c.Constraints = layout.Constraints{Min: image.Pt(w, 0), Max: image.Pt(w, gtx.Constraints.Max.Y)}
			// Spread from edge to edge: the pixels the division leaves over widen
			// gaps, not the right margin.
			at := op.Offset(image.Pt((i-first)*(width-w)/max(1, cols-1), y)).Push(gtx.Ops)
			line = max(line, card(c, i).Size.Y)
			at.Pop()
		}
		y += line + gap
	}
	return D{Size: image.Pt(width, y)}
}

// catalogReadFailed says the catalog could not be read and that a GitHub
// URL still installs, over the backend's words, Try again on its right.
func (s *settingsScreen) catalogReadFailed(th *ui.Theme, err string) layout.Widget {
	return func(gtx C) D {
		p := &s.extensions
		if p.grid.retry.Clicked(gtx) {
			p.catalog.retry()
		}
		b := th.Button(&p.grid.retry, i18n.T("common.action.tryAgain"))
		b.Variant, b.Size, b.Icon = ui.VariantGhost, ui.SizeSM, icCatalogRetry
		return inRowLine(gtx, func(gtx C) D {
			return layout.Flex{}.Layout(gtx,
				layout.Flexed(1, func(gtx C) D {
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
						layout.Rigid(th.Text(ui.TextSM, i18n.T("settings.extensionsSettings.catalog.readFailed")).Muted().Wrapped().Layout),
						ui.VGap(0.5),
						layout.Rigid(th.Text(ui.TextXS, err).Mono().Muted().Wrapped().Layout),
					)
				}),
				ui.Gap(3),
				layout.Rigid(b.Layout),
			)
		})
	}
}

// catalogStrip is the categories with their counts, the search and the order.
// The grid was built from the filter before this lays out, so a change here
// asks for the frame that shows it.
func (s *settingsScreen) catalogStrip(th *ui.Theme, counts []catalogCount) layout.Widget {
	return func(gtx C) D {
		g := &s.extensions.grid
		triggers := make([]ui.TabsTrigger, len(counts))
		for i, c := range counts {
			triggers[i] = ui.TabsTrigger{Text: c.name, Trailing: th.Text(ui.Text2XS, strconv.Itoa(c.n)).Mono().In(th.Faint()).Layout}
		}
		tabs := th.Tabs(&g.tabs, triggers...)
		tabs.Variant = ui.TabsVariantGhost
		search := func(gtx C) D {
			field := th.Input(&g.query, i18n.T("settings.extensionsSettings.catalog.search"))
			field.Leading, field.LeadingSize, field.Height, field.TextSize, field.Clear = icCatalogSearch, catalogSearchIcon, catalogSearchH, ui.TextXS, &g.clearQuery
			return filterField(gtx, th, field)
		}
		d := stripLine(gtx, tabs, search, func(gtx C) D {
			return s.catalogSortButton(gtx, th, &g.sortMenu, &g.sortButton, g.filter.sort, func(o catalogSort) { g.filter.sort = o })
		})
		if g.tabs.Changed() || g.query.Text() != g.filter.query {
			gtx.Execute(op.InvalidateCmd{})
		}
		return d
	}
}

// stripLine is a catalog's filter tabs, its search and its order on one line,
// the search under the tabs where the pane is too narrow for the three.
func stripLine(gtx C, tabs ui.TabsStyle, search, sort layout.Widget) D {
	return bodyInset(catalogStripBelow).Layout(gtx, func(gtx C) D {
		filters := func(gtx C) D {
			// No minimum: a ghost list given one shares it out, and the filters
			// keep their own widths as the site's do.
			gtx.Constraints.Min.X = 0
			return tabs.Layout(gtx)
		}
		loose := gtx
		loose.Constraints.Min = image.Point{}
		order := record(loose, sort)
		gap := gtx.Dp(catalogStripGap)
		field := gtx.Dp(catalogSearchW)
		if tabs.NaturalWidth(gtx)+field+order.size.X+2*gap <= gtx.Constraints.Max.X {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(filters),
				ui.FlexSpace(),
				layout.Rigid(func(gtx C) D {
					gtx.Constraints.Min.X, gtx.Constraints.Max.X = field, field
					return search(gtx)
				}),
				layout.Rigid(layout.Spacer{Width: catalogStripGap}.Layout),
				layout.Rigid(order.layout),
			)
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(filters),
			ui.VGap(2),
			layout.Rigid(func(gtx C) D {
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
					layout.Flexed(1, search),
					layout.Rigid(layout.Spacer{Width: catalogStripGap}.Layout),
					layout.Rigid(order.layout),
				)
			}),
		)
	})
}

// catalogSortButton is a catalog's order and the menu that sets it: Recently
// updated, Stars, Name.
func (s *settingsScreen) catalogSortButton(gtx C, th *ui.Theme, menu *ui.MenuState, button *ui.Clickable, current catalogSort, set func(catalogSort)) D {
	orders := []catalogSort{sortRecent, sortStars, sortName}
	entries := make([]ui.MenuEntry, len(orders))
	for i, o := range orders {
		entries[i] = ui.MenuEntry{Kind: ui.MenuRadioItem, Label: o.label(), Checked: current == o, OnClick: func() {
			set(o)
			s.invalidate()
		}}
	}
	return th.DropdownMenu(s.root, menu, entries).Layout(gtx, func(gtx C) D {
		b := th.Button(button, current.label())
		b.Variant, b.Size, b.Icon, b.TrailingIcon = ui.VariantSecondary, ui.SizeSM, icCatalogSort, icSettingsOpens
		return b.Layout(gtx)
	})
}

// catalogCard is one listing as the site draws it: the cover or the glyph,
// then the name, the publisher, two lines of description and the meta line.
// A click opens its detail.
func (s *settingsScreen) catalogCard(gtx C, th *ui.Theme, cat *backend.ExtensionCatalog, e extension.CatalogEntry, installed bool) D {
	g := &s.extensions.grid
	click := g.card(e.ID)
	if click.Clicked(gtx) {
		g.detail.show(e.ID)
		// The dialogs were laid out before the card took the click.
		gtx.Execute(op.InvalidateCmd{})
	}
	return click.Layout(gtx, func(gtx C) D {
		bg := th.Card
		if click.Hovered() {
			bg = ui.MixOKLab(th.Card, th.Over(th.Accent), catalogHoverMix)
		}
		on := th.On(bg)
		return catalogCardSurface(gtx, bg, func(gtx C) D { return s.catalogCover(gtx, on, e) }, func(gtx C) D {
			return catalogCardText(gtx, on, cat, e, installed)
		})
	})
}

// catalogCardSurface is the card's rounded fill under its cover and text.
func catalogCardSurface(gtx C, bg color.NRGBA, cover, text layout.Widget) D {
	macro := op.Record(gtx.Ops)
	d := layout.UniformInset(catalogCardPad).Layout(gtx, func(gtx C) D {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx C) D {
				m := op.Record(gtx.Ops)
				d := cover(gtx)
				call := m.Stop()
				defer clip.UniformRRect(image.Rectangle{Max: d.Size}, gtx.Dp(catalogCoverR)).Push(gtx.Ops).Pop()
				call.Add(gtx.Ops)
				return d
			}),
			layout.Rigid(func(gtx C) D {
				return layout.Inset{Top: catalogTextTop, Left: catalogTextX, Right: catalogTextX, Bottom: catalogTextBelow}.Layout(gtx, text)
			}),
		)
	})
	call := macro.Stop()
	defer clip.UniformRRect(image.Rectangle{Max: d.Size}, gtx.Dp(ui.RadiusXL)).Push(gtx.Ops).Pop()
	paint.Fill(gtx.Ops, bg)
	call.Add(gtx.Ops)
	return d
}

// catalogCover is the listing's cover, 16:10 across the card, or its glyph
// on an empty ground while there is no picture.
func (s *settingsScreen) catalogCover(gtx C, th *ui.Theme, e extension.CatalogEntry) D {
	w := gtx.Constraints.Max.X
	gtx.Constraints = layout.Exact(image.Pt(w, w*catalogCoverH/catalogCoverW))
	if img := s.extensions.catalog.image(e.Cover); img != nil {
		return ui.ImageStyle{Src: img, Fit: widget.Cover, Position: layout.NW}.Layout(gtx)
	}
	ui.Fill(gtx, th.Background, 0)
	return ui.CenteredIcon(gtx, s.extensions.glyph(string(e.Glyph)), catalogGlyphSize, th.MutedForeground)
}

// catalogCardText is the card under its cover. The description always holds
// its two lines, so every card in the grid stands as tall as the next.
func catalogCardText(gtx C, th *ui.Theme, cat *backend.ExtensionCatalog, e extension.CatalogEntry, installed bool) D {
	desc := th.Text(ui.TextXS, entryDescription(e)).Muted().Leading(catalogDescLeading)
	desc.MaxLines = catalogDescLines
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(th.Text(catalogNameSize, entryName(e)).Weight(font.SemiBold).Leading(catalogNameLeading).Truncated().Layout),
		ui.VGap(0.5),
		layout.Rigid(func(gtx C) D { return publisherLine(gtx, th, e) }),
		ui.VGap(1.5),
		layout.Rigid(func(gtx C) D {
			d := desc.Layout(gtx)
			d.Size.Y = max(d.Size.Y, catalogDescLines*gtx.Sp(catalogDescLeading))
			return d
		}),
		layout.Rigid(layout.Spacer{Height: catalogMetaAbove}.Layout),
		layout.Rigid(func(gtx C) D { return catalogMeta(gtx, th, cat, e, installed) }),
	)
}

// publisherLine is the publisher in mono, with the Official mark for the one
// the catalog calls official.
func publisherLine(gtx C, th *ui.Theme, e extension.CatalogEntry) D {
	children := []layout.FlexChild{layout.Rigid(th.Text(ui.TextXS, e.Publisher).Mono().Muted().Truncated().Layout)}
	if e.Official {
		children = append(children, ui.Gap(2),
			layout.Rigid(func(gtx C) D { return icCatalogOfficial.Layout(gtx, ui.Space(3), th.MutedForeground) }),
			ui.Gap(1),
			layout.Rigid(th.Text(ui.TextXS, i18n.T("settings.extensionsSettings.catalog.official")).Muted().Layout),
		)
	}
	return layout.Flex{Alignment: layout.Middle}.Layout(gtx, children...)
}

// catalogMeta is the card's foot: Installed, Not for this system and the
// categories on the left, the stars on the right.
func catalogMeta(gtx C, th *ui.Theme, cat *backend.ExtensionCatalog, e extension.CatalogEntry, installed bool) D {
	var left []layout.FlexChild
	add := func(w layout.Widget) {
		if len(left) > 0 {
			left = append(left, ui.Gap(3))
		}
		left = append(left, layout.Rigid(w))
	}
	if installed {
		add(func(gtx C) D {
			return labeledGlyph(gtx, i18n.T("settings.extensionsSettings.catalog.installed"), func(gtx C) D { return icCatalogCheck.Layout(gtx, ui.Space(3), th.TonePass) })
		})
	}
	if _, ok := e.Builds[cat.Platform]; !ok {
		add(th.Text(ui.TextXS, i18n.T("settings.extensionsSettings.catalog.notFor", i18n.Args{"os": systemName(cat.Platform)})).Muted().Layout)
	}
	if names := entryCategories(cat.Catalog, e); names != "" {
		add(th.Text(ui.TextXS, names).Muted().Truncated().Layout)
	}
	stars := func(gtx C) D {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx C) D { return icCatalogStar.Layout(gtx, ui.Space(3), th.MutedForeground) }),
			ui.Gap(1),
			layout.Rigid(th.Text(ui.TextXS, strconv.Itoa(e.Stars)).Mono().Muted().Layout),
		)
	}
	gtx.Constraints.Min.Y = gtx.Sp(catalogMetaLeading)
	return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
		layout.Flexed(1, func(gtx C) D { return layout.Flex{Alignment: layout.Middle}.Layout(gtx, left...) }),
		ui.Gap(3),
		layout.Rigid(stars),
	)
}

// catalogSkeletonRow is a line of cards while the catalog is read: the
// cover's ground and a bar where each line of text lands, in the loaded
// card's measures.
func catalogSkeletonRow(th *ui.Theme) layout.Widget {
	return func(gtx C) D {
		return inRowLine(gtx, func(gtx C) D {
			cols := catalogColumns(gtx, gtx.Constraints.Max.X)
			return catalogCards(gtx, cols, func(gtx C, _ int) D { return catalogSkeletonCard(gtx, th) })
		})
	}
}

func catalogSkeletonCard(gtx C, th *ui.Theme) D {
	bg := th.Card
	on := th.On(bg)
	bar := func(width unit.Dp, line, size unit.Sp) layout.FlexChild {
		return layout.Rigid(on.SkeletonBar(width, unit.Dp(line), unit.Dp(size)).Layout)
	}
	cover := func(gtx C) D {
		w := gtx.Constraints.Max.X
		gtx.Constraints = layout.Exact(image.Pt(w, w*catalogCoverH/catalogCoverW))
		return ui.Fill(gtx, th.Background, 0)
	}
	return catalogCardSurface(gtx, bg, cover, func(gtx C) D {
		w := gtx.Metric.PxToDp(gtx.Constraints.Max.X)
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			bar(catalogSkelName, catalogNameLeading, catalogNameSize),
			ui.VGap(0.5),
			bar(catalogSkelBy, catalogMetaLeading, ui.TextXS),
			ui.VGap(1.5),
			bar(w*catalogSkelLong, catalogDescLeading, ui.TextXS),
			bar(w*catalogSkelShort, catalogDescLeading, ui.TextXS),
			layout.Rigid(layout.Spacer{Height: catalogMetaAbove}.Layout),
			bar(catalogSkelMeta, catalogMetaLeading, ui.TextXS),
		)
	})
}
