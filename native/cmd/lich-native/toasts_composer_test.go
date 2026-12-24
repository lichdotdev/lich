package main

import (
	"fmt"
	"image"
	"strconv"
	"strings"
	"testing"
	"time"

	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"

	"github.com/lichdotdev/lich/extension"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/fonts"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

// windowFrames draws the stage and the toast stack as the window does, over
// what rig set up in u's model.
func windowFrames(t *testing.T, u *window, r *frameRig) {
	t.Helper()
	u.dock, u.extPanel, u.topbar = &dock{}, &extensionPanel{}, &topbar{}
	u.git = newGitPanel(t.Context(), u.client, &u.root, r.invalidate, func(ui.Toast) {}, fonts.SystemMono, 13)
	u.terms.client = u.client
	u.extension, u.usageView, u.pulls, u.settings = &extensionScreen{}, &usageScreen{}, &pullsScreen{}, &settingsScreen{}
	u.palette, u.worktree = &commandPalette{}, &worktreeDialog{}
	r.draw = func(gtx C, th *ui.Theme) {
		u.theme = th
		u.sidebar.morph.advance(gtx)
		u.root.Layout(gtx, func(gtx C) D {
			if _, _, err := u.body(gtx, u.stageView(gtx.Now)); err != nil {
				t.Fatal(err)
			}
			u.sidebar.peekLayout(gtx, th, u.model, "s1", image.Pt(gtx.Dp(appRailWidth+gutter), gtx.Dp(topbarHeight)))
			u.layoutToasts(gtx)
			return D{Size: gtx.Constraints.Max}
		})
		u.sidebar.morph.capture(gtx.Ops)
	}
}

// overField draws until the toast is up and fails unless it stands its
// shadow's reach over the box of the composer whose field is labelled field.
func overField(t *testing.T, u *window, r *frameRig, field string) image.Rectangle {
	t.Helper()
	r.frames(3)
	covers := u.toaster.Covers()
	if len(covers) != 1 {
		t.Fatalf("toaster covers %v, want the one toast", covers)
	}
	toast, box := covers[0].Box, composerAround(t, r, labelBox(t, r, field))
	if gap := box.Min.Y - toast.Max.Y; gap != int(ui.ElevationMid.Reach()) {
		t.Fatalf("the toast %v stands %dpx over the composer's box %v, want %v", toast, gap, box, ui.ElevationMid.Reach())
	}
	return toast
}

// composerAround is the composer's box around field: the narrowest thing
// drawn that holds the field's corner with room for its foot.
func composerAround(t *testing.T, r *frameRig, field image.Rectangle) image.Rectangle {
	t.Helper()
	var box image.Rectangle
	for _, n := range r.nodes() {
		b := n.Desc.Bounds
		if field.Min.In(b) && b.Min.X < field.Min.X && b.Dy() > int(ui.Space(16)) &&
			(box.Empty() || b.Dx()*b.Dy() < box.Dx()*box.Dy()) {
			box = b
		}
	}
	if box.Empty() {
		t.Fatalf("no composer box around %v:\n%s", field, r.drawn())
	}
	return box
}

func TestToastsStandOverAChannelsComposer(t *testing.T) {
	u, r, _ := channelFrames(t)
	windowFrames(t, u, r)
	u.toaster.Show(ui.Toast{Title: "Saved", Duration: ui.ToastForever})
	field := i18n.T("bots.channels.composer", i18n.Args{"name": "launch"})
	one := overField(t, u, r, field)
	u.channels.pane("c1").editor.SetText(strings.Repeat("a line\n", 5))
	r.frames(3)
	// five lines add five rows of at least Space(4) under the toast
	if grown := u.toaster.Covers()[0].Box; one.Max.Y-grown.Max.Y < 5*int(ui.Space(4)) {
		t.Errorf("the toast stayed at %v as the composer grew, was %v", grown, one)
	}
}

func TestToastsStandOverAChatsComposer(t *testing.T) {
	u, r, _ := chatFrames(t, api.ViewChat)
	u.model.chat.history("s1", []backend.ChatItem{{ID: "u1", Kind: api.ItemUser, Turn: 1, Text: "go"}})
	u.model.active = "s1"
	windowFrames(t, u, r)
	u.toaster.Show(ui.Toast{Title: "Saved", Duration: ui.ToastForever})
	overField(t, u, r, i18n.T("chat.composer.placeholder", i18n.Args{"provider": "claude"}))
}

// In a layout the stack stands over the composer of the pane in the corner it
// is drawn in, and stays at the foot for a composer elsewhere.
func TestToastsStandOverTheCornerPanesComposer(t *testing.T) {
	for _, tc := range []struct {
		name, chat string
		width      int
		lifted     bool
	}{
		{"chat at the right", "notes", 1200, true},
		// each pane wide enough to centre its column, away from the balloons' edge
		{"centred chat at the right", "notes", 2400, true},
		{"chat at the left", "orch", 1200, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			size := image.Pt(tc.width, 800)
			u, r, m := besideFrames(t, size, func(m *model) {
				for i, s := range m.projects[0].Sessions {
					m.projects[0].Sessions[i].Kind = "claude"
					if s.ID == tc.chat {
						m.projects[0].Sessions[i].View = api.ViewChat
					}
				}
				m.splitBeside(t.Context(), "orch", "notes", edgeRight, false)
			})
			m.refs = newRefStore(u.client, r.invalidate)
			m.chat.setCommands(tc.chat, []backend.ChatCommand{{Text: "/review", Description: "d"}})
			// an empty chat shows the start screen, its composer mid-pane
			m.chat.history(tc.chat, []backend.ChatItem{{ID: "u1", Kind: api.ItemUser, Turn: 1, Text: "go"}})
			panes := r.draw
			r.draw = func(gtx C, th *ui.Theme) {
				u.toastFloor, u.composerUnder, u.toastRoom = 0, 0, 0
				panes(gtx, th)
				lt, _ := m.shownLayoutTab()
				u.drawBalloons(gtx, stageView{hasLayout: true, layout: lt, panes: m.viewsOf(lt.sessions(), gtx.Now)}, 0)
				u.layoutToasts(gtx)
			}
			u.toaster.Show(ui.Toast{Title: "Saved", Duration: ui.ToastForever})
			r.frames(3)
			toast := u.toaster.Covers()[0].Box
			// the balloons' line: the island's edge over the gutter the rig has none of
			defer func() {
				m.focusPane(t.Context(), tc.chat)
				r.frames(2)
				typeIn(r, u.chats.pane(tc.chat), "/")
				r.frames(2)
				if !r.shows("/review") {
					t.Fatalf("no list in the pane:\n%s", r.drawn())
				}
				if drawn := len(u.toaster.Covers()) == 1; drawn == tc.lifted {
					t.Errorf("with the pane's list open the toast drawn = %v, want %v", drawn, !tc.lifted)
				}
			}()
			foot := size.Y - int(gutter) - int(balloonInset) - int(footItemHeight) - int(ui.ElevationMid.Reach())
			if !tc.lifted {
				if toast.Max.Y != foot {
					t.Errorf("the toast ends at %d, want it left over the balloons, %d", toast.Max.Y, foot)
				}
				return
			}
			box := composerAround(t, r, labelBox(t, r, i18n.T("chat.composer.placeholder", i18n.Args{"provider": "claude"})))
			if at, want := toast.Max, image.Pt(box.Max.X, box.Min.Y-int(ui.ElevationMid.Reach())); at != want {
				t.Errorf("the toast ends at %v, want %v over the composer %v", at, want, box)
			}
		})
	}
}

// An empty chat's start screen lifts the stack only off a composer it would
// cover: a low pane's, not one with room for the stack under it.
func TestToastsNeverCoverTheStartScreensComposer(t *testing.T) {
	field := i18n.T("chat.composer.placeholder", i18n.Args{"provider": "claude"})
	t.Run("low pane of a layout", func(t *testing.T) {
		u, r, m := besideFrames(t, image.Pt(900, 660), func(m *model) {
			for i, s := range m.projects[0].Sessions {
				m.projects[0].Sessions[i].Kind = "claude"
				if s.ID == "notes" {
					m.projects[0].Sessions[i].View = api.ViewChat
				}
			}
			m.splitBeside(t.Context(), "orch", "notes", edgeBottom, false)
		})
		m.refs = newRefStore(u.client, r.invalidate)
		m.chat.history("notes", nil)
		panes := r.draw
		r.draw = func(gtx C, th *ui.Theme) {
			u.toastFloor, u.composerUnder, u.toastRoom = 0, 0, 0
			panes(gtx, th)
			lt, _ := m.shownLayoutTab()
			u.drawBalloons(gtx, stageView{hasLayout: true, layout: lt, panes: m.viewsOf(lt.sessions(), gtx.Now)}, 0)
			u.layoutToasts(gtx)
		}
		u.toaster.Show(ui.Toast{Title: "Saved", Description: "x", Duration: ui.ToastForever})
		r.frames(3)
		toast := u.toaster.Covers()[0].Box
		box := composerAround(t, r, labelBox(t, r, field))
		if over := toast.Intersect(box); !over.Empty() {
			t.Errorf("the toast %v covers the composer %v", toast, box)
		}
	})
	for _, tc := range []struct {
		name   string
		height int
		lifted bool
	}{{"low window", 420, true}, {"tall window", 900, false}} {
		t.Run(tc.name, func(t *testing.T) {
			u, r := toastStartFrames(t, image.Pt(1200, tc.height))
			u.toaster.Show(ui.Toast{Title: "Saved", Duration: ui.ToastForever})
			if tc.lifted {
				overField(t, u, r, field)
				return
			}
			r.frames(3)
			toast := u.toaster.Covers()[0].Box
			if foot := tc.height - int(gutter) - int(ui.ElevationMid.Reach()); toast.Max.Y != foot {
				t.Errorf("the toast %v ends at %d, want the foot, %d", toast, toast.Max.Y, foot)
			}
			if box := composerAround(t, r, labelBox(t, r, field)); box.Max.Y > toast.Min.Y {
				t.Errorf("the composer %v reaches the toast %v", box, toast)
			}
			// its list hides the stack even down at the foot
			u.model.chat.setCommands("s1", []backend.ChatCommand{{Text: "/review", Description: "d"}})
			typeIn(r, u.chats.pane("s1"), "/")
			r.frames(2)
			if !r.shows("/review") || len(u.toaster.Covers()) != 0 {
				t.Errorf("with the list open the toast is drawn at %v:\n%s", u.toaster.Covers(), r.drawn())
			}
		})
	}
}

// toastStartFrames is windowFrames over a chat with nothing in it.
func toastStartFrames(t *testing.T, size image.Point) (*window, *frameRig) {
	t.Helper()
	u, r, _ := chatFrames(t, api.ViewChat)
	u.model.chat.history("s1", nil)
	u.model.active = "s1"
	r.size = size
	windowFrames(t, u, r)
	return u, r
}

// As the first message comes in the composer runs down to the foot: the stack
// takes its place over it once, and only ever comes down with it after.
func TestToastsRideTheStartScreensComposerDown(t *testing.T) {
	field := i18n.T("chat.composer.placeholder", i18n.Args{"provider": "claude"})
	u, r := toastStartFrames(t, image.Pt(1200, 900))
	r.now = time.Now()
	u.toaster.Show(ui.Toast{Title: "Saved", Duration: ui.ToastForever})
	r.frames(3)
	u.model.chat.history("s1", []backend.ChatItem{{ID: "u1", Kind: api.ItemUser, Turn: 1, Text: "go"}})
	last := 0
	for range 20 {
		r.now = r.now.Add(chatStartRun / 10)
		r.frame()
		toast := u.toaster.Covers()[0].Box
		box := composerAround(t, r, labelBox(t, r, field))
		if gap := box.Min.Y - toast.Max.Y; gap != int(ui.ElevationMid.Reach()) {
			t.Fatalf("the toast %v stands %dpx over the running composer %v", toast, gap, box)
		}
		if toast.Max.Y < last {
			t.Fatalf("the toast went back up, from %d to %d", last, toast.Max.Y)
		}
		last = toast.Max.Y
	}
}

// oneFits is a window whose start screen has room under its composer for one
// toast with a button and not for two.
var oneFits = image.Pt(1200, 600)

// stackBox is what the toasts cover together.
func stackBox(u *window) image.Rectangle {
	var box image.Rectangle
	for _, c := range u.toaster.Covers() {
		box = box.Union(c.Box)
	}
	return box
}

func hover(r *frameRig, at image.Point) {
	r.router.Queue(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Position: layout.FPt(at)})
	r.frames(3)
}

// The stack changes sides under nobody's pointer, and once over the composer
// it stays there while it has a toast.
func TestToastsDoNotRunFromThePointer(t *testing.T) {
	field := i18n.T("chat.composer.placeholder", i18n.Args{"provider": "claude"})
	foot := oneFits.Y - int(gutter) - int(ui.ElevationMid.Reach())
	toast := func(label string, d time.Duration) ui.Toast {
		return ui.Toast{Title: label, Duration: d, Action: &ui.ToastButton{Label: label + "!"}}
	}
	over := func(t *testing.T, u *window, r *frameRig) int {
		t.Helper()
		return composerAround(t, r, labelBox(t, r, field)).Min.Y - int(ui.ElevationMid.Reach())
	}
	start := func(t *testing.T) (*window, *frameRig) {
		u, r := toastStartFrames(t, oneFits)
		r.now = time.Now()
		return u, r
	}
	// lifted raises two toasts, the first one living for d.
	lifted := func(t *testing.T, d time.Duration) (*window, *frameRig) {
		t.Helper()
		u, r := start(t)
		u.toaster.Show(toast("First", d))
		u.toaster.Show(toast("Second", ui.ToastForever))
		r.frames(3)
		if at, want := stackBox(u).Max.Y, over(t, u, r); at != want {
			t.Fatalf("two toasts end at %d, want over the composer, %d", at, want)
		}
		return u, r
	}
	stays := func(t *testing.T, u *window, r *frameRig) {
		t.Helper()
		r.settle(t)
		if len(u.toaster.Covers()) != 1 {
			t.Fatalf("toaster covers %v, want one toast left", u.toaster.Covers())
		}
		if at, want := stackBox(u).Max.Y, over(t, u, r); at != want {
			t.Errorf("the toast left ends at %d, want it still over the composer, %d", at, want)
		}
	}
	t.Run("a click on one of two", func(t *testing.T) {
		u, r := lifted(t, ui.ToastForever)
		box := stackBox(u)
		hover(r, box.Max.Sub(image.Pt(30, 10)))
		r.click(t, layout.FPt(labelBox(t, r, "First!").Min.Add(image.Pt(8, 8))))
		r.now = r.now.Add(time.Second)
		r.frames(3)
		stays(t, u, r)
	})
	t.Run("one of two running out", func(t *testing.T) {
		u, r := lifted(t, time.Minute)
		r.now = r.now.Add(2 * time.Minute)
		r.frames(3)
		r.now = r.now.Add(time.Second)
		r.frames(3)
		stays(t, u, r)
		// with the stack empty the next one is back where it fits
		r.click(t, layout.FPt(labelBox(t, r, "Second!").Min.Add(image.Pt(8, 8))))
		r.now = r.now.Add(time.Second)
		r.frames(3)
		u.toaster.Show(toast("Third", ui.ToastForever))
		r.frames(3)
		if at := stackBox(u).Max.Y; at != foot {
			t.Errorf("a toast after the stack emptied ends at %d, want the foot, %d", at, foot)
		}
	})
	t.Run("a second arriving under the pointer", func(t *testing.T) {
		u, r := start(t)
		u.toaster.Show(toast("First", ui.ToastForever))
		r.frames(3)
		if at := stackBox(u).Max.Y; at != foot {
			t.Fatalf("one toast ends at %d, want the foot, %d", at, foot)
		}
		hover(r, labelBox(t, r, "First!").Min.Add(image.Pt(8, 8)))
		u.toaster.Show(toast("Second", ui.ToastForever))
		for range 3 {
			r.now = r.now.Add(time.Second)
			r.frames(2)
			if at := stackBox(u).Max.Y; at != foot {
				t.Fatalf("the stack left the pointer: it ends at %d, was %d", at, foot)
			}
		}
		hover(r, image.Pt(1, 1))
		r.settle(t)
		if at, want := stackBox(u).Max.Y, over(t, u, r); at != want {
			t.Errorf("with the pointer gone the stack ends at %d, want over the composer, %d", at, want)
		}
	})
}

// A drag that leaves the stack and ends there holds it in place no longer:
// the next toasts lift it off the composer.
func TestToastsLiftAfterADragLeavesTheStack(t *testing.T) {
	field := i18n.T("chat.composer.placeholder", i18n.Args{"provider": "claude"})
	toast := func(label string) ui.Toast {
		return ui.Toast{Title: label, Duration: ui.ToastForever, Action: &ui.ToastButton{Label: label + "!"}}
	}
	for _, tc := range []struct {
		name   string
		height int
		raised []string
		// to is where the drag ends, from where it grabbed the front toast
		to   image.Point
		more []string
	}{
		{"one of two swiped away", 720, []string{"First", "Second"}, image.Pt(360, 0), []string{"Third", "Fourth"}},
		{"dragged out and given up", oneFits.Y, []string{"First"}, image.Pt(-500, 0), []string{"Second"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			u, r := toastStartFrames(t, image.Pt(oneFits.X, tc.height))
			r.now = time.Now()
			for _, l := range tc.raised {
				u.toaster.Show(toast(l))
			}
			r.frames(3)
			if at, foot := stackBox(u).Max.Y, tc.height-int(gutter)-int(ui.ElevationMid.Reach()); at != foot {
				t.Fatalf("the stack ends at %d, want the foot, %d", at, foot)
			}
			// above the front toast's button
			grab := stackBox(u).Max.Sub(image.Pt(300, 60))
			hover(r, grab)
			send := func(kind pointer.Kind, at image.Point) {
				e := pointer.Event{Kind: kind, Source: pointer.Mouse, Position: layout.FPt(at)}
				if kind != pointer.Release {
					e.Buttons = pointer.ButtonPrimary
				}
				r.router.Queue(e)
				r.now = r.now.Add(time.Second)
				r.frames(2)
			}
			send(pointer.Press, grab)
			send(pointer.Move, grab.Add(tc.to))
			send(pointer.Release, grab.Add(tc.to))
			hover(r, image.Pt(1, 1))
			for _, l := range tc.more {
				u.toaster.Show(toast(l))
			}
			r.now = r.now.Add(time.Second)
			r.settle(t)
			box := composerAround(t, r, labelBox(t, r, field))
			if at, want := stackBox(u).Max.Y, box.Min.Y-int(ui.ElevationMid.Reach()); at != want {
				t.Errorf("the stack ends at %d, want over the composer, %d", at, want)
			}
		})
	}
}

// wideWindow is wide enough for the conversation to stop growing and centre.
var wideWindow = image.Pt(1920, 900)

func TestToastsEndOnACentredComposersRightEdge(t *testing.T) {
	for _, tc := range []struct {
		name   string
		frames func(t *testing.T) (*window, *frameRig)
		field  string
	}{
		{"channel", func(t *testing.T) (*window, *frameRig) {
			u, r, _ := channelFrames(t)
			return u, r
		}, i18n.T("bots.channels.composer", i18n.Args{"name": "launch"})},
		{"chat", func(t *testing.T) (*window, *frameRig) {
			u, r, _ := chatFrames(t, api.ViewChat)
			u.model.chat.history("s1", []backend.ChatItem{{ID: "u1", Kind: api.ItemUser, Turn: 1, Text: "go"}})
			u.model.active = "s1"
			return u, r
		}, i18n.T("chat.composer.placeholder", i18n.Args{"provider": "claude"})},
	} {
		t.Run(tc.name, func(t *testing.T) {
			u, r := tc.frames(t)
			r.size = wideWindow
			windowFrames(t, u, r)
			u.toaster.Show(ui.Toast{Title: "Saved", Duration: ui.ToastForever})
			toast := overField(t, u, r, tc.field)
			field := labelBox(t, r, tc.field)
			// the stage starts some 300px in: a column further off is centred
			if field.Min.X < 400 {
				t.Fatalf("the field %v is not centred", field)
			}
			if box := composerAround(t, r, field).Max.X; toast.Max.X != box {
				t.Errorf("the toast ends at x=%d, want the composer's right edge, %d", toast.Max.X, box)
			}
		})
	}
}

// With an extension's panel at the stage's foot, the composer stands over it
// and the stack over the composer.
func TestToastsStandOverAComposerAboveAnExtensionPanel(t *testing.T) {
	u, r, _ := chatFrames(t, api.ViewChat)
	u.model.chat.history("s1", []backend.ChatItem{{ID: "u1", Kind: api.ItemUser, Turn: 1, Text: "go"}})
	u.model.active = "s1"
	windowFrames(t, u, r)
	u.model.extensions = *trackerStore(api.ExtensionRunning)
	u.extension = newExtensionScreen(&u.model.extensions, &u.root, func(string, extension.Message) {})
	u.extPanel = newExtensionPanel(&u.root, u.extension)
	u.footer.panel, u.footer.extensions = u.extPanel, &u.model.extensions
	u.toaster.Show(ui.Toast{Title: "Saved", Duration: ui.ToastForever})
	field := i18n.T("chat.composer.placeholder", i18n.Args{"provider": "claude"})
	overField(t, u, r, field)
	alone := labelBox(t, r, field).Min.Y
	u.extPanel.toggle(boardKey)
	// the panel slides in over several frames
	r.settle(t)
	overField(t, u, r, field)
	if y := labelBox(t, r, field).Min.Y; alone-y < 100 {
		t.Fatalf("no panel under the composer: its field moved from %d to %d", alone, y)
	}
}

// dockFrames is windowFrames over a chat with a dock beside it.
func dockFrames(t *testing.T, size image.Point, items ...backend.ChatItem) (*window, *frameRig) {
	t.Helper()
	u, r, _ := chatFrames(t, api.ViewChat)
	u.model.chat.history("s1", append([]backend.ChatItem{{ID: "u1", Kind: api.ItemUser, Turn: 1, Text: "go"}}, items...))
	u.model.active = "s1"
	r.size = size
	windowFrames(t, u, r)
	u.extension = newExtensionScreen(&extensionStore{}, &u.root, func(string, extension.Message) {})
	artifacts := newArtifactsTab(new(artifactStore))
	artifacts.peers = func(string) []backend.Session { return nil }
	u.dock = newDock(newCodeTab(u.client, r.invalidate, new(commentStore), func(ui.Toast) {}, nil), artifacts, u.extension)
	return u, r
}

// A composer as tall as the window leaves no room over it: the stack comes
// down, covering some of it, and stays under the tab bar.
func TestToastsStayUnderTheTabBarOverATallComposer(t *testing.T) {
	ask := backend.ChatItem{ID: "p1", Kind: api.ItemPermission, Turn: 1, Permission: &backend.ChatPermission{
		Tool:    backend.ChatToolCall{Name: "Bash", Title: strings.Repeat("echo hello\n", 60), State: api.ToolPending},
		Options: []api.ChatPermitOption{{ID: "y", Kind: api.PermitAllowOnce}},
	}}
	for _, n := range []int{1, 3} {
		t.Run(strconv.Itoa(n), func(t *testing.T) {
			*flagToastsExpanded = true
			t.Cleanup(func() { *flagToastsExpanded = false })
			u, r := dockFrames(t, image.Pt(1200, 500), ask)
			r.frames(2)
			u.chats.pane("s1").editor.SetText(strings.Repeat("a line\n", 30))
			for i := range n {
				u.toaster.Show(ui.Toast{Title: fmt.Sprint("Toast ", i), Description: "could not read the file", Duration: ui.ToastForever})
			}
			r.frames(5)
			covers := u.toaster.Covers()
			if len(covers) != n {
				t.Fatalf("toaster covers %v, want %d", covers, n)
			}
			top := r.size.Y
			for _, c := range covers {
				top = min(top, c.Box.Min.Y)
			}
			if top != int(topbarHeight) {
				t.Errorf("the stack starts at %d, want it right under the tab bar, %d", top, int(topbarHeight))
			}
		})
	}
}

// The stack never leaves the stage: a column too narrow for it gives it the
// stage's room, and a stage too narrow shrinks it.
func TestToastsStayWholeInANarrowStage(t *testing.T) {
	for _, tc := range []struct {
		width      int
		dock, full bool
	}{{900, true, true}, {700, true, true}, {600, false, false}, {600, true, false}} {
		t.Run(fmt.Sprint(tc.width, tc.dock), func(t *testing.T) {
			u, r := dockFrames(t, image.Pt(tc.width, 700))
			if tc.dock {
				u.dock.showExtension(extensionKey{"zz", "d"})
			}
			u.toaster.Show(ui.Toast{Title: "Saved", Duration: ui.ToastForever})
			r.frames(6)
			toast := u.toaster.Covers()[0].Box
			if toast.Min.X < u.islandAt.X || toast.Max.X > tc.width-int(gutter) {
				t.Errorf("the toast %v leaves the stage, %d to %d", toast, u.islandAt.X, tc.width-int(gutter))
			}
			if full := toast.Dx() == 380; full != tc.full {
				t.Errorf("the toast is %d wide on a stage of %d", toast.Dx(), tc.width-u.islandAt.X)
			}
		})
	}
}

// A dock that leaves the chat no room, in full screen or on a narrow stage,
// leaves no composer to stand over.
func TestADockOverTheChatLeavesTheToastsAtTheFoot(t *testing.T) {
	for _, tc := range []struct {
		name string
		size image.Point
		full bool
	}{{"full screen", rigWindow, true}, {"narrow stage", image.Pt(700, 700), false}} {
		t.Run(tc.name, func(t *testing.T) {
			u, r := dockFrames(t, tc.size)
			u.dock.showExtension(extensionKey{"zz", "d"})
			u.dock.fullscreen = tc.full
			u.toaster.Show(ui.Toast{Title: "Saved", Duration: ui.ToastForever})
			r.frames(6)
			toast := u.toaster.Covers()[0].Box
			if foot := r.size.Y - int(gutter) - int(ui.ElevationMid.Reach()); toast.Max.Y != foot {
				t.Errorf("the toast %v ends at %d, want the foot, %d", toast, toast.Max.Y, foot)
			}
		})
	}
}

// heldList is a composer with a list or a picker to open and shut.
type heldList struct {
	name   string
	frames func(t *testing.T) (*window, *frameRig, *chatPane)
	open   func(t *testing.T, r *frameRig, p *chatPane)
	shut   func(r *frameRig, p *chatPane)
}

func heldLists() []heldList {
	chat := func(t *testing.T) (*window, *frameRig, *chatPane) {
		u, r, f, p := mentionFrames(t)
		f.mu.Lock()
		f.answers[api.ProjectReferences.Name] = []api.Ref{{Number: 812, State: api.RefOpen, Title: "Hover shows nothing"}}
		f.mu.Unlock()
		u.model.chat.setOptions("s1", chatOptions())
		u.model.active = "s1"
		return u, r, p
	}
	typed := func(text, row string) func(*testing.T, *frameRig, *chatPane) {
		return func(t *testing.T, r *frameRig, p *chatPane) {
			typeIn(r, p, "")
			typeIn(r, p, text)
			// the "#" list reads the repository off the frame
			r.waitFor(t, row)
		}
	}
	erase := func(r *frameRig, p *chatPane) { typeIn(r, p, "") }
	escape := func(r *frameRig, _ *chatPane) { r.press(key.NameEscape) }
	return []heldList{
		{"slash", chat, typed("/", "/review"), erase},
		{"paths", chat, typed("@", "app.go"), erase},
		{"refs", chat, typed("#", "Hover shows nothing"), erase},
		{"model picker", chat,
			func(_ *testing.T, r *frameRig, p *chatPane) { p.picker.panel.OpenFromKeys(); r.frames(2) }, escape},
		{"mode menu", chat, func(t *testing.T, r *frameRig, _ *chatPane) {
			r.clickLabel(t, modeLabel("claude", chatOptions()[2].Choices[0]))
			r.frames(2)
		}, escape},
		{"channel members", func(t *testing.T) (*window, *frameRig, *chatPane) {
			u, r, _ := channelFrames(t)
			return u, r, u.channels.pane("c1")
		}, func(t *testing.T, r *frameRig, p *chatPane) {
			r.router.Source().Execute(key.FocusCmd{Tag: &p.editor})
			typed("@", "Atlas")(t, r, p)
		}, erase},
	}
}

// longToast outlives the frames a test draws, a second apart.
const longToast = 10 * time.Minute

// A composer's list leaves the toast undrawn and out of reach, its time held;
// it comes back whole with what was left. One raised meanwhile waits, its time
// counted from when the list shuts.
func TestAComposersListHoldsTheToastAside(t *testing.T) {
	for _, tc := range heldLists() {
		t.Run(tc.name, func(t *testing.T) {
			u, r, p := tc.frames(t)
			// the toaster dates a timer by the clock, so the rig runs on it
			r.now = time.Now()
			windowFrames(t, u, r)
			undone := 0
			toast := ui.Toast{Title: "Saved", Duration: longToast, Action: &ui.ToastButton{Label: "Undo", OnClick: func() { undone++ }}}
			id := u.toaster.Show(toast)
			r.frames(3)
			box := u.toaster.Covers()[0].Box
			undo := labelBox(t, r, "Undo").Min.Add(image.Pt(8, 8))
			r.router.Queue(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Position: layout.FPt(undo)})
			r.frame()

			tc.open(t, r, p)
			if covers := u.toaster.Covers(); len(covers) != 0 {
				t.Fatalf("the toast is drawn at %v with the list open", covers)
			}
			r.now = r.now.Add(time.Hour)
			r.frames(2)
			if !u.toaster.Live(id) {
				t.Fatal("the toast's time ran with the list open")
			}
			tc.shut(r, p)
			// a pointer resting on the toast would hold its time
			r.router.Queue(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Position: layout.FPt(image.Pt(0, 0))})
			r.frames(3)
			if covers := u.toaster.Covers(); len(covers) != 1 || covers[0].Box.Size() != box.Size() {
				t.Fatalf("the toast came back as %v, want it whole, %v", covers, box.Size())
			}
			r.now = r.now.Add(longToast / 2)
			r.frames(2)
			if !u.toaster.Live(id) {
				t.Fatal("the toast lost the time it had left")
			}
			r.now = r.now.Add(longToast)
			r.frames(3)
			if u.toaster.Live(id) {
				t.Fatal("the toast's time never resumed")
			}

			tc.open(t, r, p)
			id = u.toaster.Show(toast)
			r.frames(2)
			if covers := u.toaster.Covers(); len(covers) != 0 {
				t.Fatalf("a toast raised with the list open is drawn at %v", covers)
			}
			r.now = r.now.Add(time.Hour)
			r.frames(2)
			tc.shut(r, p)
			r.router.Queue(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Position: layout.FPt(image.Pt(0, 0))})
			r.frames(3)
			if len(u.toaster.Covers()) != 1 {
				t.Fatal("the toast raised with the list open never showed")
			}
			r.now = r.now.Add(longToast - time.Minute)
			r.frames(2)
			if !u.toaster.Live(id) {
				t.Fatal("the toast raised with the list open had its time counted before it showed")
			}
			r.now = r.now.Add(2 * time.Minute)
			r.frames(3)
			if u.toaster.Live(id) {
				t.Fatal("the toast raised with the list open never timed out")
			}

			// last, as a click outside the composer may shut its list
			tc.open(t, r, p)
			u.toaster.Show(toast)
			r.frames(2)
			r.click(t, layout.FPt(undo))
			if undone != 0 {
				t.Errorf("a toast not drawn took a click")
			}
		})
	}
}

// A panel of the composer can stay open for long, so a toast stands over it
// and takes its clicks.
func TestAComposersPanelLeavesTheToastUp(t *testing.T) {
	for _, kind := range []string{chatSubagentsPanel, chatChildrenPanel} {
		t.Run(kind, func(t *testing.T) {
			u, r, p := heldLists()[0].frames(t)
			windowFrames(t, u, r)
			undone := 0
			u.toaster.Show(ui.Toast{Title: "Saved", Duration: ui.ToastForever, Action: &ui.ToastButton{Label: "Undo", OnClick: func() { undone++ }}})
			p.openPanel(kind)
			r.frames(3)
			if !p.tools.opened() || len(u.toaster.Covers()) != 1 {
				t.Fatalf("panel open = %v, toast drawn at %v", p.tools.opened(), u.toaster.Covers())
			}
			r.click(t, layout.FPt(labelBox(t, r, "Undo").Min.Add(image.Pt(8, 8))))
			if undone != 1 {
				t.Errorf("the toast over the panel took %d clicks, want 1", undone)
			}
		})
	}
}

// A turn that starts over an open picker or menu shuts it: the busy chip draws
// neither, so the toast shows, and nothing reopens as the turn ends.
func TestATurnShutsTheComposersPickers(t *testing.T) {
	for _, tc := range heldLists() {
		if tc.name != "model picker" && tc.name != "mode menu" {
			continue
		}
		t.Run(tc.name, func(t *testing.T) {
			u, r, p := tc.frames(t)
			windowFrames(t, u, r)
			u.toaster.Show(ui.Toast{Title: "Saved", Duration: ui.ToastForever})
			r.frames(3)
			tc.open(t, r, p)
			u.model.chat.turn(api.ChatTurn{SessionID: "s1", Running: true})
			r.frames(5)
			if len(u.toaster.Covers()) != 1 {
				t.Error("the toast stays hidden during the turn")
			}
			u.model.chat.turn(api.ChatTurn{SessionID: "s1"})
			r.frames(4)
			if p.picker.panel.Opened() || p.optionMenu(chipMode).Opened() {
				t.Error("it reopened as the turn ended")
			}
		})
	}
}

// The window out of focus and an open list each hold the timers: neither
// releases the other's hold.
func TestTheWindowsFocusAndAListHoldTheToastApart(t *testing.T) {
	tc := heldLists()[0]
	u, r, p := tc.frames(t)
	r.now = time.Now()
	windowFrames(t, u, r)
	ran := func() {
		// a frame first, so what holds the timers is read before the time passes
		r.frames(1)
		r.now = r.now.Add(2 * longToast)
		r.frames(3)
	}
	id := u.toaster.Show(ui.Toast{Title: "Saved", Duration: longToast})
	held := func(by string) {
		t.Helper()
		ran()
		if !u.toaster.Live(id) {
			t.Fatalf("the time ran while %s held it", by)
		}
	}
	r.frames(2)
	u.toaster.SetHidden(true)
	tc.open(t, r, p)
	u.toaster.SetHidden(false)
	held("the list")
	u.toaster.SetHidden(true)
	tc.shut(r, p)
	held("the focus")
	u.toaster.SetHidden(false)
	ran()
	if u.toaster.Live(id) {
		t.Error("the time never resumed with both released")
	}
}

// A list left open holds nothing once a dock covers its composer.
func TestAComposerUnderTheDockHoldsNoToast(t *testing.T) {
	u, r := dockFrames(t, rigWindow)
	u.model.chat.setCommands("s1", []backend.ChatCommand{{Text: "/review", Description: "d"}})
	u.toaster.Show(ui.Toast{Title: "Saved", Duration: ui.ToastForever})
	r.frames(3)
	typeIn(r, u.chats.pane("s1"), "/")
	r.frames(2)
	u.dock.showExtension(extensionKey{"zz", "d"})
	u.dock.fullscreen = true
	r.frames(6)
	if len(u.toaster.Covers()) != 1 {
		t.Error("the toast stayed hidden under the dock")
	}
}

// What opens over the stage stands over a composer's list, a toast up or not:
// a card's menu, and the sidebar's and the dock's peeks.
func TestMenusAndPeeksStandOverAComposersList(t *testing.T) {
	chat := func(t *testing.T) (*window, *frameRig, *chatPane) {
		u, r := dockFrames(t, rigWindow)
		u.model.chat.setCommands("s1", []backend.ChatCommand{{Text: "/review", Description: "d"}})
		u.toaster.Show(ui.Toast{Title: "Saved", Duration: ui.ToastForever})
		r.frames(3)
		return u, r, u.chats.pane("s1")
	}
	// clickOver clicks on the list's row at x, and fails if the list took it.
	clickOver := func(t *testing.T, r *frameRig, p *chatPane, x int) {
		t.Helper()
		row := labelBox(t, r, "/review").Min
		r.queueClick(layout.FPt(image.Pt(max(x, row.X), row.Y+5)))
		r.frame()
		r.frame()
		if got := p.editor.Text(); got != "/" {
			t.Errorf("the click picked %q from the list under it", got)
		}
	}
	t.Run("sidebar peek", func(t *testing.T) {
		u, r, p := chat(t)
		u.sidebar.open = false
		r.frames(3)
		typeIn(r, p, "/")
		for range 6 {
			u.sidebar.peek.held, u.sidebar.peek.shown = true, true
			r.frames(1)
		}
		box, row := u.sidebar.peek.box, labelBox(t, r, "/review").Min
		if row.X+5 >= box.Max.X {
			t.Fatalf("the peek %v clears the list at %v", box, row)
		}
		clickOver(t, r, p, row.X+5)
	})
	t.Run("dock peek", func(t *testing.T) {
		u, r, p := chat(t)
		u.dock.showExtension(extensionKey{"zz", "d"})
		u.dock.collapsed = true
		typeIn(r, p, "/")
		for range 6 {
			u.dock.peek.held, u.dock.peek.shown = true, true
			r.frames(1)
		}
		clickOver(t, r, p, u.dock.peek.box.Min.X+30)
	})
	t.Run("card menu", func(t *testing.T) {
		u, r, _ := channelFrames(t)
		// enough members for the list to climb as high as a card's menu
		var members []api.ChannelMember
		for i := range 20 {
			members = append(members, api.ChannelMember{SessionID: "s1", Label: fmt.Sprintf("Bot%02d", i)})
		}
		// and enough channels for the last row to stand that low
		channels := []api.Channel{{ID: "c1", ProjectID: "p", Name: "launch", Members: members}}
		for i := range 4 {
			channels = append(channels, api.Channel{ID: fmt.Sprintf("x%d", i), ProjectID: "p", Name: fmt.Sprintf("other%d", i)})
		}
		u.model.channels.set("", channels)
		windowFrames(t, u, r)
		r.size = image.Pt(1200, 560)
		u.toaster.Show(ui.Toast{Title: "Saved", Duration: ui.ToastForever})
		r.frames(3)
		p := u.channels.pane("c1")
		r.router.Source().Execute(key.FocusCmd{Tag: &p.editor})
		typeIn(r, p, "@")
		r.frames(2)
		row := labelBox(t, r, "Bot02").Min
		// the last row of the Bots list, which a channel on the stage brings up
		var card image.Point
		for _, n := range r.nodes() {
			if b := n.Desc.Bounds; b.Max.X < u.islandAt.X && b.Min.Y > int(topbarHeight)*2 && b.Dy() == int(botRow) && b.Dx() > 150 {
				card = b.Min
			}
		}
		r.rightClick(layout.FPt(image.Pt(u.islandAt.X-20, card.Y+5)))
		r.frames(2)
		menus := u.root.Popups()
		if len(menus) == 0 {
			t.Fatalf("no menu:\n%s", r.drawn())
		}
		box := menus[0].Box
		at := image.Pt(box.Max.X-20, max(row.Y+8, box.Min.Y+20))
		if at.X <= u.islandAt.X || !at.In(box) {
			t.Fatalf("the menu %v clears the list, from %v", box, row)
		}
		r.queueClick(layout.FPt(at))
		r.frame()
		r.frame()
		if got := p.editor.Text(); got != "@" {
			t.Errorf("the click on the menu picked %q from the list under it", got)
		}
	})
}
