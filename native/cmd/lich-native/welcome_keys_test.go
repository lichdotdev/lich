package main

import (
	"testing"

	"gioui.org/io/key"
	"gioui.org/unit"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/ui"
)

// underWelcome lays the Welcome over what r draws, in the order the window does.
func underWelcome(u *window, r *frameRig) {
	r.theme.Overlays, u.welcome.decided = new(ui.OverlayCount), true
	under := r.draw
	r.draw = func(gtx C, th *ui.Theme) {
		u.theme = th
		th.Overlays.Frame()
		u.layoutWelcome(gtx, th)
		under(gtx, th)
		th.Overlays.Settle(gtx)
	}
}

func TestTypingUnderTheWelcomeNeverReachesTheComposer(t *testing.T) {
	for _, kind := range chatKinds {
		t.Run(kind, func(t *testing.T) {
			u, r, f, p := kindFrames(t, kind, false)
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
			underWelcome(u, r)
			r.frames(3)
			p.editor.SetText("draft")
			r.router.Source().Execute(key.FocusCmd{Tag: &p.editor})
			r.frame()
			u.welcome.open = true
			r.frames(3)
			if typeEverywhere(r) {
				t.Error("a paste under the Welcome asked for the clipboard")
			}
			if got := p.editor.Text(); got != "draft" {
				t.Errorf("the draft is %q after typing under the Welcome", got)
			}

			r.press(key.NameReturn)
			r.frames(3)
			if u.welcome.open {
				t.Fatal("Enter left the Welcome open")
			}
			if got := p.editor.Text(); got != "draft" || f.callsOf(api.ChatPrompt.Name) != 0 {
				t.Errorf("the Welcome's Enter reached the composer, draft %q", got)
			}
			if !r.router.Source().Focused(&p.editor) {
				t.Error("the composer did not get the keys back")
			}
		})
	}
}

func TestTypingUnderTheWelcomeNeverReachesTheAgent(t *testing.T) {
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
	underWelcome(u, r)
	r.frames(3)
	typeKey(r)
	before := u.terms.sent.Load()
	if before == 0 {
		t.Fatal("the terminal took nothing with no Welcome over it")
	}
	u.welcome.open = true
	r.frames(3)
	if typeEverywhere(r) {
		t.Error("a paste under the Welcome asked for the clipboard")
	}
	r.press(key.NameReturn)
	r.frames(3)
	if u.welcome.open {
		t.Fatal("Enter left the Welcome open")
	}
	if u.terms.sent.Load() != before {
		t.Error("the terminal sent what was typed under the Welcome")
	}
}

// A sign-in or a question opens its dialog over the Welcome: the keys are the
// dialog's. The window lays that one out after the Welcome, so it draws over it.
func TestADialogOverTheWelcomeKeepsItsKeys(t *testing.T) {
	for name, pressed := range map[string]key.Name{"Escape": key.NameEscape, "Enter": key.NameReturn} {
		t.Run(name, func(t *testing.T) {
			u, r, _ := welcomeRig(t, installedClaude)
			r.theme.Overlays, u.notifier = new(ui.OverlayCount), &notifier{}
			under := r.draw
			r.draw = func(gtx C, th *ui.Theme) {
				u.theme = th
				th.Overlays.Frame()
				under(gtx, th)
				u.layoutNotifyOptIn(gtx, th)
				th.Overlays.Settle(gtx)
			}
			r.frames(3)
			if !u.welcome.open {
				t.Fatal("the Welcome did not open")
			}
			u.notifier.asking = true
			r.frames(3)
			r.press(pressed)
			r.frames(3)
			if !u.welcome.open {
				t.Errorf("%s closed the Welcome under the dialog", name)
			}
			if _, asking := u.notifier.snapshot(); asking && pressed == key.NameEscape {
				t.Error("Escape left the dialog open")
			}
		})
	}
}
