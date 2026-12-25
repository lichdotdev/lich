package main

import (
	"image"
	"image/color"
	"testing"

	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

// An agent's action stands on the secondary button's fill, and lich's name in
// the title reads in the muted color: both were lost on the island.
func TestTheWelcomesButtonsAndNameReadOnTheIsland(t *testing.T) {
	for name, palette := range map[string]ui.Palette{"dark": ui.Dark, "light": ui.Light} {
		t.Run(name, func(t *testing.T) {
			_, r, _ := welcomeRig(t, installedClaude)
			r.theme.Palette, r.theme.Surface = palette, palette.Sidebar
			r.frames(3)
			fill := r.theme.On(r.theme.Sidebar).Lifted()
			for _, label := range []string{"shell.welcome.install", "shell.welcome.signIn"} {
				box := labelBox(t, r, i18n.T(label))
				if in := image.Pt(box.Min.X-4, box.Min.Y+halfLine); !pixelIs(t, r, in, fill) {
					t.Errorf("%s is filled %v, want the secondary button's %v", label, pixelAt(t, r, in), fill)
				}
			}
			title := labelBox(t, r, "lich")
			if !drawnIn(t, r, image.Rect(title.Min.X, title.Min.Y, title.Min.X+120, title.Min.Y+int(welcomeTitleLeading)), r.theme.MutedForeground) {
				t.Errorf("lich is not drawn in %v", r.theme.MutedForeground)
			}
		})
	}
}

// drawnIn is whether any pixel of box is c.
func drawnIn(t *testing.T, r *frameRig, box image.Rectangle, c color.NRGBA) bool {
	t.Helper()
	img := renderRig(t, r)
	for y := box.Min.Y; y < box.Max.Y; y++ {
		for x := box.Min.X; x < box.Max.X; x++ {
			if p := img.RGBAAt(x, y); p.R == c.R && p.G == c.G && p.B == c.B {
				return true
			}
		}
	}
	return false
}

func TestAShortWelcomeKeepsItsBooksClearOfTheLineUnderThem(t *testing.T) {
	for height := 500; height <= 760; height += 20 {
		// Every agent, so the books run past a short window.
		var all []backend.DetectedProvider
		for _, id := range []string{"claude", "codex", "antigravity", "opencode", "omp", "crush", "cursor", "kiro"} {
			all = append(all, backend.DetectedProvider{ID: id, Name: id, Installed: true})
		}
		_, r, _ := welcomeRig(t, all)
		r.size = image.Pt(800, height)
		r.frames(3)
		label := labelBox(t, r, i18n.T("shell.welcome.continue"))
		img := renderRig(t, r)
		island := color.RGBA(r.theme.Sidebar)
		top := label.Min.Y
		for x := label.Min.X + 4; top > 0; top-- {
			if p := img.RGBAAt(x, top-1); color.NRGBA(p) != r.theme.Primary {
				break
			}
		}
		for y := top - 1; y >= top-int(welcomeClipGap); y-- {
			for x := 8; x < r.size.X-24; x++ {
				if img.RGBAAt(x, y) != island {
					t.Fatalf("height %d: a book is drawn %d above the way out, want %v clear", height, top-y-1, welcomeClipGap)
				}
			}
		}
	}
}
