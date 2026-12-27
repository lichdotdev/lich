package main

import (
	"image"
	"slices"
	"strings"
	"testing"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

func rowGtx(w, h int) C {
	return C{Ops: new(op.Ops), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Constraints: layout.Constraints{Max: image.Pt(w, h)}}
}

// Every row of the schedule hands its field the same room, whatever its label
// says: the labels share one column, as wide as the longest and no wider than
// whenLabelMax.
func TestScheduleRowsShareOneLabelColumn(t *testing.T) {
	th := newFrameRig(image.Pt(1, 1), nil).theme
	room := func(labels ...string) (got []int) {
		var rows []whenRow
		for _, label := range labels {
			rows = append(rows, whenRow{label: label, field: func(gtx C) D { got = append(got, gtx.Constraints.Max.X); return D{} }})
		}
		for _, row := range laidRows(rowGtx(400, 100), th, false, rows) {
			row(rowGtx(400, 100))
		}
		return got
	}
	if got := room("Days", "Hours"); got[0] != got[1] || got[0] != 400-int(whenLabelW) {
		t.Errorf("short labels leave %v of 400", got)
	}
	if got := room("Days", "A label much longer than the others"); got[0] != got[1] || got[0] != 400-int(whenLabelMax) {
		t.Errorf("a long label leaves %v of 400", got)
	}
}

// The wake check starts one line tall and grows a line at a time as it is
// typed, to four, then scrolls.
func TestWakeCheckGrowsFromOneLineToFour(t *testing.T) {
	th := newFrameRig(image.Pt(1, 1), nil).theme
	var f routineForm
	height := func(lines int) int {
		f.check.SetText(strings.Repeat("x\n", lines-1) + "x")
		return f.checkField(th)(rowGtx(300, 1<<20)).Size.Y
	}
	one, two, four, nine := height(1), height(2), height(4), height(9)
	line := two - one
	if line <= 0 || four != one+3*line || nine != four {
		t.Fatalf("heights for 1, 2, 4, 9 lines: %d %d %d %d; want a line each up to 4, then no taller", one, two, four, nine)
	}
}

// A routine new to events starts each event with who wakes it as the event
// suggests, until the person says otherwise; one already on an event keeps what
// it was saved with.
func TestWhoWakesFollowsTheEventUntilSet(t *testing.T) {
	var f routineForm
	writers := func() bool {
		r, _ := f.routine("s1")
		return r.Filter.Writers
	}
	f.start(api.Routine{})
	for _, e := range api.RoutineEvents {
		f.pick(e)
		if got := writers(); got != (e != api.EventPROpened && e != api.EventIssueOpened) {
			t.Errorf("a new routine on %s starts with writers %v", e, got)
		}
	}
	f.gitLab = true
	if writers() {
		t.Error("a GitLab run is saved asking who started it")
	}
	f.gitLab = false
	f.writers.Value, f.writersSet = false, true
	if f.pick(api.EventPRComment); writers() {
		t.Error("another event undid the person's choice")
	}
	f.start(api.Routine{ID: "r1", Event: api.EventPRComment, Every: 2})
	if f.pick(api.EventPRMerged); writers() {
		t.Error("a routine that woke for everyone was narrowed by another event")
	}
}

func TestOnlyFailedRunsIsARunsOwn(t *testing.T) {
	var f routineForm
	f.start(api.Routine{ID: "r1", Event: api.EventRunFinished, Every: 2, Filter: api.RoutineFilter{Failed: true}})
	if r, _ := f.routine("s1"); !r.Filter.Failed {
		t.Error("the form lost Failed")
	}
	f.pick(api.EventPRComment)
	if r, _ := f.routine("s1"); r.Filter.Failed {
		t.Error("a comment was saved as only failed runs")
	}
}

// The default branch stands in the form and the sentence in words, and goes
// back as the constant, the interface's language changed meanwhile included.
func TestTheDefaultBranchIsShownInWords(t *testing.T) {
	t.Cleanup(func() { i18n.SetCurrent(i18n.EN) })
	r := api.Routine{ID: "r1", Name: "CI", Prompt: "look", Event: api.EventRunFinished, Every: 2, Filter: api.RoutineFilter{Base: api.BranchDefault}}
	for _, l := range i18n.Locales {
		i18n.SetCurrent(l)
		var f routineForm
		f.start(r)
		if strings.Contains(f.base.Text()+routineSentence(r), api.BranchDefault) {
			t.Errorf("%s: shows %q, %q", l, f.base.Text(), routineSentence(r))
		}
		i18n.SetCurrent(i18n.EN)
		if got, _ := f.routine("s1"); got.Filter.Base != api.BranchDefault || f.changed() {
			t.Errorf("%s: saved %q", l, got.Filter.Base)
		}
	}
	if branchTyped(" main ") != "main" || branchWords("main") != "main" {
		t.Error("a branch's own name changed")
	}
}

// The boxes each event has, drawn whole in the narrowest dock in every
// language: a long label wraps.
func TestTheBoxesOfEachEvent(t *testing.T) {
	t.Cleanup(func() { i18n.SetCurrent(i18n.EN) })
	const drafts, writers, failed = "bots.kind.skipDrafts", "bots.kind.writers", "bots.kind.failed"
	for _, l := range i18n.Locales {
		i18n.SetCurrent(l)
		var form routineForm
		form.start(api.Routine{})
		var root ui.Root
		rig := newFrameRig(image.Pt(narrowDock, 900), func(gtx C, th *ui.Theme) {
			gtx.Constraints.Min = image.Point{}
			ui.Stack(4, form.fields(th, &root)...)(gtx)
		})
		for _, c := range []struct {
			event  string
			gitLab bool
			want   []string
		}{
			{api.EventPRComment, false, []string{drafts, writers}},
			{api.EventIssueOpened, false, []string{writers}},
			{api.EventRunFinished, false, []string{failed, writers}},
			{api.EventRunFinished, true, []string{failed}},
		} {
			form.pick(c.event)
			form.gitLab = c.gitLab
			rig.frame()
			// A wrapped label breaks where it likes: compare without the breaks.
			drawn := strings.Join(strings.Fields(rig.drawn()), "")
			for _, key := range []string{drafts, writers, failed} {
				label := strings.Join(strings.Fields(i18n.T(key)), "")
				if got := strings.Contains(drawn, label); got != slices.Contains(c.want, key) {
					t.Errorf("%s: %s, GitLab %v: %s drawn %v\n%s", l, c.event, c.gitLab, key, got, rig.drawn())
				}
			}
		}
	}
}
