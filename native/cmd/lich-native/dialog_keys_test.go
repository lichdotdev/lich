package main

import (
	"testing"

	"gioui.org/io/key"
	"gioui.org/unit"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/ui"
)

// underDialogs lays the desktop-notification opt-in over what r draws, in the
// order the window does.
func underDialogs(u *window, r *frameRig) {
	r.theme.Overlays, u.notifier = new(ui.OverlayCount), &notifier{}
	under := r.draw
	r.draw = func(gtx C, th *ui.Theme) {
		u.theme = th
		th.Overlays.Frame()
		u.layoutNotifyOptIn(gtx, th)
		under(gtx, th)
		th.Overlays.Settle(gtx)
	}
}

// stageFields fills what terminalTakesKeys asks of a chat rig's window.
func stageFields(u *window, r *frameRig) {
	u.dock, u.settings, u.topbar = new(dock), &settingsScreen{}, newTopbar(&u.root)
	u.palette, u.worktree = newCommandPalette(r.invalidate), &worktreeDialog{}
}

// typeKey is a key as an input method sends it: the terminal commits on the
// selection that follows the edit.
func typeKey(r *frameRig) {
	r.router.Queue(key.EditEvent{Text: "x"}, key.SelectionEvent{Start: 1, End: 1})
	r.frame()
}

// typeEverywhere types at the dialog and at every stop Tab has, both ways,
// then pastes, and reports whether the clipboard was asked for.
func typeEverywhere(r *frameRig) (pasted bool) {
	typeKey(r)
	for _, dir := range []key.FocusDirection{key.FocusForward, key.FocusBackward} {
		for range 12 {
			r.router.MoveFocus(dir)
			r.frames(2)
			typeKey(r)
		}
	}
	for _, mods := range []key.Modifiers{key.ModShortcut, key.ModShortcut | key.ModShift} {
		r.router.Queue(key.Event{Name: "V", Modifiers: mods, State: key.Press})
		r.frame()
		pasted = pasted || r.router.ClipboardRequested()
	}
	return pasted
}

func chatUnderDialog(t *testing.T, kind string) (*window, *frameRig, *chatPane) {
	t.Helper()
	u, r, _, p := kindFrames(t, kind, false)
	stageFields(u, r)
	r.draw = func(gtx C, th *ui.Theme) {
		u.theme = th
		u.root.Layout(gtx, func(gtx C) D {
			sv, _ := u.model.sessionViewOf("s1")
			band := u.sessionBand(gtx, stageView{active: sv, hasActive: true})
			if err := u.bandedSession(gtx, sv, band, 0, th.Background, u.terminalTakesKeys(gtx)); err != nil {
				t.Fatal(err)
			}
			return D{Size: gtx.Constraints.Max}
		})
	}
	underDialogs(u, r)
	r.frames(3)
	return u, r, p
}

func TestTypingUnderADialogNeverReachesTheComposer(t *testing.T) {
	for _, kind := range chatKinds {
		t.Run(kind, func(t *testing.T) {
			u, r, p := chatUnderDialog(t, kind)
			p.editor.SetText("draft")
			u.notifier.asking = true
			r.frames(3)
			if typeEverywhere(r) {
				t.Error("a paste under the dialog asked for the clipboard")
			}
			if got := p.editor.Text(); got != "draft" {
				t.Errorf("the draft is %q after typing under the dialog", got)
			}

			r.press(key.NameEscape)
			r.frames(3)
			if _, asking := u.notifier.snapshot(); asking {
				t.Fatal("Escape left the dialog open")
			}
			if !r.router.Source().Focused(&p.editor) {
				t.Error("the composer did not get the keys back")
			}
		})
	}
}

func TestTypingUnderADialogNeverReachesTheHistorySearch(t *testing.T) {
	u, r, p := chatUnderDialog(t, claudeKind)
	r.router.Queue(key.Event{Name: "R", Modifiers: key.ModCtrl, State: key.Press})
	r.frames(2)
	if !p.search.open {
		t.Fatal("Ctrl+R did not open the history search")
	}
	u.notifier.asking = true
	r.frames(3)
	typeEverywhere(r)
	if got := p.search.query.Text(); got != "" {
		t.Errorf("the history search took %q under the dialog", got)
	}
}

func TestTypingUnderADialogNeverReachesTheAgent(t *testing.T) {
	u, r, _ := chatFrames(t, api.ViewTerminal)
	tv := agentTerm(t, u, "s1")
	u.terms.client, u.terms.unzoomed = u.client, unit.Metric{PxPerDp: 1, PxPerSp: 1}
	stageFields(u, r)
	r.draw = func(gtx C, th *ui.Theme) {
		u.theme = th
		if err := u.terms.layout(gtx, tv, u.terminalTakesKeys(gtx)); err != nil {
			t.Fatal(err)
		}
	}
	underDialogs(u, r)
	r.frames(3)
	typeKey(r)
	// sent is stamped by bytes on their way to the PTY alone.
	before := u.terms.sent.Load()
	if before == 0 {
		t.Fatal("the terminal took nothing with no dialog over it")
	}
	u.notifier.asking = true
	r.frames(3)
	if typeEverywhere(r) {
		t.Error("a paste under the dialog asked for the clipboard")
	}
	if u.terms.sent.Load() != before {
		t.Error("the terminal sent what was typed under the dialog")
	}
}

func TestTypingUnderADialogNeverReachesAChannelsHistorySearch(t *testing.T) {
	u, r, _ := channelFrames(t, api.ChannelMessage{ID: 1, Kind: api.MessagePost, Text: "first"})
	underDialogs(u, r)
	r.frames(3)
	p := u.channels.pane("c1")
	r.router.Source().Execute(key.FocusCmd{Tag: &p.editor})
	r.frame()
	r.router.Queue(key.Event{Name: "R", Modifiers: key.ModCtrl, State: key.Press})
	r.frames(2)
	if !p.search.open {
		t.Fatal("Ctrl+R did not open the history search")
	}
	u.notifier.asking = true
	r.frames(3)
	typeEverywhere(r)
	if got := p.search.query.Text(); got != "" {
		t.Errorf("the history search took %q under the dialog", got)
	}
}

func TestTypingUnderADialogNeverReachesTheLinkPanel(t *testing.T) {
	u, r, _ := chatFrames(t, api.ViewChat)
	u.sidebar.linkPR.show(sessionView{ID: "s1"}, &u.root)
	r.draw = func(gtx C, th *ui.Theme) {
		u.theme = th
		u.root.Layout(gtx, func(gtx C) D {
			u.sidebar.linkPR.layout(u.ctx, gtx, th, &u.root, u.client, r.invalidate)
			return D{Size: gtx.Constraints.Max}
		})
	}
	underDialogs(u, r)
	r.frames(3)
	u.notifier.asking = true
	r.frames(3)
	typeEverywhere(r)
	if got := u.sidebar.linkPR.field.Text(); got != "" {
		t.Errorf("the link panel took %q under the dialog", got)
	}
}

// A page's prompt arriving under a dialog takes the keys only once it closes.
func TestAPagePromptWaitsForTheDialogToClose(t *testing.T) {
	u, r, _ := chatFrames(t, api.ViewChat)
	p := &browserPaneUI{}
	r.draw = func(gtx C, th *ui.Theme) {
		u.theme = th
		u.dialogCardInput(gtx, p, "s1")
		th.Input(&p.dialog.field, "").Layout(gtx)
	}
	underDialogs(u, r)
	u.notifier.asking = true
	r.frames(3)
	p.dialog.sync(&api.BrowserDialog{Type: "prompt", Message: "Name?", Default: "Ada"}, false)
	r.frames(3)
	if r.router.Source().Focused(&p.dialog.field) {
		t.Error("the page's prompt took the keys under the dialog")
	}
	typeKey(r)
	if got := p.dialog.field.Text(); got != "Ada" {
		t.Errorf("the prompt's field is %q after typing under the dialog", got)
	}
	r.press(key.NameEscape)
	r.frames(3)
	if _, asking := u.notifier.snapshot(); asking {
		t.Fatal("Escape left the dialog open")
	}
	if !r.router.Source().Focused(&p.dialog.field) {
		t.Error("the prompt did not get the keys once the dialog closed")
	}
}
