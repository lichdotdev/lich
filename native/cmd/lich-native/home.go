package main

import (
	"gioui.org/layout"

	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
	"github.com/lichdotdev/lich/native/ui/icons"
)

// homeView is the empty screen of Home: the folder glyph, the title, one line
// of copy, and the button to the directory picker. th is on the island it
// fills.
func homeView(gtx C, th *ui.Theme, open *ui.Clickable) D {
	button := th.Button(open, i18n.T("shell.home.openProject"))
	button.Icon, button.Variant = icFolderOpen, ui.VariantSecondary
	return th.EmptyState(icFolderOpen, i18n.T("shell.home.title"), i18n.T("shell.home.description"), button.Layout).Layout(gtx)
}

var icSquareTerminal = icons.Lucide("square-terminal")

// emptySessionsView is the empty screen over a project with no session open.
// noAgent is a project whose new session would be a shell, so the button says
// what it will spawn. th is on the island it fills.
// allInLayoutView is the stage of a project whose every session is a pane of
// a layout: where they are, and the way to a session of its own.
func allInLayoutView(gtx C, th *ui.Theme, open *ui.Clickable, spot func(C, string, layout.Widget) D) D {
	button := th.Button(open, i18n.T("shell.emptySessions.newSession"))
	button.Icon, button.Variant = icPlus, ui.VariantSecondary
	return th.EmptyState(icSquareTerminal, i18n.T("shell.emptySessions.allInLayoutTitle"), i18n.T("shell.emptySessions.allInLayout"), func(gtx C) D { return spot(gtx, tourNewEmpty, button.Layout) }).Layout(gtx)
}

// noAgentOnView is the empty stage of a project on a server with no provider
// installed: the way to Settings › Providers in that server's scope.
func noAgentOnView(gtx C, th *ui.Theme, install *ui.Clickable, server string) D {
	button := th.Button(install, i18n.T("shell.emptySessions.installAgentOn", i18n.Args{"server": server}))
	button.Variant = ui.VariantSecondary
	title := i18n.T("shell.emptySessions.noAgentOnTitle", i18n.Args{"server": server})
	description := i18n.T("shell.emptySessions.noAgentOn", i18n.Args{"server": server})
	return th.EmptyState(icSquareTerminal, title, description, button.Layout).Layout(gtx)
}

func emptySessionsView(gtx C, th *ui.Theme, open *ui.Clickable, noAgent bool, spot func(C, string, layout.Widget) D) D {
	description, text, icon := i18n.T("shell.emptySessions.description"), i18n.T("shell.emptySessions.newSession"), icPlus
	if noAgent {
		description, text, icon = i18n.T("shell.emptySessions.noAgent"), i18n.T("shell.emptySessions.newTerminal"), icSquareTerminal
	}
	button := th.Button(open, text)
	button.Icon, button.Variant = icon, ui.VariantSecondary
	return th.EmptyState(icSquareTerminal, i18n.T("shell.emptySessions.title"), description, func(gtx C) D { return spot(gtx, tourNewEmpty, button.Layout) }).Layout(gtx)
}

// noBotsView is the stage of a Bots list with nothing in it.
func noBotsView(gtx C, th *ui.Theme, open *ui.Clickable) D {
	button := th.Button(open, i18n.T("bots.newBot.title"))
	button.Variant = ui.VariantSecondary
	state := th.EmptyState(icBot, i18n.T("bots.empty.title"), i18n.T("bots.empty.description"), button.Layout)
	state.MaxLines = 2
	return state.Layout(gtx)
}
