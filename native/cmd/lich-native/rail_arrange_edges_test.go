package main

import (
	"slices"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/widget"
	driver "github.com/lichdotdev/gio-driver"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/ui"
)

var x8 = extensionKey{"x8", "main"}

func (a arrangeRig) pointerAt(kind pointer.Kind, buttons pointer.Buttons, at f32.Point) {
	a.router.Queue(pointer.Event{Kind: kind, Source: pointer.Mouse, Buttons: buttons, Position: at})
	a.frame()
}

// rowAt is a point on the menu's row drawn as label.
func (a arrangeRig) rowAt(t *testing.T, label string) f32.Point {
	t.Helper()
	g := a.glyph(t, label)
	return f32.Pt(float32(g.X), float32(g.Y))
}

// A row's screen can leave between the frame that drew it and the key that
// chooses it.
func TestEnterOnAMenuRowWhoseScreenLeft(t *testing.T) {
	a := newArrangeRig(330, topbarFrame{extensions: screens(9, api.ExtensionRunning)})
	a.openMore(t)
	a.press(key.NameEnd)
	a.f.extensions = nil
	a.press(key.NameReturn)
	a.f.extensions = screens(9, api.ExtensionRunning)
	a.frames(2)
	if a.act.extension != (extensionKey{}) {
		t.Errorf("a screen that left was opened: %v", a.act.extension)
	}
}

// A field over the menu, as the palette a hotkey opens, keeps its own arrows
// and Enter.
func TestTheMoreMenuLeavesAFieldItsKeys(t *testing.T) {
	var field widget.Editor
	a := newArrangeRig(330, topbarFrame{extensions: screens(9, api.ExtensionRunning)})
	rail := a.draw
	a.draw = func(gtx C, th *ui.Theme) {
		rail(gtx, th)
		th.Input(&field, "").Layout(gtx)
	}
	a.openMore(t)
	a.focus(&field)
	a.press(key.NameDownArrow)
	a.press(key.NameReturn)
	a.frames(2)
	if a.act.usage || a.act.extension != (extensionKey{}) || !a.bar.arrange.panel.Opened() {
		t.Errorf("the menu took the field's keys: %+v, open %v", *a.act, a.bar.arrange.panel.Opened())
	}
}

// A real click presses in one frame and releases in another.
func TestOpeningTheMenuWithTheMouseLightsNoRow(t *testing.T) {
	a := newArrangeRig(330, topbarFrame{extensions: screens(9, api.ExtensionRunning)})
	at := a.more()
	a.pointerAt(pointer.Press, pointer.ButtonPrimary, at)
	a.pointerAt(pointer.Release, 0, at)
	a.frames(2)
	a.press(key.NameReturn)
	a.frames(2)
	if a.act.usage || !a.bar.arrange.panel.Opened() {
		t.Errorf("Enter on a menu just opened chose a row: %+v", *a.act)
	}
}

func TestAFootScreenDroppedOnTheMoreButtonGoesIntoTheMenu(t *testing.T) {
	a := newArrangeRig(480, topbarFrame{extensions: screens(9, api.ExtensionRunning)})
	a.dragAcross(a.spot(t, "settings"), a.more())
	a.frames(2)
	if !slices.Contains(a.bar.arrange.rows, railSettings) {
		t.Errorf("Settings is not in the menu %v; the rail holds %v", a.bar.arrange.rows, a.ids())
	}
}

func TestTheRightButtonDuringADragChangesNothing(t *testing.T) {
	a := newArrangeRig(700, topbarFrame{})
	to := a.spot(t, "sessions")
	a.pointerAt(pointer.Press, pointer.ButtonPrimary, a.spot(t, "usage"))
	a.pointerAt(pointer.Move, pointer.ButtonPrimary, to)
	a.pointerAt(pointer.Press, pointer.ButtonPrimary|pointer.ButtonSecondary, to)
	a.pointerAt(pointer.Release, pointer.ButtonPrimary, to)
	a.frames(2)
	if a.bar.arrange.context.Opened() || a.bar.arrange.drag == nil || a.bar.arrange.layout.arranged() {
		t.Errorf("context %v, dragging %v, written %v", a.bar.arrange.context.Opened(), a.bar.arrange.drag != nil, a.bar.arrange.layout.arranged())
	}
}

// The menu's last row, under the rule, is scrolled into view whole.
func TestEndBringsHiddenItemsWholeIntoAScrollingMenu(t *testing.T) {
	a := newArrangeRig(330, topbarFrame{extensions: screens(20, api.ExtensionRunning)})
	a.bar.arrange.layout = a.bar.arrange.layout.hide(railUsage)
	a.frames(2)
	a.openMore(t)
	a.press(key.NameEnd)
	a.frames(2)
	m := &a.bar.arrange
	rule := 2*int(ui.Space(1)) + 1
	if end := (len(m.rows)+1)*int(railRowHeight) + rule - m.menuBox.Dy(); m.scroll != end {
		t.Errorf("End scrolled the menu %d of %d", m.scroll, end)
	}
}

func TestADragHeldStillAsksForNoFrame(t *testing.T) {
	a := newArrangeRig(700, topbarFrame{})
	to := a.spot(t, "sessions")
	a.pointerAt(pointer.Press, pointer.ButtonPrimary, a.spot(t, "usage"))
	a.pointerAt(pointer.Move, pointer.ButtonPrimary, to)
	a.frames(3)
	asked := 0
	for range 20 {
		a.now = a.now.Add(frameStep)
		if _, redraw := a.frame(); redraw {
			asked++
		}
	}
	if asked != 0 {
		t.Errorf("%d of 20 frames asked for another with the pointer still", asked)
	}
}

// Press, move and release in one frame is still a drag: Guides opens nothing.
func TestAGuidesDragInOneFrameLeavesNoMenu(t *testing.T) {
	a := newArrangeRig(700, topbarFrame{})
	from, to := a.spot(t, "guides"), a.spot(t, "sessions")
	a.router.Queue(
		pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: from},
		pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: to},
		pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Position: to},
	)
	a.frames(3)
	if a.bar.menu.Opened() {
		t.Error("the drag left the guides' menu open")
	}
}

// A menu row keeps its button under the drag, so back over it the release
// would click it had the drag not taken the pointer.
func TestADragBackToItsMenuRowIsNoClick(t *testing.T) {
	a := newArrangeRig(330, topbarFrame{extensions: screens(9, api.ExtensionRunning)})
	a.openMore(t)
	from := a.rowAt(t, "x8")
	a.pointerAt(pointer.Press, pointer.ButtonPrimary, from)
	a.pointerAt(pointer.Move, pointer.ButtonPrimary, f32.Pt(300, 300))
	a.pointerAt(pointer.Move, pointer.ButtonPrimary, from)
	a.pointerAt(pointer.Release, 0, from)
	a.frames(2)
	if a.act.extension != (extensionKey{}) {
		t.Errorf("the drop opened %v", a.act.extension)
	}
}

func TestACancelledPointerEndsTheDrag(t *testing.T) {
	a := newArrangeRig(700, topbarFrame{})
	a.pointerAt(pointer.Press, pointer.ButtonPrimary, a.spot(t, "usage"))
	a.pointerAt(pointer.Move, pointer.ButtonPrimary, a.spot(t, "sessions"))
	a.pointerAt(pointer.Cancel, 0, f32.Point{})
	a.wantRail(t, "cancelled", defaultRail...)
	if a.bar.arrange.drag != nil || a.bar.arrange.layout.arranged() {
		t.Errorf("dragging %v, written %v", a.bar.arrange.drag != nil, a.bar.arrange.layout.arranged())
	}
}

// A window that lost its backend draws no rail, and never hears the release.
func TestADragEndsWhenTheRailIsNotDrawn(t *testing.T) {
	a := newArrangeRig(700, topbarFrame{})
	a.pointerAt(pointer.Press, pointer.ButtonPrimary, a.spot(t, "usage"))
	a.pointerAt(pointer.Move, pointer.ButtonPrimary, a.spot(t, "sessions"))
	draw := a.draw
	a.draw = func(C, *ui.Theme) {}
	a.frames(2)
	a.pointerAt(pointer.Release, 0, f32.Point{})
	a.draw = draw
	a.frames(2)
	if a.bar.arrange.drag != nil {
		t.Error("the drag is still in the air")
	}
}

// After a drag from one of its rows the menu still has the keyboard.
func TestTheMenuKeepsTheKeyboardAfterADrag(t *testing.T) {
	a := newArrangeRig(330, topbarFrame{extensions: screens(9, api.ExtensionRunning)})
	a.openMore(t)
	a.dragAcross(a.rowAt(t, "x8"), a.rowAt(t, "x6"))
	a.frames(2)
	a.press(key.NameEnd)
	a.frames(2)
	if a.bar.arrange.highlight != len(a.bar.arrange.rows)-1 {
		t.Errorf("open %v, row %d", a.bar.arrange.panel.Opened(), a.bar.arrange.highlight)
	}
}

// The pointer resting on a row does not take the highlight back from the keys.
func TestTheArrowsMoveWithThePointerOnARow(t *testing.T) {
	a := newArrangeRig(330, topbarFrame{extensions: screens(9, api.ExtensionRunning)})
	a.openMore(t)
	a.pointerAt(pointer.Move, 0, a.rowAt(t, "x6"))
	a.frames(2)
	row := a.bar.arrange.highlight
	a.press(key.NameDownArrow)
	a.frames(2)
	if row < 0 || a.bar.arrange.highlight != row+1 {
		t.Errorf("Down from row %d lit row %d", row, a.bar.arrange.highlight)
	}
}

func TestTheMenuKeepsTheKeyboardAfterARowsMenu(t *testing.T) {
	a := newArrangeRig(330, topbarFrame{extensions: screens(9, api.ExtensionRunning)})
	a.openMore(t)
	a.press(key.NameDownArrow)
	a.pressWith(key.NameF10, key.ModShift)
	a.frames(2)
	if !a.bar.arrange.context.Opened() {
		t.Fatal("no row menu")
	}
	a.press(key.NameEscape)
	a.frames(2)
	a.press(key.NameDownArrow)
	a.frames(2)
	if a.bar.arrange.context.Opened() || !a.bar.arrange.panel.Opened() || a.bar.arrange.highlight != 1 {
		t.Errorf("context %v, open %v, row %d", a.bar.arrange.context.Opened(), a.bar.arrange.panel.Opened(), a.bar.arrange.highlight)
	}
}

func TestAFailedServiceInTheMenuReddensTheMoreButton(t *testing.T) {
	a := newArrangeRig(240, topbarFrame{project: true, services: servicesTally{total: 1, failed: 1}})
	a.ground = a.theme.Canvas
	a.frame()
	if !slices.Contains(a.bar.arrange.rows, railServices) {
		t.Fatalf("Services is on the rail: %v", a.ids())
	}
	want := a.theme.On(a.theme.Canvas).Destructive
	if got := a.dotAt(t, a.more()); got.R != want.R || got.G != want.G || got.B != want.B {
		t.Errorf("the ⋯ shows %v, want the failure's %v", got, want)
	}
}

func TestTheTourBringsItsButtonOutOfTheMenu(t *testing.T) {
	a := newArrangeRig(330, topbarFrame{extensions: screens(9, api.ExtensionRunning)})
	a.bar.arrange.layout = a.bar.arrange.layout.move(a.bar.arrange.ext, railPulls, false, "")
	a.frames(2)
	if !slices.Contains(a.bar.arrange.rows, railPulls) {
		t.Fatalf("Pull requests is not in the menu: %v", a.ids())
	}
	a.bar.tour.Steps = []driver.Step{{Anchor: tourPullsButton}}
	a.bar.tour.Start()
	a.frames(2)
	if !slices.Contains(a.ids(), railPulls) {
		t.Errorf("the tour points at a screen in the menu: %v", a.ids())
	}
}

// Another window may have stored an order since this one read its own.
func TestAnExtensionInstalledWritesNothing(t *testing.T) {
	a := newArrangeRig(700, topbarFrame{})
	a.bar.arrange.layout = a.bar.arrange.layout.move(nil, railUsage, false, railSessions)
	saved := make(chan railLayout, 1)
	a.bar.arrange.save = func(l railLayout) { saved <- l }
	a.f.extensions = screens(1, api.ExtensionRunning)
	a.frames(2)
	select {
	case l := <-saved:
		t.Errorf("written %+v with no one arranging", l)
	case <-time.After(100 * time.Millisecond):
	}
	if !slices.Contains(a.bar.arrange.layout.Top, "ext:x0/main") {
		t.Errorf("the extension was not taken in: %v", a.bar.arrange.layout.Top)
	}
}

// The rows a scrolled menu shows are what is dragged, and dragged onto.
func TestADragFollowsAScrolledMenu(t *testing.T) {
	a := newArrangeRig(330, topbarFrame{extensions: screens(20, api.ExtensionRunning)})
	a.openMore(t)
	a.press(key.NameEnd)
	a.frames(2)
	if a.bar.arrange.scroll == 0 {
		t.Fatal("the menu did not scroll")
	}
	a.dragAcross(a.rowAt(t, "x19"), a.spot(t, "pulls"))
	a.frames(2)
	if got := a.ids(); got[2] != "ext:x19/main" {
		t.Errorf("dragged the row drawn as x19, the rail holds %v", got)
	}
	// A press outside the open menu closes it: the rail's screen is taken to
	// the ⋯, which opens it under the drag, still scrolled.
	a.press(key.NameEscape)
	a.frames(2)
	a.pointerAt(pointer.Press, pointer.ButtonPrimary, a.spot(t, "sessions"))
	a.pointerAt(pointer.Move, pointer.ButtonPrimary, a.more())
	a.frames(2)
	at := a.rowAt(t, "x17")
	a.pointerAt(pointer.Move, pointer.ButtonPrimary, at)
	a.pointerAt(pointer.Release, 0, at)
	a.frames(2)
	a.openMore(t)
	a.frames(2)
	rows := a.bar.arrange.rows
	if i := slices.Index(rows, railSessions); i < 0 || i+1 >= len(rows) || (rows[i-1] != "ext:x17/main" && rows[i+1] != "ext:x17/main") {
		t.Errorf("Agents dropped on x17's row: the menu lists %v", rows)
	}
}

// One pixel is what a screen more or less than the rail holds comes to.
func TestTheMoreButtonShowsOnlyPastTheLastSlot(t *testing.T) {
	const height = 460 // twelve buttons and their gaps, to the pixel
	f := topbarFrame{extensions: screens(4, api.ExtensionRunning)}
	if a := newArrangeRig(height, f); !a.bar.arrange.more.Empty() || len(a.ids()) != 12 {
		t.Errorf("%d tall: %d on the rail, ⋯ %v", height, len(a.ids()), a.bar.arrange.more)
	}
	if a := newArrangeRig(height-1, f); a.bar.arrange.more.Empty() {
		t.Errorf("%d tall: no ⋯ for %d screens", height-1, len(a.ids()))
	}
}
