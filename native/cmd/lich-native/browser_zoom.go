package main

import (
	"fmt"
	"math"
	"runtime"
	"slices"

	"gioui.org/layout"
	"gioui.org/unit"

	"github.com/lichdotdev/lich/api"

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

// browserMenu is the ⋯ button and its panel: the page's zoom and DevTools, and
// in a narrow pane what the bar has no room for.
func (u *window) browserMenu(gtx C, p *browserPaneUI, session string, tabs []api.BrowserTab) D {
	th := u.theme.On(u.theme.Sidebar)
	z := &p.menu
	if z.button.Click.Clicked(gtx) {
		z.panel.OpenFromKeys()
	}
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
		return u.browserMenuPanel(gtx, th, p, session, tabs)
	})
	pop.AlignEnd = true
	lit := z.panel.Opened() || p.menuFlashed(gtx, tabs)
	return pop.Layout(gtx, func(gtx C) D {
		return u.chromeButton(gtx, &z.button, icBrowserMore, i18n.T("layouts.browser.more"), th.MutedForeground, lit)
	})
}

// menuFlashed is whether the agent's cursor lit something the bar keeps in ⋯.
func (p *browserPaneUI) menuFlashed(gtx C, tabs []api.BrowserTab) bool {
	if p.band == bandFull {
		return false
	}
	if p.flashing(gtx, "back") || p.flashing(gtx, "forward") || p.flashing(gtx, "reload") {
		return true
	}
	return p.band == bandMenu && (p.tabFlash(gtx, "new") ||
		slices.ContainsFunc(tabs, func(t api.BrowserTab) bool { return !t.Front && p.tabFlashed(gtx, t.ID) }))
}

// browserMenuPanel is the menu. Under the bar's widest band navigation comes
// first; in the narrowest the other pages come before it and the pane's
// controls last.
func (u *window) browserMenuPanel(gtx C, th *ui.Theme, p *browserPaneUI, session string, tabs []api.BrowserTab) D {
	if p.menu.devtools.Clicked(gtx) {
		p.menu.panel.Close()
		u.openDevTools(session)
	}
	var rows []layout.FlexChild
	if p.band == bandMenu {
		rows = u.menuPageRows(th, p, tabs)
	}
	if p.band != bandFull {
		rows = append(rows,
			menuItem(th, &p.back.Click, i18n.T("layouts.browser.back")),
			menuItem(th, &p.forward.Click, i18n.T("layouts.browser.forward")),
			menuItem(th, &p.reload.Click, i18n.T("layouts.browser.reload")),
			menuSeparator(th),
		)
	}
	rows = append(rows, u.menuZoomRows(th, p)...)
	if p.band == bandMenu {
		rows = append(rows,
			menuSeparator(th),
			menuItem(th, &p.zoom.Click, i18n.T("layouts.pane.zoom")),
			menuItem(th, &p.minimize.Click, i18n.T("sidebar.browserRow.minimize")),
			menuItem(th, &p.close.Click, i18n.T("layouts.browser.close")),
		)
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
}

// menuPageRows are the narrowest bar's pages: every one behind the front, then
// a new one.
func (u *window) menuPageRows(th *ui.Theme, p *browserPaneUI, tabs []api.BrowserTab) []layout.FlexChild {
	behind := slices.DeleteFunc(slices.Clone(tabs), func(t api.BrowserTab) bool { return t.Front })
	rows := u.pageRows(th, p, behind)
	if len(rows) > 0 {
		rows = append(rows, menuSeparator(th))
	}
	return append(rows, menuItem(th, &p.tabs.newTab.Click, i18n.T("layouts.browser.newTab")), menuSeparator(th))
}

// menuZoomRows are the Zoom row with out, the reading and in, Reset to 100%
// with its chord, then Open DevTools.
func (u *window) menuZoomRows(th *ui.Theme, p *browserPaneUI) []layout.FlexChild {
	z := &p.menu
	isMac := runtime.GOOS == "darwin"
	resetRow := func(gtx C) D {
		return browserMenuRow(gtx, th, &z.reset, func(gtx C, th *ui.Theme) D {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Flexed(1, th.Text(ui.TextSM, i18n.T("layouts.browser.zoomReset")).Layout),
				ui.Gap(2),
				layout.Rigid(th.KeyCap(zoomChord("0", isMac)).Layout),
			)
		})
	}
	return []layout.FlexChild{
		layout.Rigid(func(gtx C) D { return u.menuZoomRow(gtx, th, z, isMac) }),
		ui.VGap(0.5),
		layout.Rigid(resetRow),
		menuItem(th, &z.devtools, i18n.T("layouts.browser.openDevTools")),
	}
}

func (u *window) menuZoomRow(gtx C, th *ui.Theme, z *browserMenuState, isMac bool) D {
	step := func(click *ui.Clickable, tip *ui.Tooltip, ic *icons.Icon, label, key string, disabled bool) layout.Widget {
		b := th.Button(click, "")
		b.Icon, b.Variant, b.Size, b.Disabled = ic, ui.VariantGhost, ui.SizeIconXS, disabled
		return func(gtx C) D {
			return th.Tooltip(&u.root, tip, label+" · "+zoomChord(key, isMac)).Layout(gtx, b.Layout)
		}
	}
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

// menuItem is a menu row that says label.
func menuItem(th *ui.Theme, click *ui.Clickable, label string) layout.FlexChild {
	return layout.Rigid(func(gtx C) D {
		return browserMenuRow(gtx, th, click, func(gtx C, th *ui.Theme) D { return th.Text(ui.TextSM, label).Layout(gtx) })
	})
}

// menuSeparator is the line between a menu's groups, 4 clear of each.
func menuSeparator(th *ui.Theme) layout.FlexChild {
	return layout.Rigid(func(gtx C) D {
		return layout.Inset{Top: ui.Space(1), Bottom: ui.Space(1)}.Layout(gtx, th.Separator)
	})
}

// browserMenuRow is one of the menu's clickable rows.
func browserMenuRow(gtx C, th *ui.Theme, click *ui.Clickable, content func(C, *ui.Theme) D) D {
	return click.Layout(gtx, func(gtx C) D {
		bg := th.Surface
		if click.Hovered() || click.Focused(gtx) {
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
