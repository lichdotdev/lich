package main

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"path/filepath"
	"testing"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
)

func TestResolveShotReadsCheckoutAbsoluteThenArtifacts(t *testing.T) {
	checkout := filepath.FromSlash("/work/app")
	artifacts := filepath.FromSlash("/cfg/lich/artifacts/k1")
	// A rooted path with no volume is not absolute on Windows.
	abs := filepath.Join(t.TempDir(), "a.png")
	files := newChatFiles([]string{"docs/shot.png", "main.go"})
	for _, tc := range []struct {
		name, written, artifacts string
		want                     chatShot
		ok                       bool
	}{
		{"listed in the checkout", "docs/shot.png", artifacts, chatShot{filepath.Join(checkout, "docs", "shot.png"), checkout, "docs/shot.png"}, true},
		{"absolute", abs, artifacts, chatShot{abs, filepath.Dir(abs), "a.png"}, true},
		{"relative to the artifact folder", "foot/rig-sidebar.png", artifacts, chatShot{filepath.Join(artifacts, "foot", "rig-sidebar.png"), artifacts, "foot/rig-sidebar.png"}, true},
		{"relative with no artifact folder", "foot/rig-sidebar.png", "", chatShot{}, false},
		{"not an image", "main.go", artifacts, chatShot{}, false},
	} {
		got, ok := resolveShot(files, checkout, func() string { return tc.artifacts }, tc.written)
		if got != tc.want || ok != tc.ok {
			t.Errorf("%s: resolveShot(%q) = %+v, %v; want %+v, %v", tc.name, tc.written, got, ok, tc.want, tc.ok)
		}
	}
}

// A server's absolute path is slashed and keyed to that server, so /blob
// reads it there and not on the window's machine.
func TestResolveShotKeysAServersAbsolutePath(t *testing.T) {
	checkout := backend.Key("box", "/srv/app")
	got, ok := resolveShot(nil, checkout, func() string { return "" }, "/tmp/shots/a.png")
	if want := backend.Key("box", "/tmp/shots"); !ok || got.dir != want || got.rel != "a.png" {
		t.Errorf("resolveShot = %+v, %v; want dir %q, rel a.png", got, ok, want)
	}
}

func gradientPNG(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.Set(x, y, color.RGBA{R: uint8(30 + x%200), G: uint8(40 + y%200), B: 90, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// An answer naming images in its artifact folder draws them under the block
// that names them, and a click on one opens the attachment preview on it.
func TestAnAnswersImagesShowUnderItAndOpenThePreview(t *testing.T) {
	u, r, f := chatFrames(t, api.ViewChat)
	folder := filepath.FromSlash("/cfg/lich/artifacts/k1")
	f.mu.Lock()
	f.answers = map[string]any{api.ArtifactFolder.Name: api.ArtifactDir{Path: folder}}
	f.blobs = map[string][]byte{"foot/wide.png": gradientPNG(t, 320, 180), "foot/tall.png": gradientPNG(t, 120, 400)}
	f.mu.Unlock()
	u.model.chat.history("s1", []backend.ChatItem{
		{ID: "u1", Kind: api.ItemUser, Turn: 1, Text: "shoot it"},
		{ID: "a1", Kind: api.ItemAgent, Turn: 1, Text: "Alone: `foot/tall.png`\n\nBoth: `foot/wide.png` and `foot/tall.png`, and `foot/gone.png`"},
	})
	// The folder and the images are read off the frame with no loading mark, so
	// two still frames can come before they land (contract unchanged: the test
	// assumed a read lands before settle returns, which settle never promised).
	r.reading = func() bool {
		if _, loading, _ := u.chats.pane("s1").artifacts.get(); loading {
			return true
		}
		for _, th := range u.chats.thumbs {
			if _, loading, _ := th.get(); loading {
				return true
			}
		}
		return false
	}
	r.settle(t)
	writeShot(t, r, "chat-shots.png")
	wide := filepath.Join(folder, "foot", "wide.png")
	if img := u.shotImage("s1", newChatShot(folder, "foot/wide.png")); img == nil || img.width != 320 {
		t.Fatalf("foot/wide.png was not read from the artifact folder: %+v", img)
	}
	c := u.chats.pane("s1").shots[wide]
	if c == nil {
		t.Fatalf("no shot drawn for %s:\n%s", wide, r.drawn())
	}
	c.Click()
	r.settle(t)
	if !u.attachPreview.open || u.attachPreview.path != wide {
		t.Errorf("the click opened %q (open %v), want %s", u.attachPreview.path, u.attachPreview.open, wide)
	}
}
