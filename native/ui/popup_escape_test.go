package ui

import (
	"fmt"
	"image"
	"testing"
	"time"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"
)

// escapeRig is a window whose body lays popups out, drawn with a frame a
// second so every motion has ended.
type escapeRig struct {
	menuRig
	now  time.Time
	body func(gtx C)
}

func newEscapeRig() *escapeRig {
	return &escapeRig{size: image.Pt(800, 600), now: time.Unix(0, 0)}
}

func (g *escapeRig) frame() {
	g.ops.Reset()
	gtx := layout.Context{Ops: &g.ops, Source: g.router.Source(), Now: g.now, Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Constraints: layout.Exact(g.size)}
	g.root.Layout(gtx, func(gtx C) D { g.body(gtx); return D{Size: g.size} })
	g.router.Frame(&g.ops)
	g.now = g.now.Add(time.Second)
}

// settle draws the frames asked for, as the window does, until none is.
func (g *escapeRig) settle(t *testing.T) {
	t.Helper()
	for range 20 {
		g.frame()
		if _, wake := g.router.WakeupTime(); !wake {
			return
		}
	}
	t.Fatal("the window never went still")
}

func (g *escapeRig) escape() {
	g.press(key.NameEscape)
	g.frame()
	g.frame()
}

func trigger(C) D { return D{Size: triggerSize} }

// A search or a row in a panel takes the focus from its backdrop, and Escape
// still closes the panel.
func TestEscapeClosesAPanelWhoseFieldHasTheFocus(t *testing.T) {
	g, th := newEscapeRig(), testTheme()
	var s DropdownPanelState
	var search widget.Editor
	g.body = func(gtx C) {
		th.DropdownPanel(&g.root, &s, dropdownWidth, func(gtx C, th *Theme) D { return th.Input(&search, "").Layout(gtx) }).Layout(gtx, trigger)
	}
	g.frame()
	s.OpenAt(triggerAt)
	g.frame()
	g.router.Source().Execute(key.FocusCmd{Tag: &search})
	g.frame()
	if !g.router.Source().Focused(&search) {
		t.Fatal("the search did not take the focus")
	}
	g.escape()
	if s.Opened() {
		t.Error("Escape left the panel open")
	}
}

// An Escape a widget of the panel answers, as a name being edited does, is not
// the panel's.
func TestAnEscapeThePanelsContentTakesLeavesItOpen(t *testing.T) {
	g, th := newEscapeRig(), testTheme()
	var s DropdownPanelState
	var search widget.Editor
	g.body = func(gtx C) {
		th.DropdownPanel(&g.root, &s, dropdownWidth, func(gtx C, th *Theme) D {
			if search.Text() != "" {
				if _, ok := gtx.Event(key.Filter{Focus: &search, Name: key.NameEscape}); ok {
					search.SetText("")
				}
			}
			return th.Input(&search, "").Layout(gtx)
		}).Layout(gtx, trigger)
	}
	g.frame()
	s.OpenAt(triggerAt)
	search.SetText("a")
	g.frame()
	g.router.Source().Execute(key.FocusCmd{Tag: &search})
	g.frame()
	g.escape()
	if !s.Opened() || search.Text() != "" {
		t.Fatalf("first Escape: open %v, search %q; want open and empty", s.Opened(), search.Text())
	}
	g.escape()
	if s.Opened() {
		t.Error("second Escape left the panel open")
	}
}

// Escape closes what is on top alone: the menu or the panel opened in a
// dialog, then the dialog.
func TestEscapeClosesAPopupInADialogBeforeTheDialog(t *testing.T) {
	th := testTheme()
	var search widget.Editor
	cases := map[string]func(root *Root) (layout func(gtx C) D, open func(), opened func() bool){
		"menu": func(root *Root) (func(gtx C) D, func(), func() bool) {
			var s MenuState
			return func(gtx C) D { return th.DropdownMenu(root, &s, []MenuEntry{{Label: "A"}}).Layout(gtx, trigger) },
				func() { s.OpenAt(image.Point{}) }, s.Opened
		},
		"panel": func(root *Root) (func(gtx C) D, func(), func() bool) {
			var s DropdownPanelState
			return func(gtx C) D {
				return th.DropdownPanel(root, &s, dropdownWidth, func(gtx C, th *Theme) D { return th.Input(&search, "").Layout(gtx) }).Layout(gtx, trigger)
			}, func() { s.OpenAt(image.Point{}) }, s.Opened
		},
		"panel with its search focused": func(root *Root) (func(gtx C) D, func(), func() bool) {
			var s DropdownPanelState
			focus := false
			return func(gtx C) D {
				d := th.DropdownPanel(root, &s, dropdownWidth, func(gtx C, th *Theme) D { return th.Input(&search, "").Layout(gtx) }).Layout(gtx, trigger)
				if focus {
					gtx.Execute(key.FocusCmd{Tag: &search})
					focus = false
				}
				return d
			}, func() { s.OpenAt(image.Point{}); focus = true }, s.Opened
		},
	}
	for name, build := range cases {
		t.Run(name, func(t *testing.T) {
			g := newEscapeRig()
			popup, open, opened := build(&g.root)
			var s DialogState
			shown := true
			g.body = func(gtx C) {
				d := th.Dialog(&s, shown, "Title", "")
				d.Root, d.Body = &g.root, popup
				if d.Layout(gtx) {
					shown = false
				}
			}
			g.frame()
			g.frame()
			open()
			g.frame()
			g.frame()
			if !opened() {
				t.Fatal("the popup did not open")
			}
			g.escape()
			if opened() || !shown {
				t.Fatalf("first Escape: popup open %v, dialog open %v; want only the dialog", opened(), shown)
			}
			g.escape()
			if shown {
				t.Error("second Escape left the dialog open")
			}
		})
	}
}

// A dialog a panel's row opened stands over it and takes the first Escape.
func TestEscapeClosesADialogOverAPanelFirst(t *testing.T) {
	g, th := newEscapeRig(), testTheme()
	var p DropdownPanelState
	var s DialogState
	shown := false
	g.body = func(gtx C) {
		d := th.Dialog(&s, shown, "Title", "")
		d.Root = &g.root
		if d.Layout(gtx) {
			shown = false
		}
		th.DropdownPanel(&g.root, &p, dropdownWidth, func(gtx C, _ *Theme) D { return D{Size: image.Pt(gtx.Constraints.Max.X, 40)} }).Layout(gtx, trigger)
	}
	g.frame()
	p.OpenAt(triggerAt)
	g.frame()
	shown = true
	g.frame()
	g.frame()
	g.escape()
	if shown || !p.Opened() {
		t.Fatalf("first Escape: dialog open %v, panel open %v; want only the panel", shown, p.Opened())
	}
	g.escape()
	if p.Opened() {
		t.Error("second Escape left the panel open")
	}
}

// A dialog opened over a popup by a shortcut, as the palette is, takes the
// focus with it when it closes; the popup under it takes it back, and never
// from the dialog or from a field.
func TestAPopupTakesTheKeyboardBackFromADialogThatClosed(t *testing.T) {
	th := testTheme()
	th.Overlays = &OverlayCount{}
	cases := map[string]func(root *Root) (layout func(gtx C), open func(), opened func() bool, keys event.Tag){
		"menu": func(root *Root) (func(gtx C), func(), func() bool, event.Tag) {
			var s MenuState
			return func(gtx C) { th.DropdownMenu(root, &s, []MenuEntry{{Label: "A"}}).Layout(gtx, trigger) },
				func() { s.OpenAt(image.Point{}) }, s.Opened, &s.backdrop
		},
		"panel": func(root *Root) (func(gtx C), func(), func() bool, event.Tag) {
			var s DropdownPanelState
			return func(gtx C) {
				th.DropdownPanel(root, &s, dropdownWidth, func(gtx C, _ *Theme) D { return D{Size: image.Pt(gtx.Constraints.Max.X, 40)} }).Layout(gtx, trigger)
			}, func() { s.OpenAt(image.Point{}) }, s.Opened, &s.backdrop
		},
	}
	for name, build := range cases {
		for _, popupFirst := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s, laid out first %v", name, popupFirst), func(t *testing.T) {
				g := newEscapeRig()
				popup, open, opened, keys := build(&g.root)
				var s DialogState
				var field widget.Editor
				shown, asked := false, false
				dialog := func(gtx C) {
					if !shown && !s.Animating(gtx) {
						return
					}
					d := th.Dialog(&s, shown, "", "")
					d.Raw = func(gtx C) D {
						if asked {
							gtx.Execute(key.FocusCmd{Tag: &field})
							asked = false
						}
						return th.Input(&field, "").Layout(gtx)
					}
					if d.Layout(gtx) {
						shown = false
					}
				}
				g.body = func(gtx C) {
					th.Overlays.Frame()
					defer th.Overlays.Settle(gtx)
					if popupFirst {
						popup(gtx)
						dialog(gtx)
						return
					}
					dialog(gtx)
					popup(gtx)
				}
				g.frame()
				open()
				g.settle(t)
				shown, asked = true, true
				for range 4 {
					g.frame()
					if !g.router.Source().Focused(&field) {
						t.Fatal("the popup took the focus from the dialog's field")
					}
				}
				shown = false
				g.settle(t)
				if !g.router.Source().Focused(keys) {
					t.Error("the popup did not take the focus back")
				}
				g.press(key.NameEscape)
				g.settle(t)
				if opened() {
					t.Error("Escape no longer closes the popup")
				}
			})
		}
	}
}

// A held key repeats as presses with no release between them: the Escape that
// closed a popup is not one for what is under it until the key goes up.
func TestAHeldEscapeClosesOneThing(t *testing.T) {
	th := testTheme()
	th.Overlays = &OverlayCount{}
	cases := map[string]func(root *Root) (layout func(gtx C), open func(), opened func() bool){
		"menu": func(root *Root) (func(gtx C), func(), func() bool) {
			var s MenuState
			return func(gtx C) { th.DropdownMenu(root, &s, []MenuEntry{{Label: "A"}}).Layout(gtx, trigger) },
				func() { s.OpenAt(image.Point{}) }, s.Opened
		},
		"panel": func(root *Root) (func(gtx C), func(), func() bool) {
			var s DropdownPanelState
			return func(gtx C) {
				th.DropdownPanel(root, &s, dropdownWidth, func(gtx C, _ *Theme) D { return D{Size: image.Pt(gtx.Constraints.Max.X, 40)} }).Layout(gtx, trigger)
			}, func() { s.OpenAt(image.Point{}) }, s.Opened
		},
		"dialog": func(root *Root) (func(gtx C), func(), func() bool) {
			var s DialogState
			shown := false
			return func(gtx C) {
				d := th.Dialog(&s, shown, "Title", "")
				d.Root = root
				if d.Layout(gtx) {
					shown = false
				}
			}, func() { shown = true }, func() bool { return shown }
		},
	}
	for name, build := range cases {
		t.Run(name, func(t *testing.T) {
			g := newEscapeRig()
			popup, open, opened := build(&g.root)
			below := 0
			g.body = func(gtx C) {
				th.Overlays.TakeHeldEscape(gtx)
				popup(gtx)
				for {
					ev, ok := gtx.Event(key.Filter{Name: key.NameEscape, Optional: key.ModShift})
					if !ok {
						break
					}
					if e, ok := ev.(key.Event); ok && e.State == key.Press {
						below++
					}
				}
			}
			escape := func(states ...key.State) {
				for _, state := range states {
					g.router.Queue(key.Event{Name: key.NameEscape, State: state})
					g.frame()
					g.frame()
				}
			}
			reopen := func() {
				g.frame()
				open()
				g.frame()
				g.frame()
			}
			reopen()
			escape(key.Press, key.Press, key.Press)
			if opened() || below != 0 {
				t.Fatalf("held Escape: popup open %v, presses under it %d; want it closed and none", opened(), below)
			}
			escape(key.Release, key.Press, key.Release)
			if below != 1 {
				t.Errorf("Escape after the release reached what is under %d times, want 1", below)
			}

			// A tap whose release lands in the frame of its press.
			reopen()
			g.router.Queue(key.Event{Name: key.NameEscape, State: key.Press}, key.Event{Name: key.NameEscape, State: key.Release})
			g.frame()
			g.frame()
			below = 0
			escape(key.Press, key.Release)
			if opened() || below != 1 {
				t.Errorf("Escape after a tap: popup open %v, presses under it %d; want closed and 1", opened(), below)
			}
		})
	}
}
