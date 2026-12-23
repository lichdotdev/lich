package ui

import (
	"image/color"
	"testing"
)

func TestTheConflictFillIsAmberOnLightAndTheToneOnDark(t *testing.T) {
	light := &Theme{Palette: Light, Surface: Light.Background}
	// The amber the conflict screen is drawn with.
	if got, want := light.ConflictFill(ConflictShare), (color.NRGBA{R: 0xfb, G: 0xe9, B: 0xb8, A: 0xff}); got != want {
		t.Errorf("light: %v, want %v", got, want)
	}
	if Contrast(light.ConflictFill(0.12), light.Background) >= Contrast(light.ConflictFill(ConflictShare), light.Background) {
		t.Error("light: the strip is not lighter than the lines")
	}
	dark := &Theme{Palette: Dark, Surface: Dark.Background}
	if got, want := dark.ConflictFill(ConflictShare), MixOKLab(Dark.Background, Dark.ToneWait, ConflictShare); got != want {
		t.Errorf("dark: %v, want %v", got, want)
	}
}
