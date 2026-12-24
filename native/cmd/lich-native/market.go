package main

import (
	"image"
	"image/color"

	"gioui.org/font"
	"gioui.org/gesture"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
	"github.com/lichdotdev/lich/native/ui/icons"
)

// The Marketplace's geometry, from gockup's "Marketplace" screens.
var (
	marketColumn     = unit.Dp(1096) // the page's widest, centred
	marketPad        = ui.Space(8)   // around the page, narrowPad in a narrow one
	marketNarrowPad  = ui.Space(2)
	marketNarrowLeft = ui.Space(4) // from the menu's line
	marketNarrow     = unit.Dp(640)
	marketRowH       = ui.Space(19.5)
	marketRowPad     = ui.Space(3)
	marketRowGap     = ui.Space(2)
	marketColumnGap  = ui.Space(3)
	marketSectionGap = ui.Space(6)
	marketTitleGap   = ui.Space(4)
	marketCoverW     = ui.Space(22)
	marketCoverH     = unit.Dp(54)
	marketGlyph      = ui.Space(5)
	marketBadge      = ui.Space(3)
	// marketTwoColumns is the narrowest page that holds two rows to a line,
	// marketStacked the widest row whose buttons go under its text.
	marketTwoColumns = unit.Dp(880)
	marketErrorW     = ui.Space(90)
	marketStacked    = unit.Dp(420)
)

const (
	marketTitleSize = unit.Sp(20)
)

var (
	icMarketBack     = icons.Lucide("chevron-left")
	icMarketOfficial = icons.Lucide("badge-check")
	icMarketSearch   = icons.Lucide("search")
)

// marketState is what the Marketplace's frame keeps: the menu's clicks.
type marketState struct {
	nav map[string]*ui.Clickable
}

// isMarket is whether section is a page of the Marketplace, the screen the
// rail opens, rather than one of Settings'.
func isMarket(section string) bool { return section == sectionExtensions || section == sectionThemes }

func (s *settingsScreen) onMarket() bool { return isMarket(s.section) }

type marketEntry struct {
	section, label string
	icon           *icons.Icon
	dot            bool
}

func (s *settingsScreen) marketEntries() []marketEntry {
	var extensions bool
	if s.extensions.store != nil {
		extensions = extensionsAttention(s.extensions.store.all())
	}
	themes := s.theme != nil && s.theme.look != nil && themesAttention(s.theme.look.view())
	return []marketEntry{
		{sectionExtensions, i18n.T("settings.settings.section.extensions"), icExtension, extensions},
		{sectionThemes, i18n.T("settings.themesPage.title"), icThemesBrowse, themes},
	}
}

// marketLayout is the screen inside its island: the menu, a line, the page.
func (s *settingsScreen) marketLayout(gtx C, th *ui.Theme) D {
	return layout.Flex{}.Layout(gtx,
		layout.Rigid(func(gtx C) D {
			gtx.Constraints = layout.Exact(image.Pt(gtx.Dp(settingsNavWidth), gtx.Constraints.Max.Y))
			return s.marketMenu(gtx, th)
		}),
		layout.Rigid(func(gtx C) D {
			gtx.Constraints = layout.Exact(image.Pt(gtx.Dp(1), gtx.Constraints.Max.Y))
			return ui.Fill(gtx, th.Over(th.Border), 0)
		}),
		layout.Flexed(1, func(gtx C) D {
			gtx.Constraints.Min = gtx.Constraints.Max
			return s.marketPage(gtx, th)
		}),
	)
}

func (s *settingsScreen) marketMenu(gtx C, th *ui.Theme) D {
	if s.market.nav == nil {
		s.market.nav = map[string]*ui.Clickable{}
	}
	entries := s.marketEntries()
	for _, e := range entries {
		if clickableOf(s.market.nav, e.section).Clicked(gtx) {
			s.openPage(e.section, "")
			s.invalidate()
		}
	}
	return layout.UniformInset(navInset).Layout(gtx, func(gtx C) D {
		children := []layout.FlexChild{
			layout.Rigid(func(gtx C) D {
				gtx.Constraints.Min.Y = gtx.Dp(ui.RowHeight)
				return layout.W.Layout(gtx, func(gtx C) D {
					return layout.Inset{Left: rowPadX}.Layout(gtx, th.Text(ui.TextSM, i18n.T("settings.market.title")).Weight(font.SemiBold).Layout)
				})
			}),
			ui.VGap(1),
		}
		for _, e := range entries {
			children = append(children, layout.Rigid(func(gtx C) D { return s.marketMenuRow(gtx, th, e) }))
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	})
}

func (s *settingsScreen) marketMenuRow(gtx C, th *ui.Theme, e marketEntry) D {
	on := s.section == e.section
	return th.NavRow(gtx, clickableOf(s.market.nav, e.section), on, navRowHeight, navRowPadX, func(gtx C, th *ui.Theme) D {
		fg, ink := th.Soft(), th.MutedForeground
		if on {
			fg, ink = th.Foreground, th.Foreground
		}
		children := []layout.FlexChild{
			layout.Rigid(inNodeColumn(func(gtx C) D { return e.icon.Layout(gtx, navIconSize, ink) })),
			ui.Gap(2),
			layout.Flexed(1, th.Text(ui.TextSM, e.label).In(fg).Layout),
		}
		if e.dot {
			children = append(children, layout.Rigid(func(gtx C) D {
				return layout.Inset{Left: ui.Space(1), Right: ui.Space(1)}.Layout(gtx, func(gtx C) D { return ui.MarkDot(gtx, th.Destructive) })
			}))
		}
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx, children...)
	})
}

// marketPage is the open page, scrolling as one, in a column centred on the
// island.
func (s *settingsScreen) marketPage(gtx C, th *ui.Theme) D {
	var rows []layout.Widget
	if s.section == sectionThemes {
		rows = s.themesPageRows(th)
	} else {
		rows = s.extensionsPage(th)
	}
	left, right := marketPad, marketPad
	if gtx.Constraints.Max.X < gtx.Dp(marketNarrow) {
		left, right = marketNarrowLeft, marketNarrowPad
	}
	// The pane moves here, between frames of the list: a click lands while the
	// list is laid out, which writes the position back.
	detail := s.marketDetail()
	if detail != s.drawnDetail {
		s.pane.Position = layout.Position{}
		if detail == "" {
			s.pane.Position = s.listAt
		}
		s.drawnDetail = detail
	}
	defer func() {
		if detail == "" && s.marketDetail() == "" {
			s.listAt = s.pane.Position
		}
	}()
	list := paneScroll(th, &s.pane)
	if gtx.Constraints.Max.X < gtx.Dp(marketNarrow) {
		// No margin here to hold the bar: it takes its own width off the page.
		list.AnchorStrategy = material.Occupy
	}
	return list.Layout(gtx, len(rows), func(gtx C, i int) D {
		full := gtx.Constraints.Max.X
		room := full - gtx.Dp(left) - gtx.Dp(right)
		width := max(0, min(room, gtx.Dp(marketColumn)))
		inset := layout.Inset{}
		if i == 0 {
			inset.Top = marketPad
		}
		if i == len(rows)-1 {
			inset.Bottom = marketPad
		}
		defer op.Offset(image.Pt(gtx.Dp(left)+max(0, room-width)/2, 0)).Push(gtx.Ops).Pop()
		gtx.Constraints.Min.X, gtx.Constraints.Max.X = width, width
		d := inset.Layout(gtx, rows[i])
		d.Size.X = full
		return d
	})
}

// marketDetail is the open page's detail, "" for its list.
func (s *settingsScreen) marketDetail() string {
	if s.section == sectionThemes {
		if s.theme == nil {
			return ""
		}
		return s.theme.page.detail
	}
	return s.extensions.page.detail
}

// marketTitle is a page's name over its search.
func marketTitle(th *ui.Theme, label string) layout.Widget {
	return func(gtx C) D {
		return layout.Inset{Bottom: marketTitleGap}.Layout(gtx, th.Text(marketTitleSize, label).Weight(font.SemiBold).Layout)
	}
}

// marketSearch is the field with the page's controls after it, which go under
// it on a narrow page.
func marketSearch(gtx C, th *ui.Theme, editor *widget.Editor, clear *ui.Clickable, hint string, after ...layout.Widget) D {
	search := func(gtx C) D {
		field := th.Input(editor, hint)
		field.Leading, field.LeadingSize, field.Height, field.TextSize, field.Clear = icMarketSearch, navIconSize, ui.RowHeight, ui.TextXS, clear
		return filterField(gtx, th, field)
	}
	controls := make([]ui.WrapChild, len(after))
	for i, w := range after {
		controls[i] = ui.WrapItem(w)
	}
	line := func(gtx C) D {
		gtx.Constraints.Min = image.Point{}
		return ui.Wrap{GapX: ui.Space(2), GapY: ui.Space(2), Justify: ui.JustifyEnd}.Layout(gtx, controls...)
	}
	if gtx.Constraints.Max.X < gtx.Dp(marketNarrow) {
		return layout.Flex{Axis: layout.Vertical, Alignment: layout.End}.Layout(gtx,
			layout.Rigid(func(gtx C) D { gtx.Constraints.Min.X = gtx.Constraints.Max.X; return search(gtx) }),
			ui.VGap(2),
			layout.Rigid(line),
		)
	}
	return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
		layout.Flexed(1, search),
		ui.Gap(2),
		layout.Rigid(line),
	)
}

// marketHeading names a section of a page, its action at the right.
func marketHeading(th *ui.Theme, label string, action layout.Widget) layout.Widget {
	return func(gtx C) D {
		return layout.Inset{Top: marketSectionGap, Bottom: ui.Space(1)}.Layout(gtx, func(gtx C) D {
			gtx.Constraints.Min = image.Pt(gtx.Constraints.Max.X, gtx.Dp(ui.RowHeight))
			children := []layout.FlexChild{layout.Flexed(1, th.Text(ui.TextSM, label).Weight(font.SemiBold).Layout)}
			if action != nil {
				children = append(children, layout.Rigid(func(gtx C) D {
					gtx.Constraints.Min = image.Point{}
					return action(gtx)
				}))
			}
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx, children...)
		})
	}
}

// marketColumns is how many rows a page width px wide holds on one line.
func marketColumns(gtx C, width int) int {
	if width >= gtx.Dp(marketTwoColumns) {
		return 2
	}
	return 1
}

// marketGrid is n rows, two to a line where the page holds them.
func marketGrid(n int, row func(gtx C, i int) D) layout.Widget {
	return func(gtx C) D {
		width, gap, between := gtx.Constraints.Max.X, gtx.Dp(marketColumnGap), gtx.Dp(marketRowGap)
		cols := marketColumns(gtx, width)
		w := (width - (cols-1)*gap) / cols
		y := 0
		for first := 0; first < n; first += cols {
			line := 0
			for i := first; i < min(first+cols, n); i++ {
				c := gtx
				c.Constraints = layout.Constraints{Min: image.Pt(w, 0), Max: image.Pt(w, gtx.Constraints.Max.Y)}
				at := op.Offset(image.Pt((i-first)*(width-w), y)).Push(gtx.Ops)
				line = max(line, row(c, i).Size.Y)
				at.Pop()
			}
			y += line + between
		}
		return D{Size: image.Pt(width, max(0, y-between))}
	}
}

// marketRowState is a row's hover, which fills it while its click opens a page.
type marketRowState struct {
	open  ui.Clickable
	hover gesture.Hover
}

// marketRow is one listing: its cover, its name over its lines, and what can
// be done with it. state is nil for a row that opens nothing.
type marketRow struct {
	state    *marketRowState
	cover    func(gtx C, th *ui.Theme) D
	name     string
	official bool
	desc     func(gtx C, th *ui.Theme) D
	meta     func(gtx C, th *ui.Theme) D
	actions  func(th *ui.Theme) []layout.Widget
	// more is the row's ⋯, after its actions.
	more       func(gtx C, th *ui.Theme) D
	forceHover bool
}

// layout draws the row. Its press sits under its buttons rather than around
// them, so a press on one is its alone.
func (r marketRow) layout(gtx C, th *ui.Theme) D {
	hovered := r.forceHover || r.state != nil && r.state.hover.Update(gtx.Source)
	bg := th.ListFill()
	if hovered {
		bg = th.ListHover()
	}
	on := th.On(bg)
	macro := op.Record(gtx.Ops)
	d := layout.Inset{Left: marketRowPad, Right: marketRowPad}.Layout(gtx, func(gtx C) D { return r.content(gtx, on) })
	call := macro.Stop()
	fill := gtx
	fill.Constraints = layout.Exact(d.Size)
	ui.Fill(fill, bg, ui.RadiusMenu)
	if r.state != nil {
		area := clip.Rect{Max: d.Size}.Push(gtx.Ops)
		r.state.hover.Add(gtx.Ops)
		area.Pop()
		r.state.open.Layout(fill, func(gtx C) D { return D{Size: gtx.Constraints.Min} })
	}
	call.Add(gtx.Ops)
	return d
}

func (r marketRow) content(gtx C, th *ui.Theme) D {
	stacked := gtx.Constraints.Max.X < gtx.Dp(marketStacked)
	gtx.Constraints.Min.Y = gtx.Dp(marketRowH)
	var actions []layout.FlexChild
	if r.actions != nil {
		for i, a := range r.actions(th) {
			if i > 0 {
				actions = append(actions, ui.Gap(1))
			}
			actions = append(actions, layout.Rigid(a))
		}
	}
	// Alone on a narrow row, the ⋯ stands on the name's line rather than take one.
	title := func(gtx C) D { return r.title(gtx, th) }
	if r.more != nil {
		more := func(gtx C) D { return r.more(gtx, th) }
		switch {
		case stacked && len(actions) == 0:
			title = func(gtx C) D {
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
					layout.Flexed(1, func(gtx C) D { return r.title(gtx, th) }),
					layout.Rigid(func(gtx C) D {
						gtx.Constraints.Min = image.Point{}
						return layout.Inset{Top: -ui.Space(1), Bottom: -ui.Space(1)}.Layout(gtx, more)
					}),
				)
			}
		default:
			if len(actions) > 0 {
				actions = append(actions, ui.Gap(1))
			}
			actions = append(actions, layout.Rigid(more))
		}
	}
	buttons := func(gtx C) D {
		gtx.Constraints.Min = image.Point{}
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx, actions...)
	}
	text := func(gtx C) D {
		gtx.Constraints.Min = image.Pt(gtx.Constraints.Max.X, 0)
		lines := []layout.FlexChild{layout.Rigid(title)}
		for _, w := range []func(C, *ui.Theme) D{r.desc, r.meta} {
			if w != nil {
				lines = append(lines, ui.VGap(0.5), layout.Rigid(func(gtx C) D { return w(gtx, th) }))
			}
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, lines...)
	}
	children := []layout.FlexChild{
		layout.Rigid(func(gtx C) D { return marketCover(gtx, th, r.cover) }),
		ui.Gap(3),
		layout.Flexed(1, text),
	}
	if !stacked && len(actions) > 0 {
		children = append(children, ui.Gap(3), layout.Rigid(buttons))
	}
	line := func(gtx C) D { return layout.Flex{Alignment: layout.Middle}.Layout(gtx, children...) }
	return layout.Inset{Top: ui.Space(2), Bottom: ui.Space(2)}.Layout(gtx, func(gtx C) D {
		gtx.Constraints.Min.Y = max(0, gtx.Constraints.Min.Y-2*gtx.Dp(ui.Space(2)))
		if !stacked || len(actions) == 0 {
			return line(gtx)
		}
		// Under the whole row: beside the cover, a long language's button is cut.
		return layout.Flex{Axis: layout.Vertical, Alignment: layout.End}.Layout(gtx,
			layout.Rigid(func(gtx C) D { gtx.Constraints.Min.Y = 0; return line(gtx) }),
			ui.VGap(2),
			layout.Rigid(buttons),
		)
	})
}

func (r marketRow) title(gtx C, th *ui.Theme) D {
	return marketName(gtx, th, ui.TextSM, font.Medium, r.name, r.official)
}

// marketName is a listing's name, the check after an official one.
func marketName(gtx C, th *ui.Theme, size unit.Sp, weight font.Weight, name string, official bool) D {
	label := th.Text(size, name).Weight(weight).Truncated()
	if !official {
		return label.Layout(gtx)
	}
	return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
		layout.Flexed(1, func(gtx C) D {
			gtx.Constraints.Min = image.Point{}
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx C) D {
					gtx.Constraints.Max.X = max(0, gtx.Constraints.Max.X-gtx.Dp(marketBadge+ui.Space(1.5)))
					return label.Layout(gtx)
				}),
				ui.Gap(1.5),
				layout.Rigid(func(gtx C) D {
					return labeledGlyph(gtx, i18n.T("settings.extensionsSettings.catalog.official"), func(gtx C) D {
						return icMarketOfficial.Layout(gtx, marketBadge, th.MutedForeground)
					})
				}),
			)
		}),
	)
}

// marketCover is a listing's picture in its well.
func marketCover(gtx C, th *ui.Theme, w func(gtx C, th *ui.Theme) D) D {
	gtx.Constraints = layout.Exact(image.Pt(gtx.Dp(marketCoverW), gtx.Dp(marketCoverH)))
	size, r := gtx.Constraints.Max, gtx.Dp(ui.RadiusLG)
	area := clip.UniformRRect(image.Rectangle{Max: size}, r).Push(gtx.Ops)
	ui.Fill(gtx, th.Background, 0)
	w(gtx, th)
	area.Pop()
	ui.InsetBorder(gtx, size, r, th.Over(th.Border))
	return D{Size: size}
}

// marketPicture draws src over the cover.
func marketPicture(gtx C, src *ui.ImageData) D {
	return ui.ImageStyle{Src: src, Fit: widget.Cover, Position: layout.Center}.Layout(gtx)
}

// marketGlyphCover is the cover of a listing with no picture.
func marketGlyphCover(icon icons.Glyph, tone color.NRGBA) func(gtx C, th *ui.Theme) D {
	return func(gtx C, _ *ui.Theme) D {
		return layout.Center.Layout(gtx, func(gtx C) D { return icon.Layout(gtx, marketGlyph, tone) })
	}
}

// marketSkeleton is a row while its catalog is read.
func marketSkeleton(gtx C, th *ui.Theme) D {
	on, bone := th.On(th.ListFill()), th.ListBone()
	bar := func(width unit.Dp, size unit.Sp) layout.FlexChild {
		return layout.Rigid(func(gtx C) D {
			// Centred in the line its text takes.
			defer op.Offset(image.Pt(0, gtx.Dp(ui.Space(1))/2)).Push(gtx.Ops).Pop()
			d := on.Skeleton(width, unit.Dp(size)).In(bone).Layout(gtx)
			return D{Size: image.Pt(d.Size.X, gtx.Dp(unit.Dp(size)+ui.Space(1)))}
		})
	}
	gtx.Constraints.Min = image.Pt(gtx.Constraints.Max.X, gtx.Dp(marketRowH))
	fill := gtx
	fill.Constraints = layout.Exact(image.Pt(gtx.Constraints.Max.X, gtx.Dp(marketRowH)))
	ui.Fill(fill, th.ListFill(), ui.RadiusMenu)
	fill.Constraints = layout.Exact(fill.Constraints.Max)
	bars := layout.Inset{Left: marketRowPad, Right: marketRowPad, Top: ui.Space(3)}
	bars.Layout(gtx, func(gtx C) D {
		gtx.Constraints.Min.Y = 0
		return layout.Flex{}.Layout(gtx,
			layout.Rigid(func(gtx C) D {
				return on.Skeleton(marketCoverW, marketCoverH).In(bone).Layout(gtx)
			}),
			ui.Gap(3),
			layout.Rigid(func(gtx C) D {
				gtx.Constraints.Min = image.Point{}
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					bar(ui.Space(24), ui.TextSM),
					bar(ui.Space(60), ui.TextXS),
					bar(ui.Space(35), ui.Text2XS),
				)
			}),
		)
	})
	// The loaded row's height exactly, so nothing moves when the rows land.
	return D{Size: fill.Constraints.Max}
}

// marketBackButton is a detail page's way back to its list.
func marketBackButton(gtx C, th *ui.Theme, click *ui.Clickable, label string) D {
	b := th.Button(click, label)
	b.Variant, b.Size, b.Icon = ui.VariantGhost, ui.SizeSM, icMarketBack
	gtx.Constraints.Min.X = 0
	// The chevron on the page's own line: the button's padding hangs out.
	return layout.Inset{Left: -ui.Space(2), Bottom: ui.Space(2)}.Layout(gtx, b.Layout)
}

// marketHead is a detail page's cover, name and line, its actions at the
// right, under them on a narrow page.
func marketHead(gtx C, th *ui.Theme, cover func(C, *ui.Theme) D, name string, official bool, line, failed string, actions []layout.Widget) D {
	var buttons []layout.FlexChild
	for i, a := range actions {
		if i > 0 {
			buttons = append(buttons, ui.Gap(2))
		}
		buttons = append(buttons, layout.Rigid(a))
	}
	row := func(gtx C) D {
		gtx.Constraints.Min = image.Point{}
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx, buttons...)
	}
	right := row
	if failed != "" {
		right = func(gtx C) D {
			gtx.Constraints.Min = image.Point{}
			gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(marketErrorW))
			return layout.Flex{Axis: layout.Vertical, Alignment: layout.End}.Layout(gtx,
				layout.Rigid(th.Text(ui.TextXS, failed).In(th.Destructive).Wrapped().Layout),
				ui.VGap(2),
				layout.Rigid(row),
			)
		}
	}
	stacked := gtx.Constraints.Max.X < gtx.Dp(marketNarrow)
	head := func(gtx C) D {
		children := []layout.FlexChild{
			layout.Rigid(func(gtx C) D { return marketCover(gtx, th, cover) }),
			ui.Gap(4),
			layout.Flexed(1, func(gtx C) D {
				lines := []layout.FlexChild{layout.Rigid(func(gtx C) D { return marketName(gtx, th, marketTitleSize, font.SemiBold, name, official) })}
				if line != "" {
					lines = append(lines, ui.VGap(1), layout.Rigid(th.Text(ui.TextSM, line).Muted().Wrapped().Layout))
				}
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx, lines...)
			}),
		}
		if !stacked {
			children = append(children, ui.Gap(4), layout.Rigid(right))
		}
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx, children...)
	}
	if !stacked {
		return head(gtx)
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, layout.Rigid(head), ui.VGap(3), layout.Rigid(right))
}
