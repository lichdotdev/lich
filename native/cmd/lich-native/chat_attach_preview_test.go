package main

import (
	"image"
	"testing"
)

func TestViewerScale(t *testing.T) {
	room := image.Pt(1000, 600)
	tests := []struct {
		name       string
		size, room image.Point
		want       float32
	}{
		{"wider than the room shrinks to its width", image.Pt(2000, 500), room, 0.5},
		{"taller than the room shrinks to its height", image.Pt(800, 1200), room, 0.5},
		{"fits and is big enough stays as is", image.Pt(800, 400), room, 1},
		{"tiny grows by the whole factor that reaches the minimum", image.Pt(48, 48), room, 4},
		{"just short of the minimum doubles", image.Pt(191, 20), room, 2},
		{"exactly the minimum stays as is", image.Pt(192, 100), room, 1},
		{"tiny in a short room grows only by what fits whole", image.Pt(40, 40), image.Pt(1000, 130), 3},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := viewerScale(tt.size, tt.room, 192); got != tt.want {
				t.Errorf("viewerScale(%v) = %v, want %v", tt.size, got, tt.want)
			}
		})
	}
}
