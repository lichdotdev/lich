package main

import (
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

// usageDialog is what the usage limit notice's link opens: the account
// panel the sidebar's account row opens, in a dialog. It keeps a panel of its
// own, so the sidebar's, which forgets a pending reset while it is shut, does
// not reach into it.
type usageDialog struct {
	state ui.DialogState
	open  bool
	panel profileFooter
	// of is the account a channel's line named, nil for the focused one.
	of *limitAccount
}

// layoutUsageDialog draws the dialog while it is open or fading, and answers
// what was picked in it for the window to apply: a login, or a limit reset.
// A pick closes it, as it closes the sidebar's panel.
func (u *window) layoutUsageDialog(gtx C, th *ui.Theme) sidebarAction {
	d := &u.usage
	var act sidebarAction
	if !d.open && !d.state.Animating(gtx) {
		d.panel.follow(u.model.quota, "", false)
		d.panel.reset.pending = ""
		return act
	}
	a, exists := u.model.focusedAccount()
	if d.of != nil {
		a, exists = d.of.sidebarAccount(), true
	}
	a, ok := d.panel.read(u.model, a, exists)
	on := th.On(th.Popover)
	d.panel.reset.act, d.panel.reset.profile, d.panel.reset.key = &act, effectiveProfile(a.profile.choice.shown), a.key
	dlg := th.Dialog(&d.state, d.open && ok, i18n.T("shell.planQuota.planUsage"), "")
	dlg.Root = &u.root
	dlg.Body = func(gtx C) D { return d.panel.panelBody(gtx, on, u.model, a, &act) }
	if dlg.Layout(gtx) || nothingToShow(exists, a, ok) || act.profilePick.key != "" || act.useReset != (resetRequest{}) {
		d.open = false
	}
	return act
}

// nothingToShow is whether the dialog has given up on its account: there is
// none, or its reading landed with nothing to offer. A reading still in
// flight keeps it waiting, drawn once the reading lands.
func nothingToShow(exists bool, a sidebarAccount, shows bool) bool {
	if !exists {
		return true
	}
	return !shows && (a.loaded || !a.readable)
}

// followQuota keeps the reading of session id watched while a composer
// draws its notice; settleQuota lets go of the ones no composer drew this
// frame. A pane is never dropped, so the watch follows what is drawn.
func (c *chatScreens) followQuota(q *planQuota, id string) {
	if c.quotaDrawn == nil {
		c.quotaDrawn, c.quotaWatch = map[string]bool{}, map[string]func(){}
	}
	c.quotaDrawn[id] = true
	if _, ok := c.quotaWatch[id]; !ok {
		c.quotaWatch[id] = q.watch(id)
	}
}

func (c *chatScreens) settleQuota() {
	for id, unwatch := range c.quotaWatch {
		if !c.quotaDrawn[id] {
			unwatch()
			delete(c.quotaWatch, id)
		}
	}
	clear(c.quotaDrawn)
}
