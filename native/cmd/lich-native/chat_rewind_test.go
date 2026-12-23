package main

import (
	"image"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/key"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
)

const (
	rewindFirst  = "Show the docs in a tooltip."
	rewindSecond = "Keep it open while the pointer is inside."
	rewindThird  = "Close it on Esc too."
)

// rewindTalk is a conversation of three turns, the second of which edited a
// file.
func rewindTalk() []backend.ChatItem {
	at := func(m int) int64 {
		return int64(m) * time.Minute.Milliseconds()
	}
	return []backend.ChatItem{
		{ID: "user-1", Kind: api.ItemUser, Turn: 1, Text: rewindFirst, At: at(1)},
		{ID: "a1", Kind: api.ItemAgent, Turn: 1, Text: "It asks the server.", At: at(2)},
		{ID: "user-2", Kind: api.ItemUser, Turn: 2, Text: rewindSecond, At: at(3)},
		{ID: "e2", Kind: api.ItemTool, Turn: 2, At: at(4), Tool: &backend.ChatToolCall{Name: "Edit", Title: "x.go", State: api.ToolDone,
			Diff: "--- a/x.go\n+++ b/x.go\n@@ -1 +1 @@\n-old\n+new\n"}},
		{ID: "a2", Kind: api.ItemAgent, Turn: 2, Text: "It stays now.", At: at(5)},
		{ID: "user-3", Kind: api.ItemUser, Turn: 3, Text: rewindThird, At: at(6)},
		{ID: "a3", Kind: api.ItemAgent, Turn: 3, Text: "Esc closes it.", At: at(7)},
	}
}

var rewindTwoFiles = api.ChatRewindPreview{Restorable: true, Files: []string{"/r/a.go", "/r/b.go"}, Insertions: 1, Deletions: 4}

// rewindFrames is s1 on rewindTalk, a chat its backend takes back, whose
// files preview is preview.
func rewindFrames(t *testing.T, preview api.ChatRewindPreview) (*window, *frameRig, *chatBackend, *chatPane) {
	t.Helper()
	u, r, f := chatFramesIn(t, api.ViewChat, image.Pt(720, 860), busySession())
	u.model.chat.rewindKinds = map[string][]string{"": {claudeKind}}
	f.answers = map[string]any{api.ChatRewindFiles.Name: preview, api.ChatHistory.Name: rewindTalk()}
	u.model.chat.history("s1", rewindTalk())
	r.settle(t)
	return u, r, f, u.chats.pane("s1")
}

func openMessageMenu(t *testing.T, r *frameRig, message string) {
	t.Helper()
	r.rightClick(textStart(t, r, labelBox(t, r, message).Min))
	r.frames(3)
}

// openStrip opens Edit from here on message and waits for the files' count.
func openStrip(t *testing.T, r *frameRig, p *chatPane, message string) {
	t.Helper()
	openMessageMenu(t, r, message)
	r.clickMenu(t, i18n.T("chat.rewind.edit"))
	r.until(t, "the count", func() bool { return p.rewind != nil && p.rewind.preview != nil })
	r.playOut()
}

func (r *frameRig) until(t *testing.T, what string, done func() bool) {
	t.Helper()
	for deadline := time.Now().Add(5 * time.Second); !done(); time.Sleep(time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s:\n%s", what, r.drawn())
		}
		r.frame()
	}
}

// playOut runs the motions under way to their end.
func (r *frameRig) playOut() {
	r.frame()
	r.now = r.now.Add(time.Second)
	r.frames(3)
}

func (r *frameRig) confirmRewind(t *testing.T) {
	t.Helper()
	r.clickMenu(t, i18n.T("chat.rewind.edit"))
}

func leavesCount(n int) string { return i18n.T("chat.rewind.leaves", i18n.Args{"count": n}) }

// filesLine is rewindTwoFiles as what changed since, not as what putting it
// back writes.
func filesLine() string {
	return i18n.T("chat.rewind.files", i18n.Args{"count": 2, "added": 4, "deleted": 1})
}

// The menu offers Edit from here only where the backend says the provider goes
// back, dead with its reason while the agent works.
func TestTheMenuOffersEditFromHereWhereTheBackendDoes(t *testing.T) {
	edit := i18n.T("chat.rewind.edit")
	for name, tc := range map[string]struct {
		set   func(u *window)
		shown bool
		why   string
	}{
		"idle":              {func(*window) {}, true, ""},
		"provider cannot":   {func(u *window) { u.model.chat.rewindKinds = map[string][]string{"": {}} }, false, ""},
		"an older backend":  {func(u *window) { u.model.chat.rewindKinds = nil }, false, ""},
		"a turn runs":       {func(u *window) { u.model.chat.turn(api.ChatTurn{SessionID: "s1", Running: true}) }, true, i18n.T("chat.rewind.working")},
		"background's work": {func(u *window) { u.model.backgroundEvent(api.SessionBackground{ID: "s1", Running: true}) }, true, i18n.T("chat.rewind.background")},
	} {
		t.Run(name, func(t *testing.T) {
			u, r, _, p := rewindFrames(t, rewindTwoFiles)
			tc.set(u)
			r.frames(2)
			openMessageMenu(t, r, rewindSecond)
			if !r.shows(i18n.T("chat.copy.menu.upToHere")) {
				t.Fatalf("no menu:\n%s", r.drawn())
			}
			if r.shows(edit) != tc.shown || tc.why != "" && !r.shows(tc.why) {
				t.Fatalf("Edit from here shown = %v, want %v with %q:\n%s", r.shows(edit), tc.shown, tc.why, r.drawn())
			}
			if tc.shown {
				r.clickMenu(t, edit)
				if (p.rewind != nil) != (tc.why == "") {
					t.Errorf("strip open = %v after the click, reason %q", p.rewind != nil, tc.why)
				}
			}
		})
	}
}

// The strip counts the person's messages from the one picked on, and says what
// comes of the files.
func TestTheStripSaysWhatLeaves(t *testing.T) {
	stay, counting := i18n.T("chat.rewind.filesStay"), i18n.T("chat.rewind.counting")
	none := api.ChatRewindPreview{Reason: "No file checkpoint found for this message."}
	for name, tc := range map[string]struct {
		message string
		preview api.ChatRewindPreview
		says    string
		files   string
	}{
		"two messages, files":    {rewindSecond, rewindTwoFiles, leavesCount(2), filesLine()},
		"all, files":             {rewindFirst, rewindTwoFiles, leavesCount(3), filesLine()},
		"the last, none changed": {rewindThird, none, i18n.T("chat.rewind.last"), ""},
		"changed, no way back":   {rewindSecond, none, leavesCount(2), stay},
	} {
		t.Run(name, func(t *testing.T) {
			_, r, _, p := rewindFrames(t, tc.preview)
			openStrip(t, r, p, tc.message)
			if !r.shows(tc.says) {
				t.Errorf("no %q:\n%s", tc.says, r.drawn())
			}
			for _, line := range []string{stay, counting, filesLine()} {
				if r.shows(line) != (line == tc.files) {
					t.Errorf("%q shown = %v, want only %q", line, r.shows(line), tc.files)
				}
			}
		})
	}
}

// What lich and the harness handed the agent is not counted as the person's.
func TestTheStripCountsThePersonsMessagesAlone(t *testing.T) {
	items := append(rewindTalk(), backend.ChatItem{ID: "user-4", Kind: api.ItemUser, Turn: 4,
		Text: "<task-notification>\n<status>completed</status>\n<summary>done</summary>\n</task-notification>"})
	if got := rewindLeaves(items, items[2]); got != leavesCount(2) {
		t.Errorf("%q, want %q", got, leavesCount(2))
	}
}

// Confirmed, the chat drops the message and all after it, and the box holds it
// with its files, unsent, ahead of the draft there.
func TestConfirmingHandsTheMessageToTheBox(t *testing.T) {
	u, r, f, p := rewindFrames(t, rewindTwoFiles)
	f.answers[api.ChatRewind.Name] = api.ChatRewound{Text: rewindSecond, Files: []string{"/tmp/a.png"}}
	typeIn(r, p, "a draft")
	openStrip(t, r, p, rewindSecond)
	r.confirmRewind(t)
	if body := f.waitCall(t, api.ChatRewind.Name); !strings.Contains(body, `"turn":2`) || !strings.Contains(body, `"files":true`) {
		t.Errorf("asked %s, want turn 2 with the files", body)
	}
	r.until(t, "the rewind", func() bool { return p.rewind == nil })
	r.playOut()
	if got := p.editor.Text(); got != rewindSecond+"\n\na draft" {
		t.Errorf("box %q, want the message ahead of the draft", got)
	}
	if len(p.attached) != 1 || p.attached[0].Path != "/tmp/a.png" {
		t.Errorf("box files %+v, want the message's", p.attached)
	}
	if got := chatIDs(u.model.chat.of("s1")); len(got) != 2 {
		t.Errorf("conversation %v, want the first turn alone", got)
	}
	if n := f.callsOf(api.ChatPrompt.Name); n != 0 {
		t.Errorf("the message was sent (%d prompts)", n)
	}
}

// An unchecked box leaves the files alone.
func TestAnUncheckedBoxLeavesTheFiles(t *testing.T) {
	_, r, f, p := rewindFrames(t, rewindTwoFiles)
	openStrip(t, r, p, rewindSecond)
	box := labelBox(t, r, filesLine())
	r.click(t, f32.Pt(float32(box.Min.X-14), float32(box.Min.Y+9)))
	if p.rewind.files.Value {
		t.Fatal("the click missed the box")
	}
	r.confirmRewind(t)
	if body := f.waitCall(t, api.ChatRewind.Name); strings.Contains(body, `"files":true`) {
		t.Errorf("asked %s, want the files left alone", body)
	}
}

// Confirmed while the files are still counted, they stay, and a count landing
// after the click changes nothing; a second click asks nothing more.
func TestACountLandingAfterTheClickAndASecondClick(t *testing.T) {
	_, r, f, p := rewindFrames(t, rewindTwoFiles)
	count, rewind := make(chan struct{}), make(chan struct{})
	f.holds = map[string]chan struct{}{api.ChatRewindFiles.Name: count, api.ChatRewind.Name: rewind}
	letCount, letRewind := sync.OnceFunc(func() { close(count) }), sync.OnceFunc(func() { close(rewind) })
	t.Cleanup(letCount)
	t.Cleanup(letRewind)
	f.answers[api.ChatRewind.Name] = api.ChatRewound{Text: rewindSecond}
	openMessageMenu(t, r, rewindSecond)
	r.clickMenu(t, i18n.T("chat.rewind.edit"))
	r.playOut()
	if !r.shows(i18n.T("chat.rewind.counting")) {
		t.Fatalf("no counting line:\n%s", r.drawn())
	}
	g := r.glyph(t, i18n.T("chat.rewind.edit"))
	at := f32.Pt(float32(g.X), float32(g.Y))
	r.queueClick(at)
	r.queueClick(at)
	r.frames(2)
	if body := f.waitCall(t, api.ChatRewind.Name); strings.Contains(body, `"files":true`) {
		t.Errorf("asked %s before the files were counted", body)
	}
	letCount()
	time.Sleep(20 * time.Millisecond)
	r.click(t, at)
	r.press(key.NameEscape)
	if !p.rewind.asks() || r.shows(filesLine()) {
		t.Errorf("the strip changed under a rewind on its way:\n%s", r.drawn())
	}
	if stay := i18n.T("chat.rewind.filesStay"); !r.shows(stay) || r.shows(i18n.T("chat.rewind.counting")) {
		t.Errorf("the strip does not say the uncounted files stay:\n%s", r.drawn())
	}
	letRewind()
	r.until(t, "the rewind", func() bool { return p.rewind == nil })
	r.playOut()
	if !r.shows(i18n.T("chat.rewind.filesStay")) {
		t.Errorf("the conversation does not say the uncounted files stay:\n%s", r.drawn())
	}
	if n := f.callsOf(api.ChatRewind.Name); n != 1 {
		t.Errorf("%d rewinds asked, want one", n)
	}
}

// Esc and Cancel take the strip away and ask nothing.
func TestTheStripIsCancelled(t *testing.T) {
	for name, cancel := range map[string]func(r *frameRig){
		"Esc":    func(r *frameRig) { r.press(key.NameEscape) },
		"Cancel": func(r *frameRig) { r.clickMenu(t, i18n.T("common.action.cancel")) },
	} {
		_, r, f, p := rewindFrames(t, rewindTwoFiles)
		openStrip(t, r, p, rewindSecond)
		cancel(r)
		r.playOut()
		if p.rewind != nil || r.shows(leavesCount(2)) || f.callsOf(api.ChatRewind.Name) != 0 {
			t.Errorf("%s left the strip up, or asked", name)
		}
	}
}

// A turn that starts with the strip open keeps it from confirming, and the
// files are counted again once it ends.
func TestATurnStartingHoldsTheStrip(t *testing.T) {
	u, r, f, p := rewindFrames(t, rewindTwoFiles)
	openStrip(t, r, p, rewindSecond)
	u.model.chat.turn(api.ChatTurn{SessionID: "s1", Running: true})
	r.frames(2)
	r.confirmRewind(t)
	r.frames(2)
	if p.rewind == nil || p.rewind.busy() {
		t.Fatal("confirmed during a turn")
	}
	u.model.chat.turn(api.ChatTurn{SessionID: "s1", StopReason: "end_turn"})
	r.until(t, "a second count", func() bool { return f.callsOf(api.ChatRewindFiles.Name) == 2 && p.rewind.preview != nil })
	r.playOut()
	r.confirmRewind(t)
	f.waitCall(t, api.ChatRewind.Name)
}

// Unchecked, the files' box stays so when they are counted again.
func TestTheFilesStayUncheckedWhenCountedAgain(t *testing.T) {
	u, r, f, p := rewindFrames(t, rewindTwoFiles)
	openStrip(t, r, p, rewindSecond)
	box := labelBox(t, r, filesLine())
	r.click(t, f32.Pt(float32(box.Min.X-14), float32(box.Min.Y+9)))
	u.model.chat.turn(api.ChatTurn{SessionID: "s1", Running: true})
	r.frames(2)
	u.model.chat.turn(api.ChatTurn{SessionID: "s1", StopReason: "end_turn"})
	r.until(t, "a second count", func() bool { return f.callsOf(api.ChatRewindFiles.Name) == 2 && p.rewind.preview != nil })
	r.playOut()
	r.confirmRewind(t)
	if body := f.waitCall(t, api.ChatRewind.Name); strings.Contains(body, `"files":true`) {
		t.Errorf("asked %s, want the files left alone", body)
	}
}

// A command that comes back is alone in the box, or the draft there would run
// with it; the draft waits, said over the box, and returns once it is empty.
func TestACommandComesBackApartFromTheDraft(t *testing.T) {
	aside := i18n.T("chat.composer.draftAside")
	for name, empty := range map[string]func(r *frameRig, p *chatPane){
		"sent":    func(r *frameRig, _ *chatPane) { r.press(key.NameReturn) },
		"cleared": func(r *frameRig, p *chatPane) { typeIn(r, p, "") },
	} {
		t.Run(name, func(t *testing.T) {
			_, r, f, p := rewindFrames(t, rewindTwoFiles)
			f.answers[api.ChatRewind.Name] = api.ChatRewound{Text: "!ls"}
			typeIn(r, p, "a draft")
			p.attached, p.quotes, p.quoteRows = []backend.Attachment{{Path: "/tmp/a.txt"}}, []string{"quoted"}, make([]chatQuoteRow, 1)
			r.playOut()
			openStrip(t, r, p, rewindSecond)
			r.confirmRewind(t)
			r.until(t, "the rewind", func() bool { return p.rewind == nil })
			r.playOut()
			if p.editor.Text() != "!ls" || len(p.attached)+len(p.quotes) != 0 || !r.shows(aside) {
				t.Fatalf("box %q with %v and %v, want the command alone and the draft said to wait:\n%s", p.editor.Text(), p.attached, p.quotes, r.drawn())
			}
			empty(r, p)
			r.playOut()
			if p.editor.Text() != "a draft" || len(p.attached) != 1 || len(p.quotes) != 1 || r.shows(aside) {
				t.Errorf("box %q with %v and %v, want the draft back", p.editor.Text(), p.attached, p.quotes)
			}
			if name == "sent" {
				if body := f.waitCall(t, api.ChatRunShell.Name); !strings.Contains(body, `"command":"ls"`) {
					t.Errorf("ran %s, want ls alone", body)
				}
			}
		})
	}
}

// With no answer, nothing says how the conversation is: the strip stays, and
// a message found gone later comes back to the box.
func TestARewindThatIsNeverAnswered(t *testing.T) {
	u, r, f, p := rewindFrames(t, rewindTwoFiles)
	f.answers[api.ChatRewind.Name] = "no answer of a rewind's"
	openStrip(t, r, p, rewindSecond)
	r.confirmRewind(t)
	r.until(t, "the failure", func() bool { return p.rewind.unanswered })
	r.playOut()
	if !p.rewind.asks() || p.rewind.busy() || p.editor.Text() != "" {
		t.Fatalf("strip asks = %v, busy = %v, box %q; want it asking again", p.rewind.asks(), p.rewind.busy(), p.editor.Text())
	}
	u.model.chat.history("s1", rewindTalk()[:2])
	r.playOut()
	if p.rewind != nil || p.editor.Text() != rewindSecond {
		t.Errorf("box %q, want the message that went", p.editor.Text())
	}
}

// Another window going back past the message takes the strip away.
func TestTheStripLeavesWithItsMessage(t *testing.T) {
	u, r, _, p := rewindFrames(t, rewindTwoFiles)
	openStrip(t, r, p, rewindThird)
	u.model.chat.history("s1", rewindTalk()[:5])
	r.frames(2)
	if p.rewind != nil {
		t.Error("the strip outlived its message")
	}
}

// Each way a rewind fails is said as far as it is known: refused with nothing
// changed, cut part way, and gone back with the agent or the files left.
func TestEachFailureSaysWhatIsKnown(t *testing.T) {
	stamp := time.UnixMilli(rewindTalk()[2].At).Format(chatClock)
	args := i18n.Args{"provider": claudeKind, "time": stamp}
	notStarted, filesFailed := i18n.T("chat.rewind.notStarted", args), i18n.T("chat.rewind.filesFailed", args)
	for name, tc := range map[string]struct {
		fail    bool
		rewound api.ChatRewound
		says    string
		boxed   bool
	}{
		"refused":     {fail: true, says: i18n.T("chat.rewind.refused", i18n.Args{"reason": "Exec: \"claude\": executable file not found in $PATH"})},
		"part way":    {rewound: api.ChatRewound{Partial: "stale", NotStarted: "exec"}, says: i18n.T("chat.rewind.partial", args) + "\n" + i18n.T("chat.rewind.filesStay")},
		"not started": {rewound: api.ChatRewound{Text: rewindSecond, NotStarted: "exec"}, says: notStarted, boxed: true},
		"files left":  {rewound: api.ChatRewound{Text: rewindSecond, Failed: "no"}, says: filesFailed, boxed: true},
		"both":        {rewound: api.ChatRewound{Text: rewindSecond, Failed: "no", NotStarted: "exec"}, says: notStarted + "\n" + i18n.T("chat.rewind.filesStay"), boxed: true},
	} {
		t.Run(name, func(t *testing.T) {
			u, r, f, p := rewindFrames(t, rewindTwoFiles)
			f.fails = map[string]bool{api.ChatRewind.Name: tc.fail}
			f.answers[api.ChatRewind.Name] = tc.rewound
			openStrip(t, r, p, rewindSecond)
			r.confirmRewind(t)
			r.until(t, "the failure", func() bool { return !p.rewind.asks() })
			r.playOut()
			if !r.shows(tc.says) {
				t.Errorf("no %q:\n%s", tc.says, r.drawn())
			}
			if name == "part way" && r.glyph(t, tc.says).Y < r.glyph(t, "x.go").Y {
				t.Error("the note stands over the files of the turn before it")
			}
			if (p.editor.Text() == rewindSecond) != tc.boxed {
				t.Errorf("box %q, message back = %v", p.editor.Text(), tc.boxed)
			}
			if name == "refused" {
				r.press(key.NameEscape)
				r.playOut()
			} else {
				// The history the backend has every window read again keeps the note.
				u.model.chat.history("s1", rewindTalk()[:2])
				r.playOut()
				if !r.shows(tc.says) {
					t.Error("the note left with the conversation read again")
				}
				u.model.chat.turn(api.ChatTurn{SessionID: "s1", Running: true})
				r.playOut()
			}
			if r.shows(tc.says) {
				t.Error("the line outlived Esc, or the next turn")
			}
		})
	}
}

// A read of the conversation that names another message by the same id is not
// the one picked.
func TestRewindAtTellsARenumberedMessage(t *testing.T) {
	items := rewindTalk()
	other := slices.Clone(items)
	other[2].Text = "another"
	if rewindAt(items, items[2]) != 2 || rewindAt(other, items[2]) != -1 {
		t.Error("a message is told by its id alone")
	}
}

// The strip of a message at the foot of a long conversation opens in view.
func TestTheStripOpensInView(t *testing.T) {
	u, r, _, p := rewindFrames(t, rewindTwoFiles)
	var items []backend.ChatItem
	for range 6 {
		items = append(items, rewindTalk()[:2]...)
	}
	for i := range items {
		items[i].ID, items[i].Turn = items[i].ID+string(rune('a'+i)), i/2+1
	}
	last := backend.ChatItem{ID: "user-9", Kind: api.ItemUser, Turn: 9, Text: rewindThird}
	u.model.chat.history("s1", append(items, last))
	r.playOut()
	openStrip(t, r, p, rewindThird)
	foot := r.glyph(t, i18n.T("chat.rewind.edit"))
	if composer := labelBox(t, r, i18n.T("chat.composer.placeholder", i18n.Args{"provider": claudeKind})); foot.Y > composer.Min.Y {
		t.Errorf("the strip's foot at %v is under the composer at %v", foot, composer)
	}
}

// Who goes back is what the session's own backend lists.
func TestRewindKindsComeFromTheBackend(t *testing.T) {
	f, client := newChatBackend(t)
	f.answers = map[string]any{api.ChatKinds.Name: []string{claudeKind, codexKind}, api.ChatRewindKinds.Name: []string{claudeKind}}
	var s chatStore
	if err := s.loadKinds(t.Context(), client); err != nil {
		t.Fatal(err)
	}
	if !s.rewinds("s1", claudeKind) || s.rewinds("s1", codexKind) || !s.offers("s1", codexKind) {
		t.Errorf("rewinds %v of kinds %v", s.rewindKinds, s.kinds)
	}
}

// In a conversation longer than the view and at its end, the strip opens
// under the message without moving it.
func TestTheStripOpensWithoutMovingItsMessage(t *testing.T) {
	u, r, _, p := rewindFrames(t, rewindTwoFiles)
	items := rewindTalk()
	items[1].Text = strings.Repeat("A line of the answer.\n\n", 40)
	u.model.chat.history("s1", items)
	r.playOut()
	before := r.glyph(t, rewindSecond)
	openStrip(t, r, p, rewindSecond)
	if after := r.glyph(t, rewindSecond); after != before {
		t.Errorf("the message went from %v to %v", before, after)
	}
}
