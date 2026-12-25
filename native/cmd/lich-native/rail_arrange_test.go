package main

import (
	"image"
	"image/color"
	"slices"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	driver "github.com/lichdotdev/gio-driver"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

// arrangeRig draws the rail alone, keeping it, what it asked for and the frame
// it draws from.
type arrangeRig struct {
	*frameRig
	bar *topbar
	act *topbarAction
	f   *topbarFrame
}

func newArrangeRig(height int, f topbarFrame) arrangeRig {
	a := arrangeRig{bar: newTopbar(&ui.Root{}), act: new(topbarAction), f: &f}
	a.frameRig = newFrameRig(image.Pt(400, height), func(gtx C, th *ui.Theme) {
		a.bar.root.Layout(gtx, func(gtx C) D {
			a.bar.arrange.keys(gtx)
			a.bar.rail(gtx, th, *a.f, a.act)
			return D{Size: gtx.Constraints.Max}
		})
	})
	a.frame()
	a.frame()
	return a
}

// spot is the middle of screen id's button on the rail.
func (a arrangeRig) spot(t *testing.T, id string) f32.Point {
	t.Helper()
	for _, s := range a.bar.arrange.spots {
		if s.id == id {
			return f32.Pt(float32(s.box.Min.X+s.box.Max.X)/2, float32(int(topbarHeight)+(s.box.Min.Y+s.box.Max.Y)/2))
		}
	}
	t.Fatalf("%s is not on the rail: %v", id, a.ids())
	return f32.Point{}
}

func (a arrangeRig) more() f32.Point {
	b := a.bar.arrange.more
	return f32.Pt(float32(b.Min.X+b.Max.X)/2, float32(int(topbarHeight)+(b.Min.Y+b.Max.Y)/2))
}

func (a arrangeRig) ids() []string {
	var out []string
	for _, s := range a.bar.arrange.spots {
		out = append(out, s.id)
	}
	return out
}

func (a arrangeRig) wantRail(t *testing.T, step string, want ...string) {
	t.Helper()
	a.frames(2)
	if got := a.ids(); !slices.Equal(got, want) {
		t.Errorf("%s: the rail holds %v, want %v", step, got, want)
	}
}

func (a arrangeRig) openMore(t *testing.T) {
	t.Helper()
	a.click(t, a.more())
	a.frames(2)
	if !a.bar.arrange.panel.Opened() {
		t.Fatal("the ⋯ opened no menu")
	}
}

var defaultRail = []string{"sessions", "bots", "pulls", "usage", "bell", "extensions", "guides", "settings"}

func TestTheRailListsInItsMenuWhatTheHeightCannotHold(t *testing.T) {
	f := topbarFrame{project: true, extensions: screens(9, api.ExtensionRunning)}
	for height, fits := range map[int]int{480: 7, 330: 3} {
		a := newArrangeRig(height, f)
		top := []string{"sessions", "bots", "pulls", "services", "usage"}
		for _, e := range f.extensions {
			top = append(top, extensionItemID(extensionKey{e.ID, "main"}))
		}
		a.wantRail(t, "short", append(slices.Clone(top[:fits]), railDefaultFoot...)...)
		if !slices.Equal(a.bar.arrange.rows, top[fits:]) {
			t.Errorf("%d tall: the menu lists %v, want %v", height, a.bar.arrange.rows, top[fits:])
		}
	}
	a := newArrangeRig(900, f)
	if !a.bar.arrange.more.Empty() {
		t.Error("a ⋯ stands on a rail with room for every screen")
	}
}

func TestABellAndGuidesInTheMenuStillOpen(t *testing.T) {
	for name, open := range map[string]func(*topbar) bool{
		"tabs.notificationsButton.title": func(b *topbar) bool { return b.bell.popover.Opened() },
		"tabs.mainMenu.guides":           func(b *topbar) bool { return b.menu.Opened() },
	} {
		a := newArrangeRig(240, topbarFrame{})
		// The end of the top is where a short rail gives way first.
		a.bar.arrange.layout = a.bar.arrange.layout.move(nil, railBell, false, "").move(nil, railGuides, false, "")
		a.frames(2)
		a.openMore(t)
		row := a.glyph(t, i18n.T(name))
		a.click(t, f32.Pt(float32(row.X), float32(row.Y)))
		a.frames(3)
		if !open(a.bar) {
			t.Errorf("%s: picked in the menu, it opened nothing:\n%s", name, a.drawn())
		}
	}
}

// dotAt is the pixel in the middle of the corner dot of the button at p.
func (a arrangeRig) dotAt(t *testing.T, p f32.Point) color.RGBA {
	t.Helper()
	return renderRig(t, a.frameRig).RGBAAt(int(p.X)+int(appRailButtonW)/2-8, int(p.Y)+6-int(ui.RowHeight)/2)
}

func TestTheScrolledMenusBarStandsClearOfARowsDot(t *testing.T) {
	list := screens(12, api.ExtensionRunning)
	list[0].Status = api.ExtensionFailed
	a := newArrangeRig(200, topbarFrame{extensions: list})
	a.ground = a.theme.Canvas
	a.frame()
	a.openMore(t)
	a.frames(30)
	img := renderRig(t, a.frameRig)
	c := a.theme.On(a.theme.Canvas).Destructive
	dot := color.RGBA{c.R, c.G, c.B, 0xff}
	// The dots' rightmost pixel outside the rail is the row's.
	var end image.Point
	for y := range img.Bounds().Dy() {
		for x := int(appRailWidth) + 4; x < img.Bounds().Dx(); x++ {
			if img.RGBAAt(x, y) == dot && x >= end.X {
				end = image.Pt(x, y)
			}
		}
	}
	if end.X == 0 {
		t.Fatalf("no failed row's dot in the menu:\n%s", a.drawn())
	}
	// The bar is laid over the menu's edge, 8 wide, below the dot's row or
	// beside it: what the row keeps free past the dot has to hold the bar and
	// 8 more, inside the panel's padding.
	ground := img.RGBAAt(end.X-16, end.Y)
	free := 0
	for img.RGBAAt(end.X+2+free, end.Y) == ground {
		free++
	}
	if want := int(2*ui.Space(2) + railMenuPad); free+1 < want {
		t.Errorf("%d free past the dot, want %d: the bar and 8 to it", free+1, want)
	}
}

func TestTheMoreButtonWearsTheWorstDotInItsMenuAndLightsForItsScreen(t *testing.T) {
	list := screens(12, api.ExtensionRestarting)
	list[11].Status = api.ExtensionFailed
	a := newArrangeRig(480, topbarFrame{extensions: list})
	a.ground = a.theme.Canvas
	a.frame()
	th := a.theme.On(a.theme.Canvas)
	opaque := func(c color.NRGBA) color.RGBA { return color.RGBA{c.R, c.G, c.B, 0xff} }
	if got := a.dotAt(t, a.more()); got != opaque(th.Destructive) {
		t.Errorf("with one failed and others restarting the ⋯ shows %v, want the failure's", got)
	}
	a.f.extensions = screens(12, api.ExtensionRunning)
	a.f.extension = extensionKey{"x11", "main"}
	a.frames(2)
	edge := a.more()
	edge.X -= float32(appRailButtonW)/2 - 3
	if got := renderRig(t, a.frameRig).RGBAAt(int(edge.X), int(edge.Y)); got != opaque(th.Over(th.Accent)) {
		t.Errorf("the open screen is in the menu and the ⋯ is filled %v, want the accent", got)
	}
}

func TestDraggingReordersTheRailAndCountsNoClick(t *testing.T) {
	a := newArrangeRig(700, topbarFrame{})
	a.dragAcross(a.spot(t, "usage"), a.spot(t, "sessions"))
	a.wantRail(t, "usage over agents", "usage", "sessions", "bots", "pulls", "bell", "extensions", "guides", "settings")
	if a.act.usage || a.act.agents {
		t.Errorf("the drop asked for %+v", *a.act)
	}
	a.dragAcross(a.spot(t, "guides"), a.spot(t, "sessions"))
	a.wantRail(t, "foot to top", "usage", "guides", "sessions", "bots", "pulls", "bell", "extensions", "settings")
	if a.bar.menu.Opened() {
		t.Error("dragging Guides left its menu open")
	}
	a.dragAcross(a.spot(t, "guides"), a.spot(t, "settings"))
	a.wantRail(t, "back to the foot", "usage", "sessions", "bots", "pulls", "bell", "extensions", "settings", "guides")
}

func TestEscAndADropOutsideLeaveTheOrder(t *testing.T) {
	a := newArrangeRig(700, topbarFrame{})
	from, to := a.spot(t, "usage"), a.spot(t, "sessions")
	press := pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: from}
	move := pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: to}
	a.router.Queue(press)
	a.frame()
	a.router.Queue(move)
	a.frames(2)
	a.press(key.NameEscape)
	a.router.Queue(pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Position: to})
	a.wantRail(t, "Esc", defaultRail...)
	a.dragAcross(from, f32.Pt(300, 300))
	a.wantRail(t, "let go over the stage", defaultRail...)
	if a.act.usage {
		t.Error("a cancelled drag opened its screen")
	}
}

func TestAScreenDragsIntoTheMenuAndOutOfIt(t *testing.T) {
	f := topbarFrame{extensions: screens(9, api.ExtensionRunning)}
	a := newArrangeRig(480, f)
	last := "ext:x8/main"
	if !slices.Contains(a.bar.arrange.rows, last) {
		t.Fatalf("the last extension is on the rail: %v", a.ids())
	}
	// Into the menu, by letting go on the ⋯: it goes to the menu's head and
	// the menu's first comes up.
	first := a.bar.arrange.rows[0]
	a.dragAcross(a.spot(t, "usage"), a.more())
	a.frames(2)
	if a.bar.arrange.rows[0] != "usage" || !slices.Contains(a.ids(), first) {
		t.Errorf("dropped on the ⋯: menu %v, rail %v", a.bar.arrange.rows, a.ids())
	}
	// Out of it, onto the rail.
	a.openMore(t)
	row := a.glyph(t, "x8")
	a.dragAcross(f32.Pt(float32(row.X), float32(row.Y)), a.spot(t, "pulls"))
	a.frames(2)
	if got := a.ids(); got[2] != last {
		t.Errorf("dragged out of the menu onto Pull requests: the rail holds %v", got)
	}
	if a.act.extension != (extensionKey{}) {
		t.Errorf("the drop opened %v", a.act.extension)
	}
}

func TestADragRestingOnTheMoreButtonOpensItsMenu(t *testing.T) {
	a := newArrangeRig(480, topbarFrame{extensions: screens(9, api.ExtensionRunning)})
	a.router.Queue(pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: a.spot(t, "usage")})
	a.frame()
	at := a.more()
	a.router.Queue(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: at})
	a.frame()
	if a.bar.arrange.panel.Opened() {
		t.Fatal("passing over the ⋯ opened the menu at once")
	}
	a.now = a.now.Add(railDwell + time.Millisecond)
	a.frame()
	a.frame()
	if !a.bar.arrange.panel.Opened() {
		t.Error("resting on the ⋯ opened no menu")
	}
	a.router.Queue(pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Position: f32.Pt(390, 390)})
	a.frames(2)
	if a.bar.arrange.panel.Opened() {
		t.Error("the menu the drag opened stayed open")
	}
}

func TestTheRightClickMovesHidesAndBringsBack(t *testing.T) {
	a := newArrangeRig(700, topbarFrame{usage: true})
	menu := func(id string) { a.rightClick(a.spot(t, id)); a.frames(2) }

	menu("usage")
	if a.shows(i18n.T("tabs.rail.reset")) || a.shows(i18n.T("tabs.rail.hidden")) {
		t.Errorf("an untouched rail offers Reset or Hidden items:\n%s", a.drawn())
	}
	a.clickMenu(t, i18n.T("tabs.rail.moveUp"))
	a.wantRail(t, "Move up", "sessions", "bots", "usage", "pulls", "bell", "extensions", "guides", "settings")

	menu("usage")
	a.clickMenu(t, i18n.T("tabs.rail.hide"))
	a.wantRail(t, "Hide", "sessions", "bots", "pulls", "bell", "extensions", "guides", "settings")
	if !a.act.agents {
		t.Error("hiding the open screen did not go to Agents")
	}

	// The empty rail lists what is hidden.
	a.rightClick(f32.Pt(float32(gutter+appRailButtonW/2), 400))
	a.frames(2)
	if a.shows(i18n.T("tabs.rail.moveUp")) || a.shows(i18n.T("tabs.rail.reset")) {
		t.Errorf("the empty rail offers a screen's rows:\n%s", a.drawn())
	}
	a.press(key.NameDownArrow)
	a.press(key.NameRightArrow)
	a.press(key.NameReturn)
	a.wantRail(t, "brought back", "sessions", "bots", "usage", "pulls", "bell", "extensions", "guides", "settings")

	menu("usage")
	a.clickMenu(t, i18n.T("tabs.rail.reset"))
	a.wantRail(t, "Reset order", defaultRail...)

	menu("sessions")
	if a.shows(i18n.T("tabs.rail.hide")) {
		t.Error("Agents offers Hide")
	}
}

func TestAHiddenScreenShowsNoDotAndAllHiddenNeverRaisesTheMore(t *testing.T) {
	a := newArrangeRig(480, topbarFrame{extensions: screens(9, api.ExtensionFailed)})
	a.bar.arrange.layout = a.bar.arrange.layout.hide("usage")
	for i := range 9 {
		a.bar.arrange.layout = a.bar.arrange.layout.hide(extensionItemID(extensionKey{a.f.extensions[i].ID, "main"}))
	}
	a.wantRail(t, "hidden", "sessions", "bots", "pulls", "bell", "extensions", "guides", "settings")
	if !a.bar.arrange.more.Empty() {
		t.Error("hiding raised the ⋯")
	}
}

func TestTheKeyboardReachesTheRightClickMenu(t *testing.T) {
	a := newArrangeRig(700, topbarFrame{})
	a.focus(&a.bar.railClick("usage").Clickable)
	a.pressWith(key.NameF10, key.ModShift)
	a.frames(2)
	if !a.shows(i18n.T("tabs.rail.hide")) {
		t.Fatalf("Shift+F10 opened no menu:\n%s", a.drawn())
	}
	a.press(key.NameDownArrow)
	a.press(key.NameReturn)
	a.wantRail(t, "Move up from the keys", "sessions", "bots", "usage", "pulls", "bell", "extensions", "guides", "settings")

	short := newArrangeRig(480, topbarFrame{extensions: screens(9, api.ExtensionRunning)})
	short.openMore(t)
	short.press(key.NameDownArrow)
	short.pressWith(key.NameF10, key.ModShift)
	short.frames(2)
	if !short.shows(i18n.T("tabs.rail.hide")) {
		t.Errorf("Shift+F10 on a menu row opened no menu:\n%s", short.drawn())
	}
}

// Escape still closes the ⋯ menu after a right-click menu opened over it.
func TestEscClosesTheMoreMenuAfterARowsMenu(t *testing.T) {
	a := newArrangeRig(480, topbarFrame{extensions: screens(9, api.ExtensionRunning)})
	a.openMore(t)
	a.press(key.NameDownArrow)
	a.pressWith(key.NameF10, key.ModShift)
	a.frames(2)
	a.press(key.NameEscape)
	a.frames(2)
	if a.bar.arrange.context.Opened() || !a.bar.arrange.panel.Opened() {
		t.Fatal("the first Esc did not close the row's menu alone")
	}
	a.press(key.NameEscape)
	a.frames(2)
	if a.bar.arrange.panel.Opened() {
		t.Error("the ⋯ menu stayed open")
	}
}

func TestTheGuidedTourKeepsItsButtonOnTheRail(t *testing.T) {
	a := newArrangeRig(480, topbarFrame{extensions: screens(9, api.ExtensionRunning)})
	a.bar.arrange.layout = a.bar.arrange.layout.hide("pulls")
	a.bar.tour.Steps = []driver.Step{{Anchor: tourPullsButton}}
	a.bar.tour.Start()
	a.frames(2)
	if !slices.Contains(a.ids(), "pulls") {
		t.Errorf("the tour points at Pull requests, which is not on the rail: %v", a.ids())
	}
	a.bar.tour.Stop()
	a.frames(2)
	if slices.Contains(a.ids(), "pulls") {
		t.Error("the tour left the hidden screen on the rail")
	}
}

func TestTheRailsOrderOutlivesARestart(t *testing.T) {
	f := &fakeSettings{values: map[string]string{}}
	c := f.client(t)
	start := func() *window {
		u := &window{ctx: t.Context(), client: c, topbar: newTopbar(&ui.Root{})}
		if err := u.startRail(); err != nil {
			t.Fatal(err)
		}
		return u
	}
	u := start()
	var gtx C
	u.topbar.arrange.commit(gtx, u.topbar.arrange.layout.take(nil, "usage", "sessions").hide("pulls"))
	for deadline := time.Now().Add(5 * time.Second); f.get(railLayoutKey) == ""; time.Sleep(time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("nothing was saved")
		}
	}
	again := start().topbar.arrange.layout
	wantGroups(t, "after a restart", again, nil, []string{"usage", "sessions", "bots", "services"}, railDefaultFoot)
	f.values["/"+railLayoutKey] = "{broken"
	wantGroups(t, "broken", start().topbar.arrange.layout, nil, railDefaultTop, railDefaultFoot)
}
