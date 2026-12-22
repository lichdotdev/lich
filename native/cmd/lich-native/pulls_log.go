package main

import (
	"cmp"
	"fmt"
	"image/color"
	"io"
	"slices"
	"strconv"
	"strings"
	"time"

	"gioui.org/font"
	"gioui.org/io/clipboard"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

// The log's columns: the checks at the sidebar's width, the log in what is
// left; an island narrower than logSplitWidth shows the log alone.
var (
	logSideWidth  = unit.Dp(240)
	logSplitWidth = unit.Dp(720)
	logFindWidth  = unit.Dp(220)
	logLineGap    = ui.Space(0.5)
)

// logErrorContext is how many lines of a failed step are shown over its first
// error when the log opens on it.
const logErrorContext = 8

// logAt is a line of a job's log: the step's index and the line's in it.
type logAt struct{ step, line int }

// logView is the log open beside the checks: the job at url, "" for none.
type logView struct {
	url  string
	side widget.List
	rows widget.List
	// open is which steps are unfolded, nil until the log arrived.
	open  []bool
	steps []*ui.Clickable

	back, backTop        ui.Clickable
	find, copy, external ui.IconActionState

	finding bool
	query   widget.Editor
	// matches is every line holding found, at the one last jumped to.
	found   string
	matches []logAt
	at      int
}

func (l *logView) show(url string) {
	if l.url == url {
		return
	}
	side := l.side
	*l = logView{url: url, side: side}
	l.rows.Axis, l.side.Axis = layout.Vertical, layout.Vertical
}

func (l *logView) close() { l.url = "" }

// check is the check whose log is open, ok false for none, or for one a new
// run has since replaced.
func (l *logView) check(d backend.PRDetail) (backend.CheckItem, bool) {
	if l.url == "" {
		return backend.CheckItem{}, false
	}
	i := slices.IndexFunc(d.CheckRuns, func(c backend.CheckItem) bool { return c.URL == l.url && c.HasLog })
	if i < 0 {
		l.close()
		return backend.CheckItem{}, false
	}
	return d.CheckRuns[i], true
}

// arrive opens the steps that failed, on the first error, once the log is
// read. A step with no name has no line to open it from.
func (l *logView) arrive(steps []api.JobStep) {
	if l.open != nil && len(l.open) == len(steps) {
		return
	}
	l.found, l.matches = "", nil
	l.open, l.steps = make([]bool, len(steps)), make([]*ui.Clickable, len(steps))
	first := -1
	for i, st := range steps {
		l.steps[i] = new(ui.Clickable)
		l.open[i] = st.State == "failed" || st.Name == ""
		if first < 0 && st.State == "failed" {
			first = i
		}
	}
	if first < 0 {
		return
	}
	line := slices.IndexFunc(steps[first].Lines, func(s string) bool { return strings.HasPrefix(s, logError) })
	if line <= logErrorContext {
		l.rows.ScrollTo(l.item(steps, logAt{first, -1}))
		return
	}
	l.rows.ScrollTo(l.item(steps, logAt{first, line - logErrorContext}))
}

// items is how many rows the open steps make; a line of -1 is the step's own.
func (l *logView) items(steps []api.JobStep) int {
	return l.item(steps, logAt{len(steps), -1})
}

// item is at's row.
func (l *logView) item(steps []api.JobStep, at logAt) int {
	n := 0
	for i := range at.step {
		n++
		if l.open[i] {
			n += len(steps[i].Lines)
		}
	}
	return n + at.line + 1
}

// locate is the step and line of row i, item's inverse.
func (l *logView) locate(steps []api.JobStep, i int) logAt {
	for s := range steps {
		if i == 0 {
			return logAt{s, -1}
		}
		i--
		if !l.open[s] {
			continue
		}
		if i < len(steps[s].Lines) {
			return logAt{s, i}
		}
		i -= len(steps[s].Lines)
	}
	return logAt{}
}

// search keeps matches in step with the field, jumping to the first one of a
// new text.
func (l *logView) search(steps []api.JobStep) {
	text := strings.ToLower(l.query.Text())
	if text == l.found {
		return
	}
	l.found, l.matches, l.at = text, nil, 0
	if text == "" {
		return
	}
	for s, st := range steps {
		for i, line := range st.Lines {
			if strings.Contains(strings.ToLower(line), text) {
				l.matches = append(l.matches, logAt{s, i})
			}
		}
	}
	l.jump(steps, 0)
}

// jump goes delta matches along, round at the ends, opening the step it lands
// in.
func (l *logView) jump(steps []api.JobStep, delta int) {
	if len(l.matches) == 0 {
		return
	}
	l.at = (l.at + delta + len(l.matches)) % len(l.matches)
	to := l.matches[l.at]
	l.open[to.step] = true
	l.rows.ScrollTo(max(l.item(steps, to)-logErrorContext, 0))
}

// logLayout is the checks beside the log of c.
func (v *pullView) logLayout(gtx C, th *ui.Theme, p *pullsScreen, d backend.PRDetail, c backend.CheckItem, act *pullsAction) D {
	l := &v.log
	if l.back.Clicked(gtx) || l.backTop.Clicked(gtx) {
		l.close()
		p.store.invalidate()
	}
	// Beside the checks, their column's own edge is the gap.
	left := unit.Dp(0)
	narrow := gtx.Constraints.Max.X < gtx.Dp(logSplitWidth)
	if narrow {
		left = pullsRowEdge
	}
	panel := func(gtx C) D {
		return layout.Inset{Left: left, Right: pullsRowEdge, Bottom: pullsRowEdge}.Layout(gtx, func(gtx C) D {
			return codeWell(gtx, th, func(gtx C, th *ui.Theme) D {
				return layout.UniformInset(ui.Space(2)).Layout(gtx, func(gtx C) D { return v.logPanel(gtx, th, p, c, act) })
			})
		})
	}
	if narrow {
		return panel(gtx)
	}
	rows := append([]layout.Widget{func(gtx C) D { return v.allChecks(gtx, th) }}, v.checkRows(gtx, th, d, true)...)
	return layout.Flex{}.Layout(gtx,
		ui.FixedColumn(logSideWidth+2*pullsRowEdge, func(gtx C) D {
			gtx.Constraints.Min.Y = gtx.Constraints.Max.Y
			list := th.ThinScrollArea(&l.side)
			return list.Layout(gtx, len(rows), func(gtx C, i int) D { return rows[i](gtx) })
		}),
		layout.Flexed(1, panel),
	)
}

// allChecks leads back to the whole list.
func (v *pullView) allChecks(gtx C, th *ui.Theme) D {
	return pullsLine(gtx, th, &v.log.back, false, func(gtx C, th *ui.Theme) D {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(inNodeColumn(func(gtx C) D { return icPullBack.Layout(gtx, ui.Space(3.5), th.MutedForeground) })),
			layout.Rigid(layout.Spacer{Width: pullsLineGap}.Layout),
			layout.Rigid(th.Text(ui.TextXS, i18n.T("pulls.pullsChecks.all")).Muted().Layout),
		)
	})
}

// logPanel is the log under what the job is.
func (v *pullView) logPanel(gtx C, th *ui.Theme, p *pullsScreen, c backend.CheckItem, act *pullsAction) D {
	l := &v.log
	read := p.store.jobLog(p.project.Path, c.URL)
	steps := read.val.Steps
	if read.err == "" && read.loaded {
		l.arrive(steps)
		l.search(steps)
	}
	if l.external.Click.Clicked(gtx) {
		act.external = c.URL
	}
	if l.copy.Click.Clicked(gtx) {
		gtx.Execute(clipboard.WriteCmd{Type: "application/text", Data: io.NopCloser(strings.NewReader(logText(steps)))})
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx C) D { return v.logHeader(gtx, th, p, c, steps) }),
		layout.Flexed(1, func(gtx C) D {
			switch {
			case read.err != "":
				note := i18n.T("pulls.pullsChecks.logFailed", i18n.Args{"error": read.err})
				return layout.Inset{Left: rowInset, Right: rowInset}.Layout(gtx, th.Text(ui.TextSM, note).Muted().Wrapped().Layout)
			case !read.loaded:
				return skeletonRows.Layout(gtx, func(gtx C, i int) D { return skeletonLine(gtx, th, skeletonTitles[i%len(skeletonTitles)]) })
			}
			return v.logRows(gtx, th, steps)
		}),
	)
}

// logHeader is the job's name, workflow and result, then the search, the copy
// of the whole log and its page.
func (v *pullView) logHeader(gtx C, th *ui.Theme, p *pullsScreen, c backend.CheckItem, steps []api.JobStep) D {
	l := &v.log
	if l.find.Click.Clicked(gtx) {
		l.finding = !l.finding
		l.query.SetText("")
		if l.finding {
			gtx.Execute(keyFocus(&l.query))
		}
	}
	title := th.Text(ui.TextXS, c.Name).Weight(font.SemiBold).Layout
	facts := []layout.Widget{th.Text(ui.TextXS, logResult(c, gtx.Now)).Muted().Layout}
	if c.Description != "" {
		facts = slices.Insert(facts, 0, th.Text(ui.TextXS, c.Description).Muted().Layout)
	}
	action := func(icon layout.Widget) layout.FlexChild {
		return layout.Rigid(func(gtx C) D { return layout.Inset{Left: ui.Space(1)}.Layout(gtx, icon) })
	}
	narrow := gtx.Constraints.Max.X < gtx.Dp(logSplitWidth-2*pullsRowEdge-logSideWidth)
	children := []layout.FlexChild{
		layout.Rigid(func(gtx C) D {
			if !narrow {
				return D{}
			}
			b := th.Button(&l.backTop, "")
			b.Icon, b.Variant, b.Size = icPullBack, ui.VariantGhost, ui.SizeIconXS
			return layout.Inset{Right: ui.Space(1)}.Layout(gtx, func(gtx C) D {
				return v.withTip(gtx, th, p, "allChecks", i18n.T("pulls.pullsChecks.all"), b.Layout)
			})
		}),
		layout.Flexed(1, ui.Spanning(func(gtx C) D { return lineText(gtx, naturalWidth(gtx, title), title, facts...) })),
		layout.Rigid(func(gtx C) D { return v.logFind(gtx, th, steps) }),
		action(th.IconAction(p.root, &l.find, icPullSearch, i18n.T("pulls.pullsChecks.search"), l.finding).Layout),
		action(th.IconAction(p.root, &l.copy, icMenuCopy, i18n.T("pulls.pullsChecks.copyLog"), false).Layout),
		action(th.IconAction(p.root, &l.external, icPullOut, i18n.T(forgeKey(v.forge, "pulls.pullsEmptyState.openOnGitHub", "pulls.pullsEmptyState.openOnGitLab")), false).Layout),
	}
	return layout.Inset{Left: rowInset, Right: rowInset, Bottom: ui.Space(1)}.Layout(gtx, func(gtx C) D {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx, children...)
	})
}

// logFind is the search's field and which match is shown. Enter goes to the
// next one, Shift+Enter to the one before and Escape closes it.
func (v *pullView) logFind(gtx C, th *ui.Theme, steps []api.JobStep) D {
	l := &v.log
	if !l.finding {
		return D{}
	}
	for {
		ev, ok := gtx.Event(
			key.Filter{Focus: &l.query, Name: key.NameReturn, Optional: key.ModShift},
			key.Filter{Focus: &l.query, Name: key.NameEscape},
		)
		if !ok {
			break
		}
		e, ok := ev.(key.Event)
		switch {
		case !ok || e.State != key.Press:
		case e.Name == key.NameEscape:
			l.finding = false
			l.query.SetText("")
			gtx.Execute(key.FocusCmd{})
		case e.Modifiers.Contain(key.ModShift):
			l.jump(steps, -1)
		default:
			l.jump(steps, 1)
		}
	}
	count := ""
	if l.found != "" {
		count = fmt.Sprintf("%d/%d", min(l.at+1, len(l.matches)), len(l.matches))
	}
	field := th.Input(&l.query, i18n.T("pulls.pullsChecks.search"))
	field.Width, field.Height, field.TextSize = logFindWidth, ui.Space(7), ui.TextXS
	return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(th.Text(ui.TextXS, count).Mono().Muted().Layout),
		ui.Gap(2),
		layout.Rigid(field.Layout),
	)
}

func (v *pullView) logRows(gtx C, th *ui.Theme, steps []api.JobStep) D {
	l := &v.log
	for i, click := range l.steps {
		if click.Clicked(gtx) && len(steps[i].Lines) > 0 {
			l.open[i] = !l.open[i]
		}
	}
	list := th.ScrollArea(&l.rows)
	list.AnchorStrategy = material.Overlay
	return list.Layout(gtx, l.items(steps), func(gtx C, i int) D {
		at := l.locate(steps, i)
		st := steps[at.step]
		switch {
		case at.line >= 0:
			return l.lineRow(gtx, th, st, at)
		case st.Name == "":
			return D{}
		}
		return stepRow(gtx, th, l.steps[at.step], st, l.open[at.step])
	})
}

// stepRow is a step's line, which folds what it printed.
func stepRow(gtx C, th *ui.Theme, click *ui.Clickable, st api.JobStep, open bool) D {
	return th.NavRow(gtx, click, open, pullsLineHeight, rowInset, func(gtx C, th *ui.Theme) D {
		ic, fg := checkGlyph(th, st.State)
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(inNodeColumn(func(gtx C) D {
				if len(st.Lines) == 0 {
					return D{}
				}
				return foldIcon(open).Layout(gtx, ui.Space(3.5), th.MutedForeground)
			})),
			layout.Rigid(layout.Spacer{Width: pullsLineGap}.Layout),
			layout.Rigid(func(gtx C) D { return pullState(gtx, th, ic, checkGroupLabel(st.State), fg) }),
			ui.Gap(2),
			layout.Flexed(1, ui.Spanning(th.Text(ui.TextXS, st.Name).Layout)),
			ui.Gap(2),
			layout.Rigid(th.Text(ui.TextXS, checkDuration(st.StartedAt, st.CompletedAt, gtx.Now)).Mono().In(th.Dim()).Layout),
		)
	})
}

// lineRow is a numbered line of a step, filled while the search found it.
func (l *logView) lineRow(gtx C, th *ui.Theme, st api.JobStep, at logAt) D {
	text, fg := logLine(th, st.Lines[at.line])
	number := strconv.Itoa(at.line + 1)
	digits := strings.Repeat("0", max(len(strconv.Itoa(len(st.Lines))), 3))
	var bg color.NRGBA
	if i, ok := slices.BinarySearchFunc(l.matches, at, func(a, b logAt) int {
		return cmp.Or(cmp.Compare(a.step, b.step), cmp.Compare(a.line, b.line))
	}); ok {
		bg = th.Over(ui.Alpha(th.ToneWait, 0.15))
		if i == l.at {
			bg = th.Over(ui.Alpha(th.ToneWait, 0.35))
		}
	}
	inset := layout.Inset{Left: rowInset, Right: rowInset}
	if at.line == 0 {
		inset.Top = ui.Space(2)
	}
	if at.line == len(st.Lines)-1 {
		inset.Bottom = ui.Space(2)
	}
	gtx.Constraints.Min.X = gtx.Constraints.Max.X
	return inset.Layout(gtx, func(gtx C) D {
		return layout.Background{}.Layout(gtx,
			func(gtx C) D { return ui.Fill(gtx, bg, 0) },
			func(gtx C) D {
				return layout.Inset{Top: logLineGap / 2, Bottom: logLineGap / 2}.Layout(gtx, func(gtx C) D {
					width := naturalWidth(gtx, th.Text(ui.TextXS, digits).Mono().Layout)
					return layout.Flex{}.Layout(gtx,
						ui.FixedColumn(gtx.Metric.PxToDp(width), ui.AlignEnd(th.Text(ui.TextXS, number).Mono().In(th.Faint()).Layout)),
						ui.Gap(4),
						layout.Flexed(1, th.Text(ui.TextXS, text).Mono().In(fg).Wrapped().Layout),
					)
				})
			})
	})
}

// The markers GitHub's runner leaves in a log.
const (
	logError   = "##[error]"
	logWarning = "##[warning]"
	logGroup   = "##[group]"
	logCommand = "[command]"
)

// logLine is a line as it is shown: the runner's marker as the color it
// stands for.
func logLine(th *ui.Theme, line string) (string, color.NRGBA) {
	line = strings.ReplaceAll(line, "\t", "    ")
	for _, m := range []struct {
		marker string
		fg     color.NRGBA
	}{{logError, th.Destructive}, {logWarning, th.ToneWait}, {logGroup, th.MutedForeground}, {logCommand, th.MutedForeground}} {
		if text, ok := strings.CutPrefix(line, m.marker); ok {
			return text, m.fg
		}
	}
	return line, th.Soft()
}

// logText is the whole log as text, the copy's.
func logText(steps []api.JobStep) string {
	var b strings.Builder
	for _, st := range steps {
		for _, line := range st.Lines {
			b.WriteString(line)
			b.WriteByte('\n')
		}
	}
	return b.String()
}

// logResult is how the job ended, how long it took and when.
func logResult(c backend.CheckItem, now time.Time) string {
	args := i18n.Args{"duration": checkDuration(c.StartedAt, c.CompletedAt, now), "ago": ""}
	if at, err := time.Parse(time.RFC3339, c.CompletedAt); err == nil {
		args["ago"] = agoLabel(at.Unix(), now)
	}
	if c.State == "failed" {
		return i18n.T("pulls.pullsChecks.failedIn", args)
	}
	return i18n.T("pulls.pullsChecks.passedIn", args)
}
