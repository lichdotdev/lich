package bots

import (
	"context"
	"errors"
	"os"
	"strings"
	"sync"
	"testing"

	"github.com/lichdotdev/lich/api"
)

// fakeAsker stands in for the print-mode call: it answers reply or err and
// records who asked what, and how many calls ran at once at most.
type fakeAsker struct {
	mu sync.Mutex
	// replies answer the calls in order; past them, reply does.
	replies []string
	reply   string
	err     error
	hold    chan struct{}
	asked   []string
	prompts []string
	// dirty is whether a call ran in a folder with something in it.
	dirty   bool
	running int
	most    int
}

func (a *fakeAsker) Ask(_ context.Context, sessionID, _, cwd, text string) (string, error) {
	entries, err := os.ReadDir(cwd)
	a.mu.Lock()
	a.dirty = a.dirty || err != nil || len(entries) > 0
	a.asked = append(a.asked, sessionID)
	a.prompts = append(a.prompts, text)
	a.running++
	a.most = max(a.most, a.running)
	hold := a.hold
	a.mu.Unlock()
	if hold != nil {
		<-hold
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	a.running--
	if len(a.replies) > 0 {
		reply := a.replies[0]
		a.replies = a.replies[1:]
		return reply, a.err
	}
	return a.reply, a.err
}

func triageRig(t *testing.T, kind string, a *fakeAsker) (*rig, api.Channel) {
	t.Helper()
	r := newChannelRigOf(t, kind, "ada", "linus", "grace")
	r.SetAsker(a)
	c, err := r.SaveChannel(t.Context(), api.SaveChannelOptions{ProjectID: "p1", Name: "launch", First: "ada", Members: []string{"ada", "linus", "grace"}})
	if err != nil {
		t.Fatal(err)
	}
	return r, c
}

// The person's message wakes the member it addresses and only the untagged
// members the triage names; a triage that fails or answers nothing readable
// wakes them all. The member it addresses (First here) always answers.
func TestTriageDecidesWhoOfTheUntaggedAnswers(t *testing.T) {
	cases := []struct {
		name  string
		reply string
		err   error
		woken []string
	}{
		{"names linus", "@linus\n", nil, []string{"ada", "linus"}},
		{"names nobody", "None.", nil, []string{"ada"}},
		{"fails", "", errors.New("usage limit reached"), []string{"ada", "linus", "grace"}},
		{"answers nothing readable", "I think so", nil, []string{"ada", "linus", "grace"}},
	}
	for _, kind := range providerKinds() {
		for _, tc := range cases {
			t.Run(kind+"/"+tc.name, func(t *testing.T) {
				a := &fakeAsker{reply: tc.reply, err: tc.err}
				r, c := triageRig(t, kind, a)
				r.post(t, c, "is the release ready?")
				for _, member := range tc.woken {
					r.turn(r.wokeWith(t, c, member, "release ready"), "", stateDone)
				}
				r.settle(t, c)
				for _, member := range []string{"ada", "linus", "grace"} {
					if got, want := r.woken(t, c, member) > 0, strings.Contains(strings.Join(tc.woken, " "), member); got != want {
						t.Errorf("%s woken = %v, want %v", member, got, want)
					}
				}
				a.mu.Lock()
				defer a.mu.Unlock()
				if a.dirty {
					t.Error("the triage ran in a folder with files in it, not an empty one")
				}
				if len(a.asked) != 1 || a.asked[0] != "ada" {
					t.Fatalf("asked by %v, want one triage on ada's provider", a.asked)
				}
				p := a.prompts[0]
				if !strings.Contains(p, "@linus") || !strings.Contains(p, "@grace") || strings.Contains(p, "@ada") || !strings.Contains(p, "is the release ready?") {
					t.Fatalf("the triage prompt lacks the untagged members or the message, or names ada:\n%s", p)
				}
			})
		}
	}
}

// A message that addresses every member it wakes, or no asker at all, goes
// round without a triage.
func TestNoTriageWithoutUntaggedMembers(t *testing.T) {
	a := &fakeAsker{reply: triageNone}
	r, c := triageRig(t, "claude", a)
	r.post(t, c, "@ada @linus @grace ship it")
	r.turn(r.wokeWith(t, c, "ada", "ship it"), "", stateDone)
	a.mu.Lock()
	defer a.mu.Unlock()
	if len(a.asked) != 0 {
		t.Fatalf("triaged a message addressing everyone: %v", a.asked)
	}
}

// The person's messages are triaged one at a time, in the order they were
// posted.
func TestTriagesRunInOrder(t *testing.T) {
	a := &fakeAsker{reply: triageNone, hold: make(chan struct{})}
	r, c := triageRig(t, "claude", a)
	r.post(t, c, "first question")
	r.post(t, c, "second question")
	a.hold <- struct{}{}
	a.hold <- struct{}{}
	r.wokeWith(t, c, "ada", "second question")
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.most != 1 || len(a.prompts) != 2 || !strings.Contains(a.prompts[0], "first question") || strings.Contains(a.prompts[0], "second question") {
		t.Fatalf("triages overlapped (%d at once) or out of order: %q", a.most, a.prompts)
	}
}

// A member a message names, or hands a task to, is never put to the triage:
// the person's @ wakes it whatever the triage answers, and an agent's handoff
// or @ wakes its target with no triage at all.
func TestTriageNeverDecidesForATarget(t *testing.T) {
	for _, kind := range providerKinds() {
		t.Run(kind, func(t *testing.T) {
			a := &fakeAsker{reply: triageNone}
			r, c := triageRig(t, kind, a)
			r.post(t, c, "@linus is the release ready?")
			r.turn(r.wokeWith(t, c, "linus", "release ready"), "", stateDone)
			r.settle(t, c)
			a.mu.Lock()
			prompt := a.prompts[0]
			a.mu.Unlock()
			_, members, _ := strings.Cut(prompt, "Members:")
			members, _, _ = strings.Cut(members, "Thread:")
			if strings.Contains(members, "@linus") || !strings.Contains(members, "@ada") {
				t.Fatalf("the triage was asked about the member the message names, or not about the rest:\n%s", prompt)
			}
			if r.woken(t, c, "ada")+r.woken(t, c, "grace") != 0 {
				t.Fatal("a member the triage left out was woken")
			}
			linus := r.seatOf(t, c, "linus")
			if _, err := r.Handoff(t.Context(), api.ChannelHandoffOptions{From: linus, Channel: "launch", To: "grace", Task: "cut the release"}); err != nil {
				t.Fatal(err)
			}
			r.wokeWith(t, c, "grace", "cut the release")
			r.say(t, linus, "@ada check the notes")
			r.wokeWith(t, c, "ada", "check the notes")
			a.mu.Lock()
			defer a.mu.Unlock()
			if len(a.asked) != 1 {
				t.Fatalf("an agent's handoff or @ went through the triage: %d calls", len(a.asked))
			}
		})
	}
}

// A member the triage leaves out loses nothing: the message stays unread and
// its next wake carries it as one to read, and nothing is stopped, so an
// errand it holds stays open.
func TestTriageSkipLosesNothing(t *testing.T) {
	for _, kind := range providerKinds() {
		t.Run(kind, func(t *testing.T) {
			r, c := triageRig(t, kind, &fakeAsker{reply: triageNone})
			grace := r.seatOf(t, c, "grace")
			r.f.mu.Lock()
			r.f.owes[grace] = true
			r.f.mu.Unlock()
			r.post(t, c, "the login test fails on Safari")
			r.turn(r.wokeWith(t, c, "ada", "Safari"), "", stateDone)
			r.settle(t, c)
			if n, err := r.store.CountUnread(c.ID, "grace"); err != nil || n != 1 {
				t.Fatalf("grace has %d unread (%v), want the skipped message", n, err)
			}
			r.post(t, c, "@grace can you look?")
			text := r.f.sent(r.wokeWith(t, c, "grace", "can you look?"))[0]
			if !strings.Contains(text, "fails on Safari</message>") {
				t.Fatalf("grace's next wake lacks the skipped message as one to read:\n%s", text)
			}
			r.f.mu.Lock()
			defer r.f.mu.Unlock()
			if len(r.f.stopped) != 0 || r.sp.list(func(sp *seats) []string { return sp.closed }) != nil {
				t.Fatalf("the triage stopped or closed a seat: %v", r.f.stopped)
			}
		})
	}
}

// An @ still ahead in the round survives the next message's triage: the
// person's "@grace deploy it" goes to ada (the triage adds her) then grace,
// and "hello" lands before grace's turn with a triage that names nobody.
// grace still answers her task, as one.
func TestNextTriageKeepsAnAddressedMemberAhead(t *testing.T) {
	for _, kind := range providerKinds() {
		t.Run(kind, func(t *testing.T) {
			a := &fakeAsker{replies: []string{"@ada"}, reply: triageNone}
			r, c := triageRig(t, kind, a)
			r.post(t, c, "@grace deploy it")
			ada := r.wokeWith(t, c, "ada", "deploy it")
			r.post(t, c, "hello")
			// Out of the queue, not just answered: hello joins the round after
			// the asker returns, and ada's turn ending in between wakes grace first.
			eventually(t, "the second triage", func() bool {
				r.mu.Lock()
				defer r.mu.Unlock()
				_, running := r.triages[c.ID]
				return !running
			})
			r.turn(ada, "", stateDone)
			if r.woken(t, c, "grace") == 0 {
				r.turn(r.wokeWith(t, c, "ada", "hello"), "", stateDone)
			}
			sent := r.f.sent(r.wokeWith(t, c, "grace", "deploy it"))
			if !strings.Contains(sent[len(sent)-1], `topic="channel-task"`) {
				t.Fatalf("grace's task did not reach her as one:\n%s", sent[len(sent)-1])
			}
		})
	}
}
