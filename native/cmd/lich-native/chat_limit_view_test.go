package main

import (
	"image"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/key"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
)

// limitFrames is chatFrames with s1's account reading plan, read before the
// first frame draws the composer.
func limitFrames(t *testing.T, planAt func(now time.Time) backend.QuotaPlan) (*window, *frameRig, *quotaRig) {
	t.Helper()
	u, r, _ := chatFrames(t, api.ViewChat)
	q := newQuotaRig()
	q.set([]backend.QuotaPlan{planAt(r.now)}, nil)
	u.model.quota = q.q
	r.frame()
	waitChanged(t, q.changed)
	r.settle(t)
	return u, r, q
}

// claudePlan is a Claude Code plan whose five-hour window stands at percent
// and resets resetsIn after now.
func claudePlan(percent int, resetsIn time.Duration) func(time.Time) backend.QuotaPlan {
	return func(now time.Time) backend.QuotaPlan {
		plan := quotaPlan(backend.QuotaWindow{Kind: api.QuotaWindowSession, Seconds: 5 * hour, Percent: percent,
			ResetsAt: now.Add(resetsIn).Format(time.RFC3339)})
		plan.Provider = "claude"
		return plan
	}
}

// limitDismiss is the × at the end of the balloon's line: the clickable
// right of the link, on its line.
func limitDismiss(t *testing.T, r *frameRig) f32.Point {
	t.Helper()
	link := r.glyph(t, i18n.T("shell.planQuota.planUsage"))
	return r.smallestClickIn(t, image.Rect(link.X+gtxLinkWidth, link.Y-rowReach, r.size.X, link.Y+rowReach))
}

// gtxLinkWidth is past the link's own clickable, which is narrower than this.
const gtxLinkWidth = 100

// The link opens the account's usage and × closes the notice, which stays
// closed at the same step.
func TestTheLimitNoticeLinksTheUsageAndDismisses(t *testing.T) {
	u, r, _ := limitFrames(t, claudePlan(86, 2*time.Hour))
	writeShot(t, r, "limit-warn.png")
	if !r.shows(i18n.T("shell.planQuota.planUsage")) {
		t.Fatalf("no notice at 86%%:\n%s", r.drawn())
	}
	r.clickLabel(t, i18n.T("shell.planQuota.planUsage"))
	if !u.usage.open {
		t.Error("the link did not open the usage")
	}
	r.click(t, limitDismiss(t, r))
	r.settle(t)
	if r.shows(i18n.T("shell.planQuota.planUsage")) {
		t.Errorf("the notice stays after ×:\n%s", r.drawn())
	}
}

// A reached limit offers the account's reset and cannot be dismissed.
func TestAReachedLimitOffersTheResetAndStays(t *testing.T) {
	reached := claudePlan(100, time.Hour)
	_, r, _ := limitFrames(t, func(now time.Time) backend.QuotaPlan {
		plan := reached(now)
		plan.Resets = []backend.QuotaReset{{ID: "g1"}}
		return plan
	})
	writeShot(t, r, "limit-reached.png")
	if !r.shows(i18n.T("chat.limit.useReset")) {
		t.Fatalf("no Use reset on a reached limit with a grant:\n%s", r.drawn())
	}
	if !r.shows(i18n.T("chat.limit.reachedHours", i18n.Args{"hours": 5})) {
		t.Errorf("the reached sentence is not drawn:\n%s", r.drawn())
	}
}

// Under the warning step there is no balloon.
func TestNoLimitNoticeUnderTheWarningStep(t *testing.T) {
	_, r, _ := limitFrames(t, claudePlan(40, time.Hour))
	if r.shows(i18n.T("shell.planQuota.planUsage")) {
		t.Errorf("a notice at 40%%:\n%s", r.drawn())
	}
}

// usageDialogOf is the usage dialog over u, its account's reading plan.
func usageDialogOf(t *testing.T, plan backend.QuotaPlan) (*window, *dialogDriver) {
	t.Helper()
	u, _ := newGateWindow(t)
	// a card in focus of a provider with no profiles, whose panel reads the
	// machine's own login
	u.model.mu.Lock()
	u.model.projects[0].Sessions = append(u.model.projects[0].Sessions, backend.Session{ID: "c1", Kind: plan.Provider})
	u.model.active = "c1"
	u.model.mu.Unlock()
	q := newQuotaRig()
	q.set([]backend.QuotaPlan{plan}, nil)
	u.model.quota = q.q
	d := &dialogDriver{now: time.Unix(0, 0), draw: func(gtx C) { u.layoutUsageDialog(gtx, u.theme) }}
	u.usage.open = true
	d.frame()
	waitChanged(t, q.changed)
	d.open()
	return u, d
}

// The link's dialog is the sidebar's account panel: the plan it reads, and
// Escape closes it and lets the reading go.
func TestTheUsageDialogShowsTheAccountPanel(t *testing.T) {
	plan := claudePlan(86, time.Hour)(time.Unix(0, 0))
	plan.Provider, plan.Name, plan.Plan = "antigravity", "Antigravity", "Pro"
	u, d := usageDialogOf(t, plan)
	if !dialogShows(d, planTitle(plan)) {
		var labels []string
		for _, n := range d.router.AppendSemantics(nil) {
			labels = append(labels, n.Desc.Label)
		}
		t.Fatalf("the dialog does not show %q: %q", planTitle(plan), labels)
	}
	d.router.Queue(key.Event{Name: key.NameEscape, State: key.Press})
	d.frame()
	d.now = d.now.Add(time.Second)
	d.frame()
	if u.usage.open {
		t.Error("Escape left the dialog open")
	}
	if u.usage.panel.unwatch != nil {
		t.Error("the closed dialog still watches its reading")
	}
}

func dialogShows(d *dialogDriver, label string) bool {
	for _, n := range d.router.AppendSemantics(nil) {
		if n.Desc.Label == label {
			return true
		}
	}
	return false
}
