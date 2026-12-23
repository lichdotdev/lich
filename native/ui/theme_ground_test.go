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
