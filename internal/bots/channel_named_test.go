package bots

import (
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/lichdotdev/lich/api"
)

// namedRig is a channel of members in that order, First the first of them,
// triaged by a.
func namedRig(t *testing.T, kind string, a Asker, members ...string) (*rig, api.Channel) {
	t.Helper()
	r := newChannelRigOf(t, kind, members...)
	r.SetAsker(a)
	c, err := r.SaveChannel(t.Context(), api.SaveChannelOptions{ProjectID: "p1", Name: "launch", First: members[0], Members: members})
	if err != nil {
		t.Fatal(err)
	}
	return r, c
}

// heldAsker has a answer only once release is called, which the test's end does
// too: the rig waits for every triage.
func heldAsker(t *testing.T, a *fakeAsker) (release func()) {
	t.Helper()
	a.hold = make(chan struct{})
	release = sync.OnceFunc(func() { close(a.hold) })
	t.Cleanup(release)
	return release
}

func (r *rig) wokeAsTask(t *testing.T, c api.Channel, member, want string) string {
	t.Helper()
	seat := r.wokeWith(t, c, member, want)
	if sent := r.f.sent(seat); !strings.Contains(sent[len(sent)-1], `topic="channel-task"`) {
		t.Fatalf("%s was not told to answer:\n%s", member, sent[len(sent)-1])
	}
	return seat
}

// triaged waits until every triage of c has answered and started its round.
func (r *rig) triaged(t *testing.T, c api.Channel) {
	t.Helper()
	eventually(t, "the triages done", func() bool {
		r.mu.Lock()
		defer r.mu.Unlock()
		_, running := r.triages[c.ID]
		return !running
	})
}

// Two members the person names start together, while the triage of the rest
// still runs, and the rest go round one at a time once both ended.
func TestNamedMembersStartTogether(t *testing.T) {
	for _, kind := range providerKinds() {
		t.Run(kind, func(t *testing.T) {
			a := &fakeAsker{reply: "@ada\n@hopper"}
			r, c := namedRig(t, kind, a, "ada", "linus", "grace", "hopper")
			release := heldAsker(t, a)
			r.post(t, c, "@linus @grace is it ready?")
			linus := r.wokeAsTask(t, c, "linus", "is it ready?")
			grace := r.wokeAsTask(t, c, "grace", "is it ready?")
			release()
			r.triaged(t, c)
			r.turn(linus, "", stateDone)
			if r.inFlight(c, "ada") {
				t.Fatal("ada, not named, was woken before grace's turn ended")
			}
			r.turn(grace, "", stateDone)
			ada := r.wokeWith(t, c, "ada", "is it ready?")
			if r.inFlight(c, "hopper") {
				t.Fatal("hopper was woken during ada's turn")
			}
			r.turn(ada, "", stateDone)
			r.wokeWith(t, c, "hopper", "is it ready?")
		})
	}
}

// A third named member takes the first slot freed, ahead of an unnamed one
// held before it.
func TestThirdNamedMemberTakesTheNextSlot(t *testing.T) {
	for _, kind := range providerKinds() {
		t.Run(kind, func(t *testing.T) {
			r, c := namedRig(t, kind, nil, "ada", "linus", "grace", "hopper")
			r.post(t, c, "status?")
			ada := r.wokeWith(t, c, "ada", "status?")
			r.Observe(ada, stateBusy)
			r.say(t, ada, "@grace @hopper #m2")
			grace := r.wokeWith(t, c, "grace", "#m2")
			r.Observe(grace, stateBusy)
			eventually(t, "hopper held", func() bool { return r.holds(c, "hopper") })
			r.Observe(ada, stateDone)
			hopper := r.wokeWith(t, c, "hopper", "#m2")
			eventually(t, "linus, next in the round, held", func() bool { return r.holds(c, "linus") })
			r.post(t, c, "@ada ship it")
			r.turn(hopper, "", stateDone)
			r.wokeAsTask(t, c, "ada", "ship it")
			if r.woken(t, c, "linus") != 0 {
				t.Fatal("linus, not named, took the slot before ada")
			}
		})
	}
}

// The triage's reply is read as a list of labels, with @ or without; anything
// else in it wakes everyone.
func TestTriageReadsAPlainListOfLabels(t *testing.T) {
	c := api.Channel{Members: []api.ChannelMember{
		{SessionID: "1", Label: "Josias"}, {SessionID: "2", Label: "Da Vinci"}, {SessionID: "3", Label: "Bots"}, {SessionID: "4", Label: "Bots Engineer"},
	}}
	for reply, want := range map[string]string{
		"Josias\n":               "1",
		"josias, Da Vinci":       "12",
		"- @Josias\n- Da Vinci.": "12",
		"Bots Engineer":          "4",
		"`Bots`, Bots Engineer":  "34",
		"Josias、Da Vinci":        "12",
		"":                       "",
		"Josias2":                "",
		"Josias owns it":         "",
		"Josias\n\nHe owns it":   "",
		"@Josias because":        "",
		"I think so":             "",
	} {
		named, ok := listed(c, reply)
		got := ""
		for _, m := range c.Members {
			if named[m.SessionID] {
				got += m.SessionID
			}
		}
		if got != want || ok != (want != "") {
			t.Errorf("%q names %q (%v), want %q", reply, got, ok, want)
		}
	}
}

// First keeps a request it posts over while the message waits on its triage.
func TestAPostDuringTheTriageLosesNoRequest(t *testing.T) {
	for _, kind := range providerKinds() {
		for _, text := range []string{"is it ready?", "@ada is it ready?"} {
			t.Run(kind+"/"+text, func(t *testing.T) {
				a := &fakeAsker{reply: triageNone}
				r, c := namedRig(t, kind, a, "ada", "linus")
				release := heldAsker(t, a)
				ada := r.seatOf(t, c, "ada")
				r.say(t, r.seatOf(t, c, "linus"), "@ada start")
				r.wokeWith(t, c, "ada", "start")
				r.Observe(ada, stateBusy)
				r.post(t, c, text)
				eventually(t, "the triage running", func() bool {
					a.mu.Lock()
					defer a.mu.Unlock()
					return a.running == 1
				})
				r.say(t, ada, "started")
				release()
				r.triaged(t, c)
				r.Observe(ada, stateDone)
				r.wokeAsTask(t, c, "ada", "is it ready?")
			})
		}
	}
}

// A named member's own chat reading or posting in the channel while its seat
// opens, or while its wake is held, leaves the request to the seat.
func TestTheMembersOwnChatLeavesTheRequestToItsSeat(t *testing.T) {
	during := map[string]func(t *testing.T, r *rig){
		"posts": func(t *testing.T, r *rig) { r.say(t, "ada", "hello from my chat") },
		"reads": func(t *testing.T, r *rig) {
			if msgs, err := r.Read(t.Context(), api.ChannelReadOptions{From: "ada", Channel: "launch"}); err != nil || len(msgs) == 0 {
				t.Errorf("read %v (%v), want the request", msgs, err)
			}
		},
	}
	for _, kind := range providerKinds() {
		for name, act := range during {
			t.Run(kind+"/seat opening/"+name, func(t *testing.T) {
				r, c := namedRig(t, kind, &fakeAsker{reply: triageNone}, "ada", "linus")
				r.sp.opening = func() { act(t, r) }
				r.post(t, c, "@ada ship it")
				r.wokeAsTask(t, c, "ada", "ship it")
			})
			t.Run(kind+"/wake held/"+name, func(t *testing.T) {
				r, c := namedRig(t, kind, &fakeAsker{reply: triageNone}, "ada", "linus")
				r.post(t, c, "@ada ship it")
				ada := r.wokeWith(t, c, "ada", "ship it")
				r.Observe(ada, stateBusy)
				r.post(t, c, "@ada and tag it")
				act(t, r)
				r.Observe(ada, stateDone)
				r.wokeAsTask(t, c, "ada", "and tag it")
			})
		}
	}
}

// A member one message's triage picked still gets its turn when the next
// message's triage picks nobody before the round reached it.
func TestNextMessageKeepsThePickedMembers(t *testing.T) {
	for _, kind := range providerKinds() {
		// The names leave the message out: the test's folder is named after them,
		// and the seat's first wake carries its path.
		for name, next := range map[string]string{"naming nobody": "#m2", "naming ada": "@ada #m2"} {
			t.Run(kind+"/"+name, func(t *testing.T) {
				r, c := namedRig(t, kind, &fakeAsker{replies: []string{"@linus"}, reply: triageNone}, "ada", "linus", "grace")
				r.post(t, c, "why does the login fail?")
				ada := r.wokeWith(t, c, "ada", "login fail")
				r.Observe(ada, stateBusy)
				r.triaged(t, c)
				r.post(t, c, next)
				r.triaged(t, c)
				r.Observe(ada, stateDone)
				r.turn(r.wokeAsTask(t, c, "ada", "#m2"), "", stateDone)
				r.wokeWith(t, c, "linus", "login fail")
			})
		}
	}
}

// A bot added while a triage runs is in the triage of the next message.
func TestABotAddedDuringATriageIsInTheNext(t *testing.T) {
	a := &fakeAsker{replies: []string{triageNone}, reply: "@hopper"}
	r := newChannelRig(t, "ada", "linus", "hopper")
	r.SetAsker(a)
	release := heldAsker(t, a)
	c, err := r.SaveChannel(t.Context(), api.SaveChannelOptions{ProjectID: "p1", Name: "launch", First: "ada", Members: []string{"ada", "linus"}})
	if err != nil {
		t.Fatal(err)
	}
	r.post(t, c, "first")
	if _, err := r.SaveChannel(t.Context(), api.SaveChannelOptions{ID: c.ID, ProjectID: "p1", Name: "launch", First: "ada", Members: []string{"ada", "linus", "hopper"}}); err != nil {
		t.Fatal(err)
	}
	r.post(t, c, "second")
	release()
	r.triaged(t, c)
	a.mu.Lock()
	defer a.mu.Unlock()
	if len(a.prompts) != 2 || !strings.Contains(a.prompts[1], "@hopper") {
		t.Fatalf("hopper is not in the second triage:\n%s", strings.Join(a.prompts, "\n---\n"))
	}
}

// A named member that leaves mid-turn holds nobody back.
func TestANamedMemberThatLeftFreesTheRound(t *testing.T) {
	for _, kind := range providerKinds() {
		t.Run(kind, func(t *testing.T) {
			r, c := namedRig(t, kind, &fakeAsker{reply: "linus"}, "ada", "linus", "grace")
			r.post(t, c, "@grace ship it")
			grace := r.wokeAsTask(t, c, "grace", "ship it")
			r.Observe(grace, stateBusy)
			r.triaged(t, c)
			if _, err := r.SaveChannel(t.Context(), api.SaveChannelOptions{ID: c.ID, ProjectID: "p1", Name: "launch", First: "ada", Members: []string{"ada", "linus"}}); err != nil {
				t.Fatal(err)
			}
			if closed := r.sp.list(func(sp *seats) []string { return sp.closed }); !slices.Contains(closed, grace) {
				t.Fatalf("closed %v, want grace's seat", closed)
			}
			r.ObserveEvent(api.TerminalExitEvents.Of(grace).Name, api.SessionExit{})
			r.wokeWith(t, c, "linus", "ship it")
		})
	}
}
