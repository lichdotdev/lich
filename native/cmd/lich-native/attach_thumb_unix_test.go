//go:build !darwin && !windows

package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/lichdotdev/lich/native/backend"
)

// registerThumbnailer makes exec the only thumbnailer of mime.
func registerThumbnailer(t *testing.T, mime, exec string) {
	t.Helper()
	data := t.TempDir()
	t.Setenv("XDG_DATA_HOME", data)
	t.Setenv("XDG_DATA_DIRS", t.TempDir())
	if err := os.Mkdir(filepath.Join(data, "thumbnailers"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(data, "thumbnailers", "x.thumbnailer"), "[Thumbnailer Entry]\nTryExec=x\nExec="+exec+"\nMimeType=image/x-other;"+mime+";\n")
}

// A document's card draws its picture where its icon would be, beside its
// name, type and size, and the dialog says the file's size, not the picture's.
// The contract changed: the composer's square card gave way to the low one.
func TestADocumentsCardIsItsPicture(t *testing.T) {
	u, r, _, _, notes := cardFrames(t)
	page := writePNG(t, filepath.Join(t.TempDir(), "page.png"))
	registerThumbnailer(t, "application/pdf", "cp "+page+" %o")
	doc := writeFile(t, filepath.Join(filepath.Dir(notes), "contract.PDF"), strings.Repeat("x", 2048))
	u.chats.attachIn("s1", []backend.Attachment{{Path: doc}})
	r.frames(2)
	awaitRead(t, u, doc)
	r.frame()
	if !r.showsAll("contract.PDF", "PDF · 2.0 KB") {
		t.Errorf("the card does not show its name, type and size:\n%s", r.drawn())
	}
	if img := u.thumb(doc); img == nil || img.caption() != "2.0 KB" {
		t.Errorf("the picture is %+v, want one captioned with the file's 2.0 KB", img)
	}
}

func TestThumbArgvFillsTheExecLine(t *testing.T) {
	got := thumbArgv("thumb -s %s %u %i %o", "/a b/c.pdf", "/tmp/o.png")
	if want := []string{"thumb", "-s", "1024", "file:///a%20b/c.pdf", "/a b/c.pdf", "/tmp/o.png"}; !slices.Equal(got, want) {
		t.Errorf("argv = %q, want %q", got, want)
	}
}
