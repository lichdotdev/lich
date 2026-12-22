package ui

import (
	"image"
	"testing"
)

func TestAGaugesFillIsNeverNarrowerThanItIsTall(t *testing.T) {
	size := image.Pt(64, 6)
	for percent, want := range map[int]int{-1: 0, 0: 0, 1: 6, 6: 6, 50: 32, 100: 64, 140: 64} {
		if got := gaugeFill(size, percent); got != want {
			t.Errorf("gaugeFill(%d%%) = %d, want %d", percent, got, want)
		}
	}
}
