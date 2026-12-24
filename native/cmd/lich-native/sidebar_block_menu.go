package main

import (
	"slices"

	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
	"github.com/lichdotdev/lich/native/ui/icons"
)

var (
	icLaunchTerminal = icons.Lucide("terminal")
	icLaunchSession  = icons.Lucide("message-square")
	icCheckout       = icons.Lucide("folder-git-2")
	icUngroup        = icons.Lucide("ungroup")
)

// launchEntries is SessionLaunchMenuItems without its Worktree and Run items
// and its sandbox step: every enabled provider, then a terminal. open gets the
// kind, "shell" for the terminal.
func launchEntries(providers []launchProvider, terminal string, open func(kind string)) []ui.MenuEntry {
	entries := make([]ui.MenuEntry, 0, len(providers)+2)
	for _, p := range providers {
		entries = append(entries, ui.MenuEntry{Label: p.name, Mark: menuMark(p.id), OnClick: func() { open(p.id) }})
	}
	return append(entries,
		ui.MenuEntry{Kind: ui.MenuSeparator},
		ui.MenuEntry{Label: terminal, Icon: icLaunchTerminal, OnClick: func() { open("shell") }},
	)
}

// sessionEntry is New's Session: with one provider it opens it; with more its
// submenu lists them and a click on it opens defaultKind. None for no
// provider.
func sessionEntry(providers []launchProvider, defaultKind string, open func(kind string)) []ui.MenuEntry {
	label := i18n.T("sidebar.sessionLaunchMenuItems.session")
	switch len(providers) {
	case 0:
		return nil
	case 1:
		only := providers[0].id
		return []ui.MenuEntry{{Label: label, Icon: icLaunchSession, OnClick: func() { open(only) }}}
	}
	sub := make([]ui.MenuEntry, 0, len(providers))
	for _, p := range providers {
		sub = append(sub, ui.MenuEntry{Label: p.name, Mark: menuMark(p.id), OnClick: func() { open(p.id) }})
	}
	return []ui.MenuEntry{{Kind: ui.MenuSubTrigger, Label: label, Icon: icLaunchSession, Sub: sub, OnClick: defaultClick(defaultKind, open)}}
}

// defaultClick opens kind, nil while there is none to open, which leaves a
// submenu's trigger to open its submenu.
func defaultClick(kind string, open func(kind string)) func() {
	if kind == "" {
		return nil
	}
	return func() { open(kind) }
}

// newSessionEntry is New session here: the raised row whose click opens
// defaultKind, wearing its mark, and whose submenu lists launch. With a nil
// click it wears none and opens the submenu.
func newSessionEntry(defaultKind string, click func(), launch []ui.MenuEntry) ui.MenuEntry {
	e := ui.MenuEntry{Kind: ui.MenuSubTrigger, Label: i18n.T("sidebar.checkoutRow.newSessionHere"), Icon: icPlus, Variant: ui.VariantSecondary, Sub: launch, OnClick: click}
	if click != nil {
		e.Mark = menuMark(defaultKind)
	}
	return e
}

// blockDefaultLaunch is where a click on New session here opens the default:
// a folder of several checkouts has no one place, and answers false.
func blockDefaultLaunch(b blockView) (launchRequest, bool) {
	switch {
	case b.kind == blockFolder && len(b.checkouts) == 1:
		return launchRequest{dir: b.checkouts[0].path, folder: b.folder}, true
	case b.kind == blockFolder:
		return launchRequest{}, false
	}
	return launchRequest{dir: b.path}, true
}

// folderLaunchEntries is FolderLaunchMenuItems: a folder of one checkout opens
// there and says so; with more, each checkout is a submenu. open gets the
// kind and the checkout.
func folderLaunchEntries(folder string, checkouts []launchCheckout, providers []launchProvider, open func(kind, dir string)) []ui.MenuEntry {
	heading := ui.MenuEntry{Kind: ui.MenuLabel, Label: folderLaunchHeading(folder, checkouts)}
	if len(checkouts) == 1 {
		only := checkouts[0]
		return append([]ui.MenuEntry{heading}, launchEntries(providers, i18n.T("sidebar.sessionLaunchMenuItems.newTerminal"), func(kind string) { open(kind, only.path) })...)
	}
	entries := []ui.MenuEntry{heading}
	for _, c := range checkouts {
		entries = append(entries, ui.MenuEntry{
			Kind: ui.MenuSubTrigger, Label: c.label, Icon: icCheckout,
			Sub: launchEntries(providers, i18n.T("sidebar.sessionLaunchMenuItems.newTerminal"), func(kind string) { open(kind, c.path) }),
		})
	}
	return entries
}

// blockLaunch is the + of a block's header: nil for the pinned block, which
// has nowhere to open a session.
func blockLaunch(b blockView, providers []launchProvider, act *sidebarAction) []ui.MenuEntry {
	switch b.kind {
	case blockPinned:
		return nil
	case blockFolder:
		return folderLaunchEntries(b.title, b.checkouts, providers, func(kind, dir string) {
			act.launch = launchRequest{kind: kind, dir: dir, folder: b.folder}
		})
	}
	return launchEntries(providers, i18n.T("sidebar.sessionLaunchMenuItems.newTerminal"), func(kind string) { act.launch = launchRequest{kind: kind, dir: b.path} })
}

// blockMenuHooks are the header's ways to act on its own state rather than
// write anything: start the folder rename, ask a new folder's name.
type blockMenuHooks struct {
	rename    func()
	newFolder func(ids []string)
}

// blockOptions is the … of a block's header: a folder
// renames, ungroups, recolors and closes its cards; a checkout's block files
// or closes all its cards at once. The recolor, the filing and the close are withheld
// under a filter, where the cards drawn are only the ones that matched. nil
// hides the button.
func blockOptions(b blockView, folders []string, filtering bool, act *sidebarAction, hooks blockMenuHooks) []ui.MenuEntry {
	ids := blockIDs(b)
	switch b.kind {
	case blockPinned:
		return nil
	case blockFolder:
		var entries []ui.MenuEntry
		if hooks.rename != nil {
			entries = append(entries, ui.MenuEntry{Label: i18n.T("sidebar.sessionGroupHeader.renameFolder"), Icon: icMenuRename, OnClick: hooks.rename})
		}
		entries = append(entries, ui.MenuEntry{Label: i18n.T("sidebar.sessionGroupHeader.ungroup"), Icon: icUngroup, OnClick: func() { act.folder = folderRename{from: b.folder} }})
		if filtering {
			return entries
		}
		return append(entries,
			ui.MenuEntry{Kind: ui.MenuSubTrigger, Label: i18n.T("sidebar.cardColor.menu"), Icon: icMenuColor, Columns: 3,
				Sub: colorSwatches(b.color, func(name string) { act.paint = paintRequest{ids: ids, color: name} })},
			ui.MenuEntry{Kind: ui.MenuSeparator},
			closeAllEntry(ids, act))
	}
	if filtering {
		return nil
	}
	return []ui.MenuEntry{
		{Kind: ui.MenuSubTrigger, Label: i18n.T("sidebar.sessionGroupHeader.moveToFolder"), Icon: icFolder, Sub: groupFolderMenu(ids, folders, act, hooks.newFolder)},
		{Kind: ui.MenuSeparator},
		closeAllEntry(ids, act),
	}
}

func closeAllEntry(ids []string, act *sidebarAction) ui.MenuEntry {
	return ui.MenuEntry{Label: i18n.T("sidebar.sessionGroupHeader.closeAllSessions"), Icon: icMenuClose, Variant: ui.VariantDestructive, OnClick: func() { act.closeAll = ids }}
}

// groupFolderMenu files a checkout's whole block: every folder, then a new one.
func groupFolderMenu(ids, folders []string, act *sidebarAction, newFolder func([]string)) []ui.MenuEntry {
	var sub []ui.MenuEntry
	for _, name := range folders {
		sub = append(sub, ui.MenuEntry{Label: name, Icon: icFolder, OnClick: func() { act.file = fileRequest{ids: ids, folder: name} }})
	}
	if len(sub) > 0 {
		sub = append(sub, ui.MenuEntry{Kind: ui.MenuSeparator})
	}
	return append(sub, ui.MenuEntry{Label: i18n.T("sidebar.sessionGroupHeader.newFolder"), Icon: icNewFolder, OnClick: func() { newFolder(ids) }})
}

func blockIDs(b blockView) []string {
	ids := make([]string, 0, len(b.sessions))
	for _, s := range b.sessions {
		ids = append(ids, s.ID)
	}
	return ids
}

// takesCard reports whether target accepts card: a folder's header takes any card
// not already in it, a checkout's takes one of its own cards back out of a
// folder, and the pinned block takes none.
func takesCard(target blockView, card sessionView) bool {
	switch target.kind {
	case blockPinned, blockBots:
		return false
	case blockFolder:
		return target.folder != card.Folder
	}
	return card.Folder != "" && target.path == card.Path
}

// carriedCard is the session a drag holds, looked up in every block.
func carriedCard(blocks []blockView, id string) (sessionView, bool) {
	for _, b := range blocks {
		if i := slices.IndexFunc(b.sessions, func(s sessionView) bool { return s.ID == id }); i >= 0 {
			return b.sessions[i], true
		}
	}
	return sessionView{}, false
}

// mergesInto is the rename note's condition: the typed name is another folder
// of the project, so renaming files this one into it.
func mergesInto(name, typed string, folders []string) bool {
	return typed != "" && typed != name && slices.Contains(folders, typed)
}
