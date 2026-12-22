package main

import (
	"image/color"
	"testing"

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
