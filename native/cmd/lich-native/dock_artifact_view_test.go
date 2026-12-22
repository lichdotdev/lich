package main

import (
	"slices"
	"testing"

	"github.com/lichdotdev/lich/native/backend"
)

// viewerTab is the Artifacts tab of session s with a page and another of its
// project, recording what reaches the browser.
func viewerTab() (t *artifactsTab, loaded, staged *[]string, onStage *bool) {
	store := new(artifactStore)
	store.apply(backend.SessionArtifacts{SessionID: "s", Files: []backend.Artifact{{Name: "report.html", Path: "/art/s/report.html"}}})
	store.apply(backend.SessionArtifacts{SessionID: "o", Files: []backend.Artifact{{Name: "queue.html", Path: "/art/o/queue.html"}}})
	t = newArtifactsTab(store)
	loaded, staged, onStage = new([]string), new([]string), new(bool)
	t.peers = func(string) []backend.Session { return []backend.Session{{ID: "s"}, {ID: "o"}} }
	t.headed = func(string) bool { return false }
	t.onStage = func(string) bool { return *onStage }
	t.load = func(_, from, name string) { *loaded = append(*loaded, from+"/"+name) }
	t.open = func(_, from, name string) { *staged = append(*staged, from+"/"+name) }
	return t, loaded, staged, onStage
}

func TestAPageOpensInTheDockUntilItIsTakenToTheStage(t *testing.T) {
	tab, loaded, staged, onStage := viewerTab()
	file := tab.all("s")[0].file
	tab.show("s", "s", file)
	if v := tab.viewing("s"); v == nil || v.file.Name != "report.html" {
		t.Fatalf("viewing %+v, want report.html", v)
	}
	if !slices.Equal(*loaded, []string{"s/report.html"}) || len(*staged) != 0 {
		t.Fatalf("loaded %v, staged %v", *loaded, *staged)
	}
	tab.outside("s", "s", file)
	*onStage = true
	if tab.viewing("s") != nil {
		t.Error("the dock still draws a page the stage draws")
	}
	if !slices.Equal(*staged, []string{"s/report.html"}) {
		t.Errorf("staged %v", *staged)
	}
}

func TestTheOpenArtifactIsItsSessionsAlone(t *testing.T) {
	tab, _, _, _ := viewerTab()
	tab.show("s", "o", tab.all("s")[1].file)
	if tab.viewing("o") != nil {
		t.Error("another session on screen still shows the file")
	}
	if tab.viewing("s") != nil {
		t.Error("the file came back once the session was left")
	}
}

func TestABrowserWithItsOwnWindowTakesThePageThere(t *testing.T) {
	tab, loaded, staged, _ := viewerTab()
	tab.headed = func(string) bool { return true }
	tab.show("s", "s", tab.all("s")[0].file)
	if tab.viewing("s") != nil || len(*loaded) != 0 || !slices.Equal(*staged, []string{"s/report.html"}) {
		t.Errorf("viewing %+v, loaded %v, staged %v", tab.view, *loaded, *staged)
	}
}

func TestOnlyAnotherSiteCountsAsALinkOut(t *testing.T) {
	v := &artifactView{file: backend.Artifact{Name: "report.html"}}
	for i, c := range []struct {
		address string
		out     bool
	}{
		{"https://example.com/before", false},
		{"http://127.0.0.1:4100/s/report.html", false},
		{"http://127.0.0.1:4100/s/other.html#spec", false},
		{"https://example.com/spec", true},
		{"http://127.0.0.1:4100/s/report.html", false},
	} {
		if got := v.wentOut(c.address); got != c.out {
			t.Errorf("step %d, %s: out %v, want %v", i, c.address, got, c.out)
		}
	}
}
