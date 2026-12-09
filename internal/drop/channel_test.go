package drop

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lichdotdev/lich/internal/prompt"
)

// A channel's upload lands in the channel's own folder, and only a regular
// file directly there counts as the channel's: no other folder, no path that
// climbs out of it, not the folder itself.
func TestChannelFilesLiveInTheChannelsFolder(t *testing.T) {
	s := newService(t)
	recorder := httptest.NewRecorder()
	s.Upload(recorder, httptest.NewRequest(http.MethodPost, "/drop?name=shot.png&channel=c1", strings.NewReader("bytes")))
	var answer struct {
		Path string `json:"path"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &answer); err != nil {
		t.Fatalf("decode %s: %v", recorder.Body, err)
	}
	if want := filepath.Join(s.dir, "channel-c1", "shot.png"); answer.Path != want {
		t.Fatalf("path = %q, want %q", answer.Path, want)
	}
	if !s.ChannelFile("c1", answer.Path) {
		t.Fatal("the channel's own upload is not its file")
	}
	other, err := s.Save(ChannelKey("c2"), "theirs.png", strings.NewReader("x"))
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{
		other,
		filepath.Join(s.dir, "channel-c1", "..", "s1", "shot.png"),
		filepath.Join(s.dir, "channel-c1"),
		filepath.Join(s.dir, "channel-c1", "gone.png"),
		filepath.Join(t.TempDir(), "shot.png"),
	} {
		if s.ChannelFile("c1", path) {
			t.Errorf("%s counts as c1's file", path)
		}
	}
	s.PurgeChannel("c1")
	if _, err := os.Stat(answer.Path); !os.IsNotExist(err) {
		t.Fatalf("after PurgeChannel: %v, want the file gone", err)
	}
}

// A channel's key is never a session's, and reads back as its channel.
func TestChannelKey(t *testing.T) {
	if id, ok := ChannelOf(ChannelKey("c1")); !ok || id != "c1" {
		t.Errorf("ChannelOf(ChannelKey(c1)) = %q, %v", id, ok)
	}
	if _, ok := ChannelOf("s1"); ok {
		t.Error("a session's key read as a channel's")
	}
}

// CopyTo copies a channel's file into a session's own copies, with the notice
// naming it, and refuses a file that is not one of lich's copies.
func TestCopyToCopiesIntoTheSessionsDirectory(t *testing.T) {
	service := newService(t)
	src, err := service.Save(ChannelKey("c1"), "shot.png", strings.NewReader("png"))
	if err != nil {
		t.Fatal(err)
	}
	got, err := service.CopyTo("s1", src)
	if err != nil {
		t.Fatalf("CopyTo: %v", err)
	}
	if want := filepath.Join(service.dir, "s1", "shot.png"); got.Path != want {
		t.Errorf("CopyTo = %+v, want a copy at %s", got, want)
	}
	if want := copyNotice(prompt.English, "shot.png"); got.Notice != want {
		t.Errorf("notice = %q, want %q", got.Notice, want)
	}
	outside := filepath.Join(t.TempDir(), "id_rsa")
	if err := os.WriteFile(outside, []byte("secret"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := service.CopyTo("s1", outside); err == nil {
		t.Error("CopyTo copied a file from outside the copies dir")
	}
}
