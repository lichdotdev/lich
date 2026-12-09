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
// own folder, as the window's attach does.
func attachTo(t *testing.T, r *rig, c api.Channel, name, body string) (*drop.Service, string) {
	t.Helper()
	d := drop.New(t.TempDir(), nil)
	r.SetAttachments(d)
	path, err := d.Save(drop.ChannelKey(c.ID), name, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	return d, path
}

// An image the person attaches reaches the member it wakes on every provider
// as a copy of its own, which the relay hands its chat as an attachment or
// types as a path; the thread keeps the channel's file.
func TestChannelFilesReachTheWokenMember(t *testing.T) {
	for _, kind := range providerKinds() {
		t.Run(kind, func(t *testing.T) {
			r := newRigOf(t, kind, "ada", "linus")
			c, err := r.SaveChannel(t.Context(), api.SaveChannelOptions{ProjectID: "p1", Name: "launch", First: "ada", Members: []string{"ada", "linus"}})
			if err != nil {
				t.Fatal(err)
			}
			_, path := attachTo(t, r, c, "shot.png", "png bytes")
			if _, err := r.Post(t.Context(), api.ChannelPostOptions{ID: c.ID, Files: []string{path}}); err != nil {
				t.Fatal(err)
			}
			seat := r.seat(t, c, "ada")
			var got []api.DropAttachment
			eventually(t, "ada handed the file", func() bool {
				r.f.mu.Lock()
				defer r.f.mu.Unlock()
				if handed := r.f.files[seat]; len(handed) > 0 {
					got = handed[len(handed)-1]
				}
				return len(got) > 0
			})
			if len(got) != 1 || got[0].Path == path || filepath.Base(got[0].Path) != "shot.png" || got[0].Notice == "" {
				t.Fatalf("handed %+v, want one copy of shot.png of the seat's own, with its notice", got)
			}
			if body, err := os.ReadFile(got[0].Path); err != nil || string(body) != "png bytes" {
				t.Fatalf("copy reads %q, %v", body, err)
			}
			msgs := r.thread(t, c)
			if len(msgs) == 0 || len(msgs[0].Files) != 1 || msgs[0].Files[0] != path {
				t.Fatalf("thread %+v, want the person's message with the channel's file", msgs)
			}
		})
	}
}

// A channel names only what was attached to it: a path anywhere else, another
// channel's file included, is refused before anything is written.
func TestChannelPostRefusesForeignFiles(t *testing.T) {
	r := newRig(t, "ada")
	c, err := r.SaveChannel(t.Context(), api.SaveChannelOptions{ProjectID: "p1", Name: "launch", Members: []string{"ada"}})
	if err != nil {
		t.Fatal(err)
	}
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
		if _, err := r.Post(t.Context(), api.ChannelPostOptions{ID: c.ID, Text: "see", Files: []string{path}}); err == nil {
			t.Errorf("posted %s", path)
		}
	}
	if msgs := r.thread(t, c); len(msgs) != 0 {
		t.Fatalf("thread %+v after refusals, want it empty", msgs)
	}
}

func TestDeletingAChannelTakesItsFiles(t *testing.T) {
	r := newRig(t, "ada")
	c, err := r.SaveChannel(t.Context(), api.SaveChannelOptions{ProjectID: "p1", Name: "launch", Members: []string{"ada"}})
	if err != nil {
		t.Fatal(err)
	}
	_, path := attachTo(t, r, c, "shot.png", "x")
	if _, err := r.DeleteChannel(t.Context(), api.ChannelIDOptions{ID: c.ID}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("stat after delete: %v, want the file gone", err)
	}
}
