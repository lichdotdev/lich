package main

import (
	"image"
	"testing"

	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/fonts"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

// startOf is where the text drawn as label starts.
func startOf(t *testing.T, r *frameRig, label string) int {
	t.Helper()
	for _, n := range r.nodes() {
		if n.Desc.Label == label {
			return n.Desc.Bounds.Min.X
		}
	}
	t.Fatalf("%q is not drawn:\n%s", label, r.drawn())
	return 0
}

// The dock's open file is read on its rows' column, the well's inset and the
// editor's edge; the stage keeps its own padding.
func TestTheDocksFileStandsOnTheRowsColumn(t *testing.T) {
	if got := artifactWell + artifactEdge; got != rowInset+ui.Space(2) {
		t.Fatalf("well and edge are %v, want the rows' column", got)
	}
	for _, c := range []struct {
		name string
		edge bool
		want int
	}{{"stage", false, 16}, {"dock", true, 8}} {
		f := newFileEditor(nil, func() {}, fonts.SystemMono, 13, "/c")
		f.kind = blobPDF
		if c.edge {
			f.edge = artifactEdge
		}
		var root ui.Root
		f.env.root = &root
		r := newFrameRig(image.Pt(400, 300), func(gtx C, th *ui.Theme) {
			if _, err := f.body(gtx, th); err != nil {
				t.Fatal(err)
			}
		})
		r.frame()
		if got := startOf(t, r, i18n.T("diff.binaryState.pdf")); got != c.want {
			t.Errorf("%s: the notice starts at %d, want %d", c.name, got, c.want)
		}
	}
}

// An age ends where the body's other ends do, a row's inset in from its right.
func TestARowsAgeEndsOnTheTextEdge(t *testing.T) {
	const width = 400
	var wide int
	age := formatAge(0)
	rows := map[string]func(gtx C, th *ui.Theme, root *ui.Root){
		"artifact": func(gtx C, th *ui.Theme, root *ui.Root) {
			newArtifactsTab(new(artifactStore)).fileRow(gtx, th, root, "s", "s", backend.Artifact{Name: "a.md"})
		},
		"bot file": func(gtx C, th *ui.Theme, root *ui.Root) {
			(&botTab{artifacts: newArtifactsTab(new(artifactStore))}).homeRow(gtx, th, root, "s", homeEntry{name: "MEMORY.md", modified: 1})
		},
	}
	for name, row := range rows {
		var root ui.Root
		r := newFrameRig(image.Pt(width, 40), func(gtx C, th *ui.Theme) {
			// The rig's clock stands at the epoch, so the file is just written.
			wide = textWidth(gtx, th.Text(ui.Text2XS, age).Mono())
			row(gtx, th, &root)
		})
		r.frame()
		if got := startOf(t, r, age) + wide; got != width-int(rowInset) {
			t.Errorf("%s: the age ends at %d, want %d", name, got, width-int(rowInset))
		}
	}
}
