package ui

import (
	"image"
	"slices"
	"testing"

	"gioui.org/io/pointer"
	"gioui.org/layout"
)

// A line that would lead, end or double takes no room, so a group with no
// entry goes with its line; the raised row is 32 with 4 to its neighbours.
func TestMenuLinesAndTheRaisedRow(t *testing.T) {
	line := MenuEntry{Kind: MenuSeparator}
	entries := []MenuEntry{line, {Label: "a"}, line, line, {Label: "b"}, line}
	var shown []int
	for i, e := range entries {
		if e.Kind == MenuSeparator && partsGroups(entries, i) {
			shown = append(shown, i)
		}
	}
	if !slices.Equal(shown, []int{2}) {
		t.Errorf("lines drawn at %v, want the one between a and b", shown)
	}

	g := menuRig{size: image.Pt(600, 500)}
	th := testTheme()
	var s MenuState
	opened := 0
	menu := []MenuEntry{{Label: "Continue"}, {Kind: MenuSubTrigger, Label: "New", Variant: VariantSecondary,
		OnClick: func() { opened++ }, Sub: []MenuEntry{{Label: "Codex"}}}, {Label: "Browser"}, line, line}
	frame := func() {
		g.frame(func(gtx C, trigger layout.Widget) D { return th.ContextMenu(&g.root, &s, menu).Layout(gtx, trigger) })
	}
	frame()
	g.click(pointer.ButtonSecondary, triggerAt.Add(image.Pt(5, 5)))
	frame()
	frame()
	rows := s.levels[0].rows
	if rows[1].Dy() != 32 || rows[1].Min.Y-rows[0].Max.Y != 4 || rows[2].Min.Y-rows[1].Max.Y != 4 {
		t.Errorf("raised row %v between %v and %v", rows[1], rows[0], rows[2])
	}
	if rows[3].Dy() != 0 || rows[4].Dy() != 0 {
		t.Errorf("trailing lines take %d and %d", rows[3].Dy(), rows[4].Dy())
	}
	g.hover(rows[1].Min.Add(image.Pt(20, 16)))
	frame()
	frame()
	if len(s.levels) != 2 {
		t.Fatalf("hover opened %d panels, want the row's submenu", len(s.levels))
	}
	g.click(pointer.ButtonPrimary, rows[1].Min.Add(image.Pt(20, 16)))
	frame()
	if opened != 1 || s.Opened() {
		t.Errorf("a click ran the default %d times, menu open %v", opened, s.Opened())
	}
}
