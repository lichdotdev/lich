package main

import (
	"encoding/json"
	"net/http"
	"testing"

	"gioui.org/layout"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/ui"
)

// narrowPullsIsland is the island's width in a 900 wide window.
const narrowPullsIsland = 588

func TestThePullTabsStayWholeBesideAThreeDigitPlace(t *testing.T) {
	rows := make([]backend.PRSummary, 150)
	for i := range rows {
		rows[i].Number = i + 1
	}
	comments := make([]api.PRComment, 120)
	stub := &rpcStub{answer: func(method string, _ []json.RawMessage) (any, int) {
		switch method {
		case "project.ListPullRequests":
			return rows, http.StatusOK
		case "project.PullRequestConversation":
			return backend.PRConversation{Comments: comments}, http.StatusOK
		}
		return nil, http.StatusNotFound
	}}
	p := newPullsScreen(newPullsStore(t.Context(), stub.client(t), newForgeStore(stub.client(t), func() {}), func() {}), new(ui.Root))
	p.show(backend.Project{ID: "p", Path: "/repo"}, "main", 0)
	p.selected = 110
	waitFor(t, "the reads", func() bool {
		return p.store.list("/repo", pullsOpen).loaded && p.store.conversation("/repo", 110).loaded
	})
	d := backend.PRDetail{Number: 110, Commits: make([]backend.PRCommit, 100), ChangedFiles: 100}
	d.Checks.Total = 100
	var v pullView
	v.init()
	th := appTheme(t)
	inEveryLocale(t, func(t *testing.T) {
		gtx := fitContext(narrowPullsIsland)
		natural := naturalWidth(gtx, func(gtx C) D { return v.tabStrip(gtx, th, p, d) })
		var drawn, aside int
		tabs := func(gtx C) D {
			dims := v.tabStrip(gtx, th, p, d)
			drawn = dims.Size.X
			return dims
		}
		heading := func(gtx C, _ int, below layout.Widget) D {
			if below != nil {
				aside = naturalWidth(gtx, below)
			}
			return D{}
		}
		v.withToolbar(gtx, th, p, heading, tabs, func(C) D { return D{} })
		room := narrowPullsIsland - 2*gtx.Dp(pullsToolbarPad)
		if drawn != natural {
			t.Errorf("tabs drew %dpx of their %d", drawn, natural)
		}
		place := naturalWidth(gtx, func(gtx C) D { return v.stepper(gtx, th, p) })
		if together := natural+place > room; together != (aside > 0) {
			t.Errorf("tabs %d and place %d in %d: moved off the tabs' line = %v", natural, place, room, aside > 0)
		}
	})
}
