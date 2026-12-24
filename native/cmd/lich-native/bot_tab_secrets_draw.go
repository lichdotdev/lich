package main

import (
	"gioui.org/font"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/widget"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
	"github.com/lichdotdev/lich/native/ui/icons"
)

// secretRows are the bot's secrets under their label: each a row that unfolds
// to its form, the way to add one, and what the backend says is pending.
// Nothing before it answered, so no name is taken for free. card is the row
// that holds the form, -1 with none open.
func (t *botTab) secretRows(th *ui.Theme, id, bot string) (rows []layout.Widget, card int) {
	env, ok := t.bots.envOf(id)
	t.mu.Lock()
	why := t.secrets.readErr
	t.mu.Unlock()
	rows, card = []layout.Widget{botSection(th, i18n.T("bots.tab.secrets"), "")}, -1
	if !ok {
		if why == "" {
			return nil, card
		}
		return append(rows, secretLine(th.Text(ui.TextXS, why).Muted().Wrapped())), card
	}
	f := t.secrets.form
	if len(env.Vars) == 0 && f == nil {
		rows = append(rows, secretLine(th.Text(ui.TextXS, i18n.T("bots.tab.secretsNone", i18n.Args{"name": bot})).Muted().Wrapped()))
	}
	for _, v := range env.Vars {
		if f != nil && f.of == v.Name {
			card = len(rows)
			rows = append(rows, func(gtx C) D { return t.secretCard(gtx, th, bot, env, f) })
			continue
		}
		click := t.secretRow(v.Name)
		rows = append(rows, func(gtx C) D { return secretHead(gtx, th, click, v, icChevronDown) })
	}
	if f != nil && f.of == "" {
		card = len(rows)
		rows = append(rows, func(gtx C) D { return t.secretCard(gtx, th, bot, env, f) })
	} else {
		rows = append(rows, func(gtx C) D {
			b := th.Button(&t.secrets.add, i18n.T("bots.tab.secretAdd"))
			b.Icon, b.Variant, b.Size = icPlus, ui.VariantGhost, ui.SizeXS
			return layout.Inset{Top: ui.Space(1)}.Layout(gtx, func(gtx C) D { return layout.W.Layout(gtx, b.Layout) })
		})
	}
	if env.Pending {
		rows = append(rows, secretLine(th.Text(ui.TextXS, i18n.T("bots.tab.secretPending", i18n.Args{"name": bot})).Muted().Wrapped()))
	}
	return rows, card
}

// secretLine is a line of words in the section, at least a row high.
func secretLine(words ui.LabelStyle) layout.Widget {
	return func(gtx C) D {
		return layout.Inset{Left: botRowPad, Right: botRowPad}.Layout(gtx, func(gtx C) D {
			gtx.Constraints.Min.X, gtx.Constraints.Min.Y = gtx.Constraints.Max.X, gtx.Dp(ui.RowHeight)
			return layout.W.Layout(gtx, words.Layout)
		})
	}
}

// secretHead is a secret's row: its name, its description and the chevron
// that says which way a click takes it.
func secretHead(gtx C, th *ui.Theme, click *ui.Clickable, v api.BotEnvVar, chevron *icons.Icon) D {
	return th.NavRow(gtx, click, false, settingRowH, botRowPad, func(gtx C, th *ui.Theme) D {
		name := th.Text(ui.TextXS, v.Name).Mono().Weight(font.Medium).Truncated()
		row := []layout.FlexChild{layout.Flexed(1, name.Layout)}
		if v.Description != "" {
			row = []layout.FlexChild{
				layout.Rigid(func(gtx C) D {
					// A long name leaves the description its place.
					gtx.Constraints.Max.X = gtx.Constraints.Max.X * 2 / 3
					return name.Layout(gtx)
				}),
				ui.Gap(2), layout.Flexed(1, th.Text(ui.TextXS, v.Description).Muted().Truncated().Layout),
			}
		}
		row = append(row, ui.Gap(2), layout.Rigid(func(gtx C) D { return chevron.Layout(gtx, ui.Space(3.5), th.Dim()) }))
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx, row...)
	})
}

// secretCard is the form of f on a card.
func (t *botTab) secretCard(gtx C, th *ui.Theme, bot string, env api.BotEnv, f *secretForm) D {
	rows := t.secretCardRows(th, bot, env, f)
	// A row already stands off the card's edge by its own height.
	top := ui.Space(3)
	if f.of != "" {
		top = ui.Space(1)
	}
	d := layout.Inset{Top: ui.Space(1), Bottom: ui.Space(1)}.Layout(gtx, func(gtx C) D {
		return layout.Background{}.Layout(gtx,
			func(gtx C) D { return ui.Fill(gtx, th.Card, ui.RadiusIsland) },
			func(gtx C) D {
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
				return layout.Inset{Top: top, Bottom: ui.Space(3)}.Layout(gtx, func(gtx C) D {
					children := make([]layout.FlexChild, 0, 2*len(rows))
					for i, r := range rows {
						if i > 0 {
							children = append(children, ui.VGap(3))
						}
						children = append(children, layout.Rigid(r))
					}
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
				})
			})
	})
	f.height = d.Size.Y
	if f.focus != nil {
		gtx.Execute(key.FocusCmd{Tag: f.focus})
		f.focus = nil
	}
	return d
}

// secretCardRows are the card's rows: for a new secret its name too, for one
// that exists its row above what may change.
func (t *botTab) secretCardRows(th *ui.Theme, bot string, env api.BotEnv, f *secretForm) []layout.Widget {
	on := th.On(th.Card)
	var rows []layout.Widget
	if f.of == "" {
		why := f.refusal(env, bot)
		rows = append(rows, secretField(on, i18n.T("bots.tab.secretName"), &f.name, secretFieldStyle{mono: true, under: why, refused: why != ""}))
	} else {
		v := api.BotEnvVar{Name: f.of}
		rows = append(rows, func(gtx C) D { return secretHead(gtx, on, t.secretRow(f.of), v, icFoldUp) })
	}
	value := secretFieldStyle{mono: true}
	label := i18n.T("bots.tab.secretValue")
	if f.of == "" {
		value.under = i18n.T("bots.tab.secretReadable", i18n.Args{"name": bot})
	} else {
		label, value.hint = i18n.T("bots.tab.secretNewValue"), i18n.T("bots.tab.secretKeep")
	}
	rows = append(rows,
		secretField(on, i18n.T("bots.tab.secretDescription"), &f.description, secretFieldStyle{}),
		func(gtx C) D {
			key.InputHintOp{Tag: &f.value, Hint: key.HintPassword}.Add(gtx.Ops)
			return secretField(on, label, &f.value, value)(gtx)
		})
	t.mu.Lock()
	failed := f.err
	t.mu.Unlock()
	if failed != "" {
		rows = append(rows, secretInset(on.Text(ui.TextXS, failed).In(on.Destructive).Wrapped().Layout))
	}
	return append(rows, func(gtx C) D { return secretActions(gtx, on, env, f) })
}

func secretInset(w layout.Widget) layout.Widget {
	return func(gtx C) D { return layout.Inset{Left: botRowPad, Right: botRowPad}.Layout(gtx, w) }
}

// secretFieldStyle is how a field of the form reads: under is the line below
// it, in the destructive ink with the field ringed once refused.
type secretFieldStyle struct {
	hint, under   string
	mono, refused bool
}

func secretField(th *ui.Theme, label string, e *widget.Editor, s secretFieldStyle) layout.Widget {
	return secretInset(func(gtx C) D {
		in := th.Input(e, s.hint)
		in.Height, in.TextSize, in.Mono, in.Invalid = ui.Space(8), ui.TextXS, s.mono, s.refused
		children := []layout.FlexChild{
			layout.Rigid(th.Text(ui.TextXS, label).Muted().Layout), ui.VGap(1.5),
			layout.Rigid(in.Layout),
		}
		if s.under != "" {
			words := th.Text(ui.TextXS, s.under).Muted().Wrapped()
			if s.refused {
				words = words.In(th.Destructive)
			}
			children = append(children, ui.VGap(1.5), layout.Rigid(words.Layout))
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	})
}

// secretActions are the form's buttons, or Remove's question in their place.
func secretActions(gtx C, th *ui.Theme, env api.BotEnv, f *secretForm) D {
	button := func(click *ui.Clickable, label string, variant ui.Variant, off bool) layout.Widget {
		b := th.Button(click, label)
		b.Variant, b.Size, b.Disabled = variant, ui.SizeSM, off
		return b.Layout
	}
	cancel := button(&f.cancel, i18n.T("common.action.cancel"), ui.VariantGhost, false)
	var row []layout.FlexChild
	switch {
	case f.asking:
		row = []layout.FlexChild{
			layout.Flexed(1, th.Text(ui.TextXS, i18n.T("bots.tab.secretGone")).Muted().Wrapped().Layout), ui.Gap(2),
			layout.Rigid(cancel), ui.Gap(1.5),
			layout.Rigid(button(&f.drop, i18n.T("bots.tab.secretRemove"), ui.VariantDestructive, f.busy)),
		}
	default:
		if f.of != "" {
			row = append(row, layout.Rigid(button(&f.remove, i18n.T("bots.tab.secretRemove"), ui.VariantDestructiveGhost, f.busy)))
		}
		row = append(row, ui.FlexSpace(), layout.Rigid(cancel), ui.Gap(1.5),
			layout.Rigid(button(&f.save, i18n.T("bots.tab.save"), ui.VariantDefault, !f.canSave(env))))
	}
	return secretInset(func(gtx C) D { return layout.Flex{Alignment: layout.Middle}.Layout(gtx, row...) })(gtx)
}

// settingsRows is the settings' rows, scrolled once after the secret's form,
// row card, opened or grew.
func (t *botTab) settingsRows(gtx C, th *ui.Theme, rows []layout.Widget, card int) D {
	f := t.secrets.form
	if f == nil || !f.reveal || card < 0 {
		return scrolled(gtx, th, &t.settings.list, rows)
	}
	view := gtx.Constraints.Max.Y
	heights := map[int]int{}
	measured := make([]layout.Widget, len(rows))
	for i, w := range rows {
		measured[i] = func(gtx C) D {
			d := w(gtx)
			heights[i] = d.Size.Y
			return d
		}
	}
	d := scrolled(gtx, th, &t.settings.list, measured)
	before := t.settings.list.Position
	f.reveal = !revealRow(&t.settings.list, heights, card, f.height, view)
	if f.reveal || t.settings.list.Position != before {
		gtx.Execute(op.InvalidateCmd{})
	}
	return d
}

// revealRow scrolls list, as little as it takes, for row at to stand whole in a
// view px tall, or to start at its top when taller. heights are the rows the
// frame drew; a row not among them, last seen height px tall, is brought near
// first and reports false, to be placed once drawn.
func revealRow(list *widget.List, heights map[int]int, at, height, view int) bool {
	pos := &list.Position
	h, drawn := heights[at]
	switch {
	case at < pos.First:
		pos.First, pos.Offset = at, 0
		return true
	case !drawn:
		pos.First, pos.Offset, pos.BeforeEnd = at, min(height-view, 0), true
		return false
	}
	top := -pos.Offset
	for i := pos.First; i < at; i++ {
		top += heights[i]
	}
	switch over := top + h - view; {
	case top < 0:
		pos.First, pos.Offset = at, 0
	case over > 0:
		pos.Offset, pos.BeforeEnd = pos.Offset+min(over, top), true
	}
	return true
}
