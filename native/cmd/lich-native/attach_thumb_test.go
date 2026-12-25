package main

import (
	"fmt"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/lichdotdev/lich/native/backend"
)

// onePagePDF is a blank PDF page of width by height points.
func onePagePDF(width, height int) string {
	var b strings.Builder
	b.WriteString("%PDF-1.4\n")
	var at []int
	for i, obj := range []string{
		"<< /Type /Catalog /Pages 2 0 R >>",
		"<< /Type /Pages /Kids [3 0 R] /Count 1 >>",
		fmt.Sprintf("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 %d %d] /Resources << >> >>", width, height),
	} {
		at = append(at, b.Len())
		fmt.Fprintf(&b, "%d 0 obj\n%s\nendobj\n", i+1, obj)
	}
	xref := b.Len()
	fmt.Fprintf(&b, "xref\n0 %d\n0000000000 65535 f \n", len(at)+1)
	for _, offset := range at {
		fmt.Fprintf(&b, "%010d 00000 n \n", offset)
	}
	fmt.Fprintf(&b, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(at)+1, xref)
	return b.String()
}

// macOS and Windows picture a PDF with nothing installed; what Linux has
// depends on the machine, and attach_thumb_unix_test.go registers its own.
func TestTheOSPicturesAPDF(t *testing.T) {
	if runtime.GOOS != "darwin" && runtime.GOOS != "windows" {
		t.Skip("the thumbnailers installed vary")
	}
	path := writeFile(t, filepath.Join(t.TempDir(), "the plan é.pdf"), onePagePDF(300, 400))
	img, err := readThumb(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	if !img.thumb || img.height <= img.width {
		t.Errorf("the page is %d x %d, thumb %v, want a portrait picture", img.width, img.height, img.thumb)
	}
}

// awaitRead waits for path's picture to be read, or to fail.
func awaitRead(t *testing.T, u *window, path string) {
	t.Helper()
	for deadline := time.Now().Add(thumbTimeout); ; time.Sleep(time.Millisecond) {
		if r, ok := u.chats.thumbs[path]; ok {
			if _, loading, _ := r.get(); !loading {
				return
			}
		}
		if time.Now().After(deadline) {
			t.Fatalf("%s was never read", path)
		}
	}
}

// A file the OS cannot picture keeps its name and type.
func TestABrokenDocumentKeepsItsName(t *testing.T) {
	u, r, _, _, notes := cardFrames(t)
	broken := writeFile(t, filepath.Join(filepath.Dir(notes), "contract.pdf"), "not a PDF")
	u.chats.attachIn("s1", []backend.Attachment{{Path: broken}})
	r.frames(2)
	awaitRead(t, u, broken)
	r.frame()
	if !r.showsAll("contract.pdf", "PDF · "+formatBlobSize(len("not a PDF"))) {
		t.Errorf("the card does not show its name and type:\n%s", r.drawn())
	}
}
