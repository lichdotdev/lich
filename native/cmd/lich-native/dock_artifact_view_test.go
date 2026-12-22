package main

import (
	"image"
	"slices"
	"testing"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/ui"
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

// dockHeaderOf is a dock of the given width with name open over a list of two.
func dockHeaderOf(t *testing.T, name string, width int) *frameRig {
	t.Helper()
	store := new(artifactStore)
	store.apply(backend.SessionArtifacts{SessionID: "s", Files: []backend.Artifact{{Name: name, Path: "/art/s/" + name}, {Name: "z.html", Path: "/art/s/z.html"}}})
	tab := newArtifactsTab(store)
	tab.peers = func(string) []backend.Session { return []backend.Session{{ID: "s"}} }
	tab.headed, tab.onStage = func(string) bool { return false }, func(string) bool { return false }
	tab.load = func(string, string, string) {}
	tab.address = func(string) string { return "" }
	tab.page = func(C, string) {}
	d := newDock(newCodeTab(nil, func() {}, new(commentStore), func(ui.Toast) {}, func(string, string, int) {}), tab, nil)
	d.tab = dockArtifacts
	var root ui.Root
	r := newFrameRig(image.Pt(width, 400), func(gtx C, th *ui.Theme) {
		if _, err := d.layout(gtx, th, &root, dockInput{sessionID: "s"}); err != nil {
			t.Fatal(err)
		}
	})
	tab.show("s", "s", backend.Artifact{Name: name, Path: "/art/s/" + name})
	r.frame()
	return r
}

func TestThePlaceInTheListGoesBeforeTheNameIsCut(t *testing.T) {
	if r := dockHeaderOf(t, "a.html", 400); !r.shows("1 of 2") {
		t.Errorf("a short name lost its place:\n%s", r.drawn())
	}
	long := "weekly-queue-report-for-the-whole-team.html"
	if r := dockHeaderOf(t, long, 400); r.shows("1 of 2") || !r.shows(long) {
		t.Errorf("a long name keeps the place beside it:\n%s", r.drawn())
	}
}

func TestTheRowsMenuStandsWhereItsAgeDid(t *testing.T) {
	var shown []bool
	rest := func(C) D { shown = append(shown, false); return D{Size: image.Pt(30, 10)} }
	more := func(C) D { shown = append(shown, true); return D{Size: image.Pt(16, 16)} }
	for _, hovered := range []bool{false, true} {
		var ops op.Ops
		gtx := layout.Context{Ops: &ops, Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Constraints: layout.Constraints{Max: image.Pt(200, 28)}}
		if d := rowEnd(gtx, hovered, rest, more); d.Size.X != 30 {
			t.Errorf("hovered %v: %d wide, want the age's 30", hovered, d.Size.X)
		}
	}
	// The age is measured both times; only the second draws the menu.
	if !slices.Equal(shown, []bool{false, false, true}) {
		t.Errorf("drew %v", shown)
	}
}
