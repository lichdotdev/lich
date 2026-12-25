package main

import (
	"slices"
	"strings"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/key"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
)

// seatAskFrames is channel c1 with Atlas and Forge, each with a seat of kind in
// view, waiting on nothing yet.
func seatAskFrames(t *testing.T, kind, view string) (*window, *frameRig, *chatBackend) {
	t.Helper()
	u, r, f := channelFrames(t)
	u.model.client = u.client
	u.model.projects = []backend.Project{{ID: "p", Path: "/wt", Sessions: []backend.Session{
		{ID: "atlas", Kind: kind, Label: "Atlas"}, {ID: "forge", Kind: kind, Label: "Forge"},
		{ID: "atlas-seat", Kind: kind, Label: "Atlas in #launch", View: view},
		{ID: "forge-seat", Kind: kind, Label: "Forge in #launch", View: view},
	}}}
	u.model.channels.set("", []api.Channel{{ID: "c1", ProjectID: "p", Name: "launch", Members: []api.ChannelMember{
		{SessionID: "atlas", Label: "Atlas", Seat: "atlas-seat"}, {SessionID: "forge", Label: "Forge", Seat: "forge-seat"},
	}}})
	u.model.chat.history("atlas-seat", nil)
	u.model.chat.history("forge-seat", nil)
	r.settle(t)
	return u, r, f
}

func seatAsks(t *testing.T, u *window, r *frameRig, seat string, it backend.ChatItem) {
	t.Helper()
	if err := u.model.applyStatus(t.Context(), statusEv(t, statusEvent{ID: seat, State: statusWaiting})); err != nil {
		t.Fatal(err)
	}
	u.model.chat.turn(api.ChatTurn{SessionID: seat, Running: true})
	u.model.chat.apply(api.ChatItemUpdate{SessionID: seat, Item: it})
	r.frames(3)
}

func command(id, run string) backend.ChatItem {
	return backend.ChatItem{ID: id, Kind: api.ItemPermission, Permission: &api.ChatPermission{
		Tool: api.ChatToolCall{Name: "Bash", Title: run},
		Options: []api.ChatPermitOption{
			{ID: "allow", Kind: api.PermitAllowOnce}, {ID: "always", Kind: api.PermitAllowAlways}, {ID: "deny", Kind: api.PermitRejectOnce},
		},
	}}
}

func runs(name string) string { return i18n.T("chat.permit.run", i18n.Args{"provider": name}) }

func (b *chatBackend) called(method string) []string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return slices.DeleteFunc(slices.Clone(b.calls), func(c string) bool { return !strings.HasPrefix(c, method+" ") })
}

func allow() string { return i18n.T("chat.permit.allowOnce") }

// cardClick clicks the box where no control of it is: the first letter of its
// head, whose bounds reach down over the controls.
func cardClick(t *testing.T, r *frameRig, head string) {
	t.Helper()
	p := r.glyph(t, head)
	r.click(t, f32.Pt(float32(p.X), float32(p.Y)))
}

// A chat seat's permission is answered in the channel, in place of the row
// that only opened it, and the box never takes the keyboard by itself: a "1"
// typed in the composer stays text.
func TestAChannelAnswersASeatsPermission(t *testing.T) {
	for _, kind := range []string{"claude", "codex", "opencode"} {
		t.Run(kind, func(t *testing.T) {
			u, r, f := seatAskFrames(t, kind, api.ViewChat)
			p := u.channels.pane("c1")
			r.router.Source().Execute(key.FocusCmd{Tag: &p.editor})
			r.frame()
			seatAsks(t, u, r, "atlas-seat", command("perm-1", "npm publish"))
			waiting := i18n.T("bots.channels.waiting", i18n.Args{"name": "Atlas"})
			if !r.shows(runs("Atlas")) || !r.shows("npm publish") || r.shows(waiting) {
				t.Fatalf("want the box in place of the row:\n%s", r.drawn())
			}
			if !r.router.Source().Focused(&p.editor) {
				t.Fatal("the box took the keyboard from the composer")
			}
			r.press("1")
			r.typed("1")
			if got := f.called(api.ChatAnswer.Name); len(got) != 0 || p.editor.Text() != "1" {
				t.Fatalf("a 1 in the composer answered %v, box %q", got, p.editor.Text())
			}
			ap := u.channels.linksOf("c1", "atlas-seat")
			if !ap.permit.away {
				t.Fatal("key caps show with the keyboard in the composer")
			}
			cardClick(t, r, runs("Atlas"))
			r.frames(2)
			if ap.permit.away {
				t.Fatal("a click on the box did not put the keyboard there")
			}
			r.press("1")
			body := f.waitCall(t, api.ChatAnswer.Name)
			if !strings.Contains(body, `"id":"atlas-seat"`) || !strings.Contains(body, `"optionId":"allow"`) {
				t.Errorf("answered %s", body)
			}
		})
	}
}

// Tab reaches the box, and a click on one of its buttons answers.
func TestAChannelBoxAnswersByButtonAndByTab(t *testing.T) {
	u, r, f := seatAskFrames(t, "claude", api.ViewChat)
	seatAsks(t, u, r, "atlas-seat", command("perm-1", "npm publish"))
	ap := u.channels.linksOf("c1", "atlas-seat")
	for range 20 {
		if !ap.permit.away {
			break
		}
		r.tab()
		r.frame()
	}
	if ap.permit.away {
		t.Fatal("Tab never reached the box")
	}
	r.press(key.NameEscape)
	if body := f.waitCall(t, api.ChatAnswer.Name); !strings.Contains(body, `"optionId":"deny"`) {
		t.Errorf("Esc answered %s", body)
	}
}

// An answer given in the bot's own chat takes the box out of the channel.
func TestAnAnswerGivenElsewhereShutsTheChannelBox(t *testing.T) {
	u, r, _ := seatAskFrames(t, "claude", api.ViewChat)
	it := command("perm-1", "npm publish")
	seatAsks(t, u, r, "atlas-seat", it)
	done := *it.Permission
	done.Chosen = "allow"
	it.Permission = &done
	u.model.chat.apply(api.ChatItemUpdate{SessionID: "atlas-seat", Item: it})
	r.frames(3)
	if r.shows(runs("Atlas")) {
		t.Fatalf("the box stayed:\n%s", r.drawn())
	}
}

// Several waiting get a tab each, in the order they asked: a later one never
// changes the one on show, and picking a tab gives the box no keys.
func TestSeveralSeatsWaitingAreTabs(t *testing.T) {
	u, r, f := seatAskFrames(t, "claude", api.ViewChat)
	seatAsks(t, u, r, "forge-seat", command("perm-1", "go test"))
	seatAsks(t, u, r, "atlas-seat", command("perm-2", "npm publish"))
	if !r.shows(runs("Forge")) || r.shows(runs("Atlas")) {
		t.Fatalf("a later ask changed the box on show:\n%s", r.drawn())
	}
	r.clickLabel(t, "Atlas")
	r.frames(2)
	if !r.shows(runs("Atlas")) || !r.shows("npm publish") {
		t.Fatalf("the tab did not show Atlas:\n%s", r.drawn())
	}
	if ap := u.channels.linksOf("c1", "atlas-seat"); !ap.permit.away {
		t.Fatal("picking a tab put the keyboard in the box")
	}
	r.press("1")
	if got := f.called(api.ChatAnswer.Name); len(got) != 0 {
		t.Fatalf("answered %v", got)
	}
	r.clickLabel(t, allow())
	if body := f.waitCall(t, api.ChatAnswer.Name); !strings.Contains(body, `"id":"atlas-seat"`) {
		t.Errorf("answered %s", body)
	}
}

// The next request of the same bot does not inherit the keyboard of the one
// just answered.
func TestTheNextRequestDoesNotInheritTheKeys(t *testing.T) {
	u, r, f := seatAskFrames(t, "claude", api.ViewChat)
	first := command("perm-1", "go vet")
	seatAsks(t, u, r, "atlas-seat", first)
	cardClick(t, r, runs("Atlas"))
	r.frames(2)
	done := *first.Permission
	done.Chosen = "allow"
	first.Permission = &done
	u.model.chat.apply(api.ChatItemUpdate{SessionID: "atlas-seat", Item: first})
	seatAsks(t, u, r, "atlas-seat", command("perm-2", "rm -rf build"))
	r.press("1")
	if got := f.called(api.ChatAnswer.Name); len(got) != 0 {
		t.Fatalf("answered %v", got)
	}
}

// A question takes its digits only once the keyboard is on its card.
func TestAChannelAnswersASeatsQuestion(t *testing.T) {
	u, r, f := seatAskFrames(t, "claude", api.ViewChat)
	seatAsks(t, u, r, "atlas-seat", backend.ChatItem{ID: "q1", Kind: api.ItemQuestion, Question: &api.ChatQuestion{Questions: []api.ChatAsk{askFruit}}})
	r.press("2")
	if got := f.called(api.ChatReply.Name); len(got) != 0 {
		t.Fatalf("replied %v", got)
	}
	cardClick(t, r, "Which fruit?")
	r.frames(2)
	r.press("2")
	wantReply(t, f, `"id":"atlas-seat"`, `"Pear"`)
}

// A plan stands in the box, the channel having no conversation to hold it.
func TestAChannelBoxShowsThePlanItAsksAbout(t *testing.T) {
	u, r, _ := seatAskFrames(t, "claude", api.ViewChat)
	seatAsks(t, u, r, "atlas-seat", backend.ChatItem{ID: "q1", Kind: api.ItemQuestion, Question: &api.ChatQuestion{
		Proposal:  &api.ChatProposal{Plan: "Ship the banner first"},
		Questions: []api.ChatAsk{{Options: []api.ChatOffer{{Label: "acceptEdits"}}}},
	}})
	// the Markdown's text is not in the semantic tree
	if _, drawn := u.channels.linksOf("c1", "atlas-seat").md["q1"]; !drawn {
		t.Error("the plan was not drawn")
	}
	if !r.shows(i18n.T("chat.proposal.ask")) {
		t.Errorf("the box lacks the ask:\n%s", r.drawn())
	}
}

// A seat in a terminal keeps the row that opens it.
func TestATerminalSeatKeepsItsRow(t *testing.T) {
	u, r, _ := seatAskFrames(t, "claude", api.ViewTerminal)
	seatAsks(t, u, r, "atlas-seat", command("perm-1", "npm publish"))
	if r.shows(runs("Atlas")) || !r.shows(i18n.T("bots.channels.waiting", i18n.Args{"name": "Atlas"})) {
		t.Fatalf("want the row alone:\n%s", r.drawn())
	}
}

// A member's card stops its seat's turn while it runs, waiting on a request
// included, and says the sessions it opened go on. A seat in a terminal has
// no Stop.
func TestAMembersCardStopsItsTurn(t *testing.T) {
	for _, tc := range []struct {
		name, view, state string
		running, stop     bool
		children          int
	}{
		{"working, one session", api.ViewChat, statusBusy, true, true, 1},
		{"working, two", api.ViewChat, statusBusy, true, true, 2},
		{"on a request, nothing else", api.ViewChat, statusWaiting, true, true, 0},
		{"turn over", api.ViewChat, statusDone, false, false, 1},
		{"terminal", api.ViewTerminal, statusBusy, true, false, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			u, r, f := railFrames(t, rigWindow)
			sessions := u.model.projects[0].Sessions
			sessions[slices.IndexFunc(sessions, func(s backend.Session) bool { return s.ID == "atlas-seat" })].View = tc.view
			sessions = slices.DeleteFunc(sessions, func(s backend.Session) bool { return s.ID == "post" })
			for i := range tc.children {
				id := "kid" + string(rune('a'+i))
				sessions = append(sessions, backend.Session{ID: id, Kind: "claude", Label: id, OriginSessionID: "atlas-seat"})
			}
			u.model.projects[0].Sessions = sessions
			for i := range tc.children {
				if err := u.model.applyStatus(t.Context(), statusEv(t, statusEvent{ID: "kid" + string(rune('a'+i)), State: statusBusy})); err != nil {
					t.Fatal(err)
				}
			}
			if err := u.model.applyStatus(t.Context(), statusEv(t, statusEvent{ID: "atlas-seat", State: tc.state})); err != nil {
				t.Fatal(err)
			}
			u.model.chat.turn(api.ChatTurn{SessionID: "atlas-seat", Running: tc.running})
			// a working member's face and step never go still
			r.queueClick(faceAt(r.size.X, 0))
			r.frames(30)
			stop := i18n.T("chat.composer.stop")
			if r.shows(stop) != tc.stop {
				t.Fatalf("Stop shown = %v, want %v:\n%s", !tc.stop, tc.stop, r.drawn())
			}
			goOn := i18n.T("bots.channels.sessionsGoOn", i18n.Args{"count": tc.children})
			if want := tc.stop && tc.children > 0; r.shows(goOn) != want {
				t.Errorf("%q shown = %v, want %v:\n%s", goOn, !want, want, r.drawn())
			}
			if !tc.stop {
				return
			}
			r.queueClick(r.at(t, stop))
			r.frame()
			if body := f.waitCall(t, api.ChatCancel.Name); !strings.Contains(body, `"id":"atlas-seat"`) {
				t.Errorf("cancelled %s", body)
			}
		})
	}
}

// Only a long plan scrolls: the question and its answers stay in view, in a
// short window too.
func TestALongPlanKeepsItsAnswersInView(t *testing.T) {
	u, r, _ := seatAskFrames(t, "claude", api.ViewChat)
	r.size.Y = 520
	seatAsks(t, u, r, "atlas-seat", backend.ChatItem{ID: "q1", Kind: api.ItemQuestion, Question: &api.ChatQuestion{
		Proposal:  &api.ChatProposal{Plan: strings.Repeat("Ship the banner first.\n\n", 60)},
		Questions: []api.ChatAsk{{Options: []api.ChatOffer{{Label: "acceptEdits"}, {Label: "default"}}}},
	}})
	for _, label := range []string{i18n.T("chat.proposal.ask"), i18n.T("chat.proposal.change")} {
		if y := r.at(t, label).Y; y < 0 || int(y) > r.size.Y {
			t.Errorf("%q is out of the window, at %v", label, y)
		}
	}
}

// The box draws a plan's modes in the window's words and answers, as the chat
// does, with their ids: the backend denies a plan answered with the words.
func TestAPlanAnsweredInAChannelSendsItsModesID(t *testing.T) {
	// head puts the keyboard on the box, as a click on its title does.
	head := func(t *testing.T, r *frameRig) {
		cardClick(t, r, i18n.T("chat.proposal.ask"))
		r.frames(2)
	}
	for _, tc := range []struct {
		name string
		give func(t *testing.T, r *frameRig)
		want string
	}{
		{"click accept edits", func(t *testing.T, r *frameRig) { r.clickLabel(t, proposalModeLabel("acceptEdits")) }, `"picked":["acceptEdits"]`},
		{"digit accept edits", func(t *testing.T, r *frameRig) { head(t, r); r.press("1") }, `"picked":["acceptEdits"]`},
		{"click approve each edit", func(t *testing.T, r *frameRig) { r.clickLabel(t, proposalModeLabel("default")) }, `"picked":["default"]`},
		{"digit approve each edit", func(t *testing.T, r *frameRig) { head(t, r); r.press("2") }, `"picked":["default"]`},
		{"keep planning with words", func(t *testing.T, r *frameRig) {
			head(t, r)
			r.press("3")
			r.typed("add a test")
			r.press(key.NameReturn)
		}, `"other":"add a test"`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			u, r, f := seatAskFrames(t, "claude", api.ViewChat)
			seatAsks(t, u, r, "atlas-seat", backend.ChatItem{ID: "q1", Kind: api.ItemQuestion, Question: &api.ChatQuestion{
				Proposal:  &api.ChatProposal{Plan: "Ship the banner first"},
				Questions: []api.ChatAsk{{Options: []api.ChatOffer{{Label: "acceptEdits"}, {Label: "default"}}}},
			}})
			tc.give(t, r)
			wantReply(t, f, `"id":"atlas-seat"`, tc.want)
		})
	}
}

// An option drawn without its recommendation mark is answered with the label
// the agent gave it.
func TestARecommendedOptionAnswersWithItsWholeLabel(t *testing.T) {
	u, r, f := seatAskFrames(t, "claude", api.ViewChat)
	seatAsks(t, u, r, "atlas-seat", backend.ChatItem{ID: "q1", Kind: api.ItemQuestion, Question: &api.ChatQuestion{Questions: []api.ChatAsk{
		{Text: "Which fruit?", Options: []api.ChatOffer{{Label: "Pear (Recommended)"}, {Label: "Apple"}}},
	}}})
	r.clickLabel(t, "Pear")
	wantReply(t, f, `"picked":["Pear (Recommended)"]`)
}

// A digit pressed as one request gives way to the next answers neither,
// whether the box or one of its buttons had the keys.
func TestADigitAsTheRequestChangesAnswersNeither(t *testing.T) {
	for _, next := range []string{"atlas-seat", "forge-seat"} {
		for _, on := range []string{"the box", "a button"} {
			t.Run(next+"/"+on, func(t *testing.T) {
				u, r, f := seatAskFrames(t, "claude", api.ViewChat)
				first := command("perm-1", "go vet")
				seatAsks(t, u, r, "atlas-seat", first)
				cardClick(t, r, runs("Atlas"))
				r.frames(2)
				if on == "a button" {
					r.tab()
					r.frames(2)
				}
				if u.channels.linksOf("c1", "atlas-seat").permit.away {
					t.Fatal("the box has no keys")
				}
				done := *first.Permission
				done.Chosen = "allow"
				first.Permission = &done
				u.model.chat.apply(api.ChatItemUpdate{SessionID: "atlas-seat", Item: first})
				u.model.chat.apply(api.ChatItemUpdate{SessionID: next, Item: command("perm-2", "rm -rf build")})
				r.router.Queue(key.Event{Name: "1", State: key.Press})
				r.frames(3)
				for range 3 {
					r.press("1")
				}
				// The answer would go on its own goroutine.
				time.Sleep(100 * time.Millisecond)
				if got := f.called(api.ChatAnswer.Name); len(got) != 0 {
					t.Fatalf("answered %v", got)
				}
			})
		}
	}
}
