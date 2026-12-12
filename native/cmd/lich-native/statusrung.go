package main

import (
	"image/color"
	"time"

	"gioui.org/font"
	"gioui.org/layout"

	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
	"github.com/lichdotdev/lich/native/ui/icons"
)

var (
	icRelayOut   = icons.Lucide("arrow-right")
	icRelayIn    = icons.Lucide("arrow-left")
	icCompacting = icons.Lucide("fold-vertical")
)

// statusWord is what the session is doing in a word or two, in its ink, and for
// how long when that is known; "" for a terminal no agent reported from.
func statusWord(th *ui.Theme, sv *sessionView) (word string, ink color.NRGBA, age time.Duration, aged bool) {
	switch {
	case sv.status == statusWaiting:
		return i18n.T("sidebar.sessionStatusRung.waitingOnYou"), th.ToneWait, sv.age, sv.aged
	case sv.status == statusCompacting:
		return i18n.T("sidebar.sessionStatusRung.compacting"), th.MutedForeground, sv.age, sv.aged
	case sv.status == statusBusy:
		return i18n.T("sidebar.sessionTooltip.working"), th.MutedForeground, sv.age, sv.aged
	case sv.unread:
		return i18n.T("sidebar.sessionTooltip.done"), th.TonePass, sv.idle, sv.idled
	case sv.Cut:
		return i18n.T("sidebar.sessionTooltip.cut"), th.MutedForeground, 0, false
	case sv.background:
		return i18n.T("sidebar.sessionTooltip.background"), th.MutedForeground, 0, false
	case sv.Kind == "shell" && sv.status == "":
		return "", th.MutedForeground, 0, false
	}
	return i18n.T("sidebar.sessionTooltip.idle"), th.MutedForeground, sv.idle, sv.idled
}

// statusRung is what the word leaves out: the session on the other end of an
// open request, or what a waiting session is blocked on. It reports false when
// there is neither.
func statusRung(th *ui.Theme, sv *sessionView) (layout.Widget, bool) {
	switch {
	case sv.relay.Direction != "":
		return relayRung(th, sv.relay), true
	case sv.status == statusWaiting && sv.reason != "":
		return para(th.Text(ui.TextXS, sv.reason).Muted()).Layout, true
	}
	return nil, false
}

func relayRung(th *ui.Theme, r sessionRelay) layout.Widget {
	ic := icRelayOut
	if r.Direction == relayIn {
		ic = icRelayIn
	}
	peer := th.Text(ui.TextXS, r.Peer).Weight(font.Medium)
	if r.Peer == "" {
		peer = th.Text(ui.TextXS, i18n.T("sidebar.sessionStatusRung.commandLine")).Muted().Italic()
	}
	return ui.IconLabel(ic, th.MutedForeground, peer).Layout
}
