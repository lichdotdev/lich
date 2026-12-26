package main

import (
	"fmt"
	"image/color"
	"slices"
	"testing"
	"time"

	"gioui.org/layout"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/ui"
)

// The files of a turn hang under its message, shut: a head for several, the
// line itself for one. A click opens the card and then a file, whose diff is
// read then, with a line saying when lich kept only part of it.
func TestAChannelShowsTheFilesATurnChanged(t *testing.T) {
	u, r, f := channelFrames(t,
		api.ChannelMessage{ID: 1, Author: "s1", AuthorLabel: "Atlas", Kind: api.MessagePost, Text: "Done.", At: 100},
		api.ChannelMessage{ID: 2, Author: "s1", AuthorLabel: "Atlas", Kind: api.MessageWorked, Seconds: 30, At: 100,
			Changes: []api.ChannelChange{{Path: "site/a.css", Added: 2, Removed: 1}, {Path: "site/b.css", Added: 1}}},
	)
	f.answers = map[string]any{api.ChannelsDiff.Name: api.ChannelDiff{Diffs: []string{"--- a/site/a.css\n+++ b/site/a.css\n@@ -1 +1 @@\n-x\n+y\n"}, Cut: true}}
	r.settle(t)
	if !r.shows("Changed 2 files") || r.shows("a.css") {
		t.Fatalf("the card does not start shut:\n%s", r.drawn())
	}
	r.clickLabel(t, "Changed 2 files")
	r.settle(t)
	if !r.showsAll("a.css", "b.css") {
		t.Fatalf("the card did not open:\n%s", r.drawn())
	}
	if _, read := u.channels.diffs.get(channelFileKey{"c1", 2, "site/a.css"}); read {
		t.Error("a diff was read before its row opened")
	}
	r.clickLabel(t, "a.css")
	r.until(t, "the diff read", func() bool { _, ok := u.channels.diffs.get(channelFileKey{"c1", 2, "site/a.css"}); return ok })
	r.settle(t)
	if !r.shows("lich kept only the start of this diff") {
		t.Errorf("a cut diff does not say so:\n%s", r.drawn())
	}
}

// Two bots share the project's checkout. A file Forge changed opens under
// Forge, though its seat did the work and the sidebar lists no seat.
func TestAChangedFileOpensUnderTheBotThatChangedIt(t *testing.T) {
	u, r, f := channelFrames(t,
		api.ChannelMessage{ID: 1, Author: "forge", AuthorLabel: "Forge", Kind: api.MessagePost, Text: "Done.", At: 100},
		api.ChannelMessage{ID: 2, Author: "forge", AuthorLabel: "Forge", Kind: api.MessageWorked, Seconds: 30, At: 100,
			Changes: []api.ChannelChange{{Path: "app.go", Added: 1}}},
	)
	f.answers = map[string]any{api.ProjectTree.Name: pathsListing}
	u.model.projects = []backend.Project{{ID: "p", Path: pathsCheckout, ActiveSessionID: "atlas", Sessions: []backend.Session{
		{ID: "atlas", Kind: "claude", Label: "Atlas"}, {ID: "forge", Kind: "claude", Label: "Forge"}, {ID: "forge-seat", Kind: "claude", Label: "Forge #launch"},
	}}}
	u.model.bots.set("", []api.Bot{{SessionID: "atlas"}, {SessionID: "forge"}})
	u.model.channels.set("", []api.Channel{{ID: "c1", ProjectID: "p", Name: "launch", Members: []api.ChannelMember{
		{SessionID: "atlas", Label: "Atlas"}, {SessionID: "forge", Label: "Forge", Seat: "forge-seat"},
	}}})
	r.settle(t)
	// opening a session reads its checkout, and its forge, through the model
	u.model.client, u.model.forges = u.client, newForgeStore(u.client, r.invalidate)
	u.dock = &dock{code: &codeTab{toggled: map[string]bool{}}}
	u.terms.linkKeyHeld = true
	r.clickLabel(t, "app.go")
	r.until(t, "the file opened", func() bool { u.takeCodeAsk(); return u.model.editorShown() != "" })
	var under []string
	for _, b := range u.model.sidebarBlocks(sidebarFilter{}).blocks {
		for id := range b.editors {
			under = append(under, id)
		}
	}
	if !slices.Equal(under, []string{"forge"}) {
		t.Errorf("the file hangs under %v, want forge", under)
	}
}

// An older page landing while a card opens leaves it where it was clicked, and
// a card of the page that landed opens like any other.
func TestACardOpensWhileAnOlderPageLands(t *testing.T) {
	worked := func(id int64, at int64, paths ...string) []api.ChannelMessage {
		var changes []api.ChannelChange
		for _, p := range paths {
			changes = append(changes, api.ChannelChange{Path: p, Added: 1})
		}
		return []api.ChannelMessage{
			{ID: id, Author: "s1", AuthorLabel: "Atlas", Kind: api.MessagePost, Text: fmt.Sprintf("Work %d", id), At: at},
			{ID: id + 1, Author: "s1", AuthorLabel: "Atlas", Kind: api.MessageWorked, Seconds: 5, At: at, Changes: changes},
		}
	}
	older, newest := spokenLines(1, api.ChannelPage), spokenLines(203, api.ChannelPage-2)
	old := worked(99, older[98].At, "old/a.go", "old/b.go")
	older = append(older[:98], old...)
	u, r, f := channelFrames(t, append(worked(201, newest[0].At, "new/c.go", "new/d.go", "new/e.go"), newest...)...)
	r.settle(t)
	release := f.holdReads()
	f.answerPage(older)
	threadAt(u, r, 0)
	head := r.boundsOf(t, "Changed 3 files")
	r.click(t, r.at(t, "Changed 3 files"))
	release()
	pageLanded(t, u, r)
	r.settle(t)
	if !r.showsAll("c.go", "d.go", "e.go") {
		t.Fatalf("the card did not open:\n%s", r.drawn())
	}
	if got := r.boundsOf(t, "Changed 3 files"); got.Min.Y != head.Min.Y {
		t.Errorf("the card's head moved from %v to %v", head, got)
	}
	// its row is in the page that landed, above
	u.channels.pane("c1").list.Position = layout.Position{BeforeEnd: true, First: 98}
	r.settle(t)
	r.clickLabel(t, "Changed 2 files")
	r.settle(t)
	if !r.showsAll("a.go", "b.go") {
		t.Errorf("a card of an older page did not open:\n%s", r.drawn())
	}
}

// At the end of a long thread a card, and a diff that takes long to read, open
// under the line clicked. A page landing in the frame the thread is first held
// moves nothing either.
func TestAChannelCardOpensUnderTheClickAtTheThreadsEnd(t *testing.T) {
	for name, pageLands := range map[string]bool{"alone": false, "as a page lands": true} {
		t.Run(name, func(t *testing.T) {
			u, r, f := channelFrames(t, append(spokenLines(101, api.ChannelPage),
				api.ChannelMessage{ID: 201, Author: "s1", AuthorLabel: "Atlas", Kind: api.MessagePost, Text: "Done.", At: bubbleAt(10, 5)},
				api.ChannelMessage{ID: 202, Author: "s1", AuthorLabel: "Atlas", Kind: api.MessageWorked, Seconds: 5, At: bubbleAt(10, 5),
					Changes: []api.ChannelChange{{Path: "c.go", Added: 1}, {Path: "d.go", Added: 1}}},
			)...)
			held := make(chan struct{})
			f.holds = map[string]chan struct{}{api.ChannelsDiff.Name: held}
			f.answers = map[string]any{api.ChannelsDiff.Name: api.ChannelDiff{Diffs: []string{"--- a/d.go\n+++ b/d.go\n@@ -1 +1,3 @@\n-x\n+y\n+z\n+w\n"}}}
			r.settle(t)
			p, ok := u.model.channels.beginOlder("c1", 101)
			if !ok {
				t.Fatal("no read")
			}
			head := r.boundsOf(t, "Changed 2 files").Min.Y
			r.queueClick(r.at(t, "Changed 2 files"))
			r.frame()
			if pageLands {
				u.model.channels.endOlder("c1", p, spokenLines(1, api.ChannelPage), nil)
			}
			r.settle(t)
			if got := r.boundsOf(t, "Changed 2 files").Min.Y; got != head {
				t.Fatalf("the card's head moved from %d to %d", head, got)
			}
			// the rows opened under the fold of the screen; scrolled to them
			u.channels.pane("c1").list.Position.BeforeEnd = false
			r.settle(t)
			r.clickLabel(t, "d.go")
			r.settle(t)
			row := r.boundsOf(t, "d.go").Min.Y
			r.now = r.now.Add(time.Second)
			close(held)
			r.until(t, "the diff drawn", func() bool { r.frame(); _, ok := u.channels.diffs.get(channelFileKey{"c1", 202, "d.go"}); return ok })
			r.settle(t)
			if got := r.boundsOf(t, "d.go").Min.Y; got != row {
				t.Errorf("the row moved from %d to %d as its diff landed", row, got)
			}
		})
	}
}

// loneChange is a thread whose turn changed one file, its line not yet opened.
func loneChange(t *testing.T) (*window, *frameRig, *chatBackend) {
	t.Helper()
	u, r, f := channelFrames(t,
		api.ChannelMessage{ID: 1, Author: "s1", AuthorLabel: "Atlas", Kind: api.MessagePost, Text: "Done.", At: 100},
		api.ChannelMessage{ID: 2, Author: "s1", AuthorLabel: "Atlas", Kind: api.MessageWorked, Seconds: 30, At: 100,
			Changes: []api.ChannelChange{{Path: "a.css", Added: 1, Removed: 1}}},
	)
	f.answers = map[string]any{api.ChannelsDiff.Name: api.ChannelDiff{Diffs: []string{"--- a/a.css\n+++ b/a.css\n@@ -1 +1 @@\n-x\n+y\n"}}}
	r.settle(t)
	return u, r, f
}

func TestAFailedDiffReadIsAskedAgainOnAClickNotEveryFrame(t *testing.T) {
	u, r, f := loneChange(t)
	f.fails = map[string]bool{api.ChannelsDiff.Name: true}
	r.click(t, r.at(t, "a.css"))
	for range 30 {
		time.Sleep(10 * time.Millisecond)
		r.frame()
	}
	if n := f.countCalls(api.ChannelsDiff.Name); n != 1 {
		t.Fatalf("one click asked %d times", n)
	}
	f.mu.Lock()
	f.fails = nil
	f.mu.Unlock()
	r.clickLabel(t, "a.css") // shuts it
	r.clickLabel(t, "a.css")
	r.until(t, "the diff read", func() bool {
		r.frame()
		_, ok := u.channels.diffs.get(channelFileKey{"c1", 2, "a.css"})
		return ok
	})
}

func TestOpeningALoneFileLeavesItsDiffOpen(t *testing.T) {
	for name, open := range map[string]func(*testing.T, *window, *frameRig){
		"arrow": func(t *testing.T, _ *window, r *frameRig) {
			r.hover(r.at(t, "a.css"))
			r.settle(t)
			r.click(t, r.at(t, "Open"))
		},
		"ctrl click": func(t *testing.T, u *window, r *frameRig) {
			u.terms.linkKeyHeld = true
			r.clickLabel(t, "a.css")
		},
	} {
		t.Run(name, func(t *testing.T) {
			u, r, f := loneChange(t)
			r.clickLabel(t, "a.css")
			r.settle(t)
			open(t, u, r)
			r.until(t, "the file looked up", func() bool { return f.countCalls(api.ProjectTree.Name) > 0 })
			r.settle(t)
			if !u.channels.pane("c1").fold("changed:2#a.css").open {
				t.Error("opening the file shut its diff")
			}
		})
	}
}

// In light the well is lost on the card, so a diff inside one is edged, in the
// channel as in the chat.
func TestADiffInACardIsEdgedInLight(t *testing.T) {
	const diff = "--- a/x.go\n+++ b/x.go\n@@ -1 +1 @@\n-a\n+b\n"
	for name, open := range map[string]func(*testing.T) *frameRig{
		"channel": func(t *testing.T) *frameRig {
			u, r, f := channelFrames(t,
				api.ChannelMessage{ID: 1, Author: "s1", AuthorLabel: "Atlas", Kind: api.MessagePost, Text: "Done.", At: 100},
				api.ChannelMessage{ID: 2, Author: "s1", AuthorLabel: "Atlas", Kind: api.MessageWorked, Seconds: 30, At: 100,
					Changes: []api.ChannelChange{{Path: "x.go", Added: 1, Removed: 1}}},
			)
			f.answers = map[string]any{api.ChannelsDiff.Name: api.ChannelDiff{Diffs: []string{diff}}}
			r.clickLabel(t, "x.go")
			r.until(t, "the diff read", func() bool {
				r.frame()
				_, ok := u.channels.diffs.get(channelFileKey{"c1", 2, "x.go"})
				return ok
			})
			return r
		},
		"chat": func(t *testing.T) *frameRig {
			u, r, _ := chatFrames(t, api.ViewChat)
			u.model.chat.history("s1", []backend.ChatItem{turnItem(1, "u", api.ItemUser, 1),
				turnEdit(1, "e1", "/x.go", api.ToolDone, 2), turnEdit(1, "e2", "/y.go", api.ToolDone, 3),
				turnItem(1, "a", api.ItemAgent, 4)})
			r.clickLabel(t, "x.go")
			return r
		},
	} {
		t.Run(name, func(t *testing.T) {
			r := open(t)
			r.theme.Palette, r.theme.Surface = ui.Light, ui.Light.Background
			r.settle(t)
			img := renderRig(t, r)
			row := labelBox(t, r, "x.go")
			seen := map[color.RGBA]bool{}
			for y := row.Min.Y + 24; y < row.Min.Y+64; y++ {
				for x := row.Min.X; x < row.Min.X+400; x++ {
					seen[img.RGBAAt(x, y)] = true
				}
			}
			for what, c := range map[string]color.NRGBA{"the white well": ui.Light.Popover, "its edge": ui.Light.Border} {
				if !seen[color.RGBA{c.R, c.G, c.B, 255}] {
					t.Errorf("the diff's box wears no %s", what)
				}
			}
		})
	}
}
