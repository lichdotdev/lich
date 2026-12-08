package main

import (
	"strings"

	"gioui.org/layout"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
	"github.com/lichdotdev/lich/native/ui/icons"
)

// pickerAgentW is the agents list, the bot's picker's first step.
var pickerAgentW = ui.Space(55)

var icPickerBack = icons.Lucide("chevron-left")

// botRuntime is a provider, a model and an effort, "" for the provider's
// default.
type botRuntime struct{ kind, model, effort string }

// runtimePick is the picker of a runtime that is no live chat's: a bot's,
// which opens on its agents and steps into the composer's model and effort
// panel (chat_picker.go) for the one picked, or a routine's, which opens on
// that panel for its bot's agent. It opens at the pointer and is drawn at the
// window's origin (layout), so it stays inside the window wherever the dock
// is. What it holds is applied once, as it closes: a change of a bot's
// runtime opens a session.
type runtimePick struct {
	picker modelPicker
	tip    ui.Tooltip
	chip   ui.Clickable
	back   ui.Clickable
	kinds  map[string]*ui.Clickable
	open   bool
	// agent is the second step, the models of held's agent.
	agent bool
	held  botRuntime
	// now, withKinds and apply are what show opened the picker on.
	now       botRuntime
	withKinds bool
	apply     func(botRuntime)
}

// show opens the picker at the pointer on now: on the agents withKinds, else
// on the models of now's agent.
func (pk *runtimePick) show(root *ui.Root, now botRuntime, withKinds bool, apply func(botRuntime)) {
	pk.now, pk.withKinds, pk.apply = now, withKinds, apply
	pk.held, pk.agent, pk.picker.fresh = now, !withKinds, true
	pk.picker.panel.OpenAtPointer(root)
}

// layout draws the picker while it is open and applies what it held once it
// closed, when that differs from what it opened on.
func (pk *runtimePick) layout(gtx C, th *ui.Theme, root *ui.Root, book *providerBook) {
	if !pk.picker.panel.Opened() {
		if pk.open && pk.held != pk.now && pk.apply != nil {
			pk.apply(pk.held)
		}
		pk.open = false
		return
	}
	pk.open = true
	width := pickerChrome
	for _, c := range pk.columns(gtx, th, book) {
		width += c.width
	}
	panel := th.DropdownPanel(root, &pk.picker.panel, width, func(gtx C, th *ui.Theme) D {
		return pickerColumns(gtx, pk.columns(gtx, th, book))
	})
	panel.MaxHeight = pickerMaxH
	panel.Layout(gtx, func(C) D { return D{} })
}

// columns are the step on screen: the agents, or the models and efforts the
// held agent is born on and its last chat offered.
func (pk *runtimePick) columns(gtx C, th *ui.Theme, book *providerBook) []pickerColumn {
	if pk.withKinds && !pk.agent {
		return []pickerColumn{{pickerAgentW, func(gtx C) D { return pk.agentColumn(gtx, th, book) }}}
	}
	cols := modelColumns(book, pk.held.kind, &pk.picker, th, pk.held, func(r botRuntime) { pk.held = r })
	if !pk.withKinds || len(cols) == 0 {
		return cols
	}
	// The way back to the agents leads the first column: the models' search,
	// or the effort's title for an agent with no models to list.
	first := cols[0].draw
	if cols[0].width == pickerModelW {
		pk.picker.lead = pk.backLead(th, book)
		return cols
	}
	cols[0].draw = func(gtx C) D {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, layout.Rigid(pk.backLead(th, book)), layout.Rigid(first))
	}
	return cols
}

// modelColumns are the composer's model and effort columns for kind, over
// held, each pick handed to set.
func modelColumns(book *providerBook, kind string, pk *modelPicker, th *ui.Theme, held botRuntime, set func(botRuntime)) []pickerColumn {
	info, _ := book.find(kind)
	model := backend.ChatOption{ID: api.OptionModel, Category: api.OptionModel, Current: held.model, Choices: book.chatChoices(kind, api.OptionModel)}
	effort := backend.ChatOption{ID: api.OptionEffort, Category: api.OptionEffort, Current: held.effort, Choices: book.chatChoices(kind, api.OptionEffort)}
	var out []pickerColumn
	pk.lead = nil
	if info.takesModel && len(model.Choices) > 0 {
		pick := func(id string) { held.model = id; set(held) }
		out = append(out, pickerColumn{pickerModelW, func(gtx C) D { return modelColumn(gtx, th, pk, info.name, model, pick) }})
	}
	if info.takesEffort && len(effort.Choices) > 0 {
		pick := func(id string) { held.effort = id; set(held) }
		out = append(out, pickerColumn{pickerEffortW, func(gtx C) D { return effortColumn(gtx, th, pk, effort, model, pick) }})
	}
	return out
}

// backLead is ‹ and the held agent's mark, back to the agents on a click.
func (pk *runtimePick) backLead(th *ui.Theme, book *providerBook) layout.Widget {
	return func(gtx C) D {
		if pk.back.Clicked(gtx) {
			pk.agent = false
		}
		back := th.Button(&pk.back, "")
		back.Icon, back.Variant, back.Size = icPickerBack, ui.VariantGhost, ui.SizeIconXS
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(back.Layout),
			ui.Gap(1),
			layout.Rigid(func(gtx C) D { return providerGlyph(gtx, th, pk.held.kind, ui.Space(3.5), markPixel) }),
		)
	}
}

// agentColumn is every enabled agent: the held one checked with its model and
// effort, the rest with a chevron. A click steps into that agent's models;
// one with nothing to pick is taken at once.
func (pk *runtimePick) agentColumn(gtx C, th *ui.Theme, book *providerBook) D {
	if pk.kinds == nil {
		pk.kinds = map[string]*ui.Clickable{}
	}
	children := []layout.FlexChild{layout.Rigid(func(gtx C) D { return pickerHead(gtx, th, i18n.T("bots.runtime.agent"), "") }), ui.VGap(1)}
	for _, p := range book.snapshot().enabled() {
		click := clickable(pk.kinds, p.id)
		if click.Clicked(gtx) {
			pk.pickAgent(p.id, book, th)
		}
		current := p.id == pk.held.kind
		children = append(children, layout.Rigid(func(gtx C) D {
			return pickerRow(gtx, th, click, false, func(gtx C, th *ui.Theme) D {
				row := []layout.FlexChild{
					layout.Rigid(func(gtx C) D { return providerGlyph(gtx, th, p.id, ui.Space(3.5), markPixel) }),
					ui.Gap(2),
					layout.Rigid(th.Text(ui.TextSM, p.name).Layout),
					ui.Gap(2),
				}
				if current {
					return layout.Flex{Alignment: layout.Middle}.Layout(gtx, append(row,
						layout.Flexed(1, th.Text(ui.TextXS, runtimeLabel(book, pk.held)).Muted().Truncated().Layout),
						layout.Rigid(pickerCheck(th, true)))...)
				}
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx, append(row,
					layout.Flexed(1, layout.Spacer{}.Layout),
					layout.Rigid(func(gtx C) D { return icChevronRight.Layout(gtx, ui.Space(3.5), th.MutedForeground) }))...)
			})
		}))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

// pickAgent steps into kind's models, keeping the held model and effort when
// it is the held agent; an agent with neither to pick is taken as it is.
func (pk *runtimePick) pickAgent(kind string, book *providerBook, th *ui.Theme) {
	if kind != pk.held.kind {
		pk.held = botRuntime{kind: kind}
	}
	pk.agent, pk.picker.fresh = true, true
	if len(modelColumns(book, kind, &modelPicker{}, th, pk.held, func(botRuntime) {})) == 0 {
		pk.picker.panel.Close()
	}
}

// runtimeChip is a routine's chip of now, which opens the picker on its bot's
// agent's models.
func runtimeChip(gtx C, th *ui.Theme, root *ui.Root, pk *runtimePick, book *providerBook, now botRuntime, tip string, apply func(botRuntime)) D {
	if pk.chip.Clicked(gtx) {
		pk.show(root, now, false, apply)
	}
	content := optionContent(providerIcon(now.kind), runtimeLabel(book, now))
	return th.Tooltip(root, &pk.tip, tip).Layout(gtx, func(gtx C) D {
		return pk.chip.Layout(gtx, func(gtx C) D { return buttonFace(gtx, th, true, pk.picker.panel.Opened(), false, content) })
	})
}

// runtimeLabel is a runtime's model by its provider's name for it, then its
// effort.
func runtimeLabel(book *providerBook, r botRuntime) string {
	parts := []string{i18n.T("settings.chatPrefSetting.default", i18n.Args{"provider": book.nameOf(r.kind)})}
	if r.model != "" {
		parts[0] = chatPrefLabel(book.chatChoices(r.kind, api.OptionModel), r.model, "")
	}
	if r.effort != "" {
		parts = append(parts, chatPrefLabel(book.chatChoices(r.kind, api.OptionEffort), r.effort, ""))
	}
	return strings.Join(parts, " · ")
}
