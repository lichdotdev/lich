//go:build !windows

package chat

import (
	"encoding/base64"
	"slices"
	"strings"
	"testing"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/internal/providers"
)

// promptWith sends text with files attached, and waits for its turn to end.
func (r *rig) promptWith(text string, files ...string) {
	r.t.Helper()
	att := make([]api.DropAttachment, len(files))
	for i, f := range files {
		att[i] = api.DropAttachment{Path: f}
	}
	if _, err := r.svc.Prompt(r.t.Context(), api.ChatPromptOptions{ID: "s1", Text: text, Attachments: att}); err != nil {
		r.t.Fatalf("Prompt: %v", err)
	}
	r.turnEnd(0)
}

// The person's message shows the files it attached, whatever went to the
// agent.
func (r *rig) wantUserFiles(files ...string) {
	r.t.Helper()
	if it := r.mustItem(api.ItemUser, "hi"); it.Text != "hi" || !slices.Equal(it.Files, files) {
		r.t.Errorf("person's message = %+v, want hi with %v", it, files)
	}
}

// Claude Code gets an image as an image block beside the text.
func TestClaudeChatSendsAnImageBlock(t *testing.T) {
	r := newChat(t, providers.Claude)
	shot := writeAttachment(t, "shot.png", pngHead)
	r.promptWith("hi", shot)
	log := r.fakeLog()
	if !strings.Contains(log, `{"text":"hi","type":"text"}`) || !strings.Contains(log, `"media_type":"image/png"`) ||
		!strings.Contains(log, base64.StdEncoding.EncodeToString(pngHead)) {
		t.Errorf("no text and image blocks reached Claude Code: %q", log)
	}
	r.wantUserFiles(shot)
}

// Codex gets an image as a localImage item it reads itself.
func TestCodexChatSendsALocalImage(t *testing.T) {
	r := newCodexChat(t)
	shot := writeAttachment(t, "shot.png", pngHead)
	r.promptWith("hi", shot)
	starts := r.turnStarts()
	if len(starts) != 1 || !strings.Contains(starts[0], `{"path":"`+shot+`","type":"localImage"}`) {
		t.Errorf("turn/start = %q, want a localImage of %s", starts, shot)
	}
	r.wantUserFiles(shot)
}

// An ACP agent whose initialize says nothing of images gets an image as its
// path in the text.
func TestACPChatWithoutImagesSendsThePath(t *testing.T) {
	r := newChat(t, providers.OMP)
	shot := writeAttachment(t, "shot.png", pngHead)
	r.promptWith("hi", shot)
	if log := r.fakeLog(); !strings.Contains(log, `"text":"hi\n\n`+shot+`"`) || strings.Contains(log, `"type":"image"`) {
		t.Errorf("session/prompt = %q, want the path in the text", log)
	}
	r.wantUserFiles(shot)
}

// Crush refuses a prompt with no text as empty, so an image alone goes as its
// path even to a model that takes images; beside text it is a block.
func TestCrushChatSendsAnImageAloneAsItsPath(t *testing.T) {
	c := &chatSession{kind: providers.Crush}
	d := newACPDriver(c, nil)
	d.images = true
	shot := attachedImage{path: "/x/shot.png", mime: "image/png", data: pngHead}
	if got := d.content(message{images: []attachedImage{shot}}); len(got) != 1 || got[0]["type"] != "text" || !strings.Contains(got[0]["text"], shot.path) {
		t.Errorf("an image alone went as %v", got)
	}
	if got := d.content(message{text: "look", images: []attachedImage{shot}}); len(got) != 2 || got[1]["type"] != "image" {
		t.Errorf("an image beside text went as %v", got)
	}
}

// A message the relay hands a chat (a channel's wake) carries its files as the
// person's prompt does, on each of the three chat protocols.
func TestTakeCarriesFilesAsAPromptDoes(t *testing.T) {
	for _, tc := range []struct {
		name string
		open func(*testing.T) *rig
		sent func(r *rig, shot string) bool
	}{
		{providers.Claude, func(t *testing.T) *rig { return newChat(t, providers.Claude) }, func(r *rig, _ string) bool {
			log := r.fakeLog()
			return strings.Contains(log, `"media_type":"image/png"`) && strings.Contains(log, base64.StdEncoding.EncodeToString(pngHead))
		}},
		{providers.Codex, newCodexChat, func(r *rig, shot string) bool {
			starts := r.turnStarts()
			return len(starts) == 1 && strings.Contains(starts[0], `{"path":"`+shot+`","type":"localImage"}`)
		}},
		{providers.OMP, func(t *testing.T) *rig { return newChat(t, providers.OMP) }, func(r *rig, shot string) bool {
			return strings.Contains(r.fakeLog(), `"text":"hi\n\n`+shot+`"`)
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := tc.open(t)
			shot := writeAttachment(t, "shot.png", pngHead)
			if _, err := r.svc.Take("s1", "hi", []api.DropAttachment{{Path: shot}}); err != nil {
				t.Fatalf("Take: %v", err)
			}
			r.eventually("the image sent", func() bool { return tc.sent(r, shot) })
			r.wantUserFiles(shot)
		})
	}
}

// A file the chat cannot read refuses the relayed message, as it does a prompt.
func TestTakeRefusesAFileItCannotRead(t *testing.T) {
	r := newChat(t, providers.Claude)
	if _, err := r.svc.Take("s1", "hi", []api.DropAttachment{{Path: "/nonexistent/gone.png"}}); err == nil {
		t.Fatal("Take sent a message whose file is gone")
	}
}
