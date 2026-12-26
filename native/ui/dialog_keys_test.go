package ui

import (
	"testing"

	"gioui.org/io/key"
)

// Tab goes round the dialog's own controls, both ways, and never out to what
// is under it.
func TestDialogKeepsTabInside(t *testing.T) {
	for name, dir := range map[string]key.FocusDirection{"Tab": key.FocusForward, "Shift+Tab": key.FocusBackward} {
		t.Run(name, func(t *testing.T) {
			r := newDialogRig()
			r.router.Queue(key.FocusEvent{})
			r.settle()
			visits := 0
			for range 12 {
				r.router.MoveFocus(dir)
				r.frame()
				r.frame()
				if r.router.Source().Focused(&r.under.Clickable) {
					t.Fatal("the focus left the dialog")
				}
				if r.router.Source().Focused(&r.confirm.Clickable) {
					visits++
				}
			}
			if visits < 2 {
				t.Errorf("12 presses reached the footer action %d times; want it again each round", visits)
			}
		})
	}
}

// A focus dropped with the dialog up, a control gone or a menu shut, comes
// back to the dialog instead of leaving the next Tab to the window.
func TestDialogTakesADroppedFocusBack(t *testing.T) {
	r := newDialogRig()
	r.settle()
	r.gtx().Execute(key.FocusCmd{})
	r.frame()
	if r.router.Source().Focused(nil) {
		t.Error("the open dialog left the focus nowhere")
	}
}
