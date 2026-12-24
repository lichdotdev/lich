package bots

import (
	"slices"
	"strings"
	"testing"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/internal/prompt"
)

// comings are c's lines of members joining and leaving, as "kind name".
func (r *rig) comings(t *testing.T, c api.Channel) []string {
	t.Helper()
	var out []string
	for _, m := range r.thread(t, c) {
		if m.Kind == api.MessageJoined || m.Kind == api.MessageLeft {
			out = append(out, m.Kind+" "+m.AuthorLabel)
		}
	}
	return out
}

func (r *rig) save(t *testing.T, c api.Channel, members ...string) {
	t.Helper()
	if _, err := r.SaveChannel(t.Context(), api.SaveChannelOptions{ID: c.ID, ProjectID: "p1", Name: c.Name, Members: members}); err != nil {
		t.Fatal(err)
	}
}

func (r *rig) edit(t *testing.T, o api.EditOwnChannelOptions) {
	t.Helper()
	o.From, o.Channel = "ada", "launch"
	if _, err := r.EditOwnChannel(t.Context(), o); err != nil {
		t.Fatal(err)
	}
}

func TestEveryWayInAndOutOfAChannelIsALine(t *testing.T) {
	for name, tc := range map[string]struct {
		change func(t *testing.T, r *rig, c api.Channel)
		want   []string
	}{
		"the person removes": {func(t *testing.T, r *rig, c api.Channel) { r.save(t, c, "ada", "linus") }, []string{"left grace"}},
		"the person adds":    {func(t *testing.T, r *rig, c api.Channel) { r.save(t, c, "ada", "linus", "grace", "hopper") }, []string{"joined hopper"}},
		"the person swaps":   {func(t *testing.T, r *rig, c api.Channel) { r.save(t, c, "ada", "linus", "hopper") }, []string{"left grace", "joined hopper"}},
		"an agent removes": {func(t *testing.T, r *rig, c api.Channel) {
			r.edit(t, api.EditOwnChannelOptions{Remove: []string{"grace"}})
		}, []string{"left grace"}},
		"an agent adds": {func(t *testing.T, r *rig, c api.Channel) {
			r.edit(t, api.EditOwnChannelOptions{Add: []string{"hopper"}})
		}, []string{"joined hopper"}},
		"the role removed": {func(t *testing.T, r *rig, c api.Channel) { leaves["its role removed"](t, r, c, "grace") }, []string{"left grace"}},
		"an agent drops its own role": {func(t *testing.T, r *rig, c api.Channel) {
			if _, err := r.SetOwnRole(t.Context(), api.SetOwnRoleOptions{From: "grace"}); err != nil {
				t.Fatal(err)
			}
		}, []string{"left grace"}},
	} {
		t.Run(name, func(t *testing.T) {
			r, c := channelRig(t, "ada")
			if got := r.comings(t, c); got != nil {
				t.Fatalf("a new channel's thread = %q, want no line", got)
			}
			if _, err := r.db.AddSession(t.Context(), api.AddSessionOptions{ProjectID: "p1", SessionID: "hopper", Label: "hopper", Kind: "claude", NextSeq: 9}); err != nil {
				t.Fatal(err)
			}
			r.bot(t, "hopper")
			told := r.f.emitted(api.ChannelMessageEvent.Name)
			tc.change(t, r, c)
			if got := r.comings(t, c); !slices.Equal(got, tc.want) {
				t.Fatalf("lines %q, want %q", got, tc.want)
			}
			if got := r.f.emitted(api.ChannelMessageEvent.Name) - told; got != len(tc.want) {
				t.Fatalf("the window heard %d lines, want %d", got, len(tc.want))
			}
			if now, err := r.channel(c.ID); err != nil || now.Unread != 0 {
				t.Fatalf("the person has %d unread (%v), want none", now.Unread, err)
			}
			for _, member := range []string{"ada", "linus", "grace", "hopper"} {
				if r.inFlight(c, member) {
					t.Fatalf("%s was woken for it", member)
				}
			}
		})
	}
}

func TestSavingAChannelWithTheSameMembersIsNoLine(t *testing.T) {
	r, c := channelRig(t, "ada")
	name, topic, first := "ship", "go", "grace"
	r.save(t, c, "ada", "linus", "grace")
	r.edit(t, api.EditOwnChannelOptions{Name: &name, Topic: &topic, First: &first})
	if _, err := r.ReorderChannel(t.Context(), api.ReorderChannelOptions{ID: c.ID, Members: []string{"linus", "ada", "grace"}}); err != nil {
		t.Fatal(err)
	}
	if got := r.comings(t, c); got != nil {
		t.Fatalf("lines %q, want none", got)
	}
}

// The members that stay read who left with their next wake, whatever they run
// on, and the brief of a new conversation names who is there now.
func TestTheNextWakeSaysWhoLeft(t *testing.T) {
	for _, kind := range providerKinds() {
		t.Run(kind, func(t *testing.T) {
			r := newChannelRigOf(t, kind, "ada", "linus", "grace")
			c, err := r.SaveChannel(t.Context(), api.SaveChannelOptions{ProjectID: "p1", Name: "launch", First: "ada", Members: []string{"ada", "linus", "grace"}})
			if err != nil {
				t.Fatal(err)
			}
			r.save(t, c, "ada", "linus")
			r.post(t, c, "@ada go")
			text := r.f.sent(r.wokeWith(t, c, "ada", "go"))[0]
			for _, want := range []string{
				"<message>grace left the channel: it no longer reads it and will not answer here, so naming it with @ reaches nobody.</message>",
				"besides the person: ada (Team lead), linus (Team lead).",
			} {
				if !strings.Contains(text, want) {
					t.Errorf("the wake lacks %q:\n%s", want, text)
				}
			}
			r.settle(t, c)
		})
	}
}

// A wake held for a message its member read meanwhile is not sent for a line
// of who left alone; the line stays unread for the next one.
func TestALineOfWhoLeftKeepsNoWakeAlive(t *testing.T) {
	r, c := channelRig(t, "ada")
	r.post(t, c, "@ada status?")
	seat := r.wokeWith(t, c, "ada", "status?")
	r.Observe(seat, stateBusy)
	r.settle(t, c, "ada")
	linus := r.seatOf(t, c, "linus")
	r.say(t, linus, "@ada #1323 merged")
	if _, err := r.Read(t.Context(), api.ChannelReadOptions{From: seat, Channel: "launch"}); err != nil {
		t.Fatal(err)
	}
	r.save(t, c, "ada", "linus")
	r.Observe(seat, stateDone)
	r.delivering.Wait()
	if n := len(r.f.sent(seat)); n != 1 {
		t.Fatalf("ada got %d wakes, want the first alone", n)
	}
	got, err := r.Read(t.Context(), api.ChannelReadOptions{From: seat, Channel: "launch"})
	if err != nil || len(got) != 1 || got[0].Kind != api.MessageLeft || !strings.HasPrefix(got[0].Text, "grace left the channel") {
		t.Fatalf("channel_read = %+v %v, want who left, in words", got, err)
	}
}

func TestAPostAnswersWithWhoJoinedAndLeft(t *testing.T) {
	r, c := channelRig(t, "ada")
	ada := r.seatOf(t, c, "ada")
	r.save(t, c, "ada", "linus")
	r.save(t, c, "ada", "linus", "grace")
	posted, err := r.Send(t.Context(), api.ChannelSendOptions{From: ada, Channel: "launch", Text: "on it"})
	if err != nil {
		t.Fatal(err)
	}
	if len(posted.Missed) != 2 || !strings.HasPrefix(posted.Missed[0].Text, "grace left") || !strings.HasPrefix(posted.Missed[1].Text, "grace joined") {
		t.Fatalf("the post answered %+v, want grace leaving, then joining", posted.Missed)
	}
	if n, err := r.db.CountUnread(c.ID, "grace"); err != nil || n != 1 {
		t.Fatalf("grace has %d unread (%v), want ada's post alone", n, err)
	}
}

// A wait on a member that left ends with it, on every way out, and nobody is
// woken to chase it; a wait on somebody still there goes on.
func TestAWaitEndsWithTheMemberItIsOn(t *testing.T) {
	for name, leave := range leaves {
		t.Run(name, func(t *testing.T) {
			r, c := channelRig(t, "ada")
			ada, linus := r.seatOf(t, c, "ada"), r.seatOf(t, c, "linus")
			r.sayWaiting(t, ada, "can you look?", "grace")
			r.sayWaiting(t, linus, "need your ok", WaitPerson)
			r.settle(t, c)
			leave(t, r, c, "grace")
			before := len(r.f.sent(ada))
			r.advance(followUpAfter)
			eventually(t, "linus chases the person", func() bool { return len(r.f.sent(linus)) > 0 })
			if r.inFlight(c, "ada") || len(r.f.sent(ada)) != before {
				t.Fatal("ada was woken to chase a member that left")
			}
			r.settle(t, c)
		})
	}
}

// The name in the line is the one the bot had then: neither a rename nor the
// session's deletion takes it away.
func TestTheNameInTheLineOutlivesTheBot(t *testing.T) {
	r, c := channelRig(t, "ada")
	r.save(t, c, "ada", "linus")
	if err := r.db.DeleteSession("p1", "grace", "ada"); err != nil {
		t.Fatal(err)
	}
	if got := r.comings(t, c); !slices.Equal(got, []string{"left grace"}) {
		t.Fatalf("lines %q, want grace by name", got)
	}
}

// A member whose session was deleted before it was taken out is named as its
// last message in the channel was, and the brief leaves it out.
func TestADeletedMemberLeavesByTheNameItPostedUnder(t *testing.T) {
	r, c := channelRig(t, "ada")
	if _, err := r.db.AddMessage(api.ChannelMessage{ChannelID: c.ID, Author: "grace", AuthorLabel: "Grace", Kind: api.MessagePost, Text: "hi"}); err != nil {
		t.Fatal(err)
	}
	if err := r.db.DeleteSession("p1", "grace", "ada"); err != nil {
		t.Fatal(err)
	}
	gone, err := r.channel(c.ID)
	if err != nil || !strings.Contains(r.membersNow(gone), ": ada (Team lead), linus (Team lead).") {
		t.Fatalf("brief = %q (%v), want ada and linus alone", r.membersNow(gone), err)
	}
	r.save(t, c, "ada", "linus")
	if got := r.comings(t, c); !slices.Equal(got, []string{"left Grace"}) {
		t.Fatalf("lines %q, want Grace by the name it posted under", got)
	}
}

func TestLeavingSaysNotToNameTheMemberInEveryLanguage(t *testing.T) {
	for _, lang := range prompt.Langs {
		if words := prompt.For(lang); !strings.Contains(words.ChannelLeft, "@") {
			t.Errorf("%s: %q does not say @ reaches nobody", lang, words.ChannelLeft)
		}
	}
}
