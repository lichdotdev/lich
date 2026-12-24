package main

import (
	"encoding/json"
	"errors"
	"net/http"
	"sync"
	"testing"

	"gioui.org/io/key"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/ui"
)

// switchRig is the window with Pulls open on project a of two, /a and /b,
// framed as the window frames it. Each lists one pull request of its own, and
// a's writes wait on release, which the test's end calls too: a failed one
// must not hang on a request nobody answers.
type switchRig struct {
	u       *window
	r       *frameRig
	release func()
}

func newSwitchRig(t *testing.T, forge string) switchRig {
	t.Helper()
	hold := make(chan struct{})
	s := switchRig{r: newFrameRig(rigWindow, nil), release: sync.OnceFunc(func() { close(hold) })}
	stub := &rpcStub{answer: func(method string, args []json.RawMessage) (any, int) {
		var path string
		if len(args) > 0 {
			var opts struct {
				Path string `json:"path"`
			}
			_ = json.Unmarshal(args[0], &opts)
			path = opts.Path
		}
		switch method {
		case "project.Forge":
			return forge, http.StatusOK
		case "project.ListPullRequests":
			return []backend.PRSummary{{Number: 7, Title: "PR of " + path, State: "OPEN"}}, http.StatusOK
		case "project.CommentOnPullRequest", "project.EditPullRequestTitle":
			<-hold
		}
		return nil, http.StatusOK
	}}
	client := stub.client(t)
	// After the server's own, so it runs first and the server can close.
	t.Cleanup(s.release)
	u := &window{ctx: t.Context(), client: client, model: newModel(client, s.r.invalidate)}
	u.model.projects = []backend.Project{{ID: "a", Name: "a", Path: "/a"}, {ID: "b", Name: "b", Path: "/b"}}
	u.model.setActiveProject("a")
	u.pulls = newPullsScreen(newPullsStore(t.Context(), client, newForgeStore(client, s.r.invalidate), s.r.invalidate), &u.root)
	u.settings = newSettingsScreen(u.ctx, client, &u.root, s.r.invalidate)
	u.git = new(gitPanel)
	u.showPulls(0)
	s.r.draw = func(gtx C, th *ui.Theme) {
		u.theme = th
		u.followPulls()
		if u.pulls.open {
			u.applyPulls(u.pulls.layout(gtx, th))
		}
	}
	s.u = u
	return s
}

// aPull is a pull request b does not list.
const aPull = 5

// typed fills everything a project can leave behind on the screen.
func (s switchRig) typed() {
	p := s.u.pulls
	p.query.SetText("flaky")
	p.state, p.selected, p.cursor, p.keyed = pullsClosed, aPull, 9, true
	p.rows.Position.First = 3
	p.view.tabs.Selected = int(tabFiles)
	p.view.talk.comment.SetText("half a comment")
	p.view.submit.summary.SetText("half a review")
	p.view.submit.verdict = "approve"
	p.view.mergeEdit.open = true
	p.view.edit.url = "https://github.com/o/a/pull/7"
	p.view.edit.title.SetText("half a title")
}

func (s switchRig) clean(t *testing.T) {
	t.Helper()
	p := s.u.pulls
	if !p.open || p.project.ID != "b" {
		t.Fatalf("open=%v on %q, want Pulls open on b", p.open, p.project.ID)
	}
	if p.query.Text() != "" || p.state != pullsOpen || p.selected == aPull || p.cursor == 9 || p.keyed || p.rows.Position.First != 0 {
		t.Errorf("index carried over: query %q state %q selected %d cursor %d keyed %v first %d",
			p.query.Text(), p.state, p.selected, p.cursor, p.keyed, p.rows.Position.First)
	}
	v := &p.view
	if v.tabs.Selected != 0 || v.submit.verdict != "" || v.mergeEdit.open || v.edit.url != "" {
		t.Errorf("pull request view carried over: tab %d verdict %q merge %v edit %q",
			v.tabs.Selected, v.submit.verdict, v.mergeEdit.open, v.edit.url)
	}
	if c, sum, title := v.talk.comment.Text(), v.submit.summary.Text(), v.edit.title.Text(); c+sum+title != "" {
		t.Errorf("drafts carried over: %q %q %q", c, sum, title)
	}
}

func TestPullsFollowsTheProjectByEveryPathThatOnlySwitchesIt(t *testing.T) {
	paths := map[string]func(*window){
		"tab click":     func(u *window) { u.applyTopbar(topbarAction{show: "b"}) },
		"tab chord":     func(u *window) { tabHandler(2).run(u, C{}) },
		"next project":  func(u *window) { u.hotkeyTab(1) },
		"project alone": func(u *window) { u.showProject("b") },
	}
	for _, forge := range []string{api.ForgeGitHub, api.ForgeGitLab} {
		for name, switchProject := range paths {
			t.Run(forge+"/"+name, func(t *testing.T) {
				s := newSwitchRig(t, forge)
				s.r.waitFor(t, "PR of /a")
				s.typed()
				switchProject(s.u)
				s.r.waitFor(t, "PR of /b")
				if s.r.shows("PR of /a") {
					t.Errorf("a's list is still drawn:\n%s", s.r.drawn())
				}
				s.clean(t)
			})
		}
	}
}

func TestPullsDraftsComeBackWithTheirProject(t *testing.T) {
	s := newSwitchRig(t, api.ForgeGitHub)
	s.r.waitFor(t, "PR of /a")
	s.typed()
	s.u.showProject("b")
	s.r.frame()
	s.u.showProject("a")
	s.r.frame()
	v := &s.u.pulls.view
	got := [3]string{v.talk.comment.Text(), v.submit.summary.Text(), v.edit.title.Text()}
	if want := [3]string{"half a comment", "half a review", "half a title"}; got != want {
		t.Fatalf("back on a the boxes hold %q, want %q", got, want)
	}
	if s.u.pulls.query.Text() != "" || v.submit.verdict != "" || v.mergeEdit.open {
		t.Fatal("back on a, its search or a dialog came along with the drafts")
	}
}

func TestPullsReopenedOnTheSameProjectKeepsItsPlace(t *testing.T) {
	s := newSwitchRig(t, api.ForgeGitHub)
	s.typed()
	s.u.togglePulls()
	s.u.togglePulls()
	p := s.u.pulls
	if p.query.Text() != "flaky" || p.state != pullsClosed || p.selected != aPull {
		t.Fatalf("reopened with query %q state %q selected %d", p.query.Text(), p.state, p.selected)
	}
}

func TestPullsLateCommentLandsOnItsOwnProject(t *testing.T) {
	s := newSwitchRig(t, api.ForgeGitHub)
	s.u.pulls.openPR(7)
	s.u.pulls.view.talk.comment.SetText("sent from a")
	s.u.applyTalk("/a", 7, pullsAction{comment: "sent from a"})
	waitFor(t, "the comment in flight", func() bool { return s.u.pulls.view.busyNow() == "comment" })
	s.u.showProject("b")
	s.r.frame()
	if busy := s.u.pulls.view.busyNow(); busy != "" {
		t.Errorf("b shows %q of a's as its own", busy)
	}
	s.u.pulls.view.talk.comment.SetText("typing on b")
	s.release()
	waitFor(t, "the comment to land", func() bool {
		s.u.pulls.view.busyMu.Lock()
		defer s.u.pulls.view.busyMu.Unlock()
		return len(s.u.pulls.view.after) > 0
	})
	s.u.pulls.view.runQueued()
	if got := s.u.pulls.view.talk.comment.Text(); got != "typing on b" {
		t.Errorf("a's comment landing left b's box %q", got)
	}
	s.u.showProject("a")
	s.r.frame()
	if got := s.u.pulls.view.talk.comment.Text(); got != "" {
		t.Errorf("the sent comment came back as a draft: %q", got)
	}
}

func TestPullsLateTitleSaveLeavesTheOtherProjectsEdit(t *testing.T) {
	s := newSwitchRig(t, api.ForgeGitHub)
	v := &s.u.pulls.view
	v.edit.url = "https://github.com/o/a/pull/7"
	s.u.applyEdit("/a", 7, pullsAction{title: "sent from a"})
	s.u.showProject("b")
	s.r.frame()
	v.edit.url = "https://github.com/o/b/pull/7"
	s.release()
	waitFor(t, "the save to land", func() bool {
		v.busyMu.Lock()
		defer v.busyMu.Unlock()
		return len(v.after) > 0
	})
	v.runQueued()
	if v.edit.url != "https://github.com/o/b/pull/7" {
		t.Errorf("a's save closed b's edit: %q", v.edit.url)
	}
	s.u.showProject("a")
	s.r.frame()
	if v.edit.url != "" {
		t.Errorf("a's saved edit came back open: %q", v.edit.url)
	}
}

func TestPullsCurrentProjectTabStillLeavesForTheSessions(t *testing.T) {
	s := newSwitchRig(t, api.ForgeGitHub)
	s.u.applyTopbar(topbarAction{show: "a"})
	if s.u.pulls.open {
		t.Fatal("the tab of the project in view left Pulls up")
	}
}

func TestPullsSessionOpenedStillLeavesForTheSession(t *testing.T) {
	s := newSwitchRig(t, api.ForgeGitHub)
	s.u.openSession("b", "x")
	s.u.takeUncover()
	if s.u.pulls.open {
		t.Fatal("opening a session left Pulls up")
	}
}

// heldWrites replaces the window's client with one whose calls to method wait
// on the answer it returns, which the test's end gives too.
func heldWrites(t *testing.T, u *window, status int, method string) (release func()) {
	t.Helper()
	hold := make(chan struct{})
	release = sync.OnceFunc(func() { close(hold) })
	stub := &rpcStub{answer: func(m string, _ []json.RawMessage) (any, int) {
		if method == "" || m == method {
			<-hold
			return nil, status
		}
		return nil, http.StatusOK
	}}
	u.client = stub.client(t)
	t.Cleanup(release)
	return release
}

// landed waits for a write to queue what it does on the frame, and runs it.
func landed(t *testing.T, v *pullView, path string) {
	t.Helper()
	waitFor(t, "the write to land", func() bool {
		v.busyMu.Lock()
		defer v.busyMu.Unlock()
		return v.busy[path] == ""
	})
	v.runQueued()
}

// withFiles gives the screen the Files tab's panel, which the window builds at
// start.
func withFiles(t *testing.T, s switchRig) *reviewPanel {
	t.Helper()
	files, err := newReviewPanel(s.u.client, &s.u.root, new(commentStore), "monospace", 12, s.r.invalidate, func(ui.Toast) {})
	if err != nil {
		t.Fatal(err)
	}
	files.pr = &prFiles{ticks: map[string]*ui.Bool{}, viewed: &viewedTicks{}}
	s.u.pulls.view.files = files
	return files
}

func (s switchRig) switchTo(id string) {
	s.u.showProject(id)
	s.u.followPulls()
}

func TestPullsLeaveForTheTabASessionIsCarriedTo(t *testing.T) {
	s := newSwitchRig(t, api.ForgeGitHub)
	s.u.sidebar = &sidebar{}
	s.u.layoutStage.switchTab = "b"
	s.u.applyLayoutStage()
	if s.u.model.shownProjectID() != "b" || s.u.pulls.open {
		t.Fatalf("on %q with Pulls open=%v, want b's panes uncovered", s.u.model.shownProjectID(), s.u.pulls.open)
	}
}

func TestPullsGiveWayToADroppedServersCover(t *testing.T) {
	s := newSwitchRig(t, api.ForgeGitHub)
	tab := projectTab{ID: "a", server: "box", host: "devbox", detached: true}
	v := stageView{tabs: []projectTab{tab}, project: "a"}
	if s.u.pullsShown(v) {
		t.Fatal("Pulls drawn in place of the server's cover")
	}
	v.tabs[0].detached = false
	if !s.u.pullsShown(v) {
		t.Fatal("Pulls did not come back with the server")
	}
}

func TestPullsSentBatchNoteStaysSent(t *testing.T) {
	s := newSwitchRig(t, api.ForgeGitHub)
	files := withFiles(t, s)
	store := files.comments
	store.add("ta", "a.go", "1", "x")
	files.batch.note.SetText("please fix")
	var done func(error)
	files.batch.sendBatch(store, "ta", func(_ api.RequestOptions, d func(error)) bool { done = d; return true }, nil)
	s.switchTo("b")
	done(nil)
	files.batch.settle(store)
	s.switchTo("a")
	files.batch.settle(store)
	if n, note := len(store.list("ta")), files.batch.note.Text(); n != 0 || note != "" {
		t.Errorf("the sent batch came back: %d comments, note %q", n, note)
	}
}

func TestPullsLineCommentStaysWithItsProject(t *testing.T) {
	s := newSwitchRig(t, api.ForgeGitHub)
	files := withFiles(t, s)
	files.takeRead("ua", &diffRead{text: pullsDiff})
	path := files.order[0]
	files.cards[path].composer.open(path, "1")
	files.cards[path].composer.editor.SetText("half a line comment")
	s.switchTo("b")
	files.takeRead("ub", &diffRead{text: pullsDiff})
	if got := files.cards[path].composer.editor.Text(); got != "" {
		t.Errorf("a's line comment on b: %q", got)
	}
	s.switchTo("a")
	files.takeRead("ua", &diffRead{text: pullsDiff})
	if got := files.cards[path].composer.editor.Text(); got != "half a line comment" {
		t.Errorf("back on a the line comment is %q", got)
	}
}

func TestPullsLateReviewLeavesAnotherPullRequestsReview(t *testing.T) {
	s := newSwitchRig(t, api.ForgeGitHub)
	v := &s.u.pulls.view
	release := heldWrites(t, s.u, http.StatusOK, "project.SubmitReview")
	s.u.pulls.openPR(7)
	v.submit.summary.SetText("for 7")
	go s.u.submitPR("/a", backend.PRDetail{Number: 7, URL: "u7"}, "approve", "for 7", v.pendingOf("u7"))
	waitFor(t, "the review in flight", func() bool { return v.busyNow() == "submit" })
	s.u.pulls.openPR(8)
	v.submit.verdict = "comment"
	v.submit.summary.SetText("for 8")
	release()
	landed(t, v, "/a")
	if v.submit.verdict != "comment" || v.submit.summary.Text() != "for 8" {
		t.Errorf("7's review landing left 8's verdict %q summary %q", v.submit.verdict, v.submit.summary.Text())
	}
}

func TestPullsLateCommentLeavesWhatWasTypedSince(t *testing.T) {
	s := newSwitchRig(t, api.ForgeGitHub)
	v := &s.u.pulls.view
	release := heldWrites(t, s.u, http.StatusOK, "project.CommentOnPullRequest")
	s.u.applyTalk("/a", 7, pullsAction{comment: "for 7"})
	waitFor(t, "the comment in flight", func() bool { return v.busyNow() == "comment" })
	s.u.pulls.openPR(8)
	v.talk.comment.SetText("for 8")
	release()
	landed(t, v, "/a")
	if got := v.talk.comment.Text(); got != "for 8" {
		t.Errorf("7's comment landing left 8's box %q", got)
	}
}

func TestPullsFailedWritesKeepTheirDrafts(t *testing.T) {
	s := newSwitchRig(t, api.ForgeGitHub)
	v := &s.u.pulls.view
	release := heldWrites(t, s.u, http.StatusInternalServerError, "")
	s.u.pulls.openPR(7)
	v.talk.comment.SetText("c")
	v.submit.summary.SetText("s")
	v.edit.url = "ua"
	v.edit.title.SetText("t")
	s.u.applyTalk("/a", 7, pullsAction{comment: "c"})
	go s.u.submitPR("/a", backend.PRDetail{Number: 7, URL: "ua"}, "approve", "s", v.pendingOf("ua"))
	s.u.applyEdit("/a", 7, pullsAction{title: "t"})
	s.switchTo("b")
	v.talk.comment.SetText("on b")
	release()
	landed(t, v, "/a")
	if got := v.talk.comment.Text(); got != "on b" {
		t.Errorf("a's failure touched b's box: %q", got)
	}
	s.switchTo("a")
	s.r.frame()
	v.runQueued()
	got := [4]string{v.talk.comment.Text(), v.submit.summary.Text(), v.edit.url, v.edit.title.Text()}
	if want := [4]string{"c", "s", "ua", "t"}; got != want {
		t.Errorf("back on a %q, want %q", got, want)
	}
}

func TestPullsLateMergeLeavesAnotherPullRequestsDialog(t *testing.T) {
	u, r := pullsFrames(t)
	r.waitFor(t, "Fix the thing")
	r.clickLabel(t, "Fix the thing")
	r.waitFor(t, "fix → main")
	v := &u.pulls.view
	v.tabs.Selected = int(tabCommits)
	release := heldWrites(t, u, http.StatusOK, "project.MergePullRequest")
	d := *u.pulls.store.detail("/repo", 7).val
	v.mergeEdit.show("squash", false, d)
	r.settle(t)
	r.pressKeys(key.NameReturn)
	waitFor(t, "the merge in flight", func() bool { return v.busyNow() == "merge" })
	next := d
	next.Number, next.URL = 8, "https://github.com/o/r/pull/8"
	v.mergeEdit.show("squash", false, next)
	release()
	landed(t, v, "/repo")
	if !v.mergeEdit.open {
		t.Error("7's merge landing closed 8's dialog")
	}
}

func TestPullsCodeFontReachesAnotherProjectsCards(t *testing.T) {
	s := newSwitchRig(t, api.ForgeGitHub)
	files := withFiles(t, s)
	review, err := newReviewPanel(s.u.client, &s.u.root, new(commentStore), "monospace", 12, s.r.invalidate, func(ui.Toast) {})
	if err != nil {
		t.Fatal(err)
	}
	s.u.review, s.u.extension = review, new(extensionScreen)
	files.takeRead("ua", &diffRead{text: pullsDiff})
	path := files.order[0]
	old := files.cards[path].ensureView(files)
	if old == nil {
		t.Fatal("no view for a's card")
	}
	s.switchTo("b")
	if err := s.u.setCodeFont("monospace", 20); err != nil {
		t.Fatal(err)
	}
	s.switchTo("a")
	files.takeRead("ua", &diffRead{text: pullsDiff})
	if files.cards[path].ensureView(files) == old {
		t.Error("a's diff is still drawn at the size it was built with")
	}
}

// A batch in flight is its project's: it neither holds another's Send nor
// comes back after it lands.
func TestPullsBatchInFlightStaysWithItsProject(t *testing.T) {
	for _, refused := range []bool{false, true} {
		s := newSwitchRig(t, api.ForgeGitHub)
		files := withFiles(t, s)
		store := files.comments
		var done []func(error)
		submit := func(_ api.RequestOptions, d func(error)) bool { done = append(done, d); return true }
		store.add("ta", "a.go", "1", "x")
		files.batch.note.SetText("please fix")
		files.batch.sendBatch(store, "ta", submit, nil)
		s.switchTo("b")
		store.add("tb", "b.go", "1", "y")
		files.batch.sendBatch(store, "tb", submit, nil)
		if len(done) != 2 {
			t.Fatalf("refused=%v: a's send holds b's batch: %d sends", refused, len(done))
		}
		s.switchTo("a")
		if files.batch.sending == nil {
			t.Fatalf("refused=%v: back on a with the send in flight, Send is free", refused)
		}
		s.switchTo("b")
		var err error
		if refused {
			err = errors.New("refused")
		}
		done[0](err)
		s.switchTo("a")
		files.batch.settle(store)
		left, note := len(store.list("ta")), files.batch.note.Text()
		if refused && (left != 1 || note != "please fix") {
			t.Errorf("the refused batch was lost: %d comments, note %q", left, note)
		}
		if !refused && (left != 0 || note != "") {
			t.Errorf("the sent batch came back: %d comments, note %q", left, note)
		}
	}
}

func TestPullsLateReviewLeavesTheSummaryTypedSince(t *testing.T) {
	s := newSwitchRig(t, api.ForgeGitHub)
	v := &s.u.pulls.view
	release := heldWrites(t, s.u, http.StatusOK, "project.SubmitReview")
	s.u.pulls.openPR(7)
	v.submit.summary.SetText("sent")
	go s.u.submitPR("/a", backend.PRDetail{Number: 7, URL: "u7"}, "approve", "sent", v.pendingOf("u7"))
	waitFor(t, "the review in flight", func() bool { return v.busyNow() == "submit" })
	v.submit.summary.SetText("sent and then some")
	release()
	landed(t, v, "/a")
	if got := v.submit.summary.Text(); got != "sent and then some" {
		t.Errorf("the landed review emptied what was typed since: %q", got)
	}
}

func TestPullsLandedMergeClosesItsOwnDialog(t *testing.T) {
	for status, stays := range map[int]bool{http.StatusOK: false, http.StatusInternalServerError: true} {
		u, r := pullsFrames(t)
		r.waitFor(t, "Fix the thing")
		r.clickLabel(t, "Fix the thing")
		r.waitFor(t, "fix → main")
		v := &u.pulls.view
		v.tabs.Selected = int(tabCommits)
		d := *u.pulls.store.detail("/repo", 7).val
		release := heldWrites(t, u, status, "project.MergePullRequest")
		v.mergeEdit.show("squash", false, d)
		r.settle(t)
		r.pressKeys(key.NameReturn)
		waitFor(t, "the merge in flight", func() bool { return v.busyNow() == "merge" })
		release()
		landed(t, v, "/repo")
		if v.mergeEdit.open != stays {
			t.Errorf("merge answered %d: dialog open=%v, want %v", status, v.mergeEdit.open, stays)
		}
	}
}
