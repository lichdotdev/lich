package main

import (
	"image"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/layout"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

func TestGitPRWants(t *testing.T) {
	published := backend.DiffStats{Branch: "x", Upstream: "origin/x"}
	with := func(change func(*backend.DiffStats)) backend.DiffStats {
		cur := published
		change(&cur)
		return cur
	}
	outside := &backend.BaseStatus{Base: "origin/main", Ahead: 2}
	inside := &backend.BaseStatus{Base: "origin/main"}
	open := &backend.PullRequest{Number: 1, State: "OPEN"}
	merged := &backend.PullRequest{Number: 1, State: prStateMerged}
	for _, tc := range []struct {
		name           string
		cur            backend.DiffStats
		base           *backend.BaseStatus
		pr             *backend.PullRequest
		read           bool
		create, number bool
	}{
		{"published", published, outside, nil, true, true, false},
		{"not looked up yet", published, outside, nil, false, false, false},
		{"detached", backend.DiffStats{}, outside, nil, true, false, false},
		{"never pushed", backend.DiffStats{Branch: "x"}, outside, nil, true, false, false},
		{"tracks a fork", with(func(c *backend.DiffStats) { c.Upstream = "fork/x" }), outside, nil, true, false, false},
		{"tracks the base", with(func(c *backend.DiffStats) { c.Upstream = "origin/main" }), outside, nil, true, false, false},
		{"something to push", with(func(c *backend.DiffStats) { c.Ahead = 1 }), outside, nil, true, false, false},
		{"behind", with(func(c *backend.DiffStats) { c.Behind = 1 }), outside, nil, true, false, false},
		{"no default branch known", published, nil, nil, true, false, false},
		{"nothing outside the base", published, inside, nil, true, false, false},
		{"one open", published, outside, open, true, false, true},
		{"open, with more to push", with(func(c *backend.DiffStats) { c.Ahead = 1 }), outside, open, true, false, true},
		{"merged with more commits", published, outside, merged, true, true, false},
		{"merged, nothing more", published, inside, merged, true, false, true},
	} {
		create, number := gitPRWants(tc.cur, tc.base, tc.pr, tc.read)
		if create != tc.create || number != tc.number {
			t.Errorf("%s: create %v number %v", tc.name, create, number)
		}
	}
}

// gitPRFake answers the pull request calls beside gitWorkBackend's.
type gitPRFake struct {
	gitWorkBackend
	mu        sync.Mutex
	form      backend.PullRequestForm
	submitErr string
	writeErr  string
	// hold, when set, keeps a submit or a write waiting until closed.
	hold chan struct{}
}

func (f *gitPRFake) answer(method string, body []byte) (int, any, bool) {
	f.mu.Lock()
	form, submitErr, writeErr, hold := f.form, f.submitErr, f.writeErr, f.hold
	f.mu.Unlock()
	switch method {
	case "project.PullRequestForm":
		if strings.Contains(string(body), `"base":"release"`) {
			form.Base, form.Commits = "release", 1
		}
		return http.StatusOK, form, true
	case "project.SubmitPullRequest":
		if hold != nil {
			<-hold
		}
		if submitErr != "" {
			return http.StatusInternalServerError, map[string]string{"error": submitErr}, true
		}
		return http.StatusOK, backend.NewPullRequest{Number: 1280}, true
	case "project.GitWritePullRequest":
		if hold != nil {
			<-hold
		}
		if writeErr != "" {
			return http.StatusInternalServerError, map[string]string{"error": writeErr}, true
		}
		return http.StatusOK, backend.GitWrittenPullRequest{Title: "Show the docs", Body: "Written.", Read: 3, Total: 3}, true
	}
	return 0, nil, false
}

// gitPRRig is the panel over a published branch of three commits.
type gitPRRig struct {
	*frameRig
	b     *gitPRFake
	g     *gitPanel
	in    gitPanelInput
	shown []int
}

func newGitPRRig(t *testing.T, size image.Point) *gitPRRig {
	t.Helper()
	b := &gitPRFake{form: backend.PullRequestForm{Base: "main", Bases: []string{"main", "release"}, Commits: 3}}
	b.other, b.committed = b.answer, true
	rig := &gitPRRig{frameRig: newFrameRig(size, nil), b: b}
	var root ui.Root
	rig.g = newGitPanel(t.Context(), b.client(t), &root, rig.invalidate, func(ui.Toast) {}, "monospace", 12)
	rig.g.showPR = func(number int, _ string) { rig.shown = append(rig.shown, number) }
	rig.in = gitPanelInput{path: "/repo", forge: api.ForgeGitHub, prRead: true,
		base: &backend.BaseStatus{Base: "origin/main", Ahead: 3},
		cur:  backend.DiffStats{Branch: "fix/lsp", Upstream: "origin/fix/lsp", Head: "aaaaaaaaaaaa"}}
	rig.draw = func(gtx C, th *ui.Theme) {
		root.Layout(gtx, func(gtx C) D {
			rig.g.layout(gtx, th, rig.in)
			return D{Size: gtx.Constraints.Max}
		})
	}
	rig.waitFor(t, "first")
	return rig
}

func (r *gitPRRig) click(t *testing.T, label string) {
	t.Helper()
	r.queueClick(r.at(t, label))
	r.settle(t)
}

// open clicks the header's button and waits for the form.
func (r *gitPRRig) open(t *testing.T) *gitPRDraft {
	t.Helper()
	r.click(t, "Create pull request")
	r.waitFor(t, "New pull request")
	d := r.g.pr.draft(gitPRKey{"/repo", "fix/lsp"})
	r.until(t, "the form to load", func() bool { return d.view().loaded })
	r.settle(t)
	return d
}

func (r *gitPRRig) typeInto(t *testing.T, ed event.Tag, text string) {
	t.Helper()
	r.focus(ed)
	r.frame()
	r.typed(text)
	r.settle(t)
}

func TestCreateAPullRequestFromChanges(t *testing.T) {
	r := newGitPRRig(t, image.Pt(1400, 800))
	r.b.form.Template = "## What"
	d := r.open(t)
	src := r.router.Source()
	r.g.open = true
	if !r.g.holdsKeys(layout.Context{Source: src}) || !src.Focused(&d.title) {
		t.Fatal("the panel did not take the keyboard into the title")
	}
	if d.body.Text() != "## What" {
		t.Fatalf("the template did not start the description: %q", d.body.Text())
	}
	r.click(t, "Create")
	if r.b.called("project.SubmitPullRequest") != 0 {
		t.Fatal("created with no title")
	}
	r.typeInto(t, &d.title, `-x "quoted"`)
	r.click(t, "Create")
	var got backend.NewPullRequestOptions
	r.b.asked(t, "project.SubmitPullRequest", &got)
	want := backend.NewPullRequestOptions{Path: "/repo", Branch: "fix/lsp", Base: "main", Title: `-x "quoted"`, Body: "## What"}
	if got != want {
		t.Fatalf("sent %+v", got)
	}
	r.until(t, "the panel to close", func() bool { return !r.g.pr.panel.Opened() })
	if r.g.pr.drafts[gitPRKey{"/repo", "fix/lsp"}] == d {
		t.Fatal("the created draft is still kept")
	}
	// The store brings the number.
	r.in.branchPR = &backend.PullRequest{Number: 1280, State: "OPEN", Title: "t"}
	r.settle(t)
	r.click(t, "#1280")
	if !slices.Equal(r.shown, []int{1280}) {
		t.Fatalf("opened %v", r.shown)
	}
}

func TestCreatingADraft(t *testing.T) {
	r := newGitPRRig(t, image.Pt(1400, 800))
	d := r.open(t)
	r.typeInto(t, &d.title, "t")
	d.draft.Value = true
	r.click(t, "Create")
	var got backend.NewPullRequestOptions
	r.b.asked(t, "project.SubmitPullRequest", &got)
	if !got.Draft {
		t.Fatalf("sent %+v", got)
	}
}

func TestASecondClickCreatesNothing(t *testing.T) {
	r := newGitPRRig(t, image.Pt(1400, 800))
	d := r.open(t)
	r.b.hold = make(chan struct{})
	defer close(r.b.hold)
	r.typeInto(t, &d.title, "t")
	at := r.at(t, "Create")
	for range 3 {
		r.queueClick(at)
		r.frames(2)
		r.press(key.NameReturn)
		r.frames(2)
	}
	r.b.asked(t, "project.SubmitPullRequest", &struct{}{})
	time.Sleep(50 * time.Millisecond)
	if n := r.b.called("project.SubmitPullRequest"); n != 1 {
		t.Fatalf("submitted %d times", n)
	}
}

func TestARefusalKeepsWhatWasTyped(t *testing.T) {
	r := newGitPRRig(t, image.Pt(1400, 800))
	r.b.submitErr = "GitHub refused it: a pull request for fix/lsp already exists."
	d := r.open(t)
	r.typeInto(t, &d.title, "My title")
	r.click(t, "Create")
	r.waitFor(t, r.b.submitErr)
	if d.title.Text() != "My title" {
		t.Fatalf("title %q", d.title.Text())
	}
	r.b.asked(t, "project.RecheckPullRequest", &struct{}{})

	r.press(key.NameEscape)
	r.settle(t)
	if r.g.pr.panel.Opened() {
		t.Fatal("Esc left the panel open")
	}
	// Another branch, another checkout, and back.
	r.in.cur.Branch, r.in.cur.Upstream = "other", "origin/other"
	r.settle(t)
	r.in.path = "/other"
	r.settle(t)
	r.in.path, r.in.cur.Branch, r.in.cur.Upstream = "/repo", "fix/lsp", "origin/fix/lsp"
	r.settle(t)
	if again := r.open(t); again != d || again.title.Text() != "My title" {
		t.Fatalf("the draft was lost: %q", again.title.Text())
	}
}

func TestACommitUnderTheOpenPanelAsksForAPush(t *testing.T) {
	r := newGitPRRig(t, image.Pt(1400, 800))
	d := r.open(t)
	r.typeInto(t, &d.title, "t")
	r.in.cur.Ahead = 1
	r.settle(t)
	r.waitFor(t, "Push first: origin does not have this branch's commits.")
	if r.shows("Create pull request") {
		t.Fatal("still offered over an old head")
	}
	r.click(t, "Create")
	if r.b.called("project.SubmitPullRequest") != 0 {
		t.Fatal("created from an old head")
	}
}

func TestPickingTheBase(t *testing.T) {
	r := newGitPRRig(t, image.Pt(1400, 800))
	d := r.open(t)
	r.click(t, "main")
	r.click(t, "release")
	r.until(t, "the form of release", func() bool { v := d.view(); return v.loaded && v.form.Base == "release" })
	r.typeInto(t, &d.title, "t")
	r.click(t, "Create")
	var got backend.NewPullRequestOptions
	r.b.asked(t, "project.SubmitPullRequest", &got)
	if got.Base != "release" {
		t.Fatalf("base %q", got.Base)
	}
}

func TestManyBasesBringAFilter(t *testing.T) {
	got := gitPRBases([]string{"main", "release/1", "Release/2"}, " release ")
	if !slices.Equal(got, []string{"release/1", "Release/2"}) {
		t.Fatalf("filtered %v", got)
	}
	r := newGitPRRig(t, image.Pt(1400, 800))
	r.b.form.Bases = []string{"main", "b1", "b2", "b3", "b4", "b5", "b6", "b7", "b8", "b9"}
	r.open(t)
	r.click(t, "main")
	r.waitFor(t, "Filter branches")
}

// write clicks the sparkle, which is a bare icon.
func (r *gitPRRig) write(d *gitPRDraft) {
	d.sparkle.Click.Click()
	r.frames(2)
}

func TestTheAgentWritesAndOneUndoBringsBack(t *testing.T) {
	r := newGitPRRig(t, image.Pt(1400, 800))
	d := r.open(t)
	r.typeInto(t, &d.title, "mine")
	r.write(d)
	r.until(t, "the answer", func() bool { return d.title.Text() == "Show the docs" })
	r.settle(t)
	var got api.GitWritePullRequestOptions
	r.b.asked(t, "project.GitWritePullRequest", &got)
	if got.Path != "/repo" || got.Base != "main" || d.body.Text() != "Written." {
		t.Fatalf("asked %+v, body %q", got, d.body.Text())
	}
	r.focus(&d.title)
	r.pressWith("Z", key.ModShortcut)
	r.settle(t)
	if d.title.Text() != "mine" {
		t.Fatalf("one undo left %q", d.title.Text())
	}
}

func TestAnAnswerAfterACancelOrABranchChangeIsDropped(t *testing.T) {
	for name, drop := range map[string]func(r *gitPRRig, d *gitPRDraft){
		"cancel": func(r *gitPRRig, d *gitPRDraft) { r.write(d) },
		"branch": func(r *gitPRRig, _ *gitPRDraft) {
			r.in.cur.Branch, r.in.cur.Upstream = "other", "origin/other"
			r.frames(3)
		},
	} {
		r := newGitPRRig(t, image.Pt(1400, 800))
		d := r.open(t)
		r.b.hold = make(chan struct{})
		r.typeInto(t, &d.title, "mine")
		r.write(d)
		r.b.asked(t, "project.GitWritePullRequest", &struct{}{})
		if !r.shows("Writing from the 3 commits") {
			t.Fatalf("%s: no writing line:\n%s", name, r.drawn())
		}
		drop(r, d)
		close(r.b.hold)
		time.Sleep(50 * time.Millisecond)
		r.in.cur.Branch, r.in.cur.Upstream = "fix/lsp", "origin/fix/lsp"
		r.settle(t)
		if d.title.Text() != "mine" || d.view().writing {
			t.Errorf("%s: a dropped answer landed: %q", name, d.title.Text())
		}
	}
}

func TestAFailedWriteKeepsWhatWasTyped(t *testing.T) {
	r := newGitPRRig(t, image.Pt(1400, 800))
	r.b.writeErr = "no credit"
	d := r.open(t)
	r.typeInto(t, &d.title, "mine")
	r.write(d)
	r.waitFor(t, "Couldn't write it: no credit")
	if d.title.Text() != "mine" {
		t.Fatalf("title %q", d.title.Text())
	}
}

func TestNoSparkleWithoutAPrintMode(t *testing.T) {
	// With no sparkle before it, Draft starts where the fields do.
	draftAt := func(kind string) float32 {
		r := newGitPRRig(t, image.Pt(1400, 800))
		r.in.newKind = kind
		d := r.open(t)
		r.write(d)
		// Draft is not drawn while the agent writes.
		r.until(t, "the write to end", func() bool { return !d.view().writing })
		r.settle(t)
		if wrote := r.b.called("project.GitWritePullRequest") > 0; wrote != (kind != "crush") {
			t.Fatalf("%s: asked to write %v", kind, wrote)
		}
		return r.at(t, "Draft").X
	}
	if with, without := draftAt("claude"), draftAt("crush"); without >= with {
		t.Fatalf("Draft at %v with a writer, %v without", with, without)
	}
}

func TestGitLabSaysMergeRequest(t *testing.T) {
	r := newGitPRRig(t, image.Pt(1400, 800))
	r.in.forge = api.ForgeGitLab
	r.settle(t)
	r.click(t, "Create merge request")
	r.waitFor(t, "New merge request")
	r.press(key.NameEscape)
	r.in.branchPR = &backend.PullRequest{Number: 12, State: "OPEN"}
	r.settle(t)
	if !r.shows("!12") {
		t.Fatalf("want !12:\n%s", r.drawn())
	}
}

func TestThePanelFitsANarrowWindowInEveryLanguage(t *testing.T) {
	t.Cleanup(func() { i18n.SetCurrent(i18n.EN) })
	for _, locale := range i18n.Locales {
		i18n.SetCurrent(locale)
		r := newGitPRRig(t, image.Pt(380, 600))
		r.g.pr.create.Click()
		r.frames(3)
		box := r.g.pr.panel.Box()
		if box.Min.X < 0 || box.Max.X > 380 || box.Dx() == 0 {
			t.Fatalf("%s: panel at %v", locale, box)
		}
	}
}
