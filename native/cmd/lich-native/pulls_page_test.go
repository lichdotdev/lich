package main

import (
	"image"
	"testing"
	"time"

	"gioui.org/io/key"

	driver "github.com/lichdotdev/gio-driver"

	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/ui"
)

// typeBoxes writes in the comment, the review summary and the pending
// comment's edit of the pull request in view.
func typeBoxes(p *pullsScreen, text string) {
	p.view.talk.comment.SetText(text)
	p.view.submit.summary.SetText(text)
	p.view.talk.pendingEdit.open = true
	p.view.talk.pendingEdit.editor.SetText(text)
}

func boxesHold(p *pullsScreen) [3]string {
	edit := ""
	if p.view.talk.pendingEdit.open {
		edit = p.view.talk.pendingEdit.editor.Text()
	}
	return [3]string{p.view.talk.comment.Text(), p.view.submit.summary.Text(), edit}
}

// What is typed into one pull request is never on screen under another, where
// its button would send it to that one.
func TestPullsBoxesStayWithTheirPullRequest(t *testing.T) {
	u, _ := pullsFrames(t)
	p := u.pulls
	of7, of8 := [3]string{"seven", "seven", "seven"}, [3]string{"eight", "eight", "eight"}
	project := p.project
	ways := map[string]func(int){
		"row or Alt+arrow": p.openPR,
		"the branch's":     func(n int) { p.show(project, "b", n) },
		"another project": func(n int) {
			p.show(backend.Project{ID: "q", Path: "/other"}, "b", 7)
			p.show(project, "b", n)
		},
	}
	for name, to := range ways {
		p.unsent = map[prKey]*prBoxes{}
		p.openPR(7)
		typeBoxes(p, "seven")
		to(8)
		if got := boxesHold(p); got != [3]string{} {
			t.Errorf("%s: #8 shows %q", name, got)
		}
		typeBoxes(p, "eight")
		to(7)
		if got := boxesHold(p); got != of7 {
			t.Errorf("%s: #7 holds %q, want %q", name, got, of7)
		}
		to(8)
		if got := boxesHold(p); got != of8 {
			t.Errorf("%s: #8 holds %q, want %q", name, got, of8)
		}
		p.selectPR(0)
	}
}

// A comment that lands after the person moved to another pull request empties
// the box it was sent from, and no other.
func TestPullsLateCommentEmptiesItsOwnPullRequestsBox(t *testing.T) {
	s := newSwitchRig(t, "github")
	p := s.u.pulls
	p.openPR(7)
	p.view.talk.comment.SetText("same words")
	s.u.applyTalk("/a", 7, pullsAction{comment: "same words"})
	p.openPR(8)
	p.view.talk.comment.SetText("same words")
	s.release()
	waitFor(t, "the comment to land", func() bool {
		p.view.busyMu.Lock()
		defer p.view.busyMu.Unlock()
		return len(p.view.after) > 0
	})
	p.view.runQueued()
	if got := p.view.talk.comment.Text(); got != "same words" {
		t.Errorf("#7's comment landing left #8's box %q", got)
	}
	p.openPR(7)
	if got := p.view.talk.comment.Text(); got != "" {
		t.Errorf("the sent comment stayed on #7: %q", got)
	}
}

// A row clicked while the filter has the keyboard takes it, so the screen's
// keys answer.
func TestPullsRowClickTakesTheKeyboardFromTheFilter(t *testing.T) {
	u, r := pullsFrames(t)
	r.waitFor(t, "fix → main")
	r.router.Source().Execute(key.FocusCmd{Tag: &u.pulls.query})
	r.settle(t)
	r.clickLabel(t, "Draft work")
	r.settle(t)
	r.pressWith(key.NameUpArrow, key.ModAlt)
	r.settle(t)
	if u.pulls.selected != 7 {
		t.Errorf("Alt+Up left #%d in view", u.pulls.selected)
	}
}

// Escape in the filter empties it, then lets the keyboard go; a held one does
// only the first of them.
func TestPullsEscapeInTheFilter(t *testing.T) {
	u, r := pullsFrames(t)
	r.theme.Overlays = new(ui.OverlayCount)
	r.waitFor(t, "fix → main")
	// The field's own × is inside it, not a button beside Open.
	r.allowMixed = true
	u.pulls.query.SetText("thing")
	r.router.Source().Execute(key.FocusCmd{Tag: &u.pulls.query})
	r.settle(t)
	press := key.Event{Name: key.NameEscape, State: key.Press}
	release := key.Event{Name: key.NameEscape, State: key.Release}
	focused := func() bool { return r.router.Source().Focused(&u.pulls.query) }
	r.router.Queue(press, press, press, release)
	r.settle(t)
	if u.pulls.query.Text() != "" || !focused() || !u.pulls.open {
		t.Fatalf("first Escape: query %q focused %v open %v", u.pulls.query.Text(), focused(), u.pulls.open)
	}
	r.router.Queue(press, press, release)
	r.settle(t)
	if focused() || !u.pulls.open {
		t.Fatalf("second Escape: focused %v open %v", focused(), u.pulls.open)
	}
	r.router.Queue(press, release)
	r.frames(2)
	if u.pulls.open {
		t.Error("third Escape left the screen up")
	}
}

func TestPullsShowPutsTheCursorOnThePullRequestItOpens(t *testing.T) {
	u, _ := pullsFrames(t)
	p := u.pulls
	p.openPR(7)
	p.keyed = true
	p.show(p.project, "b", 8)
	if p.cursor != 8 || p.keyed {
		t.Errorf("opened on #8 with the cursor on #%d, keyed %v", p.cursor, p.keyed)
	}
}

// The tour's Escape ends the tour, not the screen it is pointing at.
func TestPullsLeavesEscapeToTheTour(t *testing.T) {
	u, r := pullsFrames(t)
	r.waitFor(t, "fix → main")
	u.pulls.tour = &driver.Tour{Steps: []driver.Step{{}}}
	u.pulls.tour.Start()
	r.pressWith(key.NameEscape, 0)
	r.frames(2)
	if !u.pulls.open {
		t.Error("Escape left Pulls under the tour")
	}
}

// In a window of one pane, a screen already on a pull request draws no list to
// pick from.
func TestPullsTourStepTakesThePullRequestAlreadyOpen(t *testing.T) {
	step := pullsTour[2].until
	u := &window{pulls: &pullsScreen{single: true, selected: 7}}
	if !step(u) {
		t.Error("stuck on a pull request with no list in sight")
	}
	u.pulls.single = false
	if step(u) {
		t.Error("passed with the list in sight and nothing picked")
	}
	u.pulls.single, u.pulls.selected = true, 0
	if step(u) {
		t.Error("passed on the list with nothing picked")
	}
}

func TestPullsEnterIsAPick(t *testing.T) {
	u, r := pullsFrames(t)
	r.waitFor(t, "fix → main")
	r.pressWith("J", 0)
	if u.pulls.picked {
		t.Fatal("moving the cursor picked")
	}
	r.pressWith(key.NameReturn, 0)
	if !pullsTour[2].until(u) || u.pulls.selected != 8 {
		t.Errorf("Enter opened #%d, picked %v", u.pulls.selected, u.pulls.picked)
	}
}

// branchPRArrives gives rig s a session whose branch's pull request is read
// only after the screen opened.
func branchPRArrives(s switchRig, number int) {
	m := s.u.model
	m.mu.Lock()
	defer m.mu.Unlock()
	m.projects[0].Sessions = []backend.Session{{ID: "s"}}
	m.active = "s"
	m.prs[m.shownPath(m.projects[0], m.projects[0].Sessions[0])] = prLookup{pr: &backend.PullRequest{Number: number, State: "OPEN"}}
}

func TestPullsOpensTheBranchsPullRequestWhenItArrives(t *testing.T) {
	s := newSwitchRig(t, "github")
	s.r.waitFor(t, "PR of /a")
	s.r.frame()
	if s.u.pulls.selected != 7 {
		t.Fatalf("opened on #%d", s.u.pulls.selected)
	}
	branchPRArrives(s, 9)
	s.r.frames(2)
	if got := s.u.pulls.selected; got != 9 {
		t.Errorf("on #%d, want the branch's #9", got)
	}
}

func TestPullsKeepsTheOnePickedWhenTheBranchsArrives(t *testing.T) {
	chosen := map[string]func(switchRig){
		"Enter": func(s switchRig) { s.r.pressWith(key.NameReturn, 0) },
		// One pane, or the list would put a pull request beside it again.
		"back to the list": func(s switchRig) {
			s.r.size = onePane
			s.u.pulls.backToIndex()
			s.r.frame()
		},
		"the filter has the keyboard": func(s switchRig) {
			s.r.router.Source().Execute(key.FocusCmd{Tag: &s.u.pulls.query})
			s.r.frame()
		},
	}
	for name, choose := range chosen {
		s := newSwitchRig(t, "github")
		s.r.waitFor(t, "PR of /a")
		s.r.frame()
		choose(s)
		before := s.u.pulls.selected
		branchPRArrives(s, 9)
		s.r.frames(2)
		if got := s.u.pulls.selected; got != before {
			t.Errorf("%s: moved from #%d to #%d", name, before, got)
		}
	}
}

func TestADroppedServersCoverKeepsTheSidebarUnderPulls(t *testing.T) {
	u, _, _ := bodyRig(t)
	u.pulls.open = true
	if !u.fullScreen() {
		t.Fatal("Pulls kept the sidebar")
	}
	away := backend.Key("box", "p")
	u.model.projects[0].ID, u.model.activeProject = away, away
	if u.fullScreen() {
		t.Error("the dropped server's cover took the whole window")
	}
}

func TestAPullRequestAskedForWinsTheOneInView(t *testing.T) {
	s := newSwitchRig(t, "github")
	s.r.waitFor(t, "PR of /a")
	s.r.frame()
	s.u.openPR(5, "")
	if got := s.u.pulls.selected; got != 5 {
		t.Errorf("a card asked for #5 and #%d is in view", got)
	}
}

// With the list beside the pull request both walks answer: Alt+arrows the one
// read, j/k the cursor.
func TestPullsKeysBesideTheList(t *testing.T) {
	u, r := pullsFrames(t)
	r.waitFor(t, "fix → main")
	r.pressWith(key.NameDownArrow, key.ModAlt)
	if u.pulls.selected != 8 {
		t.Fatalf("Alt+Down left #%d in view", u.pulls.selected)
	}
	r.pressWith(key.NameUpArrow, key.ModAlt)
	if u.pulls.selected != 7 {
		t.Fatalf("Alt+Up left #%d in view", u.pulls.selected)
	}
	r.pressWith("J", 0)
	if u.pulls.cursor != 8 || u.pulls.selected != 7 {
		t.Errorf("j: cursor #%d, in view #%d", u.pulls.cursor, u.pulls.selected)
	}
	r.pressWith("K", 0)
	if u.pulls.cursor != 7 {
		t.Errorf("k: cursor #%d", u.pulls.cursor)
	}
}

func TestPullsReadsBesideTheListOnlyWhatTheFilterShows(t *testing.T) {
	u, r := pullsFrames(t)
	u.pulls.query.SetText("draft")
	r.allowMixed = true
	r.waitFor(t, "fix → main")
	if u.pulls.selected != 8 {
		t.Errorf("opened on #%d, which the filter hides", u.pulls.selected)
	}
}

// A menu or a dialog up keeps the keys, even while it holds no focus.
func TestPullsKeysWaitForTheOverlay(t *testing.T) {
	u, r := pullsFrames(t)
	r.theme.Overlays = new(ui.OverlayCount)
	r.waitFor(t, "fix → main")
	draw := r.draw
	r.draw = func(gtx C, th *ui.Theme) {
		th.Overlays.Frame()
		draw(gtx, th)
		gtx.Execute(key.FocusCmd{})
	}
	u.pulls.stateMenu.OpenAt(image.Pt(10, 10))
	r.frames(2)
	r.pressWith(key.NameEscape, 0)
	r.pressWith("J", 0)
	if !u.pulls.open || u.pulls.keyed {
		t.Errorf("keys read under a menu: open=%v keyed=%v", u.pulls.open, u.pulls.keyed)
	}
}

func TestPullsRowTipNamesBranchAuthorAndAge(t *testing.T) {
	pr := backend.PRSummary{Number: 1, Title: "T", Author: "ana", HeadRefName: "feat/x",
		UpdatedAt: rowMetaNow.Add(-3 * time.Hour).Format(time.RFC3339)}
	r := newFrameRig(rigWindow, func(gtx C, th *ui.Theme) { rowTip(gtx, th, pr, "", rowMetaNow) })
	r.frame()
	if want := "feat/x · ana · 3h"; !r.shows(want) {
		t.Errorf("no %q in the tip:\n%s", want, r.drawn())
	}
}
