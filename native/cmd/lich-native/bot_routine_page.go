package main

import (
	"cmp"
	"context"
	"image/color"
	"slices"
	"time"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/widget"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
	"github.com/lichdotdev/lich/native/ui/markdown"
)

// lastRunsShown is how many of its runs a routine's page opens on.
const lastRunsShown = 3

// editors are the form's fields.
func (f *routineForm) editors() []*widget.Editor {
	return []*widget.Editor{&f.name, &f.value, &f.from, &f.to, &f.prompt, &f.check, &f.base, &f.label}
}

// routinePage is the routine in the form: its title with Run now, its switch,
// its fields and its last runs over the foot. The page of a new one is its
// fields alone.
func (t *botTab) routinePage(gtx C, th *ui.Theme, root *ui.Root, id string, bot api.Bot) D {
	f := &t.form
	f.update(gtx)
	r, saved := routineOf(bot, f.editing)
	title := i18n.T("bots.tab.newRoutine")
	var run layout.Widget
	var top []layout.Widget
	if f.editing != "" {
		title = f.stored.Name
		b := th.Button(&f.run, i18n.T("bots.tab.runNow"))
		b.Variant, b.Size = ui.VariantSecondary, ui.SizeXS
		b.Disabled = bot.Running == f.stored.Name || f.changed()
		run = b.Layout
	}
	if saved {
		top = append(top, func(gtx C) D { return t.routineSwitch(gtx, th, bot, r) })
	}
	rows := []layout.Widget{ui.Stack(4, append(top, f.fields(th, root)...)...)}
	if f.editing != "" {
		rows = append(rows, t.lastRuns(th, f.editing)...)
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(botPageHead(th, &f.back, title, run)),
		layout.Flexed(1, func(gtx C) D { return scrolled(gtx, th, &f.list, rows) }),
		layout.Rigid(f.foot(th, id)),
	)
}

func routineOf(bot api.Bot, id string) (api.Routine, bool) {
	i := slices.IndexFunc(bot.Routines, func(r api.Routine) bool { return r.ID == id })
	if i < 0 {
		return api.Routine{}, false
	}
	return bot.Routines[i], true
}

// routineSwitch is the routine's switch, which acts at once, and what it does
// next.
func (t *botTab) routineSwitch(gtx C, th *ui.Theme, bot api.Bot, r api.Routine) D {
	on := t.shownOn(r)
	if t.form.on.Update(gtx) {
		on = t.form.on.Value
		t.switchRoutine(r.SessionID, r.ID, on)
	}
	t.form.on.Value = on
	word, ink, next := i18n.T("bots.tab.routineOff"), th.MutedForeground, ""
	if on {
		word, ink = i18n.T("bots.tab.routineOn"), th.Soft()
		next = nextWords(bot, r, time.Now())
	}
	sw := th.Switch(&t.form.on)
	sw.Size = ui.SwitchSizeSM
	return layout.Inset{Left: botRowPad, Right: botRowPad}.Layout(gtx, func(gtx C) D {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(sw.Layout), ui.Gap(2),
			layout.Rigid(th.Text(ui.TextXS, word).In(ink).Layout), ui.Gap(2),
			layout.Flexed(1, th.Text(ui.TextXS, next).Muted().Truncated().Layout))
	})
}

// nextWords is routineStands as the page says it: "next run in 12m", or, on
// an event, "next look": the bot runs only if lich finds something new then.
func nextWords(bot api.Bot, r api.Routine, now time.Time) string {
	stands := routineStands(bot, r, now)
	if stands == "" || stands != routineNext(r, now) {
		return stands
	}
	if r.Event != "" {
		return i18n.T("bots.tab.nextLook", i18n.Args{"when": stands})
	}
	return i18n.T("bots.tab.nextRun", i18n.Args{"when": stands})
}

// shownOn is the switch to draw: as last clicked until the store holds it.
func (t *botTab) shownOn(r api.Routine) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	if want := t.form.turning; want != nil && *want == r.Off {
		return *want
	}
	t.form.turning = nil
	return !r.Off
}

// switchRoutine tells the backend, after the clicks before this one; a refusal
// puts the switch back.
func (t *botTab) switchRoutine(session, id string, on bool) {
	t.mu.Lock()
	t.form.turning = &on
	t.mu.Unlock()
	before, done := t.switched, make(chan struct{})
	t.switched = done
	t.do(session, func(ctx context.Context, c *backend.Client) error {
		defer close(done)
		if before != nil {
			<-before
		}
		err := c.SwitchRoutine(ctx, id, on)
		if err != nil {
			t.mu.Lock()
			if t.form.turning == &on {
				t.form.turning = nil
			}
			t.mu.Unlock()
			t.invalidate()
		}
		return err
	})
}

// lastRuns are the routine's own runs, newest first, nothing before its first.
func (t *botTab) lastRuns(th *ui.Theme, routine string) []layout.Widget {
	f := &t.form
	t.mu.Lock()
	var runs []api.RoutineRun
	for _, r := range t.history {
		if r.RoutineID == routine {
			runs = append(runs, r)
		}
	}
	t.mu.Unlock()
	if len(runs) == 0 {
		return nil
	}
	shown := shownRuns(runs, lastRunsShown, f.allRuns, t.opened)
	now := time.Now()
	rows := []layout.Widget{botSection(th, i18n.T("bots.tab.lastRuns"), "")}
	for _, run := range runs[:shown] {
		rows = append(rows, func(gtx C) D {
			return t.lastRun(gtx, th, run, runTimeColumn(gtx, th, runs[:shown], now), now)
		})
	}
	if hidden := len(runs) - shown; hidden > 0 {
		rows = append(rows, moreRunsRow(th, &f.moreRuns, &f.allRuns, hidden))
	}
	return rows
}

// lastRun is a run in its routine's own list: when, a dot when it wants the
// person, and what it said or why it failed; a click grows it to its report.
func (t *botTab) lastRun(gtx C, th *ui.Theme, run api.RoutineRun, column int, now time.Time) D {
	click := t.runClick(gtx, run.ID)
	open := t.opened == run.ID
	chevron, said := icChevronDown, runWords(run, markdown.FirstLine(run.Summary))
	on := th
	if open {
		on, chevron = th.On(th.Card), icFoldUp
		said = cmp.Or(t.runFacts(run), runWords(run, ""))
	}
	line := func(gtx C) D {
		return on.NavRow(gtx, click, false, runRowHeight, botRowPad, func(gtx C, th *ui.Theme) D {
			ink := th.MutedForeground
			if !open && runTone(th, run.Outcome) != (color.NRGBA{}) {
				ink = th.Soft()
			}
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx C) D {
					gtx.Constraints.Min.X = column
					return th.Text(ui.Text2XS, runWhen(run, now)).Leading(text2XSLeading).In(th.Dim()).Mono().Layout(gtx)
				}),
				ui.Gap(2),
				layout.Rigid(func(gtx C) D { return ui.Dot(gtx, runTone(th, run.Outcome), botDotSize) }),
				ui.Gap(2),
				layout.Flexed(1, th.Text(ui.TextXS, said).In(ink).Truncated().Layout),
				ui.Gap(2),
				layout.Rigid(iconGlyph(chevron, th.Dim())))
		})
	}
	if !open {
		return line(gtx)
	}
	left := botRowPad + gtx.Metric.PxToDp(column) + botDotSize + ui.Space(4)
	return t.unfoldedRun(gtx, th, run, line, "", left)
}

// runWhen is a run's time today, or its day before that.
func runWhen(run api.RoutineRun, now time.Time) string {
	at := time.Unix(run.Started, 0)
	if sameDay(at, now) {
		return at.Format("15:04")
	}
	return usageDate(at)
}

// runTimeColumn is the width of the widest of runs' times.
func runTimeColumn(gtx C, th *ui.Theme, runs []api.RoutineRun, now time.Time) int {
	column := 0
	for _, r := range runs {
		column = max(column, textWidth(gtx, th.Text(ui.Text2XS, runWhen(r, now)).Mono()))
	}
	return column
}

// foot is Delete for a routine there is, with Cancel and Save once it changed,
// or Cancel and Add for a new one; asked to leave with an edit, what to do
// with it.
func (f *routineForm) foot(th *ui.Theme, id string) layout.Widget {
	_, ok := f.routine(id)
	label := i18n.T("bots.tab.add")
	if f.editing != "" {
		label = i18n.T("bots.tab.save")
	}
	save := th.Button(&f.save, label)
	save.Disabled = !ok || f.saving != nil
	quiet := func(click *ui.Clickable, text string, v ui.Variant) layout.Widget {
		b := th.Button(click, text)
		b.Variant = v
		return b.Layout
	}
	space := layout.Flexed(1, layout.Spacer{Height: ui.SizeSM.Height()}.Layout)
	var row []layout.FlexChild
	switch {
	case f.asking:
		row = append(row, layout.Rigid(layout.Spacer{Width: botRowPad}.Layout),
			layout.Flexed(1, th.Text(ui.TextXS, i18n.T("bots.tab.saveChanges")).In(th.Soft()).Wrapped().Layout), ui.Gap(2),
			layout.Rigid(quiet(&f.discard, i18n.T("bots.tab.discard"), ui.VariantDestructiveGhost)), ui.Gap(2), layout.Rigid(save.Layout))
	case f.editing != "":
		row = append(row, layout.Rigid(quiet(&f.remove, i18n.T("bots.tab.delete"), ui.VariantDestructiveGhost)), space)
	default:
		row = append(row, space)
	}
	if !f.asking && (f.editing == "" || f.changed()) {
		row = append(row, layout.Rigid(quiet(&f.cancel, i18n.T("common.action.cancel"), ui.VariantGhost)), ui.Gap(2), layout.Rigid(save.Layout))
	}
	return func(gtx C) D {
		return layout.Inset{Right: botRowPad, Top: ui.Space(2)}.Layout(gtx, func(gtx C) D {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx, row...)
		})
	}
}

// close leaves the page for where leaving was headed.
func (f *routineForm) close() {
	then := f.then
	f.open, f.asking, f.away, f.then = false, false, false, nil
	if then != nil {
		then()
	}
}

// leave closes the page and goes on to then, nil for the tab's page, or with
// an edit in it asks first.
func (f *routineForm) leave(then func()) {
	f.then = then
	if f.changed() {
		f.asking = true
		return
	}
	f.close()
}

// holds is whether the tab keeps a routine's edit from the way out then is,
// asking about it.
func (t *botTab) holds(then func()) bool {
	if t == nil || !t.form.open || !t.form.changed() {
		return false
	}
	t.form.leave(then)
	return true
}

// kept is the bot whose edited routine the tab stays on, asking about it, when
// session id comes on screen; id itself with no edit to lose.
func (t *botTab) kept(id string) string {
	f := &t.form
	if !f.open || t.id == "" {
		return id
	}
	if id == t.id {
		if f.away {
			f.stay()
		}
		return id
	}
	if _, still := t.bots.of(t.id); !still || !f.changed() {
		return id
	}
	if !f.away {
		f.asking, f.away, f.then = true, true, nil
	}
	return t.id
}

func (t *botTab) handleForm(gtx C, id string, bot api.Bot) {
	f := &t.form
	if !f.open {
		return
	}
	if r, there := routineOf(bot, f.editing); there {
		f.follow(r)
	} else if f.editing != "" && !f.changed() {
		f.close()
		return
	}
	if f.landed() {
		gtx.Execute(op.InvalidateCmd{})
		return
	}
	if f.asking && !f.changed() {
		f.stay()
	}
	f.handleLeaving(gtx)
	rid := f.editing
	if f.run.Clicked(gtx) {
		t.do(id, func(ctx context.Context, c *backend.Client) error { return c.RunRoutineNow(ctx, rid) })
	}
	if f.remove.Clicked(gtx) {
		f.close()
		t.do(id, func(ctx context.Context, c *backend.Client) error { return c.DeleteRoutine(ctx, rid) })
	}
	if r, ok := f.routine(id); f.save.Clicked(gtx) && ok && f.saving == nil {
		t.saveForm(id, r)
	}
}

// stay drops the question and where leaving was headed.
func (f *routineForm) stay() { f.asking, f.away, f.then = false, false, nil }

// handleLeaving runs the form's ways out: Escape in a field, which with the
// question open goes back to the edit, the way back, Cancel and Discard.
func (f *routineForm) handleLeaving(gtx C) {
	for _, e := range f.editors() {
		if _, pressed := pressedKey(gtx, key.Filter{Focus: e, Name: key.NameEscape}); pressed {
			if f.asking && !f.away {
				f.stay()
			} else if !f.asking {
				f.leave(nil)
			}
		}
	}
	if f.back.Clicked(gtx) && !f.asking {
		f.leave(nil)
	}
	if f.cancel.Clicked(gtx) || f.discard.Clicked(gtx) {
		f.close()
		// Where it was headed, another session or dock tab, is drawn next frame.
		gtx.Execute(op.InvalidateCmd{})
	}
}

// savedRoutine is how a save of the fields sent ended.
type savedRoutine struct {
	sent    routineEdit
	routine api.Routine
	err     error
}

func (t *botTab) saveForm(id string, r api.Routine) {
	sent, done := t.form.edit(), make(chan savedRoutine, 1)
	t.form.saving = done
	t.do(id, func(ctx context.Context, c *backend.Client) error {
		saved, err := c.SaveRoutine(ctx, r)
		done <- savedRoutine{sent, saved, err}
		t.invalidate()
		return err
	})
}

// landed takes a save that came back and is whether it closed the page: what
// was typed meanwhile keeps it open, as an edit of the routine saved.
func (f *routineForm) landed() bool {
	var saved savedRoutine
	select {
	case saved = <-f.saving:
	default:
		return false
	}
	f.saving = nil
	if saved.err != nil {
		return false
	}
	f.editing, f.stored, f.filled = saved.routine.ID, saved.routine, saved.sent
	if f.changed() {
		return false
	}
	f.close()
	return true
}

// pressedKey is the next press filter lets through.
func pressedKey(gtx C, filter key.Filter) (key.Event, bool) {
	for {
		ev, ok := gtx.Event(filter)
		if !ok {
			return key.Event{}, false
		}
		if e, ok := ev.(key.Event); ok && e.State == key.Press {
			return e, true
		}
	}
}
