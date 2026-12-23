package ui

import (
	"image/color"
	"testing"
)

// What floats from a grounded theme is on a surface of its own, so it takes
// the interface's palette back.
func TestAGroundedThemesPopupsTakeTheInterfacesPalette(t *testing.T) {
	th := testTheme()
	grounded := th.Grounded(color.NRGBA{R: 0xff, G: 0xff, B: 0xff, A: 0xff})
	if grounded.Foreground != Light.Foreground {
		t.Fatalf("on white the text is %v, want the light palette's", grounded.Foreground)
	}
	var root Root
	for what, got := range map[string]*Theme{
		"a tooltip":        grounded.Tooltip(&root, new(Tooltip), "Zoom").theme,
		"a tooltip card":   grounded.TooltipCard(&root, new(Tooltip), nil).theme,
		"a context menu":   grounded.ContextMenu(&root, new(MenuState), nil).theme,
		"a lazy menu":      grounded.ContextMenuLazy(&root, new(MenuState), nil).theme,
		"a dropdown menu":  grounded.DropdownMenu(&root, new(MenuState), nil).theme,
		"a dropdown panel": grounded.DropdownPanel(&root, new(DropdownPanelState), 200, nil).theme,
		"grounded again":   grounded.Grounded(color.NRGBA{A: 0xff}).Floating(),
	} {
		if got.Popover != th.Popover || got.Foreground != th.Foreground {
			t.Errorf("%s is on %v in %v, want the interface's %v and %v", what, got.Popover, got.Foreground, th.Popover, th.Foreground)
		}
	}
}

// A theme whose text reads on the ground keeps its own colors there: only its
// quiet text is deepened, until it reads on a segmented control's track.
func TestGroundedKeepsAThemesColorsAndOnlyDeepensTheQuietText(t *testing.T) {
	theme := Dark
	theme.Foreground = color.NRGBA{R: 0xcd, G: 0xd6, B: 0xf4, A: 0xff}
	theme.MutedForeground = color.NRGBA{R: 0x6c, G: 0x70, B: 0x86, A: 0xff}
	theme.TonePass = color.NRGBA{R: 0xa6, G: 0xe3, B: 0xa1, A: 0xff}
	th := &Theme{Palette: theme}
	ground := color.NRGBA{R: 0x1e, G: 0x1e, B: 0x2e, A: 0xff}
	got := th.Grounded(ground)
	want := theme
	want.Sidebar, want.MutedForeground = ground, got.MutedForeground
	if got.Palette != want {
		t.Errorf("the palette changed past the quiet text: %+v", got.Palette)
	}
	if ratio := Contrast(got.MutedForeground, got.Raised()); ratio < textContrast || ratio > textContrast+0.5 {
		t.Errorf("the quiet text reads at %.2f:1, want it just past %v", ratio, textContrast)
	}
	if float := got.Floating(); float.MutedForeground != theme.MutedForeground || float.Sidebar != theme.Sidebar {
		t.Errorf("what floats took the ground's colors: %v on %v", float.MutedForeground, float.Sidebar)
	}
}
