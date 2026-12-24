package main

import (
	"slices"
	"testing"
)

var railExt = []string{"ext:a/main", "ext:b/main", "ext:c/main"}

func shownAll(l railLayout, ext []string) (top, foot []string) {
	return l.shown(ext, func(id string) bool { return !l.isHidden(id) })
}

func wantGroups(t *testing.T, name string, l railLayout, ext, top, foot []string) {
	t.Helper()
	gotTop, gotFoot := shownAll(l, ext)
	if !slices.Equal(gotTop, top) || !slices.Equal(gotFoot, foot) {
		t.Errorf("%s: top %v foot %v, want %v and %v", name, gotTop, gotFoot, top, foot)
	}
}

func TestTheRailsTopGivesWayFirstThenItsFoot(t *testing.T) {
	top := []string{"a", "b", "c", "d"}
	foot := []string{"w", "x", "y"}
	for _, c := range []struct {
		slots                int
		keep                 string
		wantTop, wantFoot, m []string
	}{
		{slots: 7, wantTop: top, wantFoot: foot},
		{slots: 6, wantTop: []string{"a", "b"}, wantFoot: foot, m: []string{"c", "d"}},
		{slots: 4, wantTop: []string{}, wantFoot: foot, m: []string{"a", "b", "c", "d"}},
		{slots: 3, wantTop: []string{}, wantFoot: []string{"w", "x"}, m: []string{"a", "b", "c", "d", "y"}},
		{slots: 0, wantTop: []string{}, wantFoot: []string{}, m: []string{"a", "b", "c", "d", "w", "x", "y"}},
		{slots: 6, keep: "d", wantTop: []string{"a", "d"}, wantFoot: foot, m: []string{"c", "b"}},
	} {
		gotTop, gotFoot, menu := railFit(top, foot, c.slots, c.keep)
		if !slices.Equal(gotTop, c.wantTop) || !slices.Equal(gotFoot, c.wantFoot) || !slices.Equal(menu, c.m) {
			t.Errorf("%d slots, keep %q: top %v foot %v menu %v, want %v, %v and %v",
				c.slots, c.keep, gotTop, gotFoot, menu, c.wantTop, c.wantFoot, c.m)
		}
	}
}

func TestEveryRailScreenMoves(t *testing.T) {
	base := railLayout{}
	ext := railExt[:1]
	def := []string{"agents", "pulls", "services", "usage", "ext:a/main"}
	foot := []string{"bell", "extensions", "guides", "settings"}
	wantGroups(t, "default", base, ext, def, foot)
	wantGroups(t, "down the top", base.take(ext, "agents", "services"), ext,
		[]string{"pulls", "services", "agents", "usage", "ext:a/main"}, foot)
	wantGroups(t, "up the top", base.take(ext, "ext:a/main", "pulls"), ext,
		[]string{"agents", "ext:a/main", "pulls", "services", "usage"}, foot)
	wantGroups(t, "foot to top", base.take(ext, "guides", "services"), ext,
		[]string{"agents", "pulls", "guides", "services", "usage", "ext:a/main"}, []string{"bell", "extensions", "settings"})
	wantGroups(t, "top to foot", base.take(ext, "agents", "extensions"), ext,
		[]string{"pulls", "services", "usage", "ext:a/main"}, []string{"bell", "extensions", "agents", "guides", "settings"})
	wantGroups(t, "to the foot's end", base.move(ext, "usage", true, ""), ext,
		[]string{"agents", "pulls", "services", "ext:a/main"}, []string{"bell", "extensions", "guides", "settings", "usage"})
}

func TestMoveUpAndDownCrossTheGroups(t *testing.T) {
	shown := func(string) bool { return true }
	l := railLayout{}
	if _, can := l.step(nil, shown, "agents", -1); can {
		t.Error("the first screen moves up")
	}
	if _, can := l.step(nil, shown, "settings", 1); can {
		t.Error("the last screen moves down")
	}
	down, _ := l.step(nil, shown, "usage", 1)
	wantGroups(t, "the top's last goes down", down, nil,
		[]string{"agents", "pulls", "services"}, []string{"usage", "bell", "extensions", "guides", "settings"})
	up, _ := down.step(nil, shown, "usage", -1)
	wantGroups(t, "and back", up, nil, railDefaultTop, railDefaultFoot)
	// A screen not on show is stepped over, and keeps its place.
	noServices := func(id string) bool { return id != "services" }
	over, _ := l.step(nil, noServices, "usage", -1)
	wantGroups(t, "over an absent one", over, nil, []string{"agents", "usage", "pulls", "services"}, railDefaultFoot)
}

func TestANewExtensionEntersAtTheTopsEndAndOneThatLeftKeepsItsPlace(t *testing.T) {
	two := []string{"ext:b/main", "ext:c/main"}
	l := railLayout{}.take(two, "ext:c/main", "pulls")
	l, adopted := l.adopt(railExt)
	if !adopted {
		t.Fatal("the new extension was not written in")
	}
	arranged := []string{"agents", "ext:c/main", "pulls", "services", "usage", "ext:b/main", "ext:a/main"}
	wantGroups(t, "new", l, railExt, arranged, railDefaultFoot)

	gone := []string{"ext:a/main", "ext:b/main"}
	if _, adopted := l.adopt(gone); adopted {
		t.Error("an extension that left rewrote the order")
	}
	moved := l.take(gone, "usage", "agents")
	wantGroups(t, "back", moved, railExt,
		[]string{"usage", "agents", "ext:c/main", "pulls", "services", "ext:b/main", "ext:a/main"}, railDefaultFoot)
}

func TestResetOrderShowsOnlyAfterAChangeAndLeavesTheHidden(t *testing.T) {
	l := railLayout{}.hide("usage")
	if l.changed(railExt) {
		t.Error("hiding alone counts as a new order")
	}
	moved := l.take(railExt, "agents", "usage")
	if !moved.changed(railExt) {
		t.Error("a moved screen does not count as a new order")
	}
	if back := moved.take(railExt, "agents", "pulls"); back.changed(railExt) {
		t.Error("the default order, put back by hand, still counts as changed")
	}
	reset := moved.reset()
	if reset.changed(railExt) || !reset.isHidden("usage") {
		t.Errorf("after reset: changed %v, hidden %v", reset.changed(railExt), reset.Hidden)
	}
}

func TestAHiddenScreenComesBackWhereItWas(t *testing.T) {
	l := railLayout{}.take(nil, "usage", "pulls").hide("usage")
	wantGroups(t, "hidden", l, nil, []string{"agents", "pulls", "services"}, railDefaultFoot)
	wantGroups(t, "back", l.unhide("usage"), nil, []string{"agents", "usage", "pulls", "services"}, railDefaultFoot)
	if railLayout := l.hide("agents"); railLayout.isHidden("agents") {
		t.Error("Agents was hidden")
	}
}

func TestARailSettingThatCannotBeReadIsTheDefault(t *testing.T) {
	for _, raw := range []string{"", "{", "null", "[]", `{"top":["usage"]}`, `{"v":2,"top":["usage"],"hidden":["pulls"]}`, `{"v":1,"top":3}`} {
		if l := parseRailLayout(raw); l.arranged() || len(l.Hidden) > 0 {
			t.Errorf("parseRailLayout(%q) = %+v, want the default", raw, l)
		}
	}
	l := parseRailLayout(`{"v":1,"top":["usage","usage","nope","ext:a/main"],"foot":["ext:a/main","bell"],"hidden":["agents","usage","usage"]}`)
	if !slices.Equal(l.Top, []string{"usage", "ext:a/main"}) || !slices.Equal(l.Foot, []string{"bell"}) || !slices.Equal(l.Hidden, []string{"usage"}) {
		t.Errorf("unknown, repeated and Agents hidden: %+v", l)
	}
	// What the setting does not name is still on the rail.
	wantGroups(t, "partial", l, nil, []string{"ext:a/main", "agents", "pulls", "services"}, []string{"bell", "extensions", "guides", "settings"})
}
