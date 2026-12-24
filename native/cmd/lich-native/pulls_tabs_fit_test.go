package main

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/ui"
)

// narrowPullsIsland is a pane under factsSplitWidth, narrowestPullsPane the
// one beside the list at pullsSingleWidth.
const (
	narrowPullsIsland  = 588
	narrowestPullsPane = 539
)

// The tabs neither shrink nor cut, whatever their counts, in the narrowest
// pane beside the list.
func TestThePullTabsStayWholeWithThreeDigitCounts(t *testing.T) {
	comments := make([]api.PRComment, 120)
	stub := &rpcStub{answer: func(method string, _ []json.RawMessage) (any, int) {
		if method == "project.PullRequestConversation" {
			return backend.PRConversation{Comments: comments}, http.StatusOK
		}
		return nil, http.StatusNotFound
	}}
	p := newPullsScreen(newPullsStore(t.Context(), stub.client(t), newForgeStore(stub.client(t), func() {}), func() {}), new(ui.Root))
	p.show(backend.Project{ID: "p", Path: "/repo"}, "main", 0)
	p.selected = 110
	waitFor(t, "the read", func() bool {
		return p.store.conversation("/repo", 110).loaded
	})
	d := backend.PRDetail{Number: 110, Commits: make([]backend.PRCommit, 100), ChangedFiles: 100}
	d.Checks.Total = 100
	var v pullView
	v.init()
	th := appTheme(t)
	inEveryLocale(t, func(t *testing.T) {
		gtx := fitContext(narrowestPullsPane)
		natural := naturalWidth(gtx, func(gtx C) D { return v.tabStrip(gtx, th, p, d) })
		var drawn int
		tabs := func(gtx C) D {
			dims := v.tabStrip(gtx, th, p, d)
			drawn = dims.Size.X
			return dims
		}
		v.withToolbar(gtx, th, p, nil, tabs, func(C) D { return D{} })
		if drawn != natural {
			t.Errorf("tabs drew %dpx of their %d", drawn, natural)
		}
	})
}
