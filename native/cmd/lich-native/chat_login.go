package main

import (
	"gioui.org/layout"

	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

// loginNotice is a turn the provider refused for want of a login: its words,
// and Log in under them for the profile the session runs in, on its machine.
func (u *window) loginNotice(gtx C, th *ui.Theme, p *chatPane, sv sessionView, it backend.ChatItem) D {
	click := p.note("login:" + it.ID)
	if click.Clicked(gtx) {
		tabs, _ := u.model.projectTabs()
		u.settings.logInSession(sv.projectID, settingsProjectsOf(tabs), sv.Kind, sv.Profile)
		u.model.invalidate()
	}
	in := th.Button(click, i18n.T("settings.settingsProfilesView.logIn"))
	in.Variant, in.Size = ui.VariantOutline, ui.SizeSM
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(th.Text(ui.TextSM, expandTabs(it.Text)).Muted().Wrapped().Layout),
		ui.VGap(2),
		layout.Rigid(func(gtx C) D { return layout.W.Layout(gtx, in.Layout) }),
	)
}
