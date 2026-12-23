package main

import (
	"context"
	"image"
	"image/color"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/input"
	"gioui.org/io/pointer"
	driver "github.com/lichdotdev/gio-driver"

	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/gioterm"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

// Every pane of the layout on screen has a footer that reads its checkout,
// another project's included; out of the layout nothing more is read.
func TestALayoutsPanesCheckoutsAreAllPolled(t *testing.T) {
	m, _ := newLayoutsModel(t)
	ctx := context.Background()
	m.splitBeside(ctx, "orch", "wa", edgeRight, false)
	got := m.shownPaths()
	slices.Sort(got)
	if !slices.Equal(got, []string{"/dev/lich", "/dev/plugin"}) {
		t.Errorf("polls git at %q, want both panes' checkouts", got)
	}
	m.setActive(ctx, "notes")
	if got := m.shownPaths(); !slices.Equal(got, []string{"/dev/lich"}) {
		t.Errorf("polls git at %q out of the layout, want the project's alone", got)
	}
}

// Another pane's footer takes no click, so nothing on it looks as if it did:
// no hand cursor, no tooltip, no click target.
func TestAnUnfocusedPanesFooterIsInert(t *testing.T) {
	u, r, v := splitFrames(t)
	u.model.git = map[string]backend.DiffStats{"/repo/b": {Branch: "feat/b", Files: 2, Added: 3}}
	u.git = newGitPanel(u.ctx, u.client, &u.root, r.invalidate, func(ui.Toast) {}, "monospace", 12)
	u.footer.git = u.git
	b := v.panes["b"]
	b.shown, b.path = "/repo/b", "/repo/b"
	v.panes["b"] = b
	r.settle(t)
	_, body := paneBodies(u)
	band := image.Rect(body.Min.X, rigWindow.Y-gtx1(balloonBand), body.Max.X, rigWindow.Y)
	r.waitFor(t, "feat/b")
	for _, n := range r.nodes() {
		if n.Desc.Gestures&input.ClickGesture != 0 && n.Desc.Bounds.In(band) && !n.Desc.Bounds.Empty() {
			t.Errorf("a click target at %v on another pane's footer", n.Desc.Bounds)
		}
	}
	rest := r.drawn()
	y := rigWindow.Y - gtx1(balloonInset) - gtx1(footItemHeight)/2
	for x := band.Min.X + 4; x < band.Max.X; x += 12 {
		r.hover(f32.Pt(float32(x), float32(y)))
		if got := r.router.Cursor(); got == pointer.CursorPointer {
			t.Fatalf("a hand cursor at x=%d on another pane's footer", x)
		}
		r.now = r.now.Add(2 * time.Second)
		r.settle(t)
		if got := r.drawn(); got != rest {
			t.Fatalf("hovering x=%d on another pane's footer drew something more:\n%s", x, got)
		}
	}
}

// A footer item that does not fit is left out whole, never squeezed, in every
// language.
func TestAFooterItemIsDrawnWholeOrLeftOut(t *testing.T) {
	u, r := stageFrames(t, dockArtifacts)
	in := busySession()
	in.delegates = 3
	in.git.Added, in.git.Deleted = 120, 45
	slots := withDelegates(footerSlots(allItems(), in), in)
	current := i18n.Current()
	t.Cleanup(func() { i18n.SetCurrent(current) })
	var squeezed []string
	r.draw = func(gtx C, th *ui.Theme) {
		u.theme = th
		for _, locale := range i18n.Locales {
			i18n.SetCurrent(locale)
			for _, s := range slots {
				one := []footerSlot{s}
				draw := func(gtx C, s footerSlot) D { return u.footer.slot(gtx, th, s, in) }
				h := gtx.Dp(footItemHeight)
				_, whole := u.footer.fit(gtx, one, 1<<20, 0, h, draw)
				for room := 1; room < whole; room++ {
					if items, w := u.footer.fit(gtx, one, room, 0, h, draw); len(items) > 0 {
						squeezed = append(squeezed, strings.Join([]string{string(locale), s.ID}, " "))
						t.Logf("%s %s: %dpx drawn in %dpx, whole it is %d", locale, s.ID, w, room, whole)
						break
					}
				}
			}
		}
	}
	r.frame()
	if len(squeezed) > 0 {
		t.Errorf("squeezed: %q", squeezed)
	}
}

// The Review changes guide points at the changes wherever the footer it
// follows shows them: a chat's stand on its composer's line.
func TestTheReviewGuidePointsAtAChatsChanges(t *testing.T) {
	for followed, want := range map[bool]bool{true: true, false: false} {
		u, r := stageFrames(t, dockArtifacts)
		tour := &driver.Tour{Steps: []driver.Step{{Anchor: tourReviewChip}}}
		u.footer.tour = tour
		tour.Start()
		r.draw = func(gtx C, th *ui.Theme) {
			tour.Layout(gtx, func(gtx C) D {
				return u.footer.crumbChanges(gtx, th, footerSlot{ID: "changes"}, backend.DiffStats{Files: 1, Added: 2}, followed, ui.TextXS)
			})
		}
		r.frame()
		// the driver tells nobody whether a step's anchor was laid out
		if got := reflect.ValueOf(tour).Elem().FieldByName("drawn").Bool(); got != want {
			t.Errorf("followed=%v: anchored %v, want %v", followed, got, want)
		}
	}
}

// ownShare is the least of a blank terminal that keeps its own color under the
// dots: they leave 97%, and a mesh over it 60%.
const ownShare = 0.9

// inkShare is the share of area's pixels drawn in c.
func inkShare(img *image.RGBA, area image.Rectangle, c color.NRGBA) float64 {
	n := 0
	for y := area.Min.Y; y < area.Max.Y; y++ {
		for x := area.Min.X; x < area.Max.X; x++ {
			if inkNear(img.RGBAAt(x, y), c) {
				n++
			}
		}
	}
	return float64(n) / float64(area.Dx()*area.Dy())
}

// A terminal colored apart from the interface, under the dotted backdrop, is
// the whole island: the dots run on its color, another pane's dim stays in it,
// and no frame of a split shows another ground.
func TestATerminalsOwnColorIsTheWholeIsland(t *testing.T) {
	u, r, v := splitFrames(t)
	own := color.NRGBA{R: 0x2a, G: 0x4d, B: 0x3a, A: 0xff}
	u.terms.setColors(gioterm.Colors{Background: own, Foreground: color.NRGBA{R: 0xee, G: 0xee, B: 0xee, A: 0xff}})
	u.backdropStyle, u.grainStrength = backdropGrain, 1
	v.hasLayout = false
	r.settle(t)
	// across the island: what a pane gives up as it moves is at its right
	beside := image.Rect(16, rigWindow.Y/3, rigWindow.X-16, rigWindow.Y*2/3)
	ground := func(when string) {
		t.Helper()
		if got := inkShare(renderRig(t, r), beside, own); got < ownShare {
			t.Fatalf("%s: %.0f%% of the island is the terminal's %v, want the dots over it and no other ground", when, got*100, own)
		}
	}
	ground("alone")
	v.hasLayout = true
	for range 12 {
		r.frame()
		ground("splitting")
		r.now = r.now.Add(frameStep)
	}
	r.settle(t)
	img := renderRig(t, r)
	a, b := paneBodies(u)
	for name, pane := range map[string]image.Rectangle{"focused": a, "other": b} {
		if got := img.RGBAAt(pane.Min.X+1, pane.Max.Y-1); !inkNear(got, own) {
			t.Errorf("%s pane's margin is %v, want the terminal's %v", name, got, own)
		}
		if got := inkShare(img, pane, own); got < ownShare {
			t.Errorf("%s pane: %.0f%% of it is the terminal's color, want the dots over it, not a mesh", name, got*100)
		}
	}
}
