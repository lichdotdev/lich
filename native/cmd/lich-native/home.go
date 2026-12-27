package main

import (
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
	"github.com/lichdotdev/lich/native/ui/icons"
)

var icSquareTerminal = icons.Lucide("square-terminal")

// noBotsView is the stage of a Bots list with nothing in it.
func noBotsView(gtx C, th *ui.Theme, open *ui.Clickable) D {
	button := th.Button(open, i18n.T("bots.newBot.title"))
	button.Variant = ui.VariantSecondary
	state := th.EmptyState(icBot, i18n.T("bots.empty.title"), i18n.T("bots.empty.description"), button.Layout)
	state.MaxLines = 0
	return state.Layout(gtx)
}
