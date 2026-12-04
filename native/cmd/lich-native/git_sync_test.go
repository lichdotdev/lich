package main

import (
	"image"
	"testing"
	"time"

	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/ui"
)

func TestGitSyncWantsTheActionTheStandingCallsFor(t *testing.T) {
	for _, tc := range []struct {
		name                string
		cur                 backend.DiffStats
		publish, push, pull bool
	}{
		{"detached HEAD", backend.DiffStats{Head: "a"}, false, false, false},
		{"no upstream", backend.DiffStats{Branch: "x"}, true, false, false},
		{"even", backend.DiffStats{Branch: "x", Upstream: "origin/x"}, false, false, false},
		{"ahead", backend.DiffStats{Branch: "x", Upstream: "origin/x", Ahead: 2}, false, true, false},
		{"behind", backend.DiffStats{Branch: "x", Upstream: "origin/x", Behind: 1}, false, false, true},
		{"diverged", backend.DiffStats{Branch: "x", Upstream: "origin/x", Ahead: 2, Behind: 1}, false, true, true},
	} {
		publish, push, pull := gitSyncWants(tc.cur)
		if publish != tc.publish || push != tc.push || pull != tc.pull {
			t.Errorf("%s: publish %v push %v pull %v", tc.name, publish, push, pull)
		}
	}
}

func TestGitSyncTextLeavesZeroOut(t *testing.T) {
	for _, tc := range []struct {
		ahead, behind int
		want          string
	}{{0, 0, ""}, {2, 0, "↑2"}, {0, 1, "↓1"}, {2, 1, "↑2 ↓1"}} {
		if got := gitSyncText(backend.DiffStats{Ahead: tc.ahead, Behind: tc.behind}); got != tc.want {
			t.Errorf("gitSyncText(%d, %d) = %q, want %q", tc.ahead, tc.behind, got, tc.want)
		}
	}
}

// gitSyncRig is the panel over a clean checkout standing as cur.
func gitSyncRig(t *testing.T, b *gitWorkBackend, cur backend.DiffStats, here *sessionView) (*frameRig, *gitPanel) {
	t.Helper()
	r := newFrameRig(image.Pt(1400, 400), nil)
	var root ui.Root
	g := newGitPanel(t.Context(), b.client(t), &root, r.invalidate, func(ui.Toast) {}, "monospace", 12)
	cur.Head = "aaaaaaaaaaaa"
	in := gitPanelInput{path: "/repo", here: here, cur: cur}
	r.draw = func(gtx C, th *ui.Theme) {
		root.Layout(gtx, func(gtx C) D {
			g.layout(gtx, th, in)
			g.layoutDialogs(gtx, th)
			return D{Size: gtx.Constraints.Max}
		})
	}
	r.waitFor(t, "first") // the one commit of the log it opens on
	return r, g
}

func (b *gitWorkBackend) called(method string) int {
	b.mu.Lock()
	defer b.mu.Unlock()
	return len(b.calls[method])
}

func TestPushSendsTheBranch(t *testing.T) {
	b := &gitWorkBackend{}
	r, _ := gitSyncRig(t, b, backend.DiffStats{Branch: "main", Upstream: "origin/main", Ahead: 2}, nil)
	r.queueClick(r.at(t, "Push 2"))
	r.frame()
	var got struct{ Path string }
	b.asked(t, "project.GitPush", &got)
	if got.Path != "/repo" {
		t.Fatalf("pushed %q", got.Path)
	}
}

func TestDivergedPushWaitsOnPull(t *testing.T) {
	b := &gitWorkBackend{}
	r, _ := gitSyncRig(t, b, backend.DiffStats{Branch: "main", Upstream: "origin/main", Ahead: 2, Behind: 1}, nil)
	r.queueClick(r.glyphAt(t, "Push 2"))
	r.settle(t)
	if n := b.called("project.GitPush"); n != 0 {
		t.Fatalf("a diverged branch pushed %d times", n)
	}
	r.queueClick(r.at(t, "Pull 1"))
	r.frame()
	var got struct{ Path string }
	b.asked(t, "project.GitPull", &got)
}

func TestPullUnderASessionAsksFirst(t *testing.T) {
	b := &gitWorkBackend{}
	here := &sessionView{projectID: "p1"}
	here.ID, here.Label = "s1", "Refine the panel"
	r, _ := gitSyncRig(t, b, backend.DiffStats{Branch: "main", Upstream: "origin/main", Behind: 1}, here)
	r.queueClick(r.at(t, "Pull 1"))
	r.settle(t)
	if n := b.called("project.GitPull"); n != 0 {
		t.Fatal("pulled under a session without asking")
	}
	r.waitFor(t, "Pull")
	r.queueClick(r.at(t, "Pull"))
	r.frame()
	for deadline := time.Now().Add(5 * time.Second); b.called("project.GitPull") == 0; time.Sleep(time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("the dialog's Pull did not pull:\n%s", r.drawn())
		}
		r.frame()
	}
}

func TestPublishOffersItselfWithNoUpstream(t *testing.T) {
	b := &gitWorkBackend{}
	r, _ := gitSyncRig(t, b, backend.DiffStats{Branch: "feat/x"}, nil)
	r.queueClick(r.at(t, "Publish"))
	r.frame()
	var got struct{ Path string }
	b.asked(t, "project.GitPublish", &got)
}

func TestACommitOpensBesideTheLogAndItsFileOverIt(t *testing.T) {
	r, g := gitSyncRig(t, &gitWorkBackend{}, backend.DiffStats{Branch: "main"}, nil)
	if r.shows(gitHeadMessage) {
		t.Fatal("a commit is open that nobody clicked")
	}
	r.pressLabel(t, "first")
	r.waitFor(t, gitHeadMessage)
	r.pressLabel(t, "c.go")
	r.settle(t)
	if r.shows(gitHeadMessage) || !r.shows("first") {
		t.Fatalf("want the file's diff in the commit's place, the log still there:\n%s", r.drawn())
	}
	g.detail.closeFile()
	r.waitFor(t, gitHeadMessage)
	r.pressLabel(t, "first")
	r.settle(t)
	if r.shows(gitHeadMessage) {
		t.Fatal("a second click on the commit left it open")
	}
}

func TestClearingTheFiltersDropsAllOfThem(t *testing.T) {
	r, g := gitSyncRig(t, &gitWorkBackend{}, backend.DiffStats{Branch: "main"}, nil)
	if r.shows("Author") {
		t.Fatal("the filters show before they were asked for")
	}
	g.filter.ref, g.filterRef, g.filter.author = "refs/heads/main", "main", "me"
	g.sinceDays, g.filter.since = 7, 1
	g.file.SetText("pkg/")
	if !g.filtersSet() {
		t.Fatal("filters set and not told")
	}
	g.clearFilters()
	if g.filtersSet() || g.filter.narrowed() || g.filter.ref != "" {
		t.Fatalf("left %+v", g.filter)
	}
}
