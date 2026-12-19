package drop

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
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

// An agent's file is copied into the channel's folder, so the message never
// names the agent's own path, and the copy counts as the channel's file.
func TestCopyToChannelCopiesIntoTheChannelsFolder(t *testing.T) {
	s := newService(t)
	src := filepath.Join(t.TempDir(), "mockup.png")
	if err := os.WriteFile(src, []byte("png"), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := s.CopyToChannel("c1", src)
	if err != nil {
		t.Fatalf("CopyToChannel: %v", err)
	}
	if want := filepath.Join(s.dir, "channel-c1", "mockup.png"); got != want {
		t.Fatalf("copy = %q, want %q", got, want)
	}
	if b, err := os.ReadFile(got); err != nil || string(b) != "png" {
		t.Fatalf("copy holds %q, %v", b, err)
	}
	if !s.ChannelFile("c1", got) {
		t.Error("the copy is not the channel's file")
	}
	// A copy of a private file stays private; Windows has no such bits.
	if info, err := os.Stat(got); runtime.GOOS != "windows" && (err != nil || info.Mode().Perm() != 0o600) {
		t.Errorf("copy mode = %v (%v), want 0600", info.Mode().Perm(), err)
	}
}

// Only a regular file named by an absolute path is taken: a folder, a symlink
// (to a file or out of the tree), a relative path, a missing file and one over
// the upload ceiling are refused, and none leaves a copy behind.
func TestCopyToChannelRefuses(t *testing.T) {
	s := newService(t)
	dir := t.TempDir()
	secret := filepath.Join(dir, "id_rsa")
	if err := os.WriteFile(secret, []byte("secret"), 0o600); err != nil {
		t.Fatal(err)
	}
	big := filepath.Join(dir, "big.bin")
	if err := os.WriteFile(big, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Truncate(big, maxUpload+1); err != nil {
		t.Fatal(err)
	}
	refused := map[string]string{
		"folder":   dir,
		"relative": "id_rsa",
		"missing":  filepath.Join(dir, "gone.png"),
		"too big":  big,
	}
	// Windows without developer mode makes no symlink.
	if link := filepath.Join(dir, "shot.png"); os.Symlink(secret, link) == nil {
		refused["symlink"] = link
	}
	for name, path := range refused {
		if got, err := s.CopyToChannel("c1", path); err == nil {
			t.Errorf("%s: copied to %s, want an error", name, got)
		}
	}
	if entries, _ := os.ReadDir(filepath.Join(s.dir, ChannelKey("c1"))); len(entries) > 0 {
		t.Errorf("refusals left %d files in the channel's folder", len(entries))
	}
}
