package main

import (
	"image"
	"strings"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
	"github.com/lichdotdev/lich/native/ui/icons"
)

// A pack's page, from gockup's "Marketplace, a theme": as many variants to
// a line as stay variantMin wide, three at most.
var (
	variantMin  = unit.Dp(300)
	variantGap  = ui.Space(4)
	variantsTop = ui.Space(6)
	icThemeRepo = icons.Lucide("external-link")
)

const variantsPerLine = 3

// themeDetail is a pack's page: the way back, its head, what it says of
// itself, its variants and its facts.
func (s *settingsScreen) themeDetail(th *ui.Theme, v appearanceView, m marketPack) []layout.Widget {
	g := &s.theme.page
	rows := []layout.Widget{
		func(gtx C) D {
			if g.back.Clicked(gtx) {
				g.detail = ""
				gtx.Execute(op.InvalidateCmd{})
			}
			return marketBackButton(gtx, th, &g.back, i18n.T("settings.themesPage.title"))
		},
		s.themeHead(th, v, m),
	}
	if m.listed != nil && m.listed.def.Description != "" {
		rows = append(rows, func(gtx C) D {
			return layout.Inset{Top: ui.Space(4)}.Layout(gtx, th.Text(ui.TextSM, m.listed.def.Description).Muted().Wrapped().Layout)
		})
	}
	return append(rows, s.themeVariants(th, v, m), s.themeFacts(th, m))
}

// themeHead is the pack's picture and name, its publisher, variants, version
// and license, with Install, or Update and the ⋯.
func (s *settingsScreen) themeHead(th *ui.Theme, v appearanceView, m marketPack) layout.Widget {
	return func(gtx C) D {
		r := s.theme.page.row(m.key)
		s.packClicks(gtx, v, m, r)
		line := []string{m.publisher, variantsLine(m)}
		if m.bundled {
			line[0] = i18n.T("settings.themesPage.comesWithLich")
		}
		if version := m.version(); version != "" {
			line = append(line, "v"+strings.TrimPrefix(version, "v"))
		}
		if m.listed != nil && m.listed.def.License != "" {
			line = append(line, m.listed.def.License)
		}
		var actions []layout.Widget
		switch {
		case !m.installed:
			actions = append(actions, s.themeInstall(th, m, r, ui.VariantDefault))
		case !m.bundled:
			if version, _ := m.latest(); version != "" {
				b := th.Button(&r.update, i18n.T("settings.themesPage.update"))
				b.Size, b.Disabled = ui.SizeSM, s.theme.snapshot().updating != ""
				actions = append(actions, b.Layout)
			}
			actions = append(actions, func(gtx C) D { return s.packMore(gtx, th, m, r) })
		}
		return marketHead(gtx, th, themeThumb(m.thumb(v)), m.name, m.official, strings.Join(line, " · "), "", actions)
	}
}

// variantColumns is how many variants a page width px wide holds on one line.
func variantColumns(gtx C, width, n int) int {
	gap := gtx.Dp(variantGap)
	return max(1, min(variantsPerLine, n, (width+gap)/(gtx.Dp(variantMin)+gap)))
}

// themeVariants is the pack's themes, each drawn in its own colors over its
// name, scheme and Use or Try.
func (s *settingsScreen) themeVariants(th *ui.Theme, v appearanceView, m marketPack) layout.Widget {
	return func(gtx C) D {
		return layout.Inset{Top: variantsTop}.Layout(gtx, func(gtx C) D {
			width, gap := gtx.Constraints.Max.X, gtx.Dp(variantGap)
			// A lone variant keeps the size one of three would have.
			cols := variantColumns(gtx, width, variantsPerLine)
			w := (width - (cols-1)*gap) / cols
			y := 0
			for first := 0; first < len(m.themes); first += cols {
				line := 0
				for i := first; i < min(first+cols, len(m.themes)); i++ {
					c := gtx
					c.Constraints = layout.Constraints{Min: image.Pt(w, 0), Max: image.Pt(w, gtx.Constraints.Max.Y)}
					at := op.Offset(image.Pt((i-first)*(w+gap), y)).Push(gtx.Ops)
					line = max(line, s.themeVariant(c, th, v, m, m.themes[i]).Size.Y)
					at.Pop()
				}
				y += line + gap
			}
			return D{Size: image.Pt(width, y)}
		})
	}
}

// variantAction is a variant's state or its button: Use once installed, else
// Try, nothing for a pack this lich cannot install.
func (s *settingsScreen) variantAction(gtx C, th *ui.Theme, v appearanceView, m marketPack, t themeLook) layout.Widget {
	p := s.theme
	click := p.page.variant(t.def.ID)
	trial, trying := p.look.trying()
	if click.Clicked(gtx) {
		if m.installed {
			p.useNamed(t.def.ID, m.name)
		} else {
			p.bar.packID = m.listed.def.ID
			p.look.try(t.themeEntry)
		}
		gtx.Execute(op.InvalidateCmd{})
	}
	state := func(word string) layout.Widget {
		return func(gtx C) D {
			return layout.Inset{Left: ui.Space(2), Right: ui.Space(2)}.Layout(gtx, th.Text(ui.TextXS, word).Muted().Layout)
		}
	}
	button := func(key string) layout.Widget {
		b := th.Button(click, i18n.T(key))
		b.Variant, b.Size = ui.VariantSecondary, ui.SizeSM
		return b.Layout
	}
	var action layout.Widget
	switch {
	case m.installed && (t.def.ID == v.selected || t.def.ID == v.resolved.def.ID):
		action = state(i18n.T("settings.themesPage.inUse"))
	case m.installed:
		action = button("settings.themesPage.use")
	case s.themeRefusal(m) != "":
		action = func(C) D { return D{} }
	case trying && trial.def.ID == t.def.ID:
		action = state(i18n.T("settings.themesPage.tryingState"))
	default:
		action = button("settings.themesPage.try")
	}
	return action
}

func (s *settingsScreen) themeVariant(gtx C, th *ui.Theme, v appearanceView, m marketPack, t themeLook) D {
	action := s.variantAction(gtx, th, v, m, t)
	scheme := i18n.T("settings.themesPage.dark")
	if t.light() {
		scheme = i18n.T("settings.themesPage.light")
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx C) D { return themeCover(gtx, th, t) }),
		ui.VGap(2),
		layout.Rigid(func(gtx C) D {
			gtx.Constraints.Min.Y = gtx.Dp(ui.RowHeight)
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Flexed(1, func(gtx C) D {
					// The row's height is the button's: the name centers in it, not at its top.
					gtx.Constraints.Min.Y = 0
					return layout.Flex{Alignment: layout.Baseline}.Layout(gtx,
						layout.Rigid(th.Text(ui.TextSM, m.variantName(t)).Weight(font.Medium).Truncated().Layout),
						ui.Gap(2),
						layout.Rigid(th.Text(ui.TextXS, scheme).Muted().Layout),
					)
				}),
				layout.Rigid(func(gtx C) D { gtx.Constraints.Min = image.Point{}; return action(gtx) }),
			)
		}),
	)
}

// themeFacts is which variants pair, when the pack was updated and the way to
// its repository.
func (s *settingsScreen) themeFacts(th *ui.Theme, m marketPack) layout.Widget {
	return func(gtx C) D {
		g := &s.theme.page
		repo := m.repo()
		if g.repo.Clicked(gtx) && repo != "" {
			go func() { _ = s.client.OpenExternal(s.ctx, repo) }()
		}
		var facts []string
		if pairs := packPairs(m); pairs != "" {
			facts = append(facts, i18n.T("settings.themesPage.pairs")+" "+pairs)
		}
		if m.listed != nil {
			facts = append(facts, i18n.T("settings.themesPage.updated")+" "+releasedDate(m.listed.def.Updated))
		}
		var children []layout.FlexChild
		if len(facts) > 0 {
			children = append(children, layout.Rigid(th.Text(ui.TextXS, strings.Join(facts, " · ")).Muted().Wrapped().Layout), ui.VGap(2))
		}
		if repo != "" {
			children = append(children, layout.Rigid(func(gtx C) D {
				gtx.Constraints.Min = image.Point{}
				return th.TrailingIconLink(gtx, &g.repo, i18n.T("settings.themesPage.repository"), icThemeRepo)
			}))
		}
		return layout.Inset{Top: ui.Space(2)}.Layout(gtx, func(gtx C) D {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
		})
	}
}
