package main

import (
	"image"
	"path/filepath"
	"strconv"

	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/widget"

	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
	"github.com/lichdotdev/lich/native/ui/icons"
)

// picturePreviewID is the settings preview's own entry in the pictures'
// cache, apart from every pane's.
const picturePreviewID = "settings-preview"

var (
	// picturePreviewH is the preview's height; it spans the card's width.
	picturePreviewH = ui.Space(65)
	pictureCardPad  = ui.Space(4)
	pictureThumb    = ui.Space(10)
	pictureSwatch   = ui.Space(5)
	pictureHexW     = ui.Space(24)
	icPicture       = icons.Lucide("image")
	icReset         = icons.Lucide("rotate-ccw")
)

// pictureCard is Picture's card: the preview and the picture over its
// groups of controls, or the empty state while no picture is chosen.
func (s *settingsScreen) pictureCard(gtx C, th *ui.Theme) D {
	look := s.look.prefs.picture
	return pictureCardFrame(gtx, th, func(gtx C) D {
		if look.Path == "" {
			return s.pictureEmpty(gtx, th)
		}
		rows := []layout.FlexChild{
			layout.Rigid(func(gtx C) D { return s.picturePreview(gtx, th) }),
			ui.VGap(3),
			layout.Rigid(func(gtx C) D { return s.pictureFileRow(gtx, th, look) }),
		}
		rows = append(rows, s.pictureGroup(th, look)...)
		rows = append(rows, s.dotsGroup(th, look)...)
		rows = append(rows, s.glowGroup(th, look)...)
		rows = append(rows, ui.VGap(2), layout.Rigid(func(gtx C) D { return s.pictureReset(gtx, th) }))
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
	})
}

// pictureCardFrame draws content on the card's ground, bordered.
func pictureCardFrame(gtx C, th *ui.Theme, content layout.Widget) D {
	gtx.Constraints.Min.X = gtx.Constraints.Max.X
	return layout.Background{}.Layout(gtx,
		func(gtx C) D {
			ui.Fill(gtx, th.Card, ui.RadiusLG)
			ui.InsetBorder(gtx, gtx.Constraints.Min, gtx.Dp(ui.RadiusLG), th.Border)
			return D{Size: gtx.Constraints.Min}
		},
		func(gtx C) D { return layout.UniformInset(pictureCardPad).Layout(gtx, content) },
	)
}

// pictureEmpty is the card before a picture is chosen.
func (s *settingsScreen) pictureEmpty(gtx C, th *ui.Theme) D {
	b := &s.look.bd
	if b.choose.Clicked(gtx) {
		s.pickPicture()
	}
	return layout.Background{}.Layout(gtx,
		func(gtx C) D {
			ui.DashedBorder(gtx, gtx.Constraints.Min, gtx.Dp(ui.RadiusMD), th.Border, 4, 3)
			return D{Size: gtx.Constraints.Min}
		},
		func(gtx C) D {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return layout.UniformInset(ui.Space(8)).Layout(gtx, th.EmptyState(icPicture,
				i18n.T("settings.backdropSetting.emptyTitle"), i18n.T("settings.backdropSetting.emptyDescription"),
				th.Button(&b.choose, i18n.T("settings.backdropSetting.choose")).Layout).Layout)
		},
	)
}

// picturePreview paints the picture as the top of a pane shows it.
func (s *settingsScreen) picturePreview(gtx C, th *ui.Theme) D {
	size := image.Pt(gtx.Constraints.Max.X, gtx.Dp(picturePreviewH))
	defer clip.UniformRRect(image.Rectangle{Max: size}, gtx.Dp(ui.RadiusMD)).Push(gtx.Ops).Pop()
	paint.FillShape(gtx.Ops, th.Background, clip.Rect{Max: size}.Op())
	if p := s.look.bd.pictures; p != nil {
		defer paint.PushOpacity(gtx.Ops, p.strength()).Pop()
		p.layout(gtx, th, picturePreviewID, size, th.Background, 1, true)
	}
	return D{Size: size}
}

// pictureFileRow is the picture's thumbnail and name, with Change… and
// Remove, and what went wrong reading it.
func (s *settingsScreen) pictureFileRow(gtx C, th *ui.Theme, look pictureLook) D {
	b := &s.look.bd
	if b.change.Clicked(gtx) {
		s.pickPicture()
	}
	if b.remove.Clicked(gtx) {
		look.Path = ""
		s.setPicture(look)
	}
	var src *pictureFrames
	var err error
	if b.pictures != nil {
		_, src, err = b.pictures.state()
	}
	note := ""
	switch {
	case err != nil:
		note = i18n.T("settings.backdropSetting.unreadable", i18n.Args{"error": err.Error()})
	case src == nil:
		note = i18n.T("settings.backdropSetting.reading")
	}
	text := []layout.FlexChild{layout.Rigid(th.Text(ui.TextSM, filepath.Base(look.Path)).Layout)}
	if note != "" {
		l := th.Text(ui.TextXS, note).Muted()
		if err != nil {
			l = l.In(th.Destructive)
		}
		text = append(text, ui.VGap(0.5), layout.Rigid(l.Layout))
	}
	change, remove := th.Button(&b.change, i18n.T("settings.backdropSetting.change")), th.Button(&b.remove, i18n.T("settings.backdropSetting.remove"))
	change.Variant, remove.Variant = ui.VariantOutline, ui.VariantGhost
	return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(func(gtx C) D { return s.pictureThumb(gtx, th, src) }),
		ui.Gap(3),
		layout.Flexed(1, func(gtx C) D { return layout.Flex{Axis: layout.Vertical}.Layout(gtx, text...) }),
		ui.Gap(2),
		layout.Rigid(change.Layout),
		ui.Gap(1),
		layout.Rigid(remove.Layout),
	)
}

// pictureThumb is the picture's first frame, cut to a square.
func (s *settingsScreen) pictureThumb(gtx C, th *ui.Theme, src *pictureFrames) D {
	b := &s.look.bd
	side := gtx.Dp(pictureThumb)
	size := image.Pt(side, side)
	defer clip.UniformRRect(image.Rectangle{Max: size}, gtx.Dp(ui.RadiusSM)).Push(gtx.Ops).Pop()
	paint.FillShape(gtx.Ops, th.Muted, clip.Rect{Max: size}.Op())
	if src == nil {
		return D{Size: size}
	}
	if b.thumbOf != src {
		b.thumb, b.thumbOf = ui.NewImageData(src.frames[0]), src
	}
	img := th.Image(b.thumb)
	img.Fit, img.Width, img.Height = widget.Cover, pictureThumb, pictureThumb
	return img.Layout(gtx)
}

// pictureGroup is Strength, Covers and Colours, with the Colour row when
// Colours is Custom.
func (s *settingsScreen) pictureGroup(th *ui.Theme, look pictureLook) []layout.FlexChild {
	b := &s.look.bd
	rows := []layout.FlexChild{
		ui.VGap(3),
		layout.Rigid(func(gtx C) D {
			return s.sliderRow(gtx, th, "settings.backdropSetting.strength", "", pictureSlider(look.Strength, 0, 0.01, twoPlaces,
				func(l *pictureLook, v float64) { l.Strength = v }))
		}),
		layout.Rigid(func(gtx C) D {
			return s.pictureToggle(gtx, th, "settings.backdropSetting.covers", "", &b.covers, look.Covers,
				func(l *pictureLook, v string) { l.Covers = v },
				ui.ToggleItem{Value: coversTop, Text: i18n.T("settings.backdropSetting.coversTop")},
				ui.ToggleItem{Value: coversWhole, Text: i18n.T("settings.backdropSetting.coversWhole")})
		}),
		layout.Rigid(func(gtx C) D {
			return s.pictureToggle(gtx, th, "settings.backdropSetting.colours", "settings.backdropSetting.coloursDescription", &b.colours, look.Colours,
				func(l *pictureLook, v string) { l.Colours = v },
				ui.ToggleItem{Value: coloursTheme, Text: i18n.T("settings.backdropSetting.coloursTheme")},
				ui.ToggleItem{Value: coloursPicture, Text: i18n.T("settings.backdropSetting.picture")},
				ui.ToggleItem{Value: coloursCustom, Text: i18n.T("settings.backdropSetting.coloursCustom")})
		}),
	}
	if look.Colours == coloursCustom {
		rows = append(rows, layout.Rigid(func(gtx C) D {
			r := settingRow{title: i18n.T("settings.backdropSetting.colour")}
			return r.layout(gtx, th, true, func(gtx C, th *ui.Theme) D { return s.customColour(gtx, th, look) })
		}))
	}
	return rows
}

// dotsGroup is Pattern, Dot size, Contrast and Brightness.
func (s *settingsScreen) dotsGroup(th *ui.Theme, look pictureLook) []layout.FlexChild {
	b := &s.look.bd
	dot := func(v float64) string {
		return i18n.T("settings.backdropSetting.dotSizeValue", i18n.Args{"size": strconv.Itoa(int(v))})
	}
	return []layout.FlexChild{
		ui.VGap(3),
		layout.Rigid(th.SectionHeading(i18n.T("settings.backdropSetting.groupDots")).Layout),
		layout.Rigid(func(gtx C) D {
			return s.pictureToggle(gtx, th, "settings.backdropSetting.pattern", "", &b.pattern, look.Pattern,
				func(l *pictureLook, v string) { l.Pattern = v },
				ui.ToggleItem{Value: patternBayer2, Text: "2×2"},
				ui.ToggleItem{Value: patternBayer4, Text: "4×4"},
				ui.ToggleItem{Value: patternBayer8, Text: "8×8"},
				ui.ToggleItem{Value: patternNoise, Text: i18n.T("settings.backdropSetting.patternNoise")})
		}),
		layout.Rigid(func(gtx C) D {
			spec := pictureSlider(float64(look.Dot), 0, 1, dot, func(l *pictureLook, v float64) { l.Dot = int(v + 0.5) })
			spec.lo, spec.hi = pictureDotMin, pictureDotMax
			return s.sliderRow(gtx, th, "settings.backdropSetting.dotSize", "", spec)
		}),
		layout.Rigid(func(gtx C) D {
			return s.sliderRow(gtx, th, "settings.backdropSetting.contrast", "", pictureSlider(look.Contrast, pictureSliderLo, pictureStep, signedPlaces,
				func(l *pictureLook, v float64) { l.Contrast = v }))
		}),
		layout.Rigid(func(gtx C) D {
			return s.sliderRow(gtx, th, "settings.backdropSetting.brightness", "", pictureSlider(look.Brightness, pictureSliderLo, pictureStep, signedPlaces,
				func(l *pictureLook, v float64) { l.Brightness = v }))
		}),
	}
}

// glowGroup is Glow and its Size.
func (s *settingsScreen) glowGroup(th *ui.Theme, look pictureLook) []layout.FlexChild {
	return []layout.FlexChild{
		ui.VGap(3),
		layout.Rigid(th.SectionHeading(i18n.T("settings.backdropSetting.groupGlow")).Layout),
		layout.Rigid(func(gtx C) D {
			return s.sliderRow(gtx, th, "settings.backdropSetting.glow", "settings.backdropSetting.glowDescription", pictureSlider(look.Glow, 0, 0.01, twoPlaces,
				func(l *pictureLook, v float64) { l.Glow = v }))
		}),
		layout.Rigid(func(gtx C) D {
			return s.sliderRow(gtx, th, "settings.backdropSetting.glowSize", "", pictureSlider(look.GlowSize, 0, 0.01, twoPlaces,
				func(l *pictureLook, v float64) { l.GlowSize = v }))
		}),
	}
}

// pictureStep is Contrast's and Brightness's step, the user's call.
const pictureStep = 0.05

// pictureSlider is a slider over one of the look's numbers, from lo to 1.
func pictureSlider(value, lo, step float64, label func(float64) string, set func(l *pictureLook, v float64)) sliderSpec {
	return sliderSpec{key: pictureKey, value: value, lo: lo, hi: 1, step: step, label: label,
		set: func(p *appearancePrefs, v float64) { set(&p.picture, v) }}
}

// pictureToggle is a row with a dense toggle group over one of the look's
// choices.
func (s *settingsScreen) pictureToggle(gtx C, th *ui.Theme, titleKey, descKey string, g *ui.Enum, value string, set func(l *pictureLook, v string), items ...ui.ToggleItem) D {
	if g.Update(gtx) {
		l := s.look.prefs.picture
		set(&l, g.Value)
		s.setPicture(l)
	}
	g.Value = value
	r := settingRow{title: i18n.T(titleKey)}
	if descKey != "" {
		r.description = i18n.T(descKey)
	}
	return r.layout(gtx, th, true, func(gtx C, th *ui.Theme) D {
		group := th.ToggleGroup(g, items...)
		group.Size = ui.ToggleSizeSM
		return group.Layout(gtx)
	})
}

// customColour is the Custom colour's swatch and hex field; a hex that
// parses is applied as typed.
func (s *settingsScreen) customColour(gtx C, th *ui.Theme, look pictureLook) D {
	ed := &s.look.bd.custom
	if !gtx.Focused(ed) && ed.Text() != look.Custom {
		ed.SetText(look.Custom)
	}
	for {
		ev, ok := ed.Update(gtx)
		if !ok {
			break
		}
		if _, changed := ev.(widget.ChangeEvent); changed {
			if _, valid := parseHex(ed.Text()); valid && ed.Text() != look.Custom {
				look.Custom = ed.Text()
				s.setPicture(look)
			}
		}
	}
	swatch, _ := parseHex(look.Custom)
	in := th.Input(ed, defaultCustom)
	in.Mono, in.Width = true, pictureHexW
	return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(func(gtx C) D {
			side := gtx.Dp(pictureSwatch)
			gtx.Constraints = layout.Exact(image.Pt(side, side))
			return ui.Fill(gtx, swatch, ui.RadiusSM)
		}),
		ui.Gap(2),
		layout.Rigid(in.Layout),
	)
}

// pictureReset is Reset: every control back to its default, the picture
// kept.
func (s *settingsScreen) pictureReset(gtx C, th *ui.Theme) D {
	b := &s.look.bd
	if b.reset.Clicked(gtx) {
		l := defaultPictureLook()
		l.Path = s.look.prefs.picture.Path
		s.setPicture(l)
	}
	reset := th.Button(&b.reset, i18n.T("settings.backdropSetting.reset"))
	reset.Variant, reset.Icon = ui.VariantGhost, icReset
	return layout.W.Layout(gtx, reset.Layout)
}
