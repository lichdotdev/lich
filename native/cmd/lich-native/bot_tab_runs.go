package main

import (
	"cmp"
	"image/color"
	"strconv"
	"strings"
	"time"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
	"github.com/lichdotdev/lich/native/ui/markdown"
)

// runsShown is how many of today's runs the page opens on, so a bot that wakes
// all day does not push its routines out of sight.
const runsShown = 4

var (
	runRowHeight = ui.Space(7)
	runTimeWidth = ui.Space(11)
	// runNameLeft is where a run's name starts, and the report under it.
	runNameLeft = botRowPad + runTimeWidth + botDotSize + ui.Space(2)
)

// today is the runs that started since local midnight, newest first.
func (t *botTab) today(now time.Time) []api.RoutineRun {
	y, m, d := now.Date()
	midnight := time.Date(y, m, d, 0, 0, 0, 0, now.Location()).Unix()
	t.mu.Lock()
	defer t.mu.Unlock()
	var out []api.RoutineRun
	for _, r := range t.history {
		if r.Started >= midnight {
			out = append(out, r)
		}
	}
	return out
}

// countedRuns is how many of runs count against the daily limit: a skipped
// run never woke the bot.
func countedRuns(runs []api.RoutineRun) int {
	n := 0
	for _, r := range runs {
		if r.Outcome != api.RunSkipped {
			n++
		}
	}
	return n
}

// todayRows are the day's runs under their label, newest first: the first
// runsShown, down to the one unfolded, until the rest is asked for.
func (t *botTab) todayRows(th *ui.Theme, today []api.RoutineRun) []layout.Widget {
	meta := ""
	if used := countedRuns(today); used > 0 {
		meta = i18n.T("bots.tab.runs", i18n.Args{"count": used})
	}
	rows := []layout.Widget{botSection(th, i18n.T("bots.tab.today"), meta)}
	if len(today) == 0 {
		return append(rows, func(gtx C) D {
			return layout.Inset{Left: botRowPad, Right: botRowPad}.Layout(gtx, th.Text(ui.TextXS, i18n.T("bots.tab.noRuns")).Muted().Layout)
		})
	}
	shown := t.shownRuns(today)
	for _, run := range today[:shown] {
		rows = append(rows, func(gtx C) D { return t.runRow(gtx, th, run) })
	}
	if hidden := len(today) - shown; hidden > 0 {
		rows = append(rows, func(gtx C) D {
			if t.moreRuns.Clicked(gtx) {
				t.allRuns = true
				gtx.Execute(op.InvalidateCmd{})
			}
			more := i18n.T("bots.tab.moreRuns", i18n.Args{"count": hidden})
			return layout.Inset{Left: ui.Space(0.5)}.Layout(gtx, func(gtx C) D {
				return layout.W.Layout(gtx, func(gtx C) D { return th.GhostTextButton(gtx, &t.moreRuns, more, th.MutedForeground) })
			})
		})
	}
	return rows
}

// shownRuns is how many of today's rows are out.
func (t *botTab) shownRuns(today []api.RoutineRun) int {
	if t.allRuns {
		return len(today)
	}
	shown := min(runsShown, len(today))
	for i, run := range today {
		if run.ID == t.opened {
			shown = max(shown, i+1)
		}
	}
	return shown
}

// runRow is one run of today; a click grows it to all it said, on one ground.
func (t *botTab) runRow(gtx C, th *ui.Theme, run api.RoutineRun) D {
	if t.runs == nil {
		t.runs = map[int64]*ui.Clickable{}
	}
	click := t.runs[run.ID]
	if click == nil {
		click = &ui.Clickable{}
		t.runs[run.ID] = click
	}
	if click.Clicked(gtx) {
		if t.opened == run.ID {
			t.opened = 0
		} else {
			t.opened = run.ID
		}
	}
	open := t.opened == run.ID
	line := func(end string) layout.Widget {
		return func(gtx C) D {
			on := th
			if open {
				on = th.On(th.Card)
			}
			return on.NavRow(gtx, click, false, runRowHeight, botRowPad, func(gtx C, th *ui.Theme) D { return runLine(gtx, th, run, open, end) })
		}
	}
	if !open {
		return line("")(gtx)
	}

	beside, under := t.runFacts(run), ""
	if used := runNameLeft + botRowPad + ui.Space(2); textWidth(gtx, runName(th, run))+textWidth(gtx, th.Text(ui.TextXS, beside)) > gtx.Constraints.Max.X-gtx.Dp(used) {
		beside, under = "", beside
	}
	return layout.Background{}.Layout(gtx,
		func(gtx C) D { return ui.Fill(gtx, th.Card, ui.RadiusLG) },
		func(gtx C) D {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(line(beside)),
				layout.Rigid(func(gtx C) D { return t.runReport(gtx, th.On(th.Card), run, under) }),
			)
		})
}

// runLine is a run's row: its time, a dot when it wants the person, the
// routine, then the first line of what it said or, unfolded, facts.
func runLine(gtx C, th *ui.Theme, run api.RoutineRun, open bool, facts string) D {
	cells := []layout.FlexChild{
		ui.FixedColumn(runTimeWidth, th.Text(ui.TextXS, time.Unix(run.Started, 0).Format("15:04")).Muted().Mono().Layout),
		layout.Rigid(func(gtx C) D { return ui.Dot(gtx, runTone(th, run.Outcome), botDotSize) }),
		ui.Gap(2),
	}
	name := runName(th, run).Layout
	if open {
		cells = append(cells, layout.Flexed(1, name), ui.Gap(2), layout.Rigid(th.Text(ui.TextXS, facts).Muted().Layout))
	} else {
		cells = append(cells, layout.Rigid(name), ui.Gap(2), layout.Flexed(1, th.Text(ui.TextXS, runWords(run, markdown.FirstLine(run.Summary))).Muted().Truncated().Layout))
	}
	return layout.Flex{Alignment: layout.Middle}.Layout(gtx, cells...)
}

func runName(th *ui.Theme, run api.RoutineRun) ui.LabelStyle {
	return th.Text(ui.TextXS, run.RoutineName).Weight(font.Medium).Truncated()
}

// runReport is a run's whole final message under its name, after the facts its
// line had no room for and how it ended, and the way to the session it ran in
// while that one is still there.
func (t *botTab) runReport(gtx C, th *ui.Theme, run api.RoutineRun, facts string) D {
	chat := cmp.Or(run.Chat, run.SessionID)
	sv, there := t.session(chat)
	if t.openRun.Clicked(gtx) && there {
		t.open(sv.projectID, chat)
	}
	var parts []layout.Widget
	if facts != "" {
		parts = append(parts, th.Text(ui.TextXS, facts).Muted().Wrapped().Layout)
	}
	body := strings.TrimSpace(run.Summary)
	if ended := runEnded(run.Outcome); ended != "" || body == "" {
		parts = append(parts, th.Text(ui.TextXS, cmp.Or(ended, runWords(run, ""))).Muted().Layout)
	}
	if body != "" {
		parts = append(parts, func(gtx C) D {
			// The renderer sets prose at markdown.BodySize; the tab reads at TextXS.
			gtx.Metric.PxPerSp *= float32(ui.TextXS) / float32(markdown.BodySize)
			return t.md.Layout(gtx, th, strconv.FormatInt(run.ID, 10), body, t.link)
		})
	}
	if there {
		b := th.Button(&t.openRun, i18n.T("bots.tab.openInChat"))
		b.Variant, b.Size = ui.VariantSecondary, ui.SizeXS
		parts = append(parts, func(gtx C) D {
			return layout.Inset{Top: ui.Space(1)}.Layout(gtx, func(gtx C) D { return layout.W.Layout(gtx, b.Layout) })
		})
	}
	return layout.Inset{Left: runNameLeft, Right: botRowPad, Top: ui.Space(0.5), Bottom: ui.Space(2)}.Layout(gtx, ui.Stack(1.5, parts...))
}

// runFacts is what a run ran on and for how long; a model or effort it took
// from the provider's default is left out.
func (t *botTab) runFacts(run api.RoutineRun) string {
	var facts []string
	kind := cmp.Or(t.kindOf(run.Chat), t.kindOf(run.SessionID))
	if run.Model != "" {
		facts = append(facts, chatPrefLabel(t.providers.chatChoices(kind, api.OptionModel), run.Model, ""))
	}
	if run.Effort != "" {
		facts = append(facts, chatPrefLabel(t.providers.chatChoices(kind, api.OptionEffort), run.Effort, ""))
	}
	if run.Ended > run.Started {
		facts = append(facts, chatElapsed(time.Duration(run.Ended-run.Started)*time.Second))
	}
	return strings.Join(facts, " · ")
}

// runTone is a run's dot: news, a failure or a wait, clear for a run that
// wants nothing.
func runTone(th *ui.Theme, outcome string) color.NRGBA {
	switch outcome {
	case api.RunReported:
		return th.Primary
	case api.RunFailed:
		return th.Destructive
	case api.RunWaiting:
		return th.ToneWait
	}
	return color.NRGBA{}
}

// runEnded is how a run stands when its words alone would not say it, "" for
// one that ended well.
func runEnded(outcome string) string {
	switch outcome {
	case api.RunRunning:
		return i18n.T("bots.tab.working")
	case api.RunFailed:
		return i18n.T("bots.outcome.failed")
	case api.RunSkipped:
		return i18n.T("bots.outcome.skipped")
	case api.RunWaiting:
		return i18n.T("bots.outcome.waiting")
	case api.RunStopped:
		return i18n.T("bots.outcome.stopped")
	}
	return ""
}

// runWords is what a run said on one line, led by how it stands.
func runWords(run api.RoutineRun, said string) string {
	ended := runEnded(run.Outcome)
	switch {
	case ended != "" && said != "":
		return ended + " · " + said
	case ended != "" || said != "":
		return ended + said
	case run.Outcome == api.RunQuiet:
		return i18n.T("bots.outcome.quiet")
	}
	return i18n.T("bots.tab.noReport")
}
