package main

import (
	"testing"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
)

// offerRig is a window whose dock shows session s's artifacts, with sessions s
// and o for an agent to open a browser in.
func offerRig(t *testing.T) (*window, *artifactsTab) {
	t.Helper()
	tab, _, _, _ := viewerTab()
	u := &window{model: newModel(nil, func() {}), dock: &dock{tab: dockArtifacts, artifacts: tab},
		settings: new(settingsScreen), git: new(gitPanel), pulls: new(pullsScreen), usageView: new(usageScreen), extension: new(extensionScreen)}
	u.model.projects = []backend.Project{{ID: "p", Sessions: []backend.Session{{ID: "s", Label: "s"}, {ID: "o", Label: "o"}}}}
	return u, tab
}

func agentOpens(u *window, session string) {
	u.offerBrowser(api.BrowserState{Owner: session, Open: true, ByAgent: true})
}

func TestAnAgentsBrowserIsOfferedUnlessItsPageIsOnScreen(t *testing.T) {
	for name, c := range map[string]struct {
		arrange func(u *window, tab *artifactsTab)
		offered bool
	}{
		"its page in the dock":    {arrange: func(*window, *artifactsTab) {}},
		"a viewer of a file":      {func(_ *window, tab *artifactsTab) { tab.view.editor = &fileEditor{} }, true},
		"Settings over the stage": {func(u *window, _ *artifactsTab) { u.settings.open = true }, true},
		"Changes over the stage":  {func(u *window, _ *artifactsTab) { u.git.open = true }, true},
		"a grown extension panel": {func(u *window, _ *artifactsTab) {
			u.extPanel = &extensionPanel{covers: true}
		}, true},
		"the dock on another tab":    {func(u *window, _ *artifactsTab) { u.dock.tab = dockCode }, true},
		"the dock showing its list":  {func(_ *window, tab *artifactsTab) { tab.view = nil }, true},
		"the dock on another's page": {func(_ *window, tab *artifactsTab) { tab.view.active, tab.view.owner = "o", "o" }, true},
	} {
		t.Run(name, func(t *testing.T) {
			u, tab := offerRig(t)
			tab.show("s", "s", tab.all("s")[0].file)
			c.arrange(u, tab)
			agentOpens(u, "s")
			u.takeBrowserOffers()
			if got := u.toaster.Live("browser:s"); got != c.offered {
				t.Fatalf("offered %v, want %v", got, c.offered)
			}
		})
	}
}

// The offer arrives on the /events goroutine, which may neither read nor move
// what the frame is drawing: run with -race.
func TestAnOfferLeavesTheDockToTheFrame(t *testing.T) {
	u, tab := offerRig(t)
	tab.show("s", "s", tab.all("s")[0].file)
	view := tab.view
	done := make(chan struct{})
	go func() {
		defer close(done)
		agentOpens(u, "o")
	}()
	tab.view = view
	<-done
	u.takeBrowserOffers()
	if tab.view != view {
		t.Fatal("an offer for another session closed the open artifact")
	}
	if !u.toaster.Live("browser:o") {
		t.Fatal("the other session's browser was not offered")
	}
}
