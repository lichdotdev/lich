package main

import (
	"image"
	"testing"

	"gioui.org/font/gofont"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/text"
	"gioui.org/unit"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/ui"
)

func cardBodyHeight(sv sessionView, hovered bool) int {
	s := newSidebar(&ui.Root{})
	th := &ui.Theme{Palette: ui.Dark, Shaper: text.NewShaper(text.WithCollection(gofont.Collection())), Surface: ui.Dark.Sidebar}
	var ops op.Ops
	gtx := layout.Context{Ops: &ops, Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Constraints: layout.Constraints{Max: image.Pt(300, 4000)}}
	more := func(gtx layout.Context) layout.Dimensions { return layout.Dimensions{Size: image.Pt(16, 16)} }
	return s.cardBody(gtx, th, &sv, more, hovered).Size.Y
}

func TestCardIsOneLineInEveryState(t *testing.T) {
	idle := sessionView{ID: "s1", Label: "Docs", shown: "/home/me/repo", git: backend.DiffStats{Branch: "main"}}
	rest := cardBodyHeight(idle, false)
	busy := idle
	busy.status = statusBusy
	waiting := idle
	waiting.status = statusWaiting
	pinned := idle
	pinned.Pinned = true
	git := idle
	git.pr = &backend.PullRequest{Number: 990}
	git.git = backend.DiffStats{Branch: "main", Files: 3, Added: 84, Deleted: 31}
	cases := map[string]struct {
		sv      sessionView
		hovered bool
	}{
		"busy": {busy, false}, "waiting": {waiting, false}, "pinned": {pinned, true}, "hovered": {idle, true}, "pr and diff": {git, false},
	}
	for name, c := range cases {
		if got := cardBodyHeight(c.sv, c.hovered); got != rest {
			t.Errorf("%s card is %dpx tall, at rest %dpx", name, got, rest)
		}
	}
}

func TestNewSessionHereOpensInTheCardsCheckoutAndFolder(t *testing.T) {
	s := &sidebar{launchProviders: []launchProvider{{id: "claude", name: "Claude Code"}}}
	sv := treeSession("a", "", "/wt/a")
	sv.Folder = "Apps"
	var act sidebarAction
	e := s.newSessionHere(&sv, &act)
	if len(e.Sub) == 0 {
		t.Fatal("the entry offers no provider")
	}
	e.Sub[0].OnClick()
	if want := (launchRequest{kind: "claude", dir: "/wt/a", folder: "Apps"}); act.launch != want {
		t.Fatalf("launch %+v, want %+v", act.launch, want)
	}
}

func TestNewSessionHereClickOpensTheDefaultInTheCardsCheckout(t *testing.T) {
	s := &sidebar{launchProviders: []launchProvider{{id: "claude", name: "Claude Code"}, {id: "codex", name: "Codex"}}, defaultKind: "codex"}
	sv := treeSession("a", "", "/wt/a")
	sv.Folder = "Apps"
	var act sidebarAction
	s.newSessionHere(&sv, &act).OnClick()
	if want := (launchRequest{kind: "codex", dir: "/wt/a", folder: "Apps"}); act.launch != want {
		t.Fatalf("launch %+v, want %+v", act.launch, want)
	}
}

func TestABotRowLeadsWithItsLookEvenAsAMother(t *testing.T) {
	cases := []struct {
		name string
		look string
		kids int
		hot  bool
		want cardLead
	}{
		{"session", "", 0, false, leadRing},
		{"mother session", "", 2, true, leadRing},
		{"bot", "king", 0, false, leadLook},
		{"bot with children", "king", 2, false, leadLook},
		{"bot with children under the pointer", "king", 2, true, leadLook},
	}
	for _, c := range cases {
		sv := sessionView{look: c.look}
		if c.look != "" {
			sv.role = "Engineer"
		}
		sv.place.kids, sv.place.hot = c.kids, c.hot
		if got := cardLeadOf(&sv); got != c.want {
			t.Errorf("%s: lead = %v, want %v", c.name, got, c.want)
		}
	}
}

// A bot's row is its look, name and role: the look already names it, so the
// row paints the same whatever provider runs it. A session that is no bot
// keeps its provider's mark.
func TestABotRowCarriesNoProviderMark(t *testing.T) {
	paint := func(kind, role string) string {
		sv := sessionView{ID: "s1", Label: "Releaser", role: role, Kind: kind}
		if role != "" {
			sv.look = "king"
		}
		s := newSidebar(&ui.Root{})
		more := func(gtx C) D { return D{Size: image.Pt(16, 16)} }
		r := newFrameRig(image.Pt(300, 40), func(gtx C, th *ui.Theme) { s.cardBody(gtx, th, &sv, more, false) })
		drawn, _ := r.frame()
		return drawn
	}
	if paint("claude", "") == paint("codex", "") {
		t.Fatal("a session row paints the same for two providers: the check below proves nothing")
	}
	if paint("claude", "Reviewer") != paint("codex", "Reviewer") {
		t.Error("a bot row paints its provider")
	}
	rows := []sessionView{
		{ID: "a", Label: "Releaser", role: "Publisher", look: "king"},
		{ID: "b", Label: "Reviewer", role: "Reviewer", look: "smith"},
		{ID: "c", Label: "Docs"},
	}
	s := newSidebar(&ui.Root{})
	more := func(gtx C) D { return D{Size: image.Pt(16, 16)} }
	r := newFrameRig(image.Pt(280, 100), func(gtx C, th *ui.Theme) {
		th.Surface = th.Sidebar
		var list []layout.FlexChild
		for i := range rows {
			rows[i].Kind = "claude"
			list = append(list, layout.Rigid(func(gtx C) D { return s.cardBody(gtx, th, &rows[i], more, false) }))
		}
		layout.Flex{Axis: layout.Vertical}.Layout(gtx, list...)
	})
	r.frame()
	writeShot(t, r, "sidebar-bots-no-provider.png")
}

// The open sidebar reads the default agent itself: it was only read by the
// collapsed column's header, so New session here opened no default.
func TestTheOpenSidebarReadsTheDefaultAgent(t *testing.T) {
	m := newModel(nil, func() {})
	m.providers = &providerBook{machine: providersMachine{list: []providerInfo{{id: "claude", name: "Claude Code", installed: true, enabled: true}}}}
	s := newSidebar(&ui.Root{})
	r := newFrameRig(image.Pt(600, 600), func(gtx C, th *ui.Theme) { s.layout(gtx, th, m, "") })
	r.frame()
	if want := m.newSessionKind(); want == "" || s.defaultKind != want {
		t.Fatalf("the sidebar's default agent is %q, want %q", s.defaultKind, want)
	}
}
