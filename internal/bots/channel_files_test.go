package bots

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/internal/drop"
)

// filesRig is a channel whose attachments a real drop service keeps.
func filesRig(t *testing.T) (*rig, api.Channel, *drop.Service) {
	t.Helper()
	r, c := channelRig(t, "ada")
	drops := drop.New(t.TempDir(), nil)
	r.SetDrops(drops)
	return r, c, drops
}

// An image the person attaches reaches the woken member's seat as a copy in
// that seat's own copies, which a confined seat reads, and stays on the message.
func TestAnAttachmentReachesTheWokenSeat(t *testing.T) {
	r, c, drops := filesRig(t)
	shot, err := drops.Save(c.ID, "shot.png", strings.NewReader("png"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r.Post(t.Context(), api.ChannelPostOptions{ID: c.ID, Attachments: []api.DropAttachment{{Path: shot}}}); err != nil {
		t.Fatalf("Post: %v", err)
	}
	seat := r.seat(t, c, "ada")
	var got []api.DropAttachment
	eventually(t, "ada's seat handed the image", func() bool {
		r.f.mu.Lock()
		defer r.f.mu.Unlock()
		got = r.f.files[seat]
		return len(got) == 1
	})
	if got[0].Path == shot || filepath.Base(got[0].Path) != "shot.png" || got[0].Notice == "" {
		t.Errorf("seat got %+v, want its own copy of shot.png with its notice", got[0])
	}
	if b, err := os.ReadFile(got[0].Path); err != nil || string(b) != "png" {
		t.Errorf("the seat's copy reads %q (%v)", b, err)
	}
	if msgs := r.thread(t, c); len(msgs) == 0 || len(msgs[0].Files) != 1 || msgs[0].Files[0] != shot {
		t.Errorf("thread = %+v, want the message with its file", msgs)
	}
}

// A path the channel does not hold is refused: an agent calling the RPC cannot
// have lich copy a file of its choosing into a sandboxed seat.
func TestAPostRefusesAFileTheChannelDoesNotHold(t *testing.T) {
	r, c, _ := filesRig(t)
	secret := filepath.Join(t.TempDir(), "id_rsa")
	if err := os.WriteFile(secret, []byte("key"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := r.Post(t.Context(), api.ChannelPostOptions{ID: c.ID, Text: "look", Attachments: []api.DropAttachment{{Path: secret}}})
	if err == nil {
		t.Fatal("Post took a file outside the channel's copies")
	}
	if msgs := r.thread(t, c); len(msgs) != 0 {
		t.Errorf("thread = %+v, want nothing posted", msgs)
	}
}

// Deleting a channel deletes the copies of its attachments.
func TestDeletingAChannelDeletesItsFiles(t *testing.T) {
	r, c, drops := filesRig(t)
	shot, err := drops.Save(c.ID, "shot.png", strings.NewReader("png"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r.DeleteChannel(t.Context(), api.ChannelIDOptions{ID: c.ID}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(shot); !os.IsNotExist(err) {
		t.Errorf("the attachment outlived its channel: %v", err)
	}
}
