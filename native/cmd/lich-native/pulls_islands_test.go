package main

import (
	"encoding/json"
	"image"
	"image/color"
	"net/http"
	"testing"
	"time"

	"gioui.org/f32"

	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

// gutterProbe is a point of the page just past the gutter, inside a row tooltip.
const gutterProbe = 4

// pullsPageX is where the pull request's island starts beside the list's.
var pullsPageX = int(pullsListWidth + gutter)

func opaque(c color.NRGBA) color.RGBA { return color.RGBA{R: c.R, G: c.G, B: c.B, A: 255} }

// grounded paints the window's canvas under the screen, as the window does.
func grounded(r *frameRig, p ui.Palette) {
	r.theme.Palette, r.theme.Surface = p, p.Sidebar
	r.ground = p.Canvas
}

// wantTwoIslands is the canvas in the gutter and round both islands.
func wantTwoIslands(t *testing.T, r *frameRig) {
	t.Helper()
	img := renderRig(t, r)
	canvas, island := opaque(r.theme.Canvas), opaque(r.theme.Sidebar)
	w, h := r.size.X, r.size.Y
	for x := int(pullsListWidth); x < pullsPageX; x++ {
		for y := range h {
			if got := img.RGBAAt(x, y); got != canvas {
				t.Fatalf("the gutter at %d,%d is %v, want the canvas %v", x, y, got, canvas)
			}
		}
	}
	for _, span := range [][2]int{{0, int(pullsListWidth) - 1}, {pullsPageX, w - 1}} {
		for _, p := range []image.Point{{X: span[0]}, {X: span[1]}, {X: span[0], Y: h - 1}, {X: span[1], Y: h - 1}} {
			if got := img.RGBAAt(p.X, p.Y); got != canvas {
				t.Errorf("the corner %v is %v, want it rounded onto the canvas %v", p, got, canvas)
			}
		}
		for _, x := range span {
			if got := img.RGBAAt(x, h/2); got != island {
				t.Errorf("the edge at %d,%d is %v, want the island %v", x, h/2, got, island)
			}
		}
	}
}

func TestPullsListAndPageAreTwoIslands(t *testing.T) {
	for name, palette := range map[string]ui.Palette{"dark": ui.Dark, "light": ui.Light} {
		t.Run(name, func(t *testing.T) {
			u, r := pullsFrames(t)
			grounded(r, palette)
			r.waitFor(t, "fix → main")
			if u.pulls.single {
				t.Fatal("a wide window holds one island")
			}
			wantTwoIslands(t, r)
		})
	}
}

func TestPullsIslandsAreEdgedWhereTheCanvasBlends(t *testing.T) {
	_, r := pullsFrames(t)
	palette := ui.Dark
	palette.Canvas = palette.Sidebar
	grounded(r, palette)
	r.waitFor(t, "fix → main")
	img := renderRig(t, r)
	edge := opaque(ui.Over(palette.Sidebar, palette.Border))
	y := r.size.Y / 2
	for _, x := range []int{0, int(pullsListWidth) - 1, pullsPageX, r.size.X - 1} {
		if got := img.RGBAAt(x, y); got != edge {
			t.Errorf("at %d the edge is %v, want %v", x, got, edge)
		}
	}
	if got := img.RGBAAt(int(pullsListWidth+gutter/2), y); got != opaque(palette.Canvas) {
		t.Errorf("the gutter is %v, want the canvas: no rule in it", got)
	}
}

func TestPullsSplitsFromTheWidthThatHoldsBoth(t *testing.T) {
	for _, width := range []int{int(pullsSingleWidth) - 1, int(pullsSingleWidth)} {
		u, r := pullsFrames(t)
		r.size = image.Pt(width, 800)
		grounded(r, ui.Dark)
		r.waitFor(t, "Fix the thing")
		two := width >= int(pullsSingleWidth)
		want := opaque(ui.Dark.Sidebar)
		if two {
			want = opaque(ui.Dark.Canvas)
		}
		if got := pixelAt(t, r, image.Pt(int(pullsListWidth+gutter/2), 400)); got != want || u.pulls.single == two {
			t.Errorf("at %d: %v where the gutter would be, single %v", width, got, u.pulls.single)
		}
	}
}

// pullsAnswering is the screen over a backend answering answer, on the canvas.
func pullsAnswering(t *testing.T, answer func(string, []json.RawMessage) (any, int)) *frameRig {
	t.Helper()
	r := newFrameRig(rigWindow, nil)
	grounded(r, ui.Dark)
	client := (&rpcStub{answer: answer}).client(t)
	u := &window{ctx: t.Context(), client: client, model: newModel(client, r.invalidate)}
	u.pulls = newPullsScreen(newPullsStore(t.Context(), client, newForgeStore(client, r.invalidate), r.invalidate), &u.root)
	u.pulls.show(backend.Project{ID: "p", Path: "/repo"}, "main", 0)
	r.draw = func(gtx C, th *ui.Theme) {
		u.theme = th
		u.root.Layout(gtx, func(gtx C) D {
			u.applyPulls(u.pulls.layout(gtx, th))
			return D{Size: gtx.Constraints.Max}
		})
	}
	return r
}

func TestPullsKeepsBothIslandsWithNoneToRead(t *testing.T) {
	r := pullsAnswering(t, func(method string, _ []json.RawMessage) (any, int) {
		if method == "project.ListPullRequests" {
			return []backend.PRSummary{}, http.StatusOK
		}
		return nil, http.StatusOK
	})
	r.frames(3)
	time.Sleep(50 * time.Millisecond)
	r.frames(3)
	wantTwoIslands(t, r)
}

func TestPullsKeepsBothIslandsWhileItReads(t *testing.T) {
	hold := make(chan struct{})
	r := pullsAnswering(t, func(string, []json.RawMessage) (any, int) {
		<-hold
		return nil, http.StatusOK
	})
	// After the backend's own cleanup is registered, so it runs first: closing
	// the server waits for the calls held here.
	t.Cleanup(func() { close(hold) })
	r.frames(2)
	wantTwoIslands(t, r)
}

func TestThePullsAccountGateIsOneIsland(t *testing.T) {
	r := pullsAnswering(t, func(method string, _ []json.RawMessage) (any, int) {
		if method == "project.GitHubAccountOf" {
			return backend.GitHubAccountState{Accounts: []string{"github.com/a", "github.com/b"}}, http.StatusOK
		}
		return nil, http.StatusOK
	})
	r.waitFor(t, i18n.T("pulls.pullsAccount.chooseTitle"))
	if got := pixelAt(t, r, image.Pt(int(pullsListWidth+gutter/2), 20)); got != opaque(ui.Dark.Sidebar) {
		t.Errorf("where the gutter would be is %v, want one island", got)
	}
}

func TestAClickInThePullsGutterDoesNothing(t *testing.T) {
	u, r := pullsFrames(t)
	r.waitFor(t, "fix → main")
	row := r.at(t, "Draft work")
	r.queueClick(f32.Pt(float32(pullsListWidth+gutter/2), row.Y))
	r.frames(2)
	if got := u.pulls.selected; got != 7 {
		t.Errorf("a click in the gutter opened #%d", got)
	}
}

// A row's tooltip opens at its right, over the gutter and the page's island.
func TestAPullsRowTooltipCrossesTheGutterWhole(t *testing.T) {
	_, r := pullsFrames(t)
	grounded(r, ui.Dark)
	r.waitFor(t, "fix → main")
	row := r.at(t, "Draft work")
	r.hover(row)
	r.frames(3)
	img := renderRig(t, r)
	// In the card's top padding, clear of its text.
	y := int(row.Y) - 8
	card := img.RGBAAt(pullsPageX+gutterProbe, y)
	if card == opaque(ui.Dark.Sidebar) {
		t.Fatalf("no tooltip over the page's island at y %d", y)
	}
	for x := pullsPageX - 1; x < pullsPageX+gutterProbe; x++ {
		if got := img.RGBAAt(x, y); got != card {
			t.Errorf("the tooltip is cut at %d: %v, want %v", x, got, card)
		}
	}
}
