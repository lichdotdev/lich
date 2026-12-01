package main

import (
	"testing"
	"time"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
)

// The account row of a server's project reads the plan of the login on that
// server, from that server; a local project's goes back to this machine's.
func TestTheAccountRowFollowsTheActiveProjectsBackend(t *testing.T) {
	u, local, box := twoBackends(t)
	if !u.model.setActiveProject(backend.Key("box", "p")) {
		t.Fatal("the server's project is not open")
	}
	pf := &profileFooter{}
	t.Cleanup(func() { pf.follow(u.model.quota, "", false) })
	pf.account(u.model)
	if want := backend.Key("box", ""); pf.watching != want {
		t.Fatalf("the row watches %q, want the server's own login %q", pf.watching, want)
	}
	box.await(t, api.QuotaPlans.Name)
	noCall(t, local.gateBackend, api.QuotaPlans.Name)

	u.model.setActiveProject("p")
	pf.account(u.model)
	if pf.unwatch != nil && pf.watching != "" {
		t.Fatalf("back on the local project the row watches %q, want this machine's login or none", pf.watching)
	}
}

// notedSink is a desktop that hands what is raised to a channel.
type notedSink chan desktopNote

func (s notedSink) show(n desktopNote) { s <- n }
func (notedSink) withdraw(string)      {}

// A server's session waiting on the user is in the bell with the server's
// name, and the window raises its desktop notification, since the server's
// lich has no screen to raise it on.
func TestAServerSessionReachesTheBellAndTheDesktop(t *testing.T) {
	u, _, box := twoBackends(t)
	withLocalSession(u)
	notes := make(notedSink, 4)
	u.notifier = &notifier{prefs: notifyPrefs{attention: optInYes}, sink: notes, invalidate: func() {}, store: func(string, string) {}}
	u.model.notify = u.notifier.report

	box.push <- backendEvent(api.SessionStatusEvent.Name, api.SessionStatus{ID: "s1", State: statusWaiting})
	note := <-notes
	if want := backend.Key("box", "s1"); note.sessionID != want {
		t.Errorf("the desktop note is for %q, want %q", note.sessionID, want)
	}
	items := u.model.notifications()
	if len(items) != 1 || items[0].ID != backend.Key("box", "s1") || items[0].host != "box" {
		t.Fatalf("the bell holds %+v, want the server's session marked with its name", items)
	}
	select {
	case n := <-notes:
		t.Errorf("one report raised a second note: %+v", n)
	default:
	}
}

// A local session in the bell carries no host.
func TestALocalBellItemHasNoHost(t *testing.T) {
	u, _, _ := twoBackends(t)
	withLocalSession(u)
	u.model.setActiveProject(backend.Key("box", "p"))
	u.model.mu.Lock()
	_, err := u.model.status.apply(backendEvent(api.SessionStatusEvent.Name, api.SessionStatus{ID: "s1", State: statusWaiting}), time.Now())
	u.model.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	items := u.model.notifications()
	if len(items) != 1 || items[0].ID != "s1" || items[0].host != "" {
		t.Fatalf("the bell holds %+v, want the local session with no host", items)
	}
}
