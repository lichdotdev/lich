package main

import (
	"fmt"
	"image"
	"slices"
	"strings"
	"testing"

	"gioui.org/f32"
	"gioui.org/io/key"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/ui"
)

var rigSettingsSize = image.Pt(1200, 1000)

// browserFrames is Settings on project p's Browser page, its logins as given
// and pages as the sessions whose page is open.
func browserFrames(t *testing.T, logins api.BrowserLogins, pages ...string) (*settingsScreen, *frameRig, *gateBackend) {
	t.Helper()
	b := newGateBackend(t)
	logins.ID, logins.Supported = "p", true
	b.setAnswer(api.BrowserLoginsOf.Name, logins)
	var s *settingsScreen
	projects := []settingsProject{{id: "p", name: "repo"}, {id: "q", name: "another"}}
	r := newFrameRig(rigSettingsSize, func(gtx C, th *ui.Theme) {
		s.layoutLoginsDialog(gtx, th)
		s.layout(gtx, th, projects)
	})
	s = newSettingsScreen(t.Context(), clientOf(b.srv), new(ui.Root), r.invalidate)
	s.browser.pages = func(string, bool) []string { return pages }
	go func() {
		for range b.calls {
		}
	}()
	s.section, s.scope = sectionBrowser, "p"
	s.browser.store.set(logins)
	s.open, s.projects = true, projects
	return s, r, b
}

const (
	keepLine    = "Keep logins"
	savedLine   = "Saved site data"
	failedLine  = "Couldn't delete everything. Logins may still be saved."
	signInAgain = "Any site you signed in to will ask you to sign in again."
)

func TestTheBrowserPageIsOnlyAProjectsWhoseBrowserKeepsLogins(t *testing.T) {
	s, r, _ := browserFrames(t, api.BrowserLogins{})
	s.browser.store.set(api.BrowserLogins{ID: "windows"})
	remote := backend.Key("box", "p")
	for scope, want := range map[string]bool{"p": true, "": false, "windows": false, remote: false, serverScope("box"): false} {
		if got := s.shows(sectionBrowser, scope); got != want {
			t.Errorf("shown in %q = %v, want %v", scope, got, want)
		}
	}
	r.settle(t)
	s.nav.query.SetText("cookies")
	if hits := s.searchHits(); len(hits) == 0 {
		t.Error("the search misses the page in a project that has it")
	}
	s.scope = ""
	if hits := s.searchHits(); slices.ContainsFunc(hits, func(h settingHit) bool { return h.section == sectionBrowser }) {
		t.Errorf("Global's search finds a page it has not: %v", hits)
	}
	s.nav.query.SetText("")
	r.settle(t)
	if s.section != defaultSection {
		t.Errorf("Global shows section %q", s.section)
	}
}

func TestTheSavedRowIsThereOnlyWhileSomethingIsSaved(t *testing.T) {
	s, r, _ := browserFrames(t, api.BrowserLogins{Keep: true})
	r.settle(t)
	if r.shows(savedLine) {
		t.Fatal("nothing is saved and the row is there")
	}
	s.browser.store.set(api.BrowserLogins{ID: "p", Supported: true, Keep: true, Saved: true})
	r.settle(t)
	if !r.shows(savedLine) {
		t.Fatalf("no row for what is saved:\n%s", r.drawn())
	}
}

func TestTurningLoginsOnAsksFirst(t *testing.T) {
	s, r, b := browserFrames(t, api.BrowserLogins{}, "Fix the hover")
	r.settle(t)
	r.click(t, r.controlOf(t, keepLine))
	r.settle(t)
	if d := s.browser.current(); !d.open || d.ask != askKeep {
		t.Fatalf("dialog = %+v", d)
	}
	if _, desc, _ := s.browser.current().copy(); !strings.Contains(desc, "without encryption") || !strings.Contains(desc, "The page open in Fix the hover") {
		t.Errorf("it says %q", desc)
	}
	hold := make(chan struct{})
	b.holds.Store(api.BrowserKeepLogins.Name, hold)
	s.runLogins()
	if !s.browser.current().running {
		t.Error("not running")
	}
	close(hold)
	eventually(t, "the dialog to close", func() bool { return !s.browser.current().open })
}

func TestTurningOffWhatSavedNothingAsksNothing(t *testing.T) {
	s, r, b := browserFrames(t, api.BrowserLogins{Keep: true})
	hold := make(chan struct{})
	b.holds.Store(api.BrowserForgetLogins.Name, hold)
	r.settle(t)
	r.click(t, r.controlOf(t, keepLine))
	if d := s.browser.current(); d.open || !d.running || d.ask != askStop {
		t.Fatalf("dialog = %+v, want it running with no question", d)
	}
	if !s.browser.keep.Value {
		t.Error("the switch moved before anything was deleted")
	}
	close(hold)
	eventually(t, "it to end", func() bool { return !s.browser.current().running })
	if s.browser.current().open {
		t.Error("a dialog came up after it worked")
	}
}

// A deletion that fails says so where it was asked, or in the question
// nobody was asked, and Retry runs it again.
func TestAFailedDeletionSaysSoAndOffersRetry(t *testing.T) {
	for _, tc := range []struct {
		name, method string
		logins       api.BrowserLogins
		start        func(t *testing.T, s *settingsScreen, r *frameRig)
	}{
		{"delete", api.BrowserDeleteLogins.Name, api.BrowserLogins{Keep: true, Saved: true}, func(t *testing.T, s *settingsScreen, r *frameRig) {
			r.clickLabel(t, "Delete")
			r.settle(t)
			s.runLogins()
		}},
		{"turn off", api.BrowserForgetLogins.Name, api.BrowserLogins{Keep: true, Saved: true}, func(t *testing.T, _ *settingsScreen, r *frameRig) {
			r.click(t, r.controlOf(t, keepLine))
			r.clickLabel(t, "Stop and delete")
		}},
		{"turn off with nothing saved", api.BrowserForgetLogins.Name, api.BrowserLogins{Keep: true}, func(t *testing.T, _ *settingsScreen, r *frameRig) {
			r.click(t, r.controlOf(t, keepLine))
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s, r, b := browserFrames(t, tc.logins)
			b.failing.Store(tc.method, true)
			r.settle(t)
			tc.start(t, s, r)
			eventually(t, "it to fail", func() bool { return s.browser.current().failed })
			r.settle(t)
			if !r.shows(failedLine) || !r.shows("Retry") || !r.shows("Cancel") {
				t.Fatalf("the failure is not told:\n%s", r.drawn())
			}
			if !s.browser.keep.Value {
				t.Error("the switch is off after a failure")
			}
			hold := make(chan struct{})
			b.failing.Delete(tc.method)
			b.holds.Store(tc.method, hold)
			r.clickLabel(t, "Retry")
			r.frames(1)
			if r.shows(failedLine) {
				t.Error("the failure stays while it runs again")
			}
			// What runs cannot be walked away from.
			r.router.Queue(key.Event{Name: key.NameEscape, State: key.Press})
			r.frames(2)
			if !s.browser.current().open {
				t.Error("Escape closed the dialog while it ran")
			}
			close(hold)
			eventually(t, "the dialog to close", func() bool { return !s.browser.current().open })
		})
	}
}

// A turn off nobody was asked about runs with no dialog, and the person can
// go on to another project: its end is not an answer to anything there.
func TestATurnOffEndsInItsOwnProject(t *testing.T) {
	for _, fails := range []bool{false, true} {
		t.Run(fmt.Sprintf("fails=%v", fails), func(t *testing.T) {
			s, r, b := browserFrames(t, api.BrowserLogins{Keep: true})
			s.browser.store.set(api.BrowserLogins{ID: "q", Supported: true, Keep: true, Saved: true})
			hold := make(chan struct{})
			b.holds.Store(api.BrowserForgetLogins.Name, hold)
			if fails {
				b.failing.Store(api.BrowserForgetLogins.Name, true)
			}
			r.settle(t)
			r.click(t, r.controlOf(t, keepLine))
			s.scope = "q"
			r.settle(t)
			r.clickLabel(t, "Delete")
			r.settle(t)
			if d := s.browser.current(); d.open || !d.running || d.project != "p" {
				t.Fatalf("dialog = %+v, want p's turn off alone", d)
			}
			close(hold)
			eventually(t, "it to end", func() bool { return !s.browser.current().running })
			r.settle(t)
			if r.shows(failedLine) || r.shows("Retry") {
				t.Fatalf("q hears of p's:\n%s", r.drawn())
			}
			if fails {
				s.scope = "p"
				r.settle(t)
				if !r.shows(failedLine) {
					t.Fatalf("p does not hear of its own failure:\n%s", r.drawn())
				}
				s.scope = "q"
				r.settle(t)
			}
			r.clickLabel(t, "Delete")
			if d := s.browser.current(); !d.open || d.failed || d.project != "q" || d.ask != askDelete {
				t.Fatalf("dialog = %+v, want q's question", d)
			}
		})
	}
}

func TestAFailedTurnOnSaysSoAndOffersRetry(t *testing.T) {
	s, r, b := browserFrames(t, api.BrowserLogins{})
	b.failing.Store(api.BrowserKeepLogins.Name, true)
	r.settle(t)
	r.click(t, r.controlOf(t, keepLine))
	r.settle(t)
	s.runLogins()
	eventually(t, "it to end", func() bool { return !s.browser.current().running })
	r.settle(t)
	if !r.shows("Couldn't turn this on.") || r.shows(failedLine) || !r.shows("Retry") || s.browser.keep.Value {
		t.Fatalf("the failure is not told:\n%s", r.drawn())
	}
	b.failing.Delete(api.BrowserKeepLogins.Name)
	r.clickLabel(t, "Retry")
	eventually(t, "the dialog to close", func() bool { return !s.browser.current().open })
}

func TestTheDialogsCountThePagesTheyTouch(t *testing.T) {
	for _, tc := range []struct {
		ask   loginsAsk
		pages []string
		want  string
	}{
		{askDelete, nil, signInAgain},
		{askDelete, []string{"A"}, signInAgain + " The page open in A reloads without this data."},
		{askStop, []string{"A", "B", "C"}, "This deletes the saved site data. " + signInAgain + " The pages open in 3 sessions reload without this data."},
	} {
		if _, got, _ := (loginsDialog{ask: tc.ask, pages: tc.pages}).copy(); got != tc.want {
			t.Errorf("says %q, want %q", got, tc.want)
		}
	}
}

// Every agent's page counts the same: what leaves one out is the sandbox.
func TestLoginPagesAreTheProjectsOutsideTheSandbox(t *testing.T) {
	m := newModel(nil, func() {})
	sessions := []backend.Session{{ID: "keeps", Label: "Keeps"}, {ID: "plain", Label: "Plain"}, {ID: "row", Label: "Row", Sandbox: sandboxed}, {ID: "live", Label: "Live"}, {ID: "none", Label: "None"}}
	m.projects = []backend.Project{{ID: "p", Sessions: sessions}, {ID: "q", Sessions: []backend.Session{{ID: "other", Label: "Other"}}}}
	m.sandbox["live"] = sandboxEvent{ID: "live", Confined: true}
	for _, id := range []string{"keeps", "plain", "row", "live", "other"} {
		m.browsers.states[id] = api.BrowserState{Owner: id, Open: true, KeepsLogins: id == "keeps"}
	}
	if got := m.loginPages("p", false); !slices.Equal(got, []string{"Plain"}) {
		t.Errorf("pages that keep none = %v", got)
	}
	if got := m.loginPages("p", true); !slices.Equal(got, []string{"Keeps"}) {
		t.Errorf("pages that keep theirs = %v", got)
	}
}

func TestAServersLoginsAreNotRead(t *testing.T) {
	store := &loginsStore{}
	if err := store.load(t.Context(), nil, backend.Key("box", "p")); err != nil || len(store.byProject) != 0 {
		t.Fatalf("read %v, %v", store.byProject, err)
	}
}

func TestTheSwitchAsksAgainAfterACancel(t *testing.T) {
	s, r, _ := browserFrames(t, api.BrowserLogins{})
	r.settle(t)
	for range 3 {
		r.click(t, r.controlOf(t, keepLine))
		if !s.browser.current().open {
			t.Fatal("the click asked nothing")
		}
		r.clickLabel(t, "Cancel")
		if s.browser.current().open {
			t.Fatal("Cancel left the dialog open")
		}
		r.settle(t)
	}
}

// The key stands in the toolbar only while the page keeps its logins, and
// opens the page that decides it.
func TestTheToolbarsKeyOpensTheProjectsBrowserPage(t *testing.T) {
	u, b := newGateWindow(t)
	go func() {
		for range b.calls {
		}
	}()
	u.model.projects = []backend.Project{{ID: "p", Name: "repo", Sessions: []backend.Session{{ID: "s", Label: "s"}}}}
	u.browserZoom = defaultZoom
	p := &browserPaneUI{queue: newBrowserQueue(), copied: make(chan string, 1), notes: newBrowserNotes()}
	st := api.BrowserState{Open: true, Tabs: []api.BrowserTab{{ID: "a", Title: "Alpha", Front: true}}}
	r := newFrameRig(image.Pt(700, 40), func(gtx C, th *ui.Theme) {
		u.theme = th
		u.browserToolbar(gtx, p, "s", st)
	})
	buttons := func() (xs []int) {
		for _, n := range r.nodes() {
			if d := n.Desc; d.Gestures != 0 && d.Bounds.Dx() == int(ui.IconActionSize) {
				xs = append(xs, d.Bounds.Min.X)
			}
		}
		slices.Sort(xs)
		return slices.Compact(xs)
	}
	r.settle(t)
	without := buttons()
	st.KeepsLogins = true
	r.settle(t)
	with := buttons()
	if len(with) != len(without)+1 {
		t.Fatalf("buttons at %v, and at %v while logins are kept", without, with)
	}
	r.click(t, f32.Pt(float32(with[3])+5, 20)) // after back, forward and reload
	if s := u.settings; !s.open || s.scope != "p" || s.section != sectionBrowser {
		t.Fatalf("Settings open %v on scope %q, section %q", s.open, s.scope, s.section)
	}
}
