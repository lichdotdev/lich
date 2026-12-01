package main

import (
	"encoding/json"
	"image"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"gioui.org/f32"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/ui"
)

// gitWorkBackend is a repository with two uncommitted files, a.go in the
// index and b.go not, that records the writes the panel asks for.
type gitWorkBackend struct {
	mu    sync.Mutex
	calls map[string][]json.RawMessage
}

// gitHeadMessage is the message of the HEAD commit the fake answers with,
// which the panel's detail shows once it has read it.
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
		var out any
		switch method {
		case "project.GitRefs":
			out = backend.GitRefs{Head: "aaaaaaaaaaaa", Stamp: "1", Refs: []backend.GitRef{{Name: "main", Kind: backend.GitRefLocal, Head: true}}}
		case "project.GitLog":
			out = backend.GitLogPage{Commits: []backend.GitCommit{{Hash: "aaaaaaaaaaaa", Author: "me", Subject: "first", Head: true}}}
		case "project.GitChanges":
			out = backend.GitChanges{Files: []backend.GitChange{
				{Path: "a.go", State: api.FileModified, Staged: api.GitStagedAll, Added: 3},
				{Path: "pkg/b.go", State: api.FileUntracked, Added: 7},
			}}
		case "project.GitWriteMessage":
			out = backend.GitWrittenMessage{Message: "feat: write the message", Read: 10, Total: 10}
		case "project.GitCommit":
			out = backend.GitCommitDetail{Hash: "aaaaaaaaaaaa", Author: "me", Message: gitHeadMessage}
		case "project.GitCreateCommit":
			out = "bbbbbbbbbbbb"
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
	if g.selected != gitWorkTree {
		t.Fatalf("selected %q, want the uncommitted changes", g.selected)
	}
	if !r.shows("Uncommitted changes") || !r.shows("b.go") {
		t.Fatalf("the form is not on screen:\n%s", r.drawn())
	}
}

// The box left of a file's name.
func gitBoxOf(t *testing.T, r *frameRig, name string) f32.Point {
	t.Helper()
	p := r.glyphAt(t, name)
	b, ok := r.smallestClickAt(image.Pt(int(p.X)-int(ui.Space(4)), int(p.Y)+4))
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

// gitSparkle is the icon button in the message field's corner, the one
// square clickable under the file list in the detail column.
func gitSparkle(t *testing.T, r *frameRig) f32.Point {
	t.Helper()
	side := int(gitWriteSide)
	for _, n := range r.nodes() {
		b := n.Desc.Bounds
		if b.Dx() == side && b.Dy() == side && b.Min.X > r.size.X/2 && b.Min.Y > int(dockHeaderHeight)+int(gitRowHeight)*3 {
			return centre(b)
		}
	}
	t.Fatalf("no sparkle:\n%s", r.drawn())
	return f32.Point{}
}

func TestCommitWaitsForAMessageThenCommitsIt(t *testing.T) {
	b := &gitWorkBackend{}
	r, g := gitWorkRig(t, b, nil)
	r.queueClick(r.glyphAt(t, "Commit"))
	r.settle(t)
	b.mu.Lock()
	early := len(b.calls["project.GitCreateCommit"])
	b.mu.Unlock()
	if early > 0 {
		t.Fatal("Commit committed with no message")
	}
	g.form.message.SetText("fix: the thing")
	r.settle(t)
	r.queueClick(r.at(t, "Commit"))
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
