package main

import (
	"fmt"
	"image"
	"strconv"
	"strings"
	"testing"

	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/op"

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
		u.root.Layout(gtx, func(gtx C) D {
			if _, _, err := u.body(gtx, u.stageView(gtx.Now)); err != nil {
				t.Fatal(err)
			}
			u.layoutToasts(gtx)
			return D{Size: gtx.Constraints.Max}
		})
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
			// an empty chat shows the start screen, its composer mid-pane
			m.chat.history(tc.chat, []backend.ChatItem{{ID: "u1", Kind: api.ItemUser, Turn: 1, Text: "go"}})
			panes := r.draw
			r.draw = func(gtx C, th *ui.Theme) {
				u.toastFloor, u.composerUnder = 0, 0
				panes(gtx, th)
				lt, _ := m.shownLayoutTab()
				u.drawBalloons(gtx, stageView{hasLayout: true, layout: lt, panes: m.viewsOf(lt.sessions(), gtx.Now)}, 0)
				u.layoutToasts(gtx)
			}
			u.toaster.Show(ui.Toast{Title: "Saved", Duration: ui.ToastForever})
			r.frames(3)
			toast := u.toaster.Covers()[0].Box
			// the balloons' line: the island's edge over the gutter the rig has none of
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

// A list the composer opens stands over the toast and takes the clicks on it;
// the toast is whole again, and its button works, once the list shuts.
func TestAComposersListStandsOverTheToast(t *testing.T) {
	u, r, _ := channelFrames(t)
	windowFrames(t, u, r)
	undone := 0
	u.toaster.Show(ui.Toast{Title: "Saved", Duration: ui.ToastForever, Action: &ui.ToastButton{Label: "Undo", OnClick: func() { undone++ }}})
	r.frames(3)
	undo := labelBox(t, r, "Undo")
	p := u.channels.pane("c1")
	p.editor.SetText("@")
	p.editor.SetCaret(1, 1)
	r.frames(3)
	// a text's semantics runs past it: its corner is what holds
	over := undo.Min.Add(image.Pt(8, 8))
	if toast := u.toaster.Covers()[0].Box; !over.In(toast) {
		t.Fatalf("Undo %v is outside the toast %v", undo, toast)
	}
	before := renderRig(t, r)
	r.click(t, layout.FPt(over))
	r.frames(3)
	if undone != 0 {
		t.Errorf("the click on the list reached the toast's Undo")
	}
	if got := p.editor.Text(); got == "@" {
		t.Errorf("the click picked nothing from the list: the composer still reads %q, drawn:\n%s", got, r.drawn())
	}
	// the list shut with the pick: what was drawn over Undo gives way to it
	if inkShift(before, renderRig(t, r), image.Rectangle{Min: over.Sub(image.Pt(12, 6)), Max: over.Add(image.Pt(12, 6))}) == 0 {
		t.Errorf("the list was not drawn over Undo")
	}
	r.click(t, layout.FPt(over))
	r.frames(3)
	if undone != 1 {
		t.Errorf("Undo ran %d times once the list shut, want 1", undone)
	}
}

// A picker of the composer's is one of its lists: in a narrow window it opens
// over the toast's corner and keeps the click.
func TestAComposersPickerStandsOverTheToast(t *testing.T) {
	u, r, f := chatFrames(t, api.ViewChat)
	u.model.chat.history("s1", []backend.ChatItem{{ID: "u1", Kind: api.ItemUser, Turn: 1, Text: "go"}})
	u.model.chat.setOptions("s1", chatOptions())
	u.model.active = "s1"
	r.size = image.Pt(760, 700)
	windowFrames(t, u, r)
	undone := 0
	u.toaster.Show(ui.Toast{Title: "Saved", Duration: ui.ToastForever, Action: &ui.ToastButton{Label: "Undo", OnClick: func() { undone++ }}})
	r.frames(3)
	toast := u.toaster.Covers()[0].Box
	r.click(t, r.at(t, modeLabel("claude", chatOptions()[2].Choices[0])))
	r.frames(3)
	entry := labelBox(t, r, modeLabel("claude", chatOptions()[2].Choices[0])).Min
	// the chip reads the same: the menu's entry is the one above it
	for _, n := range r.nodes() {
		if n.Desc.Label == modeLabel("claude", chatOptions()[2].Choices[0]) && n.Desc.Bounds.Min.Y < entry.Y {
			entry = n.Desc.Bounds.Min
		}
	}
	over := entry.Add(image.Pt(8, 8))
	if !over.In(toast) {
		t.Fatalf("the menu's entry %v clears the toast %v", over, toast)
	}
	r.click(t, layout.FPt(over))
	if body := f.waitCall(t, api.ChatSetOption.Name); !strings.Contains(body, `"default"`) {
		t.Errorf("asked %s", body)
	}
	if undone != 0 {
		t.Errorf("the click on the menu reached the toast")
	}
}

// A click on a list's own ground, not on a row, stops there.
func TestAListsGroundKeepsTheClickFromWhatIsUnderIt(t *testing.T) {
	var under ui.Clickable
	clicked := 0
	m := &panelMotion{}
	r := newFrameRig(image.Pt(400, 400), func(gtx C, th *ui.Theme) {
		for under.Clicked(gtx) {
			clicked++
		}
		under.Layout(gtx, func(gtx C) D { return D{Size: gtx.Constraints.Max} })
		defer op.Offset(image.Pt(0, 300)).Push(gtx.Ops).Pop()
		surfaceOverBox(gtx, th, m, 200, func(gtx C, _ *ui.Theme) D { return D{Size: image.Pt(gtx.Constraints.Max.X, 100)} })
	})
	m.track(r.now, true, "")
	r.settle(t)
	r.click(t, f32.Pt(200, 250))
	r.frame()
	if clicked != 0 {
		t.Errorf("the click went through the list")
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
