package main

import (
	"image"
	"slices"

	"gioui.org/font"
	"gioui.org/layout"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
	"github.com/lichdotdev/lich/native/ui/icons"
)

var icChatLogin = icons.Lucide("circle-alert")

// loginRefusal is the notice of a login refusal in the last turn of items,
// false for none.
func loginRefusal(items []backend.ChatItem) (backend.ChatItem, bool) {
	for _, it := range slices.Backward(items) {
		switch {
		case it.Kind == api.ItemUser:
			return backend.ChatItem{}, false
		case it.Kind == api.ItemNotice && it.Login:
			return it, true
		}
	}
	return backend.ChatItem{}, false
}

// loginBook is the profiles of sv's provider on sv's machine, nil for a
// provider with none.
func (u *window) loginBook(sv sessionView) *profileBook {
	if server := backend.ServerOf(sv.projectID); server != "" {
		return u.model.profilesOn(server).book(sv.Kind)
	}
	if profiles := u.settings.providers.profiles(sv.Kind); profiles != nil {
		return profiles.book
	}
	return nil
}

// loginWaits is whether the login refused by notice it is still to be done.
func (u *window) loginWaits(sv sessionView, it backend.ChatItem) bool {
	book := u.loginBook(sv)
	return book != nil && !book.signedSince(sv.Profile, it.At)
}

// composerLogin is the tray's row of a turn refused for want of a login: it
// stands over the box until the profile the session runs in logs in.
func (u *window) composerLogin(gtx C, th *ui.Theme, p *chatPane, sv sessionView) D {
	it, ok := loginRefusal(u.model.chat.of(sv.ID))
	if !ok || u.model.chat.isRunning(sv.ID) || !u.loginWaits(sv, it) {
		return D{}
	}
	click := p.note("login:" + it.ID)
	if click.Clicked(gtx) {
		tabs, _ := u.model.projectTabs()
		u.settings.logInSession(sv.projectID, settingsProjectsOf(tabs), sv.Kind, sv.Profile)
		u.model.invalidate()
	}
	in := th.Button(click, i18n.T("settings.settingsProfilesView.logIn"))
	in.Variant, in.Size = ui.VariantSecondary, ui.SizeXS
	title := i18n.T("chat.notice.notLoggedIn", i18n.Args{"provider": u.providerName(sv)})
	gtx.Constraints.Min = image.Pt(gtx.Constraints.Max.X, gtx.Dp(ui.RowHeight))
	return layout.Inset{Left: trayRowPad, Right: trayPad / 2}.Layout(gtx, func(gtx C) D {
		gtx.Constraints.Min = image.Pt(gtx.Constraints.Max.X, gtx.Dp(ui.RowHeight))
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx C) D { return icChatLogin.Layout(gtx, shellGlyph, th.Destructive) }),
			ui.Gap(2),
			layout.Flexed(1, func(gtx C) D {
				gtx.Constraints.Min = image.Point{}
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(th.Text(ui.TextSM, title).Weight(font.Medium).Truncated().Layout),
					ui.Gap(2),
					layout.Flexed(1, th.Text(ui.TextXS, u.loginBook(sv).nameOf(sv.Profile)).Muted().Truncated().Layout),
				)
			}),
			ui.Gap(1),
			layout.Rigid(in.Layout),
		)
	})
}
