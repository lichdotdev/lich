package main

import (
	"cmp"
	"image/color"
	"strings"
	"time"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

// runsShown is how many of today's runs the page opens on, so a bot that wakes
// all day does not push its routines out of sight.
const runsShown = 4

var (
	runRowHeight = ui.Space(7)
	runTimeWidth = ui.Space(11)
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
	line := func(gtx C) D {
		return th.NavRow(gtx, click, open, runRowHeight, botRowPad, func(gtx C, th *ui.Theme) D { return t.runLine(gtx, th, run, open) })
	}
	if !open {
		return line(gtx)
	}
	return layout.Background{}.Layout(gtx,
		func(gtx C) D { return ui.Fill(gtx, th.Accent, ui.RadiusMD) },
		func(gtx C) D {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(line),
				layout.Rigid(func(gtx C) D { return t.runReport(gtx, th.On(th.Accent), run) }),
			)
		})
}

// runLine is a run's row: its time, a dot when it wants the person, the
// routine, then the first line of what it said or, unfolded, what it ran on.
func (t *botTab) runLine(gtx C, th *ui.Theme, run api.RoutineRun, open bool) D {
	cells := []layout.FlexChild{
		ui.FixedColumn(runTimeWidth, th.Text(ui.TextXS, time.Unix(run.Started, 0).Format("15:04")).Muted().Mono().Layout),
		layout.Rigid(func(gtx C) D { return ui.Dot(gtx, runTone(th, run.Outcome), botDotSize) }),
		ui.Gap(2),
	}
	name := th.Text(ui.TextXS, run.RoutineName).Weight(font.Medium).Truncated().Layout
	if open {
		cells = append(cells, layout.Flexed(1, name), ui.Gap(2), layout.Rigid(th.Text(ui.TextXS, t.runFacts(run)).Muted().Layout))
	} else {
		cells = append(cells, layout.Rigid(name), ui.Gap(2), layout.Flexed(1, th.Text(ui.TextXS, runWords(run, firstLine(run.Summary))).Muted().Truncated().Layout))
	}
	return layout.Flex{Alignment: layout.Middle}.Layout(gtx, cells...)
}

// runReport is a run's whole final message under its name, and the way to the
// session it ran in while that one is still there.
func (t *botTab) runReport(gtx C, th *ui.Theme, run api.RoutineRun) D {
	chat := cmp.Or(run.Chat, run.SessionID)
	sv, there := t.session(chat)
	if t.openRun.Clicked(gtx) && there {
		t.open(sv.projectID, chat)
	}
	cells := []layout.FlexChild{layout.Rigid(th.Text(ui.TextXS, runWords(run, strings.TrimSpace(run.Summary))).Wrapped().Layout)}
	if there {
		b := th.Button(&t.openRun, i18n.T("bots.tab.openInChat"))
		b.Variant, b.Size = ui.VariantOutline, ui.SizeXS
		cells = append(cells, ui.VGap(2.5), layout.Rigid(func(gtx C) D {
			gtx.Constraints.Min.X = 0
			return b.Layout(gtx)
		}))
	}
	under := botRowPad + runTimeWidth + botDotSize + ui.Space(2)
	return layout.Inset{Left: under, Right: botRowPad, Top: ui.Space(0.5), Bottom: ui.Space(2.5)}.Layout(gtx, func(gtx C) D {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, cells...)
	})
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

// runWords is what a run said, led by how it ended when that is not plain from
// the words themselves.
func runWords(run api.RoutineRun, said string) string {
	ended := ""
	switch run.Outcome {
	case api.RunFailed:
		ended = i18n.T("bots.outcome.failed")
	case api.RunSkipped:
		ended = i18n.T("bots.outcome.skipped")
	case api.RunWaiting:
		ended = i18n.T("bots.outcome.waiting")
	case api.RunStopped:
		ended = i18n.T("bots.outcome.stopped")
	case api.RunQuiet:
		return cmp.Or(said, i18n.T("bots.outcome.quiet"))
	default:
		return cmp.Or(said, i18n.T("bots.tab.noReport"))
	}
	if said == "" {
		return ended
	}
	return ended + " · " + said
}
