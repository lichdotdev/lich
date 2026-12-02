package main

import (
	"gioui.org/layout"

	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

// providerInstall is how a provider the scope's machine lacks gets there: the
// install's line, and its Install or Retry button. ok is false for one that is
// installed, or that lich has no install for on that machine's OS, which keeps
// its docs link.
func (s *settingsScreen) providerInstall(gtx C, th *ui.Theme, p providerInfo) (line, button layout.Widget, ok bool) {
	if p.installed || !p.installable || s.installs == nil {
		return nil, nil, false
	}
	st := s.providers.state(p.id)
	server := s.shownServer
	if st.install.Clicked(gtx) {
		s.install(s.machine(), p.id)
	}
	step := s.installs.of(server, p.id)
	text := th.Text(ui.TextXS, i18n.T("settings.providerToggleRow.notFound")).Muted()
	switch {
	case step.running:
		text = th.Text(ui.TextXS, i18n.T("settings.providerInstall.installing", i18n.Args{"percent": int(step.progress * 100)})).Muted()
	case step.failure != "":
		text = th.Text(ui.TextXS, step.failure).In(th.Destructive)
	}
	b := th.Button(&st.install, i18n.T("settings.providerInstall.install"))
	b.Variant, b.Size, b.Busy = ui.VariantSecondary, ui.SizeSM, step.running
	b.Disabled = !step.running && s.installs.running(server)
	if step.failure != "" && !step.running {
		b.Text = i18n.T("settings.providerInstall.retry")
	}
	tip := i18n.T("settings.providerInstall.tip")
	if server != "" {
		tip = i18n.T("settings.providerInstall.tipOn", i18n.Args{"server": s.serverName(server)})
	}
	return text.Layout, func(gtx C) D { return th.Tooltip(s.root, &st.installTip, tip).Layout(gtx, b.Layout) }, true
}
