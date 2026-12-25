package main

import (
	"cmp"
	"log"
	"slices"
	"time"

	"gioui.org/op"
	"gioui.org/widget"

	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/grimoire"
	"github.com/lichdotdev/lich/native/ui"
)

type welcomeDecision uint8

const (
	// welcomeWait is detection not having answered yet, not a bare machine.
	welcomeWait welcomeDecision = iota
	welcomeSkip
	welcomeShow
)

// decideWelcome decides whether the Welcome opens by itself: the first launch,
// which no default provider was chosen in. It preselects the first provider
// installed, "" when there is none.
func decideWelcome(m providersMachine) (welcomeDecision, string) {
	if !m.loaded || len(m.list) == 0 {
		return welcomeWait, ""
	}
	if m.globals[providerDefaultKey] != "" {
		return welcomeSkip, ""
	}
	for _, p := range m.list {
		if p.installed {
			return welcomeShow, p.id
		}
	}
	return welcomeShow, ""
}

// welcome is the first screen of the first launch, and the menu's Welcome
// after it: every provider, installed and signed in from one place.
type welcome struct {
	// decided latches the first launch's decision, and firstRun is that it
	// opened the Welcome: closing it then stores the default. installed is
	// the shape, once a provider was found.
	decided, firstRun, installed bool
	open                         bool
	// tag takes the window's presses and keys while the Welcome is open;
	// signing is a login it ran that is still going, which Escape leaves.
	tag     bool
	signing bool
	// cont and skip are two buttons in one place, so no click is shared by
	// them. ready is which of the two stands: an agent is ready.
	cont, skip ui.Clickable
	ready      bool
	// order is the agents as they are drawn, fixed once per opening, and since
	// when the Welcome first waited to fix it.
	order []string
	since time.Time
	books widget.List
	tomes map[string]*tome
	// main is the default provider the screen last showed, the book with the
	// flame; mainSeen that it showed one at all.
	main     string
	mainSeen bool
	// shot pins providers to a state or a journey's frame, for a screenshot.
	shot map[string]tomeShot
}

func (w *welcome) tome(id string) *tome {
	if w.tomes == nil {
		w.tomes = map[string]*tome{}
	}
	if w.tomes[id] == nil {
		w.tomes[id] = new(tome)
	}
	return w.tomes[id]
}

// decide opens the Welcome on the first launch, once detection answered. The
// first time a provider is installed, at the decision or later, it switches
// the absent providers off and the preselected one on, as the dialog it
// replaces did, so the launch menus list what is there.
func (u *window) decideWelcome() {
	w, book := &u.welcome, u.model.providers
	if !w.decided {
		decision, _ := decideWelcome(book.snapshot())
		if decision == welcomeWait {
			return
		}
		w.decided, w.firstRun, w.open = true, decision == welcomeShow, decision == welcomeShow
	}
	if !w.firstRun || w.installed {
		return
	}
	_, preselect := decideWelcome(book.snapshot())
	if preselect == "" {
		return
	}
	w.installed = true
	for _, p := range book.snapshot().list {
		if !p.installed && p.enabled {
			u.enableHere(p.id, false)
		}
	}
	u.enableHere(preselect, true)
}

// enableHere switches a provider on or off on this computer, which the
// Welcome is about whatever scope Settings shows.
func (u *window) enableHere(id string, on bool) {
	flag := "0"
	if on {
		flag = "1"
	}
	u.model.providers.setEnabled(id, on)
	u.writeHere(providerEnabledKey(id), flag)
}

// writeHere stores value at key in this computer's Global, shown in its book
// at once, in order with Settings' own writes of that key there.
func (u *window) writeHere(key, value string) {
	book := u.model.providers
	book.setGlobal(key, value)
	u.settings.providers.enqueue(key+"\x00", func() {
		if err := u.client.SetSetting(u.ctx, key, "", value); err != nil {
			log.Printf("welcome: save %s: %v", key, err)
			return
		}
		book.changed(u.ctx)
	})
}

// reopenWelcome is the menu's Welcome. The login states are read again: a
// login finished in a terminal since shows.
func (u *window) reopenWelcome() {
	u.welcome.open = true
	go u.loadProfiles()
}

// closeWelcome is Continue, Escape and a login that needs the screen. On the
// first launch it stores the default provider; the menu's Welcome leaves the
// one chosen alone.
func (u *window) closeWelcome() {
	w := &u.welcome
	w.open, w.order, w.since = false, nil, time.Time{}
	m := u.model.providers.snapshot()
	if !w.firstRun || m.globals[providerDefaultKey] != "" {
		return
	}
	id := w.main
	if id == "" {
		id = resolveProjectDefaultProvider(m.launchList(), "", "")
	}
	u.writeHere(providerDefaultKey, id)
}

// welcomeOrderWait is how long the books wait for the logins of the agents
// found before they are drawn in an order without them.
const welcomeOrderWait = 2 * time.Second

// arrange is cells as they are drawn: the agents found on this computer
// first, the ready ones of those first. nil while that is not decided: the
// order is fixed once every found agent's login was read, or
// welcomeOrderWait passed, and then holds, so nothing jumps under the pointer.
func (w *welcome) arrange(gtx C, cells []welcomeCell) []welcomeCell {
	if len(cells) == 0 {
		return nil
	}
	if w.order == nil {
		if w.since.IsZero() {
			w.since = gtx.Now
		}
		deadline := w.since.Add(welcomeOrderWait)
		if gtx.Now.Before(deadline) && slices.ContainsFunc(cells, loginUnread) {
			gtx.Execute(op.InvalidateCmd{At: deadline})
			return nil
		}
		found := slices.Clone(cells)
		slices.SortStableFunc(found, func(a, b welcomeCell) int { return cmp.Compare(a.rank(), b.rank()) })
		for _, c := range found {
			w.order = append(w.order, c.p.id)
		}
	}
	drawn := slices.Clone(cells)
	slices.SortStableFunc(drawn, func(a, b welcomeCell) int {
		return cmp.Compare(slices.Index(w.order, a.p.id), slices.Index(w.order, b.p.id))
	})
	return drawn
}

func loginUnread(c welcomeCell) bool {
	return c.facts.installed && c.facts.needsLogin && !c.facts.known
}

func (c welcomeCell) rank() int {
	switch {
	case c.state == tomeReady:
		return 0
	case c.state.installed():
		return 1
	}
	return 2
}

// welcomeMain is the book that shows as the default: the stored default
// while it is ready, else the first ready provider, "" while none is.
func welcomeMain(stored string, ready []string) string {
	if slices.Contains(ready, stored) {
		return stored
	}
	if len(ready) > 0 {
		return ready[0]
	}
	return ""
}

// chooseMain makes id the default new sessions start with: the setting
// Settings › Providers writes, shown at once.
func (u *window) chooseMain(id string) { u.writeHere(providerDefaultKey, id) }

// welcomeFacts reads one provider's facts off the window's stores.
func (u *window) welcomeFacts(p providerInfo) tomeFacts {
	f := tomeFacts{installed: p.installed, install: u.model.installs.of("", p.id)}
	c := u.settings.providers.profiles(p.id)
	if c == nil || c.book == nil {
		return f
	}
	f.needsLogin = true
	profile, known := u.welcomeProfile(c)
	f.known, f.loggedIn = known, profile.LoggedIn
	d := c.flow.view()
	f.signingIn = d.open && d.kind == flowLogin && d.step != stepResult && d.target.Slug == profile.Slug
	return f
}

// welcomeProfile is the profile the provider's new sessions are born in, the
// one its Sign in logs in, and whether the book has read who is logged in.
func (u *window) welcomeProfile(c *profileSettings) (backend.Profile, bool) {
	slug := effectiveProfile(u.model.providers.snapshot().projectProfile(c.provider.kind, "").global)
	_, loaded := c.book.snapshot()
	if p, ok := c.book.find(slug); ok {
		return p, loaded
	}
	return backend.Profile{Slug: slug, Name: c.book.nameOf(slug)}, loaded
}

// welcomeAction is a click on a provider's button: install it, retry the
// install, open its install page where lich has none, or sign in.
func (u *window) welcomeAction(p providerInfo, s tomeState) {
	switch s {
	case tomeNotInstalled, tomeFailed:
		if !p.installable {
			u.settings.openExternal(p.docs)
			return
		}
		u.model.installProvider(u.ctx, u.client, p.id)
	case tomeSignedOut:
		c := u.settings.providers.profiles(p.id)
		profile, _ := u.welcomeProfile(c)
		if c.provider.terminalLogin {
			// The login runs in a shell card, which needs the screen.
			u.closeWelcome()
		}
		u.settings.startLogin(c, profile, nil)
	}
}

// signInBlocked reports a signed-out provider that cannot sign in from here:
// a terminal login needs a project to open its card in.
func (u *window) signInBlocked(p providerInfo) bool {
	c := u.settings.providers.profiles(p.id)
	if c == nil || !c.provider.terminalLogin {
		return false
	}
	_, ok := u.model.project()
	return !ok
}

// welcomeProviders are the providers the Welcome lists: every one with a book.
func welcomeProviders(m providersMachine) []providerInfo {
	var list []providerInfo
	for _, p := range m.list {
		if grimoire.Has(p.id) {
			list = append(list, p)
		}
	}
	return list
}
