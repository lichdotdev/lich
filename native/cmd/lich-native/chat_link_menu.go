package main

import (
	"image"
	"io"
	"strings"

	"gioui.org/io/clipboard"
	"gioui.org/op"

	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

// linkMenu is the right-click menu of what a conversation links, one at a
// time.
type linkMenu struct {
	state   ui.MenuState
	entries []ui.MenuEntry
	// asked is set the frame a right press opens it, so the message under the
	// pointer opens no menu of its own.
	asked   bool
	copying string
	// opened counts the menus asked for, so a name stays lit for its own alone.
	opened int
}

// openLinkMenu opens entries under at, the line of the name pressed, and
// answers whether that menu is still open.
func (u *window) openLinkMenu(entries []ui.MenuEntry, at image.Rectangle) func() bool {
	m := &u.linkMenu
	m.entries, m.asked = entries, true
	m.opened++
	opened := m.opened
	m.state.OpenUnder(at)
	return func() bool { return m.opened == opened && m.state.Opened() }
}

func (u *window) copyEntry(label, text string) ui.MenuEntry {
	return ui.MenuEntry{Label: label, Icon: icMenuCopy, OnClick: func() { u.linkMenu.copying = text }}
}

// urlMenu is a link's right press, open being what its click runs.
func (u *window) urlMenu(open func(url string)) func(string, image.Rectangle) func() bool {
	return func(url string, at image.Rectangle) func() bool {
		return u.openLinkMenu([]ui.MenuEntry{
			{Label: i18n.T("chat.links.openInBrowser"), Icon: icPictureOpen, OnClick: func() { open(url) }},
			u.copyEntry(i18n.T("chat.links.copyLink"), url),
		}, at)
	}
}

// layoutLinkMenu runs after the body, which asked for the menu.
func (u *window) layoutLinkMenu(gtx C) {
	m := &u.linkMenu
	m.asked = false
	if !m.state.Opened() {
		return
	}
	u.theme.ContextMenu(&u.root, &m.state, m.entries).Layout(gtx, func(C) D { return D{} })
	if m.copying != "" {
		gtx.Execute(clipboard.WriteCmd{Type: "application/text", Data: io.NopCloser(strings.NewReader(m.copying))})
		m.copying = ""
		gtx.Execute(op.InvalidateCmd{})
	}
}
