package bots

import (
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/lichdotdev/lich/api"
)

func channelRig(t *testing.T, first string) (*rig, api.Channel) {
	t.Helper()
	r := newChannelRig(t, "ada", "linus", "grace")
	c, err := r.SaveChannel(t.Context(), api.SaveChannelOptions{ProjectID: "p1", Name: "#launch", First: first, Members: []string{"ada", "linus", "grace"}})
	if err != nil {
		t.Fatal(err)
	}
	return r, c
}

// seat is the session member talks in c from, once it has one.
func (r *rig) seat(t *testing.T, c api.Channel, member string) string {
	t.Helper()
	seat := ""
	eventually(t, member+" seated", func() bool {
		got, err := r.channel(c.ID)
		if err != nil {
			return false
		}
		for _, m := range got.Members {
			if m.SessionID == member {
				seat = m.Seat
			}
		}
		return seat != ""
	})
	return seat
}

// wokeWith waits for member's seat in c to be handed want, and returns the seat.
func (r *rig) wokeWith(t *testing.T, c api.Channel, member, want string) string {
	t.Helper()
	seat := r.seat(t, c, member)
	eventually(t, member+" woken with "+want, func() bool {
		sent := r.f.sent(seat)
		return len(sent) > 0 && strings.Contains(sent[len(sent)-1], want)
	})
	return seat
}

// settle ends, without a word, the turn of every member woken or held in c
// but keep, until none is left: the members a test is not about stay quiet. A
// wake not sent yet has no turn to end, and ending it would leave its message
// to land after settle returned.
func (r *rig) settle(t *testing.T, c api.Channel, keep ...string) {
	t.Helper()
	eventually(t, "the other members settled", func() bool {
		r.mu.Lock()
		var seats []string
		left := 0
		for _, w := range r.wakes {
			if w.channelID == c.ID && !slices.Contains(keep, w.member) {
				left++
				if w.sent {
					seats = append(seats, w.seat)
				}
			}
		}
		for _, w := range r.queued[c.ID] {
			if !slices.Contains(keep, w.member) {
				left++
			}
		}
		r.mu.Unlock()
		for _, seat := range seats {
			r.turn(seat, "", stateDone)
		}
		return left == 0
	})
}

func (r *rig) thread(t *testing.T, c api.Channel) []api.ChannelMessage {
	t.Helper()
	msgs, err := r.Messages(t.Context(), api.ChannelMessagesOptions{ID: c.ID})
	if err != nil {
		t.Fatal(err)
	}
	return msgs
}

func (r *rig) post(t *testing.T, c api.Channel, text string) {
	t.Helper()
	if _, err := r.Post(t.Context(), api.ChannelPostOptions{ID: c.ID, Text: text}); err != nil {
		t.Fatal(err)
	}
}

// A wake goes to the member's seat for the channel, never to the member's own
// session, which stays the person's conversation; the seat is opened once,
// named after the member and the channel, and told where the files are.
func TestWakeGoesToTheMembersSeat(t *testing.T) {
	r, c := channelRig(t, "ada")
	own := len(r.f.sent("ada"))
	r.post(t, c, "the login test fails on Safari")
	seat := r.wokeWith(t, c, "ada", "Safari")
	text := r.f.sent(seat)[0]
	for _, want := range []string{"INSTRUCTIONS.md", "MEMORY.md", "CHANNEL-launch.md", "the person: the login test fails"} {
		if !strings.Contains(text, want) {
			t.Errorf("wake lacks %q:\n%s", want, text)
		}
	}
	if len(r.f.sent("ada")) != own {
		t.Fatal("the member's own session was woken")
	}
	if label := r.db.SessionLabel(seat); label != "ada #launch" {
		t.Fatalf("seat label %q", label)
	}
	if _, err := os.Stat(r.channelFile("ada", "launch")); err != nil {
		t.Fatalf("channel memory not written: %v", err)
	}
	r.turn(seat, "", stateDone)
	r.settle(t, c)
	r.post(t, c, "and on Firefox?")
	r.wokeWith(t, c, "ada", "Firefox")
	r.settle(t, c)
	opened := r.sp.list(func(sp *seats) []string { return sp.opened })
	want := []string{r.seat(t, c, "ada"), r.seat(t, c, "linus"), r.seat(t, c, "grace")}
	slices.Sort(opened)
	slices.Sort(want)
	if !slices.Equal(opened, want) {
		t.Fatalf("opened %v, want one seat per member, reused", opened)
	}
}

// The person's message wakes every other member, in turn; the ones it
// addresses (named with @, or First when it names nobody) are told to answer,
// the rest may stay quiet. A bot's post wakes only the members it names, at
// once: the rest read it with their next wake. Contract change: the person's
// message used to wake every member at once.
func TestPersonWakesEveryMemberBotOnlyWhoItNames(t *testing.T) {
	r, c := channelRig(t, "ada")
	r.post(t, c, "status?")
	ada := r.wokeWith(t, c, "ada", "status?")
	if !strings.Contains(r.f.sent(ada)[0], `topic="channel-task"`) {
		t.Fatalf("First was not told to answer:\n%s", r.f.sent(ada)[0])
	}
	r.say(t, ada, "looking into it")
	r.say(t, ada, "fixed, @linus can you review?")
	linus := r.wokeWith(t, c, "linus", "@linus can you review?")
	if !strings.Contains(r.f.sent(linus)[0], `topic="channel-task"`) {
		t.Fatalf("linus, named, was not told to answer:\n%v", r.f.sent(linus))
	}
	// post wakes synchronously: a wake it started is in the map by now.
	if n := r.woken(t, c, "grace"); n != 0 {
		t.Fatalf("grace, not named, got %d wakes from ada's posts", n)
	}
	if len(r.f.sent(ada)) != 1 {
		t.Fatal("ada was woken by its own post")
	}
	th := r.thread(t, c)
	if th[1].Author != "ada" || th[1].AuthorLabel != "ada" {
		t.Fatalf("a seat's post = %+v, want it authored by its member", th[1])
	}
	r.turn(ada, "", stateDone)
	r.turn(linus, "", stateDone)
	text := r.f.sent(r.wokeWith(t, c, "grace", "can you review?"))[0]
	if !strings.Contains(text, `topic="channel"`) || !strings.Contains(text, api.QuietMarker) || !strings.Contains(text, "looking into it") {
		t.Fatalf("grace's wake lacks ada's posts or the leave to stay quiet:\n%s", text)
	}
}

// A label is matched whole after @, the longest one first: "@Bots Engineer"
// names Bots Engineer, never a member labelled Bots, and "@adam" names no ada.
func TestMentionMatchesTheLongestLabel(t *testing.T) {
	c := api.Channel{Members: []api.ChannelMember{
		{SessionID: "b", Label: "Bots"}, {SessionID: "be", Label: "Bots Engineer"}, {SessionID: "a", Label: "ada"}, {SessionID: "d", Label: "O DESENHISTA"},
	}}
	for text, want := range map[string][]string{
		"@Bots Engineer please look":  {"be"},
		"@bots, then @bots engineer.": {"b", "be"},
		"ping @adam":                  nil,
		"@ada and @o desenhista":      {"a", "d"},
		"nobody named here":           nil,
	} {
		all, _ := wakeTargets(c, api.ChannelMessage{Author: "x", Kind: api.MessagePost, Text: text})
		slices.Sort(all)
		if !slices.Equal(all, want) {
			t.Errorf("%q woke %v, want %v", text, all, want)
		}
	}
	if all, _ := wakeTargets(c, api.ChannelMessage{Author: "x", Kind: api.MessageWorked, Text: "@ada"}); all != nil {
		t.Errorf("a worked line woke %v", all)
	}
}

// A member in its turn gets what the channel says meanwhile in one wake after
// it, never a second turn at once: one conversation per bot and channel.
func TestBusyMemberGetsOneWakeAfterItsTurn(t *testing.T) {
	r, c := channelRig(t, "ada")
	r.post(t, c, "@ada first")
	ada := r.wokeWith(t, c, "ada", "first")
	r.Observe(ada, stateBusy)
	r.settle(t, c, "ada")
	r.post(t, c, "@ada second")
	r.post(t, c, "@ada third")
	r.settle(t, c, "ada")
	if n := len(r.f.sent(ada)); n != 1 {
		t.Fatalf("ada got %d wakes during its turn, want none", n-1)
	}
	r.Observe(ada, stateDone)
	r.wokeWith(t, c, "ada", "@ada third")
	time.Sleep(20 * time.Millisecond)
	sent := r.f.sent(ada)
	if len(sent) != 2 || !strings.Contains(sent[1], "second") {
		t.Fatalf("ada got %d wakes, want one carrying both:\n%v", len(sent), sent)
	}
}

func TestHandoffWakesTheMemberWithTheTask(t *testing.T) {
	r, c := channelRig(t, "")
	if _, err := r.Handoff(t.Context(), api.ChannelHandoffOptions{From: "ada", Channel: "#launch", To: "@linus", Task: "fix the Safari login"}); err != nil {
		t.Fatal(err)
	}
	r.wokeWith(t, c, "linus", `topic="channel-task"`)
	// Contract change: the handoff used to wake every member; it wakes its target alone.
	if opened := r.sp.list(func(sp *seats) []string { return sp.opened }); len(opened) != 1 {
		t.Fatal("the handoff woke a member it did not go to")
	}
	th := r.thread(t, c)
	if len(th) != 1 || th[0].Kind != api.MessageHandoff || th[0].To != "linus" || th[0].AuthorLabel != "ada" {
		t.Fatalf("thread = %+v, want the handoff line", th)
	}
	if _, err := r.Handoff(t.Context(), api.ChannelHandoffOptions{From: "ada", Channel: "launch", To: "nobody", Task: "x"}); err == nil {
		t.Fatal("handed a task to a non-member")
	}
}

// A handoff's text opens with its target's @, once: the thread draws the
// handoff as that text alone.
func TestHandoffTextNamesItsTarget(t *testing.T) {
	for task, want := range map[string]string{
		"fix the Safari login":        "@linus fix the Safari login",
		"@linus fix the Safari login": "@linus fix the Safari login",
		"@Linus fix the Safari login": "@Linus fix the Safari login",
	} {
		r, c := channelRig(t, "")
		if _, err := r.Handoff(t.Context(), api.ChannelHandoffOptions{From: "ada", Channel: "launch", To: "linus", Task: task}); err != nil {
			t.Fatal(err)
		}
		if th := r.thread(t, c); len(th) != 1 || th[0].Text != want {
			t.Errorf("handing %q stored %+v, want %q", task, th, want)
		}
	}
}

// A seat's turn leaves how long it worked and, when it posted nothing, its
// final message, both as its member's; the final message wakes the members it
// names as any post of a bot does.
func TestSeatTurnLeavesWorkedAndItsFinalMessage(t *testing.T) {
	r, c := channelRig(t, "ada")
	r.post(t, c, "@ada status?")
	seat := r.wokeWith(t, c, "ada", "status?")
	r.Observe(seat, stateBusy)
	r.now = r.now.Add(3 * time.Minute)
	r.f.mu.Lock()
	r.f.final[seat] = "All green, @linus please tag it."
	r.f.mu.Unlock()
	r.Observe(seat, stateDone)
	th := r.thread(t, c)
	if len(th) != 3 || th[1].Kind != api.MessageWorked || th[1].Seconds != 180 || th[2].Author != "ada" {
		t.Fatalf("thread = %+v, want 3m worked, then ada's final message", th)
	}
	if list, _ := r.ChannelList(t.Context(), api.None{}); list[0].Unread != 1 {
		t.Fatalf("unread = %d, want the worked line left out", list[0].Unread)
	}
	r.wokeWith(t, c, "linus", "please tag it")
}

// A turn that ends quiet posts nothing for its member, not even how long it
// worked: staying silent is how a member passes on a message not for it.
func TestQuietTurnPostsNothing(t *testing.T) {
	r, c := channelRig(t, "ada")
	r.post(t, c, "@ada status?")
	seat := r.wokeWith(t, c, "ada", "status?")
	r.turn(seat, "Not for me.\n"+api.QuietMarker, stateDone)
	if th := r.thread(t, c); len(th) != 1 {
		t.Fatalf("thread = %+v, want the person's message alone", th)
	}
}

// Contract change: the person's message wakes members in turn, so a bot's
// post naming three is what fills the channel's slots.
func TestChannelHoldsTheThirdWorker(t *testing.T) {
	r := newChannelRig(t, "ada", "linus", "grace", "hopper")
	if _, err := r.SaveChannel(t.Context(), api.SaveChannelOptions{ProjectID: "p1", Name: "launch", Members: []string{"ada", "linus", "grace", "hopper"}}); err != nil {
		t.Fatal(err)
	}
	r.say(t, "ada", "@linus @grace @hopper go")
	eventually(t, "two woken", func() bool {
		return len(r.sp.list(func(sp *seats) []string { return sp.opened })) == channelParallel
	})
	opened := r.sp.list(func(sp *seats) []string { return sp.opened })
	eventually(t, "first seat woken", func() bool { return len(r.f.sent(opened[0])) == 1 })
	r.turn(opened[0], "done", stateDone)
	eventually(t, "the third woken", func() bool {
		return len(r.sp.list(func(sp *seats) []string { return sp.opened })) == 3
	})
}

// Agents' messages for one request of the person stop waking anyone past
// maxAgentPosts, and the thread says so once.
func TestAgentPostsStopPerRequest(t *testing.T) {
	r, c := channelRig(t, "ada")
	r.post(t, c, "ship it")
	seat := r.wokeWith(t, c, "ada", "ship it")
	send := func(i int) {
		t.Helper()
		if _, err := r.Send(t.Context(), api.ChannelSendOptions{From: seat, Channel: "launch", Text: "@linus @grace round " + strconv.Itoa(i)}); err != nil {
			t.Fatal(err)
		}
	}
	for i := range maxAgentPosts {
		send(i)
	}
	r.settle(t, c, "ada")
	sent := map[string]int{}
	for _, member := range []string{"linus", "grace"} {
		sent[member] = len(r.f.sent(r.seat(t, c, member)))
	}
	for i := maxAgentPosts; i < maxAgentPosts+3; i++ {
		send(i)
	}
	// post wakes synchronously: a wake it started is in the map by now.
	for member, before := range sent {
		if n := len(r.f.sent(r.seat(t, c, member))); n != before {
			t.Errorf("%s got %d wakes past the cap, want none", member, n-before)
		}
	}
	r.mu.Lock()
	held, working := len(r.queued[c.ID]), len(r.wakes)
	r.mu.Unlock()
	if held != 0 || working != 1 {
		t.Errorf("%d held and %d working past the cap, want ada's turn alone", held, working)
	}
	if n := r.paused(t, c); n != 1 {
		t.Fatalf("%d paused lines, want one", n)
	}
}

// A seat speaks in its own channel only.
func TestSeatSpeaksInItsChannelOnly(t *testing.T) {
	r, c := channelRig(t, "ada")
	if _, err := r.SaveChannel(t.Context(), api.SaveChannelOptions{ProjectID: "p1", Name: "triage", Members: []string{"ada"}}); err != nil {
		t.Fatal(err)
	}
	r.post(t, c, "hi")
	seat := r.wokeWith(t, c, "ada", "hi")
	own, err := r.Own(t.Context(), api.FromOptions{From: seat})
	if err != nil || len(own) != 1 || own[0].Name != "launch" {
		t.Fatalf("own = %+v %v, want #launch alone", own, err)
	}
	if mine, _ := r.Own(t.Context(), api.FromOptions{From: "ada"}); len(mine) != 2 {
		t.Fatalf("the member's own session sees %d channels, want both", len(mine))
	}
}

// An idle seat's process stops after seatIdle, and the next wake restarts it.
func TestIdleSeatStopsAndRestarts(t *testing.T) {
	r, c := channelRig(t, "ada")
	r.post(t, c, "hi")
	seat := r.wokeWith(t, c, "ada", "hi")
	r.turn(seat, "", stateDone)
	r.settle(t, c)
	r.advance(seatIdle - time.Minute)
	if len(r.f.stopped) != 0 {
		t.Fatal("stopped before seatIdle")
	}
	r.advance(time.Minute)
	all := []string{seat, r.seat(t, c, "linus"), r.seat(t, c, "grace")}
	slices.Sort(all)
	stopped := slices.Clone(r.f.stopped)
	slices.Sort(stopped)
	if !slices.Equal(stopped, all) {
		t.Fatalf("stopped %v, want every member's seat once", r.f.stopped)
	}
	r.post(t, c, "again")
	r.wokeWith(t, c, "ada", "again")
	r.settle(t, c)
	restarted := r.sp.list(func(sp *seats) []string { return sp.restarted })
	slices.Sort(restarted)
	if !slices.Equal(restarted, all) {
		t.Fatalf("restarted %v, want every member's seat restarted once", restarted)
	}
}

// An idle seat awaiting the outcome of an errand it sent keeps its process
// past seatIdle: the outcome is typed at its prompt, and a stopped seat would
// hear it only when the channel next woke it. Once nothing is out it stops.
func TestIdleSeatAwaitingItsWorkerStaysUp(t *testing.T) {
	for _, kind := range providerKinds() {
		t.Run(kind, func(t *testing.T) {
			r := newChannelRigOf(t, kind, "ada")
			c, err := r.SaveChannel(t.Context(), api.SaveChannelOptions{ProjectID: "p1", Name: "launch", First: "ada", Members: []string{"ada"}})
			if err != nil {
				t.Fatal(err)
			}
			r.post(t, c, "ship it")
			seat := r.wokeWith(t, c, "ada", "ship it")
			r.f.set(&r.f.awaits, seat, true)
			r.turn(seat, "", stateDone)
			r.settle(t, c)
			r.advance(2 * seatIdle)
			if slices.Contains(r.f.stopped, seat) {
				t.Fatal("a seat awaiting its worker was stopped idle")
			}
			r.f.set(&r.f.awaits, seat, false)
			r.advance(tick)
			if !slices.Contains(r.f.stopped, seat) {
				t.Fatal("a seat with nothing out was never stopped")
			}
		})
	}
}

// A channel's seats close with it, a member's with its role, and a member
// taken out of a channel loses its seat there.
func TestSeatsCloseWithTheirChannelAndRole(t *testing.T) {
	r, c := channelRig(t, "ada")
	r.post(t, c, "@ada @linus hi")
	ada := r.seat(t, c, "ada")
	// Contract change: the person's message wakes members in turn.
	r.settle(t, c)
	linus := r.seat(t, c, "linus")
	if _, err := r.SetRole(t.Context(), api.SetBotRoleOptions{SessionID: "ada"}); err != nil {
		t.Fatal(err)
	}
	// Contract change: a member whose role is removed leaves its channels.
	if got, err := r.channel(c.ID); err != nil || !slices.Equal(memberIDs(got), []string{"grace", "linus"}) || got.First != "linus" {
		t.Fatalf("channel %+v (%v), want ada out and linus first", got, err)
	}
	if _, err := r.SaveChannel(t.Context(), api.SaveChannelOptions{ID: c.ID, ProjectID: "p1", Name: "launch", Members: []string{"grace"}}); err != nil {
		t.Fatal(err)
	}
	closed := r.sp.list(func(sp *seats) []string { return sp.closed })
	if len(closed) != 2 || closed[0] != ada || closed[1] != linus {
		t.Fatalf("closed %v, want ada's with its role, then linus's leaving", closed)
	}
	if _, err := r.DeleteChannel(t.Context(), api.ChannelIDOptions{ID: c.ID}); err != nil {
		t.Fatal(err)
	}
}

// leaves are the ways a member goes out of #launch.
var leaves = map[string]func(t *testing.T, r *rig, c api.Channel, member string){
	"its role removed": func(t *testing.T, r *rig, _ api.Channel, member string) {
		if _, err := r.SetRole(t.Context(), api.SetBotRoleOptions{SessionID: member}); err != nil {
			t.Error(err)
		}
	},
	"taken out of the channel": func(t *testing.T, r *rig, c api.Channel, member string) {
		stay := slices.DeleteFunc(answerOrderOf(c), func(id string) bool { return id == member })
		if _, err := r.SaveChannel(t.Context(), api.SaveChannelOptions{ID: c.ID, ProjectID: "p1", Name: c.Name, Members: stay}); err != nil {
			t.Error(err)
		}
	},
}

// A member leaving while its seat opens leaves nothing open: the seat belongs
// to no channel by the time it is born.
func TestASeatBornAfterItsMemberLeftIsClosed(t *testing.T) {
	for name, leave := range leaves {
		t.Run(name, func(t *testing.T) {
			r, c := channelRig(t, "ada")
			var once sync.Once
			r.sp.opening = func() { once.Do(func() { leave(t, r, c, "ada") }) }
			r.post(t, c, "@ada hi")
			eventually(t, "ada's late seat closed", func() bool {
				return slices.Contains(r.sp.list(func(sp *seats) []string { return sp.closed }), "ada-seat-1")
			})
			if sent := r.f.sent("ada-seat-1"); len(sent) != 0 {
				t.Fatalf("the late seat was woken with %v", sent)
			}
			r.wokeWith(t, c, "linus", "hi")
		})
	}
}

// A member leaving in its turn gives the turn to the next one: nothing is
// left to say its own ended.
func TestAMemberLeavingInItsTurnHandsTheRoundOn(t *testing.T) {
	for name, leave := range leaves {
		t.Run(name, func(t *testing.T) {
			r, c := channelRig(t, "ada")
			r.post(t, c, "status?")
			r.Observe(r.wokeWith(t, c, "ada", "status?"), stateBusy)
			leave(t, r, c, "ada")
			r.wokeWith(t, c, "linus", "status?")
		})
	}
}

func TestNewestUnderKeepsTheNewestThatFit(t *testing.T) {
	msgs := []api.ChannelMessage{{Text: strings.Repeat("a", 40)}, {Text: strings.Repeat("b", 40)}, {Text: strings.Repeat("c", 40)}}
	if got := newestUnder(msgs, 90); len(got) != 2 || got[0].Text[0] != 'b' {
		t.Fatalf("got %+v, want the two newest", got)
	}
	if got := newestUnder(msgs, 10); len(got) != 1 || got[0].Text[0] != 'c' {
		t.Fatalf("got %+v, want the newest even past the budget", got)
	}
}

func TestChannelValidation(t *testing.T) {
	r, _ := channelRig(t, "")
	bad := []api.SaveChannelOptions{
		{ProjectID: "p1", Name: "two\nlines", Members: []string{"ada"}},
		{ProjectID: "p1", Name: "x", First: "linus", Members: []string{"ada"}},
		{ProjectID: "p1", Name: "y", Members: []string{"ghost"}},
		{ProjectID: "p1", Name: "z", Members: []string{"ada", "plain"}},
	}
	r.addSession(t, "p1", "plain", "plain", "claude")
	for _, o := range bad {
		if _, err := r.SaveChannel(t.Context(), o); err == nil {
			t.Errorf("saved %+v", o)
		}
	}
	if _, err := r.Send(t.Context(), api.ChannelSendOptions{From: "outsider", Channel: "launch", Text: "hi"}); err == nil {
		t.Fatal("a non-member posted")
	}
}

// A handoff reaches the member it names and nobody whose label only extends
// that one: a task opening with "@Ana2" handed to Ana still says "@Ana", and
// wakes no Ana2.
func TestHandoffNamesOnlyItsMember(t *testing.T) {
	for _, tc := range []struct {
		name, to, task string
		labels         []string
		want           []string
	}{
		{"longer label, only the shorter one a member", "Ana", "@Ana2 fix the login", []string{"Ana"}, []string{"Ana"}},
		{"longer label also a member", "Ana", "@Ana2 fix the login", []string{"Ana", "Ana2"}, []string{"Ana", "Ana2"}},
		{"shorter label handed the task", "Ana", "@Ana fix the login", []string{"Ana", "Ana2"}, []string{"Ana"}},
		{"label with spaces", "Bots", "@Bots Engineer review it", []string{"Bots", "Bots Engineer"}, []string{"Bots", "Bots Engineer"}},
		{"label with spaces handed the task", "Bots Engineer", "@bots engineer review it", []string{"Bots", "Bots Engineer"}, []string{"Bots Engineer"}},
		{"CJK label", "アナ", "@アナ2 ログインを直して", []string{"アナ", "アナ2"}, []string{"アナ", "アナ2"}},
		{"CJK label handed the task", "アナ", "@アナ。ログインを直して", []string{"アナ", "アナ2"}, []string{"アナ"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := api.Channel{}
			for _, l := range tc.labels {
				c.Members = append(c.Members, api.ChannelMember{SessionID: l, Label: l})
			}
			text := addressed(c.Members, tc.task, tc.to)
			all, _ := wakeTargets(c, api.ChannelMessage{Author: "x", Kind: api.MessageHandoff, Text: text, To: tc.to})
			slices.Sort(all)
			if !slices.Equal(all, tc.want) {
				t.Errorf("handoff to %q with %q (text %q) woke %v, want %v", tc.to, tc.task, text, all, tc.want)
			}
			if named := mentioned(c, text); !named[tc.to] {
				t.Errorf("handoff text %q does not name %q", text, tc.to)
			}
		})
	}
}
