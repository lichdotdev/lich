package main

import (
	"image"
	"path/filepath"

	"gioui.org/layout"
	"gioui.org/op"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
	"github.com/lichdotdev/lich/native/ui/icons"
)

// homeEntry is a row of what the bot knows: one of its notes, or a skill,
// whose row opens its SKILL.md.
type homeEntry struct {
	name, detail, path string
	modified           int64
	// rel is the file from the bot's home, as its diff names it.
	rel   string
	skill bool
	// gone is a file the bot deleted, shown only for its diff.
	gone bool
}

// homeRows are what the bot knows: its notes and then its skills, a changed
// one unfolded to its diff.
func (t *botTab) homeRows(th *ui.Theme, root *ui.Root, id string) []layout.Widget {
	t.followMemory(id)
	t.mu.Lock()
	home := t.home
	t.mu.Unlock()
	dir := home.Home
	gone, goneSkills := t.removedNotes(home)
	rows := make([]layout.Widget, 0, len(home.Files)+len(home.Skills))
	add := func(e homeEntry) {
		rows = append(rows, func(gtx C) D { return t.homeRow(gtx, th, root, id, e) })
		if _, open := t.memory.open[e.rel]; open {
			rows = append(rows, func(gtx C) D { return t.memoryDiff(gtx, th, e.rel) })
		}
	}
	for _, f := range home.Files {
		add(homeEntry{name: f.Name, path: f.Path, modified: f.Modified, rel: relOf(dir, f.Path)})
	}
	for _, e := range gone {
		add(e)
	}
	for _, s := range home.Skills {
		add(homeEntry{name: s.Name, detail: s.Description, path: s.Path, rel: relOf(dir, s.Path), skill: true})
	}
	for _, e := range goneSkills {
		add(e)
	}
	return rows
}

// homeRow is an Artifacts row for a file of the bot's home: the same look,
// and a menu without Attach to prompt, which reads a session's artifacts.
func (t *botTab) homeRow(gtx C, th *ui.Theme, root *ui.Root, id string, e homeEntry) D {
	r := t.artifacts.row(id + "\x00home\x00" + e.path)
	diff, changed := t.diffOf(e.rel)
	open := func() {
		t.artifacts.stage(id, backend.Artifact{Name: filepath.Base(e.path), Path: e.path})
		t.markSeen(id, e.rel)
	}
	if r.click.Clicked(gtx) {
		// A note that changed since the person last read it opens to what
		// changed, in place.
		if changed {
			t.toggleMemory(id, e.rel)
			// The rows were laid out before this click: the diff joins them next frame.
			gtx.Execute(op.InvalidateCmd{})
		} else {
			open()
		}
	}
	_, unfolded := t.memory.open[e.rel]
	entries := func() []ui.MenuEntry {
		if e.gone {
			return []ui.MenuEntry{{Label: i18n.T("dock.artifacts.copyPath"), Icon: icMenuCopy, OnClick: func() { t.artifacts.copyText = backend.IDOf(e.path) }}}
		}
		return []ui.MenuEntry{
			{Label: i18n.T("common.action.previewMarkdown"), Icon: icMarkdownPreview, OnClick: open},
			{Kind: ui.MenuSeparator},
			{Label: i18n.T("dock.artifacts.copyPath"), Icon: icMenuCopy, OnClick: func() { t.artifacts.copyText = backend.IDOf(e.path) }},
			hereOnly(e.path, ui.MenuEntry{Label: i18n.T("dock.artifacts.showInFileManager"), Icon: icOpenIn, OnClick: func() { t.artifacts.reveal(filepath.Dir(e.path)) }}),
		}
	}
	more := func(gtx C) D {
		return th.DropdownMenu(root, &r.menu, entries()).Layout(gtx, func(gtx C) D {
			return th.Tooltip(root, &r.tip, i18n.T("dock.artifacts.options", i18n.Args{"name": e.name})).Layout(gtx, func(gtx C) D {
				return th.CornerButton(&r.more, icGroupMore, r.menu.Opened()).Layout(gtx)
			})
		})
	}
	gtx.Constraints.Min.X = gtx.Constraints.Max.X
	return th.ContextMenuLazy(root, &r.context, entries).Layout(gtx, func(gtx C) D {
		return r.click.Layout(gtx, func(gtx C) D {
			hovered := r.click.Hovered() || r.menu.Opened() || r.context.Opened()
			h := gtx.Dp(botFactHeight)
			gtx.Constraints.Min.Y, gtx.Constraints.Max.Y = h, h
			ui.Fill(gtx, cardLayer(th, "", unfolded, hovered), ui.RadiusLG)
			return layout.Inset{Left: rowInset, Right: rowInset}.Layout(gtx, func(gtx C) D {
				gtx.Constraints.Min.Y = h
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx C) D { return homeIcon(e).Layout(gtx, ui.Space(3.5), th.MutedForeground) }),
					ui.Gap(2),
					layout.Flexed(1, func(gtx C) D {
						shown := e
						if hovered {
							// ⋯ takes the age's place.
							shown.modified = 0
						}
						return homeLabel(gtx, th, shown, diff, changed)
					}),
					layout.Rigid(func(gtx C) D {
						if !hovered && !changed {
							return D{}
						}
						size := gtx.Dp(cardSlotSize)
						gtx.Constraints = layout.Exact(image.Pt(size, size))
						switch {
						case hovered:
							return layout.E.Layout(gtx, more)
						case changed:
							chevron := icChevronRight
							if unfolded {
								chevron = icChevronDown
							}
							return layout.E.Layout(gtx, func(gtx C) D { return chevron.Layout(gtx, ui.Space(3.5), th.MutedForeground) })
						}
						return D{Size: gtx.Constraints.Min}
					}),
				)
			})
		})
	})
}

// homeIcon is a row's glyph: a book for a skill, the file's own for a note,
// file-x for one the bot deleted.
func homeIcon(e homeEntry) *icons.Icon {
	switch {
	case e.gone:
		return icBotGone
	case e.skill:
		return icMarkdownPreview
	}
	return artifactIcon(e.path)
}

// homeLabel is a file's name with the lines it changed since the person last
// opened it, then a note's age, or a skill's description and that it is one.
func homeLabel(gtx C, th *ui.Theme, e homeEntry, diff api.BotFileDiff, changed bool) D {
	name := th.Text(ui.TextXS, e.name).Truncated()
	if e.gone {
		name = name.Muted()
	}
	row := []layout.FlexChild{layout.Flexed(1, name.Layout)}
	if e.detail != "" {
		row = []layout.FlexChild{layout.Rigid(name.Layout), ui.Gap(2), layout.Flexed(1, th.Text(ui.TextXS, e.detail).Muted().Truncated().Layout)}
	}
	if changed {
		row = append(row, ui.Gap(1.5), layout.Rigid(func(gtx C) D {
			gtx.Constraints.Min = image.Point{}
			return th.DiffStat(diff.Added, diff.Removed).Layout(gtx)
		}))
	}
	switch {
	case e.skill:
		row = append(row, ui.Gap(1.5), layout.Rigid(th.Text(ui.TextXS, i18n.T("bots.tab.skill")).Muted().Layout))
	case e.modified != 0:
		row = append(row, ui.Gap(1.5), layout.Rigid(func(gtx C) D { return artifactAge(gtx, th, e.modified) }))
	}
	return layout.Flex{Alignment: layout.Middle}.Layout(gtx, row...)
}

// readHome reads the bot's notes, skills and MCP servers, and what its notes
// changed: when a run starts or ends, when the settings open, after a switch
// and when the backend says the notes changed.
func (t *botTab) readHome(c *backend.Client, id string) {
	home, err := c.BotFiles(t.ctx, id)
	if err != nil {
		return
	}
	t.mu.Lock()
	if t.id == id {
		t.home = home
	}
	t.mu.Unlock()
	t.readMemory(c, id)
}
