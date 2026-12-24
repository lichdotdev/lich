package main

import (
	"image"
	"testing"
	"time"

	"gioui.org/app"
	"gioui.org/io/key"
	"gioui.org/widget/material"

	"github.com/lichdotdev/lich/native/ui"
)

// layoutFrames is a window drawn whole, by the frame the app's loop draws.
func layoutFrames(t *testing.T) (*window, *frameRig) {
	t.Helper()
	u, r, _ := chatFrames(t, "chat")
	ctx, client, invalidate := t.Context(), u.client, r.invalidate
	u.th, u.appearance, u.gate = material.NewTheme(), &appearance{}, &spawnGate{}
	u.caption.Store(new(captionLayout))
	u.dock, u.worktree = &dock{tab: dockClosed}, &worktreeDialog{}
	u.topbar, u.palette = newTopbar(&u.root), newCommandPalette(invalidate)
	u.console, u.services, u.channels = newServiceConsole(), newServicesScreen(), newChannelsScreen()
	u.pulls = newPullsScreen(newPullsStore(ctx, client, u.model.forges, invalidate), &u.root)
	u.usageView = newUsageScreen(&u.root, ctx, client.UsageReport, invalidate)
	u.extension = newExtensionScreen(&u.model.extensions, &u.root, newExtensionOutbox().send)
	u.extPanel = newExtensionPanel(&u.root, u.extension)
	u.notifier = newNotifier(ctx, client, nil, invalidate)
	u.settings = newSettingsScreen(ctx, client, &u.root, invalidate)
	u.settings.worktrees.store = newWorktreesStore(ctx, client, u.model.forgeOf, invalidate)
	u.settings.theme = newThemePicker(ctx, client, u.appearance, &u.toaster, &u.root)
	u.git = newGitPanel(ctx, client, &u.root, invalidate, func(ui.Toast) {}, *flagFont, 13)
	u.footer.git, u.footer.dock = u.git, u.dock
	review, err := newReviewPanel(client, &u.root, &u.comments, *flagFont, 13, invalidate, func(ui.Toast) {})
	if err != nil {
		t.Fatal(err)
	}
	u.review = review
	r.theme.Overlays = &ui.OverlayCount{}
	r.draw = func(gtx C, th *ui.Theme) {
		u.theme = th
		if err := u.layout(gtx); err != nil {
			t.Fatal(err)
		}
	}
	return u, r
}

// still draws the frames the window asks for, a second apart so every motion
// ends, until it asks for none.
func still(t *testing.T, r *frameRig) {
	t.Helper()
	for range 60 {
		_, redraw := r.frame()
		r.now = r.now.Add(time.Second)
		_, wake := r.router.WakeupTime()
		if !redraw && !wake {
			return
		}
	}
	t.Fatal("the window never went still")
}

func queueEscape(t *testing.T, r *frameRig, states ...key.State) {
	t.Helper()
	for _, state := range states {
		r.router.Queue(key.Event{Name: key.NameEscape, State: state})
		still(t, r)
	}
}

// drawAsked draws the frames asked for at once and leaves the timed ones,
// which another animation asks for and would stand in for the one under test.
func drawAsked(t *testing.T, r *frameRig) {
	t.Helper()
	for range 60 {
		_, redraw := r.frame()
		r.now = r.now.Add(time.Second)
		if !redraw {
			return
		}
	}
	t.Fatal("the window never stopped asking for frames")
}

// The window asks for the frame in which a menu under a closed dialog takes
// the keyboard back: without it, Escape and the arrows find nobody.
func TestTheWindowGivesTheKeyboardBackToAMenuUnderAClosedDialog(t *testing.T) {
	u, r := layoutFrames(t)
	still(t, r)
	u.topbar.menu.OpenAt(image.Pt(10, 10))
	still(t, r)
	u.shortcuts.open = true
	still(t, r)
	r.router.Queue(key.Event{Name: key.NameEscape, State: key.Press}, key.Event{Name: key.NameEscape, State: key.Release})
	drawAsked(t, r)
	if u.shortcuts.open || !u.topbar.menu.Opened() {
		t.Fatalf("first Escape: dialog %v, menu %v; want only the menu", u.shortcuts.open, u.topbar.menu.Opened())
	}
	r.router.Queue(key.Event{Name: key.NameEscape, State: key.Press}, key.Event{Name: key.NameEscape, State: key.Release})
	drawAsked(t, r)
	if u.topbar.menu.Opened() {
		t.Error("Escape no longer reaches the menu")
	}
}

func TestTheWindowSpendsAHeldEscapeOnOneThing(t *testing.T) {
	u, r := layoutFrames(t)
	still(t, r)
	u.shortcuts.open = true
	still(t, r)
	queueEscape(t, r, key.Press)
	if u.shortcuts.open {
		t.Fatal("Escape did not close the dialog")
	}
	u.shortcuts.open = true
	still(t, r)
	queueEscape(t, r, key.Press)
	if !u.shortcuts.open {
		t.Fatal("the held Escape closed a second thing")
	}
	queueEscape(t, r, key.Release, key.Press, key.Release)
	if u.shortcuts.open {
		t.Error("Escape after the release was not heard")
	}
}

// The release of an Escape held while the window loses the keyboard goes to
// another window: it must not cost the next one.
func TestALostFocusLetsAHeldEscapeGo(t *testing.T) {
	u, r := layoutFrames(t)
	still(t, r)
	u.shortcuts.open = true
	still(t, r)
	queueEscape(t, r, key.Press)
	u.configure(app.Config{Focused: false}, r.invalidate)
	u.configure(app.Config{Focused: true}, r.invalidate)
	u.shortcuts.open = true
	still(t, r)
	queueEscape(t, r, key.Press, key.Release)
	if u.shortcuts.open {
		t.Error("the first Escape after the focus came back was lost")
	}
}
