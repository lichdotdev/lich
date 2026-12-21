package main

import (
	"gioui.org/layout"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

// formerLine is the line over the chat a bot left when its agent or login changed: it
// stays a plain chat on its provider, and offers to hand its conversation to
// the bot (Hand off) or to open the bot's new session.
type formerLine struct {
	handOff, open ui.Clickable
	// asked is the chats already asked to hand off, which offer it no more.
	asked map[string]bool
}

func (f *formerLine) layout(gtx C, th *ui.Theme, u *window, sv sessionView, bot api.Bot) {
	if f.asked == nil {
		f.asked = map[string]bool{}
	}
	if f.handOff.Clicked(gtx) && !f.asked[sv.ID] {
		f.asked[sv.ID] = true
		id := sv.ID
		go func() {
			if err := u.client.For(id).HandOverBot(u.ctx, id); err != nil {
				u.toaster.Show(failure("%v", err))
			}
		}()
	}
	if f.open.Clicked(gtx) {
		u.openSession(sv.projectID, bot.SessionID)
	}
	moved, _ := u.model.sessionViewOf(bot.SessionID)
	providers := u.model.providers
	text := i18n.T("bots.runtime.left", i18n.Args{
		"bot": moved.Label, "provider": providers.nameOf(moved.Kind), "old": providers.nameOf(sv.Kind),
	})
	handOff := th.Button(&f.handOff, i18n.T("bots.runtime.handOff"))
	handOff.Variant, handOff.Size = ui.VariantGhost, ui.SizeXS
	open := th.Button(&f.open, i18n.T("bots.runtime.openNew"))
	open.Variant, open.Size = ui.VariantOutline, ui.SizeXS
	row := []layout.FlexChild{
		layout.Rigid(func(gtx C) D { return providerGlyph(gtx, th, moved.Kind, ui.Space(3.5), markPixel) }),
		ui.Gap(2.5),
		layout.Flexed(1, para(th.Text(ui.TextXS, text)).Layout),
	}
	if !f.asked[sv.ID] {
		row = append(row, ui.Gap(2), layout.Rigid(handOff.Layout))
	}
	row = append(row, ui.Gap(2), layout.Rigid(open.Layout))
	// It floats over the top of the chat or the terminal, as tall as it is.
	gtx.Constraints.Min.Y = 0
	layout.Inset{Left: ui.Space(2), Right: ui.Space(2), Top: ui.Space(2)}.Layout(gtx, func(gtx C) D {
		return layout.Background{}.Layout(gtx,
			func(gtx C) D { return ui.Fill(gtx, th.Muted, ui.RadiusMD) },
			func(gtx C) D {
				return layout.Inset{Left: ui.Space(3), Right: ui.Space(3), Top: ui.Space(2.5), Bottom: ui.Space(2.5)}.Layout(gtx, func(gtx C) D {
					return layout.Flex{Alignment: layout.Middle}.Layout(gtx, row...)
				})
			})
	})
}
