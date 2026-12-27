package main

import (
	"cmp"
	"encoding/json"
	"image"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/unit"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/ui"
)

// gitWorkBackend is a repository with two uncommitted files, a.go in the
// index and b.go not, that records the writes the panel asks for.
type gitWorkBackend struct {
	// diff is what DiffText answers, one changed line of a.go when empty.
	diff string
	// otherDiff is what it answers for /other instead, when set.
	otherDiff string
	// committed leaves GitChanges with no file.
	committed bool
	// other answers the methods a test adds, with their status.
	other func(method string, body []byte) (status int, out any, ok bool)
	mu    sync.Mutex
	calls map[string][]json.RawMessage
}

func (b *gitWorkBackend) clean(committed bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.committed = committed
}

func (b *gitWorkBackend) isClean() bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.committed
}

// gitHeadMessage is the message of the HEAD commit the fake answers with,
// which the panel shows once the commit is opened.
const gitHeadMessage = "the head commit"

func (b *gitWorkBackend) client(t *testing.T) *backend.Client {
	t.Helper()
	b.calls = map[string][]json.RawMessage{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		method := strings.TrimPrefix(r.URL.Path, "/rpc/")
		b.mu.Lock()
		b.calls[method] = append(b.calls[method], body)
		b.mu.Unlock()
		if b.other != nil {
			if status, out, ok := b.other(method, body); ok {
				w.WriteHeader(status)
				_ = json.NewEncoder(w).Encode(out)
				return
			}
		}
		var out any
		switch method {
		case "project.GitRefs":
			out = backend.GitRefs{Head: "aaaaaaaaaaaa", Stamp: "1", Refs: []backend.GitRef{
				{Name: "main", Kind: backend.GitRefLocal, Head: true}, {Name: "feature", Kind: backend.GitRefLocal}}}
		case "project.GitLog":
			out = backend.GitLogPage{Commits: []backend.GitCommit{{Hash: "aaaaaaaaaaaa", Author: "me", Subject: "first", Head: true}}}
		case "project.GitCommitDiff":
			out = b.diff
		case "project.GitChanges":
			if b.isClean() {
				out = backend.GitChanges{}
				break
			}
			out = backend.GitChanges{Files: []backend.GitChange{
				{Path: "a.go", State: api.FileModified, Staged: api.GitStagedAll, Added: 3},
				{Path: "pkg/b.go", State: api.FileUntracked, Added: 7},
			}}
		case "project.GitWriteMessage":
			out = backend.GitWrittenMessage{Message: "feat: write the message", Read: 10, Total: 10}
		case "project.GitCommit":
			out = backend.GitCommitDetail{Hash: "aaaaaaaaaaaa", Author: "me", Message: gitHeadMessage, Files: []backend.GitCommitFile{{Path: "pkg/c.go", Added: 1}}}
		case "project.GitCreateCommit":
			out = "bbbbbbbbbbbb"
		case "project.DiffText":
			if b.otherDiff != "" && strings.Contains(string(body), `"/other"`) {
				out = b.otherDiff
				break
			}
			out = cmp.Or(b.diff, "diff --git a/a.go b/a.go\n--- a/a.go\n+++ b/a.go\n@@ -1 +1 @@\n-x\n+y\n")
		}
		_ = json.NewEncoder(w).Encode(out)
	}))
	t.Cleanup(srv.Close)
	u, _ := url.Parse(srv.URL)
	port, _ := strconv.Atoi(u.Port())
	return backend.New(backend.Runtime{Port: port, Token: "tok"})
}

// asked waits for method to be called and decodes the options it was sent
// last into opts.
func (b *gitWorkBackend) asked(t *testing.T, method string, opts any) {
	t.Helper()
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(time.Millisecond) {
		b.mu.Lock()
		got := b.calls[method]
		b.mu.Unlock()
		if len(got) == 0 {
			continue
		}
		var args []json.RawMessage
		if err := json.Unmarshal(got[len(got)-1], &args); err != nil || len(args) != 1 {
			t.Fatalf("%s sent %s", method, got[len(got)-1])
		}
		if err := json.Unmarshal(args[0], opts); err != nil {
			t.Fatal(err)
		}
		return
	}
	t.Fatalf("%s was never called", method)
}

func TestWithNoSessionTheSparkleAsksTheNewSessionsProvider(t *testing.T) {
	b := &gitWorkBackend{}
	r, _ := gitWorkRig(t, b, nil)
	r.queueClick(gitSparkle(t, r))
	r.frame()
	var got api.GitWriteMessageOptions
	b.asked(t, "project.GitWriteMessage", &got)
	if got != (api.GitWriteMessageOptions{Path: "/repo", Kind: "codex"}) {
		t.Fatalf("asked %+v, want the default provider the window resolved", got)
	}
}

func gitWorkRig(t *testing.T, b *gitWorkBackend, here *sessionView) (*frameRig, *gitPanel) {
	t.Helper()
	r := newFrameRig(image.Pt(1200, 400), nil)
	var root ui.Root
	g := newGitPanel(t.Context(), b.client(t), &root, r.invalidate, func(ui.Toast) {}, "monospace", 12)
	in := gitPanelInput{path: "/repo", here: here, newKind: "codex", cur: backend.DiffStats{Files: 2, Added: 10, Head: "aaaaaaaaaaaa"}}
	r.draw = func(gtx C, th *ui.Theme) {
		root.Layout(gtx, func(gtx C) D {
			g.layout(gtx, th, in)
			return D{Size: gtx.Constraints.Max}
		})
	}
	r.waitFor(t, "a.go")
	return r, g
}

func TestGitPanelOpensOnUncommittedChanges(t *testing.T) {
	r, g := gitWorkRig(t, &gitWorkBackend{}, nil)
	if g.tab() != gitTabChanges {
		t.Fatalf("opened on tab %v, want Changes", g.tab())
	}
	if !r.shows("b.go") || r.shows("first") {
		t.Fatalf("want the files and no history:\n%s", r.drawn())
	}
}

// gitLeftGlyph is the first glyph of name in the left column: the diff at the
// right names its file too.
func gitLeftGlyph(t *testing.T, r *frameRig, name string) f32.Point {
	t.Helper()
	for _, n := range r.nodes() {
		if at := n.Desc.Bounds.Min; n.Desc.Label == name && at.X < r.size.X/4 {
			return f32.Pt(float32(at.X)+2, float32(at.Y)+2)
		}
	}
	t.Fatalf("no %q in the left column:\n%s", name, r.drawn())
	return f32.Point{}
}

// The box left of a file's icon and name.
func gitBoxOf(t *testing.T, r *frameRig, name string) f32.Point {
	t.Helper()
	// The box's middle from the name: its half, the icon and two gaps.
	return gitBoxLeftOf(t, r, name, ui.Space(2)+gitFileIconSide+2*ui.Space(2))
}

func gitBoxLeftOf(t *testing.T, r *frameRig, name string, back unit.Dp) f32.Point {
	t.Helper()
	p := gitLeftGlyph(t, r, name)
	b, ok := r.smallestClickAt(image.Pt(int(p.X)-int(back), int(p.Y)+4))
	if !ok {
		t.Fatalf("no box beside %q:\n%s", name, r.drawn())
	}
	return centre(b)
}

func TestCheckingAFilePutsItInTheIndex(t *testing.T) {
	b := &gitWorkBackend{}
	r, _ := gitWorkRig(t, b, nil)
	r.queueClick(gitBoxOf(t, r, "b.go"))
	r.frame()
	var got api.GitFilesOptions
	b.asked(t, "project.GitStage", &got)
	if got.Path != "/repo" || len(got.Files) != 1 || got.Files[0] != "pkg/b.go" {
		t.Fatalf("staged %+v, want pkg/b.go of /repo", got)
	}
}

func TestUncheckingAFileTakesItOutOfTheIndex(t *testing.T) {
	b := &gitWorkBackend{}
	r, _ := gitWorkRig(t, b, nil)
	r.queueClick(gitBoxOf(t, r, "a.go"))
	r.frame()
	var got api.GitFilesOptions
	b.asked(t, "project.GitUnstage", &got)
	if len(got.Files) != 1 || got.Files[0] != "a.go" {
		t.Fatalf("unstaged %+v, want a.go", got)
	}
}

// gitSparkle is the icon button in the message box's corner, the one square
// clickable under the file list in the left column.
func gitSparkle(t *testing.T, r *frameRig) f32.Point {
	t.Helper()
	side := int(gitWriteSide)
	for _, n := range r.nodes() {
		b := n.Desc.Bounds
		if b.Dx() == side && b.Dy() == side && b.Min.X < r.size.X/2 && b.Min.Y > int(dockHeaderHeight)+int(gitRowHeight)*3 {
			return centre(b)
		}
	}
	t.Fatalf("no sparkle:\n%s", r.drawn())
	return f32.Point{}
}

func TestCommitWaitsForAMessageThenCommitsIt(t *testing.T) {
	b := &gitWorkBackend{}
	r, g := gitWorkRig(t, b, nil)
	r.queueClick(r.glyphAt(t, "Commit 1 file"))
	r.settle(t)
	b.mu.Lock()
	early := len(b.calls["project.GitCreateCommit"])
	b.mu.Unlock()
	if early > 0 {
		t.Fatal("Commit committed with no message")
	}
	g.form.message.SetText("fix: the thing")
	r.settle(t)
	r.queueClick(r.at(t, "Commit 1 file"))
	r.frame()
	var got api.GitCreateCommitOptions
	b.asked(t, "project.GitCreateCommit", &got)
	if got.Path != "/repo" || got.Message != "fix: the thing" {
		t.Fatalf("committed %+v", got)
	}
	for deadline := time.Now().Add(5 * time.Second); g.form.message.Text() != ""; time.Sleep(time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("the message stayed after the commit: %q", g.form.message.Text())
		}
		r.frame()
	}
}

func TestTheSparkleAsksTheSessionsAgentForTheMessage(t *testing.T) {
	b := &gitWorkBackend{}
	here := &sessionView{projectID: "p1"}
	here.ID = "s1"
	r, g := gitWorkRig(t, b, here)
	r.queueClick(gitSparkle(t, r))
	r.frame()
	var got api.GitWriteMessageOptions
	b.asked(t, "project.GitWriteMessage", &got)
	if got != (api.GitWriteMessageOptions{Path: "/repo", ProjectID: "p1", SessionID: "s1", Kind: "codex"}) {
		t.Fatalf("asked %+v", got)
	}
	for deadline := time.Now().Add(5 * time.Second); g.form.message.Text() != "feat: write the message"; time.Sleep(time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("the written message never reached the field: %q", g.form.message.Text())
		}
		r.frame()
	}
}

func TestCheckingEveryFileLeavesConflictsOut(t *testing.T) {
	got := gitStageable([]backend.GitChange{{Path: "a", State: api.FileModified}, {Path: "b", State: api.FileConflict}})
	if len(got) != 1 || got[0] != "a" {
		t.Fatalf("got %v, want only the file with no conflict", got)
	}
}

func TestTheFirstRowChecksEveryFile(t *testing.T) {
	b := &gitWorkBackend{}
	r, _ := gitWorkRig(t, b, nil)
	r.queueClick(gitBoxLeftOf(t, r, "All files", ui.Space(4)))
	r.frame()
	var got api.GitFilesOptions
	b.asked(t, "project.GitStage", &got)
	if len(got.Files) != 2 {
		t.Fatalf("staged %v, want both files", got.Files)
	}
}

// fakeReview is the Review as the list beside it sees it.
type fakeReview struct{ revealed string }

func (f *fakeReview) layoutBody(C, *ui.Theme, dockInput) error { return nil }
func (f *fakeReview) layoutStrip(C, *ui.Theme, dockInput) D    { return D{} }
func (f *fakeReview) layoutActions(C, *ui.Theme) D             { return D{} }
func (f *fakeReview) reading() (int, int)                      { return 1, 1 }
func (f *fakeReview) reveal(path string)                       { f.revealed = path }
func (f *fakeReview) hidden()                                  {}
func (f *fakeReview) holdsKeys(C) bool                         { return false }
func (f *fakeReview) resolverShown(dockInput) bool             { return false }

func TestPickingAChangedFileBringsItUpInTheReview(t *testing.T) {
	r, g := gitWorkRig(t, &gitWorkBackend{}, nil)
	review := new(fakeReview)
	g.review = review
	r.settle(t)
	r.click(t, gitLeftGlyph(t, r, "b.go"))
	if g.form.open != "pkg/b.go" || review.revealed != "pkg/b.go" {
		t.Fatalf("lit %q, revealed %q; want the file clicked", g.form.open, review.revealed)
	}
}

func TestChangedFilesStandUnderTheirFolders(t *testing.T) {
	files := []backend.GitChange{{Path: "a/b/y.go"}, {Path: "a/x.go"}, {Path: "a/z.go"}, {Path: "root.md"}}
	got := gitChangeRows(files)
	want := []gitChangeRow{{file: -1}, {file: 3}, {folder: "a", file: -1}, {file: 1}, {file: 2}, {folder: "a/b", file: -1}, {file: 0}}
	if !slices.Equal(got, want) {
		t.Errorf("rows %+v, want %+v", got, want)
	}
}

func TestTheDiffStandsInTheListsOrder(t *testing.T) {
	// git's own order, the repository's paths.
	files := []backend.GitChange{{Path: "a/b/y.go"}, {Path: "a/x.go"}, {Path: "main.go"}, {Path: "pkg/c.go", State: api.FileConflict}, {Path: "z.go"}}
	var list []string
	for _, r := range gitChangeRows(files) {
		if r.file >= 0 {
			list = append(list, files[r.file].Path)
		}
	}
	diff := []string{"a/b/y.go", "a/x.go", "main.go", "pkg/c.go", "z.go"}
	conflictsFirst(diff, []string{"pkg/c.go"})
	want := []string{"pkg/c.go", "main.go", "z.go", "a/x.go", "a/b/y.go"}
	if !slices.Equal(list, want) || !slices.Equal(diff, want) {
		t.Errorf("list %q, diff %q, want both %q", list, diff, want)
	}
}

// A checkout on Windows names its root folder, not its whole path.
func TestTheRootFolderIsNamedUnderEitherSeparator(t *testing.T) {
	r := newFrameRig(image.Pt(1200, 400), nil)
	var root ui.Root
	g := newGitPanel(t.Context(), (&gitWorkBackend{}).client(t), &root, r.invalidate, func(ui.Toast) {}, "monospace", 12)
	in := gitPanelInput{path: `C:\src\repo`, cur: backend.DiffStats{Files: 2, Head: "aaaaaaaaaaaa"}}
	r.draw = func(gtx C, th *ui.Theme) {
		root.Layout(gtx, func(gtx C) D {
			g.layout(gtx, th, in)
			return D{Size: gtx.Constraints.Max}
		})
	}
	r.waitFor(t, "a.go")
	if !r.shows("repo") {
		t.Fatalf("the root's files stand under no folder name:\n%s", r.drawn())
	}
}

func TestAFolderHoldingAConflictGoesUpWhole(t *testing.T) {
	files := []backend.GitChange{{Path: "CHANGELOG.md"}, {Path: "cmd/a.go"}, {Path: "cmd/b.go", State: api.FileConflict}, {Path: "docs/c.md"}}
	diff := []string{"CHANGELOG.md", "cmd/a.go", "cmd/b.go", "docs/c.md"}
	conflictsFirst(diff, []string{"cmd/b.go"})
	var list, folders []string
	for _, r := range gitChangeRows(files) {
		if r.file >= 0 {
			list = append(list, files[r.file].Path)
			continue
		}
		folders = append(folders, r.folder)
	}
	want := []string{"cmd/b.go", "cmd/a.go", "CHANGELOG.md", "docs/c.md"}
	if !slices.Equal(list, want) || !slices.Equal(diff, want) {
		t.Errorf("list %q, diff %q, want both %q", list, diff, want)
	}
	if said := []string{"cmd", "", "docs"}; !slices.Equal(folders, said) {
		t.Errorf("folders %q, want each once: %q", folders, said)
	}
}
