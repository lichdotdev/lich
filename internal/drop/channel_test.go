package drop

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/internal/prompt"
)

// A file attached to a channel is copied under the channel's id on any
// machine, sandbox or not: its members' sandboxes are not the window's to know.
func TestAttachToAChannelAlwaysCopies(t *testing.T) {
	canConfine(t, false)
	elsewhere := filepath.Join(t.TempDir(), "spec.pdf")
	if err := os.WriteFile(elsewhere, []byte("bytes"), 0o644); err != nil {
		t.Fatal(err)
	}
	service := New(t.TempDir(), nil)
	pick, _ := pickerAt(elsewhere, nil)
	service.SetPicker(pick)

	got, err := service.Attach(t.Context(), api.AttachDropOptions{SessionID: "c1", Channel: true})
	if err != nil {
		t.Fatalf("Attach: %v", err)
	}
	if want := filepath.Join(service.dir, "c1", "spec.pdf"); got.Path != want {
		t.Fatalf("Attach = %+v, want a copy at %s", got, want)
	}
	if !service.Holds("c1", got.Path) {
		t.Error("the channel does not hold its own copy")
	}
}

// Holds names only a copy directly in the key's directory: never the person's
// own file, another key's copy, or a path climbing out.
func TestHoldsOnlyTheKeysOwnCopies(t *testing.T) {
	service := newService(t)
	for path, want := range map[string]bool{
		filepath.Join(service.dir, "c1", "a.png"):             true,
		filepath.Join(service.dir, "c2", "a.png"):             false,
		filepath.Join(service.dir, "c1", "sub", "a.png"):      false,
		filepath.Join(service.dir, "c1", "..", "c2", "a.png"): false,
		filepath.Join(t.TempDir(), "a.png"):                   false,
	} {
		if got := service.Holds("c1", path); got != want {
			t.Errorf("Holds(c1, %s) = %v, want %v", path, got, want)
		}
	}
	if service.Holds("..", filepath.Join(service.dir, "a.png")) {
		t.Error("an empty key holds the copies dir itself")
	}
}

// Share copies a channel's file into a session's own copies, with the notice
// naming it, and refuses a file that is not one of lich's copies.
func TestShareCopiesIntoTheSessionsDirectory(t *testing.T) {
	service := newService(t)
	src, err := service.Save("c1", "shot.png", strings.NewReader("png"))
	if err != nil {
		t.Fatal(err)
	}
	got, err := service.Share(src, "s1")
	if err != nil {
		t.Fatalf("Share: %v", err)
	}
	if want := filepath.Join(service.dir, "s1", "shot.png"); got.Path != want {
		t.Errorf("Share = %+v, want a copy at %s", got, want)
	}
	if want := copyNotice(prompt.English, "shot.png"); got.Notice != want {
		t.Errorf("notice = %q, want %q", got.Notice, want)
	}
	outside := filepath.Join(t.TempDir(), "id_rsa")
	if err := os.WriteFile(outside, []byte("secret"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := service.Share(outside, "s1"); err == nil {
		t.Error("Share copied a file from outside the copies dir")
	}
}
