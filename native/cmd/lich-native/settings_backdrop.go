package main

import (
	"fmt"
	"image"
	"log"
	"strconv"

	"gioui.org/layout"
	"gioui.org/widget"

	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

// backdropChoices are the backdrop setting's answers with the keys of their
// labels and of the row's description while each is chosen.
var backdropChoices = []struct{ value, labelKey, descKey string }{
	{backdropNone, "settings.backdropSetting.none", ""},
	{backdropGrain, "settings.backdropSetting.grain", "settings.backdropSetting.grainDescription"},
	{backdropPicture, "settings.backdropSetting.picture", "settings.backdropSetting.pictureDescription"},
}

var (
	// backdropSelectW is the Backdrop select's trigger, w-44.
	backdropSelectW = ui.Space(44)
	// sliderW is a backdrop slider's track, w-40, and sliderValueW the
	// column its value reads in, wide enough for "+0.00".
	sliderW      = ui.Space(40)
	sliderValueW = ui.Space(11)
)

// backdropControls are the Backdrop's controls: its select, Grain's
// strength and Picture's card.
type backdropControls struct {
	panel   ui.DropdownPanelState
	options map[string]*ui.Clickable
	sliders map[string]*ui.Slider
	// moved is the slider dragged and not stored yet: a drag shows at once
	// and is stored once let go.
	moved                    string
	covers, colours, pattern ui.Enum
	custom                   widget.Editor
	choose, change, remove   ui.Clickable
	reset                    ui.Clickable
	// picked carries the file the picker returned to the next frame.
	picked chan string
	// pictures is the window's: the preview paints with it, and it holds the
	// picture read for the look, or why it could not be.
	pictures *pictures
	thumb    *ui.ImageData
	thumbOf  *pictureFrames
}

// backdropBlock is the Backdrop row, with Grain's Strength under it or
// Picture's card.
func (s *settingsScreen) backdropBlock(gtx C, th *ui.Theme, r settingRow, first bool) D {
	s.takePicked()
	style := s.look.prefs.backdrop
	for _, c := range backdropChoices {
		if c.value == style && c.descKey != "" {
			r.description = i18n.T(c.descKey)
		}
	}
	rows := []layout.FlexChild{layout.Rigid(func(gtx C) D { return r.layout(gtx, th, first, s.backdropSelect) })}
	switch style {
	case backdropGrain:
		rows = append(rows, layout.Rigid(func(gtx C) D {
			return s.sliderRow(gtx, th, "settings.backdropSetting.strength", "settings.backdropSetting.strengthDescription", sliderSpec{
				key: grainStrengthKey, value: s.look.prefs.grainStrength, hi: 1, step: 0.01, label: twoPlaces,
				set: func(p *appearancePrefs, v float64) { p.grainStrength = v },
			})
		}))
	case backdropPicture:
		rows = append(rows, layout.Rigid(func(gtx C) D {
			return layout.Inset{Left: rowPadX, Right: rowPadX, Bottom: rowPadY}.Layout(gtx, func(gtx C) D { return s.pictureCard(gtx, th) })
		}))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
}

// backdropSelect is the select of None, Grain and Picture.
func (s *settingsScreen) backdropSelect(gtx C, th *ui.Theme) D {
	b := &s.look.bd
	label := ""
	for _, c := range backdropChoices {
		if c.value == s.look.prefs.backdrop {
			label = i18n.T(c.labelKey)
		}
	}
	pop := th.DropdownPanel(s.root, &b.panel, backdropSelectW, func(gtx C, th *ui.Theme) D {
		rows := make([]layout.FlexChild, len(backdropChoices))
		for i, c := range backdropChoices {
			rows[i] = layout.Rigid(func(gtx C) D { return s.backdropOption(gtx, th, c.value, i18n.T(c.labelKey)) })
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
	})
	return pop.Layout(gtx, th.SelectTrigger(label, backdropSelectW).Layout)
}

// backdropOption is one SelectItem, checked when chosen; picking it stores it
// and closes the list.
func (s *settingsScreen) backdropOption(gtx C, th *ui.Theme, value, label string) D {
	b := &s.look.bd
	if b.options == nil {
		b.options = map[string]*ui.Clickable{}
	}
	click := clickableOf(b.options, value)
	if click.Clicked(gtx) {
		p := s.look.prefs
		p.backdrop = value
		s.commitAppearance(p, backdropKey, value)
		b.panel.Close()
	}
	chosen := value == s.look.prefs.backdrop
	return click.Layout(gtx, func(gtx C) D {
		gtx.Constraints = layout.Exact(image.Pt(gtx.Constraints.Max.X, gtx.Dp(fontRowHeight)))
		bg := th.Surface
		if click.Hovered() {
			bg = th.Accent
			ui.Fill(gtx, bg, ui.RadiusSM)
		}
		on := th.On(bg)
		return layout.Inset{Left: ui.Space(2), Right: ui.Space(2)}.Layout(gtx, func(gtx C) D {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Flexed(1, on.Text(ui.TextSM, label).Layout),
				layout.Rigid(func(gtx C) D {
					if !chosen {
						return D{Size: image.Pt(gtx.Dp(ui.Space(4)), 0)}
					}
					return icCheck.Layout(gtx, ui.Space(4), on.Foreground)
				}),
			)
		})
	})
}

// sliderSpec is a backdrop slider: the setting it stores under, its value
// from lo to hi in steps of step, how the value reads, and where a move
// goes in the prefs.
type sliderSpec struct {
	key           string
	value, lo, hi float64
	step          float64
	label         func(float64) string
	set           func(p *appearancePrefs, v float64)
}

func twoPlaces(v float64) string    { return strconv.FormatFloat(v, 'f', 2, 64) }
func signedPlaces(v float64) string { return fmt.Sprintf("%+.2f", v) }

// sliderRow is a row titled titleKey with spec's slider; titleKey tells the
// sliders that store under the same key apart.
func (s *settingsScreen) sliderRow(gtx C, th *ui.Theme, titleKey, descKey string, spec sliderSpec) D {
	r := settingRow{title: i18n.T(titleKey)}
	if descKey != "" {
		r.description = i18n.T(descKey)
	}
	return r.layout(gtx, th, true, func(gtx C, th *ui.Theme) D { return s.backdropSlider(gtx, th, titleKey, spec) })
}

// backdropSlider draws spec's slider and its value; a drag shows at once and
// is stored when let go.
func (s *settingsScreen) backdropSlider(gtx C, th *ui.Theme, id string, spec sliderSpec) D {
	b := &s.look.bd
	if b.sliders == nil {
		b.sliders = map[string]*ui.Slider{}
	}
	sl, ok := b.sliders[id]
	if !ok {
		sl = new(ui.Slider)
		b.sliders[id] = sl
	}
	span := spec.hi - spec.lo
	if sl.Update(gtx) {
		spec.value = spec.lo + snap(float64(sl.Value)*span, spec.step)
		p := s.look.prefs
		spec.set(&p, spec.value)
		s.look.prefs = p
		if s.look.apply != nil {
			s.look.apply(p)
		}
		b.moved = id
	}
	if !sl.Dragging() {
		if b.moved == id {
			b.moved = ""
			s.storeBackdrop(spec.key)
		}
		sl.Value = float32((spec.value - spec.lo) / span)
	}
	return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(th.Slider(sl, sliderW).Layout),
		ui.Gap(3),
		layout.Rigid(func(gtx C) D {
			gtx.Constraints.Min.X = gtx.Dp(sliderValueW)
			return layout.E.Layout(gtx, th.Text(ui.TextXS, spec.label(spec.value)).Muted().Layout)
		}),
	)
}

func snap(v, step float64) float64 { return float64(int(v/step+0.5)) * step }

// storeBackdrop stores the backdrop setting under key as the prefs hold it.
func (s *settingsScreen) storeBackdrop(key string) {
	value := s.look.prefs.picture.stored()
	if key == grainStrengthKey {
		value = strconv.FormatFloat(s.look.prefs.grainStrength, 'f', -1, 64)
	}
	go func() {
		if err := s.client.SetSetting(s.ctx, key, "", value); err != nil {
			log.Printf("settings: save %s: %v", key, err)
		}
	}()
}

// setPicture applies l at once and stores it.
func (s *settingsScreen) setPicture(l pictureLook) {
	p := s.look.prefs
	p.picture = l
	s.commitAppearance(p, pictureKey, l.stored())
}

// takePicked takes the file the picker returned, if it has.
func (s *settingsScreen) takePicked() {
	select {
	case path := <-s.look.bd.picked:
		l := s.look.prefs.picture
		l.Path = path
		s.setPicture(l)
	default:
	}
}

// pickPicture opens the backend's file picker for a backdrop picture.
func (s *settingsScreen) pickPicture() {
	b := &s.look.bd
	if b.picked == nil {
		b.picked = make(chan string, 1)
	}
	picked := b.picked
	go func() {
		path, err := s.client.PickFile(s.ctx, i18n.T("settings.backdropSetting.pickTitle"))
		if err != nil {
			log.Printf("settings: pick a backdrop picture: %v", err)
			return
		}
		if path == "" {
			return
		}
		select {
		case picked <- path:
		default:
		}
		s.invalidate()
	}()
}
