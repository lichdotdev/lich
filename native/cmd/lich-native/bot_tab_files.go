package main

import (
	"image"
	"path/filepath"

	"gioui.org/layout"

	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

// homeEntry is a row of the Files sub-tab: one of the bot's notes, or a
// skill, whose row opens its SKILL.md.
type homeEntry struct {
	name, detail, path string
	modified           int64
}

// homeRows are the Files sub-tab's rows: the bot's notes, then its skills
// and the library's MCP servers, each under its own label.
func (t *botTab) homeRows(th *ui.Theme, root *ui.Root, id string) []layout.Widget {
	t.mu.Lock()
	home := t.home
	t.mu.Unlock()
	rows := make([]layout.Widget, 0, len(home.Files)+len(home.Skills)+1)
	for _, f := range home.Files {
		e := homeEntry{name: f.Name, path: f.Path, modified: f.Modified}
		rows = append(rows, func(gtx C) D { return t.homeRow(gtx, th, root, id, e) })
	}
	if len(home.Skills) > 0 {
		rows = append(rows, func(gtx C) D { return artifactGroupLabel(gtx, th, i18n.T("bots.tab.skills")) })
	}
	for _, s := range home.Skills {
		e := homeEntry{name: s.Name, detail: s.Description, path: s.Path}
		rows = append(rows, func(gtx C) D { return t.homeRow(gtx, th, root, id, e) })
	}
	return append(rows, t.mcpRows(th, id, home)...)
}

// homeRow is an Artifacts row for a file of the bot's home: the same look,
// and a menu without Attach to prompt, which reads a session's artifacts.
func (t *botTab) homeRow(gtx C, th *ui.Theme, root *ui.Root, id string, e homeEntry) D {
	r := t.artifacts.row(id + "\x00home\x00" + e.path)
	open := func() { t.artifacts.stage(id, backend.Artifact{Name: filepath.Base(e.path), Path: e.path}) }
	if r.click.Clicked(gtx) {
		open()
	}
	entries := func() []ui.MenuEntry {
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
			h := gtx.Dp(artifactRowHeight)
			gtx.Constraints.Min.Y, gtx.Constraints.Max.Y = h, h
			ui.Fill(gtx, cardLayer(th, "", false, hovered), ui.RadiusMD)
			return layout.Inset{Left: rowInset, Right: ui.Space(1)}.Layout(gtx, func(gtx C) D {
				gtx.Constraints.Min.Y = h
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(inNodeColumn(func(gtx C) D { return artifactIcon(e.path).Layout(gtx, ui.Space(3.5), th.MutedForeground) })),
					ui.Gap(1.5),
					layout.Flexed(1, func(gtx C) D { return homeLabel(gtx, th, e) }),
					ui.Gap(1),
					layout.Rigid(func(gtx C) D {
						size := gtx.Dp(cardSlotSize)
						gtx.Constraints = layout.Exact(image.Pt(size, size))
						if !hovered {
							return D{Size: gtx.Constraints.Min}
						}
						return layout.Center.Layout(gtx, more)
					}),
				)
			})
		})
	})
}

// homeLabel is a note's name and age, or a skill's name and description.
func homeLabel(gtx C, th *ui.Theme, e homeEntry) D {
	name := func(gtx C) D { return artifactName(gtx, th, e.name, false) }
	if e.modified != 0 {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Flexed(1, name), ui.Gap(1.5),
			layout.Rigid(func(gtx C) D { return artifactAge(gtx, th, e.modified) }))
	}
	return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(th.Text(ui.TextSM, e.name).Truncated().Layout), ui.Gap(1.5),
		layout.Flexed(1, th.Text(ui.TextXS, e.detail).Muted().Truncated().Layout))
}

// readHome reads the bot's notes, skills and MCP servers; the agent writes
// the first two with its own tools, so lich hears of no change: it reads them
// when a run starts or ends, when the Files sub-tab opens and after a switch.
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
}
