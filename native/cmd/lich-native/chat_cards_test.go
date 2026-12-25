package main

import (
	"context"
	"encoding/json"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"gioui.org/io/key"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

// cardFrames is session s1 drawn as a chat with nothing in it yet, and a
// file, notes.md, written for a card.
func cardFrames(t *testing.T) (*window, *frameRig, *chatBackend, *chatPane, string) {
	t.Helper()
	u, r, f := chatFrames(t, api.ViewChat)
	u.model.client = u.client
	u.model.chat.history("s1", nil)
	r.settle(t)
	notes := writeFile(t, filepath.Join(t.TempDir(), "notes.md"), "# notes")
	return u, r, f, u.chats.pane("s1"), notes
}

// A file's card shows its name, its type and its size, as a sent one's does.
// The contract changed: the composer's square card gave way to the low one.
func TestAFileCardShowsItsNameAndType(t *testing.T) {
	u, r, _, _, notes := cardFrames(t)
	u.chats.attachIn("s1", []backend.Attachment{{Path: notes}})
	r.frames(2)
	if !r.showsAll("notes.md", "MD · "+formatBlobSize(len("# notes"))) {
		t.Errorf("the card does not show its name and type:\n%s", r.drawn())
	}
}

// A card's × takes it off the composer.
func TestACardsCrossTakesItOff(t *testing.T) {
	u, r, _, p, notes := cardFrames(t)
	other := writeFile(t, filepath.Join(t.TempDir(), "plan.txt"), "x")
	u.chats.attachIn("s1", []backend.Attachment{{Path: notes}, {Path: other}})
	r.frames(2)
	card, ok := r.smallestClickAt(r.glyph(t, "notes.md"))
	if !ok {
		t.Fatal("the card takes no click")
	}
	r.click(t, r.smallestClickIn(t, card))
	r.frame()
	if got := filePaths(p.attached); !slices.Equal(got, []string{other}) {
		t.Errorf("cards %q, want plan.txt alone", got)
	}
}

// A message of cards alone goes: drawn sent with its card at once, and handed
// to the agent with the file once the wait is up.
func TestAMessageOfCardsAloneGoesWithThem(t *testing.T) {
	u, r, f, p, notes := cardFrames(t)
	u.chats.attachIn("s1", []backend.Attachment{{Path: notes}})
	r.frame()
	r.press(key.NameReturn)
	if len(p.attached) != 0 {
		t.Errorf("the composer kept the cards: %q", filePaths(p.attached))
	}
	r.now = r.now.Add(time.Second)
	r.frames(3)
	// contract changed: a sent file's card names it whole
	if !r.shows("notes.md") {
		t.Errorf("the message sent does not show its card:\n%s", r.drawn())
	}
	path, _ := json.Marshal(notes) // a Windows path's \ is escaped in the body
	if body := f.waitCall(t, api.ChatPrompt.Name); !strings.Contains(body, `"attachments":[{"path":`+string(path)) {
		t.Errorf("sent %s, want the file attached", body)
	}
}

// Esc in the wait takes the message back with its cards, ahead of a card
// added since.
func TestEscTakesAWaitingMessageBackWithItsCards(t *testing.T) {
	u, r, _, p, notes := cardFrames(t)
	later := writeFile(t, filepath.Join(t.TempDir(), "later.md"), "x")
	u.chats.attachIn("s1", []backend.Attachment{{Path: notes}})
	typeIn(r, p, "read this")
	r.press(key.NameReturn)
	u.chats.attachIn("s1", []backend.Attachment{{Path: later}})
	r.frame()
	r.press(key.NameEscape)
	if p.editor.Text() != "read this" || !slices.Equal(filePaths(p.attached), []string{notes, later}) {
		t.Errorf("box %q with %q, want the message and its card back ahead of the later one", p.editor.Text(), filePaths(p.attached))
	}
}

// A message queued while the agent works keeps its cards, and the turn's end
// sends them.
func TestAQueuedMessageKeepsItsCards(t *testing.T) {
	u, r, f, p := queueFrames(t)
	notes := writeFile(t, filepath.Join(t.TempDir(), "notes.md"), "x")
	u.chats.attachIn("s1", []backend.Attachment{{Path: notes}})
	typeIn(r, p, "also this")
	r.press(key.NameReturn)
	q := u.model.chat.queued("s1")
	if len(q) != 1 || !slices.Equal(filePaths(q[0].files), []string{notes}) || len(p.attached) != 0 {
		t.Fatalf("queue %v, composer %q: want the message with its card queued", q, filePaths(p.attached))
	}
	u.model.flushQueue(context.Background(), api.ChatTurn{SessionID: "s1", StopReason: "end_turn"})
	path, _ := json.Marshal(notes)
	if body := f.waitCall(t, api.ChatPrompt.Name); !strings.Contains(body, string(path)) {
		t.Errorf("the turn's end sent %s, want the card's file", body)
	}
}

// The queue taken back to edit brings its cards into the composer.
func TestEditingTheQueueBringsItsCards(t *testing.T) {
	u, r, _, p := queueFrames(t)
	u.model.chat.enqueue("s1", chatMessage{text: "first", files: []backend.Attachment{{Path: "/a.png"}}})
	u.model.chat.enqueue("s1", chatMessage{files: []backend.Attachment{{Path: "/b.md"}}})
	r.frame()
	r.press(key.NameUpArrow)
	if p.editor.Text() != "first" || !slices.Equal(filePaths(p.attached), []string{"/a.png", "/b.md"}) {
		t.Errorf("box %q with %q, want the queue's text and both cards", p.editor.Text(), filePaths(p.attached))
	}
}

// A click on a card opens the picture screen on its file: its name, its type
// and size for a file that is no image. The contract changed: the dialog left,
// and the path is the name's tooltip.
func TestACardOpensItsFilesScreen(t *testing.T) {
	u, r, _, _, notes := cardFrames(t)
	stage := r.draw
	r.draw = func(gtx C, th *ui.Theme) {
		u.theme = th
		if u.viewer.open {
			u.layoutPicture(gtx, th)
			return
		}
		stage(gtx, th)
	}
	u.chats.attachIn("s1", []backend.Attachment{{Path: notes}})
	r.frames(2)
	r.click(t, r.at(t, "notes.md"))
	r.frames(3)
	if !r.showsAll("notes.md", "MD · "+formatBlobSize(len("# notes")), i18n.T("chat.picture.noPreview")) {
		t.Errorf("the screen does not show the file's name, type and size:\n%s", r.drawn())
	}
}
