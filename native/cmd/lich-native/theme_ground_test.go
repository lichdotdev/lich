package main

import (
	"image"
	"image/color"
	"testing"

	"gioui.org/op/paint"

	"github.com/lichdotdev/lich/native/gioterm"
	"github.com/lichdotdev/lich/native/ui"
)

// An island takes its terminal's background, so what stands on it (header,
// selector, footer, buttons) reads at 4.5:1 on every terminal theme the
// repository ships, under a dark interface and under a light one.
func TestTheIslandsChromeReadsOnEveryTerminalGround(t *testing.T) {
	for _, id := range []string{themeDark, themeLight, "template"} {
		term, err := terminalOf(bundledTheme(t, id))
		if err != nil {
			t.Fatal(err)
		}
		for mode, palette := range map[string]ui.Palette{"dark": ui.Dark, "light": ui.Light} {
			th := (&ui.Theme{Palette: palette}).Grounded(term.Background)
			accent, track := th.Over(th.Accent), th.Raised()
			for _, c := range []struct {
				what    string
				ink, on color.NRGBA
			}{
				{"text", th.Foreground, term.Background},
				{"footer and quiet text", th.MutedForeground, term.Background},
				{"selected view", th.Foreground, accent},
				{"unselected view", th.MutedForeground, track},
				{"hovered item", th.AccentForeground, accent},
				{"added", th.Ink(th.TonePass), term.Background},
				{"waiting", th.Ink(th.ToneWait), term.Background},
				{"removed", th.Ink(th.Destructive), term.Background},
			} {
				got := ui.Contrast(c.ink, c.on)
				t.Logf("%s terminal, %s interface, %s: %.2f", id, mode, c.what, got)
				if got < 4.5 {
					t.Errorf("%s terminal under a %s interface: %s reads at %.2f:1, want 4.5", id, mode, c.what, got)
				}
			}
		}
	}
}

// Under a terminal of the other palette than the interface's, the line counts,
// drawn in shades of their own, read at 4.5:1, measured off the pixels.
func TestTheLineCountsReadOnACrossedTerminal(t *testing.T) {
	for name, c := range map[string]struct {
		palette ui.Palette
		ground  color.NRGBA
	}{
		"white terminal, dark interface": {ui.Dark, rgb(0xffffff)},
		"cream terminal, dark interface": {ui.Dark, rgb(0xfdf6e3)},
		"dark terminal, light interface": {ui.Light, rgb(0x141414)},
	} {
		r := newFrameRig(image.Pt(200, 60), nil)
		r.draw = func(gtx C, _ *ui.Theme) {
			th := (&ui.Theme{Shaper: r.theme.Shaper, Palette: c.palette}).Grounded(c.ground)
			paint.Fill(gtx.Ops, c.ground)
			stat := th.DiffStat(888, 888)
			stat.Size = 40
			stat.Layout(gtx)
		}
		r.frame()
		img := renderRig(t, r)
		var added, deleted float64
		for y := range r.size.Y {
			for x := range r.size.X {
				p := img.RGBAAt(x, y)
				got := ui.Contrast(color.NRGBA{R: p.R, G: p.G, B: p.B, A: 0xff}, c.ground)
				switch {
				case int(p.G) > int(p.R)+20:
					added = max(added, got)
				case int(p.R) > int(p.G)+20:
					deleted = max(deleted, got)
				}
			}
		}
		if added < 4.5 || deleted < 4.5 {
			t.Errorf("%s: added drawn at %.2f:1, deleted at %.2f:1, want 4.5", name, added, deleted)
		}
	}
}

// A light terminal under a dark interface: what stands on its island, the
// header and the footer, alone on the stage as in a layout's pane, is drawn in
// inks of the ground it is on.
func TestAnIslandsHeaderAndFooterTakeTheTerminalsGround(t *testing.T) {
	u, r, v := splitFrames(t)
	white := rgb(0xffffff)
	u.terms.setColors(gioterm.Colors{Background: white, Foreground: rgb(0x111111)})
	u.backdropStyle = backdropNone
	v.active.Label = "Fix the footer"
	named := v.panes["a"]
	named.Label = v.active.Label
	v.panes["a"] = named
	// strongest is the contrast of area's most legible gray ink, the colored
	// marks and counts having shades of their own; inside the edge and clear
	// of the rounded corners, which show the canvas
	strongest := func(img *image.RGBA, area image.Rectangle) float64 {
		best := 1.0
		area = image.Rect(area.Min.X+16, area.Min.Y+2, area.Max.X-16, area.Max.Y-2)
		for y := area.Min.Y; y < area.Max.Y; y++ {
			for x := area.Min.X; x < area.Max.X; x++ {
				p := img.RGBAAt(x, y)
				if max(p.R, p.G, p.B)-min(p.R, p.G, p.B) > 8 {
					continue
				}
				best = max(best, ui.Contrast(color.NRGBA{R: p.R, G: p.G, B: p.B, A: 0xff}, white))
			}
		}
		return best
	}
	for _, layout := range []bool{false, true} {
		v.hasLayout = layout
		r.settle(t)
		img := renderRig(t, r)
		a, _ := paneBodies(u)
		if a.Empty() {
			t.Fatalf("in a layout %v: no terminal drawn", layout)
		}
		for name, area := range map[string]image.Rectangle{
			"header": image.Rect(a.Min.X, 0, a.Max.X, gtx1(paneHeader)),
			"footer": image.Rect(a.Min.X, rigWindow.Y-gtx1(balloonBand), a.Max.X, rigWindow.Y),
		} {
			if got := strongest(img, area); got < 4.5 {
				t.Errorf("in a layout %v: the %s's strongest gray ink reads at %.2f:1 on the terminal, want 4.5", layout, name, got)
			}
		}
	}
}
