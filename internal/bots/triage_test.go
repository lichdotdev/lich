package bots

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"

	"github.com/lichdotdev/lich/api"
)

// fakeAsker stands in for the print-mode call: it answers reply or err and
// records who asked what, and how many calls ran at once at most.
type fakeAsker struct {
	mu      sync.Mutex
	reply   string
	err     error
	hold    chan struct{}
	asked   []string
	prompts []string
	running int
	most    int
}

func (a *fakeAsker) Ask(_ context.Context, sessionID, _, _, text string) (string, error) {
	a.mu.Lock()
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
	return a.reply, a.err
}

func triageRig(t *testing.T, kind string, a *fakeAsker) (*rig, api.Channel) {
	t.Helper()
	r := newRigOf(t, kind, "ada", "linus", "grace")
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
