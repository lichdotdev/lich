package ui

import (
	"testing"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/layout"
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

// menuInDialog is a window with a dialog whose body holds a dropdown menu.
func menuInDialog(entries []MenuEntry) (g *escapeRig, menu *MenuState, dismissed *bool) {
	g, menu, dismissed = newEscapeRig(), new(MenuState), new(bool)
	th := testTheme()
	th.Overlays = new(OverlayCount)
	var state DialogState
	g.body = func(gtx C) {
		th.Overlays.Frame()
		d := th.Dialog(&state, true, "Pick", "")
		d.Root = &g.root
		d.Body = func(gtx C) D { return th.DropdownMenu(&g.root, menu, entries).Layout(gtx, trigger) }
		*dismissed = d.Layout(gtx) || *dismissed
		th.Overlays.Settle(gtx)
	}
	return g, menu, dismissed
}

// dropFocus leaves the focus nowhere the way the window does: on a tag that
// the next frame does not lay out.
func dropFocus(t *testing.T, g *escapeRig) {
	t.Helper()
	gone, body := new(int), g.body
	shown := true
	g.body = func(gtx C) {
		body(gtx)
		if shown {
			event.Op(gtx.Ops, gone)
			gtx.Event(key.FocusFilter{Target: gone})
		}
	}
	g.settle(t)
	g.router.Source().Execute(key.FocusCmd{Tag: gone})
	g.settle(t)
	if !g.router.Source().Focused(gone) {
		t.Fatal("the stray tag did not take the focus")
	}
	shown = false
	g.frame()
	g.settle(t)
}

// The dialog takes a dropped focus back, never the keys of a menu open in it.
func TestAMenuInADialogKeepsItsKeys(t *testing.T) {
	for name, drop := range map[string]bool{"just opened": false, "after the focus was dropped": true} {
		t.Run(name, func(t *testing.T) {
			var c chosen
			g, menu, dismissed := menuInDialog([]MenuEntry{c.item("Rename"), c.item("Pin")})
			g.settle(t)
			menu.OpenAt(triggerAt)
			g.settle(t)
			if !g.router.Source().Focused(&menu.backdrop) {
				t.Fatal("the menu does not hold the focus")
			}
			if drop {
				dropFocus(t, g)
			}
			g.press(key.NameDownArrow, key.NameDownArrow, key.NameReturn)
			g.settle(t)
			c.only(t, "Pin")
			if menu.Opened() || *dismissed {
				t.Errorf("menu open %v, dialog dismissed %v; want both false", menu.Opened(), *dismissed)
			}

			menu.OpenAt(triggerAt)
			g.settle(t)
			g.escape()
			g.settle(t)
			if menu.Opened() || *dismissed {
				t.Errorf("after Escape: menu open %v, dialog dismissed %v; want both false", menu.Opened(), *dismissed)
			}
			if g.router.Source().Focused(nil) {
				t.Error("the menu shut and the focus stayed nowhere")
			}
		})
	}
}

// With one dialog over another the keys are the top one's, a dropped focus
// included, and go back to the lower one once it closes.
func TestADialogOverAnotherKeepsItsKeys(t *testing.T) {
	g, th := newEscapeRig(), testTheme()
	th.Overlays = new(OverlayCount)
	var below, above DialogState
	var lower, upper, gone Clickable
	open, shown, pressed := false, true, 0
	g.body = func(gtx C) {
		th.Overlays.Frame()
		d := th.Dialog(&below, true, "Below", "")
		d.Actions = []layout.Widget{th.Button(&lower, "Lower").Layout}
		d.Layout(gtx)
		if upper.Clicked(gtx) {
			pressed++
		}
		d = th.Dialog(&above, open, "Above", "")
		d.Actions = []layout.Widget{th.Button(&upper, "Upper").Layout}
		if shown {
			d.Actions = append(d.Actions, th.Button(&gone, "Gone").Layout)
		}
		d.Layout(gtx)
		th.Overlays.Settle(gtx)
	}
	move := func(dir key.FocusDirection) {
		g.router.MoveFocus(dir)
		g.settle(t)
	}
	tab := func() { move(key.FocusForward) }
	g.settle(t)
	open = true
	g.settle(t)
	if !g.router.Source().Focused(&above.panel) {
		t.Fatal("the top dialog did not take the focus on opening")
	}
	// A focused control that goes away drops the focus, as the router ends
	// its frame.
	g.router.Source().Execute(key.FocusCmd{Tag: &gone.Clickable})
	g.settle(t)
	if !g.router.Source().Focused(&gone.Clickable) {
		t.Fatal("the control did not take the focus")
	}
	shown = false
	g.frame()
	g.settle(t)
	if !g.router.Source().Focused(&above.panel) {
		t.Fatal("the dropped focus did not go to the top dialog")
	}
	for _, dir := range []key.FocusDirection{key.FocusForward, key.FocusBackward} {
		for range 12 {
			move(dir)
			if g.router.Source().Focused(&lower.Clickable) || g.router.Source().Focused(&below.close.Clickable) {
				t.Fatalf("focus moved %v reached the dialog underneath", dir)
			}
		}
	}
	for range 6 {
		if g.router.Source().Focused(&upper.Clickable) {
			break
		}
		tab()
	}
	g.router.Queue(key.Event{Name: key.NameReturn, State: key.Press}, key.Event{Name: key.NameReturn, State: key.Release})
	g.settle(t)
	if pressed != 1 {
		t.Errorf("Enter pressed the top dialog's button %d times, want 1", pressed)
	}

	open = false
	g.settle(t)
	tab()
	if !g.router.Source().Focused(&lower.Clickable) {
		t.Error("the dialog underneath did not get the keys back")
	}
}

// A menu of the top dialog shuts with the focus nowhere: it is the top
// dialog's to take, though the lower one is laid out first.
func TestAMenuShutInTheTopDialogLeavesItTheKeys(t *testing.T) {
	g, th := newEscapeRig(), testTheme()
	th.Overlays = new(OverlayCount)
	var below, above DialogState
	var menu MenuState
	var c chosen
	open := false
	g.body = func(gtx C) {
		th.Overlays.Frame()
		th.Dialog(&below, true, "Below", "").Layout(gtx)
		d := th.Dialog(&above, open, "Above", "")
		d.Root = &g.root
		d.Body = func(gtx C) D { return th.DropdownMenu(&g.root, &menu, []MenuEntry{c.item("Pin")}).Layout(gtx, trigger) }
		d.Layout(gtx)
		th.Overlays.Settle(gtx)
	}
	g.settle(t)
	open = true
	g.settle(t)
	menu.OpenAt(triggerAt)
	g.settle(t)
	g.press(key.NameDownArrow, key.NameReturn)
	g.settle(t)
	if menu.Opened() || !g.router.Source().Focused(&above.panel) {
		t.Errorf("menu open %v, the top dialog has the keys %v", menu.Opened(), g.router.Source().Focused(&above.panel))
	}
	c.only(t, "Pin")
}

// Escape shuts what is on top and nothing else: a menu, then the top dialog,
// then the one under it, a press each.
func TestEscapeClosesOnlyWhatIsOnTop(t *testing.T) {
	for name, withMenu := range map[string]bool{"two dialogs": false, "a menu in the top one": true} {
		t.Run(name, func(t *testing.T) {
			g, th := newEscapeRig(), testTheme()
			th.Overlays = new(OverlayCount)
			var below, above DialogState
			var menu MenuState
			var c chosen
			lower, upper := true, false
			g.body = func(gtx C) {
				th.Overlays.Frame()
				th.Overlays.TakeHeldEscape(gtx)
				if th.Dialog(&below, lower, "Below", "").Layout(gtx) {
					lower = false
				}
				d := th.Dialog(&above, upper, "Above", "")
				d.Root = &g.root
				d.Body = func(gtx C) D { return th.DropdownMenu(&g.root, &menu, []MenuEntry{c.item("Pin")}).Layout(gtx, trigger) }
				if d.Layout(gtx) {
					upper = false
				}
				th.Overlays.Settle(gtx)
			}
			press := func() {
				g.router.Queue(key.Event{Name: key.NameEscape, State: key.Press}, key.Event{Name: key.NameEscape, State: key.Release})
				g.frame()
				g.settle(t)
			}
			g.settle(t)
			upper = true
			g.settle(t)
			if withMenu {
				menu.OpenAt(triggerAt)
				g.settle(t)
				press()
				if menu.Opened() || !upper || !lower {
					t.Fatalf("after one press: menu %v, top %v, below %v; want only the menu shut", menu.Opened(), upper, lower)
				}
			}
			press()
			if upper || !lower {
				t.Fatalf("after the top dialog's press: top %v, below %v; want only the top shut", upper, lower)
			}
			press()
			if lower {
				t.Error("the next press left the dialog underneath open")
			}
		})
	}
}
