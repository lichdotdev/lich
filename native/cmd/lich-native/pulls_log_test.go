package main

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"gioui.org/io/key"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
)

func logFixture() []api.JobStep {
	lines := make([]string, 40)
	for i := range lines {
		lines[i] = "ok"
	}
	lines[30] = logError + "Process completed with exit code 1."
	return []api.JobStep{
		{Name: "Set up job", State: "passed", Lines: []string{"runner", "image"}},
		{Name: "Test", State: "failed", Lines: lines},
		{Name: "Clean up", State: "passed", Lines: []string{"bye"}},
	}
}

func TestLogOpensTheFailedStepOnItsError(t *testing.T) {
	steps := logFixture()
	var l logView
	l.arrive(steps)
	if l.open[0] || !l.open[1] || l.open[2] {
		t.Fatalf("open = %v, want the failed step alone", l.open)
	}
	if at := l.locate(steps, l.rows.Position.First); at != (logAt{1, 30 - logErrorContext}) {
		t.Errorf("opened on %+v, want its error in view", at)
	}
	if got, want := l.items(steps), len(steps)+40; got != want {
		t.Errorf("%d rows, want %d", got, want)
	}
	for i := range l.items(steps) {
		if back := l.item(steps, l.locate(steps, i)); back != i {
			t.Fatalf("row %d is %+v, which is row %d", i, l.locate(steps, i), back)
		}
	}
	l.open[1] = false
	l.arrive(steps)
	if l.open[1] {
		t.Error("the log unfolded the step again")
	}
}

func TestALogReadAgainWithMoreStepsIsOpenedAfresh(t *testing.T) {
	steps := logFixture()
	var l logView
	l.arrive(steps[:1])
	l.query.SetText("runner")
	l.search(steps[:1])
	l.arrive(steps)
	l.search(steps)
	if len(l.open) != len(steps) || !l.open[1] || len(l.matches) != 1 {
		t.Errorf("open %v, matches %v, want every step known and the search kept", l.open, l.matches)
	}
}

func TestLogSearchGoesRoundItsMatchesOpeningTheirSteps(t *testing.T) {
	steps := logFixture()
	var l logView
	l.arrive(steps)
	l.query.SetText("YE")
	l.search(steps)
	if len(l.matches) != 1 || !l.open[2] {
		t.Fatalf("matches %v, open %v, want the one in Clean up in view", l.matches, l.open)
	}
	l.query.SetText("ok")
	l.search(steps)
	if len(l.matches) != 39 {
		t.Fatalf("%d matches, want 39", len(l.matches))
	}
	l.jump(steps, -1)
	if l.at != 38 {
		t.Errorf("before the first is %d, want the last", l.at)
	}
	l.jump(steps, 1)
	if l.at != 0 {
		t.Errorf("after the last is %d, want the first", l.at)
	}
}

func TestLogLineTurnsTheRunnersMarkersIntoTheirColor(t *testing.T) {
	th := testTheme()
	for line, want := range map[string]string{"##[error]broke": "broke", "##[group]Run go test": "Run go test", "a\tb": "a    b"} {
		if got, _ := logLine(th, line); got != want {
			t.Errorf("%q shows %q, want %q", line, got, want)
		}
	}
	if _, fg := logLine(th, "##[error]broke"); fg != th.Destructive {
		t.Error("an error is not red")
	}
}

// A finished job opens its log beside the checks, one lich cannot read the log
// of opens its page, and Escape closes the log before the pull request.
func TestPullsCheckOpensItsLogAndEscapeClosesItFirst(t *testing.T) {
	u, r := pullsFrames(t)
	const url = "https://github.com/o/r/actions/runs/1/job/2"
	d := backend.PRDetail{Number: 7, URL: "https://github.com/o/r/pull/7", State: "OPEN", HeadRefName: "fix", BaseRefName: "main",
		Checks: backend.ChecksRollup{Total: 2, Passed: 1, Failed: 1},
		CheckRuns: []backend.CheckItem{
			{Name: "windows", State: "failed", URL: url, HasLog: true},
			{Name: "coverage", State: "passed", URL: "https://ci.example.com/1"},
		}}
	stub := &rpcStub{answer: func(method string, _ []json.RawMessage) (any, int) {
		switch method {
		case "project.ListPullRequests":
			return []backend.PRSummary{{Number: 7, Title: "Fix the thing", State: "OPEN"}}, http.StatusOK
		case "project.PullRequestDetail":
			return d, http.StatusOK
		case "project.PullRequestConversation":
			return talkFixture(), http.StatusOK
		case "project.JobLog":
			return backend.JobLog{Steps: logFixture()}, http.StatusOK
		}
		return nil, http.StatusOK
	}}
	u.pulls.store = newPullsStore(t.Context(), stub.client(t), newForgeStore(stub.client(t), r.invalidate), r.invalidate)
	r.waitFor(t, "Fix the thing")
	r.clickLabel(t, "Fix the thing")
	openPullsTab(t, r, tabChecks.label(), "windows")
	r.clickLabel(t, "windows")
	r.waitFor(t, "Process completed with exit code 1.")
	if !r.shows(i18n.T("pulls.pullsChecks.all")) || !r.shows("coverage") {
		t.Fatalf("the checks left with the log open:\n%s", r.drawn())
	}
	r.router.Queue(key.Event{Name: key.NameEscape, State: key.Press})
	r.settle(t)
	if u.pulls.view.log.url != "" || u.pulls.selected != 7 {
		t.Fatalf("Escape left the log %q and #%d", u.pulls.view.log.url, u.pulls.selected)
	}
	var act pullsAction
	u.pulls.view.openCheck(d.CheckRuns[1], &act)
	if act.external != "https://ci.example.com/1" || u.pulls.view.log.url != "" {
		t.Errorf("a check with no log opened %q and the log of %q", act.external, u.pulls.view.log.url)
	}
	if !strings.HasSuffix(logText(logFixture()), "bye\n") {
		t.Error("the copy is not the whole log")
	}
}
