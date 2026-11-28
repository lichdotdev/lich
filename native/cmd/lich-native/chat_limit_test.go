package main

import (
	"testing"
	"time"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
)

func TestLimitStepOf(t *testing.T) {
	cases := []struct {
		w    backend.QuotaWindow
		want limitStep
	}{
		{backend.QuotaWindow{Percent: 79}, limitNone},
		{backend.QuotaWindow{Percent: 80}, limitWarn},
		{backend.QuotaWindow{Percent: 94}, limitWarn},
		{backend.QuotaWindow{Percent: 95}, limitAlmost},
		{backend.QuotaWindow{Percent: 100}, limitReached},
		{backend.QuotaWindow{Percent: 10, LockedReason: "out of credit"}, limitReached},
	}
	for _, c := range cases {
		if got := limitStepOf(c.w); got != c.want {
			t.Errorf("limitStepOf(%+v) = %d, want %d", c.w, got, c.want)
		}
	}
}

func TestLimitNoticeOfPicksTheBindingWindow(t *testing.T) {
	session := backend.QuotaWindow{Kind: api.QuotaWindowSession, Seconds: 5 * hour, Percent: 86}
	weekly := backend.QuotaWindow{Kind: api.QuotaWindowWeekly, Seconds: 7 * day, Percent: 42}
	if n, ok := limitNoticeOf(quotaPlan(session, weekly), true); !ok || n.window != session || n.step != limitWarn {
		t.Errorf("notice = %+v %v, want the session window at warn", n, ok)
	}
	locked := backend.QuotaWindow{Label: "Opus", Percent: 30, LockedReason: "cap"}
	if n, ok := limitNoticeOf(quotaPlan(session, locked), true); !ok || n.window != locked || n.step != limitReached {
		t.Errorf("notice = %+v %v, want the locked window reached", n, ok)
	}
	if _, ok := limitNoticeOf(quotaPlan(backend.QuotaWindow{Percent: 79}), true); ok {
		t.Error("a window under the warning step showed a notice")
	}
	if _, ok := limitNoticeOf(quotaPlan(session), false); ok {
		t.Error("a reading still in flight showed a notice")
	}
	off := quotaPlan(session)
	off.Status = "signed-out"
	if _, ok := limitNoticeOf(off, true); ok {
		t.Error("a reading that is not ok showed a notice")
	}
}

func TestLimitDismissalLastsUntilTheStepRisesOrTheWindowResets(t *testing.T) {
	w := backend.QuotaWindow{Percent: 86, ResetsAt: "2026-11-28T18:40:00Z"}
	d := limitDismissal{step: limitWarn, resetsAt: w.ResetsAt}
	if !d.hides(limitNotice{step: limitWarn, window: w}) {
		t.Error("the dismissed notice came back at the same step")
	}
	if d.hides(limitNotice{step: limitAlmost, window: w}) {
		t.Error("the notice stayed hidden past the next step")
	}
	next := w
	next.ResetsAt = "2026-11-28T23:40:00Z"
	if d.hides(limitNotice{step: limitWarn, window: next}) {
		t.Error("the notice stayed hidden in a window that started over")
	}
	if (limitDismissal{step: limitReached, resetsAt: w.ResetsAt}).hides(limitNotice{step: limitReached, window: w}) {
		t.Error("a reached limit was hidden")
	}
}

func TestLimitSentenceNamesTheWindow(t *testing.T) {
	cases := []struct {
		name string
		n    limitNotice
		want string
		pct  string
	}{
		{"hours", limitNotice{limitWarn, backend.QuotaWindow{Kind: api.QuotaWindowSession, Seconds: 5 * hour, Percent: 86}},
			"You've used 86% of your 5-hour limit.", "86%"},
		{"weekly", limitNotice{limitAlmost, backend.QuotaWindow{Kind: api.QuotaWindowWeekly, Seconds: 7 * day, Percent: 97}},
			"You've used 97% of your weekly limit.", "97%"},
		{"monthly", limitNotice{limitWarn, backend.QuotaWindow{Kind: api.QuotaWindowMonthly, Seconds: 30 * day, Percent: 81}},
			"You've used 81% of your monthly limit.", "81%"},
		{"named", limitNotice{limitWarn, backend.QuotaWindow{Label: "Opus", Seconds: 7 * day, Percent: 91}},
			"You've used 91% of your Opus limit.", "91%"},
		{"plan", limitNotice{limitWarn, backend.QuotaWindow{Kind: api.QuotaWindowUsage, Percent: 88}},
			"You've used 88% of your plan's limit.", "88%"},
		{"reached", limitNotice{limitReached, backend.QuotaWindow{Kind: api.QuotaWindowSession, Seconds: 5 * hour, Percent: 100}},
			"You've hit your 5-hour limit.", ""},
	}
	for _, c := range cases {
		text, pct := limitSentence(c.n)
		if text != c.want || pct != c.pct {
			t.Errorf("%s: limitSentence = %q, %q; want %q, %q", c.name, text, pct, c.want, c.pct)
		}
	}
}

func TestLimitResetSentence(t *testing.T) {
	now := time.Date(2026, 11, 28, 16, 48, 0, 0, time.Local)
	soon := now.Add(112 * time.Minute)
	w := backend.QuotaWindow{Percent: 86, ResetsAt: soon.Format(time.RFC3339)}
	if got, want := limitResetSentence(limitNotice{limitWarn, w}, now), "It resets at "+soon.Format("15:04")+"."; got != want {
		t.Errorf("within the day = %q, want %q", got, want)
	}
	if got := limitResetSentence(limitNotice{limitReached, w}, now); got != "It resets in 1h 52m." {
		t.Errorf("reached = %q, want the time left", got)
	}
	later := w
	later.ResetsAt = now.Add(62 * time.Hour).Format(time.RFC3339)
	if got := limitResetSentence(limitNotice{limitWarn, later}, now); got != "It resets in 2d 14h." {
		t.Errorf("past the day = %q, want the time left", got)
	}
	for _, at := range []string{"", now.Add(-time.Minute).Format(time.RFC3339)} {
		gone := w
		gone.ResetsAt = at
		if got := limitResetSentence(limitNotice{limitWarn, gone}, now); got != "" {
			t.Errorf("reset %q = %q, want none", at, got)
		}
	}
}

func TestLimitTargetIsTheFirstLoginWithQuota(t *testing.T) {
	sv := sessionView{continueIn: []continueTarget{{slug: "spent", limited: true}, {slug: "work"}, {slug: "spare"}}}
	if got, ok := limitTarget(sv); !ok || got.slug != "work" {
		t.Errorf("target = %+v %v, want work", got, ok)
	}
	if _, ok := limitTarget(sessionView{continueIn: []continueTarget{{slug: "spent", limited: true}}}); ok {
		t.Error("a spent login was offered")
	}
}

func TestFollowQuotaWatchesWhatIsDrawn(t *testing.T) {
	r := newQuotaRig()
	r.set([]backend.QuotaPlan{quotaPlan(backend.QuotaWindow{Percent: 10})}, nil)
	var c chatScreens
	c.followQuota(r.q, "s1")
	c.followQuota(r.q, "s1")
	waitChanged(t, r.changed)
	c.settleQuota()
	if got := len(c.quotaWatch); got != 1 {
		t.Fatalf("watching %d sessions after one was drawn, want 1", got)
	}
	c.settleQuota()
	if len(c.quotaWatch) != 0 {
		t.Error("a session no composer drew stayed watched")
	}
	r.q.mu.Lock()
	watchers := r.q.entries["s1"].watchers
	r.q.mu.Unlock()
	if watchers != 0 {
		t.Errorf("s1 has %d watchers after it left, want 0", watchers)
	}
}
