package main

import (
	"path/filepath"
	"testing"
	"time"

	"gioui.org/io/key"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

// withLinkMenu draws the link menu over the rig's session, as the window's
// body does.
func withLinkMenu(u *window, r *frameRig) {
	draw := r.draw
	r.draw = func(gtx C, th *ui.Theme) {
		defer u.layoutLinkMenu(gtx)
		draw(gtx, th)
	}
}

// A right press on a file of an answer opens its menu alone, not the
// message's: Copy path takes the whole path.
func TestAFilesMenuCopiesItsWholePath(t *testing.T) {
	u, r, _ := pathFrames(t, "Edit `client.go` now.")
	withLinkMenu(u, r)
	at, ok := handOver(t, r, 0)
	if !ok {
		t.Fatalf("no hand over the file:\n%s", r.drawn())
	}
	r.rightClick(at)
	r.frames(3)
	for _, label := range []string{i18n.T("chat.links.open"), i18n.T("chat.links.showInCode"), i18n.T("chat.links.copyPath")} {
		if !r.shows(label) {
			t.Fatalf("the menu has no %q:\n%s", label, r.drawn())
		}
	}
	// under the line of the name, which it does not cover
	if popups := u.root.Popups(); len(popups) != 1 || popups[0].Box.Min.Y <= int(at.Y) || popups[0].Box.Min.Y > int(at.Y)+40 {
		t.Errorf("menu at %v for a press at %v", popups, at)
	}
	if r.shows(i18n.T("chat.copy.menu.upToHere")) {
		t.Errorf("the message's menu opened too:\n%s", r.drawn())
	}
	r.click(t, r.glyphAt(t, i18n.T("chat.links.copyPath")))
	r.frames(2)
	want := filepath.Join(pathsCheckout, "youtrack", "api", "client.go")
	if got := r.copiedText(); got != want {
		t.Errorf("copied %q, want %q", got, want)
	}
	if u.codeAsk.Load() != nil {
		t.Error("the right press opened the file")
	}
}

func TestShowInCodeUnfoldsToTheFileAndMarksIt(t *testing.T) {
	u, r, _ := pathFrames(t, "Edit `youtrack/api/client.go` now.")
	u.dock = &dock{code: &codeTab{toggled: map[string]bool{}}}
	u.model.activeProject, u.model.active = "p", "s1" // the session on screen
	withLinkMenu(u, r)
	at, ok := handOver(t, r, 0)
	if !ok {
		t.Fatalf("no hand over the file:\n%s", r.drawn())
	}
	r.rightClick(at)
	r.frames(3)
	r.click(t, r.glyphAt(t, i18n.T("chat.links.showInCode")))
	if u.dock.tab != dockCode || u.dock.code.selected != "youtrack/api/client.go" || !u.dock.code.toggled["youtrack/api"] {
		t.Errorf("tab %v, marked %q, unfolded %v", u.dock.tab, u.dock.code.selected, u.dock.code.toggled)
	}
}

// The listing read is kept while the next one is on its way, so no name turns
// back into code as the answer grows.
func TestTheNamesStayWhileTheListingIsReadAgain(t *testing.T) {
	u, r, _ := pathFrames(t, "Edit `app.go` now.")
	u.model.chat.apply(api.ChatItemUpdate{SessionID: "s1", Item: backend.ChatItem{ID: "a2", Kind: api.ItemAgent, Turn: 1, Text: "more"}})
	r.frame()
	if files, _, _ := u.chats.pane("s1").files.get(); files == nil {
		t.Error("the listing was dropped while read again")
	}
}

// A click on a picture's name shows it on the picture screen, not in the
// editor.
func TestAPictureNamedInAnAnswerOpensItsScreen(t *testing.T) {
	u, r, f := pathFrames(t, "See `wide.png`")
	f.mu.Lock()
	f.answers = map[string]any{api.ProjectTree.Name: api.FileListing{Files: []string{"wide.png"}}}
	f.mu.Unlock()
	u.model.chat.apply(api.ChatItemUpdate{SessionID: "s1", Item: backend.ChatItem{ID: "a2", Kind: api.ItemAgent, Turn: 1, Text: "more"}})
	p := u.chats.pane("s1")
	for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(time.Millisecond) {
		if files, _, _ := p.files.get(); files != nil && files.listed["wide.png"] {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the listing with the picture never landed")
		}
		r.frame()
	}
	r.frame()
	p.paths.Open("wide.png")
	if !u.viewer.open || u.viewer.current().name() != "wide.png" || u.codeAsk.Load() != nil {
		t.Errorf("open %v; the picture screen should show wide.png alone", u.viewer.open)
	}
}

// A changed file's row shows, under the pointer, the arrow that opens the file;
// the row's own click still opens its diff.
func TestAChangedFilesArrowOpensItAndItsRowTheDiff(t *testing.T) {
	u, r, f := chatFrames(t, api.ViewChat)
	f.answers = map[string]any{api.ProjectTree.Name: api.FileListing{Files: []string{"app/page.tsx"}}}
	u.model.projects[0].Path = pathsCheckout
	u.model.chat.history("s1", []backend.ChatItem{
		{ID: "u1", Kind: api.ItemUser, Turn: 1, Text: "go"},
		{ID: "e1", Kind: api.ItemTool, Turn: 1, Tool: &backend.ChatToolCall{Name: "Edit", Title: "/repo/app/page.tsx", State: api.ToolDone, Diff: editDiff}},
	})
	r.settle(t)
	open := i18n.T("chat.links.open")
	if r.shows(open) {
		t.Fatalf("the arrow shows with no pointer on the row:\n%s", r.drawn())
	}
	r.hover(r.at(t, "page.tsx"))
	r.frame()
	fold := u.chats.pane("s1").fold("edit:changed:1#app/page.tsx")
	r.click(t, r.at(t, open))
	if fold.open {
		t.Error("the arrow opened the diff too")
	}
	for deadline := time.Now().Add(5 * time.Second); u.codeAsk.Load() == nil; time.Sleep(time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("the arrow followed nothing")
		}
	}
	r.click(t, r.at(t, "page.tsx"))
	if !fold.open {
		t.Error("the row's click did not open the diff")
	}
}

func TestALinksMenuCopiesItsWholeAddress(t *testing.T) {
	const url = "https://example.com/a/b"
	u, r, _ := pathFrames(t, "See "+url)
	withLinkMenu(u, r)
	at, ok := handOver(t, r, 0)
	if !ok {
		t.Fatalf("no hand over the link:\n%s", r.drawn())
	}
	r.rightClick(at)
	r.frames(3)
	if !r.shows(i18n.T("chat.links.openInBrowser")) || r.shows(i18n.T("chat.links.showInCode")) {
		t.Fatalf("not a link's menu:\n%s", r.drawn())
	}
	r.click(t, r.glyphAt(t, i18n.T("chat.links.copyLink")))
	r.frames(2)
	if got := r.copiedText(); got != url {
		t.Errorf("copied %q, want %q", got, url)
	}
}

// A server's file has no size here: /blob tells none.
func TestASentFilesSizeIsLeftOutOnAServer(t *testing.T) {
	local := writeFile(t, filepath.Join(t.TempDir(), "a.pdf"), "1234")
	if got := fileFacts(local); got != "PDF · 4 B" {
		t.Errorf("a file here says %q", got)
	}
	if got := fileFacts(backend.Key("box", local)); got != "PDF" {
		t.Errorf("a server's file says %q", got)
	}
}

// A click on "app.go:42", plain or with the link key, opens the file on that
// line.
func TestAClickOnAFileAndItsLineOpensOnThatLine(t *testing.T) {
	for name, mods := range map[string]key.Modifiers{"plain": 0, "ctrl": key.ModShortcut} {
		t.Run(name, func(t *testing.T) {
			u, r, _ := pathFrames(t, "Edit `app.go:42` now.")
			u.dock = &dock{code: &codeTab{toggled: map[string]bool{}}}
			u.editors = stageEditors{client: u.model.client, invalidate: func() {}, dirty: u.model.markEditorDirty, saved: func(string) {}, quit: u.closeEditor}
			u.model.activeProject, u.model.active = "p", "s1" // the session on screen
			at, ok := handOver(t, r, mods)
			if !ok {
				t.Fatalf("no hand over the file:\n%s", r.drawn())
			}
			r.clickWith(at, mods)
			for deadline := time.Now().Add(5 * time.Second); u.codeAsk.Load() == nil; time.Sleep(time.Millisecond) {
				if time.Now().After(deadline) {
					t.Fatal("a click on the file opened nothing")
				}
			}
			u.takeCodeAsk()
			f := u.shownEditor()
			if f == nil {
				t.Fatal("no editor on the stage")
			}
			if f.rel != "app.go" || f.line != 42 {
				t.Errorf("opened %s on line %d, want app.go on line 42", f.rel, f.line)
			}
		})
	}
}
