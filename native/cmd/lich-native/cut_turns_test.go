package main

import (
	"encoding/json"
	"image"
	"slices"
	"strings"
	"testing"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/ui"
)

// cutWindow is a window on sessions a, b, ... of kind, each cut mid-turn.
func cutWindow(t *testing.T, kind, view string, ids ...string) (*window, *gateBackend) {
	t.Helper()
	b := newGateBackend(t)
	b.calls = make(chan string, 256)
	for _, id := range ids {
		b.state[0].Sessions = append(b.state[0].Sessions, backend.Session{ID: id, Kind: kind, View: view, ProviderSessionID: "conv-" + id, Cut: true})
	}
	for _, method := range []string{"terminal.Live", "terminal.WorkdirMissing"} {
		b.answer[method] = false
	}
	b.answer["terminal.ResumeAvailable"], b.answer["terminal.Ready"] = true, true
	u := windowOn(t.Context(), b)
	u.gate.park, u.gate.notify = func(string) {}, func(ui.Toast) {}
	return u, b
}

// sent is every call to method so far, in order.
func (b *gateBackend) sent(method string) []string {
	var calls []string
	for {
		select {
		case call := <-b.calls:
			if args, ok := strings.CutPrefix(call, method+" "); ok {
				calls = append(calls, args)
			}
		default:
			return calls
		}
	}
}

func continued(t *testing.T, calls []string) []string {
	t.Helper()
	var ids []string
	for _, call := range calls {
		var args []api.RequestOptions
		if err := json.Unmarshal([]byte(call), &args); err != nil {
			t.Fatal(err)
		}
		req := args[0]
		if req.Topic != api.RequestResume {
			t.Errorf("asked for %q, want a continuation", req.Topic)
		}
		ids = append(ids, req.SessionID)
	}
	return ids
}

// Continue reaches a session of every provider, drawn as a chat or not, with
// nobody asked whether to resume.
func TestContinueReachesEveryProvider(t *testing.T) {
	for _, kind := range resumableKinds {
		for _, view := range []string{api.ViewChat, api.ViewTerminal} {
			t.Run(kind+"/"+view, func(t *testing.T) {
				u, b := cutWindow(t, kind, view, "a")
				u.continueTurn("a")
				if got := continued(t, b.sent("relay.Request")); !slices.Equal(got, []string{"a"}) {
					t.Errorf("asked %v, want a", got)
				}
				if u.gate.prompt() != nil {
					t.Error("the resume prompt came up over a Continue")
				}
			})
		}
	}
}

func TestContinueResumesTheConversationTheTurnWasIn(t *testing.T) {
	u, b := cutWindow(t, "claude", api.ViewTerminal, "a")
	u.gate.asking = &u.model.projects[0].Sessions[0]
	u.continueTurn("a")
	starts := b.sent("terminal.Start")
	if len(starts) != 1 || !strings.Contains(starts[0], `"conv-a"`) {
		t.Errorf("started %v, want one spawn resuming conv-a", starts)
	}
	if u.gate.prompt() != nil {
		t.Error("the prompt the person answered by continuing is still up")
	}
}

func TestNothingIsSentWhereThereIsNothingToContinue(t *testing.T) {
	for name, set := range map[string]func(*window, *gateBackend){
		"the conversation is gone": func(_ *window, b *gateBackend) { b.setAnswer("terminal.ResumeAvailable", false) },
		"the checkout is gone":     func(_ *window, b *gateBackend) { b.setAnswer("terminal.WorkdirMissing", true) },
		"the mark came down":       func(u *window, _ *gateBackend) { u.model.cutEvent(api.SessionCut{ID: "a"}) },
	} {
		t.Run(name, func(t *testing.T) {
			u, b := cutWindow(t, "claude", api.ViewTerminal, "a")
			set(u, b)
			u.continueTurn("a")
			if got := b.sent("relay.Request"); len(got) != 0 {
				t.Errorf("sent %v", got)
			}
		})
	}
}

func TestContinueAllGoesInOrderPastOneThatFails(t *testing.T) {
	u, b := cutWindow(t, "claude", api.ViewChat, "a", "b", "c")
	b.failing.Store("relay.Request", true)
	u.model.listCut()
	u.continueTurns(u.model.stillCut())
	if got := continued(t, b.sent("relay.Request")); !slices.Equal(got, []string{"a", "b", "c"}) {
		t.Errorf("asked %v, want a, b and c in order", got)
	}
}

func TestTheCutNoticeGoesWithTheLastMark(t *testing.T) {
	u, _ := cutWindow(t, "claude", api.ViewChat, "a", "b")
	u.model.dismissToast = u.toaster.Dismiss
	u.model.listCut()
	u.toaster.Show(cutToast([]string{"a", "b"}, func() {}, nil))
	u.model.cutEvent(api.SessionCut{ID: "a"})
	if !u.toaster.Live(cutToastID) {
		t.Error("the notice left with a session still cut")
	}
	u.model.cutEvent(api.SessionCut{ID: "b"})
	if u.toaster.Live(cutToastID) {
		t.Error("the notice stayed with no session cut")
	}
}

func TestTheCutNotice(t *testing.T) {
	quit, crash := cutToast([]string{"Docs"}, func() {}, nil), cutToast([]string{"Docs", "Queue", "Hover", "Review"}, func() {}, func() {})
	if quit.Title != "1 session stopped mid-turn" || quit.Description != "Docs" || quit.Action.Label != "Continue" || quit.Secondary != nil {
		t.Errorf("after a quit: %q, %q, %q", quit.Title, quit.Description, quit.Action.Label)
	}
	if crash.Title != "4 sessions stopped mid-turn" || crash.Description != "Docs, Queue and 2 more" || crash.Action.Label != "Continue all" || crash.Secondary == nil {
		t.Errorf("after a crash: %q, %q, %q, want the log offered too", crash.Title, crash.Description, crash.Action.Label)
	}
}

func TestOnlyACutCardOffersContinue(t *testing.T) {
	var act sidebarAction
	sv := &sessionView{ID: "s1", Kind: "claude"}
	if got := continueTurnEntries(sv, &act); len(got) != 0 {
		t.Errorf("a session with nothing cut offers %v", labels(got))
	}
	sv.Cut = true
	entry(t, continueTurnEntries(sv, &act), "Continue").OnClick()
	if act.resume != "s1" {
		t.Errorf("Continue picked %q", act.resume)
	}
}

// What a session does now comes before the mark of the turn it lost, and the
// mark before the pin.
func TestTheCornerMarksACutTurn(t *testing.T) {
	drawn := func(sv sessionView) string {
		s := newSidebar(&ui.Root{})
		r := newFrameRig(image.Pt(32, 32), func(gtx C, th *ui.Theme) { s.cardSlot(gtx, th, &sv, nil, false) })
		out, _ := r.frame()
		return out
	}
	card := func(cut, pinned bool, status string) sessionView {
		return sessionView{ID: "a", Cut: cut, Pinned: pinned, status: status, unread: status == statusDone}
	}
	mark := drawn(card(true, false, ""))
	if mark == drawn(card(false, false, "")) {
		t.Error("a cut turn draws nothing in the corner")
	}
	if drawn(card(true, true, "")) != mark || drawn(card(false, true, "")) == mark {
		t.Error("the pin draws over the mark of a cut turn")
	}
	for _, status := range []string{statusBusy, statusWaiting, statusDone} {
		if drawn(card(true, false, status)) != drawn(card(false, false, status)) {
			t.Errorf("the mark of a cut turn draws over %q", status)
		}
	}
}

// Continue all speaks for the sessions the notice named, and the notice lasts
// as long as they do: a session of a server attached later, and one cut since,
// neither go on with that click nor hold the notice up.
func TestTheCutNoticeSpeaksForTheSessionsItNamed(t *testing.T) {
	u, b := cutWindow(t, "claude", api.ViewChat, "a", "b", "later")
	u.model.dismissToast = u.toaster.Dismiss
	u.model.projects[0].Sessions[2].Cut = false
	far := backend.Key("box", "far")
	u.model.projects = append(u.model.projects, backend.Project{ID: backend.Key("box", "p"), Sessions: []backend.Session{{ID: far, Kind: "claude", Cut: true}}})
	if names := u.model.listCut(); len(names) != 2 {
		t.Fatalf("the notice names %v, want this computer's two", names)
	}
	u.toaster.Show(cutToast([]string{"a", "b"}, func() {}, nil))
	u.model.cutEvent(api.SessionCut{ID: "later", Cut: true})
	u.model.cutEvent(api.SessionCut{ID: "a"})

	u.continueTurns(u.model.stillCut())
	if got := continued(t, b.sent("relay.Request")); !slices.Equal(got, []string{"b"}) {
		t.Errorf("Continue all reached %v, want b, the one named and still cut", got)
	}
	if !u.toaster.Live(cutToastID) {
		t.Error("the notice left with b still cut")
	}
	u.model.closeSession("b")
	if u.toaster.Live(cutToastID) {
		t.Error("the notice stayed for sessions it never named")
	}
}

// A chat whose conversation or checkout is gone comes up on screen, as a
// terminal does: opening it behind the click would drop the mark unseen.
func TestContinueOpensASessionWithNothingToContinue(t *testing.T) {
	for _, view := range []string{api.ViewChat, api.ViewTerminal} {
		for method, gone := range map[string]bool{"terminal.ResumeAvailable": false, "terminal.WorkdirMissing": true} {
			t.Run(view+"/"+method, func(t *testing.T) {
				u, b := cutWindow(t, "claude", view, "a", "b")
				b.setAnswer(method, gone)
				u.continueTurn("b")
				if got := b.sent("relay.Request"); len(got) != 0 {
					t.Errorf("sent %v", got)
				}
				if p, _ := u.model.project(); p.ID != "p" || u.model.active != "b" {
					t.Errorf("on screen: %q, want b", u.model.active)
				}
			})
		}
	}
}
