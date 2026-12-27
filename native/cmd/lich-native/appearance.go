package main

import (
	"context"
	"log"
	"sync"

	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/ui"
)

// themeSettingKey is a global setting: "system" (the default), "light", "dark",
// or the id of a custom theme.
const themeSettingKey = "appearance.theme"

// followSystemKey is internal/themes' FollowSystemSettingKey.
const followSystemKey = "appearance.followSystem"

const (
	themeLight = "light"
	themeDark  = "dark"
)

// appearance is the window's theme state: the themes the backend has, the
// stored selection and the OS's scheme. Goroutines change it; the frame
// takes the theme it resolves to whenever it changed and repaints.
type appearance struct {
	ctx        context.Context
	client     *backend.Client
	invalidate func()

	mu           sync.Mutex
	themes       []themeEntry
	broken       []backend.BrokenTheme
	selected     string
	followSystem bool
	systemDark   bool
	// systemReduce is the OS asking for less motion, systemMotionKnown
	// whether it says either way.
	systemReduce, systemMotionKnown bool
	changed                         bool
	// trial is a theme worn on approval (Try), drawn in place of the
	// selection until it is kept or let go; nothing stores it.
	trial *themeEntry
}

// appearanceView is what the picker draws from.
type appearanceView struct {
	themes       []themeEntry
	broken       []backend.BrokenTheme
	selected     string
	followSystem bool
	resolved     themeEntry
}

func (a *appearance) view() appearanceView {
	a.mu.Lock()
	defer a.mu.Unlock()
	selected, follow := chosen(a.selected, a.followSystem, a.themes)
	return appearanceView{themes: a.themes, broken: a.broken, selected: selected, followSystem: follow,
		resolved: resolveTheme(a.selected, a.themes, a.systemDark, a.followSystem)}
}

// chosen is the selection as the screens show it. A stored id no theme answers
// to, "system" first among them, wears lich following the OS, so it reads as
// that; nothing is rewritten until the person changes it.
func chosen(selected string, follow bool, themes []themeEntry) (string, bool) {
	if _, ok := themeByID(themes, selected); ok {
		return selected, follow
	}
	return themeDark, true
}

// take returns the theme to draw with when anything it resolves from
// changed since the last take.
func (a *appearance) take() (themeEntry, bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if !a.changed || len(a.themes) == 0 {
		return themeEntry{}, false
	}
	a.changed = false
	if a.trial != nil {
		return *a.trial, true
	}
	return resolveTheme(a.selected, a.themes, a.systemDark, a.followSystem), true
}

// try wears e on the window alone: the stored selection stays as it was.
func (a *appearance) try(e themeEntry) { a.update(func() { a.trial = &e }) }

// trying is the theme worn on approval, false for none.
func (a *appearance) trying() (themeEntry, bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.trial == nil {
		return themeEntry{}, false
	}
	return *a.trial, true
}

// endTrial goes back to the selection, a no-op with nothing on approval.
func (a *appearance) endTrial() {
	if _, ok := a.trying(); ok {
		a.update(func() { a.trial = nil })
	}
}

func (a *appearance) update(change func()) {
	a.mu.Lock()
	change()
	a.changed = true
	a.mu.Unlock()
	a.invalidate()
}

// choose selects id and stores it, leaving Auto light/dark as it is. Picked
// over a selection that reads as lich following the OS, id keeps following it.
func (a *appearance) choose(id string) {
	a.selectTheme(id, func() bool { return true })
}

// chooseNamed is choose for a theme picked by its name, which has to be the one
// on screen: Auto goes off when it would wear the pair instead.
func (a *appearance) chooseNamed(id string) {
	a.selectTheme(id, func() bool { return resolveTheme(id, a.themes, a.systemDark, true).def.ID == id })
}

// selectTheme selects id and stores it. keepsAuto, called under the lock, is
// whether id stays on screen with Auto on.
func (a *appearance) selectTheme(id string, keepsAuto func() bool) {
	var store, follow bool
	a.update(func() {
		before := a.followSystem
		if _, ok := themeByID(a.themes, a.selected); !ok && id != themeSystem {
			store, a.followSystem = true, true
		}
		a.followSystem = a.followSystem && keepsAuto()
		a.selected, a.trial = id, nil
		store, follow = store || a.followSystem != before, a.followSystem
	})
	go func() {
		if store {
			a.storeFollowSystem(follow)
		}
		a.storeSelection(id)
	}()
}

// restore puts a selection the screens showed back, theme and Auto.
func (a *appearance) restore(id string, follow bool) {
	a.update(func() { a.selected, a.followSystem, a.trial = id, follow, nil })
	go func() {
		a.storeFollowSystem(follow)
		a.storeSelection(id)
	}()
}

// setFollowSystem turns following the OS to the selected theme's pair on
// or off, and stores it. A selection no theme answers to becomes the theme on
// screen first, the one the switch was showing.
func (a *appearance) setFollowSystem(on bool) {
	var becomes string
	a.update(func() {
		if _, ok := themeByID(a.themes, a.selected); !ok {
			becomes = resolveTheme(a.selected, a.themes, a.systemDark, a.followSystem).def.ID
			a.selected = becomes
		}
		a.followSystem = on
	})
	go func() {
		if becomes != "" {
			a.storeSelection(becomes)
		}
		a.storeFollowSystem(on)
	}()
}

func (a *appearance) storeSelection(id string) {
	if err := a.client.SelectTheme(a.ctx, id); err != nil {
		log.Printf("appearance: save theme: %v", err)
	}
}

func (a *appearance) storeFollowSystem(on bool) {
	if err := a.client.SetFollowSystem(a.ctx, on); err != nil {
		log.Printf("appearance: save follow system: %v", err)
	}
}

// applySelection takes a selection the backend stored, from this window,
// another, or `lich theme switch`.
func (a *appearance) applySelection(s backend.ThemeSelection) {
	a.update(func() { a.selected, a.followSystem, a.trial = s.Theme, s.FollowSystem, nil })
}

// setSystemDark follows the OS's scheme; a switch of it lets a trial go.
func (a *appearance) setSystemDark(dark bool) {
	a.update(func() {
		if a.systemDark != dark {
			a.trial = nil
		}
		a.systemDark = dark
	})
}

func (a *appearance) setSystemReduce(reduce bool) {
	a.update(func() { a.systemReduce = reduce })
}

// systemMotion is what the OS says of motion, and whether it says anything.
func (a *appearance) systemMotion() (reduce, reported bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.systemReduce, a.systemMotionKnown
}

// takeMotion sets whether this frame draws without motion, from the setting
// and what the OS asks for.
func (u *window) takeMotion() {
	system, _ := u.appearance.systemMotion()
	ui.ReduceMotion = reducesMotion(u.reduceMotion, system)
}

// reload rereads the themes, after an install, an update or a removal.
func (a *appearance) reload() error {
	defs, err := a.client.Themes(a.ctx)
	if err != nil {
		return err
	}
	broken, err := a.client.BrokenThemes(a.ctx)
	if err != nil {
		return err
	}
	themes, broken := readThemes(defs, broken)
	for _, b := range broken {
		log.Printf("appearance: theme %s can't load: %s", b.ID, b.Reason)
	}
	a.update(func() { a.themes, a.broken = themes, broken })
	return nil
}

// load reads the stored selection, the themes and the OS's scheme before the
// first frame, and follows the OS's scheme from then on. A setting never
// written reads "", which is the default, System.
func (a *appearance) load() error {
	stored, err := a.client.ThemeSelection(a.ctx)
	if err != nil {
		return err
	}
	a.selected, a.followSystem = stored.Theme, stored.FollowSystem
	a.systemDark = watchSystemDark(a.ctx, a.setSystemDark)
	a.systemReduce, a.systemMotionKnown = watchSystemMotion(a.ctx, a.setSystemReduce)
	return a.reload()
}

// paintTheme repaints the whole window from e: the kit theme every widget
// draws with, and the terminals' default colors.
func (u *window) paintTheme(e themeEntry) {
	u.code = e.code
	u.extension.setCodeTheme(e.code)
	p := e.palette
	u.theme.Palette, u.theme.Surface, u.theme.Code = p, p.Canvas, e.code
	u.th.Fg, u.th.Bg = p.Foreground, p.Background
	u.terms.setColors(e.terminal)
}

// takeTheme repaints the window when the theme it resolves to changed.
func (u *window) takeTheme() {
	if e, ok := u.appearance.take(); ok {
		u.paintTheme(e)
	}
}
