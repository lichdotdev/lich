package main

import (
	"image"
	"strings"
	"testing"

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

// overField draws until the toast is up and fails unless its box stands over
// the composer whose field is labelled field, close above it.
func overField(t *testing.T, u *window, r *frameRig, field string) image.Rectangle {
	t.Helper()
	r.frames(3)
	covers := u.toaster.Covers()
	if len(covers) != 1 {
		t.Fatalf("toaster covers %v, want the one toast", covers)
	}
	toast, text := covers[0].Box, labelBox(t, r, field)
	// the field's text stands under the box's own padding
	if gap := text.Min.Y - toast.Max.Y; gap < 0 || gap > int(ui.Space(10)) {
		t.Fatalf("the toast %v stands %dpx over the composer's text %v", toast, gap, text)
	}
	return toast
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
		lifted     bool
	}{{"chat at the right", "notes", true}, {"chat at the left", "orch", false}} {
		t.Run(tc.name, func(t *testing.T) {
			size := image.Pt(1200, 800)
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
				u.layoutToasts(gtx)
			}
			u.toaster.Show(ui.Toast{Title: "Saved", Duration: ui.ToastForever})
			r.frames(3)
			toast := u.toaster.Covers()[0].Box
			foot := size.Y - int(ui.ElevationMid.Reach())
			if !tc.lifted {
				if toast.Max.Y != foot {
					t.Errorf("the toast ends at %d, want it left at the foot, %d", toast.Max.Y, foot)
				}
				return
			}
			field := labelBox(t, r, i18n.T("chat.composer.placeholder", i18n.Args{"provider": "claude"}))
			if gap := field.Min.Y - toast.Max.Y; gap < 0 || gap > int(ui.Space(10)) {
				t.Errorf("the toast %v stands %dpx over the composer's text %v", toast, gap, field)
			}
		})
	}
}
