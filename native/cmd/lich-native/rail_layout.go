package main

import (
	"context"
	"encoding/json"
	"slices"

	"github.com/lichdotdev/lich/native/backend"
)

// railLayoutKey is the global setting the rail's arrangement persists under,
// as JSON, and railLayoutVersion the only shape of it this window reads.
const (
	railLayoutKey     = "rail.layout"
	railLayoutVersion = 1
)

// The rail's own screens, by the ids the setting keeps them under. An
// extension's screen is kept under its extensionItemID.
const (
	railSessions   = "sessions"
	railBots       = "bots"
	railPulls      = "pulls"
	railServices   = "services"
	railUsage      = "usage"
	railBell       = "bell"
	railExtensions = "extensions"
	railGuides     = "guides"
	railSettings   = "settings"
)

// railAgents is the one button the sessions and the bots shared up to 0.96, as
// an arrangement saved then still names it.
const railAgents = "agents"

var (
	railDefaultTop  = []string{railSessions, railBots, railPulls, railServices, railUsage}
	railDefaultFoot = []string{railBell, railExtensions, railGuides, railSettings}
)

// railLayout is how the person arranged the rail. Top and Foot are nil until a
// screen is moved, and may name an extension's screen that is not installed
// right now, which keeps its place for when it is back.
type railLayout struct {
	V      int      `json:"v"`
	Top    []string `json:"top,omitempty"`
	Foot   []string `json:"foot,omitempty"`
	Hidden []string `json:"hidden,omitempty"`
}

// parseRailLayout reads a saved arrangement; one that does not parse, or was
// written by another version, is the default.
func parseRailLayout(raw string) railLayout {
	var l railLayout
	if json.Unmarshal([]byte(raw), &l) != nil || l.V != railLayoutVersion {
		return railLayout{}
	}
	seen := map[string]bool{}
	clean := func(ids []string) []string {
		var out []string
		if at := slices.Index(ids, railAgents); at >= 0 {
			ids = slices.Replace(ids, at, at+1, railSessions, railBots)
		}
		for _, id := range ids {
			_, ext := extensionItemKey(id)
			own := slices.Contains(railDefaultTop, id) || slices.Contains(railDefaultFoot, id)
			if (ext || own) && !seen[id] {
				seen[id] = true
				out = append(out, id)
			}
		}
		return out
	}
	l.Top, l.Foot = clean(l.Top), clean(l.Foot)
	seen = map[string]bool{railSessions: true, railBots: true}
	l.Hidden = clean(l.Hidden)
	return l
}

func loadRailLayout(ctx context.Context, c *backend.Client) (railLayout, error) {
	raw, err := c.GetSetting(ctx, railLayoutKey, "")
	if err != nil {
		return railLayout{}, err
	}
	return parseRailLayout(raw), nil
}

func saveRailLayout(ctx context.Context, c *backend.Client, l railLayout) error {
	l.V = railLayoutVersion
	data, err := json.Marshal(l)
	if err != nil {
		return err
	}
	return c.SetSetting(ctx, railLayoutKey, "", string(data))
}

func (l railLayout) arranged() bool { return l.Top != nil || l.Foot != nil }

// order is the two groups in full, with ext the installed extensions' screens:
// one the arrangement does not name yet enters at the end of the top.
func (l railLayout) order(ext []string) (top, foot []string) {
	if !l.arranged() {
		return append(slices.Clone(railDefaultTop), ext...), slices.Clone(railDefaultFoot)
	}
	top, foot = slices.Clone(l.Top), slices.Clone(l.Foot)
	missing := func(id string) bool { return !slices.Contains(l.Top, id) && !slices.Contains(l.Foot, id) }
	for _, id := range append(slices.Clone(railDefaultTop), ext...) {
		if missing(id) {
			top = append(top, id)
		}
	}
	for _, id := range railDefaultFoot {
		if missing(id) {
			foot = append(foot, id)
		}
	}
	return top, foot
}

// shown is the two groups less what keep rejects.
func (l railLayout) shown(ext []string, keep func(id string) bool) (top, foot []string) {
	top, foot = l.order(ext)
	drop := func(id string) bool { return !keep(id) }
	return slices.DeleteFunc(top, drop), slices.DeleteFunc(foot, drop)
}

// adopt writes into an arranged layout the screens it does not name yet, so
// that the next one installed enters after them. It reports whether any did.
func (l railLayout) adopt(ext []string) (railLayout, bool) {
	if !l.arranged() {
		return l, false
	}
	top, foot := l.order(ext)
	if len(top) == len(l.Top) && len(foot) == len(l.Foot) {
		return l, false
	}
	l.Top, l.Foot = top, foot
	return l, true
}

// move puts id in the foot or the top, before the screen before, or at the
// group's end for "".
func (l railLayout) move(ext []string, id string, toFoot bool, before string) railLayout {
	top, foot := l.order(ext)
	is := func(other string) bool { return other == id }
	top, foot = slices.DeleteFunc(top, is), slices.DeleteFunc(foot, is)
	group := &top
	if toFoot {
		group = &foot
	}
	at := slices.Index(*group, before)
	if at < 0 {
		at = len(*group)
	}
	*group = slices.Insert(*group, at, id)
	l.Top, l.Foot = top, foot
	return l
}

// take gives id the place of over: after it when id came before it, else
// before it, so what is dragged over a screen swaps sides with it once.
func (l railLayout) take(ext []string, id, over string) railLayout {
	top, foot := l.order(ext)
	all := append(slices.Clone(top), foot...)
	from, to := slices.Index(all, id), slices.Index(all, over)
	if from < 0 || to < 0 || from == to {
		return l
	}
	toFoot, group := to >= len(top), top
	if toFoot {
		group = foot
	}
	before := over
	if from < to {
		before = ""
		if at := slices.Index(group, over); at+1 < len(group) {
			before = group[at+1]
		}
	}
	return l.move(ext, id, toFoot, before)
}

// step moves id one shown screen up (dir -1) or down (1), across the two
// groups. It reports false where there is nowhere to go.
func (l railLayout) step(ext []string, shown func(string) bool, id string, dir int) (railLayout, bool) {
	top, foot := l.shown(ext, shown)
	if i := slices.Index(top, id); i >= 0 {
		switch {
		case i+dir < 0:
			return l, false
		case i+dir < len(top):
			return l.take(ext, id, top[i+dir]), true
		case len(foot) > 0:
			return l.move(ext, id, true, foot[0]), true
		}
		return l.move(ext, id, true, ""), true
	}
	switch i := slices.Index(foot, id); {
	case i < 0 || i+dir >= len(foot):
		return l, false
	case i+dir >= 0:
		return l.take(ext, id, foot[i+dir]), true
	}
	return l.move(ext, id, false, ""), true
}

// changed reports whether the screens here now stand otherwise than by default.
func (l railLayout) changed(ext []string) bool {
	here := func(id string) bool {
		_, extension := extensionItemKey(id)
		return !extension || slices.Contains(ext, id)
	}
	top, foot := l.shown(ext, here)
	wantTop, wantFoot := railLayout{}.shown(ext, here)
	return !slices.Equal(top, wantTop) || !slices.Equal(foot, wantFoot)
}

// reset puts every screen back in its default place; the hidden stay hidden.
func (l railLayout) reset() railLayout {
	l.Top, l.Foot = nil, nil
	return l
}

func (l railLayout) isHidden(id string) bool { return slices.Contains(l.Hidden, id) }

// railLists reports whether id is one of the two lists' buttons.
func railLists(id string) bool { return id == railSessions || id == railBots }

// hide takes id off the rail and its menu. Sessions and Bots, the visible way
// back from a full screen, stay.
func (l railLayout) hide(id string) railLayout {
	if !railLists(id) && !l.isHidden(id) {
		l.Hidden = append(slices.Clone(l.Hidden), id)
	}
	return l
}

func (l railLayout) unhide(id string) railLayout {
	l.Hidden = slices.DeleteFunc(slices.Clone(l.Hidden), func(other string) bool { return other == id })
	return l
}

// railFit splits the shown screens into what a rail of slots buttons holds and
// what its ⋯ menu lists, the ⋯ taking a slot of its own. The top gives way
// first, from the bottom up, then the foot. keep, when in the menu, takes the
// last place of the rail instead.
func railFit(top, foot []string, slots int, keep string) (railTop, railFoot, menu []string) {
	if len(top)+len(foot) <= slots {
		return top, foot, nil
	}
	n := max(slots-1, 0)
	nf := min(len(foot), n)
	nt := min(len(top), n-nf)
	railTop, railFoot = slices.Clone(top[:nt]), slices.Clone(foot[:nf])
	menu = append(slices.Clone(top[nt:]), foot[nf:]...)
	at := slices.Index(menu, keep)
	switch {
	case at < 0:
	case nt > 0:
		menu[at], railTop[nt-1] = railTop[nt-1], keep
	case nf > 0:
		menu[at], railFoot[nf-1] = railFoot[nf-1], keep
	}
	return railTop, railFoot, menu
}
