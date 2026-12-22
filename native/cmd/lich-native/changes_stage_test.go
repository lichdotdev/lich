package main

import (
	"image"
	"testing"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

// Changes covers the stage, so whatever is put there while it is open has to
// close it, the session, console and editor under it unchanged or not.
func TestWhatIsPutOnTheStageShowsOverChanges(t *testing.T) {
	gtx := layout.Context{Ops: new(op.Ops), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Constraints: layout.Exact(image.Pt(100, 100))}
	for name, c := range map[string]struct {
		before func(u *window)
		put    func(u *window)
	}{
		"a channel":           {put: func(u *window) { u.openChannel("c1") }},
		"the Services screen": {put: func(u *window) { u.toggleServices() }},
		"the Services screen under Changes": {
			before: func(u *window) { u.model.openServices("p") },
			put:    func(u *window) { u.toggleServices() },
		},
		"a service's output": {
			before: func(u *window) { u.model.openConsole("v") },
			put:    func(u *window) { u.applyService(serviceRequest{op: serviceShow, id: "v"}) },
		},
		"another file of the checkout": {
			before: func(u *window) {
				u.model.editors = map[string]editorFiles{"/repo": {nodes: []editorNode{{path: "a"}, {path: "b"}}, on: "a"}}
				u.model.editorOn = "/repo"
			},
			put: func(u *window) { u.applyEditor(sidebarAction{editor: editorRef{"/repo", "b"}}) },
		},
		"a file opened from a card": {put: func(u *window) { u.stageFile("/repo", "", "c.go", func(*fileEditor) {}) }},
		"the tab on screen":         {put: func(u *window) { u.showStripTab("p") }},
		"the session on screen":     {put: func(u *window) { u.openSession("p", "s1") }},
		"lich focus":                {put: func(u *window) { u.focusSession("p", "s1") }},
		"the terminal chord":        {put: func(u *window) { u.hotkeyFocusTerminal(gtx) }},
		"the session's browser":     {put: func(u *window) { u.openBrowser("s1") }},
	} {
		t.Run(name, func(t *testing.T) {
			u, _ := gitFrames(t)
			u.model = newModel(u.client, func() {})
			u.model.projects = []backend.Project{{ID: "p", Path: "/repo", Sessions: []backend.Session{{ID: "s1"}}}}
			u.model.setActiveProject("p")
			u.model.setActive(u.ctx, "s1")
			if c.before != nil {
				c.before(u)
			}
			v := stageView{in: busySession()}
			u.git.open = true
			u.actGit(gtx, v)
			c.put(u)
			u.takeUncover()
			u.actGit(gtx, v)
			if u.git.open {
				t.Fatal("Changes still covers the stage")
			}
		})
	}
}

// A repository git stops answering for leaves Changes where it was, saying so,
// rather than gone and back again by itself.
func TestChangesSaysAFolderStoppedBeingARepository(t *testing.T) {
	u, r := gitFrames(t)
	v := stageView{in: busySession()}
	r.draw = func(gtx C, th *ui.Theme) {
		u.theme = th
		u.root.Layout(gtx, func(gtx C) D {
			u.actGit(gtx, v)
			if u.gitShown(v) {
				u.layoutGit(gtx, v)
			}
			return D{Size: gtx.Constraints.Max}
		})
	}
	u.git.open = true
	r.frame()
	// What the status poll answers for a folder with no repository in it.
	v.in.git = backend.DiffStats{}
	why := i18n.T("diff.reviewPanel.notRepository")
	for _, tab := range []gitTab{gitTabChanges, gitTabHistory} {
		u.git.show(tab)
		r.frame()
		r.frame()
		if !u.gitShown(v) || !r.shows(why) {
			t.Fatalf("tab %d: Changes does not say why it has nothing:\n%s", tab, r.drawn())
		}
		if r.shows(i18n.T("git.sync.publish")) {
			t.Errorf("tab %d: a folder with no repository offers to publish", tab)
		}
	}
}

// Changes off screen, under History or another screen, stops reading the diff.
func TestTheDiffIsReadOnlyOnScreen(t *testing.T) {
	for name, hide := range map[string]func(u *window){
		"History":  func(u *window) { u.git.show(gitTabHistory) },
		"Settings": func(u *window) { u.settings.open = true },
	} {
		t.Run(name, func(t *testing.T) {
			u, r := gitFrames(t)
			review, err := newReviewPanel(u.client, &u.root, new(commentStore), "monospace", 12, r.invalidate, func(ui.Toast) {})
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(review.hidden)
			u.git.review = review
			v := stageView{in: busySession()}
			r.draw = func(gtx C, th *ui.Theme) {
				u.theme = th
				u.root.Layout(gtx, func(gtx C) D {
					u.actGit(gtx, v)
					if u.gitShown(v) {
						u.layoutGit(gtx, v)
					}
					return D{Size: gtx.Constraints.Max}
				})
			}
			reading := func() bool {
				review.feed.mu.Lock()
				defer review.feed.mu.Unlock()
				return review.feed.stop != nil
			}
			u.git.open = true
			r.frame()
			// The panel opens on History until the status counts a file.
			u.git.show(gitTabChanges)
			// The diff's feed starts once the panel has the list of changes.
			for deadline := time.Now().Add(5 * time.Second); !reading() && time.Now().Before(deadline); time.Sleep(time.Millisecond) {
				r.frame()
			}
			if !reading() {
				t.Fatalf("Changes reads no diff:\n%s", r.drawn())
			}
			hide(u)
			r.frame()
			r.frame()
			if reading() {
				t.Error("the diff is still read off screen")
			}
		})
	}
}
