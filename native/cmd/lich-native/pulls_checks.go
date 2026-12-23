package main

import (
	"image/color"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/unit"

	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
	"github.com/lichdotdev/lich/native/ui/icons"
)

// checkGroups are a pull request's checks by state, what asks for work first.
var checkGroups = []string{"failed", "pending", "passed"}

func checkGroupLabel(state string) string {
	switch state {
	case "failed":
		return i18n.T("pulls.pullsChecks.group.failed")
	case "pending":
		return i18n.T("pulls.pullsChecks.group.running")
	}
	return i18n.T("pulls.pullsChecks.group.passed")
}

// checkGlyph is a check's state, or a step's.
func checkGlyph(th *ui.Theme, state string) (*icons.Icon, color.NRGBA) {
	switch state {
	case "failed":
		return icPullX, th.Destructive
	case "pending":
		return icPullRunning, th.ToneWait
	}
	return icPullCheck, th.TonePass
}

// checksTab is the Checks tab: every check grouped by state, or the log of
// the one that was opened beside them.
func (v *pullView) checksTab(gtx C, th *ui.Theme, p *pullsScreen, d backend.PRDetail, act *pullsAction) D {
	for _, c := range d.CheckRuns {
		if clickableOf(v.checkClicks, c.Name+"\n"+c.URL).Clicked(gtx) {
			v.openCheck(c, act)
		}
	}
	if c, ok := v.log.check(d); ok {
		return v.logLayout(gtx, th, p, d, c, act)
	}
	return v.panelList(gtx, th, v.checkRows(gtx, th, d, false))
}

// openCheck shows a finished job's log here; any other check is read on the
// page it links to.
func (v *pullView) openCheck(c backend.CheckItem, act *pullsAction) {
	switch {
	case c.HasLog:
		v.log.show(c.URL)
	case c.URL != "":
		act.external = c.URL
	}
}

// checkRows is a heading and its lines for each state some check is in. beside
// the log a line is only the name and how long it took.
func (v *pullView) checkRows(gtx C, th *ui.Theme, d backend.PRDetail, beside bool) []layout.Widget {
	if len(d.CheckRuns) == 0 {
		return []layout.Widget{func(gtx C) D { return pullsNote(gtx, th, i18n.T("pulls.pullsChecks.none")) }}
	}
	now := gtx.Now
	var rows []layout.Widget
	for _, state := range checkGroups {
		heading, count := len(rows), 0
		rows = append(rows, nil)
		for _, c := range d.CheckRuns {
			if c.State != state {
				continue
			}
			count++
			click := clickableOf(v.checkClicks, c.Name+"\n"+c.URL)
			took := checkDuration(c.StartedAt, c.CompletedAt, now)
			rows = append(rows, func(gtx C) D { return checkRow(gtx, th, c, click, beside && c.URL == v.log.url, beside, took) })
		}
		if count == 0 {
			rows = rows[:heading]
			continue
		}
		top := ui.Space(3)
		if heading == 0 {
			top = ui.Space(1)
			if beside {
				top = ui.Space(2)
			}
		}
		rows[heading] = func(gtx C) D { return pullsHeading(gtx, th, checkGroupLabel(state), count, top) }
	}
	return rows
}

// checkTimeWidth is the column of how long a check took.
var checkTimeWidth = unit.Dp(64)

// checkRow is a check's line: its state, its name and description, whether
// the base requires it, and how long it took.
func checkRow(gtx C, th *ui.Theme, c backend.CheckItem, click *ui.Clickable, on, short bool, took string) D {
	return pullsLine(gtx, th, click, on, func(gtx C, th *ui.Theme) D {
		ic, fg := checkGlyph(th, c.State)
		title := th.Text(ui.TextXS, c.Name).Weight(font.Medium).Layout
		time := th.Text(ui.TextXS, took).Mono().In(th.Dim()).Layout
		lead := []layout.FlexChild{
			layout.Rigid(lineGlyph(th, ic, checkGroupLabel(c.State), fg)),
			layout.Rigid(layout.Spacer{Width: pullsLineGap}.Layout),
		}
		if short {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx, append(lead,
				layout.Flexed(1, ui.Spanning(th.Text(ui.TextXS, c.Name).In(th.Soft()).Layout)), ui.Gap(2), layout.Rigid(time))...)
		}
		required := ""
		if c.Required {
			required = i18n.T("pulls.pullsChecks.required")
		}
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx, append(lead,
			layout.Flexed(1, ui.Spanning(func(gtx C) D {
				if c.Description == "" {
					return title(gtx)
				}
				return lineText(gtx, naturalWidth(gtx, title), title, th.Text(ui.TextXS, c.Description).Muted().Layout)
			})),
			ui.Gap(2),
			layout.Rigid(th.Text(ui.TextXS, required).Muted().Layout),
			ui.FixedColumn(checkTimeWidth, ui.AlignEnd(time)),
		)...)
	})
}
