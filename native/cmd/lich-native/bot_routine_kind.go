package main

import (
	"strconv"

	"gioui.org/font"
	"gioui.org/layout"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
	"github.com/lichdotdev/lich/native/ui/icons"
)

var (
	icRoutineBack = icons.Lucide("chevron-left")
	icRoutineMore = icons.Lucide("chevron-right")
	icRoutineLess = icons.Lucide("chevron-down")
)

// routineKind is one entry of the form's "what wakes the bot" list.
type routineKind struct {
	mode string
	icon *icons.Icon
}

// routineKinds is that list: events first, then the schedules.
var routineKinds = []routineKind{
	{api.EventPROpened, icons.Lucide("git-pull-request")},
	{api.EventReviewRequested, icons.Lucide("eye")},
	{api.EventChecksFailed, icons.Lucide("circle-x")},
	{api.EventPRComment, icons.Lucide("message-square")},
	{api.EventMyPRReviewed, icons.Lucide("check-check")},
	{api.EventPRMerged, icons.Lucide("git-merge")},
	{api.EventIssueOpened, icons.Lucide("circle-dot")},
	{api.EventRunFinished, icons.Lucide("circle-play")},
	{routineEvery, icRoutine},
	{routineAt, icRoutineAt},
}

// routineKindRowH is a kind's row: its title over its detail, the mockup's 48dp.
var routineKindRowH = ui.Space(12)

func routineGlyph(r api.Routine) *icons.Icon {
	return kindIcon(routineMode(r))
}

func kindIcon(mode string) *icons.Icon {
	for _, k := range routineKinds {
		if k.mode == mode {
			return k.icon
		}
	}
	return icRoutine
}

func eventTitle(event string) string { return i18n.T("bots.kind." + event + ".title") }

// pick opens the fields of mode, with what a new routine of it suggests.
func (f *routineForm) pick(mode string) {
	f.mode = mode
	if f.editing != "" {
		return
	}
	switch mode {
	case routineEvery:
		f.value.SetText("30m")
	case routineAt:
		f.value.SetText("09:00")
	default:
		f.value.SetText(strconv.Itoa(api.EventEveryDefault))
	}
}

func (f *routineForm) kindList(gtx C, th *ui.Theme) D {
	rows := []layout.Widget{
		func(gtx C) D { return sectionHeader(gtx, th, i18n.T("bots.tab.newRoutine"), "") },
		th.Text(ui.TextXS, i18n.T("bots.kind.events")).Muted().Layout,
	}
	for _, k := range routineKinds {
		if k.mode == routineEvery {
			rows = append(rows, layout.Spacer{Height: ui.Space(2)}.Layout, th.Text(ui.TextXS, i18n.T("bots.kind.schedules")).Muted().Layout)
		}
		rows = append(rows, f.kindRow(th, k))
	}
	cancel := th.Button(&f.cancel, i18n.T("common.action.cancel"))
	cancel.Variant, cancel.Size = ui.VariantGhost, ui.SizeSM
	rows = append(rows, func(gtx C) D {
		return layout.Flex{}.Layout(gtx, layout.Flexed(1, layout.Spacer{}.Layout), layout.Rigid(cancel.Layout))
	})
	return ui.Stack(1, rows...)(gtx)
}

func (f *routineForm) kindRow(th *ui.Theme, k routineKind) layout.Widget {
	return func(gtx C) D {
		return th.NavRow(gtx, clickable(f.kinds, k.mode), false, routineKindRowH, ui.Space(2.5), func(gtx C, th *ui.Theme) D {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(iconGlyph(k.icon, th.MutedForeground)),
				ui.Gap(2.5),
				layout.Flexed(1, func(gtx C) D {
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
						layout.Rigid(th.Text(ui.TextSM, i18n.T("bots.kind."+k.mode+".title")).Weight(font.Medium).Truncated().Layout),
						layout.Rigid(th.Text(ui.TextXS, i18n.T("bots.kind."+k.mode+".detail")).Muted().Truncated().Layout),
					)
				}),
			)
		})
	}
}

// formHead is the kind's icon and title, behind a back chevron while the
// routine is new and the kind can still change.
func (f *routineForm) formHead(th *ui.Theme) layout.Widget {
	return func(gtx C) D {
		var back layout.FlexChild = ui.Gap(0)
		if f.editing == "" {
			b := th.Button(&f.back, "")
			b.Icon, b.Variant, b.Size = icRoutineBack, ui.VariantGhost, ui.SizeIconXS
			back = layout.Rigid(b.Layout)
		}
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			back, ui.Gap(2),
			layout.Rigid(iconGlyph(kindIcon(f.mode), th.MutedForeground)), ui.Gap(2),
			layout.Rigid(th.Text(ui.TextSM, i18n.T("bots.kind."+f.mode+".title")).Weight(font.Medium).Layout),
		)
	}
}

// eventForm is an event's fields: what the bot does with it, which ones, and
// how often lich looks.
func (f *routineForm) eventForm(gtx C, th *ui.Theme, sessionID string) D {
	_, ok := f.routine(sessionID)
	area := th.Textarea(&f.prompt, i18n.T("bots.kind.promptPlaceholder"))
	area.MaxHeight = schedulePromptH
	only := i18n.T("bots.kind.onlyPRs")
	base, label := "bots.kind.base", "bots.kind.label"
	filters := func(gtx C) D {
		return layout.Flex{}.Layout(gtx,
			layout.Flexed(1, smallInput(th, &f.base, i18n.T(base), 0)), ui.Gap(2),
			layout.Flexed(1, smallInput(th, &f.label, i18n.T(label), 0)))
	}
	switch f.mode {
	case api.EventIssueOpened:
		only, filters = i18n.T("bots.kind.onlyIssues"), smallInput(th, &f.label, i18n.T(label), 0)
	case api.EventRunFinished:
		only, base, label = i18n.T("bots.kind.onlyRuns"), "bots.kind.branch", "bots.kind.workflow"
	}
	rows := []layout.Widget{
		f.formHead(th),
		formField(th, i18n.T("bots.kind.doesWithIt"), area.Layout),
		formField(th, only, filters),
	}
	if f.mode != api.EventIssueOpened && f.mode != api.EventRunFinished {
		rows = append(rows, func(gtx C) D {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(th.Checkbox(&f.skipDrafts).Layout), ui.Gap(2),
				layout.Rigid(th.Text(ui.TextSM, i18n.T("bots.kind.skipDrafts")).Layout))
		})
	}
	rows = append(rows,
		formField(th, i18n.T("bots.kind.lookEvery"), func(gtx C) D {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(smallInput(th, &f.value, strconv.Itoa(api.EventEveryDefault), routineFieldW)), ui.Gap(2),
				layout.Rigid(th.Text(ui.TextXS, i18n.T("bots.kind.minutes")).Muted().Layout))
		}),
		func(gtx C) D {
			// Flush with the fields above, unlike ui.Footnote's side inset.
			l := th.Text(ui.TextXS, i18n.T("bots.kind.footnote")).Muted()
			l.MaxLines = 0
			return layout.Inset{Top: ui.Space(3), Bottom: ui.Space(2)}.Layout(gtx, l.Layout)
		},
		labelledRow(th, i18n.T("bots.tab.runsOn"), f.runsOn),
		f.actions(th, ok),
	)
	return ui.Stack(3, rows...)(gtx)
}

// moreLine folds a schedule's days, hours and check behind their summary.
func (f *routineForm) moreLine(th *ui.Theme) layout.Widget {
	icon := icRoutineMore
	if f.moreOpen {
		icon = icRoutineLess
	}
	r, _ := routineFromForm("", "", routineFields{mode: f.mode, value: f.value.Text(), days: f.picked(),
		from: f.from.Text(), to: f.to.Text(), check: f.check.Text()})
	summary := routineMore(r)
	if summary != "" {
		summary = " · " + summary
	}
	return func(gtx C) D {
		return f.more.Layout(gtx, func(gtx C) D {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(iconGlyph(icon, th.MutedForeground)), ui.Gap(1.5),
				layout.Rigid(th.Text(ui.TextXS, i18n.T("bots.kind.more")).Muted().Layout),
				layout.Rigid(th.Text(ui.TextXS, summary).Muted().Truncated().Layout),
			)
		})
	}
}
