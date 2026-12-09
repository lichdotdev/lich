package bots

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/internal/drop"
)

// attachTo wires a real copies folder into r and puts a file in channel c's
// own folder, as the window's upload does.
func attachTo(t *testing.T, r *rig, c api.Channel, name, body string) (*drop.Service, string) {
	t.Helper()
	d := drop.New(t.TempDir(), nil)
	r.SetDrops(d)
	path, err := d.Save(drop.ChannelKey(c.ID), name, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	return d, path
}

// An image the person attaches reaches the member it wakes, on every
// provider, as a copy in its seat's own copies, which a confined seat reads;
// the relay hands it to a chat as an attachment or types it as a path
// (internal/relay). The thread keeps the channel's file.
func TestAnAttachmentReachesTheWokenSeat(t *testing.T) {
	for _, kind := range providerKinds() {
		t.Run(kind, func(t *testing.T) {
			r := newRigOf(t, kind, "ada", "linus")
			c, err := r.SaveChannel(t.Context(), api.SaveChannelOptions{ProjectID: "p1", Name: "launch", First: "ada", Members: []string{"ada", "linus"}})
			if err != nil {
				t.Fatal(err)
			}
			_, shot := attachTo(t, r, c, "shot.png", "png")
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
		})
	}
}

// A channel names only what was attached to it: a path anywhere else, another
// channel's file included, is refused before anything is posted. An agent
// calling the RPC cannot have lich copy a file of its choosing into a sandbox.
func TestAPostRefusesAFileTheChannelDoesNotHold(t *testing.T) {
	r, c := channelRig(t, "ada")
	other, err := r.SaveChannel(t.Context(), api.SaveChannelOptions{ProjectID: "p1", Name: "other", Members: []string{"ada"}})
	if err != nil {
		t.Fatal(err)
	}
	d, _ := attachTo(t, r, c, "shot.png", "x")
	foreign, err := d.Save(drop.ChannelKey(other.ID), "theirs.png", strings.NewReader("x"))
	if err != nil {
		t.Fatal(err)
	}
	secret := filepath.Join(t.TempDir(), "id_rsa")
	if err := os.WriteFile(secret, []byte("key"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{secret, foreign} {
		if _, err := r.Post(t.Context(), api.ChannelPostOptions{ID: c.ID, Text: "look", Attachments: []api.DropAttachment{{Path: path}}}); err == nil {
			t.Errorf("Post took %s", path)
		}
	}
	if msgs := r.thread(t, c); len(msgs) != 0 {
		t.Errorf("thread = %+v, want nothing posted", msgs)
	}
}

// Deleting a channel deletes the copies of its attachments.
func TestDeletingAChannelDeletesItsFiles(t *testing.T) {
	r, c := channelRig(t, "ada")
	_, shot := attachTo(t, r, c, "shot.png", "png")
	if _, err := r.DeleteChannel(t.Context(), api.ChannelIDOptions{ID: c.ID}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(shot); !os.IsNotExist(err) {
		t.Errorf("the attachment outlived its channel: %v", err)
	}
}
