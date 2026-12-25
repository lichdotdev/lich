package main

import (
	"image"
	"slices"
	"strings"
	"sync"
	"testing"

	"gioui.org/f32"
	"gioui.org/io/input"
	"gioui.org/io/key"
	"gioui.org/io/pointer"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/ui"
)

// Window widths around the rule: the dock at its own width, shrunk for the
// conversation, and with no room left beside it.
const (
	roomyRig  = 1600
	shrunkRig = 1180
	tightRig  = 900
)

// narrowFrames is a whole window width wide on a chat, the dock docked at its
// default width on Artifacts.
func narrowFrames(t *testing.T, width int) (*window, *frameRig) {
	t.Helper()
	u, r := layoutFrames(t)
	r.size = image.Pt(width, 720)
	code := newCodeTab(u.client, r.invalidate, new(commentStore), func(ui.Toast) {}, func(string, string, int) {})
	artifacts := newArtifactsTab(new(artifactStore))
	artifacts.peers = u.model.projectPeers
	u.dock = newDock(code, artifacts, u.extension)
	u.footer.dock = u.dock
	u.model.activeProject, u.model.active = "p", "s1"
	u.terms.client = u.client
	srv, disk := diskBackend(t)
	disk.set("package a\n")
	u.editors.client, u.editors.invalidate = clientOf(srv), r.invalidate
	u.dock.restore(dockArtifacts)
	still(t, r)
	return u, r
}

func resize(t *testing.T, r *frameRig, width int) {
	t.Helper()
	r.size.X = width
	still(t, r)
}

// headerEnd is where the button stands at the right of the stage's header.
func headerEnd(r *frameRig) image.Rectangle {
	top, right := int(topbarHeight), r.size.X-int(gutter)
	return image.Rect(right-44, top, right, top+48)
}

func openOver(t *testing.T, u *window, r *frameRig) {
	t.Helper()
	r.click(t, buttonIn(t, r, headerEnd(r)))
	still(t, r)
	if !u.dock.visible() {
		t.Fatal("the header's button brought no dock out")
	}
}

// ownButton is where the dock out over the chat has its collapse button.
func ownButton(u *window) image.Rectangle {
	box := u.dock.peek.box
	return image.Rect(box.Max.X-64, box.Min.Y, box.Max.X-36, box.Min.Y+48)
}

// buttonIn is the centre of a clickable inside within: unlike smallestClickIn
// it passes over the empty boxes a collapsed row leaves at the origin.
func buttonIn(t *testing.T, r *frameRig, within image.Rectangle) f32.Point {
	t.Helper()
	for _, n := range r.nodes() {
		if b := n.Desc.Bounds; n.Desc.Gestures&input.ClickGesture != 0 && !b.Empty() && b.In(within) {
			return centre(b)
		}
	}
	t.Fatalf("nothing clickable drawn in %v:\n%s", within, r.drawn())
	return f32.Point{}
}

// onChat is a point on the conversation, left of a dock out over it.
var onChat = f32.Pt(350, 300)

func TestTheDockShrinksBeforeTheChatGoesUnder480(t *testing.T) {
	u, r := narrowFrames(t, roomyRig)
	chosen := gtx1(dockDefaultRem * remDp)
	wide := u.termWidth
	resize(t, r, shrunkRig)
	if u.termWidth != int(paneMinWidth) {
		t.Errorf("the chat is %d wide, want it held at %d", u.termWidth, int(paneMinWidth))
	}
	dock := chosen + wide - (roomyRig - shrunkRig) - u.termWidth
	if dock < 320 || dock >= chosen || !u.dock.visible() {
		t.Errorf("the dock is %d wide beside it, want between 320 and %d", dock, chosen)
	}
	if u.dock.widthRem != dockDefaultRem || u.dock.collapsed || u.dock.saveCollapsed {
		t.Errorf("a narrow window changed the person's choice: %v rem, collapsed %v", u.dock.widthRem, u.dock.collapsed)
	}
}

func TestAWindowWithNoRoomTakesTheDockOffAndAWiderOnePutsItBack(t *testing.T) {
	u, r := narrowFrames(t, roomyRig)
	wide := u.termWidth
	resize(t, r, tightRig)
	if u.dock.visible() || u.termWidth < int(paneMinWidth) {
		t.Fatalf("dock on screen %v, chat %d wide: want it off and the chat with all the room", u.dock.visible(), u.termWidth)
	}
	resize(t, r, roomyRig)
	if !u.dock.visible() || u.termWidth != wide || u.dock.collapsed {
		t.Errorf("widened back: visible %v, chat %d (was %d), collapsed %v", u.dock.visible(), u.termWidth, wide, u.dock.collapsed)
	}
}

func TestTheHeaderButtonHoldsTheDockOutUntilEscapeAPressOrItsOwnButton(t *testing.T) {
	u, r := narrowFrames(t, tightRig)
	width := u.termWidth
	closers := map[string]func(){
		"Esc":           func() { queueEscape(t, r, key.Press, key.Release) },
		"press on chat": func() { r.click(t, onChat) },
		"the dock's own": func() {
			r.click(t, buttonIn(t, r, ownButton(u)))
		},
	}
	for name, closeIt := range closers {
		openOver(t, u, r)
		if u.termWidth != width {
			t.Fatalf("out over the chat, it resized the chat to %d from %d", u.termWidth, width)
		}
		r.hover(onChat)
		r.now = r.now.Add(peekCloseDelay * 4)
		still(t, r)
		if !u.dock.visible() {
			t.Fatalf("%s: went back as the pointer left it", name)
		}
		closeIt()
		still(t, r)
		if u.dock.visible() {
			t.Fatalf("%s left the dock out", name)
		}
		if u.dock.collapsed || u.dock.saveCollapsed {
			t.Fatalf("%s changed the person's choice", name)
		}
	}
}

func TestACollapsedDockHasTheButtonInAWideWindowToo(t *testing.T) {
	u, r := narrowFrames(t, roomyRig)
	u.dock.setCollapsed(true)
	still(t, r)
	openOver(t, u, r)
	r.click(t, buttonIn(t, r, ownButton(u)))
	still(t, r)
	if u.dock.collapsed {
		t.Error("expand in the dock out over the chat left it collapsed")
	}
}

func TestAFileOpenedFromTheDockOverTheChatTakesTheStage(t *testing.T) {
	u, r := narrowFrames(t, tightRig)
	openOver(t, u, r)
	u.stageFile("/c", "", "a.go", func(f *fileEditor) { f.open("a.go", 0, 0, agentNote{}) })
	still(t, r)
	if u.dock.visible() {
		t.Error("the dock stayed over the file")
	}
	openOver(t, u, r)
}

func TestTheDockHotkeyBringsItOverANarrowWindowAndBack(t *testing.T) {
	u, r := narrowFrames(t, tightRig)
	for _, out := range []bool{true, false} {
		u.hotkeyDock(C{})
		still(t, r)
		if u.dock.visible() != out || u.dock.collapsed {
			t.Fatalf("visible %v, collapsed %v: want visible %v and the choice kept", u.dock.visible(), u.dock.collapsed, out)
		}
	}
}

func TestOnlyTheTopRightPaneHasTheDocksButton(t *testing.T) {
	u, r := narrowFrames(t, tightRig)
	u.model.projects[0].Sessions = append(u.model.projects[0].Sessions, backend.Session{ID: "s2", Kind: claudeKind, View: api.ViewChat, ProviderSessionID: "conv-s2"})
	u.model.layouts.tabs = []layoutTab{{ID: "l", Focus: "s1", Root: &paneNode{Axis: splitRow, Ratio: 0.5, First: &paneNode{Session: "s1"}, Second: &paneNode{Session: "s2"}}}}
	u.model.shownLayout = "l"
	still(t, r)
	stage := image.Rect(r.size.X-int(gutter)-u.termWidth, int(topbarHeight), r.size.X-int(gutter), int(topbarHeight)+48)
	middle := stage.Min.X + stage.Dx()/2
	left, right := iconButtons(r, image.Rect(stage.Min.X, stage.Min.Y, middle, stage.Max.Y)), iconButtons(r, image.Rect(middle, stage.Min.Y, stage.Max.X, stage.Max.Y))
	if right != left+1 {
		t.Errorf("%d buttons on the left pane's header and %d on the right's, want the dock's on the right alone", left, right)
	}
}

// iconButtons counts the header buttons drawn inside within.
func iconButtons(r *frameRig, within image.Rectangle) int {
	boxes := map[image.Rectangle]bool{}
	for _, n := range r.nodes() {
		if b := n.Desc.Bounds; n.Desc.Gestures&input.ClickGesture != 0 && b.In(within) && b.Dx() == int(ui.IconActionSize) && b.Dy() == b.Dx() {
			boxes[b] = true
		}
	}
	return len(boxes)
}

// The Escape that lets the dock go stops there: the turn under it runs on.
func TestEscapeOnTheDockDoesNotStopTheTurn(t *testing.T) {
	u, r := narrowFrames(t, tightRig)
	u.model.chat.history("s1", []backend.ChatItem{{ID: "u1", Kind: api.ItemUser, Turn: 1, Text: "go"}})
	u.model.chat.turn(api.ChatTurn{SessionID: "s1", Running: true})
	f, client := newChatBackend(t)
	u.client = client
	r.frames(3)
	r.click(t, buttonIn(t, r, headerEnd(r)))
	r.frames(3)
	r.press(key.NameEscape)
	r.frames(3)
	if u.dock.visible() {
		t.Fatal("Esc left the dock out")
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if i := slices.IndexFunc(f.calls, func(c string) bool { return strings.HasPrefix(c, api.ChatCancel.Name) }); i >= 0 {
		t.Errorf("Esc also stopped the turn: %s", f.calls[i])
	}
}

func TestABrowserPaneAtTheTopRightHasTheDocksButton(t *testing.T) {
	u, r := narrowFrames(t, tightRig)
	u.model.layouts.tabs = []layoutTab{{ID: "l", Focus: "s1", Root: &paneNode{Axis: splitRow, Ratio: 0.5, First: &paneNode{Session: "s1"}, Second: &paneNode{Session: browserPaneOf("s1")}}}}
	u.model.shownLayout = "l"
	r.frames(3)
	right, top := r.size.X-int(gutter), int(topbarHeight)
	bar := int(browserBarHeight)
	r.click(t, buttonIn(t, r, image.Rect(right-bar, top, right, top+bar)))
	r.frames(3)
	if !u.dock.visible() {
		t.Error("the button at the browser pane's end brought no dock out")
	}
}

// A dock shrunk for the conversation is dragged from the edge on screen, and
// a press that does not move keeps the person's width.
func TestADockShrunkForTheChatIsDraggedFromTheWidthOnScreen(t *testing.T) {
	u, r := narrowFrames(t, shrunkRig)
	shown := u.dock.column(rigMetric(r))
	edge := f32.Pt(float32(r.size.X-int(gutter)-shown-int(gutter)/2), 300)
	drag := func(by float32) {
		r.router.Queue(
			pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Position: edge},
			pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: edge},
		)
		r.frame()
		if by != 0 {
			r.router.Queue(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: edge.Add(f32.Pt(by, 0))})
			r.frame()
		}
		r.router.Queue(pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Position: edge.Add(f32.Pt(by, 0))})
		r.frame()
		still(t, r)
	}
	drag(0)
	if u.dock.widthRem != dockDefaultRem {
		t.Fatalf("a press on the edge stored %v rem", u.dock.widthRem)
	}
	drag(30)
	if got := int(u.dock.widthRem*remDp + 0.5); got != shown-30 {
		t.Errorf("dragged 30 in from %d, the dock is %d", shown, got)
	}
}

// Out over the stage the dock keeps the person's width but for a strip of the
// conversation left in sight, which wins over the dock's own narrowest, and
// nothing it does stores the width it was cut to.
func TestTheDockOverTheChatLeavesAStripOfItInSight(t *testing.T) {
	for _, width := range []int{740, 660} {
		u, r := narrowFrames(t, width)
		f, client := newChatBackend(t)
		u.client = client
		openOver(t, u, r)
		box := u.dock.peek.box
		stage := r.size.X - int(gutter) - u.termWidth
		if strip := box.Min.X - stage; strip != int(dockOverStrip) {
			t.Errorf("%d wide: the dock leaves %d of the chat in sight, want %d", width, strip, int(dockOverStrip))
		}
		r.click(t, f32.Pt(float32(box.Min.X-3), 300))
		still(t, r)
		if u.dock.visible() {
			t.Errorf("%d wide: a press on the strip left the dock out", width)
		}
		openOver(t, u, r)
		resize(t, r, roomyRig)
		resize(t, r, width)
		f.mu.Lock()
		stored := slices.ContainsFunc(f.calls, func(c string) bool { return strings.Contains(c, dockWidthKey) })
		f.mu.Unlock()
		if u.dock.widthRem != dockDefaultRem || stored {
			t.Errorf("%d wide: the width is %v rem, stored %v: want the person's left alone", width, u.dock.widthRem, stored)
		}
	}
}

// The press on the strip only sends the dock back: what it lands on in the
// conversation hears nothing.
func TestAPressOnTheStripDoesNotReachTheChat(t *testing.T) {
	u, r := narrowFrames(t, tightRig-160)
	plus := &u.chats.pane("s1").attachPick
	var at f32.Point
	for _, n := range r.nodes() {
		stage := r.size.X - int(gutter) - u.termWidth
		if b := n.Desc.Bounds; n.Desc.Gestures&input.ClickGesture != 0 && b.Dx() == b.Dy() && b.Min.Y > 400 && b.Min.X >= stage && b.Max.X <= stage+int(dockOverStrip) {
			at = centre(b)
		}
	}
	if at == (f32.Point{}) {
		t.Fatalf("no button of the chat's in the strip:\n%s", r.drawn())
	}
	openOver(t, u, r)
	r.click(t, at)
	still(t, r)
	if u.dock.visible() {
		t.Error("the press left the dock out")
	}
	if len(plus.History()) != 0 {
		t.Error("the press reached the chat's button under it")
	}
}

// A dock the window's edge brought out goes by itself, so a press on the
// conversation before it does is the conversation's own.
func TestAPressBesideADockOutFromTheEdgeReachesTheChat(t *testing.T) {
	u, r := narrowFrames(t, tightRig-160)
	var mu sync.Mutex
	var writes []string
	u.footer.client = pickBackend(t, backend.Attachment{Path: "/p/notes.md"}, &mu, &writes)
	land := holdPicks(t, u)
	stage := r.size.X - int(gutter) - u.termWidth
	at := buttonIn(t, r, image.Rect(stage, 400, stage+int(dockOverStrip), r.size.Y))
	r.hover(f32.Pt(float32(r.size.X-2), 300))
	still(t, r)
	if !u.dock.visible() {
		t.Fatal("the window's edge brought no dock out")
	}
	r.queueClick(at)
	r.frame()
	r.frame()
	land()
	waitCards(t, r, u.chats.pane("s1"), "/p/notes.md")
}
