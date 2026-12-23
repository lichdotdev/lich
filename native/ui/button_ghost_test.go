package ui

import "testing"

func TestADestructiveGhostButtonIsFilledOnlyUnderThePointer(t *testing.T) {
	th := testTheme()
	b := th.Button(new(Clickable), "Clear")
	b.Variant = VariantDestructiveGhost
	rest, over := b.colors(false), b.colors(true)
	if rest.bg.A != 0 || rest.fg != th.Destructive {
		t.Errorf("at rest it is %+v, want red words on no fill", rest)
	}
	if want := th.Over(Alpha(th.Destructive, menuDestructiveFill)); over.bg != want || over.fg != th.Destructive {
		t.Errorf("hovered it is %+v, want the menu's destructive fill %v", over, want)
	}
}
