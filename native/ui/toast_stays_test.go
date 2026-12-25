package ui

import (
	"image"
	"strconv"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
)

func failed(title string) Toast { return Toast{Variant: ToastError, Title: title} }

func TestAnErrorStaysAndTheOthersKeepTheirTime(t *testing.T) {
	for _, tc := range []struct {
		toast Toast
		want  time.Duration
	}{
		{failed("Couldn't push fix/lsp"), ToastForever},
		{Toast{Variant: ToastError, Title: "x", Duration: time.Second}, time.Second},
		{Toast{Variant: ToastSuccess, Title: "Pushed"}, toastLifetime},
		{Toast{Title: "Closed", Duration: 10 * time.Second}, 10 * time.Second},
	} {
		e := &toastEntry{Toast: tc.toast}
		if got := e.duration(); got != tc.want {
			t.Errorf("%+v: stays %v, want %v", tc.toast, got, tc.want)
		}
	}
}

func TestTheSameFailureUpdatesTheToastUp(t *testing.T) {
	var s toastStack
	now := time.Now()
	s.show(failed("Couldn't push fix/lsp"), now)
	s.show(failed("Could not check out main"), now)
	again := failed("Couldn't push fix/lsp")
	again.Description = "fatal: the remote hung up"
	s.show(again, now)
	if len(s.entries) != 2 {
		t.Fatalf("%d toasts, want the repeat to update the first", len(s.entries))
	}
	if got := s.entries[1].Description; got != again.Description {
		t.Errorf("description %q, want the newest reason", got)
	}
}

// closeOf is the centre of the × of the i-th toast, front first.
func (r *toasterRig) closeOf(i int) f32.Point {
	r.t.Helper()
	v := &r.state.stack.entries[i].view
	if v.closeAt.Empty() {
		r.t.Fatalf("toast %d has no ×", i)
	}
	c := v.closeAt.Add(v.bodyAt).Min.Add(v.closeAt.Size().Div(2))
	at := v.place.Transform(f32.Pt(float32(c.X), float32(c.Y)))
	anchor := image.Pt(r.size.X-int(toastOffsetSide)-int(toastWidth), int(toastOffsetTop))
	if r.pos.bottom() {
		anchor.Y = r.size.Y - int(toastOffsetBottom)
	}
	return at.Add(f32.Pt(float32(anchor.X), float32(anchor.Y)))
}

func TestAnErrorIsClosedByItsX(t *testing.T) {
	r := newToasterRig(t)
	dismissed := 0
	push := failed("Couldn't push fix/lsp")
	push.OnDismiss = func() { dismissed++ }
	id := r.state.Show(push)
	r.settle()
	r.click(r.closeOf(0))
	if r.live(id) || dismissed != 1 {
		t.Errorf("live %v, OnDismiss ran %d times", r.live(id), dismissed)
	}
}

func (r *toasterRig) click(at f32.Point) {
	r.pointer(pointer.Move, at)
	r.frame()
	r.pointer(pointer.Press, at)
	r.pointer(pointer.Release, at)
	r.frame()
	r.frame()
}

func TestAToastThatAlreadyDismissesGetsNoX(t *testing.T) {
	later := failed("Update failed")
	later.Cancel = &ToastButton{Label: "Dismiss"}
	restart := failed("Claude exited")
	restart.Action = &ToastButton{Label: "Restart", OnClick: func() {}}
	for _, tc := range []struct {
		toast Toast
		want  bool
	}{{later, false}, {restart, true}, {Toast{Variant: ToastSuccess, Title: "Pushed"}, false}, {failed("x"), true}} {
		if got := closable(tc.toast); got != tc.want {
			t.Errorf("%s: ×=%v, want %v", tc.toast.Title, got, tc.want)
		}
	}
}

func (r *toasterRig) reachable() (n, top int) {
	top = r.size.Y
	for _, e := range r.state.stack.entries {
		if e.view.canHit {
			n++
			top = min(top, r.size.Y-int(toastOffsetBottom)+boundsOf(e.view.place, e.view.boxSize).Min.Y)
		}
	}
	return n, top
}

// The open pile shows every toast that fits under the window's top, and keeps
// the ones that do not for when those in front are closed.
func TestTheOpenPileShowsEveryToastThatFits(t *testing.T) {
	for _, tc := range []struct {
		height, errors int
		all            bool
	}{{600, 6, true}, {260, 6, false}} {
		r := newToasterRig(t)
		r.size, r.pos = image.Pt(800, tc.height), ToastBottomRight
		for i := range tc.errors {
			r.state.Show(failed("Failure " + strconv.Itoa(i)))
		}
		r.settle()
		if n, _ := r.reachable(); n != toastVisibleAmount {
			t.Errorf("height %d at rest: %d toasts, want %d", tc.height, n, toastVisibleAmount)
		}
		r.pointer(pointer.Move, f32.Pt(700, float32(tc.height-int(toastOffsetBottom)-10)))
		r.settle()
		r.settle()
		n, top := r.reachable()
		if tc.all != (n == tc.errors) || n < 1 {
			t.Errorf("height %d open: %d of %d toasts", tc.height, n, tc.errors)
		}
		if top < 0 {
			t.Errorf("height %d open: the pile reaches %d, past the window's top", tc.height, top)
		}
	}
}

// By keyboard, closing the front one brings the next forward with the focus
// on its ×.
func TestClosingByKeyboardFocusesTheNextX(t *testing.T) {
	r := newToasterRig(t)
	r.pos = ToastBottomRight
	r.state.Show(failed("older"))
	front := r.state.Show(failed("newer"))
	r.settle()
	entries := r.state.stack.entries
	r.router.Source().Execute(key.FocusCmd{Tag: &entries[0].view.close.Clickable})
	r.frame()
	r.router.Queue(key.Event{Name: key.NameSpace, State: key.Press}, key.Event{Name: key.NameSpace, State: key.Release})
	r.frame()
	r.frame()
	if r.live(front) {
		t.Fatal("Space on the × did not close the front toast")
	}
	if !r.router.Source().Focused(&entries[1].view.close.Clickable) {
		t.Error("the focus did not move to the next ×")
	}
}
