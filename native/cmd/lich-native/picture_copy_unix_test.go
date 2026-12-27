//go:build !windows && !darwin

package main

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/testexec"
)

// Copy hands the file's picture, as a PNG, to the clipboard tool, and a
// machine with none says so. PATH holds the fakes alone: a test never reaches
// the desktop's clipboard.
func TestCopyPutsThePictureOnTheClipboard(t *testing.T) {
	bin, out := t.TempDir(), filepath.Join(t.TempDir(), "copied.png")
	png := gradientPNG(t, 320, 180)
	u, r, _ := pictureRig(t, map[string][]byte{"wide.png": png}, answered("`wide.png`")...)
	open(t, u, r, "wide.png")
	t.Setenv("PATH", bin)
	u.toaster.Invalidate = r.invalidate
	r.click(t, r.at(t, i18n.T("chat.picture.copy")))
	r.until(t, "the missing tool's toast", func() bool { return u.toaster.Live(pictureCopyToast) })
	u.toaster.Dismiss(pictureCopyToast)

	// xclip stands for both: wl-copy is not there, so it is the one that runs.
	script := "#!/bin/sh\n/bin/cat > " + out + "\n"
	if err := testexec.WriteFile(filepath.Join(bin, "xclip"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	r.click(t, r.at(t, i18n.T("chat.picture.copy")))
	r.until(t, "the copy", func() bool { return u.viewer.copied.Load() != nil || !u.viewer.copiedAt.IsZero() })
	got, err := os.ReadFile(out)
	if err != nil || !bytes.Equal(got, png) {
		t.Errorf("the tool got %d bytes, %v; want the file's %d", len(got), err, len(png))
	}
	if u.toaster.Live(pictureCopyToast) {
		t.Error("a copy that landed raised a toast")
	}
}

// A tool that stays up to serve the clipboard is not waited for, one that
// fails hands over to the next, and the last failure is told.
func TestCopyWith(t *testing.T) {
	out := filepath.Join(t.TempDir(), "got")
	start := time.Now()
	if err := copyWith([]byte("x"), [][]string{{"/bin/sh", "-c", "cat >" + out + "; exec sleep 5"}}, 200*time.Millisecond); err != nil {
		t.Errorf("a tool that stays up: %v", err)
	}
	if time.Since(start) > 3*time.Second {
		t.Error("the copy waited for the tool to end")
	}
	if err := copyWith([]byte("x"), [][]string{{"/bin/false"}, {"/bin/sh", "-c", "cat >" + out}}, time.Second); err != nil {
		t.Errorf("the next tool: %v", err)
	}
	if err := copyWith([]byte("x"), [][]string{{"/nonexistent/wl-copy"}, {"/bin/false"}}, time.Second); err == nil || errors.Is(err, errNoClipboardTool) {
		t.Errorf("a tool that fails: %v", err)
	}
}
