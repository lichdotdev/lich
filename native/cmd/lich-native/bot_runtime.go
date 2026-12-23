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
var pickerAgentW = ui.Space(64)

var icPickerBack = icons.Lucide("chevron-left")

// botRuntime is a provider, a model, an effort and a login (a profile slug),
// "" for the provider's default and, for the login, the bot's own.
type botRuntime struct{ kind, model, effort, profile string }

// runtimeRow is one row of the agents list: an agent, and its login when the
// agent has more than one.
type runtimeRow struct {
	kind, profile, name string
}

// runtimeRows is every enabled agent, one row a logged-in profile when it has
// more than one.
func runtimeRows(book *providerBook, logins func(kind string) []backend.Profile) []runtimeRow {
	var rows []runtimeRow
	for _, p := range book.snapshot().enabled() {
		var profiles []backend.Profile
		if logins != nil {
			profiles = logins(p.id)
		}
		if len(profiles) < 2 {
			rows = append(rows, runtimeRow{kind: p.id})
			continue
		}
		for _, l := range profiles {
			rows = append(rows, runtimeRow{kind: p.id, profile: l.Slug, name: l.Name})
		}
	}
	return rows
}

// holds is whether r is the runtime row is on: its agent and, for a row of a
// login, that login.
func (row runtimeRow) holds(r botRuntime) bool {
	return row.kind == r.kind && (row.profile == "" || effectiveProfile(row.profile) == effectiveProfile(r.profile))
}

// runtimeOptions is the call that sets bot id on r.
func runtimeOptions(id string, r botRuntime) api.SetBotRuntimeOptions {
	return api.SetBotRuntimeOptions{SessionID: id, Kind: r.kind, Model: r.model, Effort: r.effort, Profile: r.profile}
}

// runtimePick is the picker of a runtime that is no live chat's: a bot's,
// which opens on its agents and steps into the composer's model and effort
// panel (chat_picker.go) for the one picked, or a routine's, which opens on
// that panel for its bot's agent. It hangs under its chip (runtimeChip). What
// it holds is applied once, as it closes (settle): another agent or login
// opens the bot a session, and a model with its effort is one change.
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
	// logins are the logged-in profiles of an agent, for the agents list.
	logins func(kind string) []backend.Profile
	// drawn is whether the chip was on screen since the last settle.
	drawn bool
	// now, withKinds and apply are what aim set the picker on.
	now       botRuntime
	withKinds bool
	apply     func(botRuntime)
}

// aim sets what the picker opens on while it is shut: now, on the agents
// withKinds, else on the models of now's agent.
func (pk *runtimePick) aim(now botRuntime, withKinds bool, apply func(botRuntime)) {
	if pk.picker.panel.Opened() {
		return
	}
	pk.commit()
	pk.now, pk.withKinds, pk.apply = now, withKinds, apply
	pk.held, pk.agent, pk.picker.fresh = now, !withKinds, true
}

// commit applies what a picker that closed held, when that differs from what
// it opened on.
func (pk *runtimePick) commit() {
	if pk.open && pk.held != pk.now && pk.apply != nil {
		pk.apply(pk.held)
	}
	pk.open = false
}

// settle ends the frame: it shuts a picker whose chip left the screen and
// commits one that closed.
func (pk *runtimePick) settle() {
	if !pk.drawn && pk.picker.panel.Opened() {
		pk.picker.panel.Close()
	}
	pk.drawn = false
	if !pk.picker.panel.Opened() {
		pk.commit()
	}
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
	for _, p := range runtimeRows(book, pk.logins) {
		click := clickable(pk.kinds, p.kind+"/"+p.profile)
		if click.Clicked(gtx) {
			pk.pickAgent(p, book, th)
		}
		current := p.holds(pk.held)
		children = append(children, layout.Rigid(func(gtx C) D {
			return pickerRow(gtx, th, click, false, func(gtx C, th *ui.Theme) D {
				row := []layout.FlexChild{
					layout.Rigid(func(gtx C) D { return providerGlyph(gtx, th, p.kind, ui.Space(3.5), markPixel) }),
					ui.Gap(2),
					layout.Rigid(th.Text(ui.TextSM, book.nameOf(p.kind)).Layout),
					ui.Gap(2),
				}
				if p.name != "" {
					// A login's own row says which login, not the model.
					row = append(row, layout.Flexed(1, th.Text(ui.TextXS, p.name).Muted().Truncated().Layout))
				} else if current {
					row = append(row, layout.Flexed(1, th.Text(ui.TextXS, runtimeRowLabel(book, pk.held)).Muted().Truncated().Layout))
				} else {
					row = append(row, layout.Flexed(1, layout.Spacer{}.Layout))
				}
				if current {
					return layout.Flex{Alignment: layout.Middle}.Layout(gtx, append(row,
						layout.Rigid(pickerCheck(th, true)))...)
				}
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx, append(row,
					layout.Rigid(func(gtx C) D { return icChevronRight.Layout(gtx, ui.Space(3.5), th.MutedForeground) }))...)
			})
		}))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

// pickAgent steps into the models of row's agent, keeping the held model and
// effort when it is the held row; an agent with neither to pick is taken as it
// is.
func (pk *runtimePick) pickAgent(row runtimeRow, book *providerBook, th *ui.Theme) {
	if !row.holds(pk.held) {
		pk.held = botRuntime{kind: row.kind, profile: row.profile}
	}
	pk.agent, pk.picker.fresh = true, true
	if len(modelColumns(book, row.kind, &modelPicker{}, th, pk.held, func(botRuntime) {})) == 0 {
		pk.picker.panel.Close()
	}
}

// runtimeChip is the chip of a picker, kind's mark and label, lit while the
// picker is open under it.
func runtimeChip(gtx C, th *ui.Theme, root *ui.Root, pk *runtimePick, book *providerBook, kind, label, tip string) D {
	content := optionContent(providerIcon(kind), label)
	chip := th.Tooltip(root, &pk.tip, tip)
	width := pickerChrome
	for _, c := range pk.columns(gtx, th, book) {
		width += c.width
	}
	panel := th.DropdownPanel(root, &pk.picker.panel, width, func(gtx C, th *ui.Theme) D {
		return pickerColumns(gtx, pk.columns(gtx, th, book))
	})
	panel.MaxHeight = pickerMaxH
	dims := panel.Layout(gtx, func(gtx C) D {
		return chip.Layout(gtx, func(gtx C) D {
			return pk.chip.Layout(gtx, func(gtx C) D { return buttonFace(gtx, th, true, pk.picker.panel.Opened(), false, content) })
		})
	})
	pk.drawn = true
	pk.open = pk.open || pk.picker.panel.Opened()
	return dims
}

// runtimeRoom is what a runtimeChip leaves its label of the width it is given.
func runtimeRoom(gtx C) int {
	return min(gtx.Constraints.Max.X-2*gtx.Dp(chipPad), gtx.Dp(modelMaxWidth)) - gtx.Dp(footerGlyph) - gtx.Dp(chatCrumbGlyph) - gtx.Dp(ui.Space(2.5))
}

// modelLabel is a model by its provider's name for it, or as people read its id
// while no chat of the provider listed it.
func modelLabel(book *providerBook, kind, model string) string {
	if label := chatPrefLabel(book.chatChoices(kind, api.OptionModel), model, ""); label != model {
		return label
	}
	return modelName(model)
}

// runtimeLabel is a runtime's model by its provider's name for it, then its
// effort.
func runtimeLabel(book *providerBook, r botRuntime) string {
	return runtimeWords(book, r, i18n.T("settings.chatPrefSetting.default", i18n.Args{"provider": book.nameOf(r.kind)}))
}

// runtimeRowLabel is runtimeLabel on the agent's own row, which has its name
// already.
func runtimeRowLabel(book *providerBook, r botRuntime) string {
	return runtimeWords(book, r, i18n.T("chat.model.default"))
}

// runtimeWords is r's model, unpicked for the default, then its effort.
func runtimeWords(book *providerBook, r botRuntime, unpicked string) string {
	parts := []string{unpicked}
	if r.model != "" {
		parts[0] = modelLabel(book, r.kind, r.model)
	}
	if r.effort != "" {
		parts = append(parts, chatPrefLabel(book.chatChoices(r.kind, api.OptionEffort), r.effort, ""))
	}
	return strings.Join(parts, " · ")
}
