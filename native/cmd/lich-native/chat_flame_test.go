package main

import (
	"image"
	"image/color"
	"math"
	"testing"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"github.com/lichdotdev/lich/native/ui"
)

func TestTheFlameTakesItsColorsFromTheThemesTokens(t *testing.T) {
	th := &ui.Theme{Palette: ui.Dark}
	th.Foreground = color.NRGBA{R: 250, G: 240, B: 230, A: 255}
	th.Surface = color.NRGBA{R: 20, G: 20, B: 30, A: 255}
	th.Primary = color.NRGBA{R: 10, G: 200, B: 30, A: 255}
	for symbol, want := range map[byte]color.NRGBA{
		'4': ui.MixOKLab(th.Primary, th.Foreground, 0.5),
		'2': th.Primary,
		'3': ui.MixOKLab(th.Surface, th.Primary, 0.65),
		'1': ui.MixOKLab(th.Surface, th.Primary, 0.35),
	} {
		if got, ok := chatFlameColor(th, symbol); !ok || got != want {
			t.Errorf("symbol %c is %v (%v), want %v", symbol, got, ok, want)
		}
	}
	if _, ok := chatFlameColor(th, '.'); ok {
		t.Error("an empty pixel is drawn")
	}
}

// The turn's line is as tall as its words, the spinner smaller than them and
// centred on it.
func TestTheLiveLineIsAsTallAsItsWords(t *testing.T) {
	var line, label D
	r := newFrameRig(image.Pt(400, 200), func(gtx C, th *ui.Theme) {
		gtx.Constraints.Min = image.Point{}
		label = chatLiveLabel(gtx, th, chatVerb("", "s1", 1), th.MutedForeground, time.Time{})
		line = chatLive(gtx, th, "", "s1", chatRow{turn: 1})
	})
	r.frame()
	if line.Size.Y != label.Size.Y {
		t.Errorf("the line is %dpx tall, want its words', %dpx", line.Size.Y, label.Size.Y)
	}
	// the snake's rows over a whole loop, in the column left of the words
	top, bottom := line.Size.Y, 0
	for range 20 {
		img := renderRig(t, r)
		for y := range line.Size.Y {
			for x := range int(chatSpinnerColumn) {
				if img.RGBAAt(x, y).A > 0 {
					top, bottom = min(top, y), max(bottom, y+1)
				}
			}
		}
		r.now = r.now.Add(100 * time.Millisecond)
		r.frame()
	}
	if off := top + bottom - line.Size.Y; bottom == 0 || off < -2 || off > 2 {
		t.Errorf("the spinner spans rows %d to %d of a %dpx line, want it centred", top, bottom, line.Size.Y)
	}
}

// The spinner follows the window's zoom in proportion: rounding each sprite
// pixel before multiplying by eleven halved it at 90%.
func TestTheSpinnerScalesWithTheZoom(t *testing.T) {
	for _, zoom := range []float32{0.8, 0.9, 1, 1.1, 1.25, 1.5, 2} {
		gtx := layout.Context{Ops: new(op.Ops), Metric: unit.Metric{PxPerDp: zoom}, Now: time.Unix(0, 0)}
		got := chatSpinner(gtx, &ui.Theme{}).Size.X
		if want := max(11, 11*zoom); math.Abs(float64(got)-float64(want)) > 1 {
			t.Errorf("at %v the spinner is %dpx, want about %.1fpx", zoom, got, want)
		}
	}
}
