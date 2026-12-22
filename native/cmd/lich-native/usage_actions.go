package main

import (
	"cmp"

	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

// toggleUsage is the rail's Usage button: it opens the screen over
// whatever covers the stage, and closes it while it is open.
func (u *window) toggleUsage() {
	if u.usageView.open {
		u.usageView.hide()
	} else {
		u.settings.hide()
		u.pulls.hide()
		u.extension.hide()
		u.usageView.show()
	}
	u.model.invalidate()
}

// applyUsage carries out what the screen asked for. Count cost turns the
// readout on, then reads the report again so the screen shows the cost.
func (u *window) applyUsage(act usageAction) {
	if act.close {
		u.usageView.hide()
		u.model.invalidate()
	}
	if act.countCost {
		go func() {
			if err := u.footer.cost.setOn(u.ctx, true); err != nil {
				u.toaster.Show(ui.Toast{Variant: ui.ToastError, Title: i18n.T("usage.costOff.failed", i18n.Args{"error": backend.ErrorText(err)})})
				return
			}
			u.usageView.reload()
		}()
	}
}

// usageInput is what the screen reads off the model this frame; it keeps the
// plan readings it shows current while it is open.
func (u *window) usageStage(gtx C) {
	in := u.usageInput()
	in.fieldHeld = !u.terminalTakesKeys(gtx)
	u.applyUsage(u.usageView.layout(gtx, u.theme, in))
}

func (u *window) usageInput() usageInput {
	keys, plans := u.usagePlans()
	u.usageView.follow(keys, u.model.quota.watch)
	tabs, _ := u.model.projectTabs()
	var projects []projectTab
	for _, t := range tabs {
		if !t.layout && t.server == "" {
			projects = append(projects, t)
		}
	}
	return usageInput{
		projects: projects,
		plans:    plans,
		name: func(kind string) string {
			if p, ok := u.model.providers.find(kind); ok {
				return p.name
			}
			return kind
		},
		look: func(botID string) string {
			b, _ := u.model.bots.of(botID)
			return b.Look
		},
	}
}

// usagePlans is the reading of every logged-in account: the machine's own
// login of each provider, then every other Claude Code and Codex profile
// signed in, which lich reads a plan for apiece.
func (u *window) usagePlans() (keys []string, plans []usageAccount) {
	m := u.model
	keys = []string{""}
	for _, p := range m.quota.plans("") {
		if p.Status == "ok" {
			plans = append(plans, usageAccount{plan: p})
		}
	}
	for _, book := range []*profileBook{m.profiles, m.codexProfiles} {
		for _, p := range book.loggedIn() {
			key := profileQuotaKey(book.provider, p.Slug)
			if key == "" {
				continue
			}
			keys = append(keys, key)
			if plan, ok := planFor(m.quota.plans(key), book.provider.kind); ok && plan.Status == "ok" {
				plans = append(plans, usageAccount{plan: plan, profile: cmp.Or(p.Name, p.Slug)})
			}
		}
	}
	return keys, plans
}
