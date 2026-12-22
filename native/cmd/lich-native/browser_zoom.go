package main

import (
	"fmt"
	"math"
	"runtime"

	"gioui.org/layout"
	"gioui.org/unit"

	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
	"github.com/lichdotdev/lich/native/ui/icons"
)

var icBrowserMore = icons.Lucide("ellipsis")

// browserMenuWidth fits the Zoom row and the longest reset label beside its chord.
const browserMenuWidth = unit.Dp(224)

// browserMenuRowHeight is a menu's row, ui.Menu's.
const browserMenuRowHeight = unit.Dp(26)

// zoomValueMinWidth keeps the reading as wide as "200%", so stepping never
// shifts the buttons around it.
var zoomValueMinWidth = ui.Space(10)

// browserMenuState is the bar's ⋯: the button, its panel and the panel's rows.
type browserMenuState struct {
	button                   ui.IconActionState
	panel                    ui.DropdownPanelState
	out, in, reset, devtools ui.Clickable
	outTip, inTip            ui.Tooltip
}

// browserMenu is the ⋯ button and its panel: the page's zoom and DevTools.
func (u *window) browserMenu(gtx C, p *browserPaneUI, session string) D {
	th := u.theme.On(u.theme.Sidebar)
	z := &p.menu
	if z.out.Clicked(gtx) {
		u.setBrowserZoom(clampZoom(u.browserZoom - zoomStep))
	}
	if z.in.Clicked(gtx) {
		u.setBrowserZoom(clampZoom(u.browserZoom + zoomStep))
	}
	if z.reset.Clicked(gtx) {
		u.setBrowserZoom(defaultZoom)
	}
	pop := u.theme.DropdownPanel(&u.root, &z.panel, browserMenuWidth, func(gtx C, th *ui.Theme) D {
		return u.browserMenuPanel(gtx, th, p, session)
	})
	pop.AlignEnd = true
	return pop.Layout(gtx, func(gtx C) D {
		return u.chromeButton(gtx, &z.button, icBrowserMore, i18n.T("layouts.browser.more"), th.MutedForeground, z.panel.Opened())
	})
}

// browserMenuPanel is the menu: the Zoom row with out, the reading and in,
// Reset to 100% with its chord, then Open DevTools.
func (u *window) browserMenuPanel(gtx C, th *ui.Theme, p *browserPaneUI, session string) D {
	z := &p.menu
	if z.devtools.Clicked(gtx) {
		z.panel.Close()
		u.openDevTools(session)
	}
	isMac := runtime.GOOS == "darwin"
	step := func(click *ui.Clickable, tip *ui.Tooltip, ic *icons.Icon, label, key string, disabled bool) layout.Widget {
		b := th.Button(click, "")
		b.Icon, b.Variant, b.Size, b.Disabled = ic, ui.VariantGhost, ui.SizeIconXS, disabled
		return func(gtx C) D {
			return th.Tooltip(&u.root, tip, label+" · "+zoomChord(key, isMac)).Layout(gtx, b.Layout)
		}
	}
	zoomRow := func(gtx C) D {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		return layout.Inset{Left: ui.Space(2), Top: ui.Space(0.5), Bottom: ui.Space(0.5)}.Layout(gtx, func(gtx C) D {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Flexed(1, th.Text(ui.TextSM, i18n.T("settings.appearanceSettings.zoomTitle")).Layout),
				layout.Rigid(step(&z.out, &z.outTip, icMinus, i18n.T("settings.appearanceSettings.zoomOut"), "-", u.browserZoom <= zoomMin)),
				layout.Rigid(func(gtx C) D {
					gtx.Constraints.Min.X = gtx.Dp(zoomValueMinWidth)
					return layout.Center.Layout(gtx, th.Text(ui.TextSM, zoomDisplay(u.browserZoom)).Layout)
				}),
				layout.Rigid(step(&z.in, &z.inTip, icPlus, i18n.T("settings.appearanceSettings.zoomIn"), "=", u.browserZoom >= zoomMax)),
			)
		})
	}
	resetRow := func(gtx C) D {
		return browserMenuRow(gtx, th, &z.reset, func(gtx C, th *ui.Theme) D {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Flexed(1, th.Text(ui.TextSM, i18n.T("layouts.browser.zoomReset")).Layout),
				ui.Gap(2),
				layout.Rigid(th.KeyCap(zoomChord("0", isMac)).Layout),
			)
		})
	}
	devRow := func(gtx C) D {
		return browserMenuRow(gtx, th, &z.devtools, func(gtx C, th *ui.Theme) D {
			return th.Text(ui.TextSM, i18n.T("layouts.browser.openDevTools")).Layout(gtx)
		})
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(zoomRow),
		ui.VGap(0.5),
		layout.Rigid(resetRow),
		layout.Rigid(devRow),
	)
}

// browserMenuRow is one of the menu's clickable rows.
func browserMenuRow(gtx C, th *ui.Theme, click *ui.Clickable, content func(C, *ui.Theme) D) D {
	return click.Layout(gtx, func(gtx C) D {
		bg := th.Surface
		if click.Hovered() {
			bg = th.Accent
		}
		return layout.Background{}.Layout(gtx,
			func(gtx C) D { return ui.Fill(gtx, bg, ui.RadiusMD) },
			func(gtx C) D {
				gtx.Constraints.Min.Y = gtx.Dp(browserMenuRowHeight)
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
				return layout.W.Layout(gtx, func(gtx C) D {
					return layout.Inset{Left: ui.Space(2), Right: ui.Space(2)}.Layout(gtx, func(gtx C) D { return content(gtx, th.On(bg)) })
				})
			},
		)
	})
}

func zoomDisplay(zoom float64) string { return fmt.Sprintf("%d%%", int(math.Round(zoom*100))) }

// zoomChord spells the pageZoomChord that key makes.
func zoomChord(key string, isMac bool) string {
	return formatCombo(combo{Mod: true, Key: key}, isMac)
}
