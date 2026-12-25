package main

import (
	"encoding/json"
	"fmt"
	"image"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"gioui.org/font"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

// keyedQuota answers each planQuota key its own plans and counts the reads.
type keyedQuota struct {
	q       *planQuota
	mu      sync.Mutex
	plans   map[string][]backend.QuotaPlan
	reads   map[string]int
	changed chan struct{}
}

func newKeyedQuota(plans map[string][]backend.QuotaPlan) *keyedQuota {
	k := &keyedQuota{plans: plans, reads: map[string]int{}, changed: make(chan struct{}, 32)}
	k.q = newPlanQuota(func(key string) ([]backend.QuotaPlan, error) {
		k.mu.Lock()
		defer k.mu.Unlock()
		k.reads[key]++
		k.changed <- struct{}{}
		return k.plans[key], nil
	}, func() {})
	k.q.after = func(time.Duration) <-chan time.Time { return nil }
	return k
}

func (k *keyedQuota) watched() map[string]int {
	k.q.mu.Lock()
	defer k.q.mu.Unlock()
	out := map[string]int{}
	for key, e := range k.q.entries {
		if e.watchers > 0 {
			out[key] = e.watchers
		}
	}
	return out
}

func planOf(provider string, percent int) backend.QuotaPlan {
	p := quotaPlan(backend.QuotaWindow{Kind: api.QuotaWindowWeekly, Seconds: 7 * day, Percent: percent})
	p.Provider = provider
	return p
}

// limitWindow is a window over a channel whose members are seats, one per
// session, drawing its usage lines alone.
func limitWindow(t *testing.T, k *keyedQuota, seats ...backend.Session) (*window, *frameRig, api.Channel) {
	t.Helper()
	u, r, _ := channelFrames(t)
	u.model.quota = k.q
	c := api.Channel{ID: "c1", ProjectID: "p", Name: "launch"}
	for _, s := range seats {
		c.Members = append(c.Members, api.ChannelMember{SessionID: s.Label, Label: s.Label, Seat: s.ID})
	}
	u.model.projects = []backend.Project{{ID: "p", Path: "/wt", Sessions: seats}}
	u.model.channels.set("", []api.Channel{c})
	r.draw = func(gtx C, th *ui.Theme) {
		u.theme = th
		u.root.Layout(gtx, func(gtx C) D {
			gtx.Constraints.Min = image.Point{}
			u.channelLimits(gtx, th, c)
			u.chats.settleQuota()
			return D{Size: gtx.Constraints.Max}
		})
	}
	return u, r, c
}

// readIn draws until every watched key was read.
func readIn(t *testing.T, r *frameRig, k *keyedQuota) {
	t.Helper()
	r.frame()
	for range k.watched() {
		waitChanged(t, k.changed)
	}
	r.settle(t)
}

func seat(id, label, kind, profile string) backend.Session {
	return backend.Session{ID: id, Label: label, Kind: kind, Profile: profile}
}

// One line an account, never one a member: the fullest first. Personal is one
// account whether it is named or unset, another provider, profile or server is
// another. A profile lich reads no plan of is in none.
func TestChannelLimitsAreOneAnAccountFullestFirst(t *testing.T) {
	server := backend.Key("srv", "remote")
	k := newKeyedQuota(map[string][]backend.QuotaPlan{
		"":                     {planOf("claude", 85), planOf("codex", 40), planOf("opencode", 81)},
		"profile:work":         {planOf("claude", 100)},
		backend.Key("srv", ""): {planOf("claude", 96)},
	})
	u, r, c := limitWindow(t, k,
		seat("a", "Atlas", claudeKind, ""), seat("b", "Bard", claudeKind, personalProfile), seat("c", "Cleric", claudeKind, "work"),
		seat("d", "Druid", codexKind, ""), seat(server, "Envoy", claudeKind, ""), seat("f", "Forge", opencodeKind, ""),
		seat("g", "Ghost", "crush", ""), seat("h", "Hermit", opencodeKind, "work"))
	c.Members = append(c.Members, api.ChannelMember{SessionID: "n", Label: "Never woken"})
	readIn(t, r, k)

	var got []string
	for _, l := range u.accountLimits(c) {
		var names []string
		for _, m := range l.members {
			names = append(names, m.Label)
		}
		got = append(got, l.account.kind+":"+strings.Join(names, "+")+":"+strconv.Itoa(l.notice.window.Percent))
	}
	want := []string{"claude:Cleric:100", "claude:Envoy:96", "claude:Atlas+Bard:85", "opencode:Forge:81"}
	if !slices.Equal(got, want) {
		t.Errorf("lines = %v, want %v", got, want)
	}
}

// Five seats on one account watch one reading, read once, and leaving the
// channel lets it go.
func TestChannelLimitsReadAnAccountOnceAndLetItGo(t *testing.T) {
	k := newKeyedQuota(map[string][]backend.QuotaPlan{"": {planOf("claude", 85)}})
	var seats []backend.Session
	for _, id := range []string{"a", "b", "c", "d", "e"} {
		seats = append(seats, seat(id, id, claudeKind, ""))
	}
	u, r, _ := limitWindow(t, k, seats...)
	readIn(t, r, k)
	if w := k.watched(); len(w) != 1 || w[""] != 1 || k.reads[""] != 1 {
		t.Errorf("watched %v, read %v, want one watcher and one read", w, k.reads)
	}
	u.chats.settleQuota()
	if w := k.watched(); len(w) != 0 {
		t.Errorf("still watched off screen: %v", w)
	}
}

// × closes the line until the next step; a reached limit has none.
func TestAChannelLimitIsDismissedUntilTheNextStep(t *testing.T) {
	k := newKeyedQuota(map[string][]backend.QuotaPlan{"": {planOf("claude", 85)}})
	u, r, _ := limitWindow(t, k, seat("a", "Atlas", claudeKind, ""))
	readIn(t, r, k)
	r.click(t, limitDismiss(t, r))
	r.settle(t)
	if r.shows(i18n.T("shell.planQuota.planUsage")) {
		t.Fatalf("the line stays after ×:\n%s", r.drawn())
	}
	read := func(percent int) {
		k.mu.Lock()
		k.plans[""] = []backend.QuotaPlan{planOf("claude", percent)}
		k.mu.Unlock()
		u.model.quota.reread("")
		waitChanged(t, k.changed)
		waitFor := time.Now().Add(5 * time.Second)
		for u.model.quota.plans("")[0].Windows[0].Percent != percent && time.Now().Before(waitFor) {
			time.Sleep(time.Millisecond)
		}
		r.settle(t)
	}
	read(95)
	if !r.shows(i18n.T("chat.limit.usedWeekly", i18n.Args{"percent": "95%"})) {
		t.Errorf("the line did not come back at the next step:\n%s", r.drawn())
	}
	read(100)
	if r.shows(i18n.T("chat.limit.dismiss")) || !r.shows(i18n.T("chat.limit.reachedWeekly")) {
		t.Errorf("a reached line:\n%s", r.drawn())
	}
}

// The line's Plan usage opens the usage of its own account, not of the one in
// focus.
func TestAChannelLimitOpensItsOwnAccount(t *testing.T) {
	k := newKeyedQuota(map[string][]backend.QuotaPlan{"profile:work": {planOf("claude", 85)}})
	u, r, _ := limitWindow(t, k, seat("a", "Atlas", claudeKind, "work"))
	readIn(t, r, k)
	r.clickLabel(t, i18n.T("shell.planQuota.planUsage"))
	if !u.usage.open || u.usage.of == nil || u.usage.of.key() != "profile:work" {
		t.Fatalf("usage = open %v, of %+v", u.usage.open, u.usage.of)
	}
	if a := u.usage.of.sidebarAccount(); a.profile.choice.shown != "work" || a.kind != claudeKind {
		t.Errorf("account = %+v, want the work profile's", a)
	}
}

// A server's profile is read by the server.
func TestAServerProfileIsReadByTheServer(t *testing.T) {
	var mu sync.Mutex
	var bodies []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		bodies = append(bodies, strings.TrimPrefix(r.URL.Path, "/rpc/"))
		_ = json.NewEncoder(w).Encode(planOf("claude", 7))
	}))
	t.Cleanup(srv.Close)
	at, _ := url.Parse(srv.URL)
	port, _ := strconv.Atoi(at.Port())
	client := backend.New(backend.Runtime{Port: 1, Token: "local"})
	if _, err := client.AddServer("srv", backend.Runtime{Port: port, Token: "tok"}); err != nil {
		t.Fatal(err)
	}
	a, _ := accountOf(sessionView{ID: backend.Key("srv", "s"), Kind: claudeKind, Profile: "work"})
	plans, err := quotaReader(client)(a.key())
	if err != nil || len(plans) != 1 || len(bodies) != 1 || bodies[0] != "quota.ProfilePlan" {
		t.Fatalf("reading = %+v %v, calls %v", plans, err, bodies)
	}
}

// A card says its seat's context and, from 80% on, its account's limit; a
// member never woken here, or a provider reporting neither, says nothing.
func TestAMemberCardSaysItsSeatsUsage(t *testing.T) {
	k := newKeyedQuota(map[string][]backend.QuotaPlan{"": {planOf("claude", 85), planOf("codex", 40)}})
	u, r, c := limitWindow(t, k, seat("a", "Atlas", claudeKind, ""), seat("d", "Druid", codexKind, ""), seat("g", "Ghost", "crush", ""))
	if err := u.model.usage.seed([]byte(`{"id":"a","percent":64,"tokens":128000,"window":200000,"model":"m","effort":""}`)); err != nil {
		t.Fatal(err)
	}
	readIn(t, r, k)
	var card api.ChannelMember
	r.draw = func(gtx C, th *ui.Theme) {
		u.theme = th
		gtx.Constraints = layout.Constraints{Max: image.Pt(280, 600)}
		u.memberUsage(gtx, th, card)
		u.chats.settleQuota()
	}
	drawn := func(m api.ChannelMember) string {
		card = m
		u.accountLimits(c) // the channel on screen is what watches
		return r.settle(t)
	}
	context, weekly := i18n.T("shell.footerSession.context"), i18n.T("chat.limit.titleWeekly")
	atlas := drawn(c.Members[0])
	for _, want := range []string{context, "64%", weekly, "85%"} {
		if !strings.Contains(atlas, want) {
			t.Errorf("Atlas's card lacks %q:\n%s", want, atlas)
		}
	}
	for _, m := range []api.ChannelMember{c.Members[1], c.Members[2], {SessionID: "n", Label: "Never woken"}} {
		if got := drawn(m); strings.Contains(got, context) || strings.Contains(got, weekly) {
			t.Errorf("%s's card says usage it has none of:\n%s", m.Label, got)
		}
	}
}

// Short of room a line loses the reset first, then the faces, and only then is
// its title cut, in a language of long words too.
func TestAChannelLineGivesUpTheResetThenTheFacesThenTheTitle(t *testing.T) {
	for _, locale := range []i18n.Locale{i18n.EN, i18n.RU} {
		t.Run(string(locale), func(t *testing.T) {
			before := i18n.Current()
			i18n.SetCurrent(locale)
			t.Cleanup(func() { i18n.SetCurrent(before) })
			u, r, _ := channelFrames(t)
			n := limitNotice{step: limitWarn, window: backend.QuotaWindow{Kind: api.QuotaWindowWeekly, Seconds: 7 * day, Percent: 85,
				ResetsAt: r.now.Add(50*time.Hour + 30*time.Minute).Format(time.RFC3339)}}
			title, _ := limitSentence(n)
			reset := limitResetSentence(n, r.now)
			faces := func(gtx C) D {
				size := image.Pt(gtx.Dp(46), gtx.Dp(18))
				defer clip.Rect{Max: size}.Push(gtx.Ops).Pop()
				semantic.LabelOp("faces").Add(gtx.Ops)
				return D{Size: size}
			}
			width, natural, l := 1200, 0, &chatLimit{}
			r.draw = func(gtx C, th *ui.Theme) {
				u.theme = th
				free := gtx
				free.Constraints = layout.Constraints{Max: image.Pt(1<<20, 100)}
				m := op.Record(gtx.Ops)
				natural = th.Text(ui.TextSM, title).Weight(font.Medium).Layout(free).Size.X
				m.Stop()
				u.root.Layout(gtx, func(gtx C) D {
					gtx.Constraints = layout.Constraints{Max: image.Pt(width, 100)}
					u.limitRow(gtx, th, l, n, limitActions{faces: faces})
					return D{Size: gtx.Constraints.Max}
				})
			}
			r.settle(t)
			var stages []string
			for ; width >= 150; width -= 4 {
				r.frames(2)
				whole := r.boundsOf(t, title).Dx() >= natural
				when, who := r.shows(reset), r.shows("faces")
				stage := fmt.Sprintf("reset=%t faces=%t whole=%t", when, who, whole)
				if len(stages) == 0 || stages[len(stages)-1] != stage {
					stages = append(stages, stage)
				}
			}
			want := []string{
				"reset=true faces=true whole=true",
				"reset=false faces=true whole=true",
				"reset=false faces=false whole=true",
				"reset=false faces=false whole=false",
			}
			if !slices.Equal(stages, want) {
				t.Errorf("stages narrowing = %q, want %q", stages, want)
			}
		})
	}
}

// lich reads the plan of a provider with no per-profile reading for the
// machine's login alone, on a server too: a seat in another profile has no
// limit, not Personal's, and keeps its context.
func TestAProfileWithNoPlanReadingShowsNoLimit(t *testing.T) {
	for _, kind := range []string{opencodeKind, cursorKind, antigravityKind} {
		for _, server := range []string{"", "srv"} {
			t.Run(kind+" "+server, func(t *testing.T) {
				worker, personal := backend.Key(server, "w"), backend.Key(server, "p")
				k := newKeyedQuota(map[string][]backend.QuotaPlan{backend.Key(server, ""): {planOf(kind, 100)}})
				u, r, c := limitWindow(t, k, seat(worker, "Worker", kind, "work"))
				id, _ := json.Marshal(worker)
				if err := u.model.usage.seed(fmt.Appendf(nil, `{"id":%s,"percent":64,"tokens":1,"window":2,"model":"m","effort":""}`, id)); err != nil {
					t.Fatal(err)
				}
				r.frame()
				if w := k.watched(); len(w) != 0 {
					t.Errorf("watched %v for a profile with no reading", w)
				}
				u.model.projects[0].Sessions = append(u.model.projects[0].Sessions, seat(personal, "Personal", kind, ""))
				c.Members = append(c.Members, api.ChannelMember{SessionID: "Personal", Label: "Personal", Seat: personal})
				u.accountLimits(c)
				for range k.watched() {
					waitChanged(t, k.changed)
				}
				r.settle(t)
				lines := u.accountLimits(c)
				if len(lines) != 1 || len(lines[0].members) != 1 || lines[0].members[0].Label != "Personal" {
					t.Errorf("lines = %+v, want Personal's alone", lines)
				}
				r.draw = func(gtx C, th *ui.Theme) {
					u.theme = th
					gtx.Constraints = layout.Constraints{Max: image.Pt(280, 600)}
					u.memberUsage(gtx, th, c.Members[0])
				}
				card := r.settle(t)
				if !strings.Contains(card, "64%") || strings.Contains(card, i18n.T("chat.limit.titleWeekly")) {
					t.Errorf("the card wants its context and no limit:\n%s", card)
				}
			})
		}
	}
}

// The lines stand over the box of what waits, and a long plan in a low window
// scrolls in what they and the composer leave: the last answer is whole.
func TestALongPlanKeepsItsAnswersInViewUnderTheLimitLines(t *testing.T) {
	u, r, _ := seatAskFrames(t, "claude", api.ViewChat)
	k := newKeyedQuota(map[string][]backend.QuotaPlan{"": {planOf("claude", 85)}, "profile:work": {planOf("claude", 100)}})
	// the frames so far watched the rig's own quota under the same keys
	u.model.quota, u.chats.quotaDrawn, u.chats.quotaWatch = k.q, nil, nil
	u.model.projects[0].Sessions[3].Profile = "work"
	readIn(t, r, k)
	seatAsks(t, u, r, "atlas-seat", backend.ChatItem{ID: "q1", Kind: api.ItemQuestion, Question: &api.ChatQuestion{
		Proposal:  &api.ChatProposal{Plan: strings.Repeat("Ship the banner first.\n\n", 60)},
		Questions: []api.ChatAsk{{Options: []api.ChatOffer{{Label: "acceptEdits"}, {Label: "default"}}}},
	}})
	at := func(height int) (ask, change, box int) {
		r.size.Y = height
		r.frames(3)
		return r.glyph(t, i18n.T("chat.proposal.ask")).Y, r.glyph(t, i18n.T("chat.proposal.change")).Y,
			r.glyph(t, i18n.T("bots.channels.composer", i18n.Args{"name": "launch"})).Y
	}
	// from the last answer down to the composer, with room for everything
	_, change, box := at(900)
	whole := box - change
	for _, height := range []int{520, 440} {
		ask, change, box := at(height)
		reached := r.glyph(t, i18n.T("chat.limit.reachedWeekly")).Y
		near := r.glyph(t, i18n.T("chat.limit.usedWeekly", i18n.Args{"percent": "85%"})).Y
		if !(reached >= 0 && reached < near && near < ask && ask < change && box-change == whole && box < height) {
			t.Errorf("at %d: lines at %d and %d, ask at %d, last answer at %d, composer at %d (%d under it when whole):\n%s",
				height, reached, near, ask, change, box, whole, r.drawn())
		}
	}
}
