package ui

import (
	"image"

	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/unit"
)

// dropdownGeometry transcribes shadcn's dropdown menu: min-w-32 content below the
// trigger (sideOffset 4), items px-2 py-2, submenus min-w-[6rem] to the
// right (alignOffset -3). A submenu stands menuSubGap off its parent, where
// shadcn lays it over the parent's padding.
var dropdownGeometry = menuGeometry{
	minWidth: Space(32), subMinWidth: Space(24),
	itemPadX: Space(2),
	root:     popupPlace{side: SideBottom, align: alignStart, sideOffset: 4},
	sub:      popupPlace{side: SideRight, align: alignStart, sideOffset: menuSubGap, alignOffset: -3},
}

// DropdownMenuStyle draws a shadcn DropdownMenu: a trigger that opens Entries
// on press, as base-ui's Menu.Trigger does, in a popover over everything.
type DropdownMenuStyle struct {
	Root    *Root
	State   *MenuState
	Entries []MenuEntry
	// MinWidth widens the panel past min-w-32, for a menu of short labels.
	MinWidth unit.Dp
	over     event.Tag
	theme    *Theme
}

// OverBox opens the menu over the box whose top left corner holds box, still
// starting where its trigger does.
func (d DropdownMenuStyle) OverBox(box event.Tag) DropdownMenuStyle { d.over = box; return d }

func (th *Theme) DropdownMenu(root *Root, state *MenuState, entries []MenuEntry) DropdownMenuStyle {
	return DropdownMenuStyle{Root: root, State: state, Entries: entries, theme: th.Floating()}
}

// Layout lays out trigger, typically a Button, and the menu when open.
// ponytail: opens from the pointer only; a focused trigger's Enter and
// ArrowDown land with keyboard focus traversal.
func (d DropdownMenuStyle) Layout(gtx C, trigger layout.Widget) D {
	s := d.State
	dims := menuLayoutTrigger(gtx, &s.trigger, func(gtx C) D { return hand(gtx, trigger) })
	if at, ok := menuTriggerPress(gtx, &s.trigger, pointer.ButtonPrimary); ok && !s.open {
		origin := d.Root.origin(at)
		s.menuOpen(image.Rectangle{Min: origin, Max: origin.Add(dims.Size)}, origin)
	}
	geo := dropdownGeometry
	geo.minWidth, geo.over = max(geo.minWidth, d.MinWidth), d.over
	menuCore{th: d.theme, root: d.Root, s: s, entries: d.Entries, geo: &geo}.layout(gtx)
	return dims
}
