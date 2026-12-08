package main

import (
	"strings"

	"gioui.org/layout"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

// pickerProviderW is the provider column the bot's picker adds at the left of
// the composer's model panel.
var pickerProviderW = ui.Space(40)

// botRuntime is a provider, a model and an effort, "" for the provider's default.
type botRuntime struct{ kind, model, effort string }

// runtimePick is the composer's model chip and panel (chat_picker.go) over a
// runtime that is not a live chat's: a bot's, with its provider beside, or a
// routine's. What the panel holds is applied as it closes, once, since every
// change of a bot's runtime opens a session.
type runtimePick struct {
	picker modelPicker
	tip    ui.Tooltip
	open   bool
	held   botRuntime
	kinds  map[string]*ui.Clickable
}

// runtimeChip draws the chip of now, which opens the panel; withKinds lists
// the providers too. apply takes what the panel held when it closed, when
// that differs from now.
func runtimeChip(gtx C, th *ui.Theme, root *ui.Root, pk *runtimePick, book *providerBook, now botRuntime, withKinds bool, tip string, apply func(botRuntime)) D {
	if pk.picker.panel.Opened() {
		pk.open = true
	} else {
		if pk.open && pk.held != now {
			apply(pk.held)
		}
		pk.open, pk.held, pk.picker.fresh = false, now, true
	}
	columns := pk.columns(gtx, th, book, withKinds)
	if len(columns) == 0 {
		return D{}
	}
	width := pickerChrome
	for _, c := range columns {
		width += c.width
	}
	panel := th.DropdownPanel(root, &pk.picker.panel, width, func(gtx C, th *ui.Theme) D {
		return pickerColumns(gtx, pk.columns(gtx, th, book, withKinds))
	})
	panel.MaxHeight = pickerMaxH
	content := optionContent(providerIcon(now.kind), runtimeLabel(book, now))
	chip := func(gtx C) D {
		return panel.Layout(gtx, func(gtx C) D { return buttonFace(gtx, th, true, pk.picker.panel.Opened(), false, content) })
	}
	if tip == "" {
		return chip(gtx)
	}
	return th.Tooltip(root, &pk.tip, tip).Layout(gtx, chip)
}

// columns are the panel's: the providers when asked, then the models and the
// efforts the held provider is born on and its last chat offered.
func (pk *runtimePick) columns(gtx C, th *ui.Theme, book *providerBook, withKinds bool) []pickerColumn {
	var out []pickerColumn
	if withKinds {
		out = append(out, pickerColumn{pickerProviderW, func(gtx C) D { return pk.kindColumn(gtx, th, book) }})
	}
	info, _ := book.find(pk.held.kind)
	model := backend.ChatOption{ID: api.OptionModel, Category: api.OptionModel, Current: pk.held.model, Choices: book.chatChoices(pk.held.kind, api.OptionModel)}
	effort := backend.ChatOption{ID: api.OptionEffort, Category: api.OptionEffort, Current: pk.held.effort, Choices: book.chatChoices(pk.held.kind, api.OptionEffort)}
	if info.takesModel && len(model.Choices) > 0 {
		pick := func(id string) { pk.held.model = id }
		out = append(out, pickerColumn{pickerModelW, func(gtx C) D { return modelColumn(gtx, th, &pk.picker, info.name, model, pick) }})
	}
	if info.takesEffort && len(effort.Choices) > 0 {
		pick := func(id string) { pk.held.effort = id }
		out = append(out, pickerColumn{pickerEffortW, func(gtx C) D { return effortColumn(gtx, th, &pk.picker, effort, model, pick) }})
	}
	return out
}

// kindColumn is every enabled provider; picking one drops the model and
// effort, which named the last one's.
func (pk *runtimePick) kindColumn(gtx C, th *ui.Theme, book *providerBook) D {
	if pk.kinds == nil {
		pk.kinds = map[string]*ui.Clickable{}
	}
	children := []layout.FlexChild{layout.Rigid(func(gtx C) D { return pickerHead(gtx, th, i18n.T("bots.runtime.provider"), "") }), ui.VGap(1)}
	for _, p := range book.snapshot().enabled() {
		click := clickable(pk.kinds, p.id)
		if click.Clicked(gtx) && p.id != pk.held.kind {
			pk.held = botRuntime{kind: p.id}
			pk.picker.fresh = true
		}
		children = append(children, layout.Rigid(func(gtx C) D {
			return pickerRow(gtx, th, click, false, func(gtx C, th *ui.Theme) D {
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx C) D { return providerGlyph(gtx, th, p.id, ui.Space(3.5), markPixel) }),
					ui.Gap(2),
					layout.Flexed(1, th.Text(ui.TextSM, p.name).Truncated().Layout),
					layout.Rigid(pickerCheck(th, p.id == pk.held.kind)),
				)
			})
		}))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

// runtimeLabel is the chip's text: the model by its provider's name for it,
// then the effort.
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
