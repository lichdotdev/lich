package main

import (
	"context"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"gioui.org/io/key"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/ui"
)

// channelFrames is a window drawing channel c1, whose member is s1, with
// msgs as its thread.
func channelFrames(t *testing.T, msgs ...api.ChannelMessage) (*window, *frameRig, *chatBackend) {
	t.Helper()
	u, r, f := chatFrames(t, api.ViewChat)
	u.channels = newChannelsScreen()
	u.model.channels.set("", []api.Channel{{ID: "c1", ProjectID: "p", Name: "launch", Members: []api.ChannelMember{{SessionID: "s1", Label: "Atlas"}}}})
	u.model.channels.setThread("c1", msgs)
	u.channels.loaded["c1"] = "1"
	u.model.openChannel("c1")
	r.draw = func(gtx C, th *ui.Theme) {
		u.theme = th
		u.root.Layout(gtx, func(gtx C) D {
			if err := u.channelsIsland(gtx); err != nil {
				t.Fatal(err)
			}
			return D{Size: gtx.Constraints.Max}
		})
	}
	return u, r, f
}

// An image pasted into a channel's composer is a card, uploaded under the
// channel's id, and goes with the message Enter posts.
func TestAPastedImageGoesWithTheChannelMessage(t *testing.T) {
	u, r, f := channelFrames(t)
	f.answers = map[string]any{"/drop": map[string]string{"path": "/cfg/dropped/c1/pasted-image.png"}}
	u.chats.readImage = func(context.Context) (clipImage, error) { return clipImage{data: []byte("\x89PNG"), ext: ".png"}, nil }
	p := u.channels.pane("c1")
	r.settle(t)
	r.router.Source().Execute(key.FocusCmd{Tag: &p.editor})
	r.frame()
	r.pasteChord()
	r.clipboardText(t, "")
	waitCards(t, r, p, "/cfg/dropped/c1/pasted-image.png")
	p.editor.SetText("look")
	r.press(key.NameReturn)
	body := f.waitCall(t, "channels.Post")
	if !strings.Contains(body, `"text":"look"`) || !strings.Contains(body, `"path":"/cfg/dropped/c1/pasted-image.png"`) {
		t.Errorf("channels.Post = %s, want the text and the image", body)
	}
	if len(p.attached) != 0 || p.editor.Text() != "" {
		t.Errorf("the composer kept %q and %v after the post", p.editor.Text(), p.attached)
	}
}

// ↑ in an empty channel composer walks back through the person's messages,
// newest first, and leaves the members' out.
func TestChannelHistoryWalksThePersonsMessages(t *testing.T) {
	u, r, _ := channelFrames(t,
		api.ChannelMessage{ID: 1, Kind: api.MessagePost, Text: "first"},
		api.ChannelMessage{ID: 2, Kind: api.MessagePost, Author: "s1", AuthorLabel: "Atlas", Text: "an answer"},
		api.ChannelMessage{ID: 3, Kind: api.MessagePost, Text: "second"},
	)
	p := u.channels.pane("c1")
	r.settle(t)
	r.router.Source().Execute(key.FocusCmd{Tag: &p.editor})
	r.frame()
	for _, want := range []string{"second", "first"} {
		r.press(key.NameUpArrow)
		if got := p.editor.Text(); got != want {
			t.Fatalf("↑ put %q in the box, want %q", got, want)
		}
	}
}

// What is typed in one channel stays there when another is opened.
func TestAChannelKeepsItsDraft(t *testing.T) {
	u, r, _ := channelFrames(t)
	u.model.channels.set("", []api.Channel{{ID: "c1", ProjectID: "p", Name: "launch"}, {ID: "c2", ProjectID: "p", Name: "ops"}})
	u.channels.loaded["c2"] = "1"
	u.channels.pane("c1").editor.SetText("half a thought")
	u.model.openChannel("c2")
	r.frame()
	if got := u.channels.pane("c2").editor.Text(); got != "" {
		t.Errorf("c2 opened holding %q", got)
	}
	u.model.openChannel("c1")
	r.frame()
	if got := u.channels.pane("c1").editor.Text(); got != "half a thought" {
		t.Errorf("c1 came back holding %q", got)
	}
}

// The copy up to a message is the thread's posts and tasks under their
// authors, the person's as You, with each attachment named.
func TestChannelMarkdown(t *testing.T) {
	got := channelMarkdown([]api.ChannelMessage{
		{Kind: api.MessagePost, Text: "look", Files: []string{"/c/shot.png"}},
		{Kind: api.MessageWorked, AuthorLabel: "Atlas", Seconds: 3},
		{Kind: api.MessagePost, AuthorLabel: "Atlas", Text: "seen"},
	})
	for _, want := range []string{"## You", "look", "- shot.png", "## Atlas", "seen"} {
		if !strings.Contains(got, want) {
			t.Errorf("markdown lacks %q:\n%s", want, got)
		}
	}
	if strings.Count(got, "## Atlas") != 1 {
		t.Errorf("a worked line was copied:\n%s", got)
	}
}

// A channel with files and comments, in the composer and in the thread, drawn
// for a look (LICH_SHOT_DIR); it fails only on a frame that cannot draw.
func TestChannelWithFilesShot(t *testing.T) {
	dir := t.TempDir()
	shot := filepath.Join(dir, "shot.png")
	img := image.NewNRGBA(image.Rect(0, 0, 64, 48))
	for i := range img.Pix {
		img.Pix[i] = byte(i)
	}
	out, err := os.Create(shot)
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(out, img); err != nil {
		t.Fatal(err)
	}
	out.Close()
	brief := filepath.Join(dir, "launch-brief.md")
	if err := os.WriteFile(brief, []byte("# brief"), 0o600); err != nil {
		t.Fatal(err)
	}
	u, r, _ := channelFrames(t,
		api.ChannelMessage{ID: 1, Kind: api.MessagePost, Text: "> the login fails\n\nwhy?", Files: []string{shot, brief}, At: 1},
		api.ChannelMessage{ID: 2, Kind: api.MessagePost, Author: "s1", AuthorLabel: "Atlas", Text: "It is `internal/auth/login.go`, see #412.", At: 2},
	)
	p := u.channels.pane("c1")
	p.attached = []backend.Attachment{{Path: shot}, {Path: brief}}
	p.comments = []*chatComment{about("the login fails on Safari", "")}
	p.editor.SetText("and Firefox?")
	r.settle(t)
	writeShot(t, r, "channel-files.png")
}

// "@" in a channel's composer lists its members first, then the checkout's
// paths; picking a member puts "@<label>", the word that wakes it.
func TestTheChannelAtListOffersMembersThenFiles(t *testing.T) {
	u, r, f := channelFrames(t)
	f.answers = map[string]any{api.ProjectTree.Name: pathsListing}
	u.model.projects[0].Path = pathsCheckout
	p := u.channels.pane("c1")
	r.settle(t)
	r.router.Source().Execute(key.FocusCmd{Tag: &p.editor})
	typeIn(r, p, "ask @")
	f.waitCall(t, api.ProjectTree.Name)
	r.settle(t)
	if !r.showsAll("Atlas", "app.go") {
		t.Fatalf("@ lists no member or no path:\n%s", r.drawn())
	}
	typeIn(r, p, "ask @at")
	if !r.shows("Atlas") || r.shows("app.go") {
		t.Fatalf("@at lists more than Atlas:\n%s", r.drawn())
	}
	r.press(key.NameReturn)
	if got := p.editor.Text(); got != "ask @Atlas " {
		t.Errorf("Enter on the member left %q", got)
	}
	if f.callsOf("channels.Post") > 0 {
		t.Error("Enter on the list posted the message")
	}
}

// A member's label may hold a space: the @ list keeps filtering across it
// while a label still holds what was typed, and shuts once none does.
func TestTheChannelAtListFiltersAcrossASpace(t *testing.T) {
	u, r, _ := channelFrames(t)
	u.model.channels.set("", []api.Channel{{ID: "c1", ProjectID: "p", Name: "launch",
		Members: []api.ChannelMember{{SessionID: "s1", Label: "Atlas"}, {SessionID: "s2", Label: "Da Vinci"}}}})
	p := u.channels.pane("c1")
	r.settle(t)
	r.router.Source().Execute(key.FocusCmd{Tag: &p.editor})
	typeIn(r, p, "ask @da v")
	if !r.shows("Da Vinci") || r.shows("Atlas") {
		t.Fatalf("@da v lists no Da Vinci or more than it:\n%s", r.drawn())
	}
	r.settle(t)
	writeShot(t, r, "channel-at-list-space.png")
	r.press(key.NameReturn)
	if got := p.editor.Text(); got != "ask @Da Vinci " {
		t.Errorf("Enter on the member left %q", got)
	}
	typeIn(r, p, "ask @da x")
	if r.shows("Da Vinci") {
		t.Errorf("@da x still lists Da Vinci:\n%s", r.drawn())
	}
}

// The @ list of a channel with a bot and an agent, drawn for a look
// (LICH_SHOT_DIR); it fails only on a frame that cannot draw.
func TestChannelAtListShot(t *testing.T) {
	u, r, f := channelFrames(t)
	f.answers = map[string]any{api.ProjectTree.Name: pathsListing}
	u.model.projects[0].Path = pathsCheckout
	u.model.bots.set("", []api.Bot{{SessionID: "s1", Role: "Review", Look: "mage"}})
	u.model.projects[0].Sessions = append(u.model.projects[0].Sessions, backend.Session{ID: "s2", Kind: "codex"})
	u.model.channels.set("", []api.Channel{{ID: "c1", ProjectID: "p", Name: "launch",
		Members: []api.ChannelMember{{SessionID: "s1", Label: "Atlas"}, {SessionID: "s2", Label: "Bots Engineer"}}}})
	p := u.channels.pane("c1")
	r.settle(t)
	r.router.Source().Execute(key.FocusCmd{Tag: &p.editor})
	typeIn(r, p, "@")
	f.waitCall(t, api.ProjectTree.Name)
	r.settle(t)
	writeShot(t, r, "channel-at-list.png")
}

// A handoff reads as its sender's message, whole, under its face and name,
// with nothing more: the @ in it says who the task went to. Drawn for a look
// (LICH_SHOT_DIR).
func TestAHandoffIsTheSendersMessage(t *testing.T) {
	u, r, _ := channelFrames(t,
		api.ChannelMessage{ID: 1, Kind: api.MessagePost, Text: "Review PR #1336 before the rc.", At: 1},
		api.ChannelMessage{ID: 2, Kind: api.MessageHandoff, Author: "atlas", AuthorLabel: "Atlas", To: "forge", Text: "@Forge review PR #1336.\n\nLook at the thread changes first.", At: 2},
		api.ChannelMessage{ID: 3, Kind: api.MessagePost, Author: "forge", AuthorLabel: "Forge", Text: "On it: two findings so far.", At: 3},
	)
	u.model.projects[0].Sessions = append(u.model.projects[0].Sessions,
		backend.Session{ID: "atlas", Kind: "claude", Label: "Atlas"}, backend.Session{ID: "forge", Kind: "codex", Label: "Forge"})
	u.model.bots.set("", []api.Bot{{SessionID: "atlas", Role: "Team lead", Look: "king"}, {SessionID: "forge", Role: "Review", Look: "mage"}})
	u.model.channels.set("", []api.Channel{{ID: "c1", ProjectID: "p", Name: "launch", Members: []api.ChannelMember{
		{SessionID: "atlas", Label: "Atlas"}, {SessionID: "forge", Label: "Forge"},
	}}})
	r.settle(t)
	if !r.shows("Team lead") {
		t.Errorf("the handoff is not drawn as Atlas's message:\n%s", r.drawn())
	}
	if strings.Contains(r.drawn(), "handed") {
		t.Errorf("the handoff still draws a line of its own:\n%s", r.drawn())
	}
	writeShot(t, r, "channel-handoff.png")
}

// A member's message draws the files it attached as cards under its text, as
// the person's are, onto more rows when they pass the column's width: ten
// cards in a line run past it, and the last ones could not be clicked. Drawn
// for a look (LICH_SHOT_DIR).
func TestAMembersFilesAreDrawnUnderItsMessage(t *testing.T) {
	dir := t.TempDir()
	img := image.NewNRGBA(image.Rect(0, 0, 64, 48))
	for i := range img.Pix {
		img.Pix[i] = byte(i)
	}
	files := make([]string, 10)
	for i := range files {
		files[i] = filepath.Join(dir, "mockup-"+strconv.Itoa(i)+".png")
		out, err := os.Create(files[i])
		if err != nil {
			t.Fatal(err)
		}
		if err := png.Encode(out, img); err != nil {
			t.Fatal(err)
		}
		out.Close()
	}
	u, r, _ := channelFrames(t,
		api.ChannelMessage{ID: 1, Kind: api.MessagePost, Text: "@Atlas show me the mockups", At: 1},
		api.ChannelMessage{ID: 2, Kind: api.MessagePost, Author: "s1", AuthorLabel: "Atlas", Text: "Here they are.", Files: files, At: 2},
	)
	r.settle(t)
	for _, f := range files {
		if _, ok := u.channels.pane("c1").fileCards["2\x00"+f]; !ok {
			t.Errorf("Atlas's message drew no card for %s:\n%s", f, r.drawn())
		}
	}
	writeShot(t, r, "channel-member-files.png")
}

// The checkout's listing is read once for a thread, however many of a
// member's messages are drawn, and again when the thread grows.
func TestAThreadReadsTheCheckoutOnceUntilItGrows(t *testing.T) {
	msgs := []api.ChannelMessage{
		{ID: 1, Kind: api.MessagePost, Author: "s1", AuthorLabel: "Atlas", Text: "First.", At: 1},
		{ID: 2, Kind: api.MessagePost, Author: "s1", AuthorLabel: "Atlas", Text: "Second.", At: 2},
	}
	u, r, f := channelFrames(t, msgs...)
	f.answers = map[string]any{api.ProjectTree.Name: pathsListing}
	u.model.projects[0].Path = pathsCheckout
	links := u.channels.linksOf("c1", "s1")
	listed := func() *chatFiles {
		files, _, _ := links.files.get()
		return files
	}
	waitListing := func(old *chatFiles) {
		t.Helper()
		for deadline := time.Now().Add(5 * time.Second); listed() == old; r.frame() {
			if time.Now().After(deadline) {
				t.Fatal("the listing never landed")
			}
			time.Sleep(time.Millisecond)
		}
	}
	waitListing(nil)
	r.settle(t)
	first, reads := listed(), f.callsOf(api.ProjectTree.Name)
	for range 20 {
		r.frame()
		time.Sleep(time.Millisecond)
	}
	if n := f.callsOf(api.ProjectTree.Name) - reads; n > 0 {
		t.Errorf("20 frames of a still thread read the checkout %d more times", n)
	}
	u.model.channels.setThread("c1", append(msgs, api.ChannelMessage{ID: 3, Kind: api.MessagePost, Text: "And now?", At: 3}))
	waitListing(first)
}

// A bot that moves to another session keeps its face on the messages of a
// thread already read: they name the session it runs in now.
func TestALoadedThreadFollowsABotToItsNewSession(t *testing.T) {
	u, _, _ := channelFrames(t,
		api.ChannelMessage{ID: 1, ChannelID: "c1", Kind: api.MessagePost, Text: "go"},
		api.ChannelMessage{ID: 2, ChannelID: "c1", Kind: api.MessagePost, Author: "s1", AuthorLabel: "Atlas", Text: "done"},
		api.ChannelMessage{ID: 3, ChannelID: "c1", Kind: api.MessagePost, Author: "s9", AuthorLabel: "Other", Text: "ok"},
	)
	events := make(chan backend.Event, 1)
	events <- backendEvent(api.BotMovedEvent.Name, api.BotMoved{From: "s1", To: "s2"})
	close(events)
	u.model.follow(t.Context(), events)
	thread, _ := u.model.channels.thread("c1")
	var authors []string
	for _, m := range thread {
		authors = append(authors, m.Author)
	}
	if want := []string{"", "s2", "s9"}; !slices.Equal(authors, want) {
		t.Errorf("authors = %q, want %q", authors, want)
	}
}

// A member's copy button shows on hover, and Tab reaches it with no pointer
// over the message.
func TestAMembersCopyButtonIsReachedByTheKeyboard(t *testing.T) {
	msg := api.ChannelMessage{ID: 1, ChannelID: "c1", Kind: api.MessagePost, Author: "s1", AuthorLabel: "Atlas", Text: "On it."}
	u, r, _ := channelFrames(t, msg)
	r.settle(t)
	cp := u.channels.pane("c1").copyOf(channelKey(msg))
	for range 20 {
		r.router.MoveFocus(key.FocusForward)
		r.frame()
		if r.router.Source().Focused(&cp.click.Clickable) {
			r.press(key.NameReturn)
			r.frame()
			if _, copied, ok := r.router.WriteClipboard(); !ok || string(copied) != msg.Text {
				t.Fatalf("Enter on the button copied %q", copied)
			}
			return
		}
	}
	t.Fatal("Tab never reached the message's copy button")
}
