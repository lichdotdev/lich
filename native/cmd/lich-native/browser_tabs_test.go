package main

import (
	"image"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/unit"

	"github.com/lichdotdev/lich/api"
)

func TestTabLabelFallsBackFromTitleToAddressToBlank(t *testing.T) {
	cases := []struct {
		tab  api.BrowserTab
		want string
	}{
		{api.BrowserTab{Title: "Lotes", URL: "https://erp.example/lotes"}, "Lotes"},
		{api.BrowserTab{URL: "https://erp.example/lotes"}, displayURL("https://erp.example/lotes")},
		{api.BrowserTab{URL: "about:blank"}, "New tab"},
	}
	for _, c := range cases {
		if got := tabLabel(c.tab); got != c.want {
			t.Errorf("tabLabel(%+v) = %q, want %q", c.tab, got, c.want)
		}
	}
}

func TestAgentCursorQueuesTabActions(t *testing.T) {
	var c agentCursor
	markSeq++
	c.take([]browserMark{{seq: markSeq, at: time.Now(), action: "tab-select", tab: "T1"}})
	if len(c.pending) != 1 {
		t.Fatalf("pending = %+v, want the tab action queued", c.pending)
	}
}

func TestTabPointLandsOnWhatTheTabActionPressed(t *testing.T) {
	gtx := layout.Context{Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Constraints: layout.Exact(image.Pt(700, 400))}
	p := &browserPaneUI{}
	p.tabs.widgets("T1")
	p.tabs.at["T1"] = image.Rect(100, 8, 200, 36)
	p.tabs.closeAt["T1"] = image.Rect(180, 14, 196, 30)
	p.tabs.newAt = image.Rect(204, 8, 232, 36)
	cases := map[string]f32.Point{
		"tab-select": f32.Pt(150, 22),
		"tab-close":  f32.Pt(188, 22),
		"tab-new":    f32.Pt(218, 22),
	}
	for action, want := range cases {
		if got := tabPoint(gtx, p, browserMark{action: action, tab: "T1"}); got != want {
			t.Errorf("%s lands at %v, want %v", action, got, want)
		}
	}
	if got := tabPoint(gtx, p, browserMark{action: "tab-select", tab: "gone"}); got != f32.Pt(114, 22) {
		t.Errorf("a tab never drawn lands at %v, want the start of the tabs", got)
	}
}

func TestOneTabIsAlwaysInFront(t *testing.T) {
	a, b := api.BrowserTab{ID: "a", URL: "http://a"}, api.BrowserTab{ID: "b", URL: "http://b"}
	front := func(st api.BrowserState) string {
		for _, tab := range frontedTabs(st) {
			if tab.Front {
				return tab.ID
			}
		}
		return "none"
	}
	for _, c := range []struct {
		name string
		st   api.BrowserState
		want string
	}{
		{"the one marked", api.BrowserState{Tabs: []api.BrowserTab{{ID: "a", Front: true}, b}}, "a"},
		{"none marked, the pane's URL", api.BrowserState{URL: "http://a", Tabs: []api.BrowserTab{a, b}}, "a"},
		{"none marked, no URL match", api.BrowserState{Tabs: []api.BrowserTab{a, b}}, "b"},
		{"none listed", api.BrowserState{URL: "http://a"}, ""},
	} {
		if got := front(c.st); got != c.want {
			t.Errorf("%s: front is %q, want %q", c.name, got, c.want)
		}
	}
}
