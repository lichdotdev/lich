package filetree

import (
	"image"
	"slices"
	"testing"

	"gioui.org/font/gofont"
	"gioui.org/io/input"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/text"
	"gioui.org/unit"

	"github.com/lichdotdev/lich/native/ui"
)

// A conflict deep inside shows its "!" on the file alone and reaches every
// folder over it; a changed file has no letter, a folder no counts.
func TestTheCodeRowsMarkOnlyAConflictAndCountOnlyFiles(t *testing.T) {
	var rows Rows
	rows.List.Axis = layout.Vertical
	rows.Tree = Build([]string{"a/b/c.go", "a/b/d.go", "a/e/f.go"})
	rows.Stats = map[string]Delta{"a/b/c.go": {Added: 4}, "a/b/d.go": {Added: 2, Deleted: 1}}
	rows.States = WithDirStates(rows.Tree, map[string]State{"a/b/c.go": Conflict, "a/b/d.go": Modified})
	visible := VisibleRows(rows.Tree, func(string) bool { return true })
	th := &ui.Theme{Palette: ui.Dark, Shaper: text.NewShaper(text.WithCollection(gofont.Collection())), Surface: ui.Dark.Background}
	var ops op.Ops
	var router input.Router
	gtx := layout.Context{Ops: &ops, Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Constraints: layout.Exact(image.Pt(300, 400)), Source: router.Source()}
	rows.Layout(gtx, th, visible, "")
	router.Frame(&ops)
	var labels []string
	for _, n := range router.AppendSemantics(nil) {
		if n.Desc.Label != "" {
			labels = append(labels, n.Desc.Label)
		}
	}
	want := []string{"a", "b", "c.go", "+4", "!", "d.go", "+2", "-1", "e", "f.go"}
	if !slices.Equal(labels, want) {
		t.Errorf("drawn = %q, want %q", labels, want)
	}
	if rows.States["a"] != Conflict || rows.States["a/b"] != Conflict || rows.States["a/e"] != Clean {
		t.Errorf("folders = %v", rows.States)
	}
}
