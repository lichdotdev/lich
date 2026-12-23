package ui

import (
	"image"
	"image/color"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/gpu/headless"
	"gioui.org/io/input"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
)

var dialogTestWindow = image.Pt(800, 600)

// dialogRig is a window holding a full-size clickable under a confirm dialog.
type dialogRig struct {
	router  input.Router
	ops     op.Ops
	now     time.Time
	th      *Theme
	state   DialogState
	under   Clickable
	confirm Clickable
	open    bool
	held    bool
}

// frame lays the window out once, dialog first as Layout asks, and reports
// whether the dialog was dismissed and the content under it clicked.
func (r *dialogRig) gtx() layout.Context {
	return layout.Context{
		Ops:         &r.ops,
		Now:         r.now,
		Metric:      unit.Metric{PxPerDp: 1, PxPerSp: 1},
		Constraints: layout.Exact(dialogTestWindow),
		Source:      r.router.Source(),
	}
}

func (r *dialogRig) frame() (dismissed, underClicked bool) {
	r.ops.Reset()
	gtx := r.gtx()
	d := r.th.Dialog(&r.state, r.open, "Discard changes?", "The worktree keeps uncommitted work.")
	d.Actions = []layout.Widget{r.th.Button(&r.confirm, "Discard").Layout}
	d.Held = r.held
	dismissed = d.Layout(gtx)
	underClicked = r.under.Clicked(gtx)
	r.under.Layout(gtx, func(gtx C) D { return Fill(gtx, color.NRGBA{B: 0xff, A: 0xff}, 0) })
	r.router.Frame(&r.ops)
	return dismissed, underClicked
}

// settle opens the dialog and runs its transition to the end.
func (r *dialogRig) settle() {
	r.open = true
	r.frame()
	r.now = r.now.Add(surfaceEnter)
	r.frame()
}

func (r *dialogRig) click(at image.Point) {
	pos := f32.Pt(float32(at.X), float32(at.Y))
	r.router.Queue(
		pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: pos},
		pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Position: pos},
	)
}

func newDialogRig() *dialogRig {
	return &dialogRig{th: testTheme(), now: time.Unix(0, 0)}
}

func TestDialogClosedLetsClicksThrough(t *testing.T) {
	r := newDialogRig()
	r.frame()
	r.click(image.Pt(10, 10))
	if _, clicked := r.frame(); !clicked {
		t.Fatal("closed dialog: the content under it did not get the click")
	}
}

func TestDialogScrimPressDismissesAndBlocksContent(t *testing.T) {
	r := newDialogRig()
	r.settle()
	r.click(image.Pt(10, 10))
	dismissed, clicked := r.frame()
	if !dismissed {
		t.Error("press on the scrim did not dismiss")
	}
	if clicked {
		t.Error("press on the scrim reached the content under it")
	}
}

func TestDialogPanelPressKeepsItOpen(t *testing.T) {
	r := newDialogRig()
	r.settle()
	r.click(dialogTestWindow.Div(2))
	if dismissed, clicked := r.frame(); dismissed || clicked {
		t.Errorf("press on the panel: dismissed %v, content clicked %v; want neither", dismissed, clicked)
	}
}

func TestDialogEscapeDismisses(t *testing.T) {
	r := newDialogRig()
	r.settle()
	r.router.Queue(key.Event{Name: key.NameEscape, State: key.Press})
	if dismissed, _ := r.frame(); !dismissed {
		t.Error("Escape did not dismiss")
	}
}

// TestDialogEscapeReleaseKeepsItOpen proves only the press dismisses: the
// release of an Escape that closed a popup in the dialog comes a frame after
// the popup is gone, and must not take the dialog with it.
func TestDialogEscapeReleaseKeepsItOpen(t *testing.T) {
	r := newDialogRig()
	r.settle()
	r.router.Queue(key.Event{Name: key.NameEscape, State: key.Release})
	if dismissed, _ := r.frame(); dismissed {
		t.Error("an Escape release dismissed the dialog")
	}
}

// Opening focuses the panel, so Tab walks the dialog's own controls in order:
// the footer action, then the ×, which Space presses.
func TestDialogTakesFocusAndCloseButtonDismisses(t *testing.T) {
	r := newDialogRig()
	r.router.Queue(key.FocusEvent{})
	r.settle()
	// app.Window turns an unclaimed Tab into this call.
	r.router.MoveFocus(key.FocusForward)
	r.frame()
	if !r.router.Source().Focused(&r.confirm.Clickable) {
		t.Fatal("Tab after opening did not land on the footer action")
	}
	r.router.MoveFocus(key.FocusForward)
	r.frame()
	r.router.Queue(key.Event{Name: key.NameSpace, State: key.Press}, key.Event{Name: key.NameSpace, State: key.Release})
	if dismissed, _ := r.frame(); !dismissed {
		t.Error("pressing the × did not dismiss")
	}
}

func TestDialogCloseRunsTheTransitionOut(t *testing.T) {
	r := newDialogRig()
	r.settle()
	r.open = false
	r.frame()
	r.now = r.now.Add(dialogExit / 2)
	r.frame()
	r.click(image.Pt(10, 10))
	if _, clicked := r.frame(); clicked {
		t.Error("mid fade-out: the click reached the content, want the scrim still up")
	}
	r.now = r.now.Add(dialogExit)
	r.frame()
	r.click(image.Pt(10, 10))
	if _, clicked := r.frame(); !clicked {
		t.Error("after the fade-out: the click did not reach the content")
	}
}

// The panel is centered at max-w-md over a scrim that darkens the content by
// black at 65% scaled in linear light, as scrimAlpha does: 0xff blue under
// it reads 81.
func TestDialogRendersCenteredPanelOverScrim(t *testing.T) {
	r := newDialogRig()
	r.settle()
	img := dialogRender(t, &r.ops)
	mid := dialogTestWindow.Div(2)
	left, right := mid.X, mid.X
	for near(img.NRGBAAt(left-1, mid.Y), Dark.Popover) {
		left--
	}
	for near(img.NRGBAAt(right+1, mid.Y), Dark.Popover) {
		right++
	}
	if w := right - left + 1; w != int(DialogWidthMD) || left+right+1 != dialogTestWindow.X {
		t.Errorf("panel spans x %d..%d, want %v wide and centered", left, right, DialogWidthMD)
	}
	if got, want := img.NRGBAAt(5, 5).B, uint8(81); got > want+1 || got+1 < want {
		t.Errorf("content under the scrim: blue %d, want %d", got, want)
	}
}

func dialogRender(t *testing.T, ops *op.Ops) *image.NRGBA {
	t.Helper()
	win, err := headless.NewWindow(dialogTestWindow.X, dialogTestWindow.Y)
	if err != nil {
		t.Skipf("no headless GPU: %v", err)
	}
	defer win.Release()
	if err := win.Frame(ops); err != nil {
		t.Fatal(err)
	}
	rgba := image.NewRGBA(image.Rectangle{Max: dialogTestWindow})
	if err := win.Screenshot(rgba); err != nil {
		t.Fatal(err)
	}
	img := image.NewNRGBA(rgba.Rect)
	for y := range dialogTestWindow.Y {
		for x := range dialogTestWindow.X {
			c := rgba.RGBAAt(x, y)
			img.SetNRGBA(x, y, color.NRGBA{c.R, c.G, c.B, c.A})
		}
	}
	return img
}

// A Raw dialog is its widget and nothing else, hung Top of the window's height
// from the top, over the scrim it names: PickerDialog's popup.
func TestDialogRawPanelHangsFromTopOverItsOwnScrim(t *testing.T) {
	r := newDialogRig()
	const top, scrim = 0.14, 0.5
	var raw layout.Constraints
	frame := func() {
		r.ops.Reset()
		gtx := layout.Context{
			Ops: &r.ops, Now: r.now, Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1},
			Constraints: layout.Exact(dialogTestWindow), Source: r.router.Source(),
		}
		d := r.th.Dialog(&r.state, true, "", "")
		d.MaxWidth, d.Top, d.Scrim = 400, top, scrim
		d.Raw = func(gtx C) D {
			raw = gtx.Constraints
			gtx.Constraints = layout.Exact(image.Pt(gtx.Constraints.Max.X, 200))
			return Fill(gtx, r.th.Popover, 0)
		}
		d.Layout(gtx)
		r.under.Layout(gtx, func(gtx C) D { return Fill(gtx, color.NRGBA{B: 0xff, A: 0xff}, 0) })
		r.router.Frame(&r.ops)
	}
	frame()
	r.now = r.now.Add(surfaceEnter)
	frame()
	if raw.Max.X != 400 || raw.Min.X != 400 {
		t.Errorf("the widget is laid out at the panel's width, got %v", raw)
	}
	img := dialogRender(t, &r.ops)
	panelTop := int(top * float32(dialogTestWindow.Y))
	if !near(img.NRGBAAt(dialogTestWindow.X/2, panelTop+5), Dark.Popover) {
		t.Errorf("panel is not at %d px from the top: %v", panelTop, img.NRGBAAt(dialogTestWindow.X/2, panelTop+5))
	}
	if near(img.NRGBAAt(dialogTestWindow.X/2, panelTop-6), Dark.Popover) {
		t.Error("panel starts above its Top")
	}
	// black/50 over 0xff blue, scaled in linear light as scrimAlpha does.
	if got, want := img.NRGBAAt(5, 5).B, uint8(121); got > want+2 || got+2 < want {
		t.Errorf("content under the scrim: blue %d, want %d", got, want)
	}
}

func TestDialogAnimatingCoversTheCloseTransition(t *testing.T) {
	r := newDialogRig()
	if r.state.Animating(r.gtx()) {
		t.Fatal("a dialog that never opened is animating")
	}
	r.settle()
	if !r.state.Animating(r.gtx()) {
		t.Fatal("an open dialog is not animating")
	}
	r.open = false
	r.frame()
	if !r.state.Animating(r.gtx()) {
		t.Fatal("a dialog still fading out is not animating")
	}
	r.now = r.now.Add(dialogExit)
	if r.state.Animating(r.gtx()) {
		t.Fatal("a dialog done fading out is animating")
	}
}

func TestOverlayCountSeesADialogUntilItHasFaded(t *testing.T) {
	r := newDialogRig()
	r.th.Overlays = &OverlayCount{}
	frame := func() bool {
		r.th.Overlays.Frame()
		r.frame()
		r.th.Overlays.Frame()
		return r.th.Overlays.Open()
	}
	if frame() {
		t.Fatal("a closed dialog counted as open")
	}
	r.open = true
	if !frame() {
		t.Fatal("an opening dialog did not count")
	}
	if !r.th.On(color.NRGBA{}).Overlays.Open() {
		t.Fatal("a Theme copy lost the window's count")
	}
	r.open = false
	if !frame() {
		t.Fatal("a fading dialog stopped counting before it faded")
	}
	r.now = r.now.Add(dialogExit)
	frame()
	if frame() {
		t.Fatal("a faded dialog still counts")
	}
}

// A native window over the content, a browser page, sees the dialog's panel
// only where it leaves itself out of Boxes.
func TestOverlayCountBoxesTheSettledPanel(t *testing.T) {
	r := newDialogRig()
	r.th.Overlays = &OverlayCount{}
	r.open = true
	r.th.Overlays.Frame()
	r.frame()
	r.now = r.now.Add(surfaceEnter)
	r.th.Overlays.Frame()
	r.frame()
	boxes := r.th.Overlays.Boxes()
	if len(boxes) != 1 {
		t.Fatalf("boxes %v, want the one panel", boxes)
	}
	b := boxes[0].Box
	if b.Dx() != int(DialogWidthMD) || b.Min.X+b.Max.X != dialogTestWindow.X || b.Min.Y+b.Max.Y != dialogTestWindow.Y {
		t.Errorf("box %v, want %v wide and centered in %v", b, DialogWidthMD, dialogTestWindow)
	}
	r.open = false
	r.frame()
	r.now = r.now.Add(dialogExit)
	r.th.Overlays.Frame()
	r.frame()
	if boxes := r.th.Overlays.Boxes(); len(boxes) != 0 {
		t.Errorf("a faded dialog still boxes %v", boxes)
	}
}

func TestAHeldDialogIgnoresEscapeAndTheScrim(t *testing.T) {
	r := newDialogRig()
	r.held = true
	r.settle()
	r.click(image.Pt(5, 5))
	if dismissed, under := r.frame(); dismissed || under {
		t.Errorf("a press on the scrim: dismissed %v, reached the content %v", dismissed, under)
	}
	r.router.Queue(key.Event{Name: key.NameEscape, State: key.Press})
	if dismissed, _ := r.frame(); dismissed {
		t.Error("Escape dismissed it")
	}
}
