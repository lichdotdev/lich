package ui

import (
	"image"
	"testing"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
)

func TestDiffStatColorsFollowThePalette(t *testing.T) {
	cases := []struct {
		name           string
		palette        Palette
		added, deleted [3]float64
	}{
		{"light: emerald-600 / red-600", Light, [3]float64{0.596, 0.145, 163.225}, [3]float64{0.577, 0.245, 27.325}},
		{"dark: emerald-400 / red-400", Dark, [3]float64{0.765, 0.177, 163.223}, [3]float64{0.704, 0.191, 22.216}},
		{"an installed light theme takes the light shades", installedLight(), [3]float64{0.596, 0.145, 163.225}, [3]float64{0.577, 0.245, 27.325}},
	}
	for _, tc := range cases {
		added, deleted := diffStatColors(&Theme{Palette: tc.palette})
		wantAdded := OKLCH(tc.added[0], tc.added[1], tc.added[2], 1)
		wantDeleted := OKLCH(tc.deleted[0], tc.deleted[1], tc.deleted[2], 1)
		if added != wantAdded || deleted != wantDeleted {
			t.Errorf("%s: got %v / %v, want %v / %v", tc.name, added, deleted, wantAdded, wantDeleted)
		}
	}
}

// installedLight is a light palette the window does not know by name.
func installedLight() Palette {
	p := Light
	p.Accent = p.Muted
	return p
}

func TestDiffStatKeepsItsTextHeightInATallerRow(t *testing.T) {
	gtx := layout.Context{Ops: new(op.Ops), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1},
		Constraints: layout.Constraints{Min: image.Pt(0, 40), Max: image.Pt(200, 40)}}
	if d := testTheme().DiffStat(3, 1).Layout(gtx); d.Size.Y >= 40 {
		t.Errorf("height %d, want the text's", d.Size.Y)
	}
}
