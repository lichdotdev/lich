package main

import (
	"image"
	"strings"
	"testing"

	"github.com/lichdotdev/lich/native/ui"
)

func TestANarrowEditorHeaderCutsTheStartOfThePathBeforeTheServer(t *testing.T) {
	const name, server = "editor_hover_test.go", "gopls"
	const dir = "native/cmd/lich-native/internal/a/very/deep/folder/"
	srv, d := diskBackend(t)
	f := loadedEditor(t, srv, d, "one\n")
	f.rel, f.lsp.name, f.env.root = dir+name, server, new(ui.Root)
	for _, width := range []int{900, 360, 300} {
		var nameWidth int
		r := newFrameRig(image.Pt(width, 60), func(gtx C, th *ui.Theme) {
			nameWidth = textWidth(gtx, th.Text(ui.TextXS, name).Mono())
			f.header(gtx, th)
		})
		r.settle(t)
		var path, file, lsp image.Rectangle
		shown := ""
		for _, n := range r.nodes() {
			switch label := n.Desc.Label; {
			case label == name:
				file = n.Desc.Bounds
			case label == server:
				lsp = n.Desc.Bounds
			case strings.HasSuffix(label, "/"):
				path, shown = n.Desc.Bounds, label
			}
		}
		if file.Empty() || lsp.Empty() {
			t.Fatalf("%d wide: no name or server:\n%s", width, r.drawn())
		}
		if end := file.Min.X + nameWidth; end+int(ui.Space(3)) > lsp.Min.X {
			t.Errorf("%d wide: the name ends at %d, the server starts at %d, want %v between", width, end, lsp.Min.X, ui.Space(3))
		}
		cut := strings.HasPrefix(shown, "…")
		if !path.Empty() && (cut == (width == 900) || !strings.HasSuffix(dir, strings.TrimPrefix(shown, "…"))) {
			t.Errorf("%d wide: the path reads %q, want it whole only where it fits, else its end behind an ellipsis", width, shown)
		}
	}
}
